package analyst

import (
	"context"
	"testing"
	"time"
)

// TestAsk_ZeroDraftedClaimsBecomesExplicitUnknown is phase-6 round-2 REVIEW.md Finding 7: Ask
// must mirror Report's own "a section with no supported claim says UNKNOWN" fallback — a
// well-formed zero-claims draft (the model correctly declining, or a bare "{}"/"{"claims":[]}"
// reply per Finding 8) must read as one explicit UNKNOWN line, never a bare empty slice a client
// could mistake for its own rendering bug.
func TestAsk_ZeroDraftedClaimsBecomesExplicitUnknown(t *testing.T) {
	store := openTestStore(t)
	drafter := &ScriptedDrafter{Claims: nil}
	res, err := Ask(context.Background(), store, drafter, "anything", nil, nil, DefaultRetrievalBound(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 1 || !res.Lines[0].Unknown {
		t.Fatalf("got %+v, want exactly one explicit UNKNOWN line", res.Lines)
	}
	if res.Lines[0].FailedCheck == "" {
		t.Error("the fallback UNKNOWN line names no reason")
	}
}
