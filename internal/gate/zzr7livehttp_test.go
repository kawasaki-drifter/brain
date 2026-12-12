package gate

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"brain/internal/fuse"
	"brain/internal/obs"
	"brain/internal/sealkey"
	"brain/internal/testharness"
)

// TestZZR7SeedLiveHTTPStore is round-7 BUILDER scratch, not a gate: it seeds a REAL, on-disk,
// software-key-sealed store at a FIXED path (outside t.TempDir, so it survives after this test
// process exits) with the same Bridge scenario shape every earlier round's live-HTTP measurement
// uses (CoT + voice + transcript + two video tracks, fused by the real fuse.FuseContacts, kept
// only if it survives fuse.EvidenceCheck) — anchored to time.Now().Add(-2*time.Minute) so the
// question's own 24h lookback does not reject it. Deleted after use (see BUILD-REPORT.md "Round
// 7" for the live HTTP results this fed); not a committed test.
func TestZZR7SeedLiveHTTPStore(t *testing.T) {
	dir := os.Getenv("BRAIN_R7_SCRATCH_DIR")
	if dir == "" {
		t.Skip("set BRAIN_R7_SCRATCH_DIR to run this scratch seeding step")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	storePath := dir + "/bridge.sealed"
	store, err := obs.Open(storePath, mustSoftwareDEK(t, dir))
	if err != nil {
		t.Fatalf("obs.Open: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	callTime := time.Now().Add(-2 * time.Minute)

	cotIn := obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK,
		Position:   &obs.Position{Lat: testharness.Bridge.Lat, Lon: testharness.Bridge.Lon},
		TSource:    &callTime,
		Producer:   obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForCoT("BRAIN-TEST-BRAVO2", callTime),
		Payload:    mustJSON(t, obs.CoTPayload{UID: "BRAIN-TEST-BRAVO2", Type: "a-f-G-U-C", How: "m-g", Callsign: "BRAVO 2"}),
	}
	if _, err := store.Append(ctx, cotIn); err != nil {
		t.Fatalf("append cot: %v", err)
	}

	voiceKey := obs.VoiceKey{Net: "patrol", Channel: "patrol", MumbleUser: "bravo2", TSource: callTime}
	voiceIn := obs.Input{
		Lane: obs.LaneVoice, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForVoice(voiceKey),
		Payload: mustJSON(t, obs.VoicePayload{
			Net: "patrol", Speaker: obs.VoiceSpeaker{MumbleUser: "bravo2"}, Start: callTime, End: callTime.Add(5 * time.Second),
		}),
	}
	voiceObs, err := store.Append(ctx, voiceIn)
	if err != nil {
		t.Fatalf("append voice: %v", err)
	}

	transcriptIn := obs.Input{
		Lane: obs.LaneTranscript, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "model", Capability: "asr"},
		EvidenceID: "ev:span:patrol/bravo2@" + callTime.UTC().Format("2006-01-02T15:04:05.000Z") + "#0-0",
		Payload: mustJSON(t, obs.TranscriptPayload{
			VoiceObs: voiceObs.EvidenceID, Text: bridgeCallText, Entities: bridgeEntities,
		}),
	}
	if _, err := store.Append(ctx, transcriptIn); err != nil {
		t.Fatalf("append transcript: %v", err)
	}

	trackTime := callTime.Add(10 * time.Second)
	latOff, lonOff := metresToDeg(60, testharness.Bridge.Lat)
	tracks := []struct {
		id       string
		lat, lon float64
	}{
		{"1", testharness.Bridge.Lat + latOff, testharness.Bridge.Lon},
		{"2", testharness.Bridge.Lat, testharness.Bridge.Lon + lonOff},
	}
	for i, tr := range tracks {
		in := obs.Input{
			Lane: obs.LaneDetection, Door: obs.DoorVideo, TSource: &trackTime,
			EvidenceID: obs.EvidenceIDForTrack("bridge-1", tr.id, i, i),
			Producer:   obs.Producer{Kind: "model", Capability: "detect", ModelName: "rfdetr-nano"},
			Payload: mustJSON(t, obs.DetectionPayload{
				StreamID: "bridge-1", Frame: i, Label: "car", Confidence: 0.9,
				TrackID: tr.id, Geo: &obs.GeoPoint{Lat: tr.lat, Lon: tr.lon, ErrM: 5},
				TrackEvID: obs.EvidenceIDForTrack("bridge-1", tr.id, i, i),
			}),
		}
		if _, err := store.Append(ctx, in); err != nil {
			t.Fatalf("append track %d: %v", i, err)
		}
	}

	ins, err := fuse.FuseContacts(ctx, store, fuse.DefaultConfig(), fuseTestRoster)
	if err != nil {
		t.Fatalf("FuseContacts: %v", err)
	}
	fusedEvID := ""
	for _, in := range ins {
		res, err := fuse.EvidenceCheck(ctx, store, in)
		if err != nil {
			t.Fatalf("EvidenceCheck: %v", err)
		}
		if !res.OK {
			continue
		}
		if _, err := store.Append(ctx, in); err != nil {
			t.Fatalf("append fused insight: %v", err)
		}
		fusedEvID = in.EvidenceID
	}
	if fusedEvID == "" {
		t.Fatal("bridge scenario produced no fused_contact insight to seed the store with")
	}
	fmt.Printf("SEEDED store=%s fusedEvID=%s callTime=%s\n", storePath, fusedEvID, callTime.Format(time.RFC3339))
}

// mustSoftwareDEK derives a scratch software DEK the same way sealkey's own dev-software-key path
// does, so braind (run separately with dev_software_key:true against the SAME store path) opens
// identically — one process seeds, a wholly separate process (the real cmd/braind binary) opens
// it afterward, exactly the precedent every earlier round's reviewer used for this same purpose.
func mustSoftwareDEK(t *testing.T, runDir string) []byte {
	t.Helper()
	ks, err := sealkey.Open(runDir, "bridge-demo", true)
	if err != nil {
		t.Fatalf("sealkey.Open: %v", err)
	}
	defer ks.Close()
	dek, err := ks.DEK()
	if err != nil {
		t.Fatalf("DEK: %v", err)
	}
	// Close() (deferred above) zeroizes its own dek slice in place; DEK() returns that SAME
	// underlying array, not a copy, so the caller must copy out before Close() runs.
	out := make([]byte, len(dek))
	copy(out, dek)
	return out
}
