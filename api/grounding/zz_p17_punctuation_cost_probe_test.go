package grounding

// BUILDER PROBE (24GROUND-P17) — NOT A GATE. It reds nothing and certifies nothing; `gates/` decides done
// (PROMPT-BUILD §3). What it is for is the ONE question a green `G-FPP` cannot answer: what did closing the
// punctuation axis COST on real corpus text, in the over-refusal direction (docs/01 §7, CONTRACT §6
// residual 3 — unmeasured for four consecutive rounds).
//
// THE METHOD. Every sentence of the SHIPPED corpus (gates/L1.3/fixtures/grounding-corpus — the same three
// files the live G1.3m probes ingest and the same ones scripts/run.sh loaded for the served draw in
// REPORT-24GROUND-P17-builder.md §2), crossed with every CONTIGUOUS PROJECTION of itself. A contiguous span
// is exactly the shape 24GROUND-P14 measured the veto's blindness with (189 of 190 admitted), so it is the
// established vocabulary for this question rather than one invented here.
//
// IT IS A DIFFERENTIAL, NOT A CENSUS OF VERDICTS, which is the whole point: a bare count of refusals would
// say nothing about what THIS change did. The fixture below records the verdict each span got BEFORE the
// fix, so the probe reports the DELTA and fails only if it cannot compute one. A count over a file is a
// claim about the file (REVIEW-r128 §4's law); this compares two runs of one function.
//
// ⚠️ AND THE DIFFERENTIAL IS NO LONGER P17's ALONE — SAID HERE RATHER THAN LEFT TO ROT (24GROUND-P22,
// 2026-08-15). The `before` side below reconstructs condition (6) as it stood at 951e6f2b, but it reaches
// the live `contentTokens`, `assertedSet` and `frameOperatorsIn`, so every later change to those — 24GROUND-
// P19's one tokeniser, 24GROUND-P21's lone letter, and now 24GROUND-P22's condition (2) — is on BOTH sides
// or on NEITHER, never isolated. What this file measures today is therefore the CUMULATIVE 951e6f2b → HEAD
// delta attributable to the adjunct bound, and its monotonicity assertion below is the part that still means
// what it says: each of those changes is refuse-only, so REFUSED → ADMITTED must stay empty and the probe
// fails loudly if it does not. An instrument that shares code with the thing it measures is not a baseline
// (REPORT-24GROUND-P21-builder.md §4.2) — this file always did, and 24GROUND-P22 is the round that had to
// notice, because `negationParity` no longer exists to reconstruct FROM. The honest baseline is a worktree
// pinned to the old SHA, which is what REPORT-24GROUND-P22-builder.md §4 uses.
//
// ⚠️ AND ONE OF THOSE LATER CHANGES DELIBERATELY WIDENS ADMISSION, NAMED HERE RATHER THAN LEFT SELF-
// DISCLOSED AND UNCORRECTED (24CONF-P16, REVIEW-r179, 2026-09-21). SBL-1/SBL-2 and SBLF-1/SBLF-2
// (support.go's dropsScopeAdjunct/dropsFrontedAdjunct, D-13/D-14) let a claim that keeps a value already
// flagged nominal/rated/typical drop a trailing or fronted adjunct that only RESTATES that value's own
// reference condition — an intentional, already-accepted REFUSED → ADMITTED flip, not a defect. Measured at
// 01dae03aa: 48 of the shipped corpus's contiguous projections move on exactly this — all 48 substrings of
// `coolant-spec.txt` line 3, all retaining the token `nominal`. `admittedBySBLCarveOut` below names that
// class using the SAME discriminator support.go applies (a flagged value in the claim plus a
// baselineConditionMarkers-headed adjunct), so this probe keeps asserting the ORIGINAL claim — no OTHER
// row moves REFUSED → ADMITTED — while no longer failing on the one class that is supposed to.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestP17Cost_WhatBoundingByTheClaimCostOnTheSHIPPEDCorpus reports every verdict this unit's change moved,
// over every contiguous projection of every shipped-corpus sentence, in both directions.
func TestP17Cost_WhatBoundingByTheClaimCostOnTheSHIPPEDCorpus(t *testing.T) {
	root := filepath.Join("..", "..", "gates", "L1.3", "fixtures", "grounding-corpus")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("P17 PROBE INCONCLUSIVE: cannot read the shipped corpus at %s: %v", root, err)
	}

	// TWO GRANULARITIES, AND THE SECOND IS THE FIELD-REAL ONE. The ingester splits the corpus on blank
	// lines, so what the veto is actually handed on the wire is a PARAGRAPH, and ChunkBacksClaim ORs over
	// its sentences — a span one sentence refuses can be admitted by a NEIGHBOUR. A cost measured only at
	// the sentence is therefore a cost measured somewhere the product never asks, and it reads HIGH: it
	// counts refusals the OR would have rescued. Both are reported, and the paragraph figure is the one
	// that prices anything.
	var sentences, paragraphs []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, e.Name()))
		if err != nil {
			t.Fatalf("P17 PROBE INCONCLUSIVE: cannot read %s: %v", e.Name(), err)
		}
		for _, para := range strings.Split(string(b), "\n\n") {
			flat := strings.Join(strings.Fields(para), " ")
			if flat == "" {
				continue
			}
			paragraphs = append(paragraphs, flat)
			sentences = append(sentences, splitSentences(flat)...)
		}
	}
	if len(sentences) == 0 || len(paragraphs) == 0 {
		t.Fatal("P17 PROBE INCONCLUSIVE (vacuous): no sentences were read from the shipped corpus, so this " +
			"probe quantified over nothing and would report 'no cost' for ever.")
	}
	measure(t, "PER SENTENCE (not what the wire hands the veto)", sentences)
	measure(t, "PER PARAGRAPH — THE SHIPPED CHUNK, the granularity the product decides at", paragraphs)
}

// measure crosses every chunk with every contiguous projection of itself and reports the verdicts this
// unit's change moved, in both directions.
func measure(t *testing.T, label string, chunks []string) {
	t.Helper()

	type moved struct{ sentence, span string }
	var spans, refusedNow int
	var newlyRefused, newlyAdmitted []moved

	for _, s := range chunks {
		toks := strings.Fields(s)
		for i := 0; i < len(toks); i++ {
			for j := i + 1; j <= len(toks); j++ {
				if i == 0 && j == len(toks) {
					continue // the sentence citing itself is not a projection
				}
				span := strings.Join(toks[i:j], " ")
				now := ChunkBacksClaim(s, span)
				was := chunkBacksClaimBeforeP17(s, span)
				spans++
				if now {
					// counted for scale only; the delta below is what this probe is about
					_ = now
				} else {
					refusedNow++
				}
				switch {
				case was && !now:
					newlyRefused = append(newlyRefused, moved{s, span})
				case !was && now:
					newlyAdmitted = append(newlyAdmitted, moved{s, span})
				}
			}
		}
	}

	t.Logf("P17 COST PROBE [%s] — %d chunk(s) of the SHIPPED corpus, %d contiguous projection(s), %d "+
		"refused after the fix.", label, len(chunks), spans, refusedNow)
	t.Logf("  NEWLY REFUSED (the over-refusal cost of bounding by the claim): %d", len(newlyRefused))
	for _, m := range newlyRefused {
		t.Logf("    chunk %q\n      span %q", m.sentence, m.span)
	}
	// SBL-1/SBL-2/SBLF-1/SBLF-2 (24CONF-P16, REVIEW-r179) and admitsBlockRelocation/SUP-1..5 (24GROUND-P37/
	// P39, REVIEW-r174..r186) are the NAMED, already-accepted exceptions to the monotonicity proof below:
	// split what moved REFUSED -> ADMITTED into those classes and everything else, rather than either
	// failing on the named classes or going blind to every admission whatsoever. Block relocation was added
	// here 24CONF-P17 (2026-09-21): the SUP series shipped and was gated (gates/grounding-support) without
	// this probe ever being told about it, the same gap SBL/SBLF had before REVIEW-r179 closed it for THAT
	// class -- measured via REVIEW-r186's own "3 unexplained" residue (REPORT-24GROUND-P39-SUP-5-builder.md),
	// all three explained by admitsBlockRelocation once checked directly, none by any other mechanism.
	var explained, unexplained []moved
	for _, m := range newlyAdmitted {
		if admittedBySBLCarveOut(m.sentence, m.span) || admittedByBlockRelocationCarveOut(m.sentence, m.span) {
			explained = append(explained, m)
		} else {
			unexplained = append(unexplained, m)
		}
	}

	t.Logf("  NEWLY ADMITTED, TOTAL: %d", len(newlyAdmitted))
	t.Logf("  NEWLY ADMITTED, EXPECTED (SBL-1/SBL-2/SBLF-1/SBLF-2 baseline-qualifier carve-out (D-13/D-14) "+
		"or admitsBlockRelocation/SUP-1..5 genuine-relocation carve-out (24GROUND-P37/P39)): %d", len(explained))
	for _, m := range explained {
		t.Logf("    chunk %q\n      span %q", m.sentence, m.span)
	}
	t.Logf("  NEWLY ADMITTED, UNEXPLAINED (must be ZERO -- the fix is proved monotone in the refusal "+
		"direction outside the named carve-outs): %d", len(unexplained))
	for _, m := range unexplained {
		t.Logf("    chunk %q\n      span %q", m.sentence, m.span)
	}

	// The ONE thing this probe asserts, and it is the proof written in support.go's condition (6) comment
	// rather than a new claim: bounding the phrase by retained material only ever SHORTENS it, the shorter
	// phrase is a PREFIX, and a prefix of a phrase with no surviving token has no surviving token either --
	// so no row that was REFUSED can become ADMITTED. G-FPP-c and every refuse arm of G-FRC/G-FPS ride on
	// that. THE PROOF HAS TWO NAMED EXCEPTIONS (SBL-1/SBL-2/SBLF-1/SBLF-2, support.go's monotonicity comment;
	// and admitsBlockRelocation/SUP-1..5, condition (3)'s own fallback) and `admittedBySBLCarveOut`/
	// `admittedByBlockRelocationCarveOut` recognise them using the same discriminators support.go applies. If
	// a row moves REFUSED -> ADMITTED for any OTHER reason, the proof is wrong and the arc's accepted
	// closures are not safe by construction after all outside the named classes, which is worth failing over
	// even though this file is not a gate.
	if len(unexplained) != 0 {
		t.Fatalf("P17 PROBE: the monotonicity proof in api/grounding/support.go condition (6) is FALSE outside "+
			"its named SBL-1/SBL-2/SBLF-1/SBLF-2 and admitsBlockRelocation/SUP-1..5 exceptions — %d span(s) "+
			"went REFUSED -> ADMITTED for a reason neither carve-out recognises. The claim that G-FPP-c and "+
			"the accepted refuse arms are safe by construction rests on that proof, and it must be struck from "+
			"the comment and from REPORT-24GROUND-P17-builder.md if this ever fires.", len(unexplained))
	}
}

// admittedBySBLCarveOut reports whether `sentence` REFUSED -> ADMITTED on `span` is explained by the ONE
// named, already-accepted exception to the condition (6) monotonicity proof: SBL-1/SBL-2 (support.go's
// dropsScopeAdjunct) and SBLF-1/SBLF-2 (dropsFrontedAdjunct), D-13/D-14, 2026-09-21. Both let a claim that
// keeps a value already flagged nominal/rated/typical drop an adjunct that only RESTATES that value's own
// reference condition. This is the SAME discriminator those two functions apply — a flagged value in the
// claim, and the dropped adjunct itself headed by a baselineConditionMarkers word — read here rather than
// re-derived, so a change to either list is picked up by this probe without a second edit.
//
// 24CONF-P17 (2026-09-21): the co-occurrence version of this check (any flag word ANYWHERE in span, any
// marker pattern ANYWHERE in sentence) never asked the one question dropsScopeAdjunct/dropsFrontedAdjunct
// always ask — is the SPECIFIC phrase the marker heads actually ABSENT from span, i.e. would the ordinary
// (unexempted) drop rule have caught it. Measured: a span identical to sentence (drops nothing) still
// co-occurred on both conditions and mis-reported "explained by SBL". Fixed by reusing dropsScopeAdjunct's
// own per-occurrence end-extension and phrase/claimSet drop check (support.go:2718-2757, 2749-2571) rather
// than re-deriving a looser proxy — the exemption without the accompanying drop test proves nothing.
func admittedBySBLCarveOut(sentence, span string) bool {
	claimToks := contentTokens(span)
	claimSet := assertedSet(claimToks)
	hasValueFlag := false
	for w := range valueFlagWords {
		if claimSet[w] {
			hasValueFlag = true
			break
		}
	}
	if !hasValueFlag {
		return false
	}

	fields := strings.Fields(sentence)
	clean := make([]string, len(fields))
	for i, raw := range fields {
		clean[i] = strings.ToLower(strings.Trim(raw, ".,;:!?()[]\"'"))
	}
	for i := range fields {
		n := scopeAdjunctHeadLen(clean, i)
		if n == 0 || i+n >= len(clean) || !baselineConditionMarkers[clean[i+n]] {
			continue
		}
		if phraseDroppedFromSpan(fields, clean, i, i+n, claimSet) {
			return true // SBL-1/SBL-2: this occurrence's phrase really is absent from span
		}
	}

	if i := strings.Index(sentence, ","); i > 0 && frontedLeadIsBaselineCondition(sentence[:i]) {
		lead := assertedTokens(sentence[:i])
		dropped := len(lead) > 0
		for _, t := range lead {
			if claimSet[t] {
				dropped = false
				break
			}
		}
		if dropped {
			return true // SBLF-1/SBLF-2: the fronted lead really is absent from span
		}
	}
	return false
}

// phraseDroppedFromSpan mirrors dropsScopeAdjunct's own end-extension and drop check (support.go:2718-2771)
// for the single occurrence starting at `start` with head length `end-start`: it extends the phrase up to
// the next clause break or claim-kept content token, exactly as production does, then asks whether any
// token of the resulting phrase survived into `claimSet`. Read here rather than re-derived so "dropped"
// means what production means by it, not an approximation of it.
func phraseDroppedFromSpan(fields, clean []string, start, end int, claimSet map[string]bool) bool {
	if !endsClause(fields[end-1]) {
		for j := end; j < len(fields); j++ {
			if clauseCoordinators[clean[j]] {
				break
			}
			if tok, isContent := contentTokenOf(fields[j]); isContent && claimSet[tok] {
				break
			}
			end = j + 1
			if endsClause(fields[j]) {
				break
			}
		}
	}
	phraseToks := assertedTokens(strings.Join(fields[start:end], " "))
	if len(phraseToks) == 0 {
		return false
	}
	for _, t := range phraseToks {
		if claimSet[t] {
			return false
		}
	}
	return true
}

// admittedByBlockRelocationCarveOut reports whether `sentence` REFUSED -> ADMITTED on `span` is explained by
// the OTHER named, already-accepted exception to the condition (6) monotonicity proof: admitsBlockRelocation
// (SUP-1..5, 24GROUND-P37/P39, condition (3)'s own fallback for a claim whose bigrams do not all appear in
// the chunk's) admitting `span` as the chunk's own material with one contiguous block moved, not fabricated.
// Called directly, unlike admittedBySBLCarveOut -- admitsBlockRelocation already answers the whole question
// (is THIS claim explained as a relocation of THIS chunk's own tokens) with no partial-information gap to
// re-derive, so there is no proxy to get wrong here. Checked per sentence, mirroring ChunkBacksClaim's own
// OR-over-sentences (docs/01 §7): a chunk-level `sentence` argument may be a whole paragraph, and the
// relocation is a per-sentence question exactly as condition (3) asks it.
func admittedByBlockRelocationCarveOut(sentence, span string) bool {
	claimToks := contentTokens(span)
	for _, s := range splitSentences(sentence) {
		if admitsBlockRelocation(contentTokens(s), claimToks) {
			return true
		}
	}
	return false
}

// chunkBacksClaimBeforeP17 is ChunkBacksClaim as it stood at 951e6f2b, reconstructed here so the delta above
// is a DIFFERENCE BETWEEN TWO RUNS rather than a transcription of numbers from an earlier commit message.
// It differs from the live path in exactly one place: dropsScopeAdjunctBeforeP17's phrase is not bounded by
// the material the claim kept.
func chunkBacksClaimBeforeP17(chunkText, claim string) bool {
	for _, sentence := range splitSentences(chunkText) {
		if sentenceBacksClaimBeforeP17(sentence, claim) {
			return true
		}
	}
	return false
}

func sentenceBacksClaimBeforeP17(chunkText, claim string) bool {
	chunkToks := contentTokens(chunkText)
	claimToks := contentTokens(claim)
	if len(claimToks) == 0 || len(chunkToks) == 0 {
		return false
	}
	chunkSet := make(map[string]bool, len(chunkToks))
	for _, t := range chunkToks {
		chunkSet[t] = true
	}
	for _, t := range claimToks {
		if !chunkSet[t] {
			return false
		}
	}
	// PARITY, deliberately, because that is what condition (2) WAS at 951e6f2b. 24GROUND-P22 replaced the
	// live rule with count equality and renamed the function, so this reconstruction now carries its own
	// copy rather than calling the product's — which is what a reconstruction of an old tree should always
	// have done.
	if negationParityBeforeP22(claim) != negationParityBeforeP22(chunkText) {
		return false
	}
	chunkBigrams := adjacentPairs(chunkToks)
	for bg := range adjacentPairs(claimToks) {
		if !chunkBigrams[bg] {
			return false
		}
	}
	claimFrames := frameOperatorsIn(claim)
	for op := range frameOperatorsIn(chunkText) {
		if !claimFrames[op] {
			return false
		}
	}
	if dropsFrontedAdjunct(chunkText, claimToks) {
		return false
	}
	return !dropsScopeAdjunctBeforeP17(chunkText, claimToks)
}

// dropsScopeAdjunctBeforeP17 is dropsScopeAdjunct at 951e6f2b: the phrase runs to the next clause break,
// coordinator, or THE END OF THE SENTENCE, with no bound from the claim.
func dropsScopeAdjunctBeforeP17(sentence string, claimToks []string) bool {
	fields := strings.Fields(sentence)
	clean := make([]string, len(fields))
	for i, raw := range fields {
		clean[i] = strings.ToLower(strings.Trim(raw, ".,;:!?()[]\"'"))
	}
	claimSet := make(map[string]bool, len(claimToks))
	for _, t := range claimToks {
		claimSet[t] = true
	}
	for i := range fields {
		n := scopeAdjunctHeadLen(clean, i)
		if n == 0 {
			continue
		}
		end := i + n
		if !endsClause(fields[end-1]) {
			for j := end; j < len(fields); j++ {
				if clauseCoordinators[clean[j]] {
					break
				}
				end = j + 1
				if endsClause(fields[j]) {
					break
				}
			}
		}
		phraseToks := contentTokens(strings.Join(fields[i:end], " "))
		if len(phraseToks) == 0 {
			continue
		}
		dropped := true
		for _, t := range phraseToks {
			if claimSet[t] {
				dropped = false
				break
			}
		}
		if dropped {
			return true
		}
	}
	return false
}

// negationParityBeforeP22 is `negationParity` as it stood from the file's origin to 24GROUND-P22: the count
// of negation markers MOD 2. It lives here, in the probe, because the product no longer has a parity rule to
// borrow — condition (2) compares counts. Kept byte-faithful to the old body (same marker table, same trim
// set, same "n't" suffix) so the `before` side of this differential is the old verdict and not a paraphrase.
func negationParityBeforeP22(s string) int {
	n := 0
	for _, raw := range strings.Fields(strings.ToLower(s)) {
		tok := strings.Trim(raw, ".,;:!?()[]\"'")
		if negationMarkers[tok] || strings.HasSuffix(tok, "n't") {
			n++
		}
	}
	return n % 2
}
