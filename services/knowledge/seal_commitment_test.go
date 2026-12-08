package knowledge

// BUILDER'S OWN TESTS. These do not count — gates/ decides done (docs/03 §the builder's rules). They exist
// because the rule that has kept the last rounds honest is "prove any check you write bites on a real
// violation before you trust its green", and gates/seal-absence's four arms drive exactly two of this
// file's states: commitment absent (cold open permitted) and commitment present-and-valid (refused). The
// other four states are reachable by an attacker and by nothing in the exam.

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testKey(t *testing.T, seed byte) *MissionKey {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = seed
	}
	k, err := missionKeyFromRaw(raw)
	if err != nil {
		t.Fatalf("mission key: %v", err)
	}
	t.Cleanup(k.destroy)
	return k
}

// A virgin path is the ONE state that permits a cold open, and it must permit it: the cheapest wrong fix
// for 24SPILL-P24 refuses every first boot the appliance will ever have.
func TestCommitmentVirginPathIsPositiveEvidenceOfAbsence(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	was, err := missionWasSealedHere(sealed, testKey(t, 1))
	if err != nil || was {
		t.Fatalf("a path where nothing has ever been sealed answered was=%v err=%v; want (false, nil) — "+
			"anything else bricks every first boot", was, err)
	}
}

// The round trip: publish, then read it back under the same key.
func TestCommitmentRoundTrips(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	key := testKey(t, 2)
	if err := publishSealCommitment(sealed, key, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	was, err := missionWasSealedHere(sealed, key)
	if err != nil || !was {
		t.Fatalf("after a publish the commitment answered was=%v err=%v; want (true, nil)", was, err)
	}
	// And the publish leaves exactly the commitment: no temp litter, which would be a second copy of the
	// artefact under a name nothing reads and zeroize does not name.
	entries, rerr := os.ReadDir(filepath.Dir(sealed))
	if rerr != nil {
		t.Fatalf("read dir: %v", rerr)
	}
	if len(entries) != 1 || entries[0].Name() != "store.db.mission" {
		var got []string
		for _, e := range entries {
			got = append(got, e.Name())
		}
		t.Fatalf("publish left %v; want exactly [store.db.mission]", got)
	}
}

// Republishing is what every seal after the first does, and it must not refuse the way dekblob.Create
// does — Create must never replace, this must always replace.
func TestCommitmentRepublishReplaces(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	key := testKey(t, 3)
	for i := 0; i < 3; i++ {
		if err := publishSealCommitment(sealed, key, 1); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}
	if was, err := missionWasSealedHere(sealed, key); err != nil || !was {
		t.Fatalf("after three publishes: was=%v err=%v", was, err)
	}
}

// THE FORGERY CHECK. A writer who has never held the mission key can plant bytes at the commitment path;
// what they cannot do is make them open. The refusal must NOT be silence, and it must not be "no mission
// was ever sealed here" either.
func TestCommitmentCannotBeForged(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	planted := make([]byte, 96)
	if _, err := rand.Read(planted); err != nil {
		t.Fatalf("random: %v", err)
	}
	if err := os.WriteFile(commitmentPathFor(sealed), planted, 0o600); err != nil {
		t.Fatalf("plant: %v", err)
	}
	was, err := missionWasSealedHere(sealed, testKey(t, 4))
	if err == nil {
		t.Fatalf("a planted 96-byte commitment was accepted (was=%v) — a commitment that need not open is "+
			"a marker anyone can write", was)
	}
	if !strings.Contains(err.Error(), "does not open under this mission's key") {
		t.Fatalf("planted commitment refused with the wrong reason: %v", err)
	}
}

// A commitment sealed under a DIFFERENT mission's key is not evidence that this path is virgin. This is
// the state a re-provision at a used path leaves, and reading it as newness is 24PROV-P4's conflation one
// artefact over.
func TestCommitmentFromAnotherMissionRefuses(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	if err := publishSealCommitment(sealed, testKey(t, 5), 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if was, err := missionWasSealedHere(sealed, testKey(t, 6)); err == nil {
		t.Fatalf("a commitment sealed under another key answered was=%v with no error", was)
	}
}

// 24PROV-P5, one artefact over: os.ReadFile follows a symlink and reports the TARGET's ENOENT, which is
// byte-for-byte what an empty directory says. If absence were decided by reading rather than by the
// directory entry, planting a dangling symlink here would hand the whole finding straight back.
func TestCommitmentDanglingSymlinkIsNotAnAbsence(t *testing.T) {
	dir := t.TempDir()
	sealed := filepath.Join(dir, "store.db")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), commitmentPathFor(sealed)); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	was, err := missionWasSealedHere(sealed, testKey(t, 7))
	if err == nil {
		t.Fatalf("a dangling symlink at the commitment path answered was=%v with no error — that is a cold "+
			"open over a mission that may have been sealed here", was)
	}
	if !strings.Contains(err.Error(), "could not be read through") {
		t.Fatalf("dangling symlink refused with the wrong reason: %v", err)
	}
}

// A truncated commitment — what a full disk or an interrupted copy leaves — is neither a mission nor an
// absence, exactly as dekblob treats a zero-length blob.
func TestCommitmentTruncatedRefuses(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	key := testKey(t, 8)
	if err := publishSealCommitment(sealed, key, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	full, rerr := os.ReadFile(commitmentPathFor(sealed))
	if rerr != nil {
		t.Fatalf("read: %v", rerr)
	}
	if err := os.WriteFile(commitmentPathFor(sealed), full[:len(full)-1], 0o600); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if was, err := missionWasSealedHere(sealed, key); err == nil {
		t.Fatalf("a truncated commitment answered was=%v with no error", was)
	}
}

// THE FIX'S OWN RISK SURFACE, and the reason the commitment is published at Seal and not at open: a
// mission that has never completed a seal has nothing to have lost, and its next boot must be ordinary.
// If this ever fails, every box interrupted during its first mission is bricked.
func TestCommitmentAbsentAfterOpenButBeforeSealPermitsAColdOpen(t *testing.T) {
	sealed := filepath.Join(t.TempDir(), "store.db")
	key := testKey(t, 9)
	// Nothing has sealed; publishSealCommitment has not been called. This is the whole state.
	if was, err := missionWasSealedHere(sealed, key); err != nil || was {
		t.Fatalf("a mission provisioned but never sealed answered was=%v err=%v; want (false, nil) — "+
			"anything else refuses the next boot of a box interrupted during its first mission, and "+
			"docs/00 §5 offers no terminal to get out of it", was, err)
	}
}
