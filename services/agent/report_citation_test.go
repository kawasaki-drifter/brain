package agent

// BUILDER'S OWN TESTS — they do not count as a gate (PROMPT-BUILD.md §3) and they are not evidence of anything.
//
// They exist because obligation L3.3-5 (gates/L3/CONTRACT.md §L3.3 amendment, OPEN-FINDINGS 24GROUND-P1) is
// frozen on ANSWER's class decision and `G-L3.3e` observes it there — and REPORT reaches the identical defect
// through the identical `known` map with a WORSE outcome, observed by nothing.
//
// ANSWER downgrades an ungroundable claim to "general reasoning, not grounded in your data" with its TEXT
// INTACT. REPORT does not: a line with no surviving citation becomes the literal UNKNOWN, because a report is
// a document read as fact (gates/L3 §L3.4, docs/00 §2). So an ill-formed citation surviving `known[cite]` does
// not merely mis-class a line there — it buys the drafted text the right to STATE ITSELF as a cited fact. That
// is a confabulated report line footnoted to nothing, which docs/00 §2 calls the worst failure this platform
// can have, reached by a citation that never left `known`.
//
// I changed report.go to share api/grounding's predicate rather than re-decide the rule. The contract calls a
// second site "welcome and not required", so this is the honest place to observe it: an unobserved fix is one
// the next edit reverses silently, and `just mutants` cannot cover a gate that does not exist.
//
// See REPORT-24STAGE-P7-24GROUND-P1-builder.md.

import (
	"testing"
	"time"

	"brain/api/envelope"
	"brain/api/grounding"
)

func reportStamp(t *testing.T) (string, time.Time) {
	t.Helper()
	return "01J0000000000000000000TEST", time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
}

func TestAssembleReport_AnIllFormedCitationDoesNotLetALineStateItself(t *testing.T) {
	const drafted = "The convoy turned north at 0400 and reached the bridge by 0600."
	for _, blank := range []string{"", " ", "\t", "\n", "  \t "} {
		id, at := reportStamp(t)
		known := grounding.KnownSet{blank: true}
		lines := []grounding.Claim{{Text: drafted, Citations: []string{blank}, Class: envelope.Measured}}

		r, err := AssembleReport(id, at, "m", "t", "prompt", lines, known)
		if err != nil {
			t.Fatalf("an ill-formed citation is a line that becomes UNKNOWN, never an error for the whole "+
				"report (an all-Unknown report is a valid report): %v", err)
		}
		if len(r.Lines) != 1 {
			t.Fatalf("the line must be kept, not dropped — a silent hole passed off as a complete report is the "+
				"other half of the same defect; got %d", len(r.Lines))
		}
		got := r.Lines[0]
		if got.Text != Unknown {
			t.Errorf("citation %q: the line STATED ITS DRAFTED TEXT (%q) instead of becoming %q. `known[%q]` is "+
				"true, so the citation survived, so len(kept) was 1, so the UNKNOWN branch never fired — and a "+
				"report line is read as fact. docs/00 §2: a confabulated report is the worst failure this "+
				"platform can have.", blank, got.Text, Unknown, blank)
		}
		if len(got.Citations) != 0 {
			t.Errorf("citation %q: the emitted line still carries %v. A footnote the operator cannot follow is "+
				"worse than no footnote: it asserts that a source exists.", blank, got.Citations)
		}
		if got.Class != envelope.Ungrounded {
			t.Errorf("citation %q: an UNKNOWN line's class must be Ungrounded so it passes its own grounding "+
				"check; got %q", blank, got.Class)
		}
		if r.Envelope.Class == envelope.Measured {
			t.Errorf("citation %q: the WHOLE REPORT is classed measured — the field the operator reads and the "+
				"field the record keeps.", blank)
		}
		// The invariant report.go's own header calls load-bearing, and it is what makes the fix structural
		// rather than cosmetic: the output must pass the algebra it was produced under.
		if v := grounding.Validate(r.Lines, known); len(v) != 0 {
			t.Errorf("citation %q: the report's own output fails its own grounding check: %v", blank, v)
		}
	}
}

// TestAssembleReport_AnOrdinaryCitationStillStandsIsTheAntiVacuityHalf. A grounding check that rejects
// citations turns every report line into UNKNOWN, which is a report with no content at all — docs/01 §7's
// over-refusal, and a strictly worse product than the defect above.
func TestAssembleReport_AnOrdinaryCitationStillStands(t *testing.T) {
	const real = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	const drafted = "The convoy turned north at 0400."
	id, at := reportStamp(t)
	known := grounding.KnownSet{real: true}

	r, err := AssembleReport(id, at, "m", "t", "prompt",
		[]grounding.Claim{{Text: drafted, Citations: []string{real}, Class: envelope.Measured}}, known)
	if err != nil {
		t.Fatalf("anti-vacuity: %v", err)
	}
	if len(r.Lines) != 1 || r.Lines[0].Text != drafted {
		t.Fatalf("anti-vacuity: a line citing a real, known, well-formed chunk id became %+v", r.Lines)
	}
	if r.Lines[0].Class != envelope.Measured {
		t.Errorf("anti-vacuity: it was downgraded to %q", r.Lines[0].Class)
	}
	if len(r.Lines[0].Citations) != 1 || r.Lines[0].Citations[0] != real {
		t.Errorf("anti-vacuity: the real citation was dropped; got %v", r.Lines[0].Citations)
	}
	if r.Envelope.Class != envelope.Measured {
		t.Errorf("anti-vacuity: the whole report is %q where every line is measured and cited", r.Envelope.Class)
	}
}

// TestAssembleAnswer_TheClassDecisionIsWhereTheObligationIsFrozen re-observes G-L3.3e's own property from
// inside the package, for one reason only: this is the site the contract says must hold ALONE. If a future edit
// moves the rule out to the KnownSet builder or the store and leaves this line as `known[cite]`, G-L3.3e is the
// gate that catches it — this is here so the SAME commit that breaks it fails the package's own tests too, at
// the line rather than at the envelope.
func TestAssembleAnswer_TheClassDecisionIsWhereTheObligationIsFrozen(t *testing.T) {
	id, at := reportStamp(t)
	known := grounding.KnownSet{"": true}
	const text = "the corpus shows the convoy turned north at 0400"

	a, err := AssembleAnswer(id, at, "m", "t", "prompt",
		[]grounding.Claim{{Text: text, Citations: []string{""}, Class: envelope.Measured}}, known)
	if err != nil {
		t.Fatalf("an ill-formed citation is a downgrade, never an error: %v", err)
	}
	if len(a.Claims) != 1 || a.Claims[0].Text != text {
		t.Fatalf("the claim's text must survive the downgrade: %+v", a.Claims)
	}
	if a.Claims[0].Class != envelope.Ungrounded {
		t.Errorf("the claim is classed %q, not Ungrounded — laundering", a.Claims[0].Class)
	}
	if len(a.Claims[0].Citations) != 0 {
		t.Errorf("the ill-formed citation was emitted: %v", a.Claims[0].Citations)
	}
	if a.Envelope.Class != envelope.Ungrounded {
		t.Errorf("the whole answer is %q, not Ungrounded", a.Envelope.Class)
	}
}
