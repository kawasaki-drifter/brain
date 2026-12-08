package knowledge

// THE MISSION GENERATION — what makes "this is my sealed store" a claim the box can CHECK rather than one
// it reads off the only artefact an attacker had to replace.
//
// OPEN-FINDINGS 24SPILL-P27 (HIGH, tripwire-class), gated by gates/seal-generation. THE DEFECT, measured by
// the prover (pass 97 §1) against the real cmd/scd — no mission key, no DEK, no decryption, no SQL, ONE `cp`
// aside and ONE `cp` back:
//
//	GEN1   sealed 57473 B, commitment 96 B      -> gen1 SERVED at 127.0.0.1:57079
//	GEN2   rows=5 verifyErr=<nil>, sealed       (three more authenticated rows)
//	ATTACK store.db rolled back to the GEN1 ciphertext; the commitment LEFT as gen2 published it
//	BOOT   SERVED at 127.0.0.1:57094, log: mission provisioned — store SEALED at rest
//	       library level: rows=2 where 5 were written, verifyErr=<nil>
//
// ⭐ EVIDENCE THAT TRAVELS INSIDE THE ARTEFACT IT CERTIFIES CANNOT DETECT THE REPLACEMENT OF THAT ARTEFACT.
//
// 24SPILL-P25's record checkpoint is REAL and it is blind here by construction: it rides inside the sealed
// plaintext, so a rolled-back ciphertext presents a header that agrees PERFECTLY with its own database image
// — gen1 attests 2 and gen1 carries 2 — and checkSealedRecord passes and then ADOPTS gen1's mark. Internally
// consistent, externally blind. No mutant in the tree could have expressed it either: every statement in
// encodeSealEnvelope and checkSealedRecord is individually correct, and what is missing is a comparison
// against a value that did not exist.
//
// ═══ THE FIX, IN ONE SENTENCE ═══
//
// Every seal mints a GENERATION — a counter, from 1 — and writes it into BOTH artefacts the mission is made
// of: the sealed store's own header (seal_checkpoint.go) and the mission commitment beside it
// (seal_commitment.go). A reopen puts the two side by side. A store BEHIND its commitment is an artefact
// this mission produced at an earlier moment, standing where its newest one should be, and it refuses.
//
// ═══ WHY THE COMMITMENT IS THE CARRIER, ARGUED ON REPLACEMENT ═══
//
// gates/seal-generation/CONTRACT.md §6 obligation 1 asks for this argument on the axis the last two rounds
// did not use, so here it is on that axis and nowhere near deletion or bricking:
//
//   - THE COMMITMENT IS NOT REPLACED BY THE ACT THAT REPLACES THE STORE. Both of the finding's two
//     non-adversarial routes and the whole of its measured attack are PARTIAL: one `cp` of one file, a
//     backup that took the store and not its companion, a restore that put one file back. Every one of them
//     leaves the commitment where the newest seal published it, and every one of them now refuses.
//   - IT IS REWRITTEN AT EVERY SEAL ALREADY, so the generation costs no new artefact, no new name in the run
//     directory, and no new brick surface of the kind 24SPILL-P26 was (see publishSealCommitment).
//   - IT IS UNFORGEABLE WITHOUT THE MISSION KEY, so an attacker cannot mint a commitment at the generation
//     of the ciphertext they want to plant. Replaying an OLD one is all they have, and that is the coherent
//     case below.
//   - AND IT IS NOT ENOUGH ON ITS OWN, WHICH IS WHY THE STORE CARRIES THE SAME VALUE. A generation held only
//     beside the store would be defeated by deleting the companion; a generation held only inside the store
//     is the finding. It is the PAIR that is the evidence, and each half is what makes the other half's
//     absence detectable.
//
// ═══ WHAT THIS DOES NOT CLOSE, NAMED HERE RATHER THAN DISCOVERED ═══
//
// A COHERENT ROLLBACK OF BOTH ARTEFACTS TOGETHER IS UNDETECTABLE FROM INSIDE THE VOLUME AND MUST BE SERVED.
// If store.db and store.db.mission move back to the same earlier moment, they agree, and nothing in the run
// directory can order the two states — ordering them needs a monotonic source the volume does not contain
// (a Secure Enclave or TPM counter, or an off-box attestation). That is not a gap this fix left: it is what
// RESTORING A BACKUP IS, gates/seal-generation/CONTRACT.md §2 P2 requires it to work, and G-GEN-d fails the
// build if it does not. ⭐ THE CHEAPEST GREEN FOR THE ROLLBACK ARM IS "REFUSE ANYTHING I HAVE NOT SEEN
// BEFORE", AND IT BRICKS EVERY RESTORED APPLIANCE.
//
// So the line is drawn at INCOHERENCE, the cost is stated: after this fix a whole-directory `tar -x`, an
// APFS snapshot revert or a `zfs rollback` still silently returns the mission to an earlier record. What the
// attack now costs is TWO file copies made at the same moment instead of one — and neither of the two
// routine routes the finding names produces that. CONTRACT.md §5 records the residual as hardware-bound.

import "fmt"

// checkSealGeneration is the whole of 24SPILL-P27's decision, and it is TOTAL: every combination of what the
// sealed store says and what the commitment says has a row, because the states this function does not name
// are the states it would serve by falling through.
//
// storeGen is the generation the sealed store's own header carries, or 0 for a store sealed before this
// commit — a plaintext with no envelope at all, or a v1 envelope with no `gen`. Zero is never a legitimate
// seal's value (generations count from 1), so it is safe to read as "does not say".
//
//	store    commitment           verdict
//	----------------------------------------------------------------------------------------
//	gen ≥ 1  absent               REFUSE — the store itself testifies a commitment was published
//	gen ≥ 1  present, no gen      REFUSE — the commitment was rolled back past this commit
//	gen S    present, gen C, S<C  REFUSE — THE ROLLBACK (G-GEN-a, G-GEN-e)
//	gen S    present, gen C, S=C  serve  — the ordinary reopen, and a coherent restore (G-GEN-b/-c/-d)
//	gen S    present, gen C, S>C  serve  — the torn-seal signature; see below
//	no gen   present, gen C ≥ 1   REFUSE — a pre-fix ciphertext under a post-fix commitment (S=0 < C)
//	no gen   present, no gen      serve  — THE UPGRADE PATH: adopt 0, the next seal mints 1
//	no gen   absent               serve  — a box from before 24SPILL-P24; behaviour unchanged
//
// TWO OF THE THREE REFUSALS CARRY A WAY BACK, AND THE THIRD MUST NOT (OPEN-FINDINGS 24SPILL-P29,
// gates/seal-repair). The first two rows are an INCOMPLETE pair: the companion is gone, or it predates the
// generation entirely, and the store beside it is intact, valid and decryptable — so a route exists that
// keeps the mission, and `repairable` marks the refusal as having one (seal_repair.go). The third row,
// S < C, is an INCOHERENT pair: the companion opened under this mission's key and records a LATER
// generation, which makes it evidence rather than damage, and republishing over it would launder the very
// rollback this function exists to catch. It is deliberately left unmarked. ⭐ THE ARTEFACT THAT STILL
// OPENS IS EVIDENCE; ONLY THE ONE THAT CANNOT IS DAMAGE.
//
// WHY S > C SERVES, DECIDED BEFORE IT WAS WRITTEN RATHER THAN DISCOVERED BY A GREEN ARM. Seal writes the
// ciphertext and THEN publishes the commitment — 24SPILL-P24's ordering, chosen so a failed first seal never
// leaves a commitment standing over a store that does not exist. If the publish fails, the store is exactly
// one generation ahead of its commitment, and Seal says so in an error the operator is handed. Refusing on
// the next boot would convert a REPORTED soft failure into a brick, which is CONTRACT.md §2 P2's own
// failure. It also costs no record row: this finding's attacker can only replay ciphertexts the mission's
// own key already produced, and a ciphertext NEWER than the current commitment can only exist because this
// box sealed it. The next seal republishes the commitment at the store's generation and the pair converges.
//
// CONTRACT.md §5 calls forward replacement "stated, not gated" and observes that a fix which ORDERS the two
// artefacts closes both directions. THIS ONE DELIBERATELY DOES NOT CLOSE THE FORWARD DIRECTION, for the
// reason above, and that is in the REPORT rather than left for a later pass to find.
func checkSealGeneration(sealedPath string, storeGen int64, c commitmentReading) error {
	switch {
	case !c.present:
		if storeGen == 0 {
			return nil
		}
		return repairable(generationRefusal(sealedPath, storeGen, "the mission commitment beside it is GONE",
			fmt.Sprintf("this sealed store was written by generation %d of this mission, and every seal "+
				"publishes the commitment beside it, so an artefact recording generation %d or later stood at "+
				"that path when this store was written. It is not there now.", storeGen, storeGen)),
			sealedPath, storeGen)
	case c.gen == 0:
		if storeGen == 0 {
			return nil
		}
		return repairable(generationRefusal(sealedPath, storeGen, "the mission commitment beside it is an OLDER one",
			fmt.Sprintf("this sealed store was written by generation %d of this mission, and the commitment "+
				"beside it records no generation at all — which only a build of this appliance from before "+
				"OPEN-FINDINGS 24SPILL-P27 ever published. The two artefacts were written by different builds "+
				"of this product, so they are not two halves of one mission-moment.", storeGen)),
			sealedPath, storeGen)
	case storeGen < c.gen:
		return generationRefusal(sealedPath, storeGen, "it is an OLDER GENERATION of this same mission",
			fmt.Sprintf("the commitment beside it records that generation %d of this mission was sealed at "+
				"this path, and the store standing there is generation %d. It is valid, it is authentic and "+
				"this mission's own key produced it — at an earlier moment. Everything the mission recorded "+
				"between generation %d and generation %d is not in it.", c.gen, storeGen, storeGen, c.gen))
	default:
		return nil
	}
}

// generationRefusal is the one sentence an operator reads on the worst morning of a deployment, written once
// next to the reasoning — absentStoreRefusal's and recordLossRefusal's rule, and for their reason.
//
// IT NAMES THE OPERATOR ACT (gates/seal-generation/CONTRACT.md §6 obligation 2, which is 24SPILL-P26's
// correction applied before it has to be measured a third time).
// ⭐ A REFUSAL THAT NAMES A CAUSE AND NO ACT IS HOW A FAIL-CLOSED BECOMES A BRICK.
//
// AND THE ACT IT NAMES FIRST IS THE ONE THAT KEEPS THE MISSION. This is the difference between here and
// commitmentRecoveryRoute: there, the sealed store was already gone and removing the leftover companion
// destroyed nothing recoverable. Here THE MISSION IS INTACT AND PRESENT, so an act that removed the store
// would destroy the very thing this refusal exists to protect. The recovery is to put the companion back
// from the same moment the store came from — which is what a restore that had taken both files would have
// done in the first place, and which is exactly the operator error the incoherent state usually is.
func generationRefusal(sealedPath string, storeGen int64, headline, why string) error {
	return fmt.Errorf("knowledge: sealed store %q REFUSES to open: %s.\n"+
		"%s\n"+
		"WHAT THIS MEANS: the two artefacts this mission is made of — the sealed store and the commitment "+
		"beside it at %q — disagree about which moment of this mission is on this volume. Reaching this state "+
		"needs no mission key, no DEK, no decryption and no SQL: read access to this directory at one moment "+
		"and write access at a later one is enough, and so is a backup or restore that moved one of the two "+
		"files without the other. Opening here would serve an earlier generation of this box as though it "+
		"were the whole trail, and no operator could tell that from a mission that simply recorded less "+
		"(OPEN-FINDINGS 24SPILL-P27).\n"+
		"%s",
		sealedPath, headline, why, commitmentPathFor(sealedPath), generationRecoveryRoute(sealedPath))
}

// generationRecoveryRoute is the act. Three sentences, in the order an operator should try them, and the
// destructive one is last and conditioned — a refusal whose first suggestion destroys the mission is not a
// recovery route, it is the brick wearing one's clothes.
//
// THE FIRST ACT IS NON-DESTRUCTIVE AND IT IS USUALLY THE RIGHT ONE. An incoherent pair is what a partial
// restore produces, so the operator very often still HAS the other half — in the backup they restored from,
// or in the snapshot they rolled back. Putting both files back from the SAME moment is a state this box
// serves (gates/seal-generation/CONTRACT.md §2 P2), and it is the only route that keeps the record.
func generationRecoveryRoute(sealedPath string) string {
	return fmt.Sprintf("RECOVERY: this is the state docs/02 L5.6's recovery shell exists for (Repair / "+
		"Restart / Zeroize, always alive, no terminal). L5.6 is Track B and not built, so today it is an "+
		"operator action at the box, and there are two.\n"+
		"IF YOU RESTORED THIS BOX FROM A BACKUP OR A SNAPSHOT, you restored half of it: put %q back from the "+
		"SAME backup the store at %q came from. The two files are one mission and this appliance serves them "+
		"whenever they agree, however old they both are — a coherent restore to an earlier moment is "+
		"supported and boots.\n"+
		"IF YOU ARE DELIBERATELY STARTING A NEW MISSION AT THIS PATH, and only then, remove %q and remove %q "+
		"— with neither artefact present the box provisions cleanly. THIS DESTROYS THE MISSION AT THIS PATH, "+
		"including its authenticated record; it is not a repair and it is not reversible.\n"+
		"IF NEITHER OF THOSE IS TRUE, take the box out of service: something that was not this appliance "+
		"wrote to this directory, and the sealed store standing here is not the one this box last sealed.",
		commitmentPathFor(sealedPath), sealedPath, sealedPath, commitmentPathFor(sealedPath))
}
