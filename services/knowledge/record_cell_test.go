package knowledge

// BUILDER MEASUREMENT — SESSION-TRACKB-SEAL Session 1, criterion 3. It decides nothing (docs/03 §2); it is
// kept because the property it measures has NO GATE. The census (CENSUS-TRACKB-SEAL-S1 §5) recorded two
// candidates and refused to rule them, because the law is MEASURE THE MUTATION, NEVER REASON IT. Arm 1
// DISCLOSED and is now fixed (intCell); arm 2 did not. `gates/scan-destination` G-CELL-a cannot inherit
// this: its census predicate is "the enclosing function reads a CORPUS table", which marks these very
// record reads "reported only". Widening that predicate is the reviewer's, and is owed.
//
// ⚠️ THAT DEBT IS NOW DISCHARGED (REVIEW r58): `G-CELL-b` has no table predicate at all and `G-CELL-c`
// drives every exported read against a poisoned store, so the record path IS gated. This file is kept
// anyway — it is the only thing that measures the ORIGINAL disclosure end-to-end through log.Printf, and a
// measurement is worth more than the memory of one.
//
// THE QUESTION. 24SPILL-P8's class rule is: A SCAN DESTINATION THAT RECEIVES A STORED CELL MUST BE OF A
// TYPE THE EXAM HAS MEASURED CLEAN; everything else may have the CELL'S CONTENTS composed into its error.
// ⚠️ When this file was written that rule read "must be a `string` or a `sql.Scanner`", and REVIEW r58
// MEASURED the second half false — `sql.NullInt64`, `sql.NullInt32`, `sql.NullBool` and `sql.NullFloat64`
// are all `sql.Scanner`s and all disclose. See intCell's doc comment for the corrected rule and both
// superseded ones. The fix was applied to the CORPUS read path (store.go, via intCell). The RECORD read
// path (record_chain.go) scans `time_unix_ns` into `*int64` and `data` into `*[]byte`, and its errors reach
// log.Printf on the durable channel (.run/target.log). Is the rule violated in a way that DISCLOSES?
//
// `seq` is INTEGER PRIMARY KEY — a rowid alias, which SQLite genuinely enforces — so it cannot hold
// non-numeric text and is not a candidate. ⭐ REASONED HERE IN SESSION 1, MEASURED IN SESSION 2, and it
// held: `INSERT INTO record (seq,…) VALUES ('STORED-CELL-CANARY-…',…)` → `datatype mismatch (20)`, nothing
// stored. It is still routed through intCell at all three readers, because the rule is stated by its safe
// side exactly so a destination need not be proven unexploitable to be made safe — and because that
// enforcement is one ALTER TABLE from ending. `time_unix_ns` is plain INTEGER: affinity, not a constraint,
// which is 24SPILL-P7's own premise. `data` is BLOB.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

const cellCanary = "OPERATION-CLEARWATER-38SMB4471-RECORD-CELL"

func openForCellDrive(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// ARM 1 — a non-numeric time_unix_ns cell, scanned into *int64 by walkChainFrom.
func TestMeasure_RecordCell_TimeUnixNsIntoInt64(t *testing.T) {
	st := openForCellDrive(t)
	ctx := context.Background()

	if _, err := st.db.ExecContext(ctx,
		`INSERT INTO record (seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash)
		 VALUES (1, 'id-1', ?, 'ask', 'measured', ?, 'genesis', 'deadbeef')`,
		cellCanary, []byte("payload")); err != nil {
		t.Fatalf("SETUP: could not plant a text cell in time_unix_ns: %v", err)
	}

	err := st.VerifyRecord(ctx)
	if err == nil {
		t.Fatal("SETUP: VerifyRecord accepted a planted row — cannot measure the error text.")
	}
	msg := err.Error()
	t.Logf("VerifyRecord error, verbatim:\n%s", msg)
	if strings.Contains(msg, cellCanary) {
		t.Errorf("MEASURED — DISCLOSES: the cell's contents are IN the error, which reaches log.Printf on the "+
			"durable channel. 24SPILL-P8's class rule is violated on the RECORD read path.\n  canary: %s", cellCanary)
		return
	}
	t.Logf("MEASURED — DOES NOT DISCLOSE: the planted cell is absent from the error text.")
}

// ARM 2 — the mission-derived `data` column scanned into *[]byte.
func TestMeasure_RecordCell_DataIntoByteSlice(t *testing.T) {
	st := openForCellDrive(t)
	ctx := context.Background()

	// data is the mission-derived column. Plant the canary IN it and make the row otherwise well-formed,
	// so any error is composed while reading a row whose data cell is the canary.
	if _, err := st.db.ExecContext(ctx,
		`INSERT INTO record (seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash)
		 VALUES (1, 'id-1', 123, 'ask', 'measured', ?, 'genesis', 'deadbeef')`,
		cellCanary); err != nil {
		t.Fatalf("SETUP: %v", err)
	}

	err := st.VerifyRecord(ctx)
	if err == nil {
		t.Fatal("SETUP: VerifyRecord accepted a planted row.")
	}
	msg := err.Error()
	t.Logf("VerifyRecord error, verbatim:\n%s", msg)
	if strings.Contains(msg, cellCanary) {
		t.Errorf("MEASURED — DISCLOSES: the mission-derived data cell is IN the error.\n  canary: %s", cellCanary)
		return
	}
	t.Logf("MEASURED — DOES NOT DISCLOSE: the data cell is absent from the error text.")
}

// ARM 3 — the CONTROL. The same planted cell through the CORPUS read path, which G-CELL-a already governs.
// If this arm does not disclose either, the two arms above prove nothing about the RULE — they would only
// show this particular driver never composes. It is the anti-vacuity check on the measurement itself.
func TestMeasure_RecordCell_ControlCorpusPathIsGoverned(t *testing.T) {
	st := openForCellDrive(t)
	ctx := context.Background()

	if _, err := st.db.ExecContext(ctx,
		`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, injection_tag,
		   loc_start, loc_end, loc_page, ingest_id, ingest_time)
		 VALUES ('c1', 'd1', 'body', 'body', 'prov', 'clean', ?, 2, 3, 'ing', '2026-08-02T00:00:00Z')`,
		cellCanary); err != nil {
		t.Fatalf("SETUP: %v", err)
	}

	_, err := st.Retrieve(ctx, RetrieveQuery{TopK: 5})
	if err == nil {
		t.Fatal("SETUP: Retrieve accepted a non-integer loc_start — cannot compare the two paths.")
	}
	msg := err.Error()
	t.Logf("Retrieve error, verbatim:\n%s", msg)
	if strings.Contains(msg, cellCanary) {
		t.Errorf("CONTROL FAILED: the corpus path DISCLOSED — intCell/G-CELL-a is not holding, which is a "+
			"separate and larger finding.\n  canary: %s", cellCanary)
		return
	}
	t.Logf("CONTROL OK: the corpus path withheld the cell (intCell is doing its job), so the driver DOES " +
		"exercise a composing path and the arms above are meaningful.")
}
