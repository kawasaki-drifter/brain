// Package rerank is the product-side client for the retrieval funnel's interim cross-encoder reranker
// (24RETR-P3 review §3/P4). It manages the out-of-process scd-rerank helper (the only binary that links
// the native onnxruntime library) and speaks newline-JSON to it over stdin/stdout, implementing
// knowledge.Reranker. This is a SEPARATE model and a SEPARATE process from services/entail's veto
// specialist — a different job (relevance ranking, not entailment verification) — but the SAME
// architecture (docs/design/reranker-serving.md), so this package mirrors services/entail/client.go
// structurally rather than inventing a second shape for what is, mechanically, the same problem: spawn a
// purego onnxruntime helper, verify its pinned artifacts on every (re)spawn, serialise requests over one
// long-lived process, fail closed on every transport error.
package rerank

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sync"

	"brain/core/opaque"
	"brain/services/knowledge"
)

// Client is a knowledge.Reranker backed by the out-of-process scd-rerank helper. Self-healing (a crashed
// or unresponsive helper is respawned on the next call) and fails CLOSED on every transport error — a
// candidate the reranker cannot score is not silently treated as irrelevant or relevant, the error simply
// propagates to the caller, which decides (RerankAndTrim degrades to the fused order on a scoring
// failure, never invents a score). Every (re)spawn re-verifies each artifact's content against the digest
// pinned at construction, exactly as services/entail's Client does.
type Client struct {
	mu sync.Mutex
	// spawn parameters, kept so a dead helper can be respawned. Pinned, not bare paths: spawnLocked
	// re-verifies each one's content on every (re)spawn against the digest recorded here at construction.
	bin, ortLib, model, tokenizer Pinned

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	enc    *json.Encoder
	dec    *json.Decoder
	dead   bool
	stderr *cappedBuffer
}

var _ knowledge.Reranker = (*Client)(nil)

type request struct {
	Query   string `json:"query"`
	Passage string `json:"passage"`
}

type reply struct {
	Score     float64 `json:"score"`
	Truncated bool    `json:"truncated,omitempty"`
	Err       string  `json:"err,omitempty"`
}

// NewClient spawns scd-rerank with the provisioned, pinned artifacts and connects over stdin/stdout.
func NewClient(bin, ortLib, model, tokenizer Pinned) (*Client, error) {
	c := &Client{bin: bin, ortLib: ortLib, model: model, tokenizer: tokenizer}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.spawnLocked(); err != nil {
		return nil, err
	}
	return c, nil
}

// spawnLocked (re)starts the helper and rebuilds the codecs. The caller holds c.mu. Re-verifies every
// artifact's content against the digest pinned at construction BEFORE exec'ing anything — identical
// posture to services/entail/client.go's own spawnLocked.
func (c *Client) spawnLocked() error {
	for _, a := range []Pinned{c.bin, c.ortLib, c.model, c.tokenizer} {
		got, err := sha256NoFollow(a.Path)
		if err != nil {
			return fmt.Errorf("rerank artifact %q: %w", a.Path, err)
		}
		if got != a.SHA256 {
			return fmt.Errorf("rerank artifact %q: digest mismatch on (re)spawn (have %s, want %s)", a.Path, got, a.SHA256)
		}
	}
	cmd := exec.Command(c.bin.Path, "--ort-lib", c.ortLib.Path, "--model", c.model.Path, "--tokenizer", c.tokenizer.Path)
	// NOT os.Stderr — same 24SPILL-P6 residual services/entail's client avoids: scd-rerank is handed query
	// and corpus-chunk-derived passage text, so anything it writes on a tokenizer or runtime error is
	// mission-derived by core/opaque's own definition. Captured to a bounded buffer instead.
	stderr := &cappedBuffer{max: stderrCap}
	cmd.Stderr = stderr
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
	c.cmd = cmd
	c.stdin = stdin
	c.enc = json.NewEncoder(stdin)
	c.dec = json.NewDecoder(bufio.NewReader(stdout))
	c.dead = false
	c.stderr = stderr
	return nil
}

func (c *Client) markDeadLocked() {
	c.killLocked()
	c.dead = true
}

func (c *Client) killLocked() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

// Score relays one (query, passage) to the helper and returns its relevance score. Respawns a dead helper
// first, enforces ctx as a deadline, and fails CLOSED on every transport error — identical control flow
// to services/entail/client.go's Entails, adapted for the score-only reply shape. Requests are serialised
// — a reranker call is millisecond-fast, so a single helper suffices even scoring a whole fused shortlist
// sequentially.
func (c *Client) Score(ctx context.Context, query, passage string) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dead {
		if err := c.spawnLocked(); err != nil {
			return 0, fmt.Errorf("scd-rerank respawn: %w", err)
		}
	}

	if err := c.enc.Encode(request{Query: query, Passage: passage}); err != nil {
		c.markDeadLocked()
		return 0, err
	}

	type result struct {
		r   reply
		err error
	}
	dec := c.dec
	done := make(chan result, 1)
	go func() {
		var r reply
		err := dec.Decode(&r)
		done <- result{r, err}
	}()
	select {
	case <-ctx.Done():
		c.markDeadLocked()
		return 0, ctx.Err()
	case res := <-done:
		if res.err != nil {
			stderr := c.stderr.Bytes()
			c.markDeadLocked()
			return 0, hostFailure(fmt.Sprintf("the scd-rerank process's reply channel failed: %v", res.err), stderr)
		}
		if res.r.Truncated {
			// Not a sentinel like grounding.ErrWouldTruncate — rerank has no fallback-premise caller to
			// retry with a shorter passage the way the veto's parent-child arc does. A truncated score is
			// reported as an ordinary error; RerankAndTrim's caller decides what a candidate it cannot
			// score means for that candidate (today: it degrades to the fused order for the whole shortlist
			// rather than partially reordering around a hole).
			return 0, fmt.Errorf("scd-rerank: passage too long for the reranker's window — refused rather than scoring a partial read")
		}
		if res.r.Err != "" {
			return 0, hostFailure("the scd-rerank process reported a scoring failure", []byte(res.r.Err))
		}
		return res.r.Score, nil
	}
}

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

const stderrCap = 16 * 1024

// cappedBuffer is services/entail/client.go's own type, duplicated rather than shared — same reasoning as
// that package's own choice not to share hostFailure with services/guard (gates/durable-channel's census
// is per-package; a shared home would move both packages into a class neither is meant to enter).
type cappedBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (w *cappedBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.max - len(w.buf); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		w.buf = append(w.buf, p[:room]...)
	}
	return len(p), nil
}

func (w *cappedBuffer) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]byte, len(w.buf))
	copy(out, w.buf)
	return out
}

// rerankHostError is how this package reports a failure whose cause is bytes the scd-rerank CHILD sent —
// mirrors services/entail's entailHostError exactly, same reasoning: scd-rerank is handed query and
// corpus-chunk-derived text, so its stderr or reported "err" field is mission-derived.
type rerankHostError struct {
	op  string
	raw opaque.Ref
}

func (e *rerankHostError) Error() string { return fmt.Sprintf("scd-rerank: %s: %v", e.op, e.raw) }

func hostFailure(op string, raw []byte) error {
	return &rerankHostError{op: op, raw: opaque.Wrap(string(raw))}
}
