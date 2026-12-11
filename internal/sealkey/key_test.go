package sealkey

import (
	"bytes"
	"os"
	"testing"
)

// TestSoftwareKeySurvivesRestart pins REVIEW.md Finding 9: a store opened under the dev
// software-key fallback must reopen with the SAME DEK on a second process, not silently mint a
// fresh one (which would orphan every observation already sealed under the first). Before the
// fix, the read-back length check (== 32) could never match the 64-byte (masked-DEK || mask) blob
// wrapSoftware itself writes, so every "restart" actually took the fresh-DEK branch.
func TestSoftwareKeySurvivesRestart(t *testing.T) {
	runDir := t.TempDir()
	const missionID = "test-mission"

	first, err := newSoftwareKeySource(runDir, missionID, nil)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	dek1, err := first.DEK()
	if err != nil {
		t.Fatal(err)
	}
	dek1Copy := append([]byte(nil), dek1...)
	first.Close()

	second, err := newSoftwareKeySource(runDir, missionID, nil)
	if err != nil {
		t.Fatalf("second open (restart): %v", err)
	}
	dek2, err := second.DEK()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dek1Copy, dek2) {
		t.Fatalf("restart minted a different DEK: first=%x second=%x — every observation sealed under the first key is now orphaned", dek1Copy, dek2)
	}

	b, err := os.ReadFile(first.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 64 {
		t.Fatalf("persisted key file is %d bytes, want 64 (masked-DEK || mask)", len(b))
	}
}

func TestWrapUnwrapSoftwareRoundTrips(t *testing.T) {
	dek, err := freshDEK()
	if err != nil {
		t.Fatal(err)
	}
	wrapped := wrapSoftware(dek)
	if len(wrapped) != 64 {
		t.Fatalf("wrapped length = %d, want 64", len(wrapped))
	}
	if got := unwrapSoftware(wrapped); !bytes.Equal(got, dek) {
		t.Fatalf("unwrapSoftware(wrapSoftware(dek)) = %x, want %x", got, dek)
	}
}
