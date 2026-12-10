// Phase-5 round-2 fix (REVIEW.md finding 3): the rebased AU-AIR demo scenario BUILD-REPORT.md's
// "Rebased demo scenario" section only described on paper was never run before the round-1
// review. This file is a small, self-contained harness that assembles it for real: the REAL
// AU-AIR pose and annotation boxes at frame frame_20190905142119_x_0002836.jpg (the exact frame
// BUILD-REPORT.md names — a Van and a Car near a river crossing), projected through the product's
// own internal/door/video.Geocoded (never invented coordinates), plus a CoT position report and a
// voice transcript for BRAVO 2 at that same instant — then asserts the real FuseContacts produces
// one fused_contact insight citing the transcript, the CoT and both video tracks, and that it
// passes EvidenceCheck.
//
// The dataset is read from ~/.brain/datasets/au-air at run time; nothing from it is committed
// (CLAUDE.md rule 5). This test's own name starts with TestGateFUS so `make gate-phase5`'s
// `go test ./internal/gate/... -run 'TestGateFUS'` already picks it up with no Makefile change.
// When the dataset is not staged, it SKIPS loudly (t.Skip, not a silent pass) naming exactly what
// is missing and where docs/DATA-SOURCES.md says to get it.
package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"brain/internal/door/video"
	"brain/internal/fuse"
	"brain/internal/obs"
	"brain/internal/voice"
)

// auairDemoImageName is the exact frame BUILD-REPORT.md's "Rebased demo scenario" names: frame
// 278 of the chosen window, pts 55.6s, two vehicles (Van, Car) 189px apart.
const auairDemoImageName = "frame_20190905142119_x_0002836.jpg"

const (
	auairDemoFrameW = 1920
	auairDemoFrameH = 1080
	// Camera-angle/FOV assumptions mirror cmd/auairgen's own, recorded assumptions (BUILD-REPORT.md
	// "AU-AIR clip selection"): a nadir-mounted, non-gimbaled camera and the Bebop 2's commonly
	// published undistorted-crop FOV — AU-AIR itself states neither.
	auairDemoHFOVDeg = 70.0
	auairDemoVFOVDeg = 43.0
)

// auairDemoVehicleClasses mirrors annotations.json's categories[] order (cmd/auairgen's own
// auairClasses) — index-matched, never re-derived.
var auairDemoVehicleClasses = []string{"Human", "Car", "Truck", "Van", "Motorbike", "Bicycle", "Bus", "Trailer"}

type auairDemoBBox struct {
	Top, Left, Height, Width int
	Class                    int
}
type auairDemoAnn struct {
	ImageName  string          `json:"image_name"`
	Longitude  float64         `json:"longtitude"`
	Latitude   float64         `json:"latitude"`
	Altitude   float64         `json:"altitude"` // millimetres
	AnglePhi   float64         `json:"angle_phi"`
	AngleTheta float64         `json:"angle_theta"`
	AnglePsi   float64         `json:"angle_psi"`
	BBox       []auairDemoBBox `json:"bbox"`
}
type auairDemoFile struct {
	Annotations []auairDemoAnn `json:"annotations"`
}

// findAUAIRDemoAnnotation loads the real annotations.json from ~/.brain/datasets/au-air and
// returns the one record for auairDemoImageName. t.Skip (loudly, naming the missing path), never
// t.Fatal, when the dataset is not staged — this gate must not fail for an environment
// precondition it cannot itself provide, the same posture gate-phase3/4/5's other live checks
// already take for whisper-cli/RF-DETR/Ollama.
func findAUAIRDemoAnnotation(t *testing.T) (auairDemoAnn, string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("skipped: dataset absent (no home directory: %v)", err)
	}
	datasetDir := filepath.Join(home, ".brain", "datasets", "au-air")
	annPath := filepath.Join(datasetDir, "annotations", "annotations.json")
	imgPath := filepath.Join(datasetDir, "images", auairDemoImageName)

	raw, err := os.ReadFile(annPath)
	if err != nil {
		t.Skipf("skipped: dataset absent (%s not found — stage the real AU-AIR dataset under ~/.brain/datasets/au-air per docs/DATA-SOURCES.md to run the AU-AIR demo scenario gate)", annPath)
	}
	if _, err := os.Stat(imgPath); err != nil {
		t.Skipf("skipped: dataset absent (%s not found)", imgPath)
	}
	var af auairDemoFile
	if err := json.Unmarshal(raw, &af); err != nil {
		t.Fatalf("parsing %s: %v", annPath, err)
	}
	for _, a := range af.Annotations {
		if a.ImageName == auairDemoImageName {
			return a, imgPath
		}
	}
	t.Fatalf("annotation for %s not found in %s — dataset layout changed since this test was written?", auairDemoImageName, annPath)
	return auairDemoAnn{}, "" // unreachable
}

// TestGateFUS6_AUAIRDemoScenario is REVIEW.md finding 3, fixed: the rebased AU-AIR demo scenario,
// actually run (not just described) — see the package doc comment above for the full shape.
func TestGateFUS6_AUAIRDemoScenario(t *testing.T) {
	ann, _ := findAUAIRDemoAnnotation(t)
	ctx := context.Background()
	store := openStore(t)

	callTime := time.Date(2026, 12, 8, 6, 4, 30, 0, time.UTC)

	heading := math.Mod(ann.AnglePsi*180/math.Pi, 360)
	if heading < 0 {
		heading += 360
	}
	klv := obs.KLVPayload{
		StreamID: "au-air-1", ChecksumOK: true,
		PlatformHeading:    heading,
		PlatformPitch:      ann.AngleTheta * 180 / math.Pi,
		PlatformRoll:       ann.AnglePhi * 180 / math.Pi,
		SensorLat:          ann.Latitude,
		SensorLon:          ann.Longitude,
		SensorAlt:          ann.Altitude / 1000.0, // mm -> m
		SensorHFOV:         auairDemoHFOVDeg,
		SensorVFOV:         auairDemoVFOVDeg,
		SensorRelElevation: -90, // nadir mount assumption, mirrors cmd/auairgen
	}

	var vehicleBoxes []auairDemoBBox
	for _, b := range ann.BBox {
		if b.Class >= 0 && b.Class < len(auairDemoVehicleClasses) && auairDemoVehicleClasses[b.Class] != "Human" {
			vehicleBoxes = append(vehicleBoxes, b)
		}
	}
	if len(vehicleBoxes) < 2 {
		t.Fatalf("expected at least 2 vehicle boxes at %s, got %d — dataset changed?", auairDemoImageName, len(vehicleBoxes))
	}

	var wantCited []string
	for i, b := range vehicleBoxes[:2] {
		box := obs.Box{
			CX: float64(b.Left) + float64(b.Width)/2,
			CY: float64(b.Top) + float64(b.Height)/2,
			W:  float64(b.Width), H: float64(b.Height),
		}
		geo, err := video.Geocoded(klv, box, auairDemoFrameW, auairDemoFrameH, 0)
		if err != nil {
			t.Fatalf("video.Geocoded (box %d): %v", i, err)
		}
		trackID := fmt.Sprintf("%d", i+1)
		trackEvID := obs.EvidenceIDForTrack("au-air-1", trackID, i, i)
		in := obs.Input{
			Lane: obs.LaneDetection, Door: obs.DoorVideo, TSource: &callTime, EvidenceID: trackEvID,
			Producer: obs.Producer{Kind: "model", Capability: "detect", ModelName: "rfdetr-nano"},
			Payload: mustJSON(t, obs.DetectionPayload{
				StreamID: "au-air-1", Frame: i, Label: auairDemoVehicleClasses[b.Class], Confidence: 0.9,
				TrackID: trackID, TrackEvID: trackEvID, Box: box,
				Geo: &obs.GeoPoint{Lat: geo.Lat, Lon: geo.Lon, ErrM: geo.ErrM},
			}),
		}
		if _, err := store.Append(ctx, in); err != nil {
			t.Fatalf("append track %d: %v", i, err)
		}
		wantCited = append(wantCited, trackEvID)
	}

	cotIn := obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK, TSource: &callTime,
		Position: &obs.Position{Lat: ann.Latitude, Lon: ann.Longitude},
		Producer: obs.Producer{Kind: "wire"}, EvidenceID: obs.EvidenceIDForCoT("BRAIN-TEST-BRAVO2-AUAIR", callTime),
		Payload: mustJSON(t, obs.CoTPayload{UID: "BRAIN-TEST-BRAVO2-AUAIR", Type: "a-f-G-U-C", How: "m-g", Callsign: "BRAVO 2"}),
	}
	cotObs, err := store.Append(ctx, cotIn)
	if err != nil {
		t.Fatal(err)
	}

	callText := fmt.Sprintf(
		"Control, this is Bravo 2, contact, two vehicles, by the river crossing, grid %.5f %.5f, over.",
		ann.Latitude, ann.Longitude,
	)
	entities := []obs.Entity{
		{Kind: obs.EntityCount, Text: "two"},
		{Kind: obs.EntityEquipment, Text: "vehicles"},
	}
	voiceKey := obs.VoiceKey{Net: "patrol", Channel: "patrol", MumbleUser: "bravo2auair", TSource: callTime}
	voiceIn := obs.Input{
		Lane: obs.LaneVoice, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForVoice(voiceKey),
		Payload: mustJSON(t, obs.VoicePayload{
			Net: "patrol", Speaker: obs.VoiceSpeaker{MumbleUser: "bravo2auair"}, Start: callTime, End: callTime.Add(5 * time.Second),
		}),
	}
	voiceObs, err := store.Append(ctx, voiceIn)
	if err != nil {
		t.Fatal(err)
	}
	transcriptIn := obs.Input{
		Lane: obs.LaneTranscript, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "model", Capability: "asr"},
		EvidenceID: voice.EvidenceIDForTranscript(voiceKey),
		Payload:    mustJSON(t, obs.TranscriptPayload{VoiceObs: voiceObs.EvidenceID, Text: callText, Entities: entities}),
	}
	transcriptObs, err := store.Append(ctx, transcriptIn)
	if err != nil {
		t.Fatal(err)
	}
	wantCited = append(wantCited, transcriptObs.EvidenceID, cotObs.EvidenceID)

	roster := &voice.Roster{Bindings: []voice.Binding{
		{MumbleUser: "bravo2auair", Callsign: "BRAVO 2", CoTUID: "BRAIN-TEST-BRAVO2-AUAIR"},
	}}

	ins, err := fuse.FuseContacts(ctx, store, fuse.DefaultConfig(), roster)
	if err != nil {
		t.Fatalf("FuseContacts: %v", err)
	}
	fused := fusedContactPayloads(t, ins)
	if len(fused) != 1 {
		t.Fatalf("AU-AIR demo scenario: got %d fused_contact insight(s), want exactly 1 (%+v)", len(fused), fused)
	}
	p := fused[0]
	for _, want := range wantCited {
		if !slices.Contains(p.CitedEvidenceIDs, want) {
			t.Errorf("AU-AIR demo fused_contact does not cite %q (wanted: BRAVO 2's transcript, CoT, both video tracks)", want)
		}
	}

	for _, in := range ins {
		res, err := fuse.EvidenceCheck(ctx, store, in)
		if err != nil {
			t.Fatalf("EvidenceCheck: %v", err)
		}
		if !res.OK {
			t.Errorf("AU-AIR demo fused_contact failed its own evidence check: %s", res.Failed)
		}
	}
	t.Logf("AU-AIR demo scenario: text=%q join=%+v cited=%v", p.Text, p.Join, p.CitedEvidenceIDs)
}
