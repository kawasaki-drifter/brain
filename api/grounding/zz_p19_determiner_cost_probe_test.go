package grounding

// BUILDER PROBE (24GROUND-P19) — NOT A GATE. It reds nothing and certifies nothing; `gates/` decides done
// (PROMPT-BUILD §3). It is the sibling of zz_p17_punctuation_cost_probe_test.go and it exists because that
// probe, run over the SHIPPED corpus, reported that this unit's change moved ZERO spans — and that zero is
// worthless, by the finding's own third property:
//
//	gates/L1.3/fixtures/grounding-corpus HOLDS NO SINGLE-CAPITAL ENTITY LABEL, so it cannot contain the
//	construct this change is about. `a census that cannot produce a witness is not evidence, however honest
//	its zero` — 24GROUND-P19, on the arc's own monotonicity differential, which returned exactly such a zero
//	and is the reason the defect shipped.
//
// So this probe runs the same measurement over a corpus SHOWN to contain the construct, and reports its own
// witness count first so that a later trim to comfortable rows is visible rather than silent.
//
// THE METHOD, and it is the P17 probe's: every sentence crossed with every CONTIGUOUS PROJECTION of itself,
// the vocabulary 24GROUND-P14 established for this question. It prints one line per ADMITTED (chunk, span)
// pair, sorted, so the delta of a change is `diff` between two trees rather than a fixture this file would
// have to keep honest. The run that priced 24GROUND-P19 is recorded in REPORT-24GROUND-P19-builder.md §3:
//
//	go test -count=1 -v -run TestP19Cost ./api/grounding/      # in this tree, and in a worktree pinned
//	                                                          # to the commit before the fix
//
// IT CANNOT GREEN ANYTHING AND MUST NOT BE READ AS EVIDENCE THAT THE FIX IS RIGHT. What it prices is the
// cost in the ADMIT → REFUSE direction, which is docs/01 §7's over-refusal wall — the direction this change
// moves in, and the only direction in which it can hurt.

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// p19Corpus is a corpus SHOWN, below, to contain the construct: an entity named by a single capital, and a
// scope adjunct carrying a determiner. Every head in scopeAdjunctHeads appears, including the multi-word
// ones, because a head that is itself a structural stopword is the case that flipped and a head that is not
// is the control.
func p19Corpus() []string {
	var heads []string
	for h := range scopeAdjunctHeads {
		heads = append(heads, h)
	}
	sort.Strings(heads)

	dets := []string{"a ", "an ", "the ", "this ", "one ", "each ", ""}
	labels := []string{"A", "B", "I", "VX"}

	var out []string
	for _, l := range labels {
		for _, h := range heads {
			for _, d := range dets {
				out = append(out,
					"Valve "+l+" closes "+h+" "+d+"sustained overpressure condition.",
					"Pump "+l+" is rated "+h+" "+d+"continuous duty cycle.")
			}
		}
		// Sentences with no adjunct at all, and one with a retained quantity: the rows a change in the
		// refusal direction would break first.
		out = append(out,
			"Valve "+l+" closes at 300 psi.",
			"Valve "+l+" is a relief valve rated to 900 hours.",
			"Valve "+l+" closes at 300 psi under a sustained overpressure condition.")
	}
	return out
}

// TestP19Cost_WhatOneTokeniserCostOnACorpusThatCanProduceAWitness prints every ADMITTED (chunk, projection)
// pair over that corpus. Diff two trees to read the change.
func TestP19Cost_WhatOneTokeniserCostOnACorpusThatCanProduceAWitness(t *testing.T) {
	corpus := p19Corpus()

	// THE WITNESS CENSUS FIRST, on the arm-f principle: a corpus that cannot hold the construct measures
	// nothing, and the failure looks like tidying rather than like a defect.
	witnesses := 0
	for _, s := range corpus {
		hasLabel, hasArticle := false, false
		for _, f := range strings.Fields(s) {
			tok := strings.Trim(f, ".,;:!?")
			if len(tok) == 1 && tok[0] >= 'A' && tok[0] <= 'Z' {
				hasLabel = true
			}
			if tok == "a" {
				hasArticle = true
			}
		}
		if hasLabel && hasArticle {
			witnesses++
		}
	}
	if witnesses == 0 {
		t.Fatal("P19 PROBE INCONCLUSIVE (VACUOUS): the corpus contains no sentence carrying BOTH a " +
			"single-capital entity label AND the bare article `a`, so it cannot produce a witness of the " +
			"construct this change is about and its zero would mean nothing. That is the exact defect " +
			"24GROUND-P19 records in the arc's own monotonicity differential.")
	}

	var admitted []string
	spans := 0
	for _, s := range corpus {
		toks := strings.Fields(s)
		for i := 0; i < len(toks); i++ {
			for j := i + 1; j <= len(toks); j++ {
				if i == 0 && j == len(toks) {
					continue // the sentence cited for itself is not a projection of it
				}
				span := strings.Join(toks[i:j], " ")
				spans++
				if ChunkBacksClaim(s, span) {
					admitted = append(admitted, fmt.Sprintf("ADMITTED\t%s\t%s", s, span))
				}
			}
		}
	}
	sort.Strings(admitted)

	t.Logf("P19 COST PROBE — %d sentence(s), %d of them carrying the construct, %d contiguous projection(s), "+
		"%d ADMITTED", len(corpus), witnesses, spans, len(admitted))
	if !testing.Verbose() {
		return // the table is the instrument; it is printed when someone asked to read it
	}
	for _, line := range admitted {
		fmt.Println(line)
	}
}
