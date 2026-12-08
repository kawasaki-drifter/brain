package knowledge

// THE READ SEAM — the custody `24SPILL-P32` takes at the two boots, taken again where the question is
// actually answered.
//
// OPEN-FINDINGS 24SPILL-P33 (HIGH), gated by gates/corpus-live.
// ⭐ A CHECK AT THE SEAM IS A CLAIM ABOUT THE SEAM, NOT ABOUT THE MISSION.
//
// THE DEFECT, measured by the prover (pass 102 §1, probe P-LIVE-1) and reproduced by G-LIV-a/-b/-c against a
// SealedStore opened once and NEVER CLOSED. corpus_inventory.go's custody was correct at every line and was
// called from exactly two places, seal_corpus.go's checkSealedMission and sealed_open.go's ReopenCorpus —
// both BOOTS. Store.Retrieve had no custody check of any kind. So:
//
//	the mission opens; every custody check this product has runs on this store and passes;
//	a separate OS process with no mission key, no DEK and no Go adds ONE covering index over corpus_chunk
//	  (plus, for the lexical arm, one hostile sqlite_stat1 row);
//	  ⇒ THE SAME LIVE HANDLE serves a genuine chunk id, under a genuine provenance, carrying text that is in
//	    no document this box has ever held — seconds after it served the truth for the same query.
//
// docs/00 §1 is why the window is the whole of the mission and not a corner case: the box is provisioned
// while briefly online and then RUNS DARK. An unattended appliance does not reboot between the plant and the
// next question, and nothing about the act needs it to.
//
// ═══ WHY THE PREVIOUS FIX COULD NOT REACH IT, AND IT IS NOT THAT IT WAS WEAK ═══
//
// gates/corpus-inventory/CONTRACT.md §2 P1 froze the property as "after a normal seal and a normal reopen…".
// The fix satisfied that sentence exactly. The missing thing was a CALL SITE, and a call that was never
// written cannot be deleted or inverted — which is why no mutant of that unit could express this and why the
// eighth consecutive finding in this family arrived by a prover's probe rather than by the exam.
//
// ═══ THE FIX IS THE SAME QUESTION, ASKED AT A THIRD SEAM — DELIBERATELY NOT A SECOND IMPLEMENTATION ═══
//
// ⭐ ONE QUESTION, THREE SEAMS. takeCorpusInventoryCustody is called here unchanged: the authority is still
// migrate() executed and read back, the class of removable objects is still "what can re-aim the citing
// path", the operator's sentence is still composed by the same function, and there is nothing to keep in
// step. A read-seam copy of the comparison would be a second thing free to drift from the schema it
// certifies, which is the exact argument corpus_inventory.go makes for its own authority. corpus_inventory.go
// is not edited by this fix — not one byte.
//
// ⚠️ AND THE CHEAP GATE THE FINDING NAMED IS DELIBERATELY NOT TAKEN, WITH THE MEASUREMENT RATHER THAN A
// PREFERENCE (gates/corpus-live/CONTRACT.md §3.7, REPORT-24SPILL-P33-builder §3):
//
//   - `PRAGMA schema_version` — the schema cookie — is 1.6 µs against the comparison's 22.6 µs, and it is
//     SETTABLE under `PRAGMA writable_schema=ON`, which is the same statement this attacker already runs.
//     A check whose trigger is a value in the file the attacker is writing is a check the attacker disarms.
//     gates/corpus-live/CONTRACT.md §6.6 owes that shape AS A MUTANT; a fix that IS the mutant makes the
//     mutant vacuous, which is the one outcome a builder can inflict on the exam from here.
//   - `PRAGMA data_version` is 1.7 µs and is NOT attacker-writable (it is a per-connection counter held in
//     memory, bumped when another connection commits). But sqlite documents it as UNPREDICTABLE ACROSS
//     CONNECTIONS, and Retrieve reads through a database/sql pool: a skip keyed on it would be a skip whose
//     soundness rests on two connections happening to agree. Measured, considered, rejected.
//
// So the comparison runs in full on every answer. It is O(schema) — sixteen rows against a map — and NOT
// O(corpus): the measured steady-state cost is one sqlite_schema scan per Retrieve, ~22.6 µs on this host,
// against a 59 µs bare Retrieve and the exam's 207 µs per citing-path answer. That is a real change in the
// SHAPE of the cost (b73 paid it once per seam; this pays it per answer) and it is stated rather than
// buried — gates/corpus-live/CONTRACT.md §6.2 asks for the number out loud, and REPORT §2 carries it with
// the before-and-after the gate itself prints on every run.
//
// ═══ REFUSE OR NEUTRALISE, AND THE ANSWER IS THE SAME ONE THE SEAMS GIVE ═══
//
// A foreign object that can re-aim the citing path is REMOVED, the removal is VERIFIED, and the operator is
// told; an object that cannot is reported and left standing (ingestion/corpus.py really does ship
// corpus_embedding, and docs/00 §3's "an unattended appliance that can destroy its own data on a misread
// signal is a worse failure than capture" is why that asymmetry exists). A removal that will not take is a
// REFUSAL — the read fails, naming the object's kind and the table it stands over, which is
// gates/corpus-live/CONTRACT.md §2 P1's first outcome. Silence is the one outcome that is not in contract,
// and it is the one this file exists to delete.
//
// ⚠️ WHAT THIS DOES NOT CLOSE, SAID HERE RATHER THAN DISCOVERED (REPORT §6.4). The check and the query are
// two statements on one pool. An object that arrives BETWEEN them is served by that one read and removed by
// the next. The window is microseconds against an attacker who must run a process; it is a race, where what
// this file replaces was a standing invitation for the length of the mission.

import (
	"context"
	"fmt"
)

// corpusIndexSeamRead is the third seam, and it is the only one that is not a boot. It reads as a sentence
// in the operator's line (see CorpusIndexFinding.Operator), where the other two say "the boot-time open of a
// SEALED mission" and "the promotion of an ingested corpus" — and the DIFFERENCE is the actionable half. An
// object found at a boot arrived in an artefact or between two missions; an object found HERE arrived while
// the box was answering questions, which means someone had write access to the mission's scratch WHILE IT
// WAS UP.
const corpusIndexSeamRead = "a corpus read on the LIVE mission"

// takeCorpusInventoryCustodyAtRead is the read seam.
//
// IT DELEGATES, AND THE DELEGATION IS THE DESIGN. See the file comment: the question a boot asks about the
// set of objects a store declares is the same question an answer has to ask, and the only thing that differs
// is what a failure MEANS to whoever reads it.
//
// ⚠️ THE WRAPPING IS THE WHOLE OF THIS FUNCTION'S BEHAVIOUR, AND IT CARRIES NOTHING THE ATTACKER WROTE. The
// wrapped error already names only a KIND from sqlite's closed vocabulary and a table name this appliance
// itself declares (corpus_inventory.go's removeForeignObject and its describeForeign); this adds
// product-fixed prose. The foreign object's own name and DDL are strings whoever did this chose, and this
// error reaches .run/scd.log through cmd/scd — durable storage OUTSIDE the seal (H-b71-4, 24SPILL-P1).
func (s *Store) takeCorpusInventoryCustodyAtRead(ctx context.Context) error {
	if err := s.takeCorpusInventoryCustody(ctx, corpusIndexSeamRead); err != nil {
		return fmt.Errorf("knowledge: this mission cannot answer out of the structure it is standing on "+
			"(24SPILL-P33): %w. The boot-time custody of this store PASSED — the object arrived afterwards, "+
			"while the box was serving, which is a writer on the mission's scratch and not a bad artefact", err)
	}
	return nil
}
