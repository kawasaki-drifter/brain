package video

import (
	"fmt"

	"brain/internal/obs"
)

// Detection is one detector hit on one frame, before tracking has assigned it an identity —
// shared by the real detector client and testharness.DetectorDouble.
type Detection struct {
	Label      string
	Confidence float64
	Box        obs.Box
}

// track is one tracker-maintained identity. Velocity is in pixels/frame, used only to predict
// where an unmatched track's box would be on the NEXT frame so a short gap (the brief's 2-second
// occlusion) still matches by position instead of needing a detection every frame.
type track struct {
	id            string
	label         string
	box           obs.Box
	velocity      obs.Box // CX/CY velocity; W/H velocity is always zero (box size assumed stable)
	lastSeenFrame int
	missedFrames  int
	firstFrame    int
}

// Tracker is a ByteTrack-style tracker: IoU matching between predicted track positions and new
// detections, with a track surviving up to MaxAge frames fully unmatched (the brief's "persistent
// track IDs through short occlusions") before it is dropped — never dropped sooner just because
// one frame produced no matching detection, and never merged with a nearby but distinct track
// (IoUThreshold rejects a match that is not actually a plausible continuation).
type Tracker struct {
	MaxAge       int     // frames a track may go fully unmatched before being dropped
	IoUThreshold float64 // minimum IoU to accept a match

	nextID int
	active []*track
}

// NewTracker returns a Tracker with the given parameters. maxAge must exceed the occlusion
// duration (in frames) the caller expects to track through, or the track is dropped and
// reassigned a new ID on reappearance (G-VID-2 failing by construction) — this constructor does
// not guess a safe default because the right value is a property of the STREAM's fps, not of
// this package.
func NewTracker(maxAge int, iouThreshold float64) *Tracker {
	return &Tracker{MaxAge: maxAge, IoUThreshold: iouThreshold}
}

// TrackedDetection is one input Detection plus the track ID the tracker assigned it.
type TrackedDetection struct {
	Detection
	TrackID    string
	FirstFrame int // the track's first frame, for frames-evidence-ID assembly
}

// Update advances the tracker by one frame: predicts every active track's position, greedily
// matches detections to tracks by best IoU (ties broken by input order), starts a new track for
// every unmatched detection, and ages out any track that has gone unmatched for more than MaxAge
// frames. Detections on the SAME frame are matched independently of label — a mislabelled
// single-frame detection still continues its track rather than starting a spurious new one,
// matching ByteTrack's own position-first philosophy.
func (t *Tracker) Update(frame int, dets []Detection) []TrackedDetection {
	predicted := make([]obs.Box, len(t.active))
	for i, tr := range t.active {
		predicted[i] = obs.Box{
			CX: tr.box.CX + tr.velocity.CX,
			CY: tr.box.CY + tr.velocity.CY,
			W:  tr.box.W,
			H:  tr.box.H,
		}
	}

	matchedTrack := make([]bool, len(t.active))
	matchedDet := make([]bool, len(dets))
	out := make([]TrackedDetection, len(dets))

	// Greedy best-IoU-first matching: repeatedly pick the single best remaining (track,
	// detection) pair above threshold, consuming both sides, until no pair clears the threshold.
	for {
		bestI, bestJ, bestIoU := -1, -1, t.IoUThreshold
		for i := range t.active {
			if matchedTrack[i] {
				continue
			}
			for j, d := range dets {
				if matchedDet[j] {
					continue
				}
				iou := boxIoU(predicted[i], d.Box)
				if iou >= bestIoU {
					bestI, bestJ, bestIoU = i, j, iou
				}
			}
		}
		if bestI < 0 {
			break
		}
		matchedTrack[bestI] = true
		matchedDet[bestJ] = true
		tr := t.active[bestI]
		tr.velocity = obs.Box{CX: dets[bestJ].Box.CX - tr.box.CX, CY: dets[bestJ].Box.CY - tr.box.CY}
		tr.box = dets[bestJ].Box
		tr.label = dets[bestJ].Label
		tr.lastSeenFrame = frame
		tr.missedFrames = 0
		out[bestJ] = TrackedDetection{Detection: dets[bestJ], TrackID: tr.id, FirstFrame: tr.firstFrame}
	}

	for i, tr := range t.active {
		if !matchedTrack[i] {
			tr.missedFrames++
		}
	}

	for j, d := range dets {
		if matchedDet[j] {
			continue
		}
		t.nextID++
		nt := &track{
			id:            fmt.Sprintf("t%d", t.nextID),
			label:         d.Label,
			box:           d.Box,
			lastSeenFrame: frame,
			firstFrame:    frame,
		}
		t.active = append(t.active, nt)
		out[j] = TrackedDetection{Detection: d, TrackID: nt.id, FirstFrame: nt.firstFrame}
	}

	kept := t.active[:0]
	for _, tr := range t.active {
		if tr.missedFrames <= t.MaxAge {
			kept = append(kept, tr)
		}
	}
	t.active = kept

	return out
}

// boxIoU is intersection-over-union of two centre+size boxes.
func boxIoU(a, b obs.Box) float64 {
	ax1, ay1, ax2, ay2 := a.CX-a.W/2, a.CY-a.H/2, a.CX+a.W/2, a.CY+a.H/2
	bx1, by1, bx2, by2 := b.CX-b.W/2, b.CY-b.H/2, b.CX+b.W/2, b.CY+b.H/2

	ix1, iy1 := max(ax1, bx1), max(ay1, by1)
	ix2, iy2 := min(ax2, bx2), min(ay2, by2)
	iw, ih := ix2-ix1, iy2-iy1
	if iw <= 0 || ih <= 0 {
		return 0
	}
	inter := iw * ih
	areaA := a.W * a.H
	areaB := b.W * b.H
	union := areaA + areaB - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}
