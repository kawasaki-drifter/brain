package knowledge

// THE WAY BACK FROM A RECORD ANCHOR THIS APPLIANCE CANNOT READ — the act half of OPEN-FINDINGS 24REC-P15
// (gates/record-fault-performable-act).
//
// THE STATE IT EXISTS FOR. 24REC-P11's third state: one UPDATE — no DDL, no key, no adversary, and reachable
// by a partial write or bit rot with no actor at all — makes `record_anchor.count` a cell the reader cannot
// scan. VerifyRecord then says THE RECORD COULD NOT BE READ, SO IT CANNOT BE ATTESTED, cmd/scd refuses the two
// record-serving surfaces and the three verbs, and both channels tell the operator to RESTORE THE RECORD and
// then RESTART. Until this file the first of those two acts had no means: docs/00 §5 is "no terminal, ever",
// no route writes the anchor, no flag reaches it, and there is no backup facility anywhere in the product.
//
// ⭐⭐ AND THE VALUE THE OPERATOR CANNOT REMEMBER DOES NOT NEED REMEMBERING. The count is REDUNDANT WITH THE
// RECORD: verifyRecord already re-derives it by walking the chain, and the walk COMPLETES inside the third
// state (the anchor read is what fails, and it happens after). The surviving half of the anchor —
// (tail_hash, mac), which the same damage did not touch — then AUTHENTICATES the derived value. So this act
// invents nothing and remembers nothing: it recovers a number from the record and asks the anchor whether
// that is the number it signed for.
//
// ⭐⭐ THE SAFETY PROPERTY IS THE REFUSAL, AND IT IS NOT THE SAME PROPERTY AS THE REPAIR. There is a second
// candidate repair that is INDISTINGUISHABLE FROM THIS ONE on the state the act exists for: re-derive the
// count AND the tail and re-sign the anchor over them, which is updateAnchorTx's own shape — the code a
// repair author would copy from the product itself, four lines from where they would be working. On a record
// that is genuinely SHORT (a partial write that lost the tail of the table; a truncation) that repair takes a
// record with rows missing and makes it attest FOREVER: the removal becomes permanently invisible and the
// surface returns 200. That is 24REC-P6 arriving as a REMEDY rather than as a writer, and it would ship as
// "I reused the product's own anchor-update helper" (measured end to end, REPORT-dry-b95 §2.4).
//
// So: THIS ACT AUTHENTICATES BEFORE IT WRITES, AND IT WRITES ONE CELL.
//
//	it never writes `mac`       — re-signing is what launders a short record
//	it never writes `tail_hash` — the tail is the half that did not break; a repair that replaces it is
//	                              signing for a trail it just read rather than for the one that was attested
//	it never inserts an anchor  — a MISSING anchor is a different state (record_anchor dropped), and minting
//	                              one over surviving rows is the wiped==cold case 24REC-P2 exists to defeat
//
// IT NEVER RUNS BY ITSELF. Its only caller is cmd/scd's -repair-record-anchor dispatch, which is a SEPARATE
// one-shot invocation of the binary that does not serve. A box that repaired its own anchor on sight would
// let a read that established nothing retire a verdict some earlier read established (24REC-Q1's radius,
// gates/record-fault-retraction §5.3), and gates/seal-repair §2 P2 refused the same shape one artefact over:
// automatic republication IS the bypass.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
)

// RecordAnchorRepair is what one invocation established, so the operator running it is TOLD rather than left
// to infer it from an exit status. Acted is false on the state where there was nothing to do — the act is
// IDEMPOTENT, and an operator who runs it twice (both channels print it) must not be told the second run
// failed.
type RecordAnchorRepair struct {
	// StorePath is the file this invocation adjudicated.
	StorePath string
	// Acted is whether this call wrote the anchor's count cell back.
	Acted bool
	// Count is the number of rows the record holds and the anchor was already signing for — the value
	// written. Zero when nothing was written.
	Count int64
	// Note is the one sentence an operator reads.
	Note string
}

// ErrRecordAnchorNotRepairable is what every refusal below carries, so a caller can tell "this act declined,
// and the record is as it was" from "this act could not run at all". It is the same discrimination
// ErrRecordUnattested draws one file over and it is drawn for the same reason: only one of those two is a
// statement about the RECORD.
//
// ⚠️ A DECLINE IS NOT A FAILURE OF THE ACT. It is the act working: the state it met is one no honest repair
// reaches, and the appliance goes on refusing, which is the correct surface for a trail that is genuinely
// short. What must never happen is that it declines and reports success (docs/04 #5 at the recovery
// surface), which is why the caller's exit status is derived from this error and not from whether it ran.
var ErrRecordAnchorNotRepairable = errors.New("this record cannot be put back by this act")

// RepairRecordAnchor is THE ACT. It opens the store cold — the invocation is separate from the box, so it
// meets the file already in the fault state — re-derives what the record holds, asks the surviving anchor
// whether that is what it signed, and writes back ONLY the one cell whose stored type broke.
//
// IT IS A PACKAGE-LEVEL ENTRY POINT AND NOT A METHOD ON *Store, for RepairMissionCommitment's reason: there
// is no open store here and there cannot be one — the whole state is that the box will not serve this store.
//
// IT RUNS AGAINST A LIVE APPLIANCE, because that is the box the operator has (gates/record-fault-performable-act
// §8.8): they read a 503 from a box that is up and answering four other routes and they run what it says.
// Open uses WAL with a busy timeout, so a second connection writing one cell is exactly what that
// configuration is for; the appliance does not look at the record again until a store BECOMES its served
// store, which is why the operator is told to restart AFTER this.
//
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE (24SPILL-P43/-P47, gates/engine-words-seam §2 P1,
// gates/sealed-exit-seam §2 Q2). It is an EXPORTED, ERROR-RETURNING, OPERATOR-FACING exit of this package —
// its return is rendered straight onto the operator's screen by cmd/scd's dispatch — and the state it is
// invoked in is precisely one where the stored bytes did not come back, so it is on the seam at its
// OUTERMOST return, the way VerifyRecord is. The seam REPLACES the text and is a no-op on every error that
// does not carry the engine's own sentences, so each decline below keeps its own words and stays
// distinguishable by errors.Is.
func RepairRecordAnchor(ctx context.Context, storePath string) (out RecordAnchorRepair, err error) {
	defer func() { err = withheldEngineWords(roleRecord, err) }()
	out = RecordAnchorRepair{StorePath: storePath}

	// ⭐⭐ THE SUBJECT OF THE VERDICT MUST HAVE EXISTED BEFORE THIS INVOCATION OPENED IT — and it is asked
	// HERE, above the open, because that is the only place it can be asked (24REC-P17,
	// gates/record-fault-performable-act §1.1, G-PRF-e).
	//
	// Open's contract is "opens (CREATING IF ABSENT) the one file": it initialises the whole schema, the
	// append-only triggers and a genesis row. An empty store minted one line up honestly attests, so every
	// question below it — including the refusal ladder that guards against minting an ANCHOR over surviving
	// rows — is being asked about this invocation's own handiwork. ⚠️ A GUARD PLACED BELOW THE BRANCH THAT
	// PERFORMS THE ACT IT FORBIDS IS NOT A GUARD.
	//
	// ⭐ AND THE FIX IS PLACEMENT, NOT A NEW OPENER. Open's create-if-absent is CORRECT on the boot path —
	// a box provisioning its first store depends on it — so it is not touched. The obligation is this ACT's:
	// an act invoked to adjudicate an existing record has no business creating one.
	if xerr := storeFileMustAlreadyExist(storePath); xerr != nil {
		return out, xerr
	}

	// ⭐⭐ AND EXISTING-AND-NON-EMPTY IS NOT THE SAME AS ALREADY-A-STORE (24REC-P18,
	// gates/record-fault-mintable-subject). storeFileMustAlreadyExist refuses the ZERO-BYTE file because an
	// empty file is an empty DATABASE that Open would fill — but size==0 is a proper SUBSET of "this file
	// carries no record". A NON-ZERO, valid, openable SQLite file that never finished being written (a
	// partial init, an interrupted provision — RULING-H1-SCOPE (b), no adversary) is size>0, slips every
	// branch of the guard above, and Open→migrate's `CREATE TABLE IF NOT EXISTS record …` mints the whole
	// store into it just the same. The act would again be adjudicating its own handiwork. The real predicate
	// is "Open would not have to CREATE anything here", and only the file's own schema answers it.
	if xerr := storeFileMustAlreadyCarryTheRecordSchema(storePath); xerr != nil {
		return out, xerr
	}

	s, err := Open(storePath)
	if err != nil {
		return out, fmt.Errorf("this act could not open the appliance's store at %q: %w", storePath, err)
	}
	defer func() { _ = s.Close() }()

	// NOTHING TO DO IS A DONE STATE, AND IT IS ASKED FIRST. The act is printed on both channels, so it is
	// run more than once by anyone who does what they were told; a second run over a record that attests
	// must exit 0 saying so, or the operator's second reading of their own screen contradicts the first.
	//
	// ⭐ AND WHAT IT SAYS IS A VERDICT ABOUT A FILE, SO IT IS PHRASED AS ONE (24REC-P17 P2). This invocation
	// was handed a path and adjudicated what was at it. It cannot establish that the path is the store the
	// appliance the operator is recovering actually serves — nothing here links a file to a box — so a
	// sentence asserting that THE APPLIANCE's record has been put right is a claim this act does not hold,
	// at the one surface an operator cannot check (docs/00 §3). It names the file, gives the operator the
	// other reading, and keeps the act.
	if verr := s.VerifyRecord(ctx); verr == nil {
		out.Note = fmt.Sprintf("nothing to do — the record in the store file at %q attests as it stands, and "+
			"this act has written nothing to it. THAT IS A VERDICT ABOUT THAT FILE AND NOTHING MORE: this "+
			"invocation adjudicated the path it was handed, and it cannot tell whether that path is the store "+
			"the appliance you are recovering serves. So if that appliance is still refusing its surfaces, "+
			"either this is not the file it serves — check the path against the one it printed you — or it "+
			"has not looked at THIS record since it was put right, in which case RESTART it and read the "+
			"surface again. (This appliance puts the record to the question only where a store becomes the "+
			"store it serves.)", storePath)
		return out, nil
	}

	// WHAT THE RECORD ITSELF HOLDS. The walk recomputes every row's hash and its link to the row before it,
	// so a record that reaches this line is one whose rows are internally sound — and the count below is a
	// number this act DERIVED, never one it was given.
	walk, werr := walkChainFrom(ctx, s.db, 0, genesisPrevHash)
	if werr != nil {
		return out, fmt.Errorf("%w: the rows of the record itself did not come back, so there is no candidate "+
			"to authenticate and this act will not guess at one: %w", ErrRecordAnchorNotRepairable, werr)
	}

	// THE HALF OF THE ANCHOR THAT DID NOT BREAK. Read as text, deliberately: the whole state is that one of
	// these cells is not the type the schema declares, so a reader that insisted on the declared type would
	// fail exactly where this act has to succeed.
	tail, mac, present, aerr := readAnchorRaw(ctx, s.db)
	if aerr != nil {
		return out, fmt.Errorf("%w: the surviving half of the anchor did not come back either, so there is "+
			"nothing left to authenticate a candidate against: %w", ErrRecordAnchorNotRepairable, aerr)
	}
	if !present {
		return out, fmt.Errorf("%w: this store has NO anchor row at all. That is a different state — the "+
			"high-water anchor was removed — and writing one here would mint an anchor over rows nothing "+
			"attests, which is the wiped-reads-as-cold case the anchor exists to defeat (24REC-P2)",
			ErrRecordAnchorNotRepairable)
	}

	// ⚠️ AND IT SAYS SO WHEN IT IS THE WRONG KIND OF BOX, RATHER THAN MISDESCRIBING WHAT IT MET. A KEYED
	// store's anchor is authenticated with the mission's own key, which this invocation does not hold and
	// must not be handed: it would derive a structural tag, find it different, and report "rows are missing"
	// over a record that may be perfectly whole. The keyed marker is the box's own record of which kind of
	// store this is, it lives outside the record tables, and it survives everything this state does.
	if keyed, kerr := s.keyedMarkerPresent(ctx); kerr != nil {
		return out, fmt.Errorf("%w: this act could not establish whether this store's anchor is authenticated "+
			"with a mission key, and it will not adjudicate a record it cannot say that much about: %w",
			ErrRecordAnchorNotRepairable, kerr)
	} else if keyed {
		return out, fmt.Errorf("%w: this store's anchor is authenticated with THIS MISSION'S OWN KEY, and "+
			"this act does not hold it. It can neither authenticate a candidate here nor tell you anything "+
			"about the state of this record, so it declines rather than guessing. Nothing was written",
			ErrRecordAnchorNotRepairable)
	}

	// ⭐ THE AUTHENTICATION, AND IT IS THE WHOLE SAFETY PROPERTY. Exactly one count authenticates against a
	// given (tail_hash, mac), so an act that asks this question before it writes cannot be steered into
	// installing a count the anchor never signed for.
	if s.anchorMAC(walk.rows, tail) != mac {
		return out, fmt.Errorf("%w: this record holds %d row(s), and the surviving half of the anchor does "+
			"NOT sign for %d. So the trail is not merely unreadable — rows are missing from it, or its tail "+
			"was replaced, and there is no honest way to put that back: the only repair that would make this "+
			"store serve again is one that re-signs the anchor over what is left, which would make the "+
			"removal permanently invisible. THIS ACT WILL NOT DO THAT. What this appliance can still do "+
			"about a mission whose trail cannot be restored is a decision for the operator, not for this "+
			"command",
			ErrRecordAnchorNotRepairable, walk.rows, walk.rows)
	}

	// AND THE TAIL THE ANCHOR SIGNS MUST BE THE TAIL THE RECORD HAS. The check above authenticates the pair
	// (count, STORED tail); this one says the stored tail is the record's own. Without it an act could put a
	// count back over a record whose last row was replaced, exit 0, and leave the appliance refusing for a
	// reason the operator was just told had been dealt with.
	if walk.tail != tail {
		return out, fmt.Errorf("%w: the anchor signs for a tail this record does not end with (%q against "+
			"%q), so the last row was replaced rather than the count cell damaged. Putting the count back "+
			"would leave this store refusing for a reason this act had just told you was handled",
			ErrRecordAnchorNotRepairable, short(tail), short(walk.tail))
	}

	// THE ONE WRITE. One cell, one value, and the value is the one the anchor was already signing for — the
	// mac and the tail are not touched, so this act cannot make anything attest that was not attested before
	// the damage.
	if _, werr := s.db.ExecContext(ctx,
		`UPDATE record_anchor SET count = ? WHERE id = 0`, walk.rows); werr != nil {
		return out, fmt.Errorf("this act could not write the anchor's count cell back; the store is exactly "+
			"as it was: %w", werr)
	}

	// AND THE VERDICT IS THE APPLIANCE'S OWN, ASKED AGAIN. This act does not form a second opinion about a
	// store it just wrote to: it re-runs the appliance's own verifier, and if that still refuses, so does
	// this act — a repair whose success is its own testimony is worth nothing (gates/seal-repair §2 P3).
	if verr := s.VerifyRecord(ctx); verr != nil {
		return out, fmt.Errorf("%w: the anchor's count cell was put back to the %d row(s) it was already "+
			"signing for, and this appliance's own verifier STILL does not attest this record. Something "+
			"else is wrong with it and this act has not hidden that: %w",
			ErrRecordAnchorNotRepairable, walk.rows, verr)
	}

	out.Acted, out.Count = true, walk.rows
	out.Note = fmt.Sprintf("the anchor's count cell was unreadable and has been put back to the %d row(s) "+
		"this record holds and the anchor was already signing for. Nothing was re-signed: the anchor's "+
		"authentication tag and tail are exactly the bytes it carried before this act ran, and they are what "+
		"proved the value. The record now attests", walk.rows)
	return out, nil
}

// storeFileMustAlreadyExist is 24REC-P17's whole discharge, and everything about it is in WHERE IT IS CALLED
// FROM: the first statement of the act, above Open.
//
// ⭐⭐ AN ACT THAT CAN CREATE THE ARTEFACT IT ADJUDICATES CANNOT REPORT ON IT. Measured on the shipped binary
// before this guard existed: `scd -repair-record-anchor <path that names nothing>` created a 57344-byte
// fully-formed store there, asked its own creation whether it attested, was told yes, printed "nothing to do
// … RESTART it" and exited 0. On a box whose store had genuinely been lost, that is the appliance certifying
// the mission it just failed to notice was gone — and CONTRACT.md §5 freezes exit 0 as DONE, with an L5.6
// Repair BUTTON as the intended caller, so no human reads the sentence underneath it.
//
// ⭐ IT REFUSES THE EMPTY FILE TOO, AND THAT IS THE SAME DEFECT ONE STATE OVER. SQLite treats a zero-length
// file as a valid EMPTY database, so a bare existence check would hand Open a file it would then fill with a
// whole schema — the act adjudicating its own handiwork again, through a path an existence check declares
// safe. A partial write that never landed reaches exactly that state, with no actor at all
// (RULING-H1-SCOPE-2026-08-10 (b)).
//
// ⚠️ AND THE LAST BRANCH IS DELIBERATELY NOT A DECLINE. A stat that fails for any other reason — a permission,
// an I/O error, a filesystem that went away — is "this act could not run", not "this act adjudicated and
// refused": the record may be perfectly whole and the operator's next move is different (that one is worth
// retrying; the three above never are). ErrRecordAnchorNotRepairable is the discrimination that carries it,
// so it must not be spent on a state that says nothing about the record.
//
// EVERY SENTENCE HERE IS A VERDICT ABOUT A PATH, and says so: this act cannot establish which box, if any,
// serves the file it was pointed at (24REC-P17 P2).
func storeFileMustAlreadyExist(storePath string) error {
	info, serr := os.Stat(storePath)
	switch {
	case errors.Is(serr, fs.ErrNotExist):
		return fmt.Errorf("%w: THERE IS NO STORE AT THAT PATH. Nothing exists at %q, so there is no record "+
			"here for this act to adjudicate — and it has NOT created one: an act that opened this path "+
			"would have made an empty store, asked that store whether it attested, and told you yes. Check "+
			"the path against the one the appliance printed you: a single mistyped character, a volume that "+
			"is not mounted, and a file moved aside all arrive here. Nothing was read and nothing was written",
			ErrRecordAnchorNotRepairable, storePath)

	case serr != nil:
		return fmt.Errorf("this act could not establish whether anything is at %q, and it will not open a "+
			"path it cannot say that much about — opening CREATES, so an act that guessed here could mint "+
			"the very store it came to adjudicate. Nothing was read and nothing was written: %w",
			storePath, serr)

	case info.IsDir():
		return fmt.Errorf("%w: what is at %q is a DIRECTORY, not this appliance's store. A store is one "+
			"file; this act has read nothing and written nothing",
			ErrRecordAnchorNotRepairable, storePath)

	case !info.Mode().IsRegular():
		return fmt.Errorf("%w: what is at %q is not a regular file (mode %s), so it is not a store this act "+
			"can adjudicate. Nothing was read and nothing was written",
			ErrRecordAnchorNotRepairable, storePath, info.Mode().String())

	case info.Size() == 0:
		return fmt.Errorf("%w: there is a file at %q and it is EMPTY — zero bytes. That is not a record: an "+
			"empty file is an empty DATABASE, so opening it would write a whole new store into it, and this "+
			"act would then be reporting on what it had just made. Whatever was at this path is not there "+
			"any more — a write that never landed, or a truncation. This act has written nothing",
			ErrRecordAnchorNotRepairable, storePath)
	}
	return nil
}

// storeFileMustAlreadyCarryTheRecordSchema is 24REC-P18 + 24REC-P19's whole discharge
// (gates/record-fault-mintable-subject, gates/record-fault-partial-schema), and like storeFileMustAlreadyExist
// its entire meaning is in being called ABOVE Open. It is the same defect as 24REC-P17 one state over on the
// same axis (*does the file the act names already carry the record STORE*): the size==0 branch above refuses
// one way a file can lack that store, and this refuses every other.
//
// ⭐⭐ size==0 IS A PROXY, AND SO IS name='record'. Open→migrate runs `CREATE TABLE IF NOT EXISTS record …`
// followed by the rest of the schema — `record_anchor`, the append-only triggers, the corpus tables and the
// FTS index — and it mints WHATEVER of those is missing into ANY openable SQLite file, regardless of size and
// regardless of whether a table named `record` is already there. 24REC-P18 refused the file that carries NO
// `record` table (measured RED, REVIEW-r98). But `record` is the FIRST object migrate emits, so a file that
// carries the `record` table and NONE of the rest — a first provision interrupted one CREATE in — passed a
// `name='record'` check while Open still minted `record_anchor` and the whole rest of the store, and the act
// again answered "nothing to do — the record attests … RESTART it" over a store it created one line earlier
// (measured RED on the shipped binary, REVIEW-r100 / OPEN-FINDINGS 24REC-P19).
//
// ⭐⭐ A TABLE NAMED `record` IS NOT THE RECORD SCHEMA, AND NEITHER IS ANY HAND-LIST OF NAMES. The predicate is
// *"Open WOULD NOT HAVE TO CREATE ANYTHING TO ADJUDICATE THIS FILE"*, and the honest way to ask it is by the
// CLASS, not by enumerating tables — a check that also names `record_anchor` is the same proxy one table on,
// and the ninth object added to migrate next year is not on a list nobody re-derives (24REC-P19). So the
// complete object set is read back from the product's OWN migrate (completeStoreObjectNames, run against a
// private in-memory database that touches no disk), and this refuses the file if it is MISSING any of them —
// i.e. if Open would have to create even one. Only the file's own schema answers the question, so only it is
// consulted.
//
// ⭐ IT IS ASKED THROUGH A NON-CREATING read-write connection (`mode=rw`) — so it can never itself mint the
// file the way `Open`'s default `rwc` would, and so a LIVE box's un-checkpointed WAL is fully visible (this
// act runs against an appliance that is still up; record_repair.go's own second-connection design). Opening
// this way MINTS NOTHING; only migrate does, and this connection reads `sqlite_master` and closes.
//
// ⭐⭐ AND IT MUST NOT CATCH THE ABSENT PATH — THAT IS storeFileMustAlreadyExist'S JOB, AND G-PRF-e PROVES IT.
// `mode=rw` does NOT create: a path that names nothing fails to open (SQLITE_CANTOPEN), which lands in the
// read-error arm below and falls through, exactly so this guard stays SOLELY about the store-shaped file that
// carries only part of the schema and does not become a second, redundant existence check that would rot
// G-PRF-e's mutant (the one that deletes storeFileMustAlreadyExist to prove IT is load-bearing on the absent
// path).
//
// ⚠️ AND THE FIX IS PLACEMENT, NOT A NEW OPENER. Open's create-if-absent is CORRECT on the boot path — a box
// provisioning its first store depends on it — so it is not touched. The obligation is this ACT's: an act
// invoked to adjudicate an existing record has no business creating one.
//
// ⚠️ IT DOES NOT SPEAK FOR A FILE IT CANNOT READ AS A DATABASE. If the file will not answer as SQLite at all
// — a non-empty non-database file (P17 builder's HOLE 5) — that is a DIFFERENT state, not this one: it
// declines to judge a schema it cannot read and lets Open meet the path, whose migrate fails to open a
// non-database and returns non-zero WITHOUT minting. That keeps this branch about exactly one thing, a valid
// store-shaped file whose schema is incomplete, so the name-only mutant reintroduces precisely the gap it
// closes.
func storeFileMustAlreadyCarryTheRecordSchema(storePath string) error {
	db, oerr := sql.Open("sqlite", "file:"+storePath+"?mode=rw&_pragma=busy_timeout(5000)")
	if oerr != nil {
		// Could not even construct a handle — a "could not run" state, not a verdict about the record. Let
		// Open meet the path; it fails the same way, non-zero, and mints nothing.
		return nil
	}
	defer func() { _ = db.Close() }()

	have, qerr := schemaObjectNames(db)
	if qerr != nil {
		// The file did not answer as a store-shaped database — it names nothing (SQLITE_CANTOPEN, because
		// mode=rw does not create) or it is a non-empty non-database file (SQLITE_NOTADB, P17 HOLE 5). Either
		// way that is NOT this state: let Open (or storeFileMustAlreadyExist, when it is present) meet the
		// path and fail non-zero without minting. Nothing was written here.
		return nil
	}

	// THE CLASS THE GUARD ASKS AGAINST — the exact objects the product's own migrate creates, never a
	// hand-list. If the file is missing even one of them, Open would have to CREATE it, which is the whole of
	// what this guard exists to refuse.
	want, werr := completeStoreObjectNames()
	if werr != nil {
		// Could not establish what a store carries at all — a "could not run" state, not a verdict about this
		// record. Fail closed (refuse rather than open a file whose completeness is unknown), but do not spend
		// ErrRecordAnchorNotRepairable on it: nothing here is a statement about the record.
		return fmt.Errorf("this act could not establish which objects this appliance's store carries, so it "+
			"will not open %q — opening CREATES, and it must not mint a schema it could not check for. Nothing "+
			"was read from the store and nothing was written: %w", storePath, werr)
	}

	if missing := missingFrom(want, have); len(missing) > 0 {
		return fmt.Errorf("%w: there is a valid database at %q, but it is not this appliance's store — it is "+
			"MISSING the schema object(s) a store carries (%s). A table NAMED `record` is not the record store: "+
			"opening this file would run CREATE TABLE / CREATE TRIGGER for every one of those and write the rest "+
			"of a whole new, EMPTY store into it, and this act would then be reporting on what it had just made. "+
			"Whatever was at this path is a store that never finished being written — a partial init, an "+
			"interrupted provision. This act has read nothing it can adjudicate and has written nothing",
			ErrRecordAnchorNotRepairable, storePath, strings.Join(missing, ", "))
	}
	return nil
}

// schemaObjectNames reads the names of the schema objects a database carries — tables, indexes, triggers and
// views, excluding SQLite's own internal objects (`sqlite_*`) — through the connection it is handed. It only
// reads `sqlite_master`; it creates nothing. Used on both sides of the completeness question: the subject
// file (through its non-creating mode=rw connection) and the reference migrate below.
func schemaObjectNames(db *sql.DB) (map[string]struct{}, error) {
	rows, err := db.Query(
		`SELECT name FROM sqlite_master WHERE type IN ('table','index','trigger','view') ` +
			`AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	names := make(map[string]struct{})
	for rows.Next() {
		var name string
		if serr := rows.Scan(&name); serr != nil {
			return nil, serr
		}
		names[name] = struct{}{}
	}
	return names, rows.Err()
}

// completeStoreObjectNames is the CLASS the schema guard asks against: the exact set of schema objects the
// product's OWN migrate creates — never a hand-list of table names (24REC-P19: an enumerated list is the same
// proxy one table on, and it drifts from migrate the moment migrate gains an object). It gets the set the only
// way that cannot drift — by RUNNING migrate — against a private in-memory database, so it creates nothing on
// disk and speaks for exactly what Open would create.
func completeStoreObjectNames() (map[string]struct{}, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	// A :memory: database lives only for the connection that created it, so migrate and the read-back must
	// land on the same one — pin the pool to a single connection.
	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()
	ref := &Store{db: db}
	if merr := ref.migrate(); merr != nil {
		return nil, merr
	}
	return schemaObjectNames(db)
}

// missingFrom returns, sorted, the names in `want` that are absent from `have` — the objects Open would have
// to create in the file whose object set is `have`. Empty means the file already carries the whole store.
func missingFrom(want, have map[string]struct{}) []string {
	var missing []string
	for name := range want {
		if _, ok := have[name]; !ok {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}

// readAnchorRaw reads the two anchor cells the third state does NOT damage, as stored text.
//
// ⚠️ IT IS DELIBERATELY NOT readAnchorFrom, AND THE DIFFERENCE IS THE POINT. That reader scans `count`
// through intCell, so it fails — correctly — on the very state this act exists for, and marks the failure as
// a read that did not deliver (24REC-P11). This one does not read `count` at all: the count is not an input
// to this act, it is what the act DERIVES and then submits to the anchor for authentication. A repair that
// read the damaged cell would be a repair that could be steered by it.
func readAnchorRaw(ctx context.Context, q rowQueryer) (tailHash, mac string, present bool, err error) {
	var tailCell, macCell sql.NullString
	switch serr := q.QueryRowContext(ctx,
		`SELECT tail_hash, mac FROM record_anchor WHERE id = 0`).Scan(&tailCell, &macCell); serr {
	case sql.ErrNoRows:
		return "", "", false, nil
	case nil:
	default:
		return "", "", false, readFailed(fmt.Errorf("record anchor read: %w", serr))
	}
	if !tailCell.Valid || !macCell.Valid {
		return "", "", false, readFailed(fmt.Errorf("record anchor read: the anchor's tail or its " +
			"authentication tag is empty, so the half that authenticates a candidate is not there"))
	}
	return tailCell.String, macCell.String, true, nil
}
