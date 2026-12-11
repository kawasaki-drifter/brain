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
	// Delay, if set, is slept before returning — phase-6 round-4 Fix 3: on this round's much
	// faster analyst model, live SITREP wall-clock is too fast (and too close, worst case, to a
	// genuinely-sequential SITREP's own wall-clock — both now measure in low-single-digit-to-
	// low-double-digit seconds) to reliably distinguish Report's concurrent section dispatch
	// (report.go's own Fix 1a) from a regression that reverted it back to sequential, by live
	// timing alone (REVIEW.md round-3 §4: "the mutant table above shows RED only ... not because
	// serialisation was caught"). A controllable, model-independent delay lets a gate assert the
	// SAME thing deterministically and hermetically instead: N sections each sleeping Delay run
	// in ~Delay wall-clock if genuinely concurrent, ~N*Delay if not — see
	// internal/gate/gate_report_test.go's TestGateANA10.
	Delay time.Duration
}

func (s *ScriptedDrafter) Draft(ctx context.Context, question, contextBlock string, anchorNow time.Time) ([]DraftClaim, error) {
	if s.Delay > 0 {
		select {
		case <-time.After(s.Delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if s.Err != nil {
		return nil, s.Err
	}
	return s.Claims, nil
}
