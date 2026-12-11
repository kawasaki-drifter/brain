package analyst

import (
	"context"
	"time"
)

// ScriptedDrafter is the "stub analyst" the phase-6 brief asks for: a Drafter that returns a
// fixed, hand-written set of claims regardless of question or context, so the deterministic
// gates (G-ANA-2/3/4/9) can drive the REAL pipeline (retrieval → draft → check → cited-or-UNKNOWN)
// without a live model, the same role internal/testharness's doubles play for the TAK/Kafka/
// Mumble/video doors. It is exported from this package, not internal/gate, because it implements
// this package's own Drafter interface and gate code is the only intended caller outside tests
// already in this package.
type ScriptedDrafter struct {
	// Claims is returned verbatim from every Draft call. A gate wanting a hostile/malformed claim
	// (a missing evidence ID, an absent grid, an absent count) sets this directly — see
	// internal/gate/gate_ask_test.go's mutant cases for G-ANA-2.
	Claims []DraftClaim
	// Err, if set, is returned instead of Claims — lets a gate exercise the "model unreachable"
	// path without a real network failure.
	Err error
}

func (s *ScriptedDrafter) Draft(ctx context.Context, question, contextBlock string, anchorNow time.Time) ([]DraftClaim, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	return s.Claims, nil
}
