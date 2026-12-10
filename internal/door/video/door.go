// Package video's Door pulls one RTSP stream via an ffmpeg subprocess (phase-4 brief item 2):
// ffmpeg is invoked with exactly one URL, always as its "-i" (input) argument, never as an
// output — there is no function in this package that constructs an output URL, an ANNOUNCE, or
// an SRT publish handshake (scripts/gate-prd3.sh audits this statically; the dynamic gate points
// a real ffmpeg at an instrumented RTSP server and checks what actually arrived).
//
// KLV does not travel inside the same RTSP connection. Two things were tried and ruled out while
// building this phase, both confirmed empirically against the on-box ffmpeg (9.1, homebrew) and
// a real brain-mediamtx container, recorded in ops/phase-4/BUILD-REPORT.md:
//   - SRT, which carries raw MPEG-TS (and so a KLV elementary stream) through unmodified: this
//     ffmpeg build has no libsrt (`ffmpeg -protocols` lists no srt://).
//   - Muxing a generic "data" track alongside H.264 into the SAME RTSP session: ffmpeg's RTSP
//     output muxer only understands audio/video codecs — mapping a data stream either drops it
//     silently or the publish is refused outright (both reproduced).
//
// So KLV is a second, independent UDP channel the harness publishes on its own schedule,
// decoded here by a receive-only listener built on the exact countingUDPConn pattern
// internal/door/tak.Door's multicast listener uses — brain never writes to it, and the wrapper
// exists so a future regression that tried to would be counted, not silently reachable.
package video

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log"
	"net"
	"net/netip"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"brain/internal/obs"
)

// Detector is satisfied by both services/detect.Client (the real RF-DETR subprocess) and
// internal/testharness.DetectorDouble (the ground-truth stand-in) — Door runs identically
// against either.
type Detector interface {
	Detect(ctx context.Context, frameID, w, h int, rgb []byte) ([]obs.Detection, error)
}

// Config is one stream's full configuration.
type Config struct {
	StreamID string
	RTSPURL  string // always ffmpeg's "-i" argument; never constructed as an output
	Width    int
	Height   int
	// FPS is the stream's OWN frame rate (what ffmpeg decodes at and what frame-to-pts
	// arithmetic uses) — not necessarily the detection rate.
	FPS float64
	// DetectRate is how often Detector.Detect is called, in frames per second (phase-4 brief
	// item 4: "default 5 fps per stream"). Must not exceed FPS; 0 means "every decoded frame".
	DetectRate float64
	// KLVListenAddr is a UDP address ("host:port" or ":port") this door listens on for the
	// sidecar KLV channel. "" disables KLV entirely for this stream.
	KLVListenAddr string

	MaxTrackAgeFrames int     // Tracker.MaxAge
	IoUThreshold      float64 // Tracker.IoUThreshold
	MaxCentroidDist   float64 // Tracker.MaxCentroidDist

	Detector      Detector
	ModelName     string
	WeightsDigest string

	// GroundElevM is the ground elevation (metres HAE) this door's geo-registration assumes —
	// flat-earth, per the brief. Callers that know the terrain near their stream's area set it;
	// 0 is the honest "unknown terrain" default (sea level), not a guess at the real value.
	GroundElevM float64

	// StreamStartTime anchors this stream's relative PTS clock to wall-clock time (phase-5 brief,
	// Part B item 1: fusion needs a real time gap between a video track and a voice/CoT
	// observation, and PTS alone is "ms from the stream's own start" — meaningless across lanes).
	// The zero value means "unknown" and leaves TSource nil on every detection/klv observation
	// this door emits, exactly as phase 4 left it — an existing caller that never sets this field
	// (every phase-4 gate test) is unaffected byte-for-byte.
	StreamStartTime time.Time
}

// tSourceForPTS returns StreamStartTime+ptsMs as the observation's t_source, or nil when
// StreamStartTime was never set — never t_receipt (G-OBS-4's rule, extended here since this
// package mints its own TSource rather than reading one off a wire record).
func (d *Door) tSourceForPTS(ptsMs int64) *time.Time {
	if d.cfg.StreamStartTime.IsZero() {
		return nil
	}
	t := d.cfg.StreamStartTime.Add(time.Duration(ptsMs) * time.Millisecond)
	return &t
}

// Stats is the §8/status counter block.
type Stats struct {
	Connected      atomic.Bool
	FramesDecoded  atomic.Int64
	FramesDetected atomic.Int64
	KLVOk          atomic.Int64
	KLVRejected    atomic.Int64
	LastRejection  atomic.Pointer[string]

	// VideoBytesIn/KLVBytesIn are bytes brain has RECEIVED — from ffmpeg's stdout and the KLV
	// UDP socket respectively. There is no "bytes sent" counter here for the RTSP connection:
	// ffmpeg owns that socket, not this package, so this package cannot instrument it from the
	// inside the way internal/door/tak's countingConn instruments a socket this package dials
	// itself. G-VID-3 ("never publish") is enforced by scripts/gate-prd3.sh's static audit of
	// this package's ffmpeg argv construction, PLUS a dynamic gate that points real ffmpeg at an
	// instrumented RTSP double and checks what it actually sent — not by a self-reported counter
	// here, which would have nothing to count against.
	VideoBytesIn atomic.Int64
	KLVBytesIn   atomic.Int64
	// KLVBytesSent must stay 0 for the life of the process (mirrors internal/door/tak's
	// MulticastBytesSent) — nothing in this package ever calls a write-family method on the KLV
	// socket; the wrapper exists so a future regression that tried to would be counted.
	KLVBytesSent atomic.Int64
}

// Door runs one stream's ffmpeg pull, KLV listener, detection, tracking and geo-registration,
// emitting observations on Items.
type Door struct {
	cfg     Config
	Items   chan obs.Input
	Stats   *Stats
	tracker *Tracker

	mu                sync.Mutex
	klvHistory        []obs.KLVPayload  // bounded ring of recently decoded KLV, newest last
	trackKeyframeEvID map[string]string // track ID -> the track evidence ID its keyframe was stored under (minted once, see keyframeEvIDFor)
}

// klvMatchToleranceMs is how far a frame's own PTS may be from a decoded KLV packet's PTS and
// still be considered "the KLV for that frame" (nearestKLV) — wide enough to absorb the harness's
// own UDP send jitter at 5 fps (200ms/frame), narrow enough that a stream with no live KLV at all
// does not silently geo-register against a stale packet from minutes ago.
const klvMatchToleranceMs = 500

// klvHistoryMax bounds klvHistory's size — a stream only ever needs the last few packets to find
// a nearest match; this is not an append-only log (the sealed store is).
const klvHistoryMax = 20

func New(cfg Config) *Door {
	tracker := NewTracker(cfg.MaxTrackAgeFrames, cfg.IoUThreshold)
	tracker.MaxCentroidDist = cfg.MaxCentroidDist
	return &Door{
		cfg:               cfg,
		Items:             make(chan obs.Input, 256),
		Stats:             &Stats{},
		tracker:           tracker,
		trackKeyframeEvID: map[string]string{},
	}
}

// Run starts the ffmpeg pull and (if configured) the KLV listener, and blocks until ctx is
// cancelled.
func (d *Door) Run(ctx context.Context, store BlobStore) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); d.runFFmpeg(ctx, store) }()
	if d.cfg.KLVListenAddr != "" {
		wg.Add(1)
		go func() { defer wg.Done(); d.runKLVListener(ctx) }()
	}
	wg.Wait()
}

// BlobStore is the subset of *obs.Store this package needs — named here so this package does not
// need to import brain/internal/obs's Store concretely just to accept it (and so a test double
// store is trivial to write).
type BlobStore interface {
	PutBlob(ctx context.Context, evidenceID, contentType string, data []byte) error
}

// buildFFmpegArgs is the exact argv this package ever invokes ffmpeg with. It is a pure
// function — no process execution — specifically so a unit test can assert, without running
// ffmpeg at all, that no output URL, ANNOUNCE, RECORD or "-listen 1" flag is ever constructed
// (gate-prd3.sh's dynamic companion; TestBuildFFmpegArgs_NeverPublishes in door_test.go).
func BuildFFmpegArgs(rtspURL string, w, h int, fps float64) []string {
	return []string{
		"-nostdin", "-loglevel", "warning",
		"-rtsp_transport", "tcp",
		"-i", rtspURL, // the ONLY URL this package ever gives ffmpeg, always as input
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-vf", fmt.Sprintf("fps=%g", fps),
		"-s", fmt.Sprintf("%dx%d", w, h),
		"pipe:1",
	}
}

func (d *Door) runFFmpeg(ctx context.Context, store BlobStore) {
	cmd := exec.CommandContext(ctx, "ffmpeg", BuildFFmpegArgs(d.cfg.RTSPURL, d.cfg.Width, d.cfg.Height, d.cfg.FPS)...) // netaudit-allow: the one ffmpeg pull, argv built only by BuildFFmpegArgs (never an output URL)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("video: %s: ffmpeg stdout pipe: %v", d.cfg.StreamID, err)
		return
	}
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		log.Printf("video: %s: ffmpeg start: %v", d.cfg.StreamID, err)
		return
	}
	d.Stats.Connected.Store(true)
	defer d.Stats.Connected.Store(false)

	frameSize := d.cfg.Width * d.cfg.Height * 3
	detectEveryN := 1
	if d.cfg.DetectRate > 0 && d.cfg.FPS > d.cfg.DetectRate {
		detectEveryN = int(d.cfg.FPS/d.cfg.DetectRate + 0.5)
		if detectEveryN < 1 {
			detectEveryN = 1
		}
	}

	buf := make([]byte, frameSize)
	for frame := 0; ; frame++ {
		if ctx.Err() != nil {
			return
		}
		n, err := io.ReadFull(stdout, buf)
		if err != nil {
			if err != io.EOF && err != io.ErrUnexpectedEOF && ctx.Err() == nil {
				log.Printf("video: %s: ffmpeg stdout read: %v", d.cfg.StreamID, err)
			}
			return
		}
		d.Stats.VideoBytesIn.Add(int64(n))
		d.Stats.FramesDecoded.Add(1)

		if frame%detectEveryN != 0 || d.cfg.Detector == nil {
			continue
		}
		d.Stats.FramesDetected.Add(1)
		d.ProcessFrame(ctx, store, frame, buf)
	}
}

// ProcessFrame runs one already-decoded frame through detection, tracking and geo-registration,
// emitting any resulting "detection" observations on Items. runFFmpeg calls this for every frame
// it decodes; it is exported so a caller with frames from elsewhere (a committed clip file, or a
// gate test replaying internal/testharness.GenerateVideoScenario without spawning ffmpeg at all)
// drives the exact same code, not a parallel copy of it.
func (d *Door) ProcessFrame(ctx context.Context, store BlobStore, frame int, rgb []byte) {
	dets, err := d.cfg.Detector.Detect(ctx, frame, d.cfg.Width, d.cfg.Height, rgb)
	if err != nil {
		log.Printf("video: %s: detect frame %d: %v", d.cfg.StreamID, frame, err)
		return
	}
	tracked := d.tracker.Update(frame, dets)
	if len(tracked) == 0 {
		return
	}

	ptsMs := int64(0)
	if d.cfg.FPS > 0 {
		ptsMs = int64(float64(frame) / d.cfg.FPS * 1000)
	}
	klv := d.nearestKLV(ptsMs)

	for _, td := range tracked {
		trackEvID := d.keyframeEvIDFor(ctx, store, td, rgb)

		payload := obs.DetectionPayload{
			StreamID:      d.cfg.StreamID,
			Frame:         frame,
			PTS:           ptsMs,
			Label:         td.Label,
			Confidence:    td.Confidence,
			Box:           td.Box,
			TrackID:       td.TrackID,
			ModelName:     d.cfg.ModelName,
			WeightsDigest: d.cfg.WeightsDigest,
			TrackEvID:     trackEvID,
		}
		if klv != nil {
			if g, err := Geocoded(*klv, td.Box, d.cfg.Width, d.cfg.Height, d.cfg.GroundElevM); err == nil {
				payload.Geo = &g
			}
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			log.Printf("video: %s: marshal detection: %v", d.cfg.StreamID, err)
			continue
		}
		d.Items <- obs.Input{
			Lane:       obs.LaneDetection,
			Door:       obs.DoorVideo,
			EvidenceID: trackEvID,
			TSource:    d.tSourceForPTS(ptsMs),
			Payload:    raw,
			Producer: obs.Producer{
				Kind: "model", Capability: "detect",
				ModelName: d.cfg.ModelName, WeightsDigest: d.cfg.WeightsDigest, Confidence: td.Confidence,
			},
		}
	}
}

// keyframeEvIDFor returns the TRACK evidence ID every detection of td's track cites
// (obs.EvidenceIDForTrack, keyed by td.TrackID — round-2 fix: this used to be a "frames" ID keyed
// only by stream+first-frame, which a second track starting on the same frame collided on; see
// that function's doc comment for the full stability rule). Minted exactly once per TrackID, on
// its first detection, and cached in trackKeyframeEvID so every later detection on the same track
// — including across an occlusion this tracker survives — cites the identical string, the one the
// keyframe was actually stored under (phase-4 brief item 7, "one JPEG keyframe per track
// segment"; G-VID-7, "every detection cites an evidence ID that resolves to a stored keyframe").
func (d *Door) keyframeEvIDFor(ctx context.Context, store BlobStore, td TrackedDetection, rgb []byte) string {
	d.mu.Lock()
	evID, known := d.trackKeyframeEvID[td.TrackID]
	d.mu.Unlock()
	if known {
		return evID
	}

	evID = obs.EvidenceIDForTrack(d.cfg.StreamID, td.TrackID, td.FirstFrame, td.FirstFrame)
	if jpegBytes, err := encodeJPEG(rgb, d.cfg.Width, d.cfg.Height); err != nil {
		log.Printf("video: %s: encode keyframe for track %s: %v", d.cfg.StreamID, td.TrackID, err)
	} else if err := store.PutBlob(ctx, evID, "image/jpeg", jpegBytes); err != nil {
		// A conflict here (PutBlob refusing to overwrite different bytes under an existing ID)
		// would mean two DISTINCT tracks minted the identical evidence ID — exactly the collision
		// this round's fix closes by construction (trackID is part of the key), so in practice
		// this is store-level corruption or a reused TrackID, not a reachable code path today;
		// logged and counted (Store.BlobConflicts), never silently overwritten either way.
		log.Printf("video: %s: store keyframe for track %s: %v", d.cfg.StreamID, td.TrackID, err)
	}

	d.mu.Lock()
	d.trackKeyframeEvID[td.TrackID] = evID
	d.mu.Unlock()
	return evID
}

// nearestKLV returns the decoded KLV packet whose PTS is closest to ptsMs, or nil when nothing in
// klvHistory is within klvMatchToleranceMs — an honest "no KLV for this frame" rather than
// falling back to whatever the most recent packet happened to be, which could be stale.
func (d *Door) nearestKLV(ptsMs int64) *obs.KLVPayload {
	d.mu.Lock()
	defer d.mu.Unlock()
	var best *obs.KLVPayload
	bestDiff := int64(klvMatchToleranceMs) + 1
	for i := range d.klvHistory {
		diff := d.klvHistory[i].PTS - ptsMs
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			best = &d.klvHistory[i]
		}
	}
	return best
}

// RecordKLV appends payload to klvHistory (trimmed to klvHistoryMax, so a later ProcessFrame can
// find it via nearestKLV) and emits the "klv" observation on Items. runKLVListener calls this
// after every successful decode; exported for the same reason ProcessFrame is — a caller with
// KLV from elsewhere (a committed clip's sidecar file, or a gate test replaying the synthetic
// scenario without a live socket) drives the exact same code, not a parallel copy of it.
func (d *Door) RecordKLV(payload obs.KLVPayload) {
	d.mu.Lock()
	d.klvHistory = append(d.klvHistory, payload)
	if len(d.klvHistory) > klvHistoryMax {
		d.klvHistory = d.klvHistory[len(d.klvHistory)-klvHistoryMax:]
	}
	d.mu.Unlock()

	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	frame := frameForPTS(payload.PTS, d.cfg.FPS)
	d.Items <- obs.Input{
		Lane:       obs.LaneKLV,
		Door:       obs.DoorVideo,
		EvidenceID: obs.EvidenceIDForFrames(d.cfg.StreamID, frame, frame),
		TSource:    d.tSourceForPTS(payload.PTS),
		Payload:    raw,
		Producer:   obs.Producer{Kind: "wire"},
	}
}

// --- KLV sidecar listener ---

// countingUDPConn mirrors internal/door/tak's wrapper exactly: the write-family methods exist
// solely so a future regression calling one is counted (KLVBytesSent) rather than silently
// reaching the wire — nothing in runKLVListener calls any of them.
type countingUDPConn struct {
	udp  *net.UDPConn
	sent *atomic.Int64
}

func (c *countingUDPConn) ReadFromUDP(b []byte) (int, *net.UDPAddr, error) {
	return c.udp.ReadFromUDP(b)
}
func (c *countingUDPConn) Close() error { return c.udp.Close() }
func (c *countingUDPConn) Write(b []byte) (int, error) {
	n, err := c.udp.Write(b) // gate-prd1-allow: counted, see Stats.KLVBytesSent
	c.sent.Add(int64(n))
	return n, err
}
func (c *countingUDPConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	n, err := c.udp.WriteTo(b, addr) // gate-prd1-allow: counted, see Stats.KLVBytesSent
	c.sent.Add(int64(n))
	return n, err
}
func (c *countingUDPConn) WriteToUDP(b []byte, addr *net.UDPAddr) (int, error) {
	n, err := c.udp.WriteToUDP(b, addr) // gate-prd1-allow: counted, see Stats.KLVBytesSent
	c.sent.Add(int64(n))
	return n, err
}
func (c *countingUDPConn) WriteToUDPAddrPort(b []byte, addr netip.AddrPort) (int, error) {
	n, err := c.udp.WriteToUDPAddrPort(b, addr) // gate-prd1-allow: counted, see Stats.KLVBytesSent
	c.sent.Add(int64(n))
	return n, err
}

func (d *Door) runKLVListener(ctx context.Context) {
	addr, err := net.ResolveUDPAddr("udp", d.cfg.KLVListenAddr)
	if err != nil {
		log.Printf("video: %s: klv listen addr %q: %v", d.cfg.StreamID, d.cfg.KLVListenAddr, err)
		return
	}
	raw, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Printf("video: %s: klv listen: %v", d.cfg.StreamID, err)
		return
	}
	conn := &countingUDPConn{udp: raw, sent: &d.Stats.KLVBytesSent}
	defer conn.Close()
	go func() { <-ctx.Done(); conn.Close() }()

	buf := make([]byte, 64*1024)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("video: %s: klv read: %v", d.cfg.StreamID, err)
			return
		}
		d.Stats.KLVBytesIn.Add(int64(n))
		raw := append([]byte(nil), buf[:n]...)
		payload, err := DecodeKLV(raw)
		if err != nil {
			d.Stats.KLVRejected.Add(1)
			msg := err.Error()
			d.Stats.LastRejection.Store(&msg)
			continue
		}
		d.Stats.KLVOk.Add(1)
		payload.StreamID = d.cfg.StreamID
		d.RecordKLV(payload)
	}
}

func frameForPTS(ptsMs int64, fps float64) int {
	if fps <= 0 {
		return 0
	}
	return int(float64(ptsMs) / 1000 * fps)
}

// encodeJPEG wraps a tightly-packed RGB24 buffer (no stride padding) as an image.Image and
// encodes it, with no intermediate image.RGBA copy.
func encodeJPEG(rgb []byte, w, h int) ([]byte, error) {
	img := &rgbImage{pix: rgb, w: w, h: h}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type rgbImage struct {
	pix  []byte
	w, h int
}

func (i *rgbImage) ColorModel() color.Model { return color.RGBAModel }
func (i *rgbImage) Bounds() image.Rectangle { return image.Rect(0, 0, i.w, i.h) }
func (i *rgbImage) At(x, y int) color.Color {
	off := (y*i.w + x) * 3
	if off < 0 || off+2 >= len(i.pix) {
		return color.RGBA{}
	}
	return color.RGBA{R: i.pix[off], G: i.pix[off+1], B: i.pix[off+2], A: 255}
}
