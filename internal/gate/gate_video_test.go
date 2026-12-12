// Phase-4 video-lane gates (G-VID-1..7). G-VID-1/2/4/7 are hermetic: they drive the REAL,
// unmodified internal/door/video code (Door.ProcessFrame/RecordKLV, the real Tracker, the real
// Geocoded, the real KLV codec) over internal/testharness.GenerateVideoScenario and
// testharness.DetectorDouble — no ffmpeg, no network, mirroring gate-phase2/3's doubles. G-VID-5
// is hermetic against services/detect. G-VID-3's static half (TestGateVID3_FFmpegArgsNeverPublish,
// below) is hermetic too; its LIVE half (a real ffmpeg RTSP session against a real brain-mediamtx
// container) is TestLiveVID3_RealFFmpegNeverSendsPublishMethods in gate_video_live_test.go — kept
// in a separate file and named so it does NOT match this file's own `-run 'TestGateVID'`
// invocation (Makefile's gate-phase4 target runs it separately, via scripts/gate-video-live.sh,
// which brings the container up first). G-VID-6 also needs a live container plus real model/
// library files on disk — an environment precondition, the same way G-VOX-6 needed whisper-cli
// and a fetched model.
package gate

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"brain/internal/door/video"
	"brain/internal/obs"
	"brain/internal/testharness"
	"brain/services/detect"
)

// memBlobStore is a trivial in-memory video.BlobStore for hermetic gate tests.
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

// driveVideoScenario runs the synthetic clip's ground truth through the REAL
// internal/door/video.Door (detector double -> real tracker -> real geo-registration -> real
// evidence assembly), with each frame's KLV re-encoded and re-decoded through the REAL product
// KLV codec first — the same hermetic shape gate-phase2/3's doubles use, extended here because
// video has no live socket for a double to stand behind; it stands behind the Detector interface
// instead.
func driveVideoScenario(t *testing.T) (testharness.VideoScenario, *memBlobStore, []obs.Input) {
	t.Helper()
	sc := testharness.GenerateVideoScenario()
	store := newMemBlobStore()
	d := video.New(video.Config{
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
		raw := testharness.EncodeKLV(fg.Pose)
		payload, err := video.DecodeKLV(raw)
		if err != nil {
			t.Fatalf("frame %d: decode scenario KLV: %v", fg.Frame, err)
		}
		payload.StreamID = sc.StreamID
		d.RecordKLV(payload)
		d.ProcessFrame(ctx, store, fg.Frame, fakeFrame)
	}
	close(d.Items)
	<-done
	return sc, store, items
}

func detectionPayloads(t *testing.T, items []obs.Input) []obs.DetectionPayload {
	t.Helper()
	var out []obs.DetectionPayload
	for _, it := range items {
		if it.Lane != obs.LaneDetection {
			continue
		}
		var p obs.DetectionPayload
		if err := json.Unmarshal(it.Payload, &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// groundTruthVehicle returns whichever ground-truth vehicle on frame's own box is closest in
// PIXEL space to box — the detector double returns the scenario's own box verbatim, so this is
// an exact match, not a heuristic. Both vehicles share the label "car", so matching by label
// alone would pick the wrong one whenever both are visible on the same frame.
func groundTruthVehicle(fg testharness.FrameGroundTruth, box obs.Box) (testharness.VehicleGroundTruth, bool) {
	best, bestDist := testharness.VehicleGroundTruth{}, math.MaxFloat64
	found := false
	for _, v := range fg.Vehicles {
		if v.Occluded || !v.Visible {
			continue
		}
		d := math.Hypot(v.CX-box.CX, v.CY-box.CY)
		if d < bestDist {
			bestDist, best, found = d, v, true
		}
	}
	return best, found
}

// haversineM is a standalone great-circle distance, independent of internal/door/video's own
// flat-earth arithmetic — this gate's error measurement must not share a formula with the code
// it is checking.
func haversineM(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	p1, p2 := toRad(lat1), toRad(lat2)
	dp := toRad(lat2 - lat1)
	dl := toRad(lon2 - lon1)
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// TestGateVID1_GeoRegistrationWithinTolerance: with the detector double, every geo-registered
// detection is within 15m of its ground-truth position (report the error distribution).
func TestGateVID1_GeoRegistrationWithinTolerance(t *testing.T) {
	sc, _, items := driveVideoScenario(t)
	dets := detectionPayloads(t, items)
	if len(dets) == 0 {
		t.Fatal("no detections at all")
	}

	var errs []float64
	for _, p := range dets {
		if p.Geo == nil {
			t.Errorf("frame %d track %s: no geo projection", p.Frame, p.TrackID)
			continue
		}
		truth, ok := groundTruthVehicle(sc.Frames[p.Frame], p.Box)
		if !ok {
			t.Errorf("frame %d track %s: no ground-truth vehicle matches this detection's box", p.Frame, p.TrackID)
			continue
		}
		distM := haversineM(p.Geo.Lat, p.Geo.Lon, truth.Lat, truth.Lon)
		errs = append(errs, distM)
		if distM > 15 {
			t.Errorf("frame %d track %s: geo error %.2fm exceeds 15m (reported err_m=%.1f)", p.Frame, p.TrackID, distM, p.Geo.ErrM)
		}
	}

	var sum, max float64
	for _, e := range errs {
		sum += e
		if e > max {
			max = e
		}
	}
	t.Logf("checked %d detections: mean error %.3fm, max error %.3fm", len(errs), sum/float64(len(errs)), max)
}

// TestGateVID2_TrackPersistsThroughOcclusion: each ground-truth vehicle maps to exactly one
// track ID across the whole clip, including the 2s occlusion; no extra tracks.
func TestGateVID2_TrackPersistsThroughOcclusion(t *testing.T) {
	sc, _, items := driveVideoScenario(t)
	dets := detectionPayloads(t, items)

	trackIDsFor := map[string]map[string]bool{} // ground-truth vehicle ID -> tracker IDs seen
	for _, p := range dets {
		fg := sc.Frames[p.Frame]
		truth, ok := groundTruthVehicle(fg, p.Box)
		if !ok {
			t.Errorf("frame %d: detection does not match any ground-truth vehicle", p.Frame)
			continue
		}
		if trackIDsFor[truth.ID] == nil {
			trackIDsFor[truth.ID] = map[string]bool{}
		}
		trackIDsFor[truth.ID][p.TrackID] = true
	}

	if len(trackIDsFor) != len(testharness.Patrol) {
		t.Fatalf("got detections for %d distinct vehicles, want %d", len(trackIDsFor), len(testharness.Patrol))
	}
	allTrackIDs := map[string]bool{}
	for gtID, trackSet := range trackIDsFor {
		if len(trackSet) != 1 {
			t.Errorf("ground-truth vehicle %s mapped to %d distinct track IDs (want exactly 1): %v", gtID, len(trackSet), trackSet)
		}
		for id := range trackSet {
			allTrackIDs[id] = true
		}
	}
	if len(allTrackIDs) != len(testharness.Patrol) {
		t.Errorf("got %d distinct track IDs total, want %d (no extra tracks)", len(allTrackIDs), len(testharness.Patrol))
	}
}

// TestGateVID3_FFmpegArgsNeverPublish is G-VID-3's static-equivalent dynamic check: the exact
// argv internal/door/video ever hands ffmpeg contains exactly one URL (ffmpeg's "-i", always
// input) and no ANNOUNCE/RECORD/-listen/srt:// token anywhere — no process execution, so this
// runs everywhere scripts/gate-prd3.sh's grep does and catches the same shape of regression one
// more way (REVIEW-BRIEF.md mutant D1). The live-container half of G-VID-3 (does ffmpeg's actual
// RTSP session ever SEND an ANNOUNCE/RECORD) is a separate, non-hermetic check —
// ops/phase-4/BUILD-REPORT.md "gate scope".
func TestGateVID3_FFmpegArgsNeverPublish(t *testing.T) {
	args := video.BuildFFmpegArgs("rtsp://example.invalid:8554/patrol-1", 1920, 1080, 5)
	forbidden := []string{"ANNOUNCE", "RECORD", "-listen", "srt://"}
	for _, a := range args {
		for _, f := range forbidden {
			if contains(a, f) {
				t.Errorf("argv contains publish-shaped token %q: %v", f, args)
			}
		}
	}
	urlCount := 0
	for _, a := range args {
		if contains(a, "://") {
			urlCount++
		}
	}
	if urlCount != 1 {
		t.Errorf("argv has %d URLs, want exactly 1 (the -i input): %v", urlCount, args)
	}
}

// TestGateVID4_KLVChecksum: decoded KLV matches the harness's ground truth field by field; a
// packet with a bad checksum is rejected and counted, never repaired.
func TestGateVID4_KLVChecksum(t *testing.T) {
	pose := testharness.KLVPose{
		PTSMillis: 123456, PlatformHeadingDeg: 275.5, PlatformPitchDeg: -3.2, PlatformRollDeg: 1.1,
		SensorLat: 51.0021, SensorLon: -1.7988, SensorAltM: 1200.5,
		SensorHFOVDeg: 40, SensorVFOVDeg: 25,
		SensorRelAzimuthDeg: 10, SensorRelElevationDeg: -60, SensorRelRollDeg: 0,
		FrameCenterLat: 51.0050, FrameCenterLon: -1.8010, FrameCenterElevM: 95,
	}
	got, err := video.DecodeKLV(testharness.EncodeKLV(pose))
	if err != nil {
		t.Fatalf("DecodeKLV: %v", err)
	}
	if !got.ChecksumOK {
		t.Fatal("ChecksumOK = false for a validly encoded packet")
	}
	if got.PTS != pose.PTSMillis {
		t.Errorf("PTS = %d, want %d", got.PTS, pose.PTSMillis)
	}
	const tol = 0.02
	fields := []struct {
		name             string
		got, want, scale float64
	}{
		{"PlatformHeading", got.PlatformHeading, pose.PlatformHeadingDeg, 360},
		{"PlatformPitch", got.PlatformPitch, pose.PlatformPitchDeg, 20},
		{"PlatformRoll", got.PlatformRoll, pose.PlatformRollDeg, 50},
		{"SensorLat", got.SensorLat, pose.SensorLat, 90},
		{"SensorLon", got.SensorLon, pose.SensorLon, 180},
		{"SensorAlt", got.SensorAlt, pose.SensorAltM, 19900},
		{"SensorHFOV", got.SensorHFOV, pose.SensorHFOVDeg, 180},
		{"SensorVFOV", got.SensorVFOV, pose.SensorVFOVDeg, 180},
		{"SensorRelAzimuth", got.SensorRelAzimuth, pose.SensorRelAzimuthDeg, 360},
		{"SensorRelElevation", got.SensorRelElevation, pose.SensorRelElevationDeg, 180},
		{"FrameCenterLat", got.FrameCenterLat, pose.FrameCenterLat, 90},
		{"FrameCenterLon", got.FrameCenterLon, pose.FrameCenterLon, 180},
		{"FrameCenterElv", got.FrameCenterElv, pose.FrameCenterElevM, 19900},
	}
	for _, f := range fields {
		if math.Abs(f.got-f.want) > tol*f.scale {
			t.Errorf("%s = %v, want %v (tol %v)", f.name, f.got, f.want, tol*f.scale)
		}
	}
	foundTag5 := false
	for _, tag := range got.AllTags {
		if tag.Tag == 5 { // Platform Heading Angle — checked here by its MISB tag number, not an
			foundTag5 = true // unexported constant, since this test lives outside internal/door/video
		}
	}
	if !foundTag5 {
		t.Error("AllTags does not contain tag 5 (platform heading) that was encoded — unknown/known tags must all be kept")
	}

	badPose := testharness.KLVPose{PTSMillis: 1, PlatformHeadingDeg: 90}
	if _, err := video.DecodeKLV(testharness.EncodeKLVBadChecksum(badPose)); err == nil {
		t.Fatal("a bad-checksum packet was not rejected")
	}
}

// TestGateVID5_WrongDigestRefused: a wrong-digest detector model is refused at load.
func TestGateVID5_WrongDigestRefused(t *testing.T) {
	ortLib, _ := videoTestArtifactPaths(t)
	bin := buildRFDETRHelper(t)
	_, err := detect.NewClient(bin, detect.Pinned{Path: ortLib, SHA256: sha256OfFile(t, ortLib)},
		detect.Pinned{Path: ortLib, SHA256: "0000000000000000000000000000000000000000000000000000000000000000"}, "rfdetr-nano", "")
	if err == nil {
		t.Fatal("expected a digest-mismatch error, got nil")
	}
}

func buildRFDETRHelper(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "rfdetr")
	repoRoot := filepath.Dir(findRepoFile(t, "go.mod"))
	cmd := exec.Command("go", "build", "-o", bin, "brain/cmd/rfdetr")
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/rfdetr: %v\n%s", err, out)
	}
	return bin
}

func videoTestArtifactPaths(t *testing.T) (ortLib, model string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	ortLib = filepath.Join(home, ".brain", "models", "libonnxruntime.1.29.0.dylib")
	model = filepath.Join(home, ".brain", "models", "rfdetr-nano.onnx")
	if _, err := os.Stat(ortLib); err != nil {
		t.Skipf("ONNX Runtime not present at %s: %v", ortLib, err)
	}
	if _, err := os.Stat(model); err != nil {
		t.Skipf("RF-DETR model not present at %s (fetch per ops/phase-4/BUILD-REPORT.md): %v", model, err)
	}
	return ortLib, model
}

// TestGateVID7_EvidenceCitationResolves: every detection cites a track evidence ID that resolves
// to a stored keyframe belonging to the SAME track that cites it, and to KLV within the frame's
// time window. Strengthened in phase-4 round 2 (REVIEW.md finding 1 — a real evidence-ID
// collision across two distinct tracks that shared a start frame) with two checks a resolves-to-
// SOMETHING check alone cannot catch:
//   - no evidence ID is ever cited by more than one distinct track (the reviewer's own collision
//     probe, run here on every gate invocation rather than by hand);
//   - the cited ID is independently re-derived from THIS track's own (stream, trackID, first
//     frame) and must match exactly — not merely "looks like a track ID" — which fails loudly if
//     a future change reverts to a key that ignores trackID (round-1's actual bug) or otherwise
//     drifts from obs.EvidenceIDForTrack's contract.
func TestGateVID7_EvidenceCitationResolves(t *testing.T) {
	sc, store, items := driveVideoScenario(t)
	dets := detectionPayloads(t, items)
	if len(dets) == 0 {
		t.Fatal("no detections at all")
	}

	var klvByPTS []obs.KLVPayload
	for _, it := range items {
		if it.Lane != obs.LaneKLV {
			continue
		}
		var p obs.KLVPayload
		if err := json.Unmarshal(it.Payload, &p); err != nil {
			t.Fatal(err)
		}
		klvByPTS = append(klvByPTS, p)
	}
	if len(klvByPTS) == 0 {
		t.Fatal("no KLV observations at all")
	}

	// firstFrameOf[trackID] is that track's own first-seen frame, observed independently from the
	// emitted detections themselves (not read off any field this test is meant to be checking) —
	// Door processes frames in increasing order, so a track's first appearance IN OUTPUT ORDER is
	// its first frame, the same value Tracker.Update records as firstFrame when the track began.
	firstFrameOf := map[string]int{}
	for _, p := range dets {
		if _, seen := firstFrameOf[p.TrackID]; !seen {
			firstFrameOf[p.TrackID] = p.Frame
		}
	}

	evIDTracks := map[string]map[string]bool{} // evidence ID -> set of distinct trackIDs citing it
	frameDurMs := int64(1000 / sc.FPS)
	for _, p := range dets {
		if p.TrackEvID == "" {
			t.Errorf("frame %d track %s: no track evidence ID cited", p.Frame, p.TrackID)
			continue
		}
		if evIDTracks[p.TrackEvID] == nil {
			evIDTracks[p.TrackEvID] = map[string]bool{}
		}
		evIDTracks[p.TrackEvID][p.TrackID] = true

		want := obs.EvidenceIDForTrack(p.StreamID, p.TrackID, firstFrameOf[p.TrackID], firstFrameOf[p.TrackID])
		if p.TrackEvID != want {
			t.Errorf("frame %d track %s: cited evidence ID %q, want %q (derived from this track's own first frame %d)",
				p.Frame, p.TrackID, p.TrackEvID, want, firstFrameOf[p.TrackID])
		}

		if _, ok := store.get(p.TrackEvID); !ok {
			t.Errorf("frame %d track %s: cited evidence ID %q has no stored keyframe", p.Frame, p.TrackID, p.TrackEvID)
		}
		found := false
		for _, k := range klvByPTS {
			if abs64(k.PTS-p.PTS) <= frameDurMs {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("frame %d track %s: no KLV observation within this frame's time window (pts=%d)", p.Frame, p.TrackID, p.PTS)
		}
	}

	for evID, tracks := range evIDTracks {
		if len(tracks) > 1 {
			t.Errorf("evidence ID %q is shared by %d DISTINCT tracks (collision): %v", evID, len(tracks), tracks)
		}
	}
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
