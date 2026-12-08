package agent

import "testing"

// Not a gate — the builder's own regression check for `24L38-P6`'s X9(g) echo guard
// (compose.go's echoesSomeCandidate/echoesForeignBodyLine). The first widening of this guard (checking
// a SUMMARY span against `final` as a whole, rather than `base`) was measured by the reviewer to break
// both of X9(g)'s own gate tests — it conflated "copies a SIBLING body line it had no part in composing"
// (a real defect) with "restates the body line it itself helped compose" (X9's own design, not a
// defect, even byte-for-byte) — and acceptance was REFUSED (ops/findings/24L38-P6.md). These three tests
// pin the corrected three-way distinction directly, without a live model: (1) a foreign-body-line echo
// is still suppressed, (2) an own-body-line restatement still renders even when byte-identical, (3) the
// non-echo control (genuinely new SUMMARY text) still renders.

// TestComposeBody_SummaryEchoingASiblingBodyLine_FallsBackToNil reproduces the live SA80/Grayburn shape
// (24L38-P6): the SUMMARY line is tagged to the SAME claims as one composed body line ([1,2], the AB
// merge) but its TEXT is byte-identical to a DIFFERENT composed body line ([3,4], the CD merge) — the
// summary had no part in composing the CD line, so reusing its text verbatim is a copy of a sibling's
// work, not a restatement of its own.
func TestComposeBody_SummaryEchoingASiblingBodyLine_FallsBackToNil(t *testing.T) {
	base := []candidateSpan{
		{text: "Alpha fact about the subject.", state: SpanMeasured, citations: []string{"c1"}, draftedNew: true},
		{text: "Beta fact about the subject.", state: SpanMeasured, citations: []string{"c1"}, draftedNew: true},
		{text: "Gamma fact about another subject.", state: SpanMeasured, citations: []string{"c2"}, draftedNew: true},
		{text: "Delta fact about another subject.", state: SpanMeasured, citations: []string{"c2"}, draftedNew: true},
	}
	const mergedAB = "Alpha and Beta merged into one sentence about the subject."
	const mergedCD = "Gamma and Delta merged into one sentence about another subject."
	compose := func(question string, statements []ComposeStatement) (string, error) {
		return "[1,2] " + mergedAB + "\n[3,4] " + mergedCD + "\nSUMMARY\n[1,2] " + mergedCD, nil
	}
	// backing{} zero value: supplied==false, so backs()/backsComposed() trivially certify everything —
	// isolates this test to the echo-detection logic, not the entailment veto compose.go's own tests
	// already cover.
	final, composedSummary, _ := composeBody(base, "what about the subjects?", compose, backing{})

	if len(final) != 2 {
		t.Fatalf("composeBody final = %+v, want exactly two merged spans (all four base claims absorbed)", final)
	}
	if composedSummary != nil {
		t.Fatalf("composeBody composedSummary = %+v, want nil — the SUMMARY line is tagged [1,2] (the AB "+
			"merge's own claims) but its text is byte-identical to the CD body line it had no part composing "+
			"— a copy of a sibling's work, the `24L38-P6` shape the first (refused) widening still missed",
			composedSummary)
	}
}

// TestComposeBody_SummaryRestatingItsOwnBodyLine_AtBarDropped is the D-134 (X9(l), `24L38-P12`)
// inversion of the earlier "still renders" control: an own-line restatement is exempt only BELOW the
// drill's token-jaccard 0.8 bar; byte-identical is at the bar, so it is dropped and, all dropped, the
// summary is reported omitted (X9(k)). A below-bar paraphrase still renders.
func TestComposeBody_SummaryRestatingItsOwnBodyLine_AtBarDropped(t *testing.T) {
	base := []candidateSpan{
		{text: "Alpha fact about the subject.", state: SpanMeasured, citations: []string{"c1"}, draftedNew: true},
		{text: "Beta fact about the subject.", state: SpanMeasured, citations: []string{"c1"}, draftedNew: true},
	}
	const merged = "Alpha and Beta merged into one sentence about the subject."
	compose := func(question string, statements []ComposeStatement) (string, error) {
		return "[1,2] " + merged + "\nSUMMARY\n[1,2] " + merged, nil
	}
	final, composedSummary, omitted := composeBody(base, "what about the subject?", compose, backing{})

	if len(final) != 1 || final[0].text != merged {
		t.Fatalf("composeBody final = %+v, want exactly one merged span %q", final, merged)
	}
	if composedSummary != nil || !omitted {
		t.Fatalf("composedSummary=%+v omitted=%v, want nil/true — a byte-identical restatement of its own "+
			"body line is AT the drill bar (D-134 X9(l)) and is dropped; all dropped = summary omitted (X9(k))",
			composedSummary, omitted)
	}

	const paraphrase = "In short, the subject has two notable properties."
	mixed := func(question string, statements []ComposeStatement) (string, error) {
		return "[1,2] " + merged + "\nSUMMARY\n[1,2] " + merged + "\n[1,2] " + paraphrase, nil
	}
	_, composedSummary, omitted = composeBody(base, "what about the subject?", mixed, backing{})
	if len(composedSummary) != 1 || composedSummary[0].Text != paraphrase || omitted {
		t.Fatalf("composedSummary=%+v omitted=%v, want only the below-bar paraphrase", composedSummary, omitted)
	}
}

// TestComposeBody_SummaryNotEchoingAnyBodySpan_StillRenders is the baseline non-echo control: a
// genuinely synthesised SUMMARY line (matching no base candidate's raw text and no composed body line's
// text at all) must render — the guard must detect an echo specifically, never suppress every composed
// summary as a side effect.
func TestComposeBody_SummaryNotEchoingAnyBodySpan_StillRenders(t *testing.T) {
	base := []candidateSpan{
		{text: "Alpha fact about the subject.", state: SpanMeasured, citations: []string{"c1"}, draftedNew: true},
		{text: "Beta fact about the subject.", state: SpanMeasured, citations: []string{"c1"}, draftedNew: true},
	}
	const merged = "Alpha and Beta merged into one sentence about the subject."
	const genuineSummary = "In short, the subject has two notable properties."
	compose := func(question string, statements []ComposeStatement) (string, error) {
		return "[1,2] " + merged + "\nSUMMARY\n[1,2] " + genuineSummary, nil
	}
	final, composedSummary, _ := composeBody(base, "what about the subject?", compose, backing{})

	if len(final) != 1 || final[0].text != merged {
		t.Fatalf("composeBody final = %+v, want exactly one merged span %q", final, merged)
	}
	if len(composedSummary) != 1 || composedSummary[0].Text != genuineSummary {
		t.Fatalf("composeBody composedSummary = %+v, want exactly one genuine (non-echo) span %q",
			composedSummary, genuineSummary)
	}
}
