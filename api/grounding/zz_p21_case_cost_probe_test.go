package grounding

// BUILDER PROBE (24GROUND-P21) — NOT A GATE. It reds nothing and certifies nothing; `gates/` decides done
// (PROMPT-BUILD §3). It is the third in the line zz_p17_punctuation_cost_probe_test.go →
// zz_p19_determiner_cost_probe_test.go, and it exists for the reason the second one did:
//
//	gates/L1.3/fixtures/grounding-corpus HOLDS NO TITLE-CASED LINE AND NO STANDALONE CAPITAL, so it cannot
//	contain the construct this change is about, and its zero would mean nothing. `a census that cannot
//	produce a witness is not evidence, however honest its zero` — 24GROUND-P19, re-derived by the prover at
//	pass 165 and recorded again in gates/grounding-case/CONTRACT.md §6.
//
// WHAT IS NEW HERE AND WHY THE P19 PROBE COULD NOT MEASURE IT. That probe's corpus is authored in ONE case
// form, and its witness census counts sentences carrying `a` beside a single CAPITAL — so it cannot hold a
// title-cased article, nor a lower-case entity label, which are the two halves of 24GROUND-P21. This one
// crosses the same corpus with the THREE CASE FORMS gates/grounding-case varies, applying the transform to
// the chunk and the projection TOGETHER, and it adds a lower-case-label corpus for the other direction.
//
// TWO NUMBERS, NOT ONE, because this change moves verdicts in BOTH directions and a single total hides that:
//
//	ADMIT → REFUSE is docs/01 §7's over-refusal wall — the cost. It is where a title-cased article stops
//	buying an adjunct's survival, and where a claim swapping a determiner stops being covered.
//	REFUSE → ADMIT is the dangerous direction, docs/00:47. This change is not intended to move ANY row that
//	way, and the probe prints the count so that "it does not" is a measurement and not a hope.
//
// IT CANNOT GREEN ANYTHING. Diff two trees, or read the two counts; either way `gates/` is what decides.

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// p21CaseForms are gates/grounding-case's three, written here independently of that file — a probe that
// imported the gate's transform would be measuring the gate rather than the product.
var p21CaseForms = []struct {
	name string
	fn   func(string) string
}{
	{"lower", strings.ToLower},
	{"Title", p21Title},
	{"UPPER", strings.ToUpper},
}

func p21Title(s string) string {
	fields := strings.Fields(strings.ToLower(s))
	for i, w := range fields {
		r := []rune(w)
		for j := range r {
			if r[j] >= 'a' && r[j] <= 'z' {
				r[j] -= 32
				break
			}
		}
		fields[i] = string(r)
	}
	return strings.Join(fields, " ")
}

// p21Corpus is p19Corpus plus a LOWER-CASE-LABEL family — `pump b`, `valve b` — which the P19 corpus cannot
// contain because its labels are capitals by construction. That family is the direction REVIEW-r137 §6
// measured as a live false ADMIT at fe009932b, and a probe that omitted it would price half a change.
func p21Corpus() []string {
	out := append([]string{}, p19Corpus()...)
	for _, l := range []string{"a", "b"} {
		out = append(out,
			"the alarm is raised by pump "+l+".",
			"isolation is performed at valve "+l+".",
			"valve "+l+" closes at 300 psi.",
			"pump "+l+" is rated for a continuous duty cycle.",
			"valve "+l+" closes under a sustained overpressure condition.")
	}
	return out
}

// TestP21Cost_WhatCaseBlindnessCostAcrossTheThreeCaseForms prints every ADMITTED (chunk, projection) pair
// over that corpus in every case form. Diff two trees to read the change.
func TestP21Cost_WhatCaseBlindnessCostAcrossTheThreeCaseForms(t *testing.T) {
	base := p21Corpus()

	// THE WITNESS CENSUS FIRST, on the G-CAS-f principle: a corpus that cannot hold the construct measures
	// nothing, and the failure looks like tidying rather than like a defect. TWO censuses, because this
	// change has two halves and a corpus holding only one of them prices only one.
	titleArticle, lowerLabel := 0, 0
	for _, s := range base {
		lower := strings.ToLower(s)
		for _, f := range strings.Fields(lower) {
			switch strings.Trim(f, ".,;:!?") {
			case "a":
				titleArticle++ // becomes a standalone capital `A` under the Title and UPPER transforms
			case "b":
				lowerLabel++ // a label indistinguishable from the article by case alone
			}
		}
	}
	if titleArticle == 0 {
		t.Fatal("P21 PROBE INCONCLUSIVE (VACUOUS): no sentence carries the bare article `a`, so no case " +
			"transform of this corpus can produce a title-cased article and the fronted-site half of " +
			"24GROUND-P21 is unmeasured.")
	}
	if lowerLabel == 0 {
		t.Fatal("P21 PROBE INCONCLUSIVE (VACUOUS): no sentence carries a lower-case single-letter entity " +
			"label, so the substituted-entity half REVIEW-r137 §6 measured is unmeasured.")
	}

	var admitted []string
	spans := 0
	for _, form := range p21CaseForms {
		for _, raw := range base {
			s := form.fn(raw)
			toks := strings.Fields(s)
			for i := 0; i < len(toks); i++ {
				for j := i + 1; j <= len(toks); j++ {
					if i == 0 && j == len(toks) {
						continue // the sentence cited for itself is not a projection of it
					}
					span := strings.Join(toks[i:j], " ")
					spans++
					if ChunkBacksClaim(s, span) {
						admitted = append(admitted, fmt.Sprintf("ADMITTED\t%s\t%s\t%s", form.name, s, span))
					}
				}
			}
		}
	}
	sort.Strings(admitted)

	t.Logf("P21 COST PROBE — %d sentence(s) × %d case form(s); %d bare article(s) and %d lower-case label(s) "+
		"in the lower-case corpus; %d contiguous projection(s), %d ADMITTED",
		len(base), len(p21CaseForms), titleArticle, lowerLabel, spans, len(admitted))
	if !testing.Verbose() {
		return // the table is the instrument; it is printed when someone asked to read it
	}
	for _, line := range admitted {
		fmt.Println(line)
	}
}
