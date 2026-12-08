package knowledge

import (
	"os"
	"path/filepath"
	"testing"
)

// MakeOrphanScratchForTest creates a REAL RAM scratch and writes `canary` into it, then DISCARDS the
// cleanup func — simulating a mission that crashed before its clean Close/Zeroize could tear the scratch
// down. It is the fixture for G-L23g (24L23-F2). Returns the scratch dir, the canary file path, and ok
// (false when RAM scratch is unavailable, e.g. non-macOS without /dev/shm). Test-only.
func MakeOrphanScratchForTest(t *testing.T, canary []byte) (dir, canaryPath string, ok bool) {
	t.Helper()
	d, cleanup, err := newRAMScratch("orphan-fixture", 32)
	if err != nil {
		return "", "", false
	}
	// Deliberately DO NOT defer cleanup — that is the crash we are simulating. But register a t.Cleanup
	// as a safety net so a FAILING sweep can't leak the fixture out of the test run.
	t.Cleanup(func() {
		if _, statErr := os.Stat(d); statErr == nil {
			if cerr := cleanup(); cerr != nil {
				// A leaked RAM scratch is a plaintext leak that outlives the run, so the safety net says
				// so rather than dropping it (the detach's error is a value now — 24ZERO-P3).
				t.Errorf("orphan-scratch fixture %s could not be torn down: %v", d, cerr)
			}
		}
	})
	cp := filepath.Join(d, "work.db-wal")
	if werr := os.WriteFile(cp, canary, 0o600); werr != nil {
		if cerr := cleanup(); cerr != nil {
			t.Errorf("orphan-scratch fixture %s could not be torn down after a failed write: %v", d, cerr)
		}
		return "", "", false
	}
	return d, cp, true
}

// CreateRAMScratchForTest drives the RAM-scratch CREATION path (newRAMScratch) under whatever PATH is
// ambient AT CALL TIME. Unlike MakeOrphanScratchForTest — which always plants its fixture with the genuine
// tool BEFORE a caller can install any decoy, because its own contract is "simulate a crash after a clean
// mint" — this seam takes no position on PATH: a caller that wants to observe creation-time tool
// substitution installs a decoy first and calls this second. It is a thin, read-only wrapper: it does not
// change newRAMScratch's behaviour or call sites, and is exported for exactly one reason (24SWEEP-P5,
// gates/knowledge-owns-its-scratch-tools/CONTRACT.md's own named gap) — the creation half's four pinned
// spawns (hdiutil attach / diskutil erasevolume / 2x hdiutil detach -force) have no exported seam a
// black-box gate can drive under a substituted PATH today.
//
// Returns ramBacked = whether the created scratch (if any) is genuinely RAM-backed, via the SAME ownership
// test the product itself applies to accept a scratch dir (scratchIsRAMBacked, as sealed_open.go calls it) —
// not a re-derived or gate-local copy of that predicate, so "genuinely RAM-backed" means the same thing here
// as it does on the real accept path. err non-nil means creation refused (fail-closed; cleanup is nil, there
// is nothing to release). err == nil && ramBacked == false would mean creation "succeeded" onto something
// that is not RAM-backed — the fail-OPEN shape this seam exists to make observable; it does not occur while
// the four creation-half pins hold, same as the sweep's pins today.
//
// Landed with no production caller yet (24SWEEP-P5, `24HOME-P1` governance-precedes-consumer) — recorded
// in gates/antipattern's a03Ledger at the same commit. Discharges when a creation-half tool-substitution
// gate (gates/knowledge-owns-its-scratch-tools) calls it.
func CreateRAMScratchForTest(missionID string, sizeMB int) (ramBacked bool, cleanup func() error, err error) {
	dir, cleanup, err := newRAMScratch(missionID, sizeMB)
	if err != nil {
		return false, nil, err
	}
	return scratchIsRAMBacked(dir), cleanup, nil
}
