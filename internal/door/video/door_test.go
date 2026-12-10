package video

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"brain/internal/obs"
	"brain/internal/testharness"
)

// TestBuildFFmpegArgs_NeverPublishes is the unit-test companion to scripts/gate-prd3.sh's static
// grep: it inspects the ACTUAL argv this package would hand to exec.Command, with no process
// execution, and fails if anything publish-shaped appears — a second line of defence against the
// exact mutant REVIEW-BRIEF.md names (D1: "the video door sends an RTSP ANNOUNCE after PLAY").
func TestBuildFFmpegArgs_NeverPublishes(t *testing.T) {
	args := buildFFmpegArgs("rtsp://example.invalid:8554/patrol-1", 1920, 1080, 5)
	if hits := publishShapedArgs(args); len(hits) > 0 {
		t.Fatalf("buildFFmpegArgs produced publish-shaped argv: %v (full argv: %v)", hits, args)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-i rtsp://example.invalid:8554/patrol-1") {
		t.Fatalf("argv does not use the URL as -i input: %v", args)
	}
}

func publishShapedArgs(args []string) []string {
	var hits []string
	forbidden := []string{"ANNOUNCE", "RECORD", "-listen", "srt://"}
	for _, a := range args {
		for _, f := range forbidden {
			if strings.Contains(a, f) {
				hits = append(hits, a)
			}
		}
	}
	urlCount := 0
	for _, a := range args {
		if strings.Contains(a, "://") {
			urlCount++
		}
	}
	if urlCount > 1 {
		hits = append(hits, "more than one URL in argv")
	}
	return hits
}

// memBlobStore is a trivial in-memory BlobStore for tests that do not need a real sealed store.
type memBlobStore struct {
	mu   sync.Mutex
	blob map[string][]byte
}

func newMemBlobStore() *memBlobStore { return &memBlobStore{blob: map[string][]byte{}} }

func (m *memBlobStore) PutBlob(_ context.Context, evidenceID, _ string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blob[evidenceID] = append([]byte(nil), data...)
	return nil
}

func (m *memBlobStore) get(evidenceID string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.blob[evidenceID]
	return b, ok
}

// driveScenarioThroughDoor runs the full in-process pipeline (detector double -> tracker ->
// geo-registration -> evidence assembly) over every frame of the synthetic scenario, exactly the
// way runFFmpeg's frame loop would, but without spawning ffmpeg or any network — processFrame is
// the REAL, unmodified code under test; only the frame source is synthetic (this is G-VID-1/2/7's
// hermetic path, mirroring gate-phase2/3's doubles).
func driveScenarioThroughDoor(t *testing.T, sc testharness.VideoScenario) (*Door, *memBlobStore, []obs.Input) {
	t.Helper()
	store := newMemBlobStore()
	d := New(Config{
		StreamID: sc.StreamID, Width: sc.Width, Height: sc.Height, FPS: float64(sc.FPS),
		DetectRate: float64(sc.FPS), MaxTrackAgeFrames: 15, IoUThreshold: 0.2, MaxCentroidDist: 40,
		Detector: testharness.NewDetectorDouble(sc), ModelName: "ground-truth-double", GroundElevM: sc.GroundElevM,
	})

	var items []obs.Input
	done := make(chan struct{})
	go func() {
		for it := range d.Items {
			items = append(items, it)
		}
		close(done)
	}()

	ctx := context.Background()
	fakeFrame := make([]byte, sc.Width*sc.Height*3)
	for _, fg := range sc.Frames {
		// Feed this frame's KLV straight into the tracker's correlation state, exactly as
		// runKLVListener would after a successful decode — the scenario's own pose, re-encoded
		// and re-decoded through the REAL product KLV codec, not handed in as a struct, so a
		// codec bug would show up here too.
		raw := testharness.EncodeKLV(fg.Pose)
		payload, err := DecodeKLV(raw)
		if err != nil {
			t.Fatalf("frame %d: decode scenario KLV: %v", fg.Frame, err)
		}
		payload.StreamID = sc.StreamID
		d.recordKLV(payload)

		d.processFrame(ctx, store, fg.Frame, fakeFrame)
	}
	close(d.Items)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out draining Items")
	}
	return d, store, items
}

func TestDoor_GeoRegistrationWithinTolerance(t *testing.T) {
	sc := testharness.GenerateVideoScenario()
	_, _, items := driveScenarioThroughDoor(t, sc)

	var errs []float64
	checked := 0
	for _, it := range items {
		if it.Lane != obs.LaneDetection {
			continue
		}
		var p obs.DetectionPayload
		if err := json.Unmarshal(it.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p.Geo == nil {
			t.Errorf("frame %d track %s: no geo projection at all", p.Frame, p.TrackID)
			continue
		}
		// Ground truth for this exact vehicle/frame: the detector double returns the scenario's
		// own box verbatim, so the matching vehicle is whichever one's box centre is closest in
		// PIXEL space (both vehicles share the label "car" — matching by label alone would pick
		// the wrong one whenever both are visible on the same frame).
		fg := sc.Frames[p.Frame]
		var truth *testharness.VehicleGroundTruth
		bestPixelDist := math.MaxFloat64
		for i := range fg.Vehicles {
			v := fg.Vehicles[i]
			if v.Occluded || !v.Visible {
				continue
			}
			d := math.Hypot(v.CX-p.Box.CX, v.CY-p.Box.CY)
			if d < bestPixelDist {
				bestPixelDist, truth = d, &v
			}
		}
		if truth == nil || bestPixelDist > 0.01 {
			t.Errorf("frame %d track %s: no ground-truth vehicle matches this detection's box (best pixel dist %.2f)", p.Frame, p.TrackID, bestPixelDist)
			continue
		}
		distM := haversineM(p.Geo.Lat, p.Geo.Lon, truth.Lat, truth.Lon)
		errs = append(errs, distM)
		checked++
		if distM > 15 {
			t.Errorf("frame %d track %s: geo error %.1fm exceeds 15m (reported err_m=%.1f)", p.Frame, p.TrackID, distM, p.Geo.ErrM)
		}
	}
	if checked == 0 {
		t.Fatal("no geo-registered detections were checked at all")
	}
	t.Logf("checked %d detections; error distribution: %v", checked, errs)
}

// TestDoor_TrackPersistsThroughOcclusion is G-VID-2 against the real pipeline: each ground-truth
// vehicle (matched by pixel position, not label — both share "car") must map to exactly ONE
// track ID across the whole clip, including BRAVO 2's 2-second occlusion, and no extra tracks are
// created.
func TestDoor_TrackPersistsThroughOcclusion(t *testing.T) {
	sc := testharness.GenerateVideoScenario()
	_, _, items := driveScenarioThroughDoor(t, sc)

	// groundTruthID assigns each detection to whichever ground-truth vehicle its box matches —
	// independent of the tracker's own ID, which is exactly what this test must check against.
	groundTruthID := func(frame int, box obs.Box) string {
		fg := sc.Frames[frame]
		best, bestDist := "", math.MaxFloat64
		for _, v := range fg.Vehicles {
			if v.Occluded || !v.Visible {
				continue
			}
			d := math.Hypot(v.CX-box.CX, v.CY-box.CY)
			if d < bestDist {
				bestDist, best = d, v.ID
			}
		}
		return best
	}

	trackIDsFor := map[string]map[string]bool{} // ground-truth vehicle ID -> set of tracker IDs seen
	for _, it := range items {
		if it.Lane != obs.LaneDetection {
			continue
		}
		var p obs.DetectionPayload
		if err := json.Unmarshal(it.Payload, &p); err != nil {
			t.Fatal(err)
		}
		gtID := groundTruthID(p.Frame, p.Box)
		if gtID == "" {
			t.Errorf("frame %d: detection does not match any ground-truth vehicle", p.Frame)
			continue
		}
		if trackIDsFor[gtID] == nil {
			trackIDsFor[gtID] = map[string]bool{}
		}
		trackIDsFor[gtID][p.TrackID] = true
		t.Logf("frame=%d gt=%s track=%s box=%+v", p.Frame, gtID, p.TrackID, p.Box)
	}

	if len(trackIDsFor) != len(testharness.Patrol) {
		t.Fatalf("got detections for %d distinct vehicles, want %d", len(trackIDsFor), len(testharness.Patrol))
	}
	for gtID, trackSet := range trackIDsFor {
		if len(trackSet) != 1 {
			t.Errorf("ground-truth vehicle %s mapped to %d distinct track IDs (want exactly 1): %v", gtID, len(trackSet), trackSet)
		}
	}

	// No extra tracks: the total number of distinct tracker IDs across the whole clip must equal
	// the number of ground-truth vehicles.
	allTrackIDs := map[string]bool{}
	for _, set := range trackIDsFor {
		for id := range set {
			allTrackIDs[id] = true
		}
	}
	if len(allTrackIDs) != len(testharness.Patrol) {
		t.Errorf("got %d distinct track IDs total, want %d (no extra tracks)", len(allTrackIDs), len(testharness.Patrol))
	}
}

// haversineM is a standalone great-circle distance, independent of internal/door/video's own
// flat-earth arithmetic — the gate test's error measurement should not share a formula with the
// code it is checking.
func haversineM(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	p1, p2 := deg2rad(lat1), deg2rad(lat2)
	dp := deg2rad(lat2 - lat1)
	dl := deg2rad(lon2 - lon1)
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
