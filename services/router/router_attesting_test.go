package router

// Builder's own tests for the SECOND END of the artefact binding (OPEN-FINDINGS 24LOADOUT-P6).
// They are NOT the exam — gates/artefact-attestation G-AA-a is, and it asks the production binary over
// HTTP. These exist because a check whose green has not been shown to BITE on a real violation is not a
// check, and because the one thing this finding is about — WHICH of the two seams the router remembers —
// is a property of Serve that no fixture outside this package can see directly.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"testing"
)

func blobFor(name string) []byte { return []byte("WEIGHTS-" + name) }

func digestOf(name string) string {
	sum := sha256.Sum256(blobFor(name))
	return hex.EncodeToString(sum[:])
}

func oneEntryManifest(name string) Manifest {
	return Manifest{Entries: []Entry{{
		Name: name, Capability: Reason, Tier: T1, Origin: "AI2", License: "Apache-2.0",
		Digest: digestOf(name), Priority: 1,
	}}}
}

func openBlob(name string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(string(blobFor(name)))), nil
}

// TestTheTwoEndsAreOnTwoClocks is 24LOADOUT-P6 at the seam that caused it. The LOCAL end is the ~9 s
// manifest→blobs hash and keeps its per-boot cache (docs/01 §2.3 H1, gates/loadverify LV-3/LV-4); the
// ENGINE end is a metadata round trip about somebody else's process and must be re-established for every
// ask. One seam was one clock, and the cheap question inherited the expensive one's memory.
func TestTheTwoEndsAreOnTwoClocks(t *testing.T) {
	var verified, established int
	r, err := NewAttesting(oneEntryManifest("m:7b"), func(string) bool { return true }, openBlob,
		func(string, string) error { verified++; return nil },
		func(string, string) error { established++; return nil })
	if err != nil {
		t.Fatalf("NewAttesting: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := r.Serve(context.Background(), Reason, "unclassified"); err != nil {
			t.Fatalf("ask %d: %v", i+1, err)
		}
	}
	if verified != 1 {
		t.Errorf("the ~9 s local hash ran %d times over 3 asks — verifyOnce's per-boot cache is what LV-3/LV-4 "+
			"own and this fix must not have re-opened it", verified)
	}
	if established != 3 {
		t.Errorf("the engine end was established %d times over 3 asks; it must hold WHEN THE TOKENS ARE "+
			"PRODUCED, and a cached answer to that question is not a weak binding but an expired one", established)
	}
}

// TestAnEngineThatDivergesMidBootIsRefusedBeforeTheSession — the arm G-AA-a varies. The appliance's side
// does not move; the far end's answer changes between two asks.
func TestAnEngineThatDivergesMidBootIsRefusedBeforeTheSession(t *testing.T) {
	agrees := true
	r, err := NewAttesting(oneEntryManifest("m:7b"), func(string) bool { return true }, openBlob,
		func(string, string) error { return nil },
		func(name, pinned string) error {
			if agrees {
				return nil
			}
			return fmt.Errorf("the engine holds a different artefact under %q", name)
		})
	if err != nil {
		t.Fatalf("NewAttesting: %v", err)
	}
	if _, err := r.Serve(context.Background(), Reason, "unclassified"); err != nil {
		t.Fatalf("ask #1 against an agreeing engine was refused: %v", err)
	}
	agrees = false
	if _, err := r.Serve(context.Background(), Reason, "unclassified"); err == nil {
		t.Fatal("the engine's artefact changed mid-boot and the router still returned a Session — every caller " +
			"binds a driveable model from that Session, so this is tokens from weights nothing established")
	}
	// AND THE ANSWER IS NOT PAID FOR BY REFUSING EVERYTHING AFTERWARDS (AA-2): a recovered engine serves.
	agrees = true
	if _, err := r.Serve(context.Background(), Reason, "unclassified"); err != nil {
		t.Fatalf("the engine agreed again and the router kept refusing — re-establishing a binding is not the "+
			"same as declining to answer (docs/00 §3): %v", err)
	}
}

// TestNewAttestingRefusesWithoutTheFarEnd — a router asked for the far end and handed none establishes
// nothing, and must not exist as a check that always passes. NewVerifying's own nil rule, one end along.
func TestNewAttestingRefusesWithoutTheFarEnd(t *testing.T) {
	if _, err := NewAttesting(oneEntryManifest("m:7b"), func(string) bool { return true }, openBlob,
		func(string, string) error { return nil }, nil); err == nil {
		t.Error("constructed an attesting router with no way to establish the artefact that answers")
	}
	if _, err := NewAttesting(oneEntryManifest("m:7b"), func(string) bool { return true }, openBlob,
		nil, func(string, string) error { return nil }); err == nil {
		t.Error("constructed an attesting router with no §2.3 step (2)")
	}
}

// TestTheAttestedTierIsNotTheRosterTier is 24LOADOUT-P5 at the value that carries it. The roster tier is a
// property of a signed ARTEFACT; the tier on an ANSWER says those TOKENS came from it, and this appliance
// establishes the far end only as far as the producing engine's own report.
func TestTheAttestedTierIsNotTheRosterTier(t *testing.T) {
	r, err := NewAttesting(oneEntryManifest("m:7b"), func(string) bool { return true }, openBlob,
		func(string, string) error { return nil }, func(string, string) error { return nil })
	if err != nil {
		t.Fatalf("NewAttesting: %v", err)
	}
	sess, err := r.Serve(context.Background(), Reason, "unclassified")
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if sess.Model.Tier != T1 {
		t.Fatalf("fixture: the roster entry is not T1 (%q), so this test asserts nothing", sess.Model.Tier)
	}
	if got := sess.AttestedTier(); got == string(T1) {
		t.Errorf("the appliance claimed the roster tier %q on tokens whose producing artefact it established "+
			"only by the producing party's own report of a manifest name (docs/00 §3: the tier is bound to the "+
			"weights, not the name)", got)
	}
	if sess.AttestedTier() != TierUnattested {
		t.Errorf("the tier claim is %q, which is neither the roster tier nor the honest absence of one",
			sess.AttestedTier())
	}
	// And the artefact IS established on this side, to blob depth — that is what the record must carry.
	if sess.Model.Digest != digestOf("m:7b") {
		t.Errorf("the session does not carry the artefact identity Serve verified: %q", sess.Model.Digest)
	}
}
