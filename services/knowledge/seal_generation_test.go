package knowledge

// BUILDER'S OWN TESTS for the mission generation (OPEN-FINDINGS 24SPILL-P27). They do not count — gates/
// decides done, and gates/seal-generation's five arms are what say this round is finished. They exist for
// the three things that unit's arms cannot reach, each of which would brick a real box if it were wrong:
//
//   - THE UPGRADE PATH. CONTRACT.md §5 names it as unobservable by any arm — "every fixture here seals with
//     the current binary" — and §6.3 asks for it in writing. A pre-24SPILL-P27 ciphertext can be BUILT at
//     this layer and cannot be produced by the product at all any more, so it is DRIVEN here rather than
//     argued in a REPORT.
//   - THE BYPASS. If deleting the companion beside a current store were served, the whole fix would cost an
//     attacker one `rm`. No arm in the unit removes the commitment while the store is present.
//   - THE ACT. G-ABS-e taught this product that the only honest grading of a recovery sentence is to CARRY
//     IT OUT, and generationRefusal names an act no arm in this unit reads. It is graded here with G-ABS-e's
//     own rule — a verb and the path in the same sentence — and G-ABS-e's own verdict: the act must bring
//     the box back, and here the FIRST act it names must bring the box back WITH ITS RECORD.
//
// They work at the OpenSealedDB layer, for seal_checkpoint_test.go's reason: that is where the sealed
// artefact is composed, so a legacy store can be built and a torn seal can be staged.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// genFixture seals `rows` authenticated record rows to `sealed` at generation `gen`, publishing the
// commitment beside it exactly as Seal does. It returns the ciphertext, so a caller can keep a generation
// aside and put it back — which is the whole attack.
func genFixture(t *testing.T, dir, sealed string, key *MissionKey, rows int, gen int64) []byte {
	t.Helper()
	img, mark := sealFixture(t, dir, rows)
	pt, err := encodeSealEnvelope(mark, rows > 0, gen, img)
	if err != nil {
		t.Fatalf("fixture: encode envelope at gen %d: %v", gen, err)
	}
	ct, err := Encrypt(key, pt)
	if err != nil {
		t.Fatalf("fixture: seal at gen %d: %v", gen, err)
	}
	if werr := os.WriteFile(sealed, ct, 0o600); werr != nil {
		t.Fatalf("fixture: write the sealed store: %v", werr)
	}
	if perr := publishSealCommitment(sealed, key, gen); perr != nil {
		t.Fatalf("fixture: publish the commitment at gen %d: %v", gen, perr)
	}
	return ct
}

// openAt runs the product's own decrypt-and-check over whatever is at `sealed`.
func openAt(t *testing.T, dir, sealed string, key *MissionKey) (*SealedDB, error) {
	t.Helper()
	return OpenSealedDB(sealed, filepath.Join(dir, "work.db"), key)
}

// corpusExtentOf is the corpus attestation a fully-wired seal would carry (24SPILL-P28, gates/seal-corpus).
//
// THESE FIXTURES WORK BELOW OpenSealed, so nothing binds the mission's marks for them and each one has to
// state its own wiring. A seal makes TWO claims about what it is encrypting — how far the record had got,
// and what corpus it was over — and a fixture that wires one and not the other is staging a WIRING FAULT
// rather than a seal, which Seal correctly reports and which is a different test (see the one that stages
// exactly that, deliberately, below).
func corpusExtentOf(t *testing.T, st *Store) corpusCheckpoint {
	t.Helper()
	cm, err := st.corpusExtent(context.Background())
	if err != nil {
		t.Fatalf("fixture: attesting the corpus of the working store: %v", err)
	}
	return cm
}

// TestARolledBackStoreRefusesAndANamedActBringsItBackWithItsRecord — the finding, and §6.2's obligation
// carried out rather than asserted.
//
// THE FIRST ACT THE REFUSAL NAMES MUST NOT BE A DESTRUCTIVE ONE, and this is where that is measured. On a
// box whose sealed store is ABSENT (commitmentRecoveryRoute) the only act available destroys nothing
// recoverable. Here the mission is INTACT AND PRESENT, so a refusal whose advice is "remove them" would be
// the brick wearing a recovery route's clothes. The act graded here is the restore, and the verdict is that
// the box comes back CARRYING THE ROWS — not merely that it starts.
func TestARolledBackStoreRefusesAndANamedActBringsItBackWithItsRecord(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 21)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 2, 1)
	gen1 := mustRead(t, sealed)
	gen1Commitment := mustRead(t, commitmentPathFor(sealed))

	genFixture(t, t.TempDir(), sealed, key, 5, 2)
	if _, err := openAt(t, dir, sealed, key); err != nil {
		t.Fatalf("SETUP: the untouched gen2 mission does not open: %v", err)
	}

	// THE ATTACK: the older ciphertext goes back and the commitment is left as gen2 published it.
	mustWrite(t, sealed, gen1)
	_, err := openAt(t, dir, sealed, key)
	if err == nil {
		t.Fatalf("a rolled-back sealed store opened silently — the whole of 24SPILL-P27")
	}
	if !strings.Contains(err.Error(), "OLDER GENERATION") {
		t.Fatalf("the refusal does not say what is wrong: %v", err)
	}

	// THE ACT, read the way an operator with no terminal reads it: a sentence with a verb and a path in it.
	acts := actsNamedIn(err.Error(), dir)
	if len(acts) == 0 {
		t.Fatalf("the refusal names no act at all — 24SPILL-P26's whole content, one artefact along:\n%v", err)
	}
	// The FIRST act named must be the restore, and the restore must be of the COMPANION. If the first path
	// an operator meets is the sealed store, the sentence they act on destroys the mission.
	if acts[0] != commitmentPathFor(sealed) {
		t.Fatalf("the first act the refusal names is %q, not the companion %q — the first sentence an "+
			"operator reads must be the one that keeps the mission", acts[0], commitmentPathFor(sealed))
	}

	// CARRY IT OUT: put the companion back from the same moment the store came from.
	mustWrite(t, commitmentPathFor(sealed), gen1Commitment)
	sdb, oerr := openAt(t, dir, sealed, key)
	if oerr != nil {
		t.Fatalf("the act the refusal named did not bring the box back: %v", oerr)
	}
	if cp, carried := sdb.sealedCheckpoint(); !carried || cp.Count != 2 {
		t.Fatalf("the restored mission came back attesting carried=%v count=%d; want gen1's 2 rows",
			carried, cp.Count)
	}
	if sdb.generation != 1 {
		t.Fatalf("the restored mission continues from generation %d, want gen1's 1", sdb.generation)
	}
}

// TestDeletingTheCompanionDoesNotBypassTheGeneration — THE BYPASS, and the reason the generation is written
// into BOTH artefacts rather than only into the one beside the store.
//
// A store that carries generation N is itself the testimony that a commitment at N or later was published,
// because every seal publishes one. So its absence is not "nothing to compare against" — it is a missing
// half, and reading it as permission to open is exactly the conflation 24SPILL-P24 was.
func TestDeletingTheCompanionDoesNotBypassTheGeneration(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 22)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 2, 1)
	gen1 := mustRead(t, sealed)
	genFixture(t, t.TempDir(), sealed, key, 5, 2)

	mustWrite(t, sealed, gen1)
	if err := os.Remove(commitmentPathFor(sealed)); err != nil {
		t.Fatalf("remove the companion: %v", err)
	}
	_, err := openAt(t, dir, sealed, key)
	if err == nil {
		t.Fatalf("removing the companion beside a present store opened it — the generation would then cost " +
			"an attacker one `rm` and this fix would be a comment")
	}
	if !strings.Contains(err.Error(), "GONE") {
		t.Fatalf("the refusal does not say the companion is missing: %v", err)
	}
	if len(actsNamedIn(err.Error(), dir)) == 0 {
		t.Fatalf("the refusal names no act:\n%v", err)
	}
}

// TestAnUnreadableCompanionBesideAPresentStoreRefusesAndNamesAnAct — THE NEW DENIAL SURFACE, measured
// rather than reasoned, because it is 24SPILL-P26's own class and this round created it.
//
// Before this commit the commitment was consulted ONLY when the sealed store was absent, so an object
// planted at that name beside a PRESENT store changed nothing. It is consulted on both paths now, so the
// same single `create` any writer of the run directory can perform denies the boot of a provisioned box.
//
// THAT IS NOT A DEFECT AND IT IS NOT FREE, and both halves are worth stating. It cannot be avoided: if an
// unreadable companion were served, an attacker would corrupt it and roll the store back, and the fix would
// be a comment. What it costs is what 24SPILL-P26 measured, so what 24SPILL-P26 bought has to hold here —
// the refusal must NAME AN ACT, and the act must work.
func TestAnUnreadableCompanionBesideAPresentStoreRefusesAndNamesAnAct(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plant func(t *testing.T, path string)
	}{
		{"a directory", func(t *testing.T, p string) {
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatalf("plant: %v", err)
			}
		}},
		{"96 bytes no key ever produced", func(t *testing.T, p string) {
			mustWrite(t, p, make([]byte, 96))
		}},
		{"a dangling symlink", func(t *testing.T, p string) {
			if err := os.Symlink(p+".nowhere", p); err != nil {
				t.Fatalf("plant: %v", err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			key := testKey(t, 31)
			sealed := filepath.Join(dir, "store.db")

			genFixture(t, t.TempDir(), sealed, key, 3, 1)
			if err := os.Remove(commitmentPathFor(sealed)); err != nil {
				t.Fatalf("clear the real commitment: %v", err)
			}
			tc.plant(t, commitmentPathFor(sealed))

			_, err := openAt(t, dir, sealed, key)
			if err == nil {
				t.Fatalf("an unreadable object at the commitment path beside a PRESENT store was served — an " +
					"attacker who can write this directory would corrupt it and roll the store back")
			}
			acts := actsNamedIn(err.Error(), dir)
			if len(acts) == 0 {
				t.Fatalf("the refusal names no act — 24SPILL-P26 exactly, on the surface this round "+
					"created:\n%v", err)
			}
			for _, p := range acts {
				if !strings.HasPrefix(p, dir) {
					t.Fatalf("the refusal names a path outside the run directory: %s", p)
				}
				if rerr := os.RemoveAll(p); rerr != nil {
					t.Fatalf("carrying out %q: %v", p, rerr)
				}
			}
			if _, oerr := openAt(t, dir, sealed, key); oerr != nil {
				t.Fatalf("after carrying out every act the refusal named the box still does not open: %v", oerr)
			}
		})
	}
}

// TestTheDestructiveActNamedByTheRefusalProvisionsCleanly — the LAST act, carried out. It is the one an
// operator deliberately starting a new mission needs, and if it did not work the refusal would be a brick
// with a paragraph.
func TestTheDestructiveActNamedByTheRefusalProvisionsCleanly(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 23)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 2, 1)
	gen1 := mustRead(t, sealed)
	genFixture(t, t.TempDir(), sealed, key, 5, 2)
	mustWrite(t, sealed, gen1)

	_, err := openAt(t, dir, sealed, key)
	if err == nil {
		t.Fatalf("SETUP: the rollback was not refused")
	}
	for _, p := range actsNamedIn(err.Error(), dir) {
		if !strings.HasPrefix(p, dir) {
			t.Fatalf("the refusal names a path outside the run directory: %s", p)
		}
		if rerr := os.RemoveAll(p); rerr != nil {
			t.Fatalf("carrying out %q: %v", p, rerr)
		}
	}
	// Both artefacts named across the sentences are gone, so this is a virgin path again.
	if _, serr := os.Stat(sealed); serr == nil {
		t.Fatalf("the acts the refusal named left the sealed store behind, so a new mission cannot start here")
	}
	sdb, oerr := openAt(t, dir, sealed, key)
	if oerr != nil {
		t.Fatalf("after carrying out every act the refusal named, the path does not provision: %v", oerr)
	}
	if sdb.generation != 0 {
		t.Fatalf("a virgin path continues from generation %d, want 0", sdb.generation)
	}
}

// TestTheUpgradePathOpensAndMintsItsFirstGeneration — CONTRACT.md §6.3, driven.
//
// A store sealed before 24SPILL-P27 carries no generation, and the commitment beside it carries none either
// because the build that wrote it did not know about them. Both shapes are built here because the product
// can no longer produce either. THE PAIR MUST OPEN: bricking every existing mission to close a detection gap
// is CONTRACT.md §2 P2's own failure, and it is the failure this round is most likely to buy.
func TestTheUpgradePathOpensAndMintsItsFirstGeneration(t *testing.T) {
	for _, tc := range []struct {
		name     string
		envelope bool // true: a v1 envelope with a checkpoint and no `gen`; false: a bare DB image
	}{
		{"a pre-24SPILL-P25 store, no envelope at all", false},
		{"a 24SPILL-P25 store, a v1 envelope with no generation", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			key := testKey(t, 24)
			sealed := filepath.Join(dir, "store.db")

			img, mark := sealFixture(t, t.TempDir(), 3)
			pt := img
			if tc.envelope {
				var eerr error
				if pt, eerr = encodeSealEnvelope(mark, true, 0, img); eerr != nil {
					t.Fatalf("compose a v1 envelope: %v", eerr)
				}
			}
			ct, err := Encrypt(key, pt)
			if err != nil {
				t.Fatalf("seal: %v", err)
			}
			mustWrite(t, sealed, ct)
			// The LEGACY commitment: the bare sentinel, which is what every build before this commit
			// published. Written through Encrypt directly because publishSealCommitment cannot make one.
			legacy, err := Encrypt(key, []byte(commitmentSentinel))
			if err != nil {
				t.Fatalf("seal the legacy commitment: %v", err)
			}
			mustWrite(t, commitmentPathFor(sealed), legacy)

			sdb, oerr := openAt(t, dir, sealed, key)
			if oerr != nil {
				t.Fatalf("a mission sealed by a build from before this commit does not open: %v\n"+
					"This is the upgrade path and no arm in gates/seal-generation can reach it: every "+
					"fixture there seals with the current binary.", oerr)
			}
			if sdb.generation != 0 {
				t.Fatalf("a legacy store continues from generation %d, want 0", sdb.generation)
			}
			// AND THE FIRST SEAL AFTER THE UPGRADE MINTS 1 IN BOTH ARTEFACTS, which is what makes the box
			// protected from the next boot on rather than after some later event nobody schedules.
			st, serr := Open(sdb.WorkPath())
			if serr != nil {
				t.Fatalf("open the working store: %v", serr)
			}
			sdb.bindCorpusMark(st.corpusMark)
			st.adoptCorpusMark(corpusExtentOf(t, st))
			sdb.bindRecordMark(st.recordMark)
			st.adoptRecordMark(mark)
			sdb.bindImageFoldIn(st.imageFoldIn)
			if cerr := st.Close(); cerr != nil {
				t.Fatalf("close the working store: %v", cerr)
			}
			if sealErr := sdb.Seal(); sealErr != nil {
				t.Fatalf("the first seal after the upgrade: %v", sealErr)
			}
			reopened, rerr := openAt(t, dir, sealed, key)
			if rerr != nil {
				t.Fatalf("the mission does not reopen after its first post-upgrade seal: %v", rerr)
			}
			if reopened.generation != 1 {
				t.Fatalf("the first seal after the upgrade minted generation %d, want 1", reopened.generation)
			}
		})
	}
}

// TestALegacyStoreUnderACurrentCommitmentRefuses — the downgrade, which is the attack the upgrade path
// would otherwise buy: keep a pre-fix ciphertext of this mission and put it back once the box has upgraded.
// The commitment beside it has advanced, so the pair disagrees and the disagreement is the evidence.
func TestALegacyStoreUnderACurrentCommitmentRefuses(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 25)
	sealed := filepath.Join(dir, "store.db")

	img, mark := sealFixture(t, t.TempDir(), 2)
	legacyPT, err := encodeSealEnvelope(mark, true, 0, img)
	if err != nil {
		t.Fatalf("compose a v1 envelope: %v", err)
	}
	legacyCT, err := Encrypt(key, legacyPT)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	genFixture(t, t.TempDir(), sealed, key, 5, 4) // the box has since upgraded and sealed four times
	mustWrite(t, sealed, legacyCT)

	if _, oerr := openAt(t, dir, sealed, key); oerr == nil {
		t.Fatalf("a pre-24SPILL-P27 ciphertext opened under a commitment that has advanced to generation 4 " +
			"— the upgrade path would then be a permanent downgrade route")
	}
}

// TestACurrentStoreUnderALegacyCommitmentRefuses — the same downgrade from the other side: the COMMITMENT is
// rolled back past the fix while the store stays current. A commitment carrying no generation under a store
// that carries one means the two artefacts were written by different builds, so they are not two halves of
// one mission-moment.
func TestACurrentStoreUnderALegacyCommitmentRefuses(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 26)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 3, 2)
	legacy, err := Encrypt(key, []byte(commitmentSentinel))
	if err != nil {
		t.Fatalf("seal the legacy commitment: %v", err)
	}
	mustWrite(t, commitmentPathFor(sealed), legacy)

	_, oerr := openAt(t, dir, sealed, key)
	if oerr == nil {
		t.Fatalf("a store at generation 2 opened beside a commitment that records no generation at all")
	}
	if !strings.Contains(oerr.Error(), "OLDER one") {
		t.Fatalf("the refusal does not say the companion is the older artefact: %v", oerr)
	}
}

// TestACoherentRestoreOfBothArtefactsServes — CONTRACT.md §2 P2 at this layer, and the residual stated in
// the same test so it cannot be read as an oversight. A pair that moved back TOGETHER agrees, and nothing in
// the run directory can order the two states; ordering them needs a monotonic source the volume does not
// contain. This is what restoring a backup is, and it must serve.
func TestACoherentRestoreOfBothArtefactsServes(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 27)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 2, 1)
	gen1Store := mustRead(t, sealed)
	gen1Commitment := mustRead(t, commitmentPathFor(sealed))
	genFixture(t, t.TempDir(), sealed, key, 5, 2)

	mustWrite(t, sealed, gen1Store)
	mustWrite(t, commitmentPathFor(sealed), gen1Commitment)

	sdb, err := openAt(t, dir, sealed, key)
	if err != nil {
		t.Fatalf("a coherent restore of BOTH artefacts to gen1 was refused: %v\n"+
			"That is the cheapest wrong fix for 24SPILL-P27 — \"refuse anything I have not seen before\" — "+
			"and it bricks every restored appliance.", err)
	}
	if cp, carried := sdb.sealedCheckpoint(); !carried || cp.Count != 2 {
		t.Fatalf("the coherent restore served carried=%v count=%d, want gen1's 2 rows", carried, cp.Count)
	}
}

// TestATornSealServesAndTheNextSealConverges — the ONE case where the store is deliberately allowed to be
// ahead of its companion. Seal writes the ciphertext and THEN publishes the commitment, so a publish that
// fails leaves exactly this state, and Seal reports it. Refusing it on the next boot would turn a reported
// soft failure into a brick.
func TestATornSealServesAndTheNextSealConverges(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 28)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 3, 1)
	// The torn seal: the ciphertext advanced to generation 2, the commitment did not.
	img, mark := sealFixture(t, t.TempDir(), 3)
	pt, err := encodeSealEnvelope(mark, true, 2, img)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	ct, err := Encrypt(key, pt)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	mustWrite(t, sealed, ct)

	sdb, oerr := openAt(t, dir, sealed, key)
	if oerr != nil {
		t.Fatalf("a store one generation AHEAD of its commitment — the torn-seal signature, which Seal "+
			"reports — was refused: %v", oerr)
	}
	if sdb.generation != 2 {
		t.Fatalf("the torn seal continues from generation %d, want the store's 2", sdb.generation)
	}
	// AND IT CONVERGES: the next seal republishes the commitment at 3, so the box is not left permanently
	// one artefact out of step.
	st, serr := Open(sdb.WorkPath())
	if serr != nil {
		t.Fatalf("open the working store: %v", serr)
	}
	sdb.bindCorpusMark(st.corpusMark)
	st.adoptCorpusMark(corpusExtentOf(t, st))
	sdb.bindRecordMark(st.recordMark)
	st.adoptRecordMark(mark)
	sdb.bindImageFoldIn(st.imageFoldIn)
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("close: %v", cerr)
	}
	if sealErr := sdb.Seal(); sealErr != nil {
		t.Fatalf("the next seal: %v", sealErr)
	}
	r, rerr := readSealCommitment(sealed, key)
	if rerr != nil || r.gen != 3 {
		t.Fatalf("after the next seal the commitment records generation %d (err %v), want 3", r.gen, rerr)
	}
}

// TestASealWithNoRecordMarkStillCarriesItsGeneration — the wiring fault that must not become a brick.
//
// Before this round a Seal with no bound record mark wrote NO ENVELOPE AT ALL. If it still did, the store
// would carry no generation while the commitment beside it carried one, and the NEXT boot would read that
// — correctly — as a pre-fix ciphertext under a current commitment and refuse. A wiring fault would have
// become a permanent refusal one boot later, which is why sealEnvelopeHeader has a NoCheckpoint field.
func TestASealWithNoRecordMarkStillCarriesItsGeneration(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 29)
	sealed := filepath.Join(dir, "store.db")

	genFixture(t, t.TempDir(), sealed, key, 2, 1)
	sdb, err := openAt(t, dir, sealed, key)
	if err != nil {
		t.Fatalf("SETUP: %v", err)
	}
	// NO bindRecordMark, NO bindCorpusMark and NO bindImageFoldIn: this is the wiring fault, staged exactly.
	//
	// EVERY HALF IS READ OUT OF THE ONE REPORT (24SPILL-P28). A seal makes three claims about the mission it
	// is encrypting, and they are carried in separate variables joined at the end precisely so that
	// losing all of them is reported as losing all of them: an operator told about the record and not about
	// the corpus has been told part of what happened, and the ordinary way that goes wrong is one `err =`
	// overwriting another. Asserted here rather than trusted, because that is the shape the assignment
	// would take.
	//
	// ⚠️ THE THIRD CLAIM WAS ADDED BY 24SPILL-P37 AND THIS ASSERTION WAS NOT. Until this line, the test
	// asserted two of three and passed — a fixture whose own stated law had outgrown it. Measured at
	// 72147b87, before the assertion was added: the fold-in sentence was already in the report and nothing
	// read it.
	sealErr := sdb.Seal()
	if sealErr == nil {
		t.Fatalf("a seal with neither mark bound reported nothing — the fault is invisible")
	}
	if !strings.Contains(sealErr.Error(), "NO RECORD CHECKPOINT") {
		t.Fatalf("a seal with no bound record mark did not report the record half: %v", sealErr)
	}
	if !strings.Contains(sealErr.Error(), "NO CORPUS ATTESTATION") {
		t.Fatalf("a seal with no bound corpus mark did not report the corpus half — the two reports share one "+
			"return and the second one was lost: %v", sealErr)
	}
	if !strings.Contains(sealErr.Error(), "NO WAL CHECKPOINT WAS TAKEN") {
		t.Fatalf("a seal with no bound fold-in did not report that the image was never made whole "+
			"(24SPILL-P37) — three reports share one return and the third one was lost: %v", sealErr)
	}

	reopened, rerr := openAt(t, dir, sealed, key)
	if rerr != nil {
		t.Fatalf("the boot after a seal that lost its record checkpoint was REFUSED: %v\n"+
			"A wiring fault must not become a brick one boot later.", rerr)
	}
	if reopened.generation != 2 {
		t.Fatalf("the seal that lost its checkpoint carried generation %d, want 2", reopened.generation)
	}
	if _, carried := reopened.sealedCheckpoint(); carried {
		t.Fatalf("a seal with no record mark published a checkpoint anyway — the reopen would then compare " +
			"an empty attestation against a real record and fire a record-loss refusal over a wiring fault")
	}
	// AND THE SAME FOR THE CORPUS, WHICH IS THE HALF THAT WOULD BRICK HARDER (24SPILL-P28). A frame that said
	// "attested, 0 chunks, empty digest" over a mission with a real corpus is not a lost claim, it is a FALSE
	// one: the next boot would compare it against the corpus that is really there, disagree, and fire a
	// corpus-loss refusal naming an attack that never happened — over a wiring fault. That is why
	// corpusEnvelopeHeader.Marked is spelled in the POSITIVE, and this is the assertion that spelling has to
	// answer to.
	if _, carried := reopened.sealedCorpusCheckpoint(); carried {
		t.Fatalf("a seal with no corpus mark published an attestation anyway — the next boot would refuse a " +
			"mission whose corpus nobody touched")
	}
}

// TestGenerationsAdvanceAcrossSeals — the property CONTRACT.md §3.3 asks for in one line: it must ADVANCE.
// A value that is merely DIFFERENT at each seal distinguishes nothing, because two artefacts that disagree
// cannot be ordered.
func TestGenerationsAdvanceAcrossSeals(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 30)
	sealed := filepath.Join(dir, "store.db")

	var last int64
	for cycle := 1; cycle <= 4; cycle++ {
		sdb, err := openAt(t, dir, sealed, key)
		if err != nil {
			t.Fatalf("cycle %d: open: %v", cycle, err)
		}
		st, serr := Open(sdb.WorkPath())
		if serr != nil {
			t.Fatalf("cycle %d: open working store: %v", cycle, serr)
		}
		sdb.bindCorpusMark(st.corpusMark)
		st.adoptCorpusMark(corpusExtentOf(t, st))
		sdb.bindRecordMark(st.recordMark)
		st.adoptRecordMark(recordCheckpoint{Count: int64(cycle), Tail: "t"})
		sdb.bindImageFoldIn(st.imageFoldIn)
		if cerr := st.Close(); cerr != nil {
			t.Fatalf("cycle %d: close: %v", cycle, cerr)
		}
		if sealErr := sdb.Seal(); sealErr != nil {
			t.Fatalf("cycle %d: seal: %v", cycle, sealErr)
		}
		r, rerr := readSealCommitment(sealed, key)
		if rerr != nil {
			t.Fatalf("cycle %d: read the commitment: %v", cycle, rerr)
		}
		if r.gen != int64(cycle) {
			t.Fatalf("cycle %d sealed at generation %d, want %d", cycle, r.gen, cycle)
		}
		if r.gen <= last {
			t.Fatalf("generation %d did not advance past %d", r.gen, last)
		}
		last = r.gen
	}
}

// actsNamedIn reads a refusal the way an operator with no terminal reads it, with G-ABS-e's own rule: an act
// is a path inside the run directory that appears IN A SENTENCE WITH A VERB. Scanning the whole message for
// quoted paths would infer an act nobody stated — every one of these refusals names both artefacts somewhere
// in its explanation, and an extractor that took paths from anywhere would certify a brick.
func actsNamedIn(msg, runDir string) []string {
	verbs := []string{"remove ", "delete ", "rm ", "unlink ", "put ", "restore "}
	var acts []string
	seen := map[string]bool{}
	for _, seg := range strings.FieldsFunc(msg, func(r rune) bool { return r == '\n' || r == '\r' }) {
		for _, sentence := range strings.Split(seg, ". ") {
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
				tok = strings.Trim(tok, "\"'`.,;:()[]")
				if strings.HasPrefix(tok, runDir+string(os.PathSeparator)) && !seen[tok] {
					seen[tok] = true
					acts = append(acts, tok)
				}
			}
		}
	}
	return acts
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) // #nosec G304 -- the test's own directory
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func mustWrite(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
