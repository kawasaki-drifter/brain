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
