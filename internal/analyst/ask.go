package analyst

import (
	"context"
	"log"
	"time"

	"brain/internal/obs"
)

// AskResult is /v1/ask's whole answer: checked claims plus UNKNOWN lines (brief item 3), and the
// retrieval bookkeeping a caller needs to render an honest "what did brain look at" footer.
type AskResult struct {
	Lines           []Line   `json:"lines"`
	MatchedTerms    []string `json:"matched_terms,omitempty"`
	ObservationsLen int      `json:"observations_considered"`
	Truncated       bool     `json:"truncated"`
}

// Ask runs the whole pipeline the brief names: retrieve (deterministic), draft (the one model
// call, drafter — real Client or a gate's ScriptedDrafter), check (internal/fuse.EvidenceCheck,
// via CheckClaims) — and returns ONLY the result of that last step. Nothing drafter.Draft
// returns is visible to this function's caller directly; AskResult.Lines is CheckClaims' output,
// never DraftClaim (G-ANA-4's structural guarantee one level up).
func Ask(ctx context.Context, store *obs.Store, drafter Drafter, question string, roster, areas []string, bound RetrievalBound, now time.Time) (AskResult, error) {
	retrieved, err := Retrieve(ctx, store, question, roster, areas, bound, now)
	if err != nil {
		return AskResult{}, err
	}
	// Round-7 Fix 1: the question-premise check runs BEFORE the analyst is ever called — a
	// question whose own presupposition (round-6 REVIEW.md Finding 1's Q4: "why did X fire on Y"
	// presupposes "X fired on Y") has no support in what was just retrieved never reaches drafting
	// at all, so there is no claim for a topic-abandoning restatement to hide behind (see
	// premise.go's own doc comment for why round 6's own after-the-fact guards could not close
	// this). Ask-only, same scoping rationale guardQuestionRelevance's own call site already
	// states: Report's section prompts are fixed categorical templates, not a user's own question,
	// so they have no premise of this kind to presuppose.
	if premise, has := QuestionPresupposition(question); has {
		if unsupported, reason := PresuppositionUnsupported(ctx, premise, retrieved.ContextBlock); unsupported {
			return AskResult{
				Lines:           []Line{unknownLine(reason)},
				MatchedTerms:    retrieved.MatchedTerms,
				ObservationsLen: len(retrieved.Observations), Truncated: retrieved.Truncated,
			}, nil
		}
	}
	drafts, err := drafter.Draft(ctx, question, retrieved.ContextBlock, now)
	if err != nil {
		// A model-side failure (a reply truncated mid-reasoning and left unparseable, an
		// unreachable/slow engine, a ctx deadline from the caller) degrades to one explicit
		// UNKNOWN line, never a hard error that would surface as a bare 502 — the same posture
		// a timeout must take per the brief (Finding 4) and the same "never silently drop, name
		// it" posture report.go's own per-section degrade takes for the identical failure mode.
		// The error itself is logged server-side, never placed in the UNKNOWN line's own reason
		// (parseClaims' own error message quotes the model's raw, unchecked reply text — G-ANA-4
		// forbids that reaching the API/UI even inside an error string).
		log.Printf("analyst: ask: drafting: %v", err)
		return AskResult{
			Lines:           []Line{unknownLine("drafting failed or timed out (see server log)")},
			MatchedTerms:    retrieved.MatchedTerms,
			ObservationsLen: len(retrieved.Observations), Truncated: retrieved.Truncated,
		}, nil
	}
	scope := QuestionTimeScope(question, now)
	lines, err := CheckClaims(ctx, store, obs.InsightAskClaim, question, drafts, scope)
	if err != nil {
		return AskResult{}, err
	}
	if len(lines) == 0 {
		// REVIEW.md Finding 7: mirror report.go's own "a section with no supported claim says
		// UNKNOWN" fallback — zero drafted claims (the model correctly declining, or a well-formed
		// "{}"/"{"claims":[]}" reply per Finding 8) must read as "brain looked and found nothing",
		// never as an empty list a client could mistake for its own rendering bug.
		lines = []Line{unknownLine("nothing in the store supports an answer to this question")}
	}
	return AskResult{
		Lines: lines, MatchedTerms: retrieved.MatchedTerms,
		ObservationsLen: len(retrieved.Observations), Truncated: retrieved.Truncated,
	}, nil
}
