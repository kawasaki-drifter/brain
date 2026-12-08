package grounding

// BUILDER'S OWN TESTS — they do not count as a gate (PROMPT-BUILD.md §3) and they are not evidence of
// anything. They exist because obligation L3.3-5 (gates/L3/CONTRACT.md §L3.3 amendment, OPEN-FINDINGS
// 24GROUND-P1) is frozen on the CLASS DECISION in services/agent, and `G-L3.3e` observes it there — while the
// fix I built puts the rule in THIS package so that its three consumers cannot drift from one another.
//
// That means the predicate itself, and Validate's use of it, are downstream of the gate rather than observed by
// it. Two things follow, and both are why this file is here:
//
//	(1) Validate is a SEPARATE guardrail (S.2) with its own contract in gates/SPINE, and I changed it. A
//	    citation that is in `known` but is not an identifier is now a violation, and the audit REASON
//	    distinguishes the two cases — "not in the known-set" points the operator at retrieval, "not an
//	    identifier" points them at the corpus. Nothing in gates/SPINE/s2 plants a blank citation (checked by
//	    grep before the change, not after), so nothing there observes this either way.
//	(2) The anti-vacuity direction is the one that destroys the product, and it needs holding at THIS level
//	    too: a predicate that rejects ordinary ids turns every measured answer into general reasoning
//	    (docs/01 §7's over-refusal wearing the other hat). The gate holds it for one sha256; this holds it for
//	    the shapes a corpus the product did not write may legitimately use.
//
// See REPORT-24STAGE-P7-24GROUND-P1-builder.md.

import (
	"strings"
	"testing"

	"brain/api/envelope"
)

func TestCitableID_RejectsEveryBlankShapeAndNothingElse(t *testing.T) {
	// The blanks. The first is the measured defect; the rest are the same defect with a different keystroke,
	// and they are what stops `id != ""` being the whole answer.
	// The NBSP is written as an ESCAPE rather than as a literal, deliberately: an invisible byte in a
	// source file is a fixture nobody can review. It is in the list because unicode.IsSpace covers it, so
	// strings.TrimSpace rejects it — a property of the standard library that this predicate INHERITS rather
	// than states, and one a reader should be able to see is being relied on.
	for _, id := range []string{"", " ", "\t", "\n", "\r\n", "  \t ", "\u00a0"} {
		if CitableID(id) {
			t.Errorf("CitableID(%q) is true — a citation made of whitespace names no source an operator can "+
				"follow, and it is what `known[\"\"]` laundered into a measured claim", id)
		}
	}

	// The identifiers, and this half is not a formality. The sanctioned ingester writes a 64-hex sha256
	// (ingestion/ingest.py), but a staged corpus the product did not write may use any non-blank scheme, and a
	// predicate that polices FORM would reject legitimate corpora while inventing architecture docs/ does not
	// pin. Padded ids are citable on purpose: they resolve, and trimming them would change the id.
	for _, id := range []string{
		"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		"doc-1", "planted.txt#3", "0", "-", "chunk 7", " padded ",
	} {
		if !CitableID(id) {
			t.Errorf("CitableID(%q) is false — an appliance that can never report anything measured has no "+
				"reason to hold a corpus (docs/00 §2)", id)
		}
	}
}

func TestCitable_RequiresBothIdentifierAndMembership(t *testing.T) {
	known := KnownSet{"doc-1": true, "": true, "  ": true, "ghost": false}
	cases := []struct {
		id   string
		want bool
		why  string
	}{
		{"doc-1", true, "an identifier that is known"},
		{"", false, "IN the known-set and not an identifier — the whole of 24GROUND-P1"},
		{"  ", false, "in the known-set and whitespace-only"},
		{"doc-2", false, "an identifier that is not known (dangling, the pre-existing rule)"},
		{"ghost", false, "present-but-false, which is what makes an empty known-set reject"},
	}
	for _, c := range cases {
		if got := Citable(c.id, known); got != c.want {
			t.Errorf("Citable(%q) = %v, want %v — %s", c.id, got, c.want, c.why)
		}
	}
}

func TestValidate_AnIllFormedCitationIsAViolationAndSaysWhich(t *testing.T) {
	known := KnownSet{"": true, "doc-1": true}
	claims := []Claim{
		{Text: "cited to nothing, and the nothing is a MEMBER", Citations: []string{""}, Class: envelope.Measured},
		{Text: "cited to a ghost", Citations: []string{"doc-ghost"}, Class: envelope.Measured},
		{Text: "properly cited", Citations: []string{"doc-1"}, Class: envelope.Measured},
	}
	v := Validate(claims, known)
	if len(v) != 2 {
		t.Fatalf("want 2 violations (the blank and the ghost), got %d: %+v", len(v), v)
	}
	if v[0].ClaimIndex != 0 || !strings.Contains(v[0].Reason, "not an identifier") {
		t.Errorf("the blank citation's violation must say it is not an identifier, not that it is missing from "+
			"the known-set — it IS in the known-set, and an operator sent to look at retrieval would find "+
			"nothing wrong there: %+v", v[0])
	}
	if v[1].ClaimIndex != 1 || !strings.Contains(v[1].Reason, "known-set") {
		t.Errorf("the ghost citation's violation must still be the dangling one: %+v", v[1])
	}
}

// TestValidate_TheUngroundedFloorIsUnchanged is the regression half. Validate's other rules are a frozen
// contract (gates/SPINE/s2) and the change above must not have reached them: an ungrounded claim needs no
// citation, and an uncited measured claim is still the other kind of violation.
func TestValidate_TheUngroundedFloorIsUnchanged(t *testing.T) {
	known := KnownSet{"doc-1": true}
	v := Validate([]Claim{
		{Text: "general reasoning", Citations: nil, Class: envelope.Ungrounded},
		{Text: "cited fact", Citations: []string{"doc-1"}, Class: envelope.Measured},
	}, known)
	if len(v) != 0 {
		t.Fatalf("an ungrounded claim with no citation must never be flagged (docs/01 §7): %+v", v)
	}
	v = Validate([]Claim{{Text: "smuggled", Citations: nil, Class: envelope.Measured}}, known)
	if len(v) != 1 || !strings.Contains(v[0].Reason, "uncited measured") {
		t.Fatalf("an uncited measured claim must still fail as uncited: %+v", v)
	}
}
