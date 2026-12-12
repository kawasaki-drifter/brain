// Round-6 deterministic relevance/support guards (ops/phase-6/BRIEF-R6.md), ported in spirit
// from the imported api/grounding package's own entity/denial/content-floor machinery
// (docs/CORE-IMPORT.md) — no model, no NLI entailer (operator ruling 2026-12-12: "option 1, no
// extra model"), every check a lookup, a lemma comparison, or a substring match, run from
// check.go's CheckClaims alongside internal/fuse.EvidenceCheck. Closes the gap round-5's REVIEW.md
// named: §4.3 confirms a claim's citations resolve and its numbers match, never that the claim
// actually ANSWERS the question or that its own prose is IN its evidence.
package analyst

import (
	"fmt"
	"regexp"
	"strings"
)

// wordRe requires a LEADING letter: a possessive "'s" directly after a digit ("BRAVO 2's
// status") would otherwise match as its own bare "'s" token (no letter before the apostrophe),
// which can never be grounded in anything and would spuriously flag an entirely ordinary
// possessive as unsupported content (measured directly while building this guard's own mutant
// verification, BUILD-REPORT.md "Round 6"). Letters after the first may still include an
// apostrophe, so an ordinary contraction ("don't", "wasn't") is unaffected.
var wordRe = regexp.MustCompile(`[A-Za-z][A-Za-z']*`)

// lemmatize is a deliberately crude, SUFFIX-STRIPPING normaliser, not a real lemmatiser — its only
// job is to make the SAME underlying word compare equal across its ordinary inflections (plural,
// past tense, gerund) wherever it appears, in a claim, a question or an evidence payload alike.
// Consistency across all three call sites matters here, not linguistic correctness: "vehicles"
// and "vehicle" must normalise to the same token, but it does not matter if that token is itself
// a real English lemma.
func lemmatize(raw string) string {
	w := strings.ToLower(raw)
	switch {
	case strings.HasSuffix(w, "ing") && len(w) > 5:
		return strings.TrimSuffix(w, "ing")
	case strings.HasSuffix(w, "ied") && len(w) > 4:
		return strings.TrimSuffix(w, "ied") + "y"
	case strings.HasSuffix(w, "ed") && len(w) > 4:
		return strings.TrimSuffix(w, "ed")
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		return strings.TrimSuffix(w, "ies") + "y"
	case strings.HasSuffix(w, "s") && len(w) > 3 && !strings.HasSuffix(w, "ss"):
		return strings.TrimSuffix(w, "s")
	}
	return w
}

func words(text string) []string {
	return wordRe.FindAllString(text, -1)
}

var reportConnectiveLemmas = buildLemmaSet(reportConnectiveWords)

func buildLemmaSet(raw []string) map[string]bool {
	out := make(map[string]bool, len(raw))
	for _, w := range raw {
		out[lemmatize(w)] = true
	}
	return out
}

// synonymClassOf maps a lemma to its synonymClasses index, built once at init so sameWord's own
// lookup is a single map read, not a scan of every class on every call.
var synonymClassOf = buildSynonymIndex()

func buildSynonymIndex() map[string]int {
	out := map[string]int{}
	for i, class := range synonymClasses {
		for _, w := range class {
			out[lemmatize(w)] = i
		}
	}
	return out
}

// sameWord reports whether a and b (already lemmas) name the same thing: identical, or both
// members of the same configured synonymClasses entry (round-6 brief: "a configured synonym").
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	ca, aok := synonymClassOf[a]
	cb, bok := synonymClassOf[b]
	return aok && bok && ca == cb
}

// contentWords extracts text's content words — every word, lemmatised, that is not a stopword and
// not an allow-listed report-connective word (round-6 brief points 2/4) — nouns, verbs and
// adjectives in spirit, found by EXCLUSION rather than part-of-speech tagging. Digits are not
// words at all here (wordRe matches letters only): every number in a claim is already policed, by
// value, by internal/fuse's own checkNamedTokens/checkShortCounts — this function's job is the
// words around them, never the numbers themselves.
func contentWords(text string) []string {
	var out []string
	for _, w := range words(text) {
		lemma := lemmatize(w)
		// A single letter is never real content — it is either already a stopword ("a", "i") or,
		// measured directly building this guard, the trailing "s" of a possessive split off a
		// preceding NUMBER ("BRAVO 2's status" tokenises "2's" own "'s" as a bare "s", since
		// wordRe requires a leading letter and digits are not letters) — an artefact with nothing
		// to ground, not a word a claim or question ever meaningfully states on its own.
		if len(lemma) < 2 || stopwords[lemma] || reportConnectiveLemmas[lemma] {
			continue
		}
		out = append(out, lemma)
	}
	return out
}

// questionKeyTerms is round-6 brief point 1's own extraction: a question's content words. The
// SAME exclusion as contentWords — stopwords already carries the WH-interrogative scaffolding
// (see stopwords' own doc comment), so there is no second, question-only stopword list to keep in
// sync with it.
func questionKeyTerms(question string) []string {
	return contentWords(question)
}

// anyWordMatches reports whether needle (a lemma) names the same thing as any lemma in haystack —
// itself, or a configured synonym of it.
func anyWordMatches(needle string, haystack []string) bool {
	for _, h := range haystack {
		if sameWord(needle, h) {
			return true
		}
	}
	return false
}

// guardContentlessClaim is round-6 brief point 4: a claim with no content word beyond the
// connective/report allow-list states nothing a question-relevance or lexical-support check could
// even evaluate — refused on that alone, before either is asked to judge it.
func guardContentlessClaim(claimText string) (ok bool, reason string) {
	if len(contentWords(claimText)) == 0 {
		return false, "claim has no content word beyond the connective/report allow-list (round-6 point 4)"
	}
	return true, ""
}

// guardAbsenceDenial is round-6 brief point 3: a claim that itself says the evidence has nothing
// to offer ("not reported", "unknown", ...) is a non-answer dressed as one, however real the
// citation it carries — round-5 REVIEW.md Finding 1's own canonical specimen is exactly this
// shape. Matched as a plain substring of the lowercased claim text (denialPhrases' own doc
// comment): these are fixed phrases a declining model reaches for, not ordinary measured prose.
func guardAbsenceDenial(claimText string) (ok bool, reason string) {
	lower := strings.ToLower(claimText)
	for _, phrase := range denialPhrases {
		if strings.Contains(lower, phrase) {
			return false, "asserts absence (round-6 point 3)"
		}
	}
	return true, ""
}

// guardQuestionRelevance is round-6 brief point 1: a claim sharing NONE of the question's own key
// terms (or a configured synonym of one) does not address the question at all — the fix for Q2's
// canonical non-answer, a real, grounded, but entirely off-topic citation standing in for an
// honest UNKNOWN. Scoped to Ask only by its one caller (check.go) — see that call site's own
// comment for why Report's section prompts, being fixed categorical templates rather than a
// user's own specific question, are not policed by this same guard.
func guardQuestionRelevance(question, claimText string) (ok bool, reason string) {
	qTerms := questionKeyTerms(question)
	if len(qTerms) == 0 {
		// No question text, or a question with no content word of its own (e.g. entirely
		// stopwords) — nothing here for a claim to have to address.
		return true, ""
	}
	claimLemmas := contentWords(claimText)
	for _, qt := range qTerms {
		if anyWordMatches(qt, claimLemmas) {
			return true, ""
		}
	}
	return false, "does not address the question (round-6 point 1)"
}

// guardLexicalSupport is round-6 brief point 2: every content word the claim states must itself
// appear, as itself or a configured synonym, in the cited evidence's own text — not merely in the
// question, which is exactly how Q4's fabricated "fired" rides through on two real citations that
// never mention firing at all. evidenceText is the raw payload of every observation the claim
// cites (built by check.go's citedEvidenceText) — deliberately the WHOLE payload, including a
// lane's own free-text fields, the same breadth internal/fuse's checkNamedTokens already scans
// for NUMBERS. checkFreeTextLaundering (check.go) already guards NUMBER laundering through
// hostile free text specifically; word-level laundering through that same surface (a hostile
// remark supplying the exact words a claim later restates) is a known, separate, UNCLOSED
// residual here, named rather than silently papered over — the same posture round-4's
// BUILD-REPORT.md took for its own letter-glued-digit gap.
func guardLexicalSupport(claimText, evidenceText string) (ok bool, reason string) {
	evidenceLemmas := contentWords(evidenceText)
	for _, lemma := range contentWords(claimText) {
		if !anyWordMatches(lemma, evidenceLemmas) {
			return false, fmt.Sprintf(
				"claim word %q is not supported by any cited observation's own text, only (if anywhere) by the question itself (round-6 point 2)", lemma)
		}
	}
	return true, ""
}
