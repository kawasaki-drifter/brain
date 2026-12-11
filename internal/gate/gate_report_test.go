// Phase-6 /v1/report gates (G-ANA-3/5/7/8/9). G-ANA-3/7/9 are hermetic, driving the REAL
// internal/analyst.Report pipeline over a hand-built store with analyst.ScriptedDrafter. G-ANA-5/8
// are live, against brain's own Ollama with qwen3:32b on the Bridge scenario; they SKIP (not
// fail), loudly, if that Ollama is unreachable — the same posture every live gate since
// gate-phase3 takes for its own environment precondition.
package gate

import (
	"context"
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
func TestGateANA5_LiveSITREPOccupancyIsUnknown(t *testing.T) {
	client := liveAnalystClient(t)
	store, _, callTime := buildBridgeStoreWithFusedInsight(t)

	res, err := analyst.Report(context.Background(), store, client, report.SITREP, "bridge-demo",
		[]string{"BRAVO 2"}, []string{"bridge"}, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
	if err != nil {
		t.Fatalf("Report: %v", err)
	}

	var sawOccupancy bool
	for _, sec := range res.Sections {
		for _, l := range sec.Lines {
			if !l.Unknown && len(l.CitedEvidenceIDs) == 0 {
				t.Errorf("section %q: a non-UNKNOWN line has no citation at all: %+v", sec.Label, l)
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
	t.Logf("rendered SITREP:\n%s", res.Markdown)
}

// TestGateANA7_WrongDigestAnalystRefusedAtLoad is G-ANA-7's gate-level pin (the detailed cases
// live in internal/analyst/client_test.go's TestNew_WrongDigestRefusedAtLoad/
// TestNew_RefusesNonLoopback — this is the one-line confirmation that the SAME guarantee holds
// from this package's own vantage point, the way every other phase's gate pins its own G-NET-1
// loopback/digest assertion alongside its unit tests rather than only trusting them silently).
func TestGateANA7_WrongDigestAnalystRefusedAtLoad(t *testing.T) {
	if _, err := analyst.New("http://10.0.0.5:11435", analystModel, "", false); err == nil {
		t.Error("a non-loopback analyst endpoint was accepted, want refusal (G-ANA-7/G-NET-1)")
	}
	// A wrong digest against a real engine is exercised live only where an engine is reachable —
	// client_test.go already covers the fully hermetic case with a fake /api/tags server; here,
	// against the real brain Ollama if present, a digest that cannot possibly match must still
	// refuse.
	if ollamaReachable(t, analystEndpoint) {
		const bogusDigest = "0000000000000000000000000000000000000000000000000000000000000000"
		if _, err := analyst.New(analystEndpoint, analystModel, bogusDigest, false); err == nil {
			t.Error("a wrong pinned digest against the real engine was accepted, want refusal (G-ANA-7)")
		}
	} else {
		t.Log("brain's own Ollama not reachable — the live half of this check is skipped; the hermetic case is covered unconditionally by internal/analyst/client_test.go")
	}
}

// TestGateANA8_LiveLatency measures Ask and SITREP end to end on this M5 with qwen3:32b on the
// Bridge scenario (brief item 6), and asserts the SITREP figure against G-ANA-8's own 180s bound.
// The measured numbers are logged for ops/phase-6/BUILD-REPORT.md to cite directly.
func TestGateANA8_LiveLatency(t *testing.T) {
	client := liveAnalystClient(t)
	store, _, callTime := buildBridgeStoreWithFusedInsight(t)
	ctx := context.Background()

	askStart := time.Now()
	askRes, err := analyst.Ask(ctx, store, client, "What do we know about the vehicles at the bridge?",
		[]string{"BRAVO 2"}, []string{"bridge"}, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
	askElapsed := time.Since(askStart)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	t.Logf("G-ANA-8 measured: Ask latency = %s (%d line(s))", askElapsed, len(askRes.Lines))

	sitrepStart := time.Now()
	reportRes, err := analyst.Report(ctx, store, client, report.SITREP, "bridge-demo",
		[]string{"BRAVO 2"}, []string{"bridge"}, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
	sitrepElapsed := time.Since(sitrepStart)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	t.Logf("G-ANA-8 measured: SITREP latency = %s (%d section(s))", sitrepElapsed, len(reportRes.Sections))

	if sitrepElapsed > 180*time.Second {
		t.Errorf("SITREP took %s, want <= 180s (G-ANA-8)", sitrepElapsed)
	}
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
