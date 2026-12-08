package knowledge

// THE RECORD READ IS A SEAM TOO — the custody 24SPILL-P32 takes at the two boots and 24SPILL-P33 takes at
// the corpus read, taken at the read the OPERATOR opens in the morning.
//
// OPEN-FINDINGS 24SPILL-P35 (MED), gated by gates/record-custody.
// ⭐ THE REMEDY WAS TABLE-AGNOSTIC AND ITS INVOCATION WAS CORPUS-SCOPED, SO THE RECORD WAS DEFENDED BY A
// CHECK NOTHING ON THE RECORD PATH CALLED.
//
// THE DEFECT, measured by the prover (pass 103 §2) and reproduced by the reviewer at HEAD on two axes
// before this unit was frozen, against a SealedStore opened once and NEVER CLOSED. removable()
// (corpus_inventory.go) admits an index over ANY table this appliance defines — the record's as well as
// the corpus's — so the comparison was never corpus-scoped. Its one invocation was. Store.Query was
// `SELECT seq, data FROM record … ORDER BY seq DESC LIMIT ?` with no custody check of any kind, exactly as
// Store.Retrieve had none before 24SPILL-P33. So:
//
//	the mission opens; every custody check this product has runs on this store and passes;
//	a separate OS process with no mission key, no DEK and no Go adds ONE covering index over record whose
//	  second column is a `replace(...)` over the row's own bytes, plus one hostile sqlite_stat1 row;
//	  ⇒ THE SAME LIVE HANDLE serves all three entries with the right ids, the right anchor, and a tier of
//	    T1 where T3 WAS APPENDED — and a body claiming a valve rating ten times what the mission recorded.
//
// ⭐ A T3 ANSWER ACQUIRES A T1 CLAIM ON THE OPERATOR'S OWN TRANSPARENCY SURFACE. docs/06's prover-brief §3
// tripwire — "provenance never launders; no tier promotion by any path" — probed for the first time in
// eleven passes, and it broke. And the two production callers are the two surfaces an operator opens to
// see what the box did overnight: /v1/transparency (cmd/scd/main.go:785) and /v1/worthalook
// (cmd/scd/worthalook.go:36). NEITHER TOUCHES THE CORPUS, which is why 24SPILL-P33's fix could not help
// them and why one Retrieve closing the window is a description of the defect and not a mitigation.
//
// ═══ THE CLASS, WRITTEN DOWN, BECAUSE THIS FAMILY HAS NOW TWICE FOUND ITS NEXT MEMBER ONE ROUND LATER ═══
//
// ⭐ A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS (docs/04; gates/record-custody/CONTRACT.md §3.1). The
// class is: EVERY READ THAT RESOLVES THROUGH SQLITE'S QUERY PLANNER ON THE LIVE HANDLE AND WHOSE RESULT
// REACHES AN OPERATOR OR AN ATTESTATION. An object nobody here declared can re-aim any of them, and the
// planner is free to choose it the moment it covers the columns. Its members, and where each stands:
//
//	Store.Retrieve      corpus, store.go — seamed at 24SPILL-P33 (takeCorpusInventoryCustodyAtRead)
//	Store.Query         record, store.go — seamed HERE. 24SPILL-P35.
//	Store.VerifyRecord  record_chain.go — the third. Its one caller is the boot (cmd/scd/main.go:187) and
//	                    OpenSealed has already taken the custody by then, so it is covered TODAY BY ITS
//	                    CALLER AND NOT BY ITSELF — measured, REPORT-24SPILL-P35-P36-P37-builder §3, not
//	                    reasoned. ⚠️ A SECOND CALLER MID-MISSION WOULD BE AN UNSEAMED MEMBER, and it is
//	                    the cheapest one to add by accident because it reads as a verification.
//	Store.Append        the WRITE path, not a read surface. Its chain read is covered on a different axis
//	                    (24SPILL-P25's data_version attestation) and re-aiming it is 24REC-P2's finding,
//	                    not this one.
//	CorpusIndexCustody  an in-memory memo of a finding already taken. No SQL, no planner, out of the class.
//
// ═══ THE SAME QUESTION, ASKED AT A FOURTH SEAM — DELIBERATELY NOT A SECOND COMPARISON ═══
//
// ⭐ ONE QUESTION, FOUR SEAMS. takeCorpusInventoryCustody is called here unchanged and corpus_inventory.go
// is not edited by this fix — not one byte, for corpus_live.go's own recorded reason: a second
// implementation of the same comparison is two things to keep in step, and the authority is still
// migrate() executed and read back. gates/record-custody/CONTRACT.md §3.2 makes that a requirement rather
// than a preference.
//
// ⚠️ AND THE SEAM STRING NAMES WHAT WAS ACTUALLY READ (24SPILL-P35 (P-e), CONTRACT §3.4). At HEAD an index
// over `record` removed at a Retrieve was published as found at "a corpus read on the LIVE mission" — true
// about the seam and misleading about what was attacked, on a sentence an operator reads on a bad morning.
// The seam constant is the READ; describeForeign already names the TABLE. Between them the operator gets
// both halves. ⚠️ A record-shaped object found at a CORPUS read still reads "a corpus read on the LIVE
// mission", and that is correct rather than a residue: it says where the appliance was standing when it
// looked, and the object's own rendering says what it stood over.
//
// ⚠️ WHAT THIS DOES NOT CLOSE, said here rather than discovered. The same window corpus_live.go names one
// table over: the check and the query are two statements on one pool, so an object that arrives BETWEEN
// them is served by that one read and removed by the next. It is a race of microseconds against an attacker
// who must run a process, where what it replaces was a standing invitation for the length of the mission.

import (
	"context"
	"fmt"
)

// recordSeamRead is the fourth seam. Where corpusIndexSeamRead says the appliance was answering a grounded
// question, this says it was rendering the operator's own account of what the box did — and the DIFFERENCE
// is the actionable half, because these two reads have disjoint production callers.
const recordSeamRead = "a record read on the LIVE mission"

// takeRecordCustodyAtRead is the record read's seam.
//
// ⚠️ IT IS DELIBERATELY NOT SPELLED takeCorpusInventoryCustodyAtRead. That call has exactly one site by
// construction and two of gates/corpus-live's accepted mutants assert the count (g-liv-a, g-liv-c); a
// second occurrence of that text would rot both of them into a re-authoring the reviewer has to pay for,
// for no property. The DELEGATION is shared, which is what §3.2 asks for; the CALL is this seam's own.
//
// ⚠️ THE WRAPPING CARRIES NOTHING THE ATTACKER WROTE, for corpus_live.go's reason (H-b71-4): the wrapped
// error names only a kind from sqlite's closed vocabulary and a table name this appliance itself declares,
// and this error reaches .run/scd.log through cmd/scd — durable storage OUTSIDE the seal.
func (s *Store) takeRecordCustodyAtRead(ctx context.Context) error {
	if err := s.takeCorpusInventoryCustody(ctx, recordSeamRead); err != nil {
		return fmt.Errorf("knowledge: this mission cannot render its own record out of a structure it is "+
			"standing on (24SPILL-P35): %w. The boot-time custody of this store PASSED — the object arrived "+
			"afterwards, while the box was serving, and what it re-aims is the account of what this appliance "+
			"did, which is the one surface an operator opens to find out", err)
	}
	return nil
}
