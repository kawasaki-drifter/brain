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

// supportedInStore (round 8: shared by both Check 1's focus and Check 2's clause premises) reports
// whether phrase is grounded in contextBlock. Lexical/synonym support (guardLexicalSupport) is a
// HARD VETO, not one half of a true OR — a phrase that fails it is UNSUPPORTED, full stop, the
// NLI entailer never gets a chance to rescue it. The entailer, when active, can only TIGHTEN an
// already-lexical-PASS further (round 7 Fix 1's own original posture, kept rather than widened).
//
// This was measured, not assumed, while building round 8: an initial true-OR design (NLI as an
// independent rescue path for a lexical miss) was tried first, since the brief's own wording for
// both checks reads as an OR ("lexical/synonym or NLI"). It produced a live, reproducible FALSE
// entailment — the real cross-encoder scored "vehicles fired" (round 8's own relative-clause
// extraction for "the vehicles that fired") as ENTAILED (label=Entailment, prob=0.84) by the
// Bridge scenario's own transcript line, which states only a sighting, never firing — the exact
// "lexical-overlap heuristic" / HANS-style failure mode checkEntailment's own doc comment already
// documents this model as having for short, high-token-overlap hypothesis/premise pairs (BUILD-
// REPORT.md "Round 8" has the full repro). A false premise is precisely the adversarial case this
// whole check exists to catch, so "0 wrongly answered" cannot be put at the mercy of that known
// model weakness — the deterministic lexical gate is what actually carries the hard safety bar
// here; the entailer's role is to catch a coincidental lexical pass that is not REALLY asserted
// together in the store (round 7's own original rationale), not to launder a lexical miss.
func supportedInStore(ctx context.Context, phrase, contextBlock string) bool {
	return lexicalThenEntail(ctx, phrase, phrase, contextBlock)
}

// lexicalThenEntail is supportedInStore's own mechanics, split out so a caller can hand the NLI
// confirmatory step a DIFFERENT string than the one guardLexicalSupport checks. ClausePresuppositions'
// own premises are already coherent clauses ("the vehicles fired", "did BRAVO 2 open fire on the
// vehicles"), so supportedInStore above uses the same phrase for both. FocusUnsupported (focus.go)
// cannot: QuestionFocus's own capped extraction can land on a grammatical fragment that happens to
// include a stray auxiliary/article word (howManyMuchRe's own doc comment: "How many pickups did
// the video confirm?" caps at "pickups did the") — guardLexicalSupport is unaffected (it already
// extracts CONTENT words internally, so "did"/"the" are dropped before comparison either way), but
// handing that same ungrammatical fragment to the NLI model AS THE HYPOTHESIS is a different
// question than "is pickup supported" — measured directly building round 8: the real cross-encoder
// found no entailment for "pickups did the" against ANY line, lexical pass or not, simply because
// it is not a sentence. FocusUnsupported instead builds a clean hypothesis from focus's own content
// words (the brief's own worked example: "the vehicles' fuel status is reported" — a SENTENCE, not
// the bare raw focus phrase).
func lexicalThenEntail(ctx context.Context, lexicalPhrase, nliHypothesis, contextBlock string) bool {
	if ok, _ := guardLexicalSupport(lexicalPhrase, contextBlock); !ok {
		return false
	}
	if entailer == nil {
		return true
	}
	lines := naturalLanguageLines(contextBlock)
	if len(lines) == 0 {
		return true // lexical already passed; nothing prose-bearing to confirm against either way.
	}
	sawResult := false
	for _, line := range lines {
		label, prob, err := entailer.Entails(ctx, line, nliHypothesis)
		if err != nil {
			continue
		}
		sawResult = true
		if label == grounding.LabelEntailment && prob >= EntailThreshold {
			return true
		}
	}
	if !sawResult {
		return true // every call errored — an infra problem, not a semantic finding; confirmatory only.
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

// naturalLanguageLines narrows nonEmptyLines to the ones actually worth handing an NLI model as a
// premise: retrieve.go's renderLine only ever writes a `text="..."` field for obs.LaneTranscript
// and obs.LaneInsight — a real sentence a human spoke or fuse.go composed. Every other lane's own
// rendered line (cot/voice/detection/klv) is pure field=value structural metadata, often with an
// EMPTY free-text field (an unseen CoT's own remarks, typically "") — measured directly building
// round 8 (see supportedInStore's own doc comment): handing the real cross-encoder one of THESE
// as its "premise" argument produces meaningless, noisy scores (a bare structural CoT line scored
// Entailment at 0.54 for an unrelated hypothesis, just over EntailThreshold) that have nothing to
// do with whether the store's own PROSE supports anything. Excluding them is not a loss of
// evidence: fuse's own insight text and the raw transcript already carry every fact those
// structural lanes could ever contribute in natural-language form.
func naturalLanguageLines(contextBlock string) []string {
	var out []string
	for _, line := range nonEmptyLines(contextBlock) {
		if strings.Contains(line, `text="`) {
			out = append(out, line)
		}
	}
	return out
}
