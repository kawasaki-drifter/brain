package grounding

import "testing"

// numericGuard's unit slot was derived BY POSITION — extractQuantities took the next whitespace field as
// the number's unit — so the guard's verdict turned on the token that happened to FOLLOW the number in the
// chunk rather than on anything about the number. Measured before the repair: the guard refused
// "commissioned in 1998." against a chunk reading "commissioned in 1998 and …", the only difference being
// the appended word, while "commissioned in 1998 and" passed.
//
// THIS ASSERTS ON numericGuard AND NOT ON ChunkBacksClaim, deliberately. The full veto applies five other
// necessary conditions — the frame OPERATORS the sentence uses (24GROUND-P14) among them — and several of
// the tails below trip those for reasons that have nothing to do with numbers ("after", "per" and "under"
// are frame operators, and their refusal is that condition working). Asserting the axis through the whole
// veto would either bake those unrelated refusals into this test or pressure someone to weaken the frame
// condition to make a NUMERIC test pass. The unit under repair is the guard, so the guard is what is asked.
//
// THE GROUP MEMBERS ARE GENERATED, NOT AUTHORED: the axis is "whatever token follows the value", so a
// hand-written list would only ever cover the words the author thought of — which is how a fix for "and"
// leaves "following" broken.
func TestNumericGuardVerdictIsIndependentOfTheFollowingToken(t *testing.T) {
	const claim = "The bridge was commissioned in 1998."
	tails := []string{
		"and has carried traffic since.",
		"following the county survey.",
		"after a two-year build.",
		"despite the funding dispute.",
		"whereupon the toll was lifted.",
		"; the toll was lifted that year.",
		", the year the toll was lifted.",
		"per the county register.",
		"under the old numbering.",
		"annually reviewed thereafter.",
		"",
	}
	for _, tail := range tails {
		chunk := "The bridge was commissioned in 1998 " + tail
		if !numericGuard(chunk, claim) {
			t.Errorf("the token FOLLOWING the value changed the numeric verdict — same value, same claim:\n"+
				"  chunk: %q\n  claim: %q\n  numericGuard=false want true", chunk, claim)
		}
	}
	// THE CONTROL. The same claim against a chunk stating a DIFFERENT year must still be refused, or the
	// property above is satisfied by a guard that stopped discriminating on VALUE as well as on unit —
	// the degenerate "return true" this axis must not become.
	for _, tail := range tails {
		chunk := "The bridge was commissioned in 2005 " + tail
		if numericGuard(chunk, claim) {
			t.Errorf("a SUBSTITUTED year passed the numeric guard:\n  chunk: %q\n  claim: %q", chunk, claim)
		}
	}
}

// The discrimination that is REAL — a wrong value is a measured fabrication (docs/00:47) — asserted end to
// end, so the bare-value repair above cannot be mistaken for permission to admit a wrong number. These run
// through the whole veto because refusal is the safe direction: no other condition can turn a refusal into
// an admission, so a passing arm here is evidence about the guard and not about its neighbours.
func TestSubstitutedValuesAreStillRefused(t *testing.T) {
	cases := []struct{ chunk, claim string }{
		{"The valve opens at 50 psi.", "The valve opens at 90 psi."},
		{"Load testing found the deck capable of bearing 40 tonnes.", "The deck can bear 90 tonnes."},
		{"The screens are cleaned 26 times annually.", "The screens are cleaned 52 times annually."},
		{"The valve opens at 50 psi and the pump runs at 90 rpm.", "The valve opens at 90 psi."},
	}
	for _, c := range cases {
		if ChunkBacksClaim(c.chunk, c.claim) {
			t.Errorf("a substituted value was ADMITTED (a measured, cited fabrication):\n"+
				"  chunk: %q\n  claim: %q", c.chunk, c.claim)
		}
	}
}
