package grounding

import "testing"

// 24RETR-P6 (filed 2026-09-03, priority raised 2026-09-06): a deterministic guard against certifying a
// claim's own figure against a passage that literally withholds it. The real measured case, verbatim
// from the ticket: served claim "SIS recruited *** new FTE staff against a target of *** in 2021/22",
// cited chunk containing the SAME redaction marker in place of both figures.

func TestRedactionGuard_ClaimedFigureAgainstRedactedPassage_Refuses(t *testing.T) {
	sentence := "SIS recruited *** new FTE staff against a target of *** in 2021/22."
	claim := "SIS recruited 214 new FTE staff against a target of 250 in 2021/22."
	if redactionGuard(sentence, claim) {
		t.Fatal("a claimed numeric figure against a passage that redacts that exact figure must be refused")
	}
}

func TestRedactionGuard_EchoedRedactionMarkerVerbatim_OutOfThisGuardsScope(t *testing.T) {
	// A claim that echoes "***" back rather than inventing a number asserts no PARSEABLE figure
	// (asterisks aren't digits, so extractQuantities finds nothing) -- this guard's own scope
	// precondition means it does not act here. That is correct, not a gap in THIS guard: an
	// echoed-marker claim is assertsAbsence's shape (cmd/scd/attribute.go), a different guard's
	// territory, not redactionGuard's. Pinned so a future change to extractQuantities that starts
	// parsing "***" as a value doesn't silently widen this guard's scope unnoticed.
	claim := "The budget was *** *** ***."
	if len(extractQuantities(claim)) != 0 {
		t.Fatal("extractQuantities now parses the redaction marker as a numeric token -- redactionGuard's scope precondition needs re-examining")
	}
	sentence := "Budget *** *** ***; Out-turn *** *** ***."
	if !redactionGuard(sentence, claim) {
		t.Fatal("a claim with no parseable figure must pass THIS guard regardless of the sentence -- refusing it here would be this guard over-reaching into assertsAbsence's own territory")
	}
}

func TestRedactionGuard_NoRedactionMarker_Passes(t *testing.T) {
	sentence := "SIS recruited 214 new FTE staff against a target of 250 in 2021/22."
	claim := "SIS recruited 214 new FTE staff in 2021/22."
	if !redactionGuard(sentence, claim) {
		t.Fatal("a genuine, unredacted figure in the sentence must not be refused")
	}
}

func TestRedactionGuard_ClaimAssertsNoFigure_Passes(t *testing.T) {
	// Scope precondition: a claim asserting no number cannot be citing a redacted one.
	sentence := "Budget *** *** ***; Out-turn *** *** ***."
	claim := "The budget figures in this annex are withheld."
	if !redactionGuard(sentence, claim) {
		t.Fatal("a claim asserting no numeric figure must not be refused by the redaction guard, whatever the sentence contains")
	}
}

func TestRedactionGuard_SingleAsteriskIsNotARedactionMarker(t *testing.T) {
	// A lone asterisk (a footnote marker, a bullet) is not the measured redaction shape -- 3+ only.
	sentence := "SIS recruited 214* new FTE staff in 2021/22."
	claim := "SIS recruited 214 new FTE staff in 2021/22."
	if !redactionGuard(sentence, claim) {
		t.Fatal("a single asterisk (footnote marker shape) must not be treated as a redaction placeholder")
	}
}

func TestRedactionGuard_MarkdownBoldWrapIsNotARedactionMarker(t *testing.T) {
	// The corpus census (this guard's own doc comment) found ZERO markdown-bold-wrap ("**word**")
	// instances in the real corpus, but the boundary requirement guards against one appearing in a
	// FUTURE document -- **word** is letter-adjacent on both sides, unlike the measured " *** "
	// standalone-token shape, so it must not be treated as redaction.
	sentence := "Recent activities of the Agencies, **budget increases** included 214 new FTE staff."
	claim := "The Agencies received 214 new FTE staff."
	if !redactionGuard(sentence, claim) {
		t.Fatal("a markdown bold-wrap (**word**) must not be treated as a redaction placeholder -- it is letter-adjacent, unlike the measured standalone-token shape")
	}
}

func TestRedactionGuard_RealCorpusShape_ThreeAsteriskStandaloneToken(t *testing.T) {
	// The dominant real-corpus shape, verbatim from the census: " *** ", "(***)", "“***”",
	// " ***.", " ***," -- all standalone, punctuation/whitespace-delimited.
	claim := "The budget was 250 million."
	for _, sentence := range []string{
		"Budget *** for the year in question.",
		"The total (***) was not disclosed.",
		"The figure was described as “***” in the annex.",
		"Expenditure of ***, against a target that was also withheld.",
	} {
		if redactionGuard(sentence, claim) {
			t.Errorf("expected refusal for real-corpus redaction shape %q", sentence)
		}
	}
}
