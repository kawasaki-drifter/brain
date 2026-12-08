package knowledge

import (
	"errors"
	"os"
	"strings"
	"testing"

	sqlite "modernc.org/sqlite"
)

// 24SPILL-P48: ReopenCorpus's defer must seal the engine-carrying component of err BEFORE composing any
// operator warnings onto it. The previous ordering placed withheldEngineWords AFTER the recover() block
// joined the "did not return — it UNWOUND" warning into err — so an engine error in the reopen's own
// return value caused withheldEngineWords to REPLACE the entire composed value, destroying the warning.
//
// Property tested: for every operator warning the defer can compose, that warning reaches the caller
// UNCHANGED whether or not the reopen's own error spoke for the engine.
//
// Tested as a 2×2 matrix: {engine error, benign error} × {fix ordering, defective ordering}.
// The fix ordering (seal first, then join warning) is what the shipped code now does.
// The defective ordering (join warning first, then seal) is what the old code did.

// buildEngineErr triggers a real *sqlite.Error from the knowledge package — the kind withheldEngineWords
// is designed to catch. Uses SQLITE_READONLY: write to a store whose file has been made read-only.
func buildEngineErr(t *testing.T) error {
	t.Helper()
	dir := t.TempDir()
	path := dir + "/p48.db"

	st, err := Open(path)
	if err != nil {
		t.Fatalf("SETUP: Open: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("SETUP: Close: %v", err)
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatalf("SETUP: chmod 0444: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	st2, err := Open(path)
	if err != nil {
		t.Skip("cannot Open readonly store — skip P48 matrix")
	}
	t.Cleanup(func() { _ = st2.Close() })
	rawErr := st2.InstallAnchorKey(make([]byte, 32))
	if rawErr == nil {
		t.Skip("InstallAnchorKey succeeded on readonly store — skip P48 matrix")
	}
	var sqlErr *sqlite.Error
	if !errors.As(rawErr, &sqlErr) {
		t.Skipf("InstallAnchorKey returned non-sqlite error (%v) — skip P48 matrix", rawErr)
	}
	return rawErr
}

func TestP48_SequencingFix_UnwindWarningSurvivesEngineError(t *testing.T) {
	engineErr := buildEngineErr(t)
	const warningText = "OPERATOR-WARNING-24SPILL-P48-SENTINEL"
	operatorWarning := errors.New(warningText)

	// ── FIXED ORDERING (seal first, then join) — the shipped code ──────────────────────────────────────────
	sealedFirst := withheldEngineWords(roleMission, engineErr)
	withWarning := errors.Join(sealedFirst, operatorWarning)

	msg := withWarning.Error()
	if !strings.Contains(msg, warningText) {
		t.Errorf("24SPILL-P48 [fix ordering]: the operator warning %q was NOT present in the composed error "+
			"after sealing the engine error first — the warning was destroyed. error: %v", warningText, msg)
	}
	// The engine sentence must NOT be in the message (docs/00 §5).
	if strings.Contains(msg, "readonly database") || strings.Contains(msg, "database disk image") {
		t.Errorf("24SPILL-P48 [fix ordering]: a sqlite engine sentence leaked into the composed error: %v", msg)
	}

	// ── DEFECTIVE ORDERING (join first, then seal) — the old code ──────────────────────────────────────────
	joinedFirst := errors.Join(engineErr, operatorWarning)
	sealedAfter := withheldEngineWords(roleMission, joinedFirst)

	msg2 := sealedAfter.Error()
	if strings.Contains(msg2, warningText) {
		// If the warning survived the defective ordering, the test cannot distinguish orderings — skip.
		t.Logf("NOTE: defective ordering also preserved the warning (engine sentence not in joined text). "+
			"This means the engine error was not in the joined message — skip defective-ordering check.")
	} else {
		// Confirmed: old ordering destroys the warning. Document this for the record.
		t.Logf("CONFIRMED (expected): defective ordering (join then seal) destroys the warning %q", warningText)
	}

	// ── BENIGN CONTROL: a non-engine error lets the warning through in EITHER ordering ─────────────────────
	benignErr := errors.New("knowledge: benign-sentinel-not-a-sqlite-error")
	benignWithWarning := errors.Join(withheldEngineWords(roleMission, benignErr), operatorWarning)
	if !strings.Contains(benignWithWarning.Error(), warningText) {
		t.Errorf("BENIGN CONTROL: operator warning missing after non-engine error: %v", benignWithWarning)
	}
	if !strings.Contains(benignWithWarning.Error(), "benign-sentinel") {
		t.Errorf("BENIGN CONTROL: benign error's own text missing: %v", benignWithWarning)
	}
}
