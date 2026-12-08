package grounding

import (
	"context"
	"testing"
)

// claimContentFloor / isInBandRefusal are the A1 fix for CONTENTLESS-CLAIM GATE-TRANSPARENCY (docket #7,
// ticket #8, dogfood 2026-09-10): "I don't know" served class=measured at 0.9766 against an unrelated
// APPLIANCE chunk because every OTHER deterministic guard is vacuously true over a claim that asserts no
// content. These tests assert on the guard directly, the same posture entity_test.go and
// numeric_unit_test.go take toward their own guards — the full veto applies several other necessary
// conditions unrelated to this one axis.

func TestClaimContentFloor_BareInBandRefusalRefuses(t *testing.T) {
	// The live pinned case: any chunk, including one wholly unrelated to the question, must not back this.
	chunk := "The appliance's architecture separates the mission store from the self-knowledge store."
	for _, claim := range []string{
		"I don't know.",
		"I do not know",
		"It depends.",
		"It is unclear.",
		"Unclear.",
		"I cannot determine this.",
		"There is no way to know.",
		"Not enough information.",
	} {
		if ChunkBacksClaim(chunk, claim) {
			t.Fatalf("claim %q is a bare in-band refusal and asserts nothing checkable — ChunkBacksClaim must refuse it, "+
				"regardless of chunk", claim)
		}
	}
}

func TestClaimContentFloor_HedgeLeadingWithNoCheckableContentRefuses(t *testing.T) {
	chunk := "SIS recruited 172 new staff members in the 2019 financial year."
	claim := "I don't know the answer to this question."
	if ChunkBacksClaim(chunk, claim) {
		t.Fatal("claim leads with a hedge phrase and asserts nothing checkable beyond it — must be refused")
	}
}

func TestClaimContentFloor_HedgeLeadingWithRealContentIsNotCaught(t *testing.T) {
	// The floor must not over-refuse: a claim that HEDGES and then asserts a real, checkable fact still has
	// a fact for the rest of the veto to grade — the floor's job is to recognize contentless claims, not to
	// refuse anything mentioning uncertainty.
	claim := "I don't know the exact figure, but SIS recruited 172 new staff in 2019."
	if !claimContentFloor(claim) {
		t.Fatal("claim carries real checkable content (SIS, 172, 2019) after the hedge — claimContentFloor " +
			"must not refuse it; a different guard's job to grade whether the chunk actually backs it")
	}
}

func TestClaimContentFloor_OrdinaryClaimWithNoEntityOrNumberIsNotCaught(t *testing.T) {
	// The floor recognizes KNOWN in-band-refusal shapes, not "any claim lacking an entity or a number" —
	// that would over-refuse ordinary qualitative prose claims this corpus genuinely contains.
	if !claimContentFloor("The pump requires regular maintenance to operate safely.") {
		t.Fatal("an ordinary qualitative claim, not a refusal shape, must not be caught by claimContentFloor")
	}
}

func TestClaimContentFloor_RealClaimWithEntitiesAndNumbersPasses(t *testing.T) {
	if !claimContentFloor("SIS recruited 172 new staff members in the 2019 financial year.") {
		t.Fatal("a genuine, content-bearing claim must not be refused by claimContentFloor")
	}
}

func TestIsInBandRefusal_CaseAndPunctuationInsensitive(t *testing.T) {
	for _, claim := range []string{"IT DEPENDS.", "  it depends  ", "It Depends"} {
		if !isInBandRefusal(claim) {
			t.Fatalf("claim %q should normalize to a recognized in-band-refusal phrase", claim)
		}
	}
}

func TestIsInBandRefusal_SubstringInsideRealClaimDoesNotMatch(t *testing.T) {
	// "unclear" is a bare-refusal phrase, but it must be matched WHOLE-CLAIM, not as a substring search —
	// a genuine corpus sentence reporting that something is unclear, with a real citation-worthy subject,
	// is a different shape from the generator emitting "unclear" in place of an answer.
	claim := "The report states that the department's staffing trajectory beyond 2027 remains unclear pending the next spending review."
	if isInBandRefusal(claim) {
		t.Fatal("a real, content-bearing sentence that happens to use the word 'unclear' must not match " +
			"as a bare in-band refusal")
	}
}

func TestChunkEntailmentScore_ContentlessClaimScoresZero(t *testing.T) {
	v := NewLexicalVeto()
	chunk := "The appliance's architecture separates the mission store from the self-knowledge store."
	score := v.ChunkEntailmentScore(context.Background(), chunk, "I don't know.")
	if score != 0 {
		t.Fatalf("ChunkEntailmentScore for a bare in-band refusal must be 0, got %v", score)
	}
}

func TestWholeChunkEntailmentScore_ContentlessClaimScoresZero(t *testing.T) {
	v := NewLexicalVeto()
	chunk := "The appliance's architecture separates the mission store from the self-knowledge store."
	score := v.WholeChunkEntailmentScore(context.Background(), chunk, "It is unclear.")
	if score != 0 {
		t.Fatalf("WholeChunkEntailmentScore for a bare in-band refusal must be 0, got %v", score)
	}
}
