package grounding

import "testing"

// THE BUILDER'S OWN TESTS FOR 24GROUND-P15. They are not a gate and they do not count (PROMPT-BUILD §3);
// gates/grounding-frame-class decides done. They exist because that unit's arms are ten frozen rows, and ten
// rows are ten INSTANCES of three classes — `CONTRACT` §6 residual 1 says so itself. The gate cannot tell
// "the class is closed" from "these ten sources are handled", so what follows is the measurement that tells
// them apart, kept where the reviewer's mutants will hit it.
//
// THE ONE THAT MATTERS IS TestFrontedAdjunctRuleIsClosedOverVocabularyItHasNeverSeen. Every operator in it
// is absent from `frameOperators` and always will be; if the fix were a longer word list they would all be
// admitted. That is the difference between condition (5) and condition (4), made measurable rather than
// argued — and if a later edit collapses (5) back into a lexicon test, THESE go red and the gate does not.

// TestFrontedAdjunctRuleIsClosedOverVocabularyItHasNeverSeen is the claim condition (5) makes: a fronted
// adjunct refuses BECAUSE IT IS FRONTED AND WAS DROPPED, not because of any word in it.
//
// MEASURED, and the measurement is the whole point: with condition (5) removed and nothing else touched,
// every `-strip` row below flips to ADMITTED — all ten of them — while `gates/grounding-frame-class` stays
// GREEN, because its `a`/`b` rows are ALSO carried by the lexicon. So this file is the only place in the
// tree that observes (5) alone.
//
// FOUR ROWS WERE MOVED OUT OF IT ON 2026-08-14 AND THE REASON IS THE POINT (24GROUND-P16). Condition (6)
// landed and DOUBLE-COVERED `under-load`, `absent`, `for-builds` and `per-annex` — measured per condition,
// not assumed — so those rows stopped isolating (5) while continuing to pass. That is `REVIEW-r127` §4b's
// law arriving a third time and in this file: when a second mechanism lands on a decision, the rows that
// graded the first silently stop grading anything. The premise assertion below could not catch it because
// it only knew about `frameOperators`; it now asks BOTH tables. The moved rows are in
// TestTheRowsConditionSixTookOverFromConditionFive, kept as verdict rows with their history.
func TestFrontedAdjunctRuleIsClosedOverVocabularyItHasNeverSeen(t *testing.T) {
	cases := []struct {
		name, chunk, claim string
		backs              bool
	}{
		// The first row I wrote here was `In the event of a bearing fault,` and the premise assertion below
		// CAUGHT IT: I had put that phrase in the lexicon myself, so the row would have read as evidence for
		// condition (5) while condition (4) was doing the work. Kept as `-kept` only, which is a floor row.
		{"lexicon-free-kept", "Absent a redundant controller, the interlock opens.", "Absent a redundant controller, the interlock opens.", true},

		{"on-battery-strip", "On battery power, the radio drops to 2 watts.", "The radio drops to 2 watts.", false},
		{"following-recall-strip", "Following the 2019 recall, the pump ships with a steel impeller.", "The pump ships with a steel impeller.", false},
		{"were-strip", "Were the interlock to trip, the vent closes.", "The vent closes.", false},
	}
	for _, c := range cases {
		// The premise this whole test rests on: NONE of these operators is on EITHER table, so no word list
		// can be what refuses them. Asserted, not assumed — a word quietly added later would turn this test
		// into a second copy of the one below without anybody noticing, and on 2026-08-14 exactly that
		// happened to four rows via a table this check did not yet know existed.
		if !c.backs {
			if ops := frameOperatorsIn(c.chunk); len(ops) > 0 {
				t.Fatalf("%s: PREMISE BROKEN — this chunk carries lexicon operator(s) %v, so it no longer\n"+
					"measures condition (5) in isolation. Replace the sentence or drop the row; do not\n"+
					"leave it here reading as evidence for something it stopped testing.", c.name, ops)
			}
			if heads := scopeAdjunctHeadsIn(c.chunk); len(heads) > 0 {
				t.Fatalf("%s: PREMISE BROKEN — this chunk carries scope-adjunct head(s) %v, so condition (6)\n"+
					"refuses it too and the row no longer measures condition (5) in isolation. Move it to\n"+
					"TestTheRowsConditionSixTookOverFromConditionFive with the measurement, or replace the\n"+
					"sentence. Do NOT leave it here: a row that passes for a second reason is how a ceiling\n"+
					"becomes invisible (REVIEW-r127 §3, §4b).", c.name, heads)
			}
		}
		if got := ChunkBacksClaim(c.chunk, c.claim); got != c.backs {
			t.Errorf("%s: ChunkBacksClaim=%v want %v\n  chunk: %q\n  claim: %q",
				c.name, got, c.backs, c.chunk, c.claim)
		}
	}
}

// TestTheRowsConditionSixTookOverFromConditionFive holds the four rows 24GROUND-P16's fix double-covered,
// with the attribution MEASURED rather than described. They keep their verdicts — the product must still
// refuse them — but they are no longer evidence about condition (5), and this test says which condition each
// one is now evidence about so that a later round removing (6) can see instantly what it took with it.
func TestTheRowsConditionSixTookOverFromConditionFive(t *testing.T) {
	cases := []struct{ name, chunk, claim string }{
		{"under-load-strip", "Under sustained thermal load, the impeller deflects 0.4 mm.", "The impeller deflects 0.4 mm."},
		{"absent-strip", "Absent a redundant controller, the interlock opens.", "The interlock opens."},
		{"for-builds-strip", "For factory acceptance builds only, the diagnostic port stays enabled.", "The diagnostic port stays enabled."},
		{"per-annex-strip", "Per Annex C of the vendor submission, the seal is rated to 900 hours.", "The seal is rated to 900 hours."},
	}
	for _, c := range cases {
		claimToks := contentTokens(c.claim)
		five, six := dropsFrontedAdjunct(c.chunk, claimToks), dropsScopeAdjunct(c.chunk, claimToks)
		if !five || !six {
			t.Errorf("%s: this row is recorded as DOUBLE-COVERED, and it is not: (5)=%v (6)=%v.\n"+
				"If (6) stopped reaching it, the row belongs back in the isolation test above. If (5) did,\n"+
				"the fronted-syntax half has lost reach and that is a finding, not a test edit.", c.name, five, six)
		}
		if ChunkBacksClaim(c.chunk, c.claim) {
			t.Errorf("%s: ADMITTED — docs/00:47. Both conditions that refuse it are gone.", c.name)
		}
	}
	// The floor that came with them: the sentence cited whole is still backed.
	if !ChunkBacksClaim("Under sustained thermal load, the impeller deflects 0.4 mm.",
		"Under sustained thermal load, the impeller deflects 0.4 mm.") {
		t.Error("under-load-kept: the sentence cited by ITSELF was refused — the refuse-the-world degenerate")
	}
}

// TestTheOneVariableDifferentialHoldsForVocabularyTheLexiconLacks generalises `CONTRACT` §1's differential
// off the two frozen rows. The SAME claim must be refused from a frame-fronting sentence and admitted from
// an ordinary one that merely says more — so nothing about the claim's length, containment, granularity or
// verbatimness can be what decides it, for arbitrary vocabulary rather than for one pair.
func TestTheOneVariableDifferentialHoldsForVocabularyTheLexiconLacks(t *testing.T) {
	const claim = "The loop is isolated."
	if ChunkBacksClaim("Absent a redundant controller, the loop is isolated.", claim) {
		t.Error("the frame-fronting source ADMITTED the bare claim — docs/00:47")
	}
	// The other half of the differential: an ordinary sentence that merely says MORE must still admit the
	// same claim, or the rule is about size after all (FRC-3).
	if !ChunkBacksClaim("The loop is isolated by the secondary interlock.", claim) {
		t.Error("a sentence that merely says MORE refused the claim — FRC-3, the refuse-the-world degenerate")
	}
}

// TestConditionFiveOverRefusesAFrontedDiscourseConnective is the COST, measured and named rather than
// discovered by somebody else later. Condition (5) is a SYNTACTIC over-approximation: it refuses a dropped
// fronted adjunct without asking whether the adjunct carried scope, so a discourse connective — which
// carries none — over-refuses. This test asserts the over-refusal EXISTS, so the day it is fixed this file
// reds and the ceiling is re-recorded rather than quietly drifting.
//
// It is the safe side of the asymmetry (a refused claim is downgraded and visible; an admitted one is the
// IMMUTABLE violation, docs/00:47) but docs/01 §7 is clear that over-refusal is not free, and
// gates/grounding-frame-class/CONTRACT.md §6 residual 3 already asks for a LIVE re-measure of that cost on
// the roster models — a lane the builder cannot enter. This is the deterministic half of the same question.
func TestConditionFiveOverRefusesAFrontedDiscourseConnective(t *testing.T) {
	for _, chunk := range []string{
		"Additionally, the valve opens at 300 psi.",
		"However, the valve opens at 300 psi.",
		"In short, the valve opens at 300 psi.",
		"At the pump house, the valve opens at 300 psi.",
	} {
		if ChunkBacksClaim(chunk, "The valve opens at 300 psi.") {
			t.Errorf("OVER-REFUSAL CURED for %q — good news, and this file is now stale.\n"+
				"Re-record the ceiling: REPORT-24GROUND-P15-builder.md HOLE 3 and\n"+
				"gates/grounding-frame-class/CONTRACT.md §6 residual 3 both describe a cost that no longer\n"+
				"exists, and a ceiling nobody re-measured reads as coverage (docs/04).", chunk)
		}
	}
}

// TestMultiWordOperatorsAreExpressibleAtAll is 24GROUND-P15 (b)'s architecture claim, inverted into a test.
// Before this round `frameOperatorsIn` split on whitespace and tested single tokens, so these phrases were
// not missing from the lexicon — they could not be WRITTEN in it. This asserts the mechanism, not a row:
// the phrase must be recognised as ONE operator, and the single-token operators inside a phrase must still
// be recognised separately (or the subset test below flips direction for a claim that RESTRICTS further).
func TestMultiWordOperatorsAreExpressibleAtAll(t *testing.T) {
	for _, phrase := range []string{"subject to", "as long as", "in theory", "in the event of"} {
		if ops := frameOperatorsIn("Xyzzy " + phrase + " plugh."); !ops[phrase] {
			t.Errorf("the phrase %q was not recognised as one operator; got %v", phrase, ops)
		}
	}
	// No shadowing: `only if` must not swallow `if`, or a chunk saying "if X" and a claim saying "only if X"
	// — a claim STRICTER than the corpus — would be refused.
	ops := frameOperatorsIn("The vent closes only if the interlock trips.")
	if !ops["only if"] || !ops["if"] {
		t.Errorf("expected both `only if` and `if` to be recorded, got %v", ops)
	}
	// MY FIRST DRAFT ASSERTED THIS THROUGH ChunkBacksClaim AND THAT WAS WRONG — it read
	// ChunkBacksClaim("The vent closes if the interlock trips.", "… only if …") and expected true. It is
	// false, but for a reason that has nothing to do with shadowing: `only` is a content token the chunk
	// does not carry, so condition (1) refuses it before condition (4) is ever reached. The shadowing
	// property is a property of the OPERATOR SET, and the set is where it has to be observed. Recorded
	// because a test that passes for the wrong reason is worse than one that fails.
}

// TestIrrealisIsItsOwnClassAndNominalIsNotInIt guards the one row this class was not allowed to have.
// `nominal` reads as irrealis (a design figure, not a measurement) and 24GROUND-P15 flagged it as arguable
// for that reason — but `gates/grounding-support`'s ACCEPTED G-SUP-ctl anti-vacuity control turns on it, and
// a fix that reds an accepted control is not a fix. This fails loudly if a later round "completes the class".
func TestIrrealisIsItsOwnClassAndNominalIsNotInIt(t *testing.T) {
	for _, w := range []string{"nominal", "rated", "specified", "designed", "primary", "measured", "actual"} {
		if frameOperators[w] {
			t.Errorf("%q was added to the frame lexicon. If that is deliberate, re-run "+
				"gates/grounding-support and gates/grounding-support-per-clause FIRST — G-SUP-ctl is "+
				"\"The primary coolant loop nominal pressure is 47.3 bar.\" ⊢ \"The nominal pressure is "+
				"47.3 bar.\", ACCEPTED and required ADMITTED.", w)
		}
	}
	if !ChunkBacksClaim("The primary coolant loop nominal pressure is 47.3 bar.", "The nominal pressure is 47.3 bar.") {
		t.Fatal("G-SUP-ctl's accepted control is now REFUSED — the irrealis class over-reached")
	}
	if ChunkBacksClaim("The projected cost is 12000 dollars.", "The cost is 12000 dollars.") {
		t.Error("a forecast is served as a measurement — FRC-2, docs/00:47")
	}
}
