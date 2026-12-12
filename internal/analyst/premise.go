// Phase-6 round-7 Fix 1 (ops/phase-6/BRIEF-R7.md, round-6 REVIEW.md finding 1 / Q4): a question-
// premise check that runs BEFORE the analyst is ever called. "Why did the vehicles fire on
// BRAVO 2?" PRESUPPOSES "the vehicles fired on BRAVO 2" — a false premise the store has no
// observation for. Round 6's own guards (guardQuestionRelevance/guardLexicalSupport, and now
// checkEntailment) all run AFTER a claim is drafted, and all three were shown (REVIEW.md round 6
// Finding 1) to admit a claim that abandons the premise and restates an unrelated grounded fact
// instead — this check closes the SAME question a different way, by refusing to draft at all when
// the question's own presupposition has no support, so there is no claim left for a restatement
// to hide behind.
//
// Ported in spirit from superConductor's cmd/scd/attribute.go questionPremiseMismatch (read-only
// reference, CLAUDE.md rule 1) — that function is itself narrowly domain-shaped (money-vs-count,
// cumulative-vs-year, a knowledge-corpus "claim answers the wrong SLICE of the question" check),
// not a general presupposition extractor, so it does not fit brain's own question shapes
// verbatim; what carries over is the POSTURE superConductor's own design doc states for it
// (deterministic, narrow, checked independently of whichever evidence argmax would otherwise
// pick) — ported here as brain's own extraction, suited to its own tactical "why/when/how/who did
// X do Y" question shapes, not a copy of the money/count vocabulary.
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
// question's own interrogative scaffolding.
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
// for a missing MEASURE instead (the brief's own named "how many" pass-through case, generalised:
// "how far apart were the two video detections" no more presupposes an event than "how many
// vehicles" does — both ask for a number, round-7's own G-ANA-12 "bridge_r10_detections" specimen
// is exactly this shape, measured directly as a false positive before this carve-out existed).
var howAuxiliaries = map[string]bool{
	"did": true, "do": true, "does": true, "was": true, "were": true, "has": true, "have": true,
	"had": true, "is": true, "are": true, "can": true, "could": true, "will": true, "would": true,
	"shall": true, "should": true, "might": true, "may": true,
}

// QuestionPresupposition extracts the clause question presupposes true, deterministically — the
// embedded clause after a presupposing WH-word, unchanged (no re-conjugation attempted: "why did
// X fire on Y" extracts to "did X fire on Y", which is sufficient for both the lexical check below
// and the NLI entailer, neither of which requires grammatical tense correction to judge whether a
// store's own text supports the same content).
//
// has is false for: "what"/"where"/"which" questions and "how" followed by anything other than an
// auxiliary verb (the brief's own named "how many" pass-through, generalised — see howAuxiliaries)
// — these ask for a missing ARGUMENT or MEASURE, not whether an event already happened; plain
// yes/no questions ("Did the vehicles fire on BRAVO 2?" — asking IF something is true is not
// presupposing that it is); and any question with no leading WH-word (e.g. "BRAVO 2's status?").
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

// PresuppositionUnsupported reports whether contextBlock (the SAME retrieved context Ask hands
// the drafter — Retrieved.ContextBlock, nothing re-queried) supports premise — deterministic
// lexical check first (brief: "deterministic first"), reusing guardLexicalSupport exactly as
// check.go's own entailment veto does, so a question premise is held to the SAME "every content
// word must appear, or a configured synonym, in the evidence" bar a drafted claim already is. A
// premise that fails this lexically (Q4's own case: "fire"/"fired" nowhere in the store) is
// refused immediately, no model call needed — this IS the deterministic path the brief asks for
// first, and it alone is enough to catch a false premise whose vocabulary is simply absent.
//
// Only when the lexical check PASSES (every premise word happens to appear somewhere in
// contextBlock — which a premise sharing only generic vocabulary with real, unrelated store text
// could do coincidentally) does the NLI entailer run a confirmatory check (brief: "the NLI model
// MAY be used to test store text against the premise") — contextBlock must actually ENTAIL
// premise, not merely share its words. entailer absence or error here does NOT itself refuse the
// question (unlike checkEntailment's own fail-closed posture for a drafted CLAIM): the
// deterministic check already found lexical support, and this is a confirmatory second layer on
// top of it, not the question-premise check's only line of defence — refusing a question outright
// because the confirmatory model call happened to be unavailable, when the cheaper deterministic
// check already cleared it, would over-refuse for a reason unrelated to whether the premise is
// actually supported.
// PER-LINE OR, NOT ONE WHOLE-BLOCK PREMISE: the same reason checkEntailment (check.go) runs its
// own confirmation per cited observation rather than over one concatenated string — measured
// directly (BUILD-REPORT.md "Round 7"), handing the NLI cross-encoder several unrelated rendered
// observations stitched into a single premise string measurably produces spurious non-entailment
// even when ONE of those lines, alone, would clearly entail the premise. contextBlock is
// renderContext's own one-line-per-observation rendering (retrieve.go), so splitting on "\n"
// recovers exactly that same per-observation granularity without re-querying the store.
func PresuppositionUnsupported(ctx context.Context, premise, contextBlock string) (unsupported bool, reason string) {
	if ok, lexReason := guardLexicalSupport(premise, contextBlock); !ok {
		return true, fmt.Sprintf("nothing in the store supports that %s (%s, round-7 question-premise check)", premise, lexReason)
	}
	if entailer == nil {
		return false, ""
	}
	lines := nonEmptyLines(contextBlock)
	if len(lines) == 0 {
		return false, ""
	}
	sawResult := false
	for _, line := range lines {
		label, prob, err := entailer.Entails(ctx, line, premise)
		if err != nil {
			continue
		}
		sawResult = true
		if label == grounding.LabelEntailment && prob >= EntailThreshold {
			return false, ""
		}
	}
	if !sawResult {
		return false, "" // every call errored — an infra problem, not a semantic finding; confirmatory only.
	}
	return true, fmt.Sprintf(
		"nothing in the store supports that %s (the store's own text does not entail it, round-7 question-premise check)", premise)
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
