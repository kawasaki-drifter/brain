package analyst

import (
	"fmt"
	"os"
	"testing"

	"brain/services/inference"
)

// TestMain activates the REAL, loadout-pinned NLI entailer once for this whole test binary —
// every CheckClaims-driven test in this package (check_test.go, premise_test.go, ask_test.go)
// then exercises the SAME checkEntailment path /v1/ask and /v1/report run live, not a stub
// standing in for it. This is deliberate: round-7's own "Proof" bar (G-ANA-12, R7-R10, Q4) is a
// claim about how the real model behaves, which a hand-authored stub cannot stand in for.
//
// If the loadout at ResolveLoadoutPath carries no entail block (or it fails to activate), this
// package's checkEntailment-dependent tests are left to run against entailer==nil, which fails
// CLOSED — those tests then fail loudly naming the real cause, rather than silently skipping and
// masking a provisioning gap on this machine (CLAUDE.md rule 9: no silent degrade).
func TestMain(m *testing.M) {
	path := inference.ResolveLoadoutPath()
	if path == "" {
		fmt.Fprintln(os.Stderr, "analyst: TestMain: no loadout found (BRAIN_LOADOUT / ~/.brain/loadout.json) — "+
			"entailment-dependent tests will fail closed")
		os.Exit(m.Run())
	}
	closeFn, ok, err := ActivateEntailer(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "analyst: TestMain: ActivateEntailer: %v — entailment-dependent tests will fail closed\n", err)
		os.Exit(m.Run())
	}
	if !ok {
		fmt.Fprintln(os.Stderr, "analyst: TestMain: loadout has no entail block — entailment-dependent tests will fail closed")
		os.Exit(m.Run())
	}
	code := m.Run()
	closeFn()
	os.Exit(code)
}
