//go:build bakeoff

// This file is a scratch measurement harness, not a gate: it is excluded from every ordinary
// `go test`/`go vet`/`make gate-phaseN` run by the "bakeoff" build tag (phase-6 round-4 brief,
// Step 0 — "goes behind a build tag or an explicit -run so it never runs in a gate") and run by
// hand only: `go test -tags bakeoff ./internal/gate/... -run TestBakeoffScratch -v`.
package gate

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"brain/internal/analyst"
	"brain/internal/door/video"
	"brain/internal/fuse"
	"brain/internal/obs"
	"brain/internal/report"
	"brain/internal/voice"
)

// buildAUAIRStoreWithFusedInsight mirrors buildBridgeStoreWithFusedInsight, but for the AU-AIR
// demo scenario (TestGateFUS6_AUAIRDemoScenario's own fixture, replicated here rather than
// imported since that test builds everything inline). Skips if the dataset is not staged.
func buildAUAIRStoreWithFusedInsight(t *testing.T) (store *obs.Store, fusedEvID string, callTime time.Time) {
	t.Helper()
	ann, _ := findAUAIRDemoAnnotation(t)
	ctx := context.Background()
	store = openStore(t)
	callTime = time.Date(2026, 12, 8, 6, 4, 30, 0, time.UTC)

	heading := math.Mod(ann.AnglePsi*180/math.Pi, 360)
	if heading < 0 {
		heading += 360
	}
	klv := obs.KLVPayload{
		StreamID: "au-air-1", ChecksumOK: true,
		PlatformHeading: heading, PlatformPitch: ann.AngleTheta * 180 / math.Pi, PlatformRoll: ann.AnglePhi * 180 / math.Pi,
		SensorLat: ann.Latitude, SensorLon: ann.Longitude, SensorAlt: ann.Altitude / 1000.0,
		SensorHFOV: auairDemoHFOVDeg, SensorVFOV: auairDemoVFOVDeg, SensorRelElevation: -90,
	}
	var vehicleBoxes []auairDemoBBox
	for _, b := range ann.BBox {
		if b.Class >= 0 && b.Class < len(auairDemoVehicleClasses) && auairDemoVehicleClasses[b.Class] != "Human" {
			vehicleBoxes = append(vehicleBoxes, b)
		}
	}
	if len(vehicleBoxes) < 2 {
		t.Fatalf("expected at least 2 vehicle boxes, got %d", len(vehicleBoxes))
	}
	for i, b := range vehicleBoxes[:2] {
		box := obs.Box{CX: float64(b.Left) + float64(b.Width)/2, CY: float64(b.Top) + float64(b.Height)/2, W: float64(b.Width), H: float64(b.Height)}
		geo, err := video.Geocoded(klv, box, auairDemoFrameW, auairDemoFrameH, 0)
		if err != nil {
			t.Fatalf("Geocoded: %v", err)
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
			t.Fatal(err)
		}
	}
	cotIn := obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK, TSource: &callTime,
		Position: &obs.Position{Lat: ann.Latitude, Lon: ann.Longitude},
		Producer: obs.Producer{Kind: "wire"}, EvidenceID: obs.EvidenceIDForCoT("BRAIN-TEST-BRAVO2-AUAIR-BAKEOFF", callTime),
		Payload: mustJSON(t, obs.CoTPayload{UID: "BRAIN-TEST-BRAVO2-AUAIR-BAKEOFF", Type: "a-f-G-U-C", How: "m-g", Callsign: "BRAVO 2"}),
	}
	cotObs, err := store.Append(ctx, cotIn)
	if err != nil {
		t.Fatal(err)
	}
	callText := fmt.Sprintf("Control, this is Bravo 2, contact, two vehicles, by the river crossing, grid %.5f %.5f, over.", ann.Latitude, ann.Longitude)
	voiceKey := obs.VoiceKey{Net: "patrol", Channel: "patrol", MumbleUser: "bravo2auairbakeoff", TSource: callTime}
	voiceIn := obs.Input{
		Lane: obs.LaneVoice, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForVoice(voiceKey),
		Payload:    mustJSON(t, obs.VoicePayload{Net: "patrol", Speaker: obs.VoiceSpeaker{MumbleUser: "bravo2auairbakeoff"}, Start: callTime, End: callTime.Add(5 * time.Second)}),
	}
	voiceObs, err := store.Append(ctx, voiceIn)
	if err != nil {
		t.Fatal(err)
	}
	transcriptIn := obs.Input{
		Lane: obs.LaneTranscript, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "model", Capability: "asr"},
		EvidenceID: voice.EvidenceIDForTranscript(voiceKey),
		Payload: mustJSON(t, obs.TranscriptPayload{VoiceObs: voiceObs.EvidenceID, Text: callText, Entities: []obs.Entity{
			{Kind: obs.EntityCount, Text: "two"}, {Kind: obs.EntityEquipment, Text: "vehicles"},
		}}),
	}
	transcriptObs, err := store.Append(ctx, transcriptIn)
	if err != nil {
		t.Fatal(err)
	}
	_ = transcriptObs
	_ = cotObs

	roster := &voice.Roster{Bindings: []voice.Binding{{MumbleUser: "bravo2auairbakeoff", Callsign: "BRAVO 2", CoTUID: "BRAIN-TEST-BRAVO2-AUAIR-BAKEOFF"}}}
	ins, err := fuse.FuseContacts(ctx, store, fuse.DefaultConfig(), roster)
	if err != nil {
		t.Fatalf("FuseContacts: %v", err)
	}
	for _, in := range ins {
		res, err := fuse.EvidenceCheck(ctx, store, in)
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK {
			continue
		}
		if _, err := store.Append(ctx, in); err != nil {
			t.Fatal(err)
		}
		fusedEvID = in.EvidenceID
	}
	if fusedEvID == "" {
		t.Fatal("AU-AIR bakeoff scenario produced no fused_contact insight")
	}
	return store, fusedEvID, callTime
}

type bakeoffStat struct {
	model      string
	scenario   string
	op         string // "ask" or "sitrep"
	elapsed    time.Duration
	nonUnknown int
	totalLines int
	citesFused bool
	err        error
}

func runBakeoff(t *testing.T, model, scenario string, buildStore func(t *testing.T) (*obs.Store, string, time.Time), n int) []bakeoffStat {
	t.Helper()
	client, err := analyst.New(analystEndpoint, model, "")
	if err != nil {
		t.Fatalf("analyst.New(%s): %v", model, err)
	}
	var stats []bakeoffStat
	for i := 0; i < n; i++ {
		store, fusedEvID, callTime := buildStore(t)
		ctx := context.Background()

		start := time.Now()
		askRes, err := analyst.Ask(ctx, store, client, "What do we know about the vehicles at the bridge?",
			[]string{"BRAVO 2"}, nil, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
		elapsed := time.Since(start)
		s := bakeoffStat{model: model, scenario: scenario, op: "ask", elapsed: elapsed, err: err}
		if err == nil {
			s.totalLines = len(askRes.Lines)
			s.nonUnknown = countNonUnknown(askRes.Lines)
			s.citesFused = linesCiteFused(askRes.Lines, fusedEvID)
		}
		stats = append(stats, s)
		t.Logf("[%s/%s/ask #%d] elapsed=%s nonUnknown=%d/%d citesFused=%v err=%v", model, scenario, i+1, elapsed, s.nonUnknown, s.totalLines, s.citesFused, err)

		start = time.Now()
		reportRes, err := analyst.Report(ctx, store, client, report.SITREP, scenario+"-demo",
			[]string{"BRAVO 2"}, nil, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
		elapsed = time.Since(start)
		s2 := bakeoffStat{model: model, scenario: scenario, op: "sitrep", elapsed: elapsed, err: err}
		if err == nil {
			var allLines []analyst.Line
			for _, sec := range reportRes.Sections {
				allLines = append(allLines, sec.Lines...)
				if linesCiteFused(sec.Lines, fusedEvID) {
					s2.citesFused = true
				}
			}
			s2.totalLines = len(allLines)
			s2.nonUnknown = countNonUnknown(allLines)
		}
		stats = append(stats, s2)
		t.Logf("[%s/%s/sitrep #%d] elapsed=%s nonUnknown=%d/%d citesFused=%v err=%v", model, scenario, i+1, elapsed, s2.nonUnknown, s2.totalLines, s2.citesFused, err)
	}
	return stats
}

func countNonUnknown(lines []analyst.Line) int {
	n := 0
	for _, l := range lines {
		if !l.Unknown {
			n++
		}
	}
	return n
}

func TestBakeoffScratch(t *testing.T) {
	if !ollamaReachable(t, analystEndpoint) {
		t.Skip("ollama not reachable")
	}
	models := []string{"qwen3:30b-a3b-instruct-2507-q4_K_M", "qwen3:30b-a3b"}
	var all []bakeoffStat
	for _, m := range models {
		all = append(all, runBakeoff(t, m, "bridge", func(t *testing.T) (*obs.Store, string, time.Time) { return buildBridgeStoreWithFusedInsight(t) }, 5)...)
	}
	for _, m := range models {
		all = append(all, runBakeoff(t, m, "auair", buildAUAIRStoreWithFusedInsight, 5)...)
	}
	for _, s := range all {
		fmt.Printf("BAKEOFF model=%q scenario=%q op=%q elapsed=%s nonUnknown=%d totalLines=%d citesFused=%v err=%v\n",
			s.model, s.scenario, s.op, s.elapsed, s.nonUnknown, s.totalLines, s.citesFused, s.err)
	}
}
