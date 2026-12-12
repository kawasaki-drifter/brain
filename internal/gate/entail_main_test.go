package gate

import (
	"fmt"
	"os"
	"testing"

	"brain/internal/analyst"
	"brain/services/inference"
)

// TestMain mirrors internal/analyst's own TestMain (entail_main_test.go) — this package's live
// TestGateANA* suite (gate_ask_test.go, gate_report_test.go, gate_ana12_test.go) all drive
// internal/analyst.Ask/Report, which now vetoes every claim through the real, loadout-pinned NLI
// entailer (round-7 Fix 2). Activated once here, for this whole test binary, not per test.
func TestMain(m *testing.M) {
	path := inference.ResolveLoadoutPath()
	if path == "" {
		fmt.Fprintln(os.Stderr, "gate: TestMain: no loadout found — entailment-dependent gates will fail closed")
		os.Exit(m.Run())
	}
	closeFn, ok, err := analyst.ActivateEntailer(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gate: TestMain: ActivateEntailer: %v — entailment-dependent gates will fail closed\n", err)
		os.Exit(m.Run())
	}
	if !ok {
		fmt.Fprintln(os.Stderr, "gate: TestMain: loadout has no entail block — entailment-dependent gates will fail closed")
		os.Exit(m.Run())
	}
	code := m.Run()
	closeFn()
	os.Exit(code)
}
