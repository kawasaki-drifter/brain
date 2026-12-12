// Phase-6 round-8 Check 1 (ops/phase-6/BRIEF-R8.md, round-7 REVIEW.md §7 Finding 1 / Q2): a
// question-FOCUS check that runs BEFORE the analyst is ever called, alongside premise.go's own
// question-PREMISE check. "What is the fuel status of the convoy vehicles?" does not presuppose
// any EVENT the way "why did the vehicles fire" does (premise.go's own job) — there is no false
// clause to catch — but it does ask about a specific ATTRIBUTE ("fuel status") that round 6/7's
// own guardQuestionRelevance (relevance.go) never required a claim to engage with, since that
// guard is satisfied by sharing just ONE key term with the question, and "vehicles" alone is
// always enough. Round-7 REVIEW.md §7 Finding 1 measured this live, reproducibly, at 82% (9/11):
// a true, grounded, but entirely non-responsive restatement of the vehicle sighting answers a
// question about fuel. This check closes it a different way, before drafting: decide whether the
// store addresses the question's own FOCUS at all, independent of whether it happens to share an
// incidental word with the question.
package analyst

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// whatOfRe matches "what is/are/'s [the] ATTRIBUTE of/for OBJECT" — the brief's own named shape
// ("fuel status" of "convoy vehicles"). Lazy ATTRIBUTE capture stops at the FIRST "of"/"for",
// which is what the brief's own worked example needs ("the fuel status of the convoy vehicles"
// splits at its own "of", not at a later one an OBJECT phrase might itself contain).
var whatOfRe = regexp.MustCompile(`(?i)^what(?:'s|\s+is|\s+are)\s+(?:the\s+)?(.+?)\s+(?:of|for)\s+.+$`)

// whatPossessiveRe matches "what is/are/'s OBJECT's ATTRIBUTE" — the same shape as whatOfRe with
// the possessive word order ("what is BRAVO 2's status" / "what's the convoy's fuel status").
var whatPossessiveRe = regexp.MustCompile(`(?i)^what(?:'s|\s+is|\s+are)\s+.+?'s\s+(.+)$`)

// howManyMuchRe matches "how many/much THING ..." and captures just the first 1-3 words of THING
// — the brief's own "counted thing" for a how-many/how-much question ("How many vehicles were at
// the bridge?" -> "vehicles"). Deliberately capped at 3 words rather than running to the end of
// the question (or to the next auxiliary verb): measured directly building this check, an
// unbounded capture on a question like "How many meters separated the two video tracks near the
// bridge?" has no nearby auxiliary to stop at and would otherwise swallow the WHOLE rest of the
// question as "the focus" — contentWords' own stopword/connective filtering already drops the
// cap's own incidental words (articles, "were"/"did"), so capping at 3 leaves the real counted
// noun in practice without needing to locate a verb boundary at all.
var howManyMuchRe = regexp.MustCompile(`(?i)^how\s+(?:many|much)\s+([A-Za-z]+(?:\s+[A-Za-z]+){0,2})\b`)

// whereLocatedRe matches "where is/are/was/were [the] THING ..." and captures the first 1-3 words
// of THING — the brief's own "located thing" for a where question, same capped-capture rationale
// as howManyMuchRe.
var whereLocatedRe = regexp.MustCompile(`(?i)^where\s+(?:is|are|was|were)\s+(?:the\s+)?([A-Za-z]+(?:\s+[A-Za-z]+){0,2})\b`)

// QuestionFocus extracts what the brief calls the question's focus — the head noun/attribute and
// its object for an attribute-of-object question, or the counted/located thing for a how-many/
// how-much/where question. has is false whenever the question is not one of the shapes above,
// the same conservative posture ClausePresuppositions already takes: a missed extraction leaves
// Check 1 silent, never wrongly UNKNOWN. "when"/"why"/"who"/"how did" questions are deliberately
// NOT given a focus pattern here — those presuppose an EVENT, which is premise.go's own job
// (ClausePresuppositions), not a missing attribute/measure this function extracts.
func QuestionFocus(question string) (focus string, has bool) {
	q := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(question), "?"))
	if m := whatOfRe.FindStringSubmatch(q); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	if m := whatPossessiveRe.FindStringSubmatch(q); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	if m := howManyMuchRe.FindStringSubmatch(q); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	if m := whereLocatedRe.FindStringSubmatch(q); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	return "", false
}

// FocusUnsupported reports whether contextBlock addresses focus at all, via the SAME
// supportedInStore OR (lexical/synonym, or — if neither — NLI entailment of a retrieved
// observation against focus; premise.go's own doc comment on supportedInStore explains the OR).
// A focus with no content word of its own (e.g. extraction landed on pure stopwords) has nothing
// for this check to evaluate and is left to the existing answer-side guards.
func FocusUnsupported(ctx context.Context, focus, contextBlock string) (unsupported bool, reason string) {
	if len(contentWords(focus)) == 0 {
		return false, ""
	}
	if supportedInStore(ctx, focus, contextBlock) {
		return false, ""
	}
	return true, fmt.Sprintf("nothing in the store addresses %s (round-8 question-focus check)", focus)
}
