package analyst

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"brain/internal/obs"
)

func openTestStore(t *testing.T) *obs.Store {
	t.Helper()
	dir := t.TempDir()
	s, err := obs.Open(filepath.Join(dir, "analyst-test.sealed"), []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("obs.Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestCheckClaims_GoodClaimPasses is the positive control: a claim citing real evidence, every
// named token present in it, must come back as a checked (non-UNKNOWN) Line.
func TestCheckClaims_GoodClaimPasses(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	tSrc := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	evID := obs.EvidenceIDForCoT("U1", tSrc)
	if _, err := store.Append(ctx, obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK, TSource: &tSrc, EvidenceID: evID,
		Producer: obs.Producer{Kind: "wire"},
		Payload:  mustJSON(t, obs.CoTPayload{UID: "U1", Type: "a-f-G-U-C", How: "m-g", Callsign: "BRAVO 2"}),
	}); err != nil {
		t.Fatal(err)
	}

	claims := []DraftClaim{{
		Text: "BRAVO 2 reported in.", CitedEvidenceIDs: []string{evID},
		TWindowStart: tSrc, TWindowEnd: tSrc,
	}}
	lines, err := CheckClaims(ctx, store, obs.InsightAskClaim, claims)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}
	if lines[0].Unknown {
		t.Errorf("good claim came back UNKNOWN: %+v", lines[0])
	}
	if lines[0].Class != string(obs.ClassMeasured) {
		t.Errorf("class = %q, want measured", lines[0].Class)
	}
}

// TestCheckClaims_MutantsBecomeUnknown is G-ANA-2: a claim citing a missing evidence ID, a grid
// absent from evidence, or a count absent from evidence is shown as UNKNOWN naming the failed
// check, never as an answer.
func TestCheckClaims_MutantsBecomeUnknown(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	tSrc := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	evID := obs.EvidenceIDForCoT("U1", tSrc)
	if _, err := store.Append(ctx, obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK, TSource: &tSrc, EvidenceID: evID,
		Producer: obs.Producer{Kind: "wire"},
		Payload:  mustJSON(t, obs.CoTPayload{UID: "U1", Type: "a-f-G-U-C", How: "m-g", Callsign: "BRAVO 2"}),
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		claim DraftClaim
	}{
		{"missing evidence id", DraftClaim{
			Text: "Something happened.", CitedEvidenceIDs: []string{"ev:cot:DOES-NOT-EXIST@2026-01-01T00:00:00.000Z"},
			TWindowStart: tSrc, TWindowEnd: tSrc,
		}},
		{"grid absent from evidence", DraftClaim{
			Text: "BRAVO 2 reported at grid 999999.", CitedEvidenceIDs: []string{evID},
			TWindowStart: tSrc, TWindowEnd: tSrc,
		}},
		{"count absent from evidence", DraftClaim{
			Text: "Three vehicles reported.", CitedEvidenceIDs: []string{evID},
			TWindowStart: tSrc, TWindowEnd: tSrc,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines, err := CheckClaims(ctx, store, obs.InsightAskClaim, []DraftClaim{c.claim})
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) != 1 {
				t.Fatalf("got %d lines, want 1", len(lines))
			}
			if !lines[0].Unknown {
				t.Fatalf("mutant claim was NOT shown as UNKNOWN: %+v", lines[0])
			}
			if lines[0].FailedCheck == "" {
				t.Error("UNKNOWN line names no failed check")
			}
		})
	}
}

// TestCheckClaims_FailedClaimNeverLeaksItsRawText is G-ANA-4 / the reviewer's own named mutant
// A3 ("/v1/ask returns the raw draft when the check fails"): an UNKNOWN line must carry NOTHING
// of the model's rejected draft text, only the fact that it failed and which check named it.
func TestCheckClaims_FailedClaimNeverLeaksItsRawText(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	const secret = "this exact sentence must never reach the API"
	claims := []DraftClaim{{Text: secret, CitedEvidenceIDs: []string{"ev:cot:DOES-NOT-EXIST@2026-01-01T00:00:00.000Z"}}}
	lines, err := CheckClaims(ctx, store, obs.InsightAskClaim, claims)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || !lines[0].Unknown {
		t.Fatalf("expected one UNKNOWN line, got %+v", lines)
	}
	if lines[0].Text != "" {
		t.Fatalf("UNKNOWN line leaked the rejected draft's raw text: %q", lines[0].Text)
	}
	raw, _ := json.Marshal(lines[0])
	if bytesContains(raw, secret) {
		t.Fatalf("UNKNOWN line's JSON encoding contains the rejected draft's raw text: %s", raw)
	}
}

func bytesContains(b []byte, s string) bool {
	return len(s) > 0 && len(b) >= len(s) && (func() bool {
		for i := 0; i+len(s) <= len(b); i++ {
			if string(b[i:i+len(s)]) == s {
				return true
			}
		}
		return false
	})()
}

// TestCheckClaims_NeverDropsAUnknownLine is G-ANA-3's unit-level half: CheckClaims must return
// exactly one Line per input claim, whether it passed or failed — never fewer.
func TestCheckClaims_NeverDropsAUnknownLine(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	claims := []DraftClaim{
		{Text: "good", CitedEvidenceIDs: []string{"ev:cot:DOES-NOT-EXIST@2026-01-01T00:00:00.000Z"}},
		{Text: "also bad", CitedEvidenceIDs: []string{"ev:cot:ALSO-MISSING@2026-01-01T00:00:00.000Z"}},
	}
	lines, err := CheckClaims(ctx, store, obs.InsightAskClaim, claims)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != len(claims) {
		t.Fatalf("got %d lines for %d claims — a claim was dropped rather than shown as UNKNOWN", len(lines), len(claims))
	}
	for _, l := range lines {
		if !l.Unknown {
			t.Errorf("expected UNKNOWN for an unresolvable citation, got: %+v", l)
		}
	}
}
