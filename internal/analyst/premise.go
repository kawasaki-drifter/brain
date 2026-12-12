// Phase-6 round-7 Fix 1 (ops/phase-6/BRIEF-R7.md, round-6 REVIEW.md finding 1 / Q4) plus round-8
// Check 2 (ops/phase-6/BRIEF-R8.md, round-7 REVIEW.md §6/Finding 1): a question-premise check
// that runs BEFORE the analyst is ever called. "Why did the vehicles fire on BRAVO 2?"
// PRESUPPOSES "the vehicles fired on BRAVO 2" — a false premise the store has no observation
// for. Round 6's own guards (guardQuestionRelevance/guardLexicalSupport, and checkEntailment) all
// run AFTER a claim is drafted, and all three were shown (REVIEW.md round 6 Finding 1) to admit a
// claim that abandons the premise and restates an unrelated grounded fact instead — this check
// closes the SAME question a different way, by refusing to draft at all when a presupposition has
// no support, so there is no claim for a restatement to hide behind.
//
// Round 7's own version of this check was anchored to the question's LEADING word only
// (why/when/who/how+aux) — round-7 REVIEW.md §6 demonstrated, live and reproducibly (5/5), that
// this never engages for a presupposition hidden in a SUBORDINATE clause of a "what" question
// ("What did BRAVO 2 do after the vehicles fired?") or a RELATIVE clause ("the vehicles that
// fired"), because "what" is not in the leading-word trigger set and a mid-sentence clause is
// never looked at at all. Round 8's ClausePresuppositions below extracts EVERY clause of either
// shape, anywhere in the question, not just a leading one — see its own doc comment.
//
// Ported in spirit from superConductor's cmd/scd/attribute.go questionPremiseMismatch (read-only
// reference, CLAUDE.md rule 1) — that function is itself narrowly domain-shaped (money-vs-count,
// cumulative-vs-year, a knowledge-corpus "claim answers the wrong SLICE of the question" check),
// not a general presupposition extractor, so it does not fit brain's own question shapes
// verbatim; what carries over is the POSTURE superConductor's own design doc states for it
// (deterministic, narrow, checked independently of whichever evidence argmax would otherwise
// pick) — ported here as brain's own extraction, suited to its own tactical question shapes, not
// a copy of the money/count vocabulary.
package analyst

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"brain/api/grounding"
)

// whLeadRe matches a leading WH-word this check treats as PRESUPPOSING its own embedded clause —
// "why"/"when"/"who", or "how" followed by an auxiliary verb (see howAuxiliaries below).
// Deliberately anchored to the question's own start: a WH-word appearing mid-sentence is not this
// question's own interrogative scaffolding — it is instead a candidate for the subordinate/
// relative-clause extraction below, which is scoped separately.
var whLeadRe = regexp.MustCompile(`(?i)^\s*(why|when|how|who)\b`)

// leadingWordRe recovers the next whole word from the start of a string — used only to PEEK at
// "how"'s own immediately-following word (to decide howAuxiliaries below) without consuming it
// from the extracted premise the way folding it into whLeadRe itself would (that would also wrongly
// swallow the main verb of a direct "who fired on BRAVO 2?"-shaped question, which has no
// auxiliary at all).
var leadingWordRe = regexp.MustCompile(`(?i)^\s*([A-Za-z]+)`)

// howAuxiliaries is the set of words that, immediately after "how", make it a MANNER-of-event
// question ("how did/was/were/has/... X V Y" — presupposing the event, same as why/when/who):
// "how did the vehicle catch fire" presupposes it caught fire. Any OTHER word after "how" —
// "far"/"many"/"much"/"long"/"big"/"often"/"fast"/"close"/"old"/"high"/"deep"/"wide"/"tall" — asks
// for a missing MEASURE instead (round-7's own named "how many" pass-through case, generalised:
// "how far apart were the two video detections" no more presupposes an event than "how many
// vehicles" does — both ask for a number).
var howAuxiliaries = map[string]bool{
	"did": true, "do": true, "does": true, "was": true, "were": true, "has": true, "have": true,
	"had": true, "is": true, "are": true, "can": true, "could": true, "will": true, "would": true,
	"shall": true, "should": true, "might": true, "may": true,
}

// subordinateClauseRe (round-8 Check 2) finds a subordinating conjunction ANYWHERE in the
// question — not anchored to the start, unlike whLeadRe — and captures the clause it introduces
// through to the end of the question (or a comma, whichever comes first). "What did BRAVO 2 do
// after the vehicles fired?" matches "after" mid-sentence and captures "the vehicles fired",
// exactly the round-7 REVIEW.md §6 worked example this check exists to close. Each of these
// conjunctions presupposes its own clause happened/held true the same way a leading "when"/"why"
// does (round-7 Fix 1's own doc comment) — the only difference round 8 closes is WHERE in the
// sentence the clause is allowed to appear.
var subordinateClauseRe = regexp.MustCompile(`(?i)\b(?:after|before|when|while|once|until)\s+(.+?)\s*[,?]?$`)

// relativeClauseRe (round-8 Check 2) finds a relative clause attached to a DEFINITE noun phrase —
// "the vehicles that fired", "those personnel who detained them" — and captures the antecedent
// (1-3 words) plus the clause. Deliberately restricted to a definite determiner (the/these/those/
// this) as the antecedent's own lead word: an INDEFINITE antecedent ("anything that resembles two
// cars...", A2 in round-7 REVIEW.md §5) is the content of the question itself, not a presupposed
// background fact, and must not be swept into this check — measured directly against that live
// specimen while building this regex (BUILD-REPORT.md "Round 8").
var relativeClauseRe = regexp.MustCompile(`(?i)\b(?:the|these|those|this)\s+([A-Za-z]+(?:\s+[A-Za-z]+){0,2})\s+(?:that|which|who)\s+(.+?)\s*[,?]?$`)

// QuestionPresupposition extracts the clause the question's own LEADING WH-word presupposes true,
// deterministically — the embedded clause after the WH-word, unchanged (no re-conjugation
// attempted: "why did X fire on Y" extracts to "did X fire on Y", which is sufficient for both the
// lexical check below and the NLI entailer, neither of which requires grammatical tense
// correction to judge whether a store's own text supports the same content).
//
// has is false for: "what"/"where"/"which" questions (round 8: a "what" question's own embedded
// presupposition is instead reached via ClausePresuppositions' subordinate/relative-clause scan,
// not here) and "how" followed by anything other than an auxiliary verb (the "how many" pass-
// through, see howAuxiliaries); plain yes/no questions ("Did the vehicles fire on BRAVO 2?" —
// asking IF something is true is not presupposing that it is); and any question with no leading
// WH-word (e.g. "BRAVO 2's status?").
func QuestionPresupposition(question string) (premise string, has bool) {
	q := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(question), "?"))
	m := whLeadRe.FindStringSubmatchIndex(q)
	if m == nil {
		return "", false
	}
	wh := strings.ToLower(q[m[2]:m[3]])
	rest := strings.TrimSpace(q[m[1]:])
	if rest == "" {
		return "", false
	}
	if wh == "how" {
		nextWord := ""
		if nw := leadingWordRe.FindStringSubmatch(rest); nw != nil {
			nextWord = strings.ToLower(nw[1])
		}
		if !howAuxiliaries[nextWord] {
			return "", false
		}
	}
	return rest, true
}

// ClausePresuppositions (round 8, BRIEF-R8.md Check 2: "premise on every clause") is
// QuestionPresupposition's own round-7 leading-WH extraction, UNIONED with two new scans that run
// over the WHOLE question regardless of its leading word: subordinateClauseRe (a subordinate
// clause introduced by after/before/when/while/once/until, anywhere) and relativeClauseRe (a
// relative clause on a definite noun phrase, anywhere). Each presupposed clause is checked
// independently (Ask, below, refuses on the FIRST one found unsupported) — a question can carry
// more than one false premise, and this is deliberately not a single combined string the way
// round 7's own doc comment warned against for evidence rendering ("several unrelated rendered
// observations stitched into one premise string measurably produces spurious non-entailment"):
// the same risk applies in reverse here, concatenating two unrelated clauses into one premise
// could spuriously fail entailment for a clause that would, alone, be fine.
//
// Deduplicated (case-insensitive) so a leading "when"/"why"/"who"/"how did" question — which the
// subordinate-clause scan also matches, since its own trigger word sits at position zero too —
// is not checked twice.
func ClausePresuppositions(question string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		key := strings.ToLower(p)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}

	if premise, has := QuestionPresupposition(question); has {
		add(premise)
	}

	q := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(question), "?"))
	if m := subordinateClauseRe.FindStringSubmatch(q); m != nil {
		add(m[1])
	}
	if m := relativeClauseRe.FindStringSubmatch(q); m != nil {
		add(m[1] + " " + m[2])
	}

	return out
}

// supportedInStore (round 8: shared by both Check 1's focus and Check 2's clause premises, per the
// brief's own identical wording for each — "lexical/synonym or NLI") reports whether phrase is
// grounded in contextBlock: TRUE OR, not round 7's own confirmatory-only posture (round 7's
// PresuppositionUnsupported treated a lexical miss as an immediate, final veto, with the NLI
// entailer only ever able to TIGHTEN a lexical pass, never rescue a lexical miss). Widened here
// for two reasons measured building round 8: (1) the brief's own wording for both new checks is
// an explicit OR, not "lexical, confirmed by NLI"; (2) ClausePresuppositions now scans far more of
// the question (any subordinate/relative clause, anywhere) than round 7's leading-word-only scan
// did, which raises the chance of flagging a clause that is semantically supported but phrased
// differently than the store's own text and has no configured synonym for it — the NLI entailer,
// not a bigger hand-maintained synonym list, is the right rescue for that specific gap. A
// genuinely false premise/focus is unaffected: the real NLI model finds no entailment for one
// either way (round-7 BUILD-REPORT.md's own measured score margins, entail.go's own doc comment:
// every live score observed is either >=0.92 or <=0.03, nowhere near EntailThreshold=0.5), so
// widening the OR does not let a false premise ride through on vocabulary alone the way the
// pre-round-6 analyst did.
func supportedInStore(ctx context.Context, phrase, contextBlock string) bool {
	if ok, _ := guardLexicalSupport(phrase, contextBlock); ok {
		return true
	}
	if entailer == nil {
		return false
	}
	lines := nonEmptyLines(contextBlock)
	for _, line := range lines {
		label, prob, err := entailer.Entails(ctx, line, phrase)
		if err != nil {
			continue
		}
		if label == grounding.LabelEntailment && prob >= EntailThreshold {
			return true
		}
	}
	return false
}

// PresuppositionUnsupported reports whether contextBlock (the SAME retrieved context Ask hands
// the drafter — Retrieved.ContextBlock, nothing re-queried) supports premise, via supportedInStore
// above. A premise that fails both lexically and (if an entailer is active) semantically is
// refused immediately, no drafter call needed — this closes Q4's own false premise, and now (round
// 8) every subordinate/relative-clause premise ClausePresuppositions finds too.
func PresuppositionUnsupported(ctx context.Context, premise, contextBlock string) (unsupported bool, reason string) {
	if supportedInStore(ctx, premise, contextBlock) {
		return false, ""
	}
	return true, fmt.Sprintf("nothing in the store supports that %s (round-7/8 question-premise check)", premise)
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}
