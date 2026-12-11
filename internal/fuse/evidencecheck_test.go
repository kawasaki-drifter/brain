package fuse

import (
	"testing"
	"time"

	"brain/internal/obs"
)

func TestCheckJoin_MatchesComputedNumbers(t *testing.T) {
	p := obs.InsightPayload{
		Text: "corroborated by 1 video track(s) near the reported position, 80m, 40s apart.",
		Join: &obs.Join{DistanceM: 80.3, TimeGapS: 40.1},
	}
	if res := checkJoin(p); !res.OK {
		t.Fatalf("checkJoin = %+v, want OK (within rounding tolerance)", res)
	}
}

func TestCheckJoin_RejectsGeneratedMismatch(t *testing.T) {
	p := obs.InsightPayload{
		Text: "corroborated by 1 video track(s) near the reported position, 999m, 1s apart.",
		Join: &obs.Join{DistanceM: 80.3, TimeGapS: 40.1},
	}
	if res := checkJoin(p); res.OK {
		t.Fatal("checkJoin accepted text numbers that disagree with the computed Join fields")
	}
}

func TestCheckJoin_RequiresJoinNamedWhenPresent(t *testing.T) {
	p := obs.InsightPayload{
		Text: "corroborated by 1 video track(s), no join named here.",
		Join: &obs.Join{DistanceM: 80, TimeGapS: 40},
	}
	if res := checkJoin(p); res.OK {
		t.Fatal("checkJoin accepted a claim with Join set but no join clause in its text")
	}
}

func TestCheckNamedTokens_GridMustAppearInEvidence(t *testing.T) {
	cited := []obs.Observation{{EvidenceID: "ev:x", Payload: []byte(`{"text":"contact, grid 425011","callsign":"BRAVO 2"}`)}}
	ok := obs.InsightPayload{Text: "BRAVO 2 reports grid 425011."}
	if res := checkNamedTokens(ok, cited); !res.OK {
		t.Fatalf("checkNamedTokens rejected a grid that IS in the evidence: %+v", res)
	}

	bad := obs.InsightPayload{Text: "BRAVO 2 reports grid 999999."}
	if res := checkNamedTokens(bad, cited); res.OK {
		t.Fatal("checkNamedTokens accepted a grid absent from the cited evidence (F4 mutant shape)")
	}
}

func TestCheckNamedTokens_IgnoresJoinClauseNumbers(t *testing.T) {
	cited := []obs.Observation{{EvidenceID: "ev:x", Payload: []byte(`{"text":"two vehicles"}`)}}
	p := obs.InsightPayload{Text: "two vehicles corroborated, 80m, 40s apart."}
	if res := checkNamedTokens(p, cited); !res.OK {
		t.Fatalf("checkNamedTokens flagged the join clause's own computed numbers: %+v", res)
	}
}

// TestCheckShortCounts_RejectsInventedShortCount is phase-6 round-2 REVIEW.md Finding 5 / mutant
// R1: a 1-2 digit personnel/vehicle count with zero support in the cited evidence must be caught
// — the gap gridOrCountRe's {3,} floor left wide open for ask/report claims specifically.
func TestCheckShortCounts_RejectsInventedShortCount(t *testing.T) {
	cited := []obs.Observation{{EvidenceID: "ev:x", Payload: []byte(`{"text":"two white pickups near the bridge"}`)}}

	bad := obs.InsightPayload{Kind: obs.InsightAskClaim, Text: "7 dismounted personnel were seen near the bridge."}
	if res := checkShortCounts(bad, cited); res.OK {
		t.Fatal("checkShortCounts accepted a 1-2 digit count absent from the cited evidence (R1 mutant shape)")
	}

	ok := obs.InsightPayload{Kind: obs.InsightAskClaim, Text: "2 white pickups were seen near the bridge."}
	cited2 := []obs.Observation{{EvidenceID: "ev:x", Payload: []byte(`{"text":"2 white pickups near the bridge"}`)}}
	if res := checkShortCounts(ok, cited2); !res.OK {
		t.Fatalf("checkShortCounts rejected a short count that IS in the evidence: %+v", res)
	}
}

// TestEvidenceCheck_ShortCountOnlyAppliesToModelDraftedKinds confirms the Finding-5 fix is scoped
// to obs.InsightAskClaim/InsightReportClaim only — fuse's own computed insights (fused_contact's
// "corroborated by N video track(s)", net_silent/feed_stale's rendered duration) legitimately
// state a small number this package computed, with no reason to appear verbatim in any cited
// observation's payload; checkJoin already polices fused_contact's distance/gap numbers by
// computed-value comparison instead. A regression that applied checkShortCounts to every kind
// would start silently rejecting real fused-contact insights over their own corroboration count.
func TestEvidenceCheck_ShortCountOnlyAppliesToModelDraftedKinds(t *testing.T) {
	src := time.Date(2026, 12, 8, 6, 4, 30, 0, time.UTC)
	cited := []obs.Observation{{EvidenceID: "ev:x", TSource: &src, Payload: []byte(`{"text":"two vehicles","callsign":"BRAVO 2"}`)}}
	window := obs.InsightPayload{
		Kind: obs.InsightFusedContact, Class: obs.ClassComputed,
		Text:             "BRAVO 2's contact report (two vehicles) is corroborated by 3 video track(s) near the reported position, 8m, 0s apart.",
		CitedEvidenceIDs: []string{"ev:x"},
		TWindowStart:     src, TWindowEnd: src,
		Join: &obs.Join{DistanceM: 8, TimeGapS: 0},
	}
	if res := checkNamedTokens(window, cited); !res.OK {
		t.Fatalf("checkNamedTokens rejected a fused_contact's own computed corroboration count: %+v", res)
	}
	// checkShortCounts itself is never reached for this kind — EvidenceCheck's own Kind guard
	// (not exercised directly here) is what matters; this just confirms the computed text would
	// fail checkShortCounts if it WERE applied, proving the guard is load-bearing, not a no-op.
	if res := checkShortCounts(window, cited); res.OK {
		t.Fatal("checkShortCounts unexpectedly accepted a computed corroboration count absent from evidence — the Kind guard in EvidenceCheck is the only thing protecting fused_contact insights from this")
	}
}

// TestCheckTimeWindow_RejectsObservationOutsideWindow is §4.3 point 2's own coverage (phase-5
// round-2 fix, finding 2 / mutant F9: `evidencecheck.go`'s `if false` around the checkTimeWindow
// call compiled clean and left the whole gate suite green because nothing ever built a claim
// whose declared window excludes a cited observation's time).
func TestCheckTimeWindow_RejectsObservationOutsideWindow(t *testing.T) {
	windowStart := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 12, 8, 6, 10, 0, 0, time.UTC)
	inside := windowStart.Add(5 * time.Minute)
	outside := windowEnd.Add(time.Minute)

	p := obs.InsightPayload{TWindowStart: windowStart, TWindowEnd: windowEnd}

	ok := []obs.Observation{{EvidenceID: "ev:x", TSource: &inside}}
	if res := checkTimeWindow(p, ok); !res.OK {
		t.Fatalf("checkTimeWindow rejected an observation INSIDE the claim's window: %+v", res)
	}

	bad := []obs.Observation{{EvidenceID: "ev:x", TSource: &outside}}
	if res := checkTimeWindow(p, bad); res.OK {
		t.Fatal("checkTimeWindow accepted an observation outside the claim's own declared time window (F9 mutant shape)")
	}
}

// TestCheckNamedTokens_DecimalWithinToleranceAccepted is the reviewer's own false-refusal
// specimen (phase-6 round-3 REVIEW.md §2, round-4 brief Fix 1): a claim rounds a cited
// observation's own coordinate to 5 decimal places (exactly what internal/analyst/retrieve.go's
// own "%.5f" shows the model), while the evidence's raw JSON encodes the SAME point at full
// float64 precision — bit-for-bit different text, same value to well within
// DefaultCoordTolerance. The old text-fragment match split "51.00054" at its own decimal point
// and refused the fractional remainder ("00054") outright; the numeric tokenizer must accept it.
func TestCheckNamedTokens_DecimalWithinToleranceAccepted(t *testing.T) {
	// 51 + 60/111320 ≈ 51.000538986..., the bridge fixture's own "~60m north" offset, encoded at
	// full precision exactly as Go's json.Marshal would render the underlying float64 — NOT the
	// model's own 5-decimal-place rounding of the same value.
	cited := []obs.Observation{{EvidenceID: "ev:x", Payload: []byte(
		`{"geo":{"lat":51.000538986017714,"lon":-1.8000000000001}}`,
	)}}

	p := obs.InsightPayload{Text: "A vehicle was seen near 51.00054, -1.80000."}
	if res := checkNamedTokens(p, cited); !res.OK {
		t.Fatalf("checkNamedTokens rejected a coordinate within tolerance of the cited evidence's own value: %+v", res)
	}

	// A coordinate genuinely absent from the evidence (not just differently rounded) must still
	// be refused — the tolerance must not have been widened into "accept anything".
	farOff := obs.InsightPayload{Text: "A vehicle was seen near 51.50000, -1.80000."}
	if res := checkNamedTokens(farOff, cited); res.OK {
		t.Fatal("checkNamedTokens accepted a coordinate far outside tolerance of any cited evidence value")
	}
}
