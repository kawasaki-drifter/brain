package analyst

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"brain/internal/report"
)

// TestReport_EmptySectionBecomesUnknown is the brief's own rule for item 4: a section with no
// supported claim says UNKNOWN rather than being rendered blank or dropped from the document.
func TestReport_EmptySectionBecomesUnknown(t *testing.T) {
	store := openTestStore(t)
	drafter := &ScriptedDrafter{Claims: nil} // drafts nothing for any section
	res, err := Report(context.Background(), store, drafter, report.SITREP, "test-mission", nil, nil, DefaultRetrievalBound(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range res.Sections {
		if len(sec.Lines) != 1 || !sec.Lines[0].Unknown {
			t.Errorf("section %q: want exactly one UNKNOWN line when nothing was drafted, got %+v", sec.Label, sec.Lines)
		}
	}
	// G-ANA-3: the rendered Markdown must still carry "UNKNOWN" for the blank sections — never
	// silently drop them from the document.
	if n := countOccurrences(res.Markdown, "UNKNOWN"); n < len(res.Sections) {
		t.Errorf("rendered Markdown mentions UNKNOWN %d times, want at least %d (one per empty section)", n, len(res.Sections))
	}
}

// TestReport_TemplateTextNeverTreatedAsEvidence is a unit-level guard for G-ANA-9: the section
// Markdown fed into report.Render is built AFTER CheckClaims already ran — report.Render itself
// never calls EvidenceCheck or touches the store, so the template's own boilerplate (headers,
// the "Generated ..." line) cannot be mistaken for cited evidence by construction. This test
// pins that shape: Render takes plain strings, not a store or a checker.
func TestReport_TemplateTextNeverTreatedAsEvidence(t *testing.T) {
	store := openTestStore(t)
	// A claim whose text happens to quote the template's own boilerplate word "Generated" must
	// still be checked on its OWN evidence, not waved through because the word also appears in
	// the template.
	drafter := &ScriptedDrafter{Claims: []DraftClaim{{
		Text:             "Generated contact report at grid 999999.",
		CitedEvidenceIDs: []string{"ev:cot:DOES-NOT-EXIST@2026-01-01T00:00:00.000Z"},
	}}}
	res, err := Report(context.Background(), store, drafter, report.SITREP, "test-mission", nil, nil, DefaultRetrievalBound(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range res.Sections {
		for _, l := range sec.Lines {
			if !l.Unknown && l.Text == "Generated contact report at grid 999999." {
				t.Fatalf("section %q accepted a claim with no real evidence — template text must never substitute for a citation", sec.Label)
			}
		}
	}
}

// TestReport_DraftFailureDegradesToUnknownForThatSectionOnly was measured live this round: with
// five sections run CONCURRENTLY (Fix 1a), one section's model call timing out or returning
// unparseable text must not fail the WHOLE report — report.go's own errgroup would otherwise
// cancel every other in-flight section too. Only the failing section reads UNKNOWN; the rest
// behave exactly as TestReport_EmptySectionBecomesUnknown already pins.
func TestReport_DraftFailureDegradesToUnknownForThatSectionOnly(t *testing.T) {
	store := openTestStore(t)
	drafter := &ScriptedDrafter{Err: errors.New(`analyst: model reply is not the JSON claims shape this layer asked for: "garbage mid-thought"`)}
	res, err := Report(context.Background(), store, drafter, report.SITREP, "test-mission", nil, nil, DefaultRetrievalBound(), time.Now())
	if err != nil {
		t.Fatalf("Report returned a hard error, want every section to degrade to UNKNOWN: %v", err)
	}
	for _, sec := range res.Sections {
		if len(sec.Lines) != 1 || !sec.Lines[0].Unknown {
			t.Errorf("section %q: want exactly one UNKNOWN line when drafting failed, got %+v", sec.Label, sec.Lines)
		}
		if strings.Contains(sec.Lines[0].FailedCheck, "garbage mid-thought") {
			t.Errorf("section %q: UNKNOWN line leaked the drafter's raw error/reply text: %q", sec.Label, sec.Lines[0].FailedCheck)
		}
	}
}

func countOccurrences(s, sub string) int {
	n := 0
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			n++
			i += len(sub) - 1
		}
	}
	return n
}
