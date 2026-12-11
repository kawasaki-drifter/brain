package analyst

import (
	"context"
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
	drafts, err := drafter.Draft(ctx, question, retrieved.ContextBlock, now)
	if err != nil {
		return AskResult{}, err
	}
	scope := QuestionTimeScope(question, now)
	lines, err := CheckClaims(ctx, store, obs.InsightAskClaim, drafts, scope)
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
