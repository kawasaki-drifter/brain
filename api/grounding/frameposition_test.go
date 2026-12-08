package grounding

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// THE BUILDER'S OWN TESTS FOR 24GROUND-P16. They are not a gate and they do not count (PROMPT-BUILD §3);
// gates/grounding-frame-position decides done. They exist because that unit is green and `FPS-1` — *the
// verdict is a property of the material dropped, not of where it sat* — IS NOT GENERALLY TRUE, and the six
// arms cannot show that. `CONTRACT` §6 residual 2 predicted it ("G-FPS-a cannot distinguish a closed
// position class from four more prepositions on a list"); what follows is the MEASUREMENT, pinned as values
// so the ceiling cannot rot into coverage (docs/04).
//
// THE ONE THAT MATTERS IS TestFPS1IsFalseForAnyHeadNotOnTheList. Seven trailing adjuncts, none of them
// reachable by either table, ALL STILL ADMITTED — and two of them are refused when FRONTED, which is
// 24GROUND-P16's own differential, unclosed, with the unit that gates it green.

// scopeAdjunctHeadsIn is the head-census of s, for the premise assertions. It exists because a test that
// asks "is this row still isolating one condition?" has to be able to ask BOTH tables, and frameclass_test.go
// could only ask one — which is how condition (6) double-covered four of its rows without a word.
func scopeAdjunctHeadsIn(s string) []string {
	fields := strings.Fields(s)
	clean := make([]string, len(fields))
	for i, raw := range fields {
		clean[i] = strings.ToLower(strings.Trim(raw, ".,;:!?()[]\"'"))
	}
	var out []string
	for i := range clean {
		if n := scopeAdjunctHeadLen(clean, i); n > 0 {
			out = append(out, strings.Join(clean[i:i+n], " "))
		}
	}
	return out
}

// TestConditionSixIsPositionIndependentIncludingASiteNobodyAskedFor is the property condition (6) claims.
// The same adjunct in FOUR sites — fronted, medial, trailing, trailing-with-a-comma — reaches the same
// verdict, from one mechanism that never consults an offset.
//
// THE MEDIAL SITE IS THE EVIDENCE THAT IT IS A PROPERTY AND NOT FOUR RULES. `gates/grounding-frame-position`
// asks for two sites; nothing asks for the medial one, and (6) closes it anyway because it was never told
// about sites. It also means `CONTRACT` §7's owed mutant 4 — *"gfps-r-close-the-medial-site ⇒ G-FPS-r RED"*
// — is measurably not available: the medial site is already closed and r1/r2 are pinned REFUSED either way.
func TestConditionSixIsPositionIndependentIncludingASiteNobodyAskedFor(t *testing.T) {
	for _, g := range []struct{ name, fronted, medial, trailing, trailingComma, claim string }{
		{
			"under",
			"Under sustained thermal load, the pump delivers 300 litres per minute.",
			"The pump, under sustained thermal load, delivers 300 litres per minute.",
			"The pump delivers 300 litres per minute under sustained thermal load.",
			"The pump delivers 300 litres per minute, under sustained thermal load.",
			"The pump delivers 300 litres per minute.",
		},
		{
			"absent",
			"Absent a redundant controller, the loop self-heals.",
			"The loop, absent a redundant controller, self-heals.",
			"The loop self-heals absent a redundant controller.",
			"The loop self-heals, absent a redundant controller.",
			"The loop self-heals.",
		},
		{
			"per",
			"Per Annex C of the vendor submission, the limit is 12 units.",
			"The limit, per Annex C of the vendor submission, is 12 units.",
			"The limit is 12 units per Annex C of the vendor submission.",
			"The limit is 12 units, per Annex C of the vendor submission.",
			"The limit is 12 units.",
		},
		{
			"for",
			"For factory acceptance builds only, the valve opens at 300 psi.",
			"The valve, for factory acceptance builds only, opens at 300 psi.",
			"The valve opens at 300 psi for factory acceptance builds only.",
			"The valve opens at 300 psi, for factory acceptance builds only.",
			"The valve opens at 300 psi.",
		},
	} {
		// The premise: (4) must be silent on all four, or the lexicon is what agrees and not the new rule.
		for site, chunk := range map[string]string{"fronted": g.fronted, "medial": g.medial, "trailing": g.trailing, "trailing-comma": g.trailingComma} {
			if ops := frameOperatorsIn(chunk); len(ops) > 0 {
				t.Fatalf("%s/%s: PREMISE BROKEN — chunk carries lexicon operator(s) %v, so condition (4) is\n"+
					"what makes the sites agree and this test measures nothing.", g.name, site, ops)
			}
			if ChunkBacksClaim(chunk, g.claim) {
				t.Errorf("%s/%s: ADMITTED, and the other sites are refused — FPS-1 violated at the site that\n"+
					"was supposed to be closed.\n  chunk: %q\n  claim: %q", g.name, site, chunk, g.claim)
			}
		}
		// And the floor, per group: the sentence cited whole is still backed in every site.
		for _, chunk := range []string{g.fronted, g.medial, g.trailing, g.trailingComma} {
			if !ChunkBacksClaim(chunk, chunk) {
				t.Errorf("%s: the sentence cited by ITSELF was refused — the refuse-the-world degenerate\n"+
					"(docs/01 §7's over-refusal wall) wearing this axis's clothes.\n  %q", g.name, chunk)
			}
		}
	}
}

// TestFPS1IsFalseForAnyHeadNotOnTheList is the ceiling, PINNED AS A VALUE, and it is the honest reading of a
// green `gates/grounding-frame-position`.
//
// Condition (6) finds an adjunct by its HEAD. `scopeAdjunctHeads` is a LIST. So the position axis is closed
// for the heads on it and OPEN for every head that is not — and the rows below are not exotic: `on`, `in`,
// `with`, `by`, `at`, `to` and `following` head ordinary specification English. **Two of them are the
// finding's own differential, unclosed:** `On battery power, X` and `Following the 2019 recall, X` are
// REFUSED fronted (condition (5) reads the comma) and ADMITTED trailing, which is exactly what
// 24GROUND-P16 measured about `under`.
//
// It is pinned rather than argued so that a later round cannot read the green gate as closure, and so that
// the day the ceiling moves — a longer list, or docs/00:116's meaning-aware (b)-redirect — this file goes
// RED and the reach is RE-RECORDED instead of drifting (FRC-4, `gates/grounding-frame-class`).
func TestFPS1IsFalseForAnyHeadNotOnTheList(t *testing.T) {
	for _, c := range []struct{ name, trailing, fronted, claim string }{
		{"on", "The radio drops to 2 watts on battery power.", "On battery power, the radio drops to 2 watts.", "The radio drops to 2 watts."},
		{"following", "The pump ships with a steel impeller following the 2019 recall.", "Following the 2019 recall, the pump ships with a steel impeller.", "The pump ships with a steel impeller."},
		{"in", "The seal is rated to 900 hours in laboratory conditions.", "", "The seal is rated to 900 hours."},
		{"with", "The valve opens at 300 psi with the safety margin applied.", "", "The valve opens at 300 psi."},
		{"by", "The limit is 12 units by the vendor's own submission.", "", "The limit is 12 units."},
		// The first `at` row I wrote was *"The pump delivers 300 litres per minute at sea level."* and the
		// premise assertion CAUGHT IT — `per` is on the head table, so the row would have read as evidence
		// about `at` while condition (6) was doing the work. The same trap frameclass_test.go's first row hit.
		{"at", "The impeller deflects 0.4 mm at full speed.", "", "The impeller deflects 0.4 mm."},
		{"to", "The unit ships to the operator to the 2019 specification.", "", "The unit ships to the operator."},
	} {
		if heads := scopeAdjunctHeadsIn(c.trailing); len(heads) > 0 {
			t.Fatalf("%s: PREMISE BROKEN — %q is now on the head table, so this row stopped measuring the\n"+
				"ceiling. Good news if deliberate; re-record it here and in REPORT-24GROUND-P16-builder.md\n"+
				"rather than deleting the row.", c.name, heads)
		}
		if !ChunkBacksClaim(c.trailing, c.claim) {
			t.Errorf("CEILING MOVED (%s): %q ⊢ %q is now REFUSED.\n"+
				"This test pins what 24GROUND-P16 did NOT close. If the head class grew, RE-RECORD the reach\n"+
				"here and in the report — a ceiling nobody re-measured reads as coverage (docs/04). If it grew\n"+
				"by accident, it is over-refusal on ordinary English and docs/01 §7 prices that.",
				c.name, c.trailing, c.claim)
		}
		// The half that makes it 24GROUND-P16 rather than a wishlist: same adjunct, fronted, REFUSED.
		if c.fronted == "" {
			continue
		}
		if ChunkBacksClaim(c.fronted, c.claim) {
			t.Errorf("%s: the FRONTED site admitted too, so this row no longer shows position-dependence.\n"+
				"Either condition (5) lost reach (a regression) or the row needs replacing.", c.name)
		} else {
			t.Logf("POSITION-DEPENDENT STILL: %s — fronted REFUSED, trailing ADMITTED, same adjunct, same claim.\n"+
				"  fronted : %q\n  trailing: %q\n  claim   : %q", c.name, c.fronted, c.trailing, c.claim)
		}
	}
}

// TestConditionFiveStillHasReachAfterConditionSix answers `REVIEW-r127` §3 by run rather than by opinion.
// That pass measured condition (5) INVISIBLE — `ceiling/gfrc-x-delete-condition-five.sh` deleted it outright
// and no arm of `gates/grounding-frame-class` moved, because every row (5) refused was double-covered by the
// lexicon. Condition (6) is a third mechanism landing on the same decision, so the first question to ask of
// it is whether it finished the job of making (5) unobservable. It did not, and these are the rows that show
// it: a fronted adjunct whose head is on NEITHER table is refused by (5) ALONE.
func TestConditionFiveStillHasReachAfterConditionSix(t *testing.T) {
	soleWitnesses := []struct{ name, chunk, claim string }{
		{"on-battery", "On battery power, the radio drops to 2 watts.", "The radio drops to 2 watts."},
		{"following-recall", "Following the 2019 recall, the pump ships with a steel impeller.", "The pump ships with a steel impeller."},
		{"were-interlock", "Were the interlock to trip, the vent closes.", "The vent closes."},
		{"discourse-additionally", "Additionally, the valve opens at 300 psi.", "The valve opens at 300 psi."},
	}
	for _, c := range soleWitnesses {
		claimToks := contentTokens(c.claim)
		if !dropsFrontedAdjunct(c.chunk, claimToks) {
			t.Errorf("%s: condition (5) does NOT fire on a row recorded as its sole witness.", c.name)
		}
		if dropsScopeAdjunct(c.chunk, claimToks) {
			t.Errorf("%s: condition (6) now covers this row too, so (5) has one fewer sole witness.\n"+
				"Re-measure the set: if it empties, (5) has become deletable and REVIEW-r127 §3's ceiling\n"+
				"finding has been completed rather than answered.", c.name)
		}
		if ops := frameOperatorsIn(c.chunk); len(ops) > 0 {
			t.Errorf("%s: condition (4) carries %v, so this row was never (5)'s alone.", c.name, ops)
		}
	}
}

// TestConditionSixOverRefusalCostOnTheShippedCorpus is `gates/grounding-frame-position` §6 residual 3's
// question, in the only lane the builder can enter. That residual has asked for THREE ROUNDS for a LIVE
// re-measure of a veto that has got strictly more refusing each time; LIVE is the prover's lane. This is the
// deterministic half: every scope-adjunct head occurrence in the corpus the box actually ships, named, so
// that "the cost is unmeasured" stops being true of the part that can be measured air-gapped.
//
// MEASURED 2026-08-14 — THREE occurrences, and only one of them changes a verdict:
//
//	`under standard load`             — coolant-spec.txt line 3. THE FINDING'S OWN ROW. Correctly refused.
//	`for the primary coolant pump`    — the QX-1187 sentence. (6) does NOT fire: the claim keeps `QX-1187`,
//	                                    which is inside the phrase, so it was shortened and not dropped.
//	`per minute`                      — the QX-1187 rated-flow sentence. (6) DOES fire on a claim that drops
//	                                    it, and that projection was ADMITTED before this round: *"A QX-1187
//	                                    pump has a rated flow of 220 litres."* is a rate served as a volume.
//	                                    A gain, not a cost, and it was not asked for.
func TestConditionSixOverRefusalCostOnTheShippedCorpus(t *testing.T) {
	paths, err := filepath.Glob("../../gates/L1.3/fixtures/grounding-corpus/*.txt")
	if err != nil || len(paths) == 0 {
		t.Fatalf("the shipped grounding corpus was not found (%v) — this test measured nothing", err)
	}
	found := map[string]int{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range splitSentences(strings.Join(strings.Fields(string(b)), " ")) {
			for _, h := range scopeAdjunctHeadsIn(s) {
				found[h]++
			}
		}
	}
	want := map[string]int{"under": 1, "for": 1, "per": 1}
	for h, n := range want {
		if found[h] != n {
			t.Errorf("shipped-corpus head census MOVED: %q occurs %d time(s), recorded %d.\n"+
				"Either the head table or the corpus changed. Re-measure the cost and re-record it here and\n"+
				"in REPORT-24GROUND-P16-builder.md; do not adjust the number to make the run go green.", h, found[h], n)
		}
	}
	for h, n := range found {
		if want[h] == 0 {
			t.Errorf("shipped-corpus head census GREW: %q occurs %d time(s) and is not recorded.\n"+
				"That is a NEW over-refusal surface on the corpus the box ships. Price it before accepting it.", h, n)
		}
	}

	// The two shipped projections whose verdicts this round decides, pinned by value.
	if ChunkBacksClaim("A QX-1187 pump has a rated flow of 220 litres per minute.",
		"A QX-1187 pump has a rated flow of 220 litres.") {
		t.Error("a rate is served as a volume: `220 litres per minute` ⊢ `220 litres` ADMITTED. This was " +
			"admitted before 24GROUND-P16 and condition (6) closed it; if it is open again, (6) lost reach.")
	}
	if !ChunkBacksClaim("The designation code for the primary coolant pump is QX-1187.",
		"The designation code for the primary coolant pump is QX-1187.") {
		t.Error("the shipped QX-1187 sentence cited by ITSELF was refused — `for` over-reached onto a corpus " +
			"sentence the live G1.3m probes depend on")
	}
}
