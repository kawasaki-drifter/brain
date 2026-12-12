package detect

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"brain/internal/obs"
)

// Client runs the out-of-process cmd/rfdetr helper and sends it frames to detect on. It is
// self-healing like services/entail.Client: a helper that crashes is respawned on the next call,
// and every (re)spawn re-verifies both artifacts' content against the digest pinned at
// construction — a respawn that would re-exec a substituted file at the same path refuses
// instead of silently serving it.
type Client struct {
	mu                  sync.Mutex
	ortLib, model       Pinned
	modelName           string // the name reported on every DetectionPayload.ModelName
	labelsPath          string // "" = cmd/rfdetr's own baseline COCO table
	rfdetrBinForRespawn string // the helper binary path, kept so a self-healing respawn can re-exec it

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	dead   bool
}

// detectCallTimeout bounds one Detect call. RF-DETR-nano measured ~50ms/frame on this box's CPU
// provider (ops/phase-4/BUILD-REPORT.md); this is a generous multiple so host load does not read
// as a hang, while still being far short of "this process is dead."
const detectCallTimeout = 10 * time.Second

// ErrSpecialistTimeout is returned when the helper does not reply within detectCallTimeout.
var ErrSpecialistTimeout = errors.New("detect: rfdetr helper did not reply within the bounded per-call timeout")

// NewClient spawns cmd/rfdetr with the provisioned, pinned artifacts and connects over
// stdin/stdout. rfdetrBin is the path to brain's OWN built helper binary — unlike
// services/entail's bin, it is not itself content-pinned (CORE-IMPORT.md: brain's own cmd/*
// binaries are verified the same way the rest of the build is, by `go build` from this repo's
// source, not as a downloaded artifact).
// labelsPath names a JSON class-index-to-name sidecar for a model whose classes are not
// cmd/rfdetr's own baseline COCO table (phase-7 brief item 4: AU-AIR's own 8 classes after
// fine-tuning) — "" keeps that baseline table, the pre-existing behavior every other caller of
// NewClient gets unchanged. Not content-pinned the way ortLib/model are: it is a small sidecar
// this build's own export script writes (never a third-party download), and G-DET-1's
// digest-pin/fail-closed requirement is about the MODEL weights, not a label-name list a swap of
// which could, at worst, mislabel a correct detection — never fabricate or suppress one.
func NewClient(rfdetrBin string, ortLib, model Pinned, modelName string, labelsPath string) (*Client, error) {
	c := &Client{ortLib: ortLib, model: model, modelName: modelName, labelsPath: labelsPath}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.spawnLocked(rfdetrBin); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) spawnLocked(rfdetrBin string) error {
	for _, a := range []Pinned{c.ortLib, c.model} {
		got, err := sha256NoFollow(a.Path)
		if err != nil {
			return fmt.Errorf("detect artifact %q: %w", a.Path, err)
		}
		if got != a.SHA256 {
			return fmt.Errorf("detect artifact %q: digest mismatch on (re)spawn (have %s, want %s)", a.Path, got, a.SHA256)
		}
	}
	args := []string{"--ort-lib", c.ortLib.Path, "--model", c.model.Path}
	if c.labelsPath != "" {
		args = append(args, "--labels", c.labelsPath)
	}
	cmd := exec.Command(rfdetrBin, args...) // netaudit-allow: the one rfdetr spawn, local ONNX detector subprocess, digests verified just above
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.rfdetrBinForRespawn = rfdetrBin
	c.cmd = cmd
	c.stdin = stdin
	c.stdout = bufio.NewReaderSize(stdout, 1<<20)
	c.dead = false
	return nil
}

func (c *Client) markDeadLocked() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	c.dead = true
}

type frameHeader struct {
	FrameID int `json:"frame_id"`
	W       int `json:"w"`
	H       int `json:"h"`
}

type detectReply struct {
	FrameID    int            `json:"frame_id"`
	Detections []rawDetection `json:"detections"`
	Err        string         `json:"err,omitempty"`
}

type rawDetection struct {
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	Box        obs.Box `json:"box"`
}

// Detect sends one RGB24 frame (row-major, no padding, exactly w*h*3 bytes) to the helper and
// returns its detections. It respawns a dead helper first, and fails CLOSED (returns an error,
// never a stale or partial result) on any transport error.
func (c *Client) Detect(ctx context.Context, frameID, w, h int, rgb []byte) ([]obs.Detection, error) {
	if len(rgb) != w*h*3 {
		return nil, fmt.Errorf("detect: frame is %d bytes, want %d (w=%d h=%d rgb24)", len(rgb), w*h*3, w, h)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dead {
		if err := c.spawnLocked(c.rfdetrBinForRespawn); err != nil {
			return nil, fmt.Errorf("rfdetr respawn: %w", err)
		}
	}

	hdr, err := json.Marshal(frameHeader{FrameID: frameID, W: w, H: h})
	if err != nil {
		return nil, err
	}
	if _, err := c.stdin.Write(append(hdr, '\n')); err != nil {
		c.markDeadLocked()
		return nil, err
	}
	if _, err := c.stdin.Write(rgb); err != nil {
		c.markDeadLocked()
		return nil, err
	}

	type result struct {
		line []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		line, err := c.stdout.ReadBytes('\n')
		done <- result{line, err}
	}()

	callCtx, cancel := context.WithTimeout(ctx, detectCallTimeout)
	defer cancel()
	select {
	case <-callCtx.Done():
		c.markDeadLocked()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrSpecialistTimeout
	case res := <-done:
		if res.err != nil {
			c.markDeadLocked()
			return nil, fmt.Errorf("detect: rfdetr reply channel failed: %w", res.err)
		}
		var reply detectReply
		if err := json.Unmarshal(res.line, &reply); err != nil {
			c.markDeadLocked()
			return nil, fmt.Errorf("detect: rfdetr reply was not valid JSON: %w", err)
		}
		if reply.Err != "" {
			return nil, fmt.Errorf("detect: rfdetr reported: %s", reply.Err)
		}
		if reply.FrameID != frameID {
			return nil, fmt.Errorf("detect: reply frame_id %d does not match request %d", reply.FrameID, frameID)
		}
		out := make([]obs.Detection, len(reply.Detections))
		for i, d := range reply.Detections {
			out[i] = obs.Detection{Label: d.Label, Confidence: d.Confidence, Box: d.Box}
		}
		return out, nil
	}
}

// ModelName is the name this client reports on every DetectionPayload.ModelName.
func (c *Client) ModelName() string { return c.modelName }

// WeightsDigest is the model artifact's pinned sha256, reported on every DetectionPayload so a
// detection names exactly which weights produced it.
func (c *Client) WeightsDigest() string { return c.model.SHA256 }

// Close stops the helper.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil {
		return c.cmd.Wait()
	}
	return nil
}
