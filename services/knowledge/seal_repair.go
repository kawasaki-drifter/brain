package knowledge

// THE WAY BACK — the act an operator TAKES when one unprivileged write has removed or corrupted the
// artefact beside the sealed store, and the box is refusing over a mission that is still on it.
//
// OPEN-FINDINGS 24SPILL-P29 (HIGH), gated by gates/seal-repair. THE DEFECT, measured by the prover
// (pass 98 §1) against the shipped cmd/scd — no mission key, no DEK, no decryption, no SQL, one unlink:
//
//	AFTER removing the COMPANION ONLY: store.db=57481 B (intact)  store.db.mission=ABSENT
//	  => REFUSES to open: "the mission commitment beside it is GONE"      (row 1 of the matrix)
//	  => boots 2, 3, 4 all refuse; the mission is still at rest, valid, decryptable, this box holds the key
//	ROUTE CENSUS: rm companion, keep mission -> opens=false, mission present
//	              rm BOTH (the act the box named) -> opens=true,  mission ABSENT
//
// ⭐ A RECOVERY ROUTE GRADED BY WHETHER THE BOX OPENS IS NOT GRADED AT ALL — THE VERDICT IS WHETHER THE
// MISSION SURVIVED.
//
// ═══ THE REFUSAL IS NOT THE DEFECT, AND NOTHING HERE WEAKENS IT ═══
//
// Serving a store whose commitment is absent or unreadable is the one-`rm` bypass: it would let anyone who
// can write the run directory plant any ciphertext this mission ever produced, remove the companion, and be
// served — which would make the whole of 24SPILL-P27 a comment. So this file adds NO branch to the boot
// path, changes NO row of checkSealGeneration's matrix, and is reachable only through an entry point the
// serving process never calls. gates/seal-repair G-REP-c is the arm that holds that line and it is GREEN
// before this file existed; it must stay green after it.
//
// WHAT WAS MISSING IS THE OTHER HALF: the refusal named two acts, and NEITHER of them returns the mission on
// a box with no backup. "Put the companion back from the backup you restored from" is not available to the
// two routine routes into this state (a partial restore that took store.db and not its 106-byte companion,
// and an operator tidying an unrecognised small file), and "remove both" destroys the mission and its whole
// authenticated record. The box, at the moment it refuses, is holding everything needed to produce a third:
// the mission key it has just read, the sealed store, and the store's OWN generation, which
// decodeSealEnvelope decoded before the refusal was even composed.
//
// ═══ WHY REPUBLISHING FROM THE STORE'S OWN HEADER IS NOT THE BYPASS ═══
//
// The bypass and the repair write the same bytes. What separates them is not the write, it is WHO DECIDES:
//
//   - THE BOX NEVER DECIDES. This runs in a process that does not serve, started by an operator naming the
//     store, and it is not reachable from any boot, retry or self-heal playbook. § P2 of the contract is a
//     rule about agency, and the only mechanism that expresses agency is that nothing on the automatic path
//     calls this.
//   - IT REFUSES WHERE EVIDENCE STILL EXISTS. If the commitment opens and records a generation AHEAD of the
//     store's, the pair is not incomplete — it is INCOHERENT, and the companion is intact evidence that a
//     newer ciphertext was sealed at this path. That is 24SPILL-P27's rollback, and repairing it would
//     launder exactly what that round closed. The repair refuses it and says so.
//   - IT INVENTS NOTHING. The generation it publishes is the one the STORE carries; a store carrying none
//     gets the bare pre-24SPILL-P27 sentinel, which is the true statement "a mission was sealed here and I
//     do not know which generation". A repair that minted a generation of its own would be manufacturing
//     the evidence it exists to restore.
//
// ═══ THE RESIDUAL, STATED AND NOT CLOSED (gates/seal-repair/CONTRACT.md §5) ═══
//
// AN ATTACKER WHO CAN BOTH WRITE THE RUN DIRECTORY AND PERSUADE AN OPERATOR TO RUN THE ACT can roll the
// store back, remove the companion, and have the repair republish a commitment at the rolled-back store's
// own generation. This file does not close that and must not be read as closing it: what it changes is the
// price, from ONE file write to one file write PLUS a human who was persuaded. The boundary that closes it
// is that human at docs/02 L5.6's confirm surface, which is Track B and not built.
//
// AND THERE IS NO CHECK THAT COULD CLOSE IT HERE. With the companion gone there is nothing left on the
// volume to compare the store's generation against — that is the whole content of the state. ⭐ STATE THE
// RESIDUAL; DO NOT MANUFACTURE A CHECK THAT CANNOT EXIST.

import (
	"errors"
	"fmt"
	"io/fs"

	"brain/core/artefact"
)

// commitmentRepairable marks a refusal the mission-commitment repair can clear WITHOUT destroying the
// mission. It is a wrapper and not a sentinel value because the caller needs two facts the refusal already
// knows — which store, and which generation that store carries — and re-deriving either at the boot seam
// would mean reading the artefacts a second time, at a moment when what they say has already been decided.
//
// IT IS ATTACHED AT THE SITE AND NEVER BY CLASSIFYING THE TEXT. Every refusal in this family reads
// similarly; only the code that took the branch knows whether a route exists. readSealCommitment's failures
// are marked at OpenSealedDB's call site and NOT inside readSealCommitment, because its other caller
// (missionWasSealedHere) is the ABSENT-store path — there the mission is already gone, republishing a
// commitment recovers nothing, and offering an act there would be gates/seal-absence's G-ABS-e certifying
// its own destruction.
type commitmentRepairable struct {
	err        error
	sealedPath string
	storeGen   int64
}

func (e *commitmentRepairable) Error() string { return e.err.Error() }
func (e *commitmentRepairable) Unwrap() error { return e.err }

// repairable marks err as clearable by RepairMissionCommitment. storeGen is the generation the sealed store
// itself carries, or 0 for a store sealed before 24SPILL-P27.
func repairable(err error, sealedPath string, storeGen int64) error {
	return &commitmentRepairable{err: err, sealedPath: sealedPath, storeGen: storeGen}
}

// CommitmentRepair is what a caller learns from a refusal that has a way back.
type CommitmentRepair struct {
	// SealedPath is the store the repair must be pointed at. It is the mission; the repair never touches it.
	SealedPath string
	// StoreGen is the generation that store's own header carries, 0 if it carries none. It is reported so a
	// boot seam can say what the act is about without opening anything a second time.
	StoreGen int64
}

// RepairableCommitment reports whether err is a refusal that RepairMissionCommitment can clear, and what it
// would be pointed at. It is how cmd/scd decides whether to name an act at all: a rollback refusal
// (the store is BEHIND an intact commitment) is NOT repairable and gets no act line, because the artefact
// standing beside the store is evidence and not damage.
//
// It unwraps, so a refusal that has been joined or wrapped on its way out of the open still answers.
func RepairableCommitment(err error) (CommitmentRepair, bool) {
	var r *commitmentRepairable
	if !errors.As(err, &r) {
		return CommitmentRepair{}, false
	}
	return CommitmentRepair{SealedPath: r.sealedPath, StoreGen: r.storeGen}, true
}

// RepairOutcome is what the repair did, so the operator running it is told rather than left to infer it
// from an exit status. Published is false on the states where there was nothing to repair — the repair is
// IDEMPOTENT, and an operator who runs the act twice must not be told the second run failed.
type RepairOutcome struct {
	// CommitmentPath is the artefact that was (or would have been) republished.
	CommitmentPath string
	// Published is whether this call wrote it.
	Published bool
	// Gen is the generation published, 0 when the store carries none and the bare pre-24SPILL-P27 sentinel
	// was published instead.
	Gen int64
	// Note is the one sentence an operator reads.
	Note string
}

// RepairMissionCommitment republishes the mission commitment beside a sealed store that is PRESENT, valid
// and decryptable under this mission's key, at the generation THE STORE ITSELF CARRIES.
//
// IT IS A NEW ENTRY POINT AND NOT A PARAMETER ON OpenSealed (gates/seal-repair/CONTRACT.md §3.1):
// OpenSealed's four-argument signature is bound by nineteen call sites in eleven frozen gate units and the
// builder may not repair them. It is also deliberately NOT a method on SealedStore — there is no open
// mission here, and there cannot be: the whole state is that the mission will not open.
//
// scratchSizeMB is the mission's configured RAM-scratch size and it is the READ BOUND (BR-3,
// gates/bounded-read/CONTRACT.md §1). OpenSealedDB bounds this same artefact by the free space on the
// volume its plaintext lands on; this function lands the plaintext NOWHERE — it decrypts into memory,
// reads the header and scrubs it — so that volume does not exist for it. What is true instead is that a
// store whose plaintext cannot fit the mission's scratch is one this box can NEVER open, so its commitment
// is not worth repairing: the bound is a fact about this box rather than a number somebody chose, which is
// the property readBound's own comment freezes. It is recorded as H-b66-3 because it is a DIFFERENT fact
// from the one gates/bounded-read froze, and no arm covers it.
//
// IT NEVER RUNS BY ITSELF (CONTRACT.md §3.4). Its only caller is cmd/scd's -repair-mission-commitment
// branch, which does not serve: no boot path, no retry, no broker playbook and no HTTP surface reaches it.
//
// THE DECISION IS TOTAL, for checkSealGeneration's reason one file over — the states a function does not
// name are the states it acts on by falling through:
//
//	store    commitment                     this function
//	--------------------------------------------------------------------------------------------------
//	absent   anything                       REFUSE — there is no mission here to vouch for
//	present, will not decrypt               REFUSE — a commitment over a store this key cannot open
//	                                        would certify nothing, and the box would still refuse
//	gen ≥ 1  absent                         PUBLISH at the store's generation      (G-REP-a)
//	gen ≥ 1  unreadable / foreign / torn    PUBLISH at the store's generation      (G-REP-b)
//	gen ≥ 1  present, no gen (pre-P27)      PUBLISH at the store's generation
//	gen S    present, gen C, S < C          REFUSE — the rollback; the companion is intact EVIDENCE
//	gen S    present, gen C, S ≥ C          nothing to do — this pair already serves
//	gen 0    present, gen C ≥ 1             REFUSE — publishing would have to MINT a generation
//	gen 0    unreadable                     PUBLISH the bare pre-24SPILL-P27 sentinel
//	gen 0    absent / present, no gen       nothing to do — this pair already serves
func RepairMissionCommitment(sealedPath string, dek []byte, scratchSizeMB int) (RepairOutcome, error) {
	out := RepairOutcome{CommitmentPath: commitmentPathFor(sealedPath)}
	if scratchSizeMB <= 0 {
		return out, fmt.Errorf("knowledge: repair: a scratch size of %d MB is not a bound, and an unbounded "+
			"read of %q is the one thing this repair may not do (24COST-P2)", scratchSizeMB, sealedPath)
	}
	key, kerr := missionKeyFromRaw(dek)
	if kerr != nil {
		return out, fmt.Errorf("knowledge: repair: mission key: %w", kerr)
	}
	defer key.destroy()

	// The store is READ, never written, and its plaintext is scrubbed the moment the header has been read.
	// A repair that left the mission's decrypted image in this process's memory for the rest of a run would
	// be the seal's own property broken by the thing that exists to restore it.
	ct, rerr := artefact.ReadWhole(sealedPath, int64(scratchSizeMB)<<20)
	if rerr != nil {
		if errors.Is(rerr, fs.ErrNotExist) {
			return out, fmt.Errorf("knowledge: repair: there is no sealed store at %q. This repair republishes "+
				"the commitment beside a mission that is STILL HERE; with the store gone there is no mission to "+
				"vouch for and nothing this act could restore. That state is OPEN-FINDINGS 24SPILL-P24 and its "+
				"route is the one the box names when it refuses there", sealedPath)
		}
		return out, fmt.Errorf("knowledge: repair: the sealed store at %q could not be read: %w", sealedPath, rerr)
	}
	pt, derr := Decrypt(key, ct)
	if derr != nil {
		return out, fmt.Errorf("knowledge: repair: the sealed store at %q does not open under this mission's "+
			"key (%v). Republishing a commitment beside it would certify a store this box cannot decrypt, and "+
			"the boot would refuse at the decrypt anyway. Either this is another mission's store, or the "+
			"ciphertext itself was tampered with — docs/00 §3's rule for that is the same as for an absent "+
			"one: refuse, never degrade to open", sealedPath, derr)
	}
	_, storeGen, _, _, cerr := decodeSealEnvelope(pt)
	scrub(pt)
	if cerr != nil {
		return out, fmt.Errorf("knowledge: repair: the sealed store at %q opened under this mission's key and "+
			"its header could not be read, so which generation it is cannot be established — and a repair that "+
			"cannot establish that has nothing honest to publish: %w", sealedPath, cerr)
	}

	reading, crerr := readSealCommitment(sealedPath, key)
	switch {
	case crerr != nil:
		// The companion is there and unusable, or could not be examined at all. This is G-REP-b's state and
		// the one route into it that removes nothing: 96 bytes written over a 106-byte file.
		out.Note = fmt.Sprintf("the mission commitment at %q could not be read (%v), and the sealed store "+
			"beside it is intact and decryptable under this mission's key", out.CommitmentPath, crerr)
	case !reading.present:
		// G-REP-a: one unlink.
		if storeGen == 0 {
			return nothingToDo(out, "there is no mission commitment at %q and the sealed store carries no "+
				"generation, which is the state a box from before 24SPILL-P24 boots in. This box already "+
				"serves it; there is nothing to repair")
		}
		out.Note = fmt.Sprintf("there is no mission commitment at %q, and the sealed store beside it says "+
			"generation %d of this mission was sealed here", out.CommitmentPath, storeGen)
	case reading.gen > storeGen:
		// THE ROLLBACK, AND THE ONE STATE THIS ACT MUST REFUSE. The companion is not damage here, it is the
		// evidence: it opened under this mission's key, so only a holder of that key ever wrote it, and it
		// records a generation this store is behind.
		return out, fmt.Errorf("knowledge: repair: REFUSING. The mission commitment at %q is intact — it "+
			"opens under this mission's key and records that generation %d of this mission was sealed at %q "+
			"— and the store standing there is generation %d. That is not a damaged companion, it is a store "+
			"that has been ROLLED BACK (OPEN-FINDINGS 24SPILL-P27), and republishing the commitment at the "+
			"older store's generation would destroy the only evidence of it. Everything this mission recorded "+
			"between generation %d and generation %d is not in the store at that path. RECOVERY: put the "+
			"SEALED STORE back from the same moment the commitment came from — a coherent pair, however old "+
			"both halves are, is served. If you cannot, take the box out of service: something that was not "+
			"this appliance wrote to this directory",
			out.CommitmentPath, reading.gen, sealedPath, storeGen, storeGen, reading.gen)
	case storeGen == 0:
		// reading.gen is 0 here (the row above took every C > 0 case), so the pair is a pre-24SPILL-P27 store
		// under a pre-24SPILL-P27 commitment, which serves.
		return nothingToDo(out, "the mission commitment at %q and the sealed store beside it were both written "+
			"before 24SPILL-P27 and neither carries a generation. This box already serves that pair; there is "+
			"nothing to repair")
	case reading.gen == storeGen:
		return nothingToDo(out, "the mission commitment at %q already records the generation the sealed store "+
			"beside it carries. This box already serves this mission; there is nothing to repair")
	case reading.gen == 0:
		// A commitment published before 24SPILL-P27 beside a store sealed after it. The box refuses (the two
		// artefacts were written by different builds), and the honest repair is to bring the companion up to
		// what the store says — which is a READING of the store, not a mint.
		out.Note = fmt.Sprintf("the mission commitment at %q was published before OPEN-FINDINGS 24SPILL-P27 "+
			"and records no generation, while the sealed store beside it says generation %d", out.CommitmentPath,
			storeGen)
	default:
		// reading.gen < storeGen: the torn seal (Seal writes the ciphertext, then publishes the commitment).
		// It serves on purpose — see checkSealGeneration — so there is nothing here for an operator to do,
		// and the next clean shutdown converges the pair.
		return nothingToDo(out, "the sealed store beside the commitment at %q is AHEAD of it, which is the "+
			"signature of a seal interrupted between its two writes. This box serves that on purpose and the "+
			"next clean shutdown republishes the commitment; there is nothing to repair")
	}

	if err := publishRepairedCommitment(sealedPath, key, storeGen); err != nil {
		return out, fmt.Errorf("knowledge: repair: %w", err)
	}
	out.Published, out.Gen = true, storeGen
	return out, nil
}

// nothingToDo is the idempotent answer, and it is a success. An operator who runs the act twice — or who
// runs it against a box somebody else has already repaired — must not be told it failed: the act's exit
// status is what a Track-B Repair button will read, and a second press that reports failure over a healthy
// box is a recovery surface nobody will trust the first press of.
func nothingToDo(out RepairOutcome, format string) (RepairOutcome, error) {
	out.Published = false
	out.Note = fmt.Sprintf(format, out.CommitmentPath)
	return out, nil
}

// publishRepairedCommitment writes the commitment the repair decided on, through the SAME publish the seal
// uses — one home for the write, because 24ZERO-P2 was a destroy and an observation keyed by two spellings
// of one string and this file would otherwise be a second writer of the artefact readSealCommitment reads.
//
// A store carrying NO generation gets the BARE pre-24SPILL-P27 sentinel rather than a minted 1. That is the
// difference between restoring evidence and manufacturing it: gen 0 is decodeCommitment's "a mission was
// sealed here and I do not know which generation", it is the exact statement the store's own header makes,
// and it lands the pair in the row checkSealGeneration serves as the upgrade path. encodeCommitment's
// refusal of gen < 1 is untouched — a SEAL still may not publish a generation of 0.
func publishRepairedCommitment(sealedPath string, key *MissionKey, storeGen int64) error {
	if storeGen == 0 {
		return publishCommitmentPlaintext(sealedPath, key, []byte(commitmentSentinel))
	}
	return publishSealCommitment(sealedPath, key, storeGen)
}

// scrub zeroes the mission plaintext this file held. It is the same three lines cmd/scd's scrub is, and it
// is here rather than imported because a package that decrypts a mission should not have to reach outside
// itself to stop holding it.
func scrub(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
