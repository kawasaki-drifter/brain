package knowledge

// BUILDER'S OWN TESTS. They do not count — gates/ decides done. They exist for two obligations
// gates/seal-checkpoint/CONTRACT.md §6 puts on this round and that no arm in that unit observes:
//
//   - §6.2, THE OPERATOR ACT. G-ABS-e taught this product that a refusal naming a cause and no act is how a
//     fail-closed becomes a brick, and that the only honest grading of a recovery sentence is to CARRY IT
//     OUT. recordLossRefusal names one; nothing in gates/seal-checkpoint reads it, so it is measured here,
//     with G-ABS-e's own reading rule (a verb and the path in the same sentence) and G-ABS-e's own verdict
//     (the act must bring the box back).
//   - THE UPGRADE PATH. seal_checkpoint.go claims a store sealed by a build from before this commit still
//     opens. That claim bricks every existing mission if it is wrong, it is reachable by no gate (every
//     fixture in the exam seals with the CURRENT binary), and it is exactly the direction CONTRACT.md §2 P2
//     exists to refuse. So it is driven rather than asserted.
//
// They work at the OpenSealedDB/Store layer rather than through OpenSealed, deliberately: that is the layer
// where the sealed artefact is composed, so a legacy ciphertext can be BUILT here and cannot be built at all
// through the product's own seal.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

// sealFixture builds a real sealed store at `sealed` holding `rows` authenticated record rows, and returns
// the working-DB image and the record mark that was reached. Everything goes through the real append path.
func sealFixture(t *testing.T, dir string, rows int) (dbImage []byte, mark recordCheckpoint) {
	t.Helper()
	work := filepath.Join(dir, "fixture.db")
	st, err := Open(work)
	if err != nil {
		t.Fatalf("fixture: open working store: %v", err)
	}
	ah := make([]byte, 32)
	for i := range ah {
		ah[i] = 0x5a
	}
	if aerr := st.InstallAnchorKey(ah); aerr != nil {
		t.Fatalf("fixture: install anchor key: %v", aerr)
	}
	for i := 0; i < rows; i++ {
		e, eerr := envelope.New("chk-fixture", time.Now(), envelope.Answer, envelope.Measured,
			envelope.Producer{Model: "m", Tier: "T1", PromptVersion: "v1"}, []byte("a mission row"))
		if eerr != nil {
			t.Fatalf("fixture: envelope: %v", eerr)
		}
		if aerr := st.Append(context.Background(), e); aerr != nil {
			t.Fatalf("fixture: append: %v", aerr)
		}
	}
	m, ok := st.recordMark()
	if rows > 0 && !ok {
		t.Fatalf("fixture: %d rows were appended and the store holds no high-water mark", rows)
	}
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("fixture: close: %v", cerr)
	}
	img, rerr := os.ReadFile(work)
	if rerr != nil {
		t.Fatalf("fixture: read the working DB image: %v", rerr)
	}
	return img, m
}

// TestARecordLossRefusalNamesAnActThatBringsTheBoxBack — CONTRACT.md §6 obligation 2, carried out.
//
// The fixture is 24SPILL-P25's own shape reduced to its essentials: a ciphertext that ATTESTS three rows and
// carries a database image with none. That is precisely what the product produces when a separate process
// drops the record tables on the scratch and the holder then seals normally.
func TestARecordLossRefusalNamesAnActThatBringsTheBoxBack(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 7)
	sealed := filepath.Join(dir, "store.db")
	work := filepath.Join(dir, "work.db")

	// The mark a mission with three rows reaches...
	_, mark := sealFixture(t, dir, 3)
	// ...over the database image of a mission with none. THE ATTACK, in one line.
	emptyImage, _ := sealFixture(t, t.TempDir(), 0)

	pt, err := encodeSealEnvelope(mark, true, 1, emptyImage)
	if err != nil {
		t.Fatalf("compose the sealed plaintext: %v", err)
	}
	ct, err := Encrypt(key, pt)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if werr := os.WriteFile(sealed, ct, 0o600); werr != nil {
		t.Fatalf("write the sealed store: %v", werr)
	}
	// The commitment a real seal publishes beside it, so the recovery act below is graded against the state
	// an operator actually meets and not a simplified one.
	if perr := publishSealCommitment(sealed, key, 1); perr != nil {
		t.Fatalf("publish the commitment: %v", perr)
	}

	sdb, err := OpenSealedDB(sealed, work, key)
	if err != nil {
		t.Fatalf("SETUP: the decrypt itself refused: %v — this fixture must reach the record comparison", err)
	}
	st, err := Open(sdb.WorkPath())
	if err != nil {
		t.Fatalf("SETUP: open the working store: %v", err)
	}
	refusal := checkSealedRecord(context.Background(), sealed, sdb, st)
	_ = st.Close()
	if refusal == nil {
		t.Fatalf("a store sealed ATTESTING %d rows over a database image carrying 0 opened clean. That is "+
			"24SPILL-P25 restored: the seal is an encoder again.", mark.Count)
	}
	if !recoveryActNamed(refusal.Error(), sealed) || !recoveryActNamed(refusal.Error(), commitmentPathFor(sealed)) {
		t.Fatalf("the record-loss refusal does not name BOTH artefacts in a sentence carrying a recovery "+
			"verb — an operator with no terminal (docs/00 §5) is left with a box that will not start and no "+
			"sentence telling them what to do (24SPILL-P26's whole content).\nThe refusal was:\n%v", refusal)
	}

	// HALF THE ACT IS NOT THE ACT. Removing only the sealed store leaves the commitment, which is
	// absentStoreRefusal's subject — so a message naming only one artefact would have been a recovery
	// sentence that does not recover.
	if rerr := os.Remove(sealed); rerr != nil {
		t.Fatalf("remove the sealed store: %v", rerr)
	}
	if _, oerr := OpenSealedDB(sealed, work, key); oerr == nil {
		t.Fatalf("removing ONLY the sealed store opened the path as a cold appliance — 24SPILL-P24's own " +
			"defect, and the reason this refusal must name both artefacts")
	}

	// THE WHOLE ACT, CARRIED OUT.
	if rerr := os.Remove(commitmentPathFor(sealed)); rerr != nil {
		t.Fatalf("remove the commitment: %v", rerr)
	}
	if _, oerr := OpenSealedDB(sealed, work, key); oerr != nil {
		t.Fatalf("the act the record-loss refusal named was carried out IN FULL and the box did NOT come "+
			"back: %v.\nA recovery sentence that does not recover is worse than none — it costs the operator "+
			"the one attempt they had (G-ABS-e).", oerr)
	}
}

// TestAStoreSealedBeforeThisCommitStillOpens — the upgrade path, driven.
//
// A pre-24SPILL-P25 sealed store is Encrypt(key, <raw sqlite image>) with no envelope. It must still open,
// and it must adopt the record it actually carries as its starting mark — so its NEXT seal attests
// something and the mission is protected from that point on, rather than being stuck legacy forever.
func TestAStoreSealedBeforeThisCommitStillOpens(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 8)
	sealed := filepath.Join(dir, "store.db")
	work := filepath.Join(dir, "work.db")

	img, mark := sealFixture(t, dir, 2)
	ct, err := Encrypt(key, img) // NO envelope: exactly what the pre-fix Seal wrote
	if err != nil {
		t.Fatalf("seal (legacy shape): %v", err)
	}
	if werr := os.WriteFile(sealed, ct, 0o600); werr != nil {
		t.Fatalf("write: %v", werr)
	}

	sdb, err := OpenSealedDB(sealed, work, key)
	if err != nil {
		t.Fatalf("a store sealed by a build from before this commit does NOT open: %v.\nBricking every "+
			"existing mission to close a detection gap is CONTRACT.md §2 P2's own failure.", err)
	}
	if _, carried := sdb.sealedCheckpoint(); carried {
		t.Fatalf("a headerless plaintext was read as carrying a checkpoint")
	}
	st, err := Open(sdb.WorkPath())
	if err != nil {
		t.Fatalf("open the working store: %v", err)
	}
	defer func() { _ = st.Close() }()
	if refusal := checkSealedRecord(context.Background(), sealed, sdb, st); refusal != nil {
		t.Fatalf("a legacy store with an intact record was refused: %v", refusal)
	}
	got, ok := st.recordMark()
	if !ok || got.Count != mark.Count || got.Tail != mark.Tail {
		t.Fatalf("a legacy store adopted mark %+v (ok=%v); want the record's own extent %+v. Without it the "+
			"mission's NEXT seal attests nothing and the store stays legacy forever.", got, ok, mark)
	}
}

// TestAMalformedCheckpointHeaderIsNeverReadAsAnAbsence — the direction this package has been wrong in once.
//
// "I could not parse the evidence" read as "there is no evidence" is 24SPILL-P24's conflation: an artefact
// that demonstrably exists and cannot be read is never an absence. A silent fall-through to the headerless
// reading would repeat it in the same package, and the mutant for it is one deleted `if`.
func TestAMalformedCheckpointHeaderIsNeverReadAsAnAbsence(t *testing.T) {
	cases := map[string][]byte{
		"truncated before its length":  []byte(sealEnvelopeMagic + "\x00\x00"),
		"a length longer than what fo": append([]byte(sealEnvelopeMagic+"\x00\x00\xff\xff"), []byte("{}")...),
		"a header that is not JSON":    append([]byte(sealEnvelopeMagic+"\x00\x00\x00\x04"), []byte("oops")...),
	}
	for name, pt := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, carried, _, err := decodeSealEnvelope(pt)
			if err == nil {
				t.Fatalf("a malformed checkpoint header decoded without error (carried=%v) — an unreadable "+
					"artefact answered as an absent one", carried)
			}
			if !strings.Contains(err.Error(), "seal checkpoint") {
				t.Fatalf("the refusal does not name what could not be read: %v", err)
			}
		})
	}
}

// TestTheEnvelopeCarriesTheDatabaseImageVerbatim — the seal must not become a re-encoder of the mission's
// database. Byte-for-byte is a much smaller claim than "sqlite can still open it", and it is the one the
// reopen depends on.
func TestTheEnvelopeCarriesTheDatabaseImageVerbatim(t *testing.T) {
	img, mark := sealFixture(t, t.TempDir(), 2)
	pt, err := encodeSealEnvelope(mark, true, 1, img)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	cp, _, carried, back, derr := decodeSealEnvelope(pt)
	if derr != nil || !carried {
		t.Fatalf("decode: carried=%v err=%v", carried, derr)
	}
	if cp != mark {
		t.Fatalf("the checkpoint did not round-trip: got %+v want %+v", cp, mark)
	}
	if string(back) != string(img) {
		t.Fatalf("the database image did not round-trip verbatim: %d bytes in, %d out", len(img), len(back))
	}
}
