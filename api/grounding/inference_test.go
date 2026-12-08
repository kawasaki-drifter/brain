package grounding

import (
	"testing"

	"brain/api/envelope"
)

// D4 instrument-growth coverage for PremisesCertified (inference.go) — builder-owned, not gates/: this
// function has no production caller yet (D1 is unbuilt), so there is nothing for a gates/ acceptance
// test to observe the EFFECT of. These pin the CONTRACT stated in inference.go's doc comment so the
// reviewer has a ready-made, already-tested primitive when D1 wires it in.

func TestPremisesCertified_TwoDistinctMeasuredPremises_Certified(t *testing.T) {
	served := []Claim{
		{Text: "SA80 is an assault rifle", Citations: []string{"sa80-row"}, Class: envelope.Measured},
		{Text: "L119A1 is a carbine designated a rifle", Citations: []string{"l119a1-row"}, Class: envelope.Measured},
	}
	if !PremisesCertified([]string{"sa80-row", "l119a1-row"}, served) {
		t.Fatal("two distinct citations, each on a measured claim, must certify")
	}
}

func TestPremisesCertified_NoPremises_NeverCertified(t *testing.T) {
	served := []Claim{
		{Text: "x", Citations: []string{"a"}, Class: envelope.Measured},
	}
	if PremisesCertified(nil, served) {
		t.Fatal("no premise, no inference — an empty premise list must never certify")
	}
	if PremisesCertified([]string{}, served) {
		t.Fatal("empty premise slice must never certify")
	}
}

func TestPremisesCertified_SinglePremise_NeverCertified(t *testing.T) {
	// The ≥2-distinct-chunk-premise floor: one premise restated is a paraphrase, not an inference, and
	// must never certify even when that one premise is genuinely measured — this is the laundering
	// vector the floor exists to close (a refused single-source draft relabeled "inferred").
	served := []Claim{
		{Text: "x", Citations: []string{"a"}, Class: envelope.Measured},
	}
	if PremisesCertified([]string{"a"}, served) {
		t.Fatal("a single premise citation must never certify, regardless of its own class")
	}
}

func TestPremisesCertified_RepeatedCitation_NotTwoDistinct(t *testing.T) {
	// Naming the same citation twice is not two premises — it is one premise, named twice.
	served := []Claim{
		{Text: "x", Citations: []string{"a"}, Class: envelope.Measured},
	}
	if PremisesCertified([]string{"a", "a"}, served) {
		t.Fatal("a repeated citation must not be counted as two distinct premises")
	}
}

func TestPremisesCertified_PremiseNotEntailed_UncitedByAnyMeasuredClaim(t *testing.T) {
	// D4's named bad-inference shape: "premise not entailed" — a claimed premise that isn't actually a
	// citation on any measured claim in the served set (invented, or belongs only to a non-measured
	// claim). Neither may certify, even paired with a genuinely measured second premise.
	served := []Claim{
		{Text: "SA80 is an assault rifle", Citations: []string{"sa80-row"}, Class: envelope.Measured},
	}
	if PremisesCertified([]string{"sa80-row", "not-in-served-set"}, served) {
		t.Fatal("a premise citation absent from the served measured set must never certify")
	}
}

func TestPremisesCertified_PremiseCitedOnlyByNonMeasuredClaim_NotCertified(t *testing.T) {
	// A citation carried only by an inferred/computed/ungrounded claim does not certify as a premise —
	// promotion up the lattice is exactly what provenance.go's Derive/CanCiteAs forbid, and a premise
	// inherits the same floor.
	served := []Claim{
		{Text: "measured premise", Citations: []string{"a"}, Class: envelope.Measured},
		{Text: "an inferred claim, not eligible as a premise", Citations: []string{"b"}, Class: envelope.Inferred},
	}
	if PremisesCertified([]string{"a", "b"}, served) {
		t.Fatal("a citation carried only by a non-measured claim must not certify as a premise")
	}
}

func TestPremisesCertified_BlankCitation_NeverCertified(t *testing.T) {
	served := []Claim{
		{Text: "x", Citations: []string{"a"}, Class: envelope.Measured},
		{Text: "y", Citations: []string{"b"}, Class: envelope.Measured},
	}
	if PremisesCertified([]string{"a", "  "}, served) {
		t.Fatal("a blank citation names nothing and must never certify")
	}
}

func TestPremisesCertified_ThreeDistinctMeasuredPremises_Certified(t *testing.T) {
	// The floor is "two or more", not "exactly two" — the Bolton synthesis case (docket #9, three body
	// paragraphs) needs three premises to certify.
	served := []Claim{
		{Text: "p1", Citations: []string{"a"}, Class: envelope.Measured},
		{Text: "p2", Citations: []string{"b"}, Class: envelope.Measured},
		{Text: "p3", Citations: []string{"c"}, Class: envelope.Measured},
	}
	if !PremisesCertified([]string{"a", "b", "c"}, served) {
		t.Fatal("three distinct measured premises must certify")
	}
}
