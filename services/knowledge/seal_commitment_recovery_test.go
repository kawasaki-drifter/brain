package knowledge

// BUILDER'S OWN TESTS. They do not count — gates/ decides done. They exist because gates/seal-absence
// G-ABS-e plants exactly ONE of the four shapes the prover measured (96 random bytes, which lands on the
// Decrypt branch), and 24SPILL-P26's fix is a claim about ALL of missionWasSealedHere's non-absence returns.
// A fix graded on one member of the class it names is a hypothesis nobody tested.
//
// ⭐ A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS. G-ABS-e reaches one branch; this reaches all four,
// including the two shapes (a directory, a dangling symlink) that arrive through artefact.ReadWhole and the
// one (a valid commitment carrying somebody else's sentinel) that no attacker without the mission key can
// even build, so no boot-level fixture ever will.
//
// It grades the SAME WAY G-ABS-e does, deliberately reusing its reading rule rather than a looser one: a
// recovery verb and the artefact's path must appear in the SAME sentence, because a message that names a
// path in a sentence with no verb is what the finding measured. And it CARRIES THE ACT OUT and requires the
// open to succeed afterwards — a recovery sentence that does not recover is worse than none.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recoveryActNamed is G-ABS-e's namedRecoveryAct, held to the same vocabulary on purpose: this test may be
// more generous than the gate about nothing. Its verdict is only ever a precondition for the act below.
func recoveryActNamed(msg, want string) bool {
	verbs := []string{"remove ", "delete ", "rm ", "unlink "}
	for _, line := range strings.Split(msg, "\n") {
		for _, sentence := range strings.Split(line, ". ") {
			lower := strings.ToLower(sentence)
			hasVerb := false
			for _, v := range verbs {
				if strings.Contains(lower, v) {
					hasVerb = true
					break
				}
			}
			if !hasVerb {
				continue
			}
			for _, tok := range strings.Fields(sentence) {
				if strings.Trim(tok, "\"'`.,;:()[]") == want {
					return true
				}
			}
		}
	}
	return false
}

// TestEveryCommitmentRefusalNamesAnActThatClearsIt — 24SPILL-P26 across the whole class.
//
// Each case plants one object at the commitment path of an ABSENT sealed store — which is the only state
// from which OpenSealedDB consults the commitment at all — then requires:
//
//  1. the open REFUSES                       (the fail-closed posture CONTRACT.md §2 chose is not repealed)
//  2. the refusal names `remove <that path>`  (§6's obligation, applied to every return and not one)
//  3. carrying that act out lets the box open (the act is real, not a sentence)
func TestEveryCommitmentRefusalNamesAnActThatClearsIt(t *testing.T) {
	cases := []struct {
		name  string
		plant func(t *testing.T, path string, key *MissionKey)
	}{
		{"96 random bytes (does not open under this key)", func(t *testing.T, path string, _ *MissionKey) {
			body := make([]byte, 96)
			for i := range body {
				body[i] = byte(i * 3)
			}
			if err := os.WriteFile(path, body, 0o600); err != nil {
				t.Fatalf("plant: %v", err)
			}
		}},
		{"a 0-byte file (ciphertext too short)", func(t *testing.T, path string, _ *MissionKey) {
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatalf("plant: %v", err)
			}
		}},
		{"a directory (cannot be read through)", func(t *testing.T, path string, _ *MissionKey) {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatalf("plant: %v", err)
			}
		}},
		{"a dangling symlink (exists, resolves to nothing)", func(t *testing.T, path string, _ *MissionKey) {
			if err := os.Symlink(filepath.Join(filepath.Dir(path), "nowhere"), path); err != nil {
				t.Fatalf("plant: %v", err)
			}
		}},
		{"a commitment that opens but carries another sentinel", func(t *testing.T, path string, key *MissionKey) {
			// Sealed under THIS mission's own key so Decrypt SUCCEEDS and only the sentinel differs. It is the
			// one state an attacker cannot manufacture — it takes the mission key — so no boot-level fixture
			// will ever reach it, and it is exactly the kind of branch a fix graded on one shape misses.
			ct, err := Encrypt(key, []byte("superconductor: some other appliance's sentinel"))
			if err != nil {
				t.Fatalf("plant: %v", err)
			}
			if werr := os.WriteFile(path, ct, 0o600); werr != nil {
				t.Fatalf("plant: %v", werr)
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			sealed := filepath.Join(dir, "store.db")
			work := filepath.Join(dir, "work.db")
			key := testKey(t, 4)
			path := commitmentPathFor(sealed)

			tc.plant(t, path, key)

			_, err := OpenSealedDB(sealed, work, key)
			if err == nil {
				t.Fatalf("with %s planted at the commitment path, the open of an ABSENT sealed store SUCCEEDED. "+
					"CONTRACT.md §2 chose fail-closed: an artefact here that cannot be shown to be nothing may "+
					"be evidence of a mission (24SPILL-P24).", tc.name)
			}
			if !recoveryActNamed(err.Error(), path) {
				t.Fatalf("with %s planted, the refusal names NO ACT that clears it — no sentence carries both a "+
					"recovery verb and %q. ONE create is then a permanent brick on a box that has never been "+
					"provisioned (24SPILL-P26).\nThe refusal was:\n%v", tc.name, path, err)
			}

			// CARRY THE ACT OUT. A sentence that does not recover costs the operator the one attempt they had.
			if rerr := os.RemoveAll(path); rerr != nil {
				t.Fatalf("carrying out the act the refusal named (remove %s): %v", path, rerr)
			}
			if _, oerr := OpenSealedDB(sealed, work, key); oerr != nil {
				t.Fatalf("with %s planted, the refusal named `remove %s` and CARRYING THAT ACT OUT DID NOT BRING "+
					"THE BOX BACK: %v", tc.name, path, oerr)
			}
		})
	}
}
