package analyst

import (
	"context"
	"errors"
	"strings"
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

// TestAsk_DraftFailureDegradesToUnknownNeverAHardError was measured live this round: a model
// reply truncated mid-reasoning (DefaultNumPredict's own fix) fails parseClaims, which Draft
// propagates as an error. Ask must turn that into one UNKNOWN line, not a hard error a handler
// would otherwise surface as a bare 502 (REVIEW.md Finding 4's own "never a bare 502").
func TestAsk_DraftFailureDegradesToUnknownNeverAHardError(t *testing.T) {
	store := openTestStore(t)
	drafter := &ScriptedDrafter{Err: errors.New(`analyst: model reply is not the JSON claims shape this layer asked for: "garbage mid-thought"`)}
	res, err := Ask(context.Background(), store, drafter, "anything", nil, nil, DefaultRetrievalBound(), time.Now())
	if err != nil {
		t.Fatalf("Ask returned a hard error, want a graceful UNKNOWN result: %v", err)
	}
	if len(res.Lines) != 1 || !res.Lines[0].Unknown {
		t.Fatalf("got %+v, want exactly one UNKNOWN line", res.Lines)
	}
	if strings.Contains(res.Lines[0].FailedCheck, "garbage mid-thought") {
		t.Fatalf("UNKNOWN line leaked the drafter's raw error/reply text: %q", res.Lines[0].FailedCheck)
	}
}
