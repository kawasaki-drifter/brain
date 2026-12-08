package knowledge

// THE MISSION COMMITMENT — the artefact that makes "a mission was sealed at this path" a fact the box
// holds, rather than an inference it draws from the presence of the very file an attacker just removed.
//
// OPEN-FINDINGS 24SPILL-P24, gated by gates/seal-absence. THE DEFECT, measured by the prover (pass 95 §1)
// and reproduced to the byte by G-ABS-a: a real keyed mission with three authenticated record rows, sealed
// to 57372 bytes of ciphertext, then ONE unlink by a writer holding no mission key, no DEK, no SQL access
// and no decryption — and the reopen returned openErr=<nil> rows=0 verifyErr=<nil>. OpenSealedDB's
// fs.ErrNotExist arm read "the ciphertext is not there" as "there is no mission here", Open migrated an
// empty schema, InstallAnchorKey minted a fresh genesis anchor and record_keyed marker, and attestRecord
// published the result as clean. docs/00 §3 says a tampered or ABSENT sealed store REFUSES, never degrades
// to open; store.go's schema comment discharged 24REC-P3's whole DROP-recursion onto that same branch. The
// recursion did not terminate there — it exited the filesystem one level up.
//
// WHY THE DISCRIMINATOR HAS TO BE ON THE DISK. gates/seal-absence's G-ABS-a and G-ABS-c call the IDENTICAL
// four-argument OpenSealed and demand opposite answers: a virgin path must provision, a path whose mission
// was sealed and then removed must refuse. Nothing in the arguments differs, so nothing in the arguments
// can decide it. The finding's own arm (b) names this shape: "PBKDF2 mode has no companion artefact and so
// no discriminator at all — needs a mission marker beside the store."
//
// WHY IT IS PUBLISHED AT Seal AND NOT AT OPEN, which is the whole of the non-bricking half. cmd/scd's
// provision publishes the wrapped-DEK blob at first provision and the sealed store appears only at the
// first Seal — a WHOLE SESSION later. A commitment written when the mission opens would make every box
// interrupted during its first mission refuse its next boot, and docs/00 §5 is "no terminal, ever". That
// over-correction is the one the reviewer measured and declined to freeze (REVIEW-r62 §3): the box that
// has never completed a seal has nothing to have lost.
//
// WHY IT IS AUTHENTICATED RATHER THAN A TOUCHED FILE. Sealing a fixed sentinel under the mission key costs
// one GCM operation and buys a property a bare marker does not have: the commitment cannot be FORGED. A
// writer who has never held the mission key cannot manufacture one that opens, so "a mission was sealed
// here" is a statement only a key-holder has ever been able to make. It buys NOTHING against deletion, and
// that is stated here rather than implied — see the residual below.
//
// THE RESIDUAL, NAMED (gates/seal-absence/CONTRACT.md §5, and the reviewer's H-r62-2). A writer who can
// delete the sealed store can generally delete a companion beside it. This artefact does not close the
// recursion's next level; it closes the level docs/00 §3 and store.go both already claimed was closed. The
// difference it makes is not "unforgeable and undeletable" — it is that the silent case is gone: the box
// either reopens the mission, or refuses and says why. What it can no longer do is come up clean.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"brain/core/artefact"
)

// commitmentSentinel is what the commitment artefact carries in the clear before it is sealed. It is a
// fixed string and it is deliberately NOT mission content: the artefact's whole job is to be READ at a
// moment when the mission's own ciphertext is gone, so anything it carried about the mission would be
// mission plaintext living outside the seal. What must survive is the FACT, and the fact is one bit.
const commitmentSentinel = "brain: a mission has been sealed at this path (24SPILL-P24)"

// ═══ AND THE GENERATION (OPEN-FINDINGS 24SPILL-P27, gates/seal-generation) ═══
//
// The paragraph above says the fact is one bit, and one bit is what 24SPILL-P24 needed. It is not enough for
// the next artefact along: ONE BIT CANNOT ORDER TWO ARTEFACTS. The prover put an older ciphertext of the
// same mission back over the sealed store — one `cp` aside, one `cp` back, no mission key, no DEK, no
// decryption, no SQL — and the box came up serving, three authenticated record rows short, with this
// commitment sitting beside it saying nothing more than "yes, a mission was sealed here". It was right, and
// it was useless: the store was gen1's and the artefact beside it was gen2's and nothing compared them.
//
// ⭐ EVIDENCE THAT TRAVELS INSIDE THE ARTEFACT IT CERTIFIES CANNOT DETECT THE REPLACEMENT OF THAT ARTEFACT.
//
// So the commitment now carries a GENERATION: a counter minted by counting seals from 1, rewritten at every
// seal, and written IDENTICALLY into the sealed store's own header in the same Seal. A reopen puts the two
// side by side. A store BEHIND its commitment is a rollback and refuses; a store that AGREES with it serves,
// which is what makes a coherent backup restore still work (gates/seal-generation/CONTRACT.md §2 P2).
//
// WHY IT IS STILL NOT MISSION CONTENT. The commitment is ENCRYPTED under the mission key before it lands, so
// what is at rest is ciphertext either way; a seal count is not mission plaintext living outside the seal,
// it is the mission's own count of how many times it has been sealed. What has changed is only that the
// artefact now says WHICH mission-moment it belongs to instead of only THAT one exists.
//
// WHY THE COUNTER AND NOT A HASH OF THE PREVIOUS CIPHERTEXT. CONTRACT.md §3.3 leaves the form to the
// builder and asks only that it ADVANCE. A counter advances by construction and needs no second read of the
// artefact it is about; a chain over the ciphertext would make every seal depend on reading back the file it
// had just written, which is one more failure mode on the path that must not brick.
//
// THE VALUE IS SEPARATED FROM THE SENTINEL BY A NEWLINE and is JSON, so a commitment published before this
// commit — the bare sentinel, exactly — is still readable and still means "a mission was sealed here, and I
// do not know which generation". That reading is the upgrade path and it is bounded: see generationVerdict.
const commitmentGenPrefix = commitmentSentinel + "\n"

// commitmentBody is what follows the sentinel. A struct rather than a bare integer so the artefact can grow
// a field without the reader having to guess which shape it is looking at — 24SPILL-P25's header made the
// same choice one file over, and this one has now been widened once already.
type commitmentBody struct {
	Gen int64 `json:"gen"`
}

// encodeCommitment renders the commitment plaintext for a seal at generation gen.
func encodeCommitment(gen int64) ([]byte, error) {
	if gen < 1 {
		return nil, fmt.Errorf("knowledge: seal commitment: refusing to publish generation %d — generations "+
			"are minted by counting seals from 1, and 0 is the value a reader takes to mean \"this artefact "+
			"predates 24SPILL-P27\"", gen)
	}
	body, err := json.Marshal(commitmentBody{Gen: gen})
	if err != nil {
		return nil, fmt.Errorf("knowledge: seal commitment: encode generation: %w", err)
	}
	return append([]byte(commitmentGenPrefix), body...), nil
}

// decodeCommitment reads a commitment plaintext that has ALREADY been decrypted under this mission's key.
//
// It returns gen == 0 for the bare sentinel — a commitment published before 24SPILL-P27, which is the one
// state the upgrade path has to be able to read. Every other unreadable shape is an ERROR, never a 0:
// "I could not parse the evidence" answered as "there is no evidence" is 24SPILL-P24's own conflation, and
// here it would be worse than that, because 0 is the value that OPENS the upgrade path.
func decodeCommitment(pt []byte) (gen int64, err error) {
	if bytes.Equal(pt, []byte(commitmentSentinel)) {
		return 0, nil
	}
	if !bytes.HasPrefix(pt, []byte(commitmentGenPrefix)) {
		return 0, errors.New("knowledge: seal commitment: it opened under this mission's key but does not " +
			"carry this appliance's sentinel")
	}
	var body commitmentBody
	if uerr := json.Unmarshal(pt[len(commitmentGenPrefix):], &body); uerr != nil {
		return 0, fmt.Errorf("knowledge: seal commitment: it carries this appliance's sentinel and a "+
			"generation that does not decode: %w", uerr)
	}
	if body.Gen < 1 {
		return 0, fmt.Errorf("knowledge: seal commitment: it carries generation %d, and a generation is "+
			"minted by counting seals from 1", body.Gen)
	}
	return body.Gen, nil
}

// commitmentSuffix names the artefact beside the sealed store. `.mission` rather than `.seal` so it is not
// read as a second copy of the ciphertext, and beside the store rather than under it because the sealed
// store is one file (docs/01 §7) and this must be readable when that file is not there at all.
const commitmentSuffix = ".mission"

// commitmentPathFor is the one expression naming the artefact. One expression and not two copies of a
// concatenation: 24ZERO-P2 was a DESTROY and an OBSERVATION keyed by two spellings of the same string, and
// this file has a publish and a read in exactly that relationship.
func commitmentPathFor(sealedPath string) string { return sealedPath + commitmentSuffix }

// publishSealCommitment records that a mission has been sealed at sealedPath. Called from Seal AFTER the
// ciphertext has landed, so the commitment never outruns the thing it is a commitment to.
//
// It is REWRITTEN on every seal rather than written once. The alternative — create-if-absent — makes the
// artefact's age a fact nobody maintains, and it would leave a commitment published by a previous mission
// key standing over a re-provisioned path, which is the one state this file's reader cannot interpret.
//
// The write is temp-then-rename in the SAME directory. rename and not link (which is what core/dekblob
// chose, for the opposite reason): dekblob must NEVER replace an existing blob, and this must ALWAYS
// replace the previous commitment, so the primitive that refuses in the kernel is the wrong one here. What
// matters is the same in both: the name never points at a half-written artefact, because a torn commitment
// is unopenable and an unopenable commitment refuses the next boot.
// IT CARRIES THE SAME GENERATION THE SEAL WROTE INTO THE CIPHERTEXT (24SPILL-P27). `gen` is not derived
// here and it is not read back off either artefact: Seal holds the mission's generation in memory across
// the process, advances it once, and hands the SAME value to both writes — so the pair the next reopen
// compares was produced by one decision and not by two readings that could disagree.
func publishSealCommitment(sealedPath string, key *MissionKey, gen int64) error {
	pt, err := encodeCommitment(gen)
	if err != nil {
		return err
	}
	return publishCommitmentPlaintext(sealedPath, key, pt)
}

// publishCommitmentPlaintext is the write, and it is ONE HOME for it (24SPILL-P29, seal_repair.go). The
// seal publishes a generation; the operator's repair republishes either the store's own generation or the
// bare pre-24SPILL-P27 sentinel for a store that carries none — three decisions, one artefact, and the
// alternative was a second temp-then-rename in the repair, which is the shape 24ZERO-P2 already cost this
// product once (a destroy and an observation keyed by two spellings of one string).
//
// It is split off BELOW publishSealCommitment and nowhere else, deliberately: gates/seal-absence's
// g-abs-a-commitment-published-under-a-name-nothing-reads anchors on the FIRST
// `path := commitmentPathFor(sealedPath)` after `func publishSealCommitment`, and crosses a write to that
// name against readSealCommitment's read of it. Keeping the write here keeps that mutant measuring the
// divergence it was written for, and keeps BOTH publishers on the mutated name when it applies.
func publishCommitmentPlaintext(sealedPath string, key *MissionKey, pt []byte) error {
	ct, err := Encrypt(key, pt)
	if err != nil {
		return fmt.Errorf("knowledge: seal commitment: %w", err)
	}
	path := commitmentPathFor(sealedPath)
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("knowledge: seal commitment: create temporary beside %s: %w", path, err)
	}
	tmpName := tmp.Name()
	// On EVERY path including the successful one, where the rename has already consumed the name: a
	// leftover temp is a second commitment artefact under a name nothing reads and nothing removes.
	defer func() { _ = os.Remove(tmpName) }()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("knowledge: seal commitment: chmod temporary for %s: %w", path, err)
	}
	if _, err := tmp.Write(ct); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("knowledge: seal commitment: write temporary for %s: %w", path, err)
	}
	// Sync before the rename publishes the name, for core/dekblob's reason one artefact over: reversed, a
	// power loss between them yields a NAMED commitment with no content, and a commitment that cannot be
	// opened is a box that will not boot.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("knowledge: seal commitment: sync temporary for %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("knowledge: seal commitment: close temporary for %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("knowledge: seal commitment: publish %s: %w", path, err)
	}
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// commitmentReading is what the artefact beside the sealed store turned out to say. `gen` is 0 when the
// commitment carries no generation — a bare sentinel published before 24SPILL-P27 — and is never 0 when
// present is true and the commitment is a current one.
//
// A STRUCT AND NOT (bool, int64): the two fields are read together and there is exactly one combination
// that is not a state (`present == false` with a non-zero gen), so making them one value is what stops a
// caller from testing the generation of a commitment that is not there. That combination is the whole of
// this finding's bypass — see generationVerdict's `commitment absent` row.
type commitmentReading struct {
	present bool
	gen     int64
}

// readSealCommitment reads the artefact beside the sealed store: is one there, and which generation does it
// say the mission's newest seal was?
//
// (present=false, nil) — POSITIVE EVIDENCE OF ABSENCE, and the only answer that permits a cold open. Every
// other outcome is a non-nil error, including "I could not tell", for core/dekblob's reason in the direction
// where being wrong destroys an audit trail: "I could not look" is not "there is nothing there".
//
// Absence is decided by os.Lstat and never by what reading through the entry yields (24PROV-P5,
// gates/provision-dek/CONTRACT.md §3 row 6). os.ReadFile follows a symlink and reports the TARGET's
// ENOENT, which is byte-for-byte the answer an empty directory gives — so a dangling symlink planted at
// the commitment path would read as "no mission was ever sealed here" and hand the whole finding straight
// back, one indirection along.
//
// IT RETURNS ITS REFUSALS WITHOUT A RECOVERY ROUTE, and that is not an omission. This function now has two
// callers in opposite states — one where the sealed store is ABSENT and one where it is PRESENT — and the
// act that clears the refusal is not the same in both. commitmentRecoveryRoute's own sentence opens "the
// sealed store at %q is ABSENT"; appending it on the present-store path would tell an operator to remove
// the artefact holding their mission, over a box whose mission is intact. Each caller appends its own.
func readSealCommitment(sealedPath string, key *MissionKey) (commitmentReading, error) {
	path := commitmentPathFor(sealedPath)

	if _, lerr := os.Lstat(path); lerr != nil {
		if !errors.Is(lerr, fs.ErrNotExist) {
			return commitmentReading{}, fmt.Errorf("knowledge: the mission commitment at %q could not be "+
				"examined (%v), so whether a mission was ever sealed at %q is UNKNOWN — and only positive "+
				"evidence that none was may open this path as a cold appliance (24SPILL-P24).", path, lerr,
				sealedPath)
		}
		// Both halves absent: no ciphertext, and no record that there ever was any. A genuinely new box.
		return commitmentReading{}, nil
	}

	// BOUNDED BEFORE IT IS ATTEMPTED (gates/bounded-read/CONTRACT.md §1, BR-3): this is a boot-path read of
	// a file at a directory the finding's own attacker is assumed to be able to write. A commitment is a
	// nonce plus a sealed sentinel — a couple of hundred bytes — and nothing about this read was ever
	// unbounded on purpose.
	ct, rerr := artefact.ReadWhole(path, artefact.ControlFileMax)
	if rerr != nil {
		return commitmentReading{}, fmt.Errorf("knowledge: there IS a mission commitment entry at %q and it "+
			"could not be read through (%v) — a permission, an I/O fault, or a link that resolves to nothing. "+
			"Refusing: an entry that demonstrably exists is never an absence, and reading it as one would open "+
			"%q as a cold appliance over a mission that may have been sealed here (24SPILL-P24).", path, rerr,
			sealedPath)
	}

	pt, derr := Decrypt(key, ct)
	if derr != nil {
		return commitmentReading{}, fmt.Errorf("knowledge: the mission commitment at %q does not open under "+
			"this mission's key (%v). It was either sealed under a different mission, or it was tampered with. "+
			"Either way it is not evidence that %q is a virgin path, and docs/00 §3's rule for a tampered "+
			"artefact is the same as for an absent one — refuse, never degrade to open (24SPILL-P24).", path,
			derr, sealedPath)
	}
	gen, cerr := decodeCommitment(pt)
	if cerr != nil {
		return commitmentReading{}, fmt.Errorf("knowledge: the mission commitment at %q: %v — refusing rather "+
			"than guessing what it is (24SPILL-P24, 24SPILL-P27).", path, cerr)
	}
	return commitmentReading{present: true, gen: gen}, nil
}

// missionWasSealedHere answers the question OpenSealedDB's absent-store arm has to answer before it may
// treat a missing sealed store as a first provision: HAS a mission ever been sealed at this path?
//
// It is readSealCommitment with the ABSENT-store recovery route attached, and it deliberately discards the
// generation: with no ciphertext at the path there is nothing for a generation to be compared against, and
// a mission that was sealed here is a refusal whichever generation it reached.
func missionWasSealedHere(sealedPath string, key *MissionKey) (bool, error) {
	r, err := readSealCommitment(sealedPath, key)
	if err != nil {
		return false, fmt.Errorf("%w\n%s", err, commitmentRecoveryRoute(sealedPath))
	}
	return r.present, nil
}

// commitmentRecoveryRoute is the sentence every refusal above ends with: the OPERATOR ACT that clears it.
//
// OPEN-FINDINGS 24SPILL-P26 (MED), gates/seal-absence G-ABS-e. THE DEFECT, measured by the prover (pass 96
// §2) with the real cmd/scd and one run dir: four objects planted at store.db.mission on a VIRGIN box — 96
// random bytes, a 0-byte file, a directory, a dangling symlink — each a SINGLE `create` by any writer of the
// run directory, and each ⇒ DID NOT SERVE (exit=1), PERMANENTLY. The differential is what made it a finding
// rather than an opinion: the same planted state against the pre-fix binary at 2804337b SERVED. So
// 24SPILL-P24's fix bought an adversary who can only ADD a name a permanent denial of first provision where
// they previously had nothing — and two ROUTINE OPERATOR ACTS land on the same branch: re-missioning a run
// directory, and key rotation, both of which leave a commitment that does not open under the new key.
//
// THE REFUSAL IS NOT THE DEFECT and this fix does not remove it. gates/seal-absence/CONTRACT.md §2 chose
// fail-closed deliberately and it is right: an artefact at this path that cannot be shown to be nothing may
// be evidence of a mission, and docs/00 §3's rule for a tampered artefact is the same as for an absent one.
// What was missing is §6's obligation applied to ALL of these returns rather than to one of them: the
// absent-store branch (absentStoreRefusal) ends "remove %q as well" and the prover verified that route works
// end to end; these three named the artefact that caused the refusal and no act at all.
// ⭐ A REFUSAL THAT NAMES A CAUSE AND NO ACT IS HOW A FAIL-CLOSED BECOMES A BRICK, and on a box docs/00 §5
// gives no terminal, that is one inference away from a hardware-service event.
//
// WHY THE ACT IS HONEST HERE, WHICH IS THE ONLY THING THAT MAKES IT WORTH PRINTING. Every caller of this
// function is OpenSealedDB's fs.ErrNotExist arm, so THE SEALED STORE IS ALREADY ABSENT: there is no mission
// at this path to reopen, nothing at this path can be recovered by leaving the entry alone, and the
// commitment carries one bit and no mission content (see commitmentSentinel). Removing it therefore destroys
// no recoverable thing — it forfeits the box's ability to say "a mission was once sealed here", which is
// precisely what an operator deliberately starting a new mission is asserting.
//
// WHAT IT DELIBERATELY DOES NOT DO IS REPLACE THE ARTEFACT SILENTLY. The prover left that open for the
// reviewer ("refuse-vs-report-and-replace is a real design question this pass does not answer"). Replacing
// would give an attacker who deletes the sealed store AND corrupts the commitment the cold boot 24SPILL-P24
// exists to refuse — a strictly weaker product — so the choice here is the conservative one, and the
// argument is in REPORT-24SPILL-P25-P26-builder.md rather than settled by a commit.
func commitmentRecoveryRoute(sealedPath string) string {
	return fmt.Sprintf("RECOVERY: the sealed store at %q is ABSENT, so there is no mission at this path to "+
		"reopen and nothing here is recovered by leaving the entry where it is. To start a NEW mission at "+
		"this path, remove %q — with neither artefact present the box provisions cleanly, which is what a "+
		"re-missioned run directory and a rotated mission key both need. If you did NOT expect this path to "+
		"be empty, take the box out of service instead: the sealed store is gone and this entry is the only "+
		"remaining evidence that a mission was ever sealed here. (docs/02 L5.6's recovery shell is where this "+
		"belongs; L5.6 is Track B and not built, so today it is an operator action at the box.)",
		sealedPath, commitmentPathFor(sealedPath))
}

// absentStoreRefusal is what OpenSealedDB returns when the sealed store is gone and the commitment says a
// mission was sealed at that path. It is a function so the one sentence an operator reads on the worst
// morning of a deployment is written once, next to the reasoning, and not inline in a switch arm.
//
// IT NAMES THE RECOVERY ROUTE. gates/seal-absence/CONTRACT.md §6 makes that an obligation on the REPORT,
// and a refusal that leaves the operator with a box that will not start and no sentence telling them what
// to do is how a fail-closed becomes a brick — main.go's own attestRecord comment settled the identical
// fork with "an operator whose box will not start cannot be told why it will not start". This refusal is
// on the boot path and therefore cannot avoid stopping the boot; what it CAN do is be legible when it does.
func absentStoreRefusal(sealedPath string) error {
	return fmt.Errorf("knowledge: sealed store %q is ABSENT, and the mission commitment at %q says a mission "+
		"WAS sealed at this path. REFUSING to open it as a cold appliance.\n"+
		"docs/00 §3: \"a tampered or ABSENT sealed store refuses, never degrades to open\", and \"the only "+
		"wipe is operator-initiated zeroize behind the confirm boundary — no automatic trigger\". Opening "+
		"here would migrate a fresh empty schema, mint a new genesis record anchor, and attest the result as "+
		"clean — so the box would report never-fired having fired, and no operator could tell \"this box never "+
		"ran\" from \"this box ran and someone removed the evidence\" (OPEN-FINDINGS 24SPILL-P24).\n"+
		"WHAT THIS MEANS: the sealed store was removed by something that was not this appliance. The mission's "+
		"corpus and its authenticated record are gone and this refusal does not recover them — nothing can; "+
		"what it recovers is the TRUTH that they existed.\n"+
		"RECOVERY: this is the state docs/02 L5.6's recovery shell exists for (Repair / Restart / Zeroize, "+
		"always alive, no terminal). L5.6 is Track B and not built, so today the route is an operator action "+
		"at the box: to start a NEW mission at this path, remove %q as well — the two artefacts are the "+
		"mission, and removing only one is what this refusal is reporting.",
		sealedPath, commitmentPathFor(sealedPath), commitmentPathFor(sealedPath))
}
