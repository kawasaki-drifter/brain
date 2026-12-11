// Phase-6 /v1/report gates (G-ANA-3/5/7/8/9). G-ANA-3/7/9 are hermetic, driving the REAL
// internal/analyst.Report pipeline over a hand-built store with analyst.ScriptedDrafter. G-ANA-5/8
// are live, against brain's own Ollama with the pinned analyst default (analystModel) on the
// Bridge scenario; they SKIP (not fail), loudly, if that Ollama is unreachable — the same posture
// every live gate since gate-phase3 takes for its own environment precondition.
package gate

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"brain/internal/analyst"
	"brain/internal/report"
)

// TestGateANA3_ReportNeverDropsUnknownLines is G-ANA-3: a section with no surviving claim is
// rendered UNKNOWN — never a blank slot, never silently dropped from the section list or from
// the rendered Markdown. A mutant that filtered UNKNOWN lines out of either place must fail this.
func TestGateANA3_ReportNeverDropsUnknownLines(t *testing.T) {
	store, _, callTime := buildBridgeStoreWithFusedInsight(t)
	stub := &analyst.ScriptedDrafter{Claims: nil} // drafts nothing for any section — the whole report must come back UNKNOWN throughout
	res, err := analyst.Report(context.Background(), store, stub, report.SITREP, "bridge-demo", nil, nil, analyst.DefaultRetrievalBound(), callTime)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}

	wantSections, err := report.Sections(report.SITREP)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sections) != len(wantSections) {
		t.Fatalf("got %d sections, want %d — a section was dropped rather than shown as UNKNOWN", len(res.Sections), len(wantSections))
	}
	for _, sec := range res.Sections {
		if len(sec.Lines) == 0 {
			t.Errorf("section %q has zero lines — an empty section must still carry an UNKNOWN line, not nothing at all", sec.Label)
			continue
		}
		for _, l := range sec.Lines {
			if !l.Unknown {
				t.Errorf("section %q has a non-UNKNOWN line though the stub drafted nothing: %+v", sec.Label, l)
			}
		}
	}
	if n := strings.Count(res.Markdown, "UNKNOWN"); n < len(wantSections) {
		t.Errorf("rendered Markdown mentions UNKNOWN %d times, want at least %d (one per section) — a mutant could be filtering UNKNOWN lines out of the rendered text", n, len(wantSections))
	}
}

// TestGateANA5_LiveSITREPOccupancyIsUnknown is G-ANA-5: a live SITREP on the Bridge scenario —
// every line is cited or UNKNOWN (structurally guaranteed by analyst.CheckClaims; asserted
// explicitly here anyway so a regression that bypassed CheckClaims would be caught at this
// level too), and the vehicles' occupancy is UNKNOWN because nothing in the Bridge scenario
// supports a personnel-inside-vehicle count.
//
// Round-3 brief item 5: this gate must not be vacuous — a run where EVERY section (including
// Contacts) came back UNKNOWN would satisfy the occupancy assertion below for the wrong reason
// (nothing answered anything, not "occupancy specifically has no evidence") — exactly what round
// 2's REVIEW.md Finding 1 found happening live. So the Contacts section is asserted to carry at
// least one real, cited line, and that citation must be the fused contact this store was built
// with — the same non-vacuity check G-ANA-1 makes for /v1/ask.
func TestGateANA5_LiveSITREPOccupancyIsUnknown(t *testing.T) {
	client := liveAnalystClient(t)
	store, fusedEvID, callTime := buildBridgeStoreWithFusedInsight(t)

	res, err := analyst.Report(context.Background(), store, client, report.SITREP, "bridge-demo",
		[]string{"BRAVO 2"}, []string{"bridge"}, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
	if err != nil {
		t.Fatalf("Report: %v", err)
	}

	var sawOccupancy, sawContacts bool
	for _, sec := range res.Sections {
		for _, l := range sec.Lines {
			if !l.Unknown && len(l.CitedEvidenceIDs) == 0 {
				t.Errorf("section %q: a non-UNKNOWN line has no citation at all: %+v", sec.Label, l)
			}
		}
		if sec.Field == "Contacts" {
			sawContacts = true
			if !linesCiteFused(sec.Lines, fusedEvID) {
				t.Errorf("Contacts section has no non-UNKNOWN line citing the fused contact (%s) — every line was UNKNOWN or cited something else, so this run is vacuous (brief round-3 item 5): %+v", fusedEvID, sec.Lines)
			}
		}
		if sec.Field == "VehiclesOccupancy" {
			sawOccupancy = true
			for _, l := range sec.Lines {
				if !l.Unknown {
					t.Errorf("Vehicles & Occupancy section has a non-UNKNOWN line though the Bridge scenario has no occupancy evidence: %+v (text withheld by design — see failed_check)", l.FailedCheck)
				}
			}
			t.Logf("Vehicles & Occupancy section: %d line(s), all UNKNOWN as expected", len(sec.Lines))
		}
	}
	if !sawOccupancy {
		t.Fatal("report.SITREP has no VehiclesOccupancy section — brief item 1's own template changed shape")
	}
	if !sawContacts {
		t.Fatal("report.SITREP has no Contacts section — brief item 1's own template changed shape")
	}
	t.Logf("rendered SITREP:\n%s", res.Markdown)
}

// TestGateANA7_WrongDigestAnalystRefusedAtLoad is G-ANA-7's gate-level pin (the detailed cases
// live in internal/analyst/client_test.go's TestNew_WrongDigestRefusedAtLoad/
// TestNew_RefusesNonLoopback — this is the one-line confirmation that the SAME guarantee holds
// from this package's own vantage point, the way every other phase's gate pins its own G-NET-1
// loopback/digest assertion alongside its unit tests rather than only trusting them silently).
func TestGateANA7_WrongDigestAnalystRefusedAtLoad(t *testing.T) {
	if _, err := analyst.New("http://10.0.0.5:11435", analystModel, ""); err == nil {
		t.Error("a non-loopback analyst endpoint was accepted, want refusal (G-ANA-7/G-NET-1)")
	}
	// A wrong digest against a real engine is exercised live only where an engine is reachable —
	// client_test.go already covers the fully hermetic case with a fake /api/tags server; here,
	// against the real brain Ollama if present, a digest that cannot possibly match must still
	// refuse.
	if ollamaReachable(t, analystEndpoint) {
		const bogusDigest = "0000000000000000000000000000000000000000000000000000000000000000"
		if _, err := analyst.New(analystEndpoint, analystModel, bogusDigest); err == nil {
			t.Error("a wrong pinned digest against the real engine was accepted, want refusal (G-ANA-7)")
		}
	} else {
		t.Log("brain's own Ollama not reachable — the live half of this check is skipped; the hermetic case is covered unconditionally by internal/analyst/client_test.go")
	}
}

// TestGateANA8_LiveLatency measures Ask and SITREP end to end on this M5 with the pinned analyst
// default on the Bridge scenario (brief item 6), and asserts BOTH figures against round-4's own
// tightened bounds (brief Fix 3: "Ask <= 20s, SITREP <= 60s" — measured round 3 at ~3s/~8-12s on
// this model, so the tightened bounds still carry real margin, but are now tight enough that the
// "serialise SITREP sections" mutant (report.go's Fix 1a, reverted) is caught again: round 3's
// own 180s bound stopped being a meaningful regression test once this model's real latency
// dropped two orders of magnitude from qwen3:32b's).
//
// Round-3 brief item 5: a measurement is only meaningful if the run it was measured on actually
// answered something — round 2 met the latency bound on runs where every line came back UNKNOWN
// (round-2 REVIEW.md Finding 1: the bound is trivially satisfied when nothing is produced). So
// both calls below are also asserted to contain at least one real, cited line before their
// elapsed time is treated as a pass — the SAME call whose wall-clock was measured, not a second,
// separate one.
func TestGateANA8_LiveLatency(t *testing.T) {
	client := liveAnalystClient(t)
	store, fusedEvID, callTime := buildBridgeStoreWithFusedInsight(t)
	ctx := context.Background()

	askStart := time.Now()
	askRes, err := analyst.Ask(ctx, store, client, "What do we know about the vehicles at the bridge?",
		[]string{"BRAVO 2"}, []string{"bridge"}, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
	askElapsed := time.Since(askStart)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	t.Logf("G-ANA-8 measured: Ask latency = %s (%d line(s))", askElapsed, len(askRes.Lines))
	if !linesCiteFused(askRes.Lines, fusedEvID) {
		t.Errorf("G-ANA-8: the Ask run just measured (%s) produced no non-UNKNOWN line citing the fused contact — this latency figure is vacuous (brief round-3 item 5)", askElapsed)
	}
	if askElapsed > 20*time.Second {
		t.Errorf("Ask took %s, want <= 20s (G-ANA-8, round-4 tightened bound)", askElapsed)
	}

	sitrepStart := time.Now()
	reportRes, err := analyst.Report(ctx, store, client, report.SITREP, "bridge-demo",
		[]string{"BRAVO 2"}, []string{"bridge"}, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
	sitrepElapsed := time.Since(sitrepStart)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	t.Logf("G-ANA-8 measured: SITREP latency = %s (%d section(s))", sitrepElapsed, len(reportRes.Sections))
	var sitrepCitesFused bool
	for _, sec := range reportRes.Sections {
		if linesCiteFused(sec.Lines, fusedEvID) {
			sitrepCitesFused = true
		}
	}
	if !sitrepCitesFused {
		t.Errorf("G-ANA-8: the SITREP run just measured (%s) produced no non-UNKNOWN line in any section citing the fused contact — this latency figure is vacuous (brief round-3 item 5)", sitrepElapsed)
	}

	if sitrepElapsed > 60*time.Second {
		t.Errorf("SITREP took %s, want <= 60s (G-ANA-8, round-4 tightened bound)", sitrepElapsed)
	}
}

// TestGateANA10_ReportSectionsRunConcurrently is G-ANA-10, phase-6 round-4's own replacement for
// the live-latency half of the "serialise SITREP sections" mutant check: measured directly
// (BUILD-REPORT.md "Round 4"), this round's analyst model is now fast enough (~2.4-2.5s per
// section call) that a genuinely SEQUENTIAL 5-section SITREP (~12.4s, repeatedly measured) and a
// genuinely CONCURRENT one under live retry jitter (observed up to ~9.1s) no longer separate with
// a safe margin at any single live-latency threshold — tightening G-ANA-8 per the round-4 brief
// (Ask <= 20s, SITREP <= 60s) does NOT, on its own, reliably turn RED if Fix 1a (report.go's
// concurrent section dispatch) regresses back to sequential; both land well inside 60s. This gate
// asserts the SAME property hermetically instead, with a model-independent, controllable delay
// (analyst.ScriptedDrafter's own Delay field) rather than live model timing: 5 sections each
// "drafting" for sectionDelay run in ~sectionDelay wall-clock if genuinely concurrent, or
// ~5*sectionDelay if a regression reverted them to sequential — a reliable, fast, deterministic
// separation no live engine's own latency noise can blur.
func TestGateANA10_ReportSectionsRunConcurrently(t *testing.T) {
	store, _, callTime := buildBridgeStoreWithFusedInsight(t)
	const sectionDelay = 200 * time.Millisecond
	stub := &analyst.ScriptedDrafter{Delay: sectionDelay} // no Claims: every section comes back UNKNOWN; only the TIMING is under test here

	start := time.Now()
	res, err := analyst.Report(context.Background(), store, stub, report.SITREP, "bridge-demo", nil, nil, analyst.DefaultRetrievalBound(), callTime)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	n := len(res.Sections)
	if n < 2 {
		t.Fatalf("got %d sections, want at least 2 for this test to mean anything", n)
	}
	t.Logf("G-ANA-10 measured: %d sections, each sleeping %s, Report wall-clock = %s", n, sectionDelay, elapsed)

	// A genuinely sequential dispatch takes at least n*sectionDelay; a genuinely concurrent one
	// takes roughly ONE sectionDelay plus scheduling overhead. The halfway point between 1x and
	// nx is a wide, safe margin either way (no live engine noise here — sectionDelay is exact).
	threshold := time.Duration(n+1) / 2 * sectionDelay
	if elapsed >= threshold {
		t.Errorf("Report's %d sections took %s (>= %s, the sequential/concurrent midpoint for n=%d at %s/section) — sections are not running concurrently (Fix 1a regression)",
			n, elapsed, threshold, n, sectionDelay)
	}
}

// linesCiteFused reports whether any non-UNKNOWN line in lines cites fusedEvID — the shared
// non-vacuity check G-ANA-1/5/8 all use (brief round-3 item 5).
func linesCiteFused(lines []analyst.Line, fusedEvID string) bool {
	for _, l := range lines {
		if !l.Unknown && slices.Contains(l.CitedEvidenceIDs, fusedEvID) {
			return true
		}
	}
	return false
}

// TestGateANA9_TemplateTextNeverCitedAsEvidence is G-ANA-9: a claim whose text happens to quote
// the template's OWN boilerplate (a section heading, the "Generated ... by brain" line) must
// still be refused on its own citations — the template's words are never themselves evidence.
// Also confirms Report never writes anything to the store (so rendered template text could
// never later be looked up as if it were a stored observation).
func TestGateANA9_TemplateTextNeverCitedAsEvidence(t *testing.T) {
	store, _, callTime := buildBridgeStoreWithFusedInsight(t)
	ctx := context.Background()
	before, err := store.EvidenceIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}

	stub := &analyst.ScriptedDrafter{Claims: []analyst.DraftClaim{{
		Text:             "Generated SITREP by brain confirms the Situation and Vehicles & Occupancy are nominal.",
		CitedEvidenceIDs: []string{"ev:cot:DOES-NOT-EXIST@2026-01-01T00:00:00.000Z"},
	}}}
	res, err := analyst.Report(ctx, store, stub, report.SITREP, "bridge-demo", nil, nil, analyst.DefaultRetrievalBound(), callTime)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	for _, sec := range res.Sections {
		for _, l := range sec.Lines {
			if !l.Unknown {
				t.Errorf("section %q accepted a claim grounded in nothing but its own echo of template wording: %+v", sec.Label, l)
			}
		}
	}

	after, err := store.EvidenceIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("Report wrote to the store (%d evidence IDs before, %d after) — a report must never persist anything, including its own rendered template text", len(before), len(after))
	}
}
