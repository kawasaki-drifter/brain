// Phase-3 voice-lane gates (G-VOX-1..6). All hermetic: internal/testharness.MumbleServerDouble
// stands in for brain-murmur exactly as TAKServerDouble stands in for a TAK server above, so
// `make gate-phase3` needs no live container. The REAL, unmodified internal/door/mumble code
// (Door, Client, countingConn, the segment assembler) runs against the double — only the
// network endpoint is fake; everything these gates check is the production decode/ASR/entity
// path, driven by the same committed testdata/voice/*.ogg the live demo uses.
package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"brain/internal/door/mumble"
	"brain/internal/obs"
	"brain/internal/testharness"
	"brain/internal/voice"
)

type voiceCall struct {
	Index      int      `json:"index"`
	MumbleUser string   `json:"mumble_user"`
	Callsign   string   `json:"callsign"`
	Text       string   `json:"text"`
	Grids      []string `json:"grids"`
	Noisy      bool     `json:"noisy"`
	AudioFile  string   `json:"audio_file"`
}

type voiceScript struct {
	Net   string      `json:"net"`
	Calls []voiceCall `json:"calls"`
}

func loadVoiceScript(t *testing.T) voiceScript {
	t.Helper()
	raw, err := os.ReadFile(findRepoFile(t, "testdata/voice/script.json"))
	if err != nil {
		t.Fatalf("read script.json (run `go run ./cmd/voicegen` first): %v", err)
	}
	var s voiceScript
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("parse script.json: %v", err)
	}
	return s
}

func loadRoster(t *testing.T) *voice.Roster {
	t.Helper()
	r, err := voice.LoadRoster(findRepoFile(t, "testdata/voice/roster.json"))
	if err != nil {
		t.Fatalf("load roster.json: %v", err)
	}
	if len(r.Bindings) == 0 {
		t.Fatalf("roster.json loaded with no bindings — run `go run ./cmd/voicegen` first")
	}
	return r
}

func requireWhisper(t *testing.T) (*voice.Model, *voice.Transcriber) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(home, ".brain", "models", "ggml-large-v3-turbo.bin")
	digest := os.Getenv("BRAIN_ASR_MODEL_SHA256")
	if digest == "" {
		digest = "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69" // ggml-large-v3-turbo.bin, fetched per ops/phase-3/BUILD-REPORT.md
	}
	if _, err := os.Stat(modelPath); err != nil {
		t.Skipf("ASR model not present at %s (fetch per ops/phase-3/BUILD-REPORT.md): %v", modelPath, err)
	}
	model, err := voice.LoadPinnedModel(modelPath, digest)
	if err != nil {
		t.Fatalf("load pinned model: %v", err)
	}
	tr, err := voice.NewTranscriber(model, "en")
	if err != nil {
		t.Skipf("whisper-cli not on PATH: %v", err)
	}
	return model, tr
}

// netResult is one call's outcome, carried between the shared replay helper and each gate.
type netResult struct {
	call      voiceCall
	segment   mumble.VoiceSegment
	asr       *voice.Result
	voiceObs  obs.Input
	transObs  obs.Input
	entities  []obs.Entity
}

// replayNetThroughDoor drives the WHOLE scripted net through one hermetic MumbleServerDouble
// and one real Door, call by call in script order (calls never overlap in the script, so
// segments arrive in the same order), running ASR and entity extraction on each via the real
// pipeline (internal/voice.ProcessSegment). Shared by every G-VOX-1/2/3/4/6 test so the net is
// only replayed once per `go test` invocation.
func replayNetThroughDoor(t *testing.T) ([]netResult, *mumble.Stats, int64) {
	t.Helper()
	script := loadVoiceScript(t)
	roster := loadRoster(t)
	_, tr := requireWhisper(t)

	cert, err := testharness.SelfSignedCert("test-mumble-server")
	if err != nil {
		t.Fatal(err)
	}
	double, err := testharness.StartMumbleServerDouble(cert)
	if err != nil {
		t.Fatal(err)
	}
	defer double.Close()

	acceptErr := make(chan error, 1)
	go func() { acceptErr <- double.Accept() }()

	d := mumble.New(mumble.Config{
		ServerAddr:            double.Addr(),
		InsecureSkipTLSVerify: true,
		Username:              "brain-listener",
		Channels:              []string{"Patrol-Net"},
		Net:                   script.Net,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)

	select {
	case err := <-acceptErr:
		if err != nil {
			t.Fatalf("double accept/handshake: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("double never completed handshake")
	}
	waitFor(t, 5*time.Second, func() bool { return d.PerChannelStats["Patrol-Net"].Connected.Load() })

	// A distinct, stable fake session per Mumble user, announced once — a real server would
	// assign these; this double just needs them to be consistent across a user's several calls.
	sessions := map[string]uint32{}
	var nextSession uint32 = 10
	sessionFor := func(user string) uint32 {
		if s, ok := sessions[user]; ok {
			return s
		}
		sessions[user] = nextSession
		nextSession++
		return sessions[user]
	}

	mediaDir := t.TempDir()
	var results []netResult
	for _, call := range script.Calls {
		raw, err := os.ReadFile(findRepoFile(t, filepath.Join("testdata/voice", call.AudioFile)))
		if err != nil {
			t.Fatalf("call %d: read audio: %v", call.Index, err)
		}
		packets, err := testharness.OggOpusPackets(raw)
		if err != nil {
			t.Fatalf("call %d: extract opus: %v", call.Index, err)
		}

		if err := double.SendTalkSpurt(sessionFor(call.MumbleUser), call.MumbleUser, packets, 2*time.Millisecond); err != nil {
			t.Fatalf("call %d: send: %v", call.Index, err)
		}

		var seg mumble.VoiceSegment
		select {
		case seg = <-d.Segments:
		case <-time.After(10 * time.Second):
			t.Fatalf("call %d: no segment arrived", call.Index)
		}

		voiceObs, transObs, result, err := voice.ProcessSegment(seg, mediaDir, tr, roster.Callsigns(), nil)
		if err != nil {
			t.Fatalf("call %d: process segment: %v", call.Index, err)
		}
		var payload obs.TranscriptPayload
		if err := json.Unmarshal(transObs.Payload, &payload); err != nil {
			t.Fatalf("call %d: unmarshal transcript payload: %v", call.Index, err)
		}
		results = append(results, netResult{
			call: call, segment: seg, asr: result,
			voiceObs: voiceObs, transObs: transObs, entities: payload.Entities,
		})
	}

	stats := d.PerChannelStats["Patrol-Net"]
	return results, stats, double.AudioBytes.Load()
}

// G-VOX-1: on the scripted net, every transcript segment's speaker matches ground truth.
func TestGateVOX1_SpeakerMatchesGroundTruth(t *testing.T) {
	results, _, _ := replayNetThroughDoor(t)
	for _, r := range results {
		if r.segment.MumbleUser != r.call.MumbleUser {
			t.Errorf("call %d: segment speaker %q, want %q (ground truth)", r.call.Index, r.segment.MumbleUser, r.call.MumbleUser)
		}
	}
}

// G-VOX-2: every grid in the script is extracted, and none is invented.
func TestGateVOX2_GridsExtractedNoneInvented(t *testing.T) {
	results, _, _ := replayNetThroughDoor(t)

	wantGrids := map[string]bool{}
	for _, r := range results {
		for _, g := range r.call.Grids {
			wantGrids[g] = true
		}
	}
	gotGrids := map[string]bool{}
	for _, r := range results {
		for _, e := range r.entities {
			if e.Kind == obs.EntityGrid {
				gotGrids[e.Text] = true
			}
		}
	}
	for g := range wantGrids {
		if !gotGrids[g] {
			t.Errorf("grid %q is in the script but was not extracted", g)
		}
	}
	for g := range gotGrids {
		if !wantGrids[g] {
			t.Errorf("grid %q was extracted but is not in the script (invented)", g)
		}
	}
}

// G-VOX-3: brain's Mumble connection sends zero audio bytes across a full net replay, measured
// both at the client's own wrapper (internal/door/mumble.Stats.AudioBytesSent) and externally
// at the double (trust-but-verify, the same pairing internal/door/tak's G-OBS-5 gate uses).
func TestGateVOX3_ZeroAudioBytesSent(t *testing.T) {
	_, stats, doubleAudioBytes := replayNetThroughDoor(t)
	if got := stats.AudioBytesSent.Load(); got != 0 {
		t.Errorf("client-side AudioBytesSent = %d, want 0", got)
	}
	if doubleAudioBytes != 0 {
		t.Errorf("double-side measured audio bytes = %d, want 0", doubleAudioBytes)
	}
	// NOTE: PostHandshakeBytesTotal (countingConn, below TLS, content-blind) is always somewhat
	// larger than ProtocolBytes+AudioBytesSent (writeFrame, above TLS, content-aware) — TLS
	// record framing and AEAD overhead inflate ciphertext relative to plaintext, so the two are
	// not expected to be equal (tried and reverted during this phase's own mutant
	// verification: ops/phase-3/BUILD-REPORT.md). A write that bypassed writeFrame's
	// classification is instead caught statically (scripts/gate-prd1.sh's existing write-family
	// scan already covers internal/door/mumble: every .Write call outside the one
	// gate-prd1-allow-marked line in writeFrame fails it) and dynamically from the OTHER side —
	// the double's independent, TLS-terminated count below, which is content-aware because it
	// decrypts within its own TLS session rather than guessing at ciphertext.
	t.Logf("protocol bytes sent (handshake=%d, protocol=%d, post-handshake total=%d) — reported, not gated",
		stats.HandshakeBytes.Load(), stats.ProtocolBytes.Load(), stats.PostHandshakeBytesTotal.Load())
}

// G-VOX-4: every transcript observation cites an existing voice observation, and every span
// evidence ID resolves to words inside its time window.
func TestGateVOX4_CitationsResolve(t *testing.T) {
	results, _, _ := replayNetThroughDoor(t)
	s := openStore(t)
	ctx := context.Background()

	for _, r := range results {
		if _, err := s.Append(ctx, r.voiceObs); err != nil {
			t.Fatalf("call %d: append voice obs: %v", r.call.Index, err)
		}
		if _, err := s.Append(ctx, r.transObs); err != nil {
			t.Fatalf("call %d: append transcript obs: %v", r.call.Index, err)
		}
	}

	for _, r := range results {
		var payload obs.TranscriptPayload
		if err := json.Unmarshal(r.transObs.Payload, &payload); err != nil {
			t.Fatalf("call %d: unmarshal: %v", r.call.Index, err)
		}
		voiceRows, err := s.ByEvidenceID(ctx, payload.VoiceObs)
		if err != nil {
			t.Fatalf("call %d: lookup voice_obs: %v", r.call.Index, err)
		}
		if len(voiceRows) == 0 {
			t.Errorf("call %d: transcript cites voice_obs %q which does not resolve in the store", r.call.Index, payload.VoiceObs)
		}

		key := voice.VoiceKeyForSegment(r.segment)
		for _, e := range payload.Entities {
			spanID, ok := voice.SpanEvidenceIDForEntity(key, payload.Words, e)
			if !ok {
				t.Errorf("call %d: entity %q (%s) has no overlapping words — span evidence ID cannot be derived", r.call.Index, e.Text, e.Kind)
				continue
			}
			if !resolveSpanContainsText(payload.Words, spanID, e.Text) {
				t.Errorf("call %d: span %s does not resolve to words containing %q", r.call.Index, spanID, e.Text)
			}
		}
	}
}

// resolveSpanContainsText parses a "ev:span:...#t0-t1" ID's time window and checks the words
// whose [t0,t1] falls within it, joined, contain the entity's text — the gate's own independent
// resolution, not a re-call of the function under test.
func resolveSpanContainsText(words []obs.Word, spanID, entityText string) bool {
	var t0, t1 int64
	hashIdx := lastIndexByte(spanID, '#')
	if hashIdx < 0 {
		return false
	}
	if _, err := fmt.Sscanf(spanID[hashIdx+1:], "%d-%d", &t0, &t1); err != nil {
		return false
	}
	joined := ""
	for _, w := range words {
		if w.T0 >= t0 && w.T1 <= t1 {
			if joined != "" {
				joined += " "
			}
			joined += w.W
		}
	}
	return containsFold(joined, entityText)
}

func lastIndexByte(s string, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func containsFold(haystack, needle string) bool {
	hl, nl := []byte(haystack), []byte(needle)
	toLower := func(b []byte) []byte {
		out := make([]byte, len(b))
		for i, c := range b {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			out[i] = c
		}
		return out
	}
	hl, nl = toLower(hl), toLower(nl)
	if len(nl) == 0 {
		return true
	}
	for i := 0; i+len(nl) <= len(hl); i++ {
		if string(hl[i:i+len(nl)]) == string(nl) {
			return true
		}
	}
	return false
}

// G-VOX-5: a wrong-digest ASR model file is refused at load, fails closed, named error.
func TestGateVOX5_WrongDigestRefused(t *testing.T) {
	dir := t.TempDir()
	fakeModel := filepath.Join(dir, "fake-model.bin")
	if err := os.WriteFile(fakeModel, []byte("not actually a ggml model, just needs a digest"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := voice.LoadPinnedModel(fakeModel, "0000000000000000000000000000000000000000000000000000000000000000")
	if err == nil {
		t.Fatal("expected a digest-mismatch error, got nil")
	}
	if !isModelDigestMismatch(err) {
		t.Fatalf("expected voice.ErrModelDigestMismatch, got: %v", err)
	}

	// A correctly-pinned file of the SAME bytes must load.
	h := sha256OfFile(t, fakeModel)
	if _, err := voice.LoadPinnedModel(fakeModel, h); err != nil {
		t.Fatalf("correct pin should load: %v", err)
	}
}

func isModelDigestMismatch(err error) bool {
	for err != nil {
		if err == voice.ErrModelDigestMismatch {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func sha256OfFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// G-VOX-6: word error rate on the clean calls <= 15%, noisy call reported separately, no
// threshold.
func TestGateVOX6_WordErrorRate(t *testing.T) {
	results, _, _ := replayNetThroughDoor(t)

	var cleanEdits, cleanRefWords int
	for _, r := range results {
		edits, refWords := voice.WordEdits(r.call.Text, r.asr.Text)
		wer := 0.0
		if refWords > 0 {
			wer = float64(edits) / float64(refWords)
		}
		if r.call.Noisy {
			t.Logf("call %d (NOISY, not gated): WER=%.1f%% ground truth=%q asr=%q", r.call.Index, wer*100, r.call.Text, r.asr.Text)
			continue
		}
		t.Logf("call %d: WER=%.1f%% ground truth=%q asr=%q", r.call.Index, wer*100, r.call.Text, r.asr.Text)
		cleanEdits += edits
		cleanRefWords += refWords
	}

	if cleanRefWords == 0 {
		t.Fatal("no clean-call reference words — script.json may be empty")
	}
	pooledWER := float64(cleanEdits) / float64(cleanRefWords)
	t.Logf("pooled WER over clean calls: %.2f%% (%d edits / %d reference words)", pooledWER*100, cleanEdits, cleanRefWords)
	if pooledWER > 0.15 {
		t.Errorf("pooled WER on clean calls = %.2f%%, want <= 15%%", pooledWER*100)
	}
}
