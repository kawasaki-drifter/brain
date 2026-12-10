package obs

import (
	"encoding/json"
	"testing"
	"time"
)

func TestValidateInsightPayload_RequiresKindClassTextEvidence(t *testing.T) {
	now := time.Date(2026, 12, 10, 6, 4, 30, 0, time.UTC)
	good := InsightPayload{
		Kind: InsightFusedContact, Class: ClassComputed, Text: "contact near the bridge",
		CitedEvidenceIDs: []string{"ev:span:x#0-100"}, TWindowStart: now, TWindowEnd: now,
	}
	raw, _ := json.Marshal(good)
	if err := ValidatePayload(LaneInsight, raw); err != nil {
		t.Fatalf("valid insight rejected: %v", err)
	}

	cases := []struct {
		name string
		p    InsightPayload
	}{
		{"unknown kind", InsightPayload{Kind: "bogus", Class: ClassComputed, Text: "x", CitedEvidenceIDs: []string{"ev:x"}}},
		{"unknown class", InsightPayload{Kind: InsightFusedContact, Class: "bogus", Text: "x", CitedEvidenceIDs: []string{"ev:x"}}},
		{"missing text", InsightPayload{Kind: InsightFusedContact, Class: ClassComputed, CitedEvidenceIDs: []string{"ev:x"}}},
		{"no cited evidence", InsightPayload{Kind: InsightFusedContact, Class: ClassComputed, Text: "x"}},
	}
	for _, c := range cases {
		raw, _ := json.Marshal(c.p)
		if err := ValidatePayload(LaneInsight, raw); err == nil {
			t.Errorf("%s: expected schema rejection, got nil", c.name)
		}
	}
}

func TestEvidenceIDForFused_RuleVLM_Deterministic(t *testing.T) {
	tr := time.Date(2026, 12, 10, 6, 4, 31, 0, time.UTC)
	if got, want := EvidenceIDForFused("bravo2-contact", tr), "ev:fused:bravo2-contact@2026-12-10T06:04:31.000Z"; got != want {
		t.Errorf("EvidenceIDForFused = %q, want %q", got, want)
	}
	if got, want := EvidenceIDForRule("area-entry/BRIDGE", tr), "ev:rule:area-entry/BRIDGE@2026-12-10T06:04:31.000Z"; got != want {
		t.Errorf("EvidenceIDForRule = %q, want %q", got, want)
	}
	if got, want := EvidenceIDForVLM("ev:track:au-air-1/7#0-0", "qwen2.5vl:7b", tr), "ev:vlm:ev:track:au-air-1/7#0-0/qwen2.5vl:7b@2026-12-10T06:04:31.000Z"; got != want {
		t.Errorf("EvidenceIDForVLM = %q, want %q", got, want)
	}
}

// Appending an insight observation through the real store exercises the schema gate end to end
// (G-OBS-1's shape, extended to the new lane).
func TestGateOBS1Insight_SchemaRejectionThroughStore(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	tr := time.Date(2026, 12, 10, 6, 4, 31, 0, time.UTC)

	bad := Input{
		Lane: LaneInsight, Door: DoorFuse,
		Payload:    json.RawMessage(`{"kind":"fused_contact","class":"computed","text":""}`),
		TSource:    &tr,
		EvidenceID: EvidenceIDForFused("x", tr),
	}
	if _, err := s.Append(ctx, bad); err == nil {
		t.Fatal("expected schema rejection for empty text / no cited evidence, got nil")
	}

	good := Input{
		Lane: LaneInsight, Door: DoorFuse,
		Payload: mustJSON(t, InsightPayload{
			Kind: InsightFusedContact, Class: ClassComputed, Text: "contact near the bridge",
			CitedEvidenceIDs: []string{"ev:span:x#0-100"}, TWindowStart: tr, TWindowEnd: tr,
		}),
		TSource:    &tr,
		EvidenceID: EvidenceIDForFused("x", tr),
	}
	if _, err := s.Append(ctx, good); err != nil {
		t.Fatalf("valid insight rejected by store: %v", err)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
