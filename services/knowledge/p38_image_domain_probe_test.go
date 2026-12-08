package knowledge

// BUILDER'S DRY-PASS PROBE for OPEN-FINDINGS 24SPILL-P38 (prover pass 106, AUDIT-FINDINGS-2026-08-10-seal-image.md).
//
// NOTHING HERE IS A FIX AND NOTHING HERE IS A GATE. `24SPILL-P38` is OPEN · REVIEWER (gate first; then
// BUILDER) and no unit is gated for me this round (REVIEW r76 §8). What a builder can honestly do with a
// dry pass is PRICE THE FIX SHAPES BY MEASUREMENT, so the gate is authored against facts (builder r27's
// precedent, 974ca2da; and the sibling file p36_seal_parse_probe_test.go, which is what §6.2 of
// gates/seal-image cites for "which statement was MEASURED rather than reasoned").
//
// The prover's fix property (P-b) names `PRAGMA quick_check` as the detector for this payload class and
// gives its cost. It does NOT record the one thing a Go fix rests on, and the whole family has been bitten
// by it twice already (`24ZERO-P2`: a function with no error to discard; `H-b76-2`: modernc's ExecContext
// runs multiple statements):
//
//	Q1  🚨 HOW DOES `quick_check` SURFACE THROUGH database/sql? SQLite's integrity pragmas do not FAIL —
//	    they RETURN ROWS OF PROSE, one per problem, and the string "ok" when there is none. So the most
//	    plausible Go spelling of this fix —
//	        if err := db.QueryRow(`PRAGMA quick_check`).Scan(&s); err != nil { refuse }
//	    — may be 100 % BLIND while looking exactly like a check. That is REVIEW-r75's law ("the most
//	    plausible fix is a check that never runs") landing on P38's fix before it is written, and if it
//	    holds it is an OWED MUTANT for the unit that gates this.
//	Q2  Does the shipped DSN matter? `parseCertify` opens `?mode=ro&immutable=1`, and immutable=1 promises
//	    sqlite the file does not change. Measured on the corrupt image, not assumed.
//	Q3  HOW MANY rows does it return, i.e. does `QueryRow` (one row) see the same thing `Query` (all rows)
//	    does — and is the first row the informative one?
//	Q4  The costs, re-measured AT HEAD through the product's own driver rather than inherited.
//	Q5  Does `quick_check` really answer `ok` over the P30–P35 payload class (a well-formed foreign
//	    covering index)? If so the inventory comparison must STAY, which is (P-b)'s "no two of them nest".

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// p38PageSize reads the page size out of the sqlite file header (bytes 16..17, big-endian; the value 1
// means 65536). Asked of the bytes rather than of a pragma, because the payload is written to the bytes.
func p38PageSize(b []byte) int {
	v := int(binary.BigEndian.Uint16(b[16:18]))
	if v == 1 {
		return 65536
	}
	return v
}

// p38ReadsOut is the harm oracle: can the mission's corpus still be read out of this image? Asked as a full
// row read and not as count(*), because count(*) may be answered from an index and would then be blind to a
// payload on the table's own leaves — which is this finding's whole subject one level down.
func p38ReadsOut(path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	rows, qerr := db.Query(`SELECT id, text FROM corpus_chunk`)
	if qerr != nil {
		return qerr
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, text string
		if serr := rows.Scan(&id, &text); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// p38PlantPayload is the prover's act, verbatim in shape: TWO BYTES at a file offset, inflating one b-tree
// leaf's cell count. No key, no DEK, no SQL, no sqlite3 binary — only write access to the file.
//
// ⚠️ WHICH page is SEARCHED FOR rather than guessed. The first non-empty leaf in the file is not necessarily
// on the mission's read path — measured: page 9 gives an image that still reads out perfectly, so a fixture
// that took the first leaf would have reported a finding it had not produced. The condition the search is
// for is exactly P38's own precondition: the shipped certification still says CLEAN, and the corpus can no
// longer be read. Page 1 is never touched, so the schema pages stay intact by construction.
func p38PlantPayload(t *testing.T, honest, dst string) (page int) {
	t.Helper()
	orig, err := os.ReadFile(honest) //nolint:gosec // a path this test created
	if err != nil {
		t.Fatalf("SETUP: read image: %v", err)
	}
	ps := p38PageSize(orig)
	if ps == 0 || len(orig) < 2*ps {
		t.Fatalf("SETUP: image is %d bytes with page size %d — too small to have a data page", len(orig), ps)
	}
	tried := 0
	for off := ps; off+5 <= len(orig); off += ps {
		if orig[off] != 0x0D { // 0x0D is a LEAF TABLE b-tree page
			continue
		}
		if binary.BigEndian.Uint16(orig[off+3:off+5]) == 0 {
			continue // an empty leaf is not where the mission's content is
		}
		tried++
		b := make([]byte, len(orig))
		copy(b, orig)
		b[off+3], b[off+4] = 0xFF, 0xF0
		if werr := os.WriteFile(dst, b, 0o600); werr != nil {
			t.Fatalf("SETUP: write payload: %v", werr)
		}
		// ⚠️ THIS ASKS THE SCHEMA HALF AND NO LONGER THE WHOLE CERTIFICATION, AND THE EDIT IS THE FIX
		// LANDING RATHER THAN A WEAKENING. This probe's subject is THE DOMAIN OF THE CERTIFYING STATEMENT,
		// and until 24SPILL-P38 was fixed that statement WAS the whole of parseCertify. It is now
		// parseCertify's first half; the second half (certifyImageReadsOut) refuses every payload this
		// search is looking for, so a search asking parseCertify finds nothing — measured: "none of 121
		// non-empty leaf pages produced P38's precondition", which is exactly the number the fix is for.
		// Asking the half whose domain is the subject keeps this probe measuring what it was written to
		// measure, and the coverage sweep in p38_readback_coverage_probe_test.go is where the OTHER half
		// is counted.
		if _, declaresErr := func() (struct{}, error) {
			db, oerr := sql.Open("sqlite", "file:"+dst+"?mode=ro&immutable=1")
			if oerr != nil {
				return struct{}{}, oerr
			}
			defer func() { _ = db.Close() }()
			return struct{}{}, certifyImageDeclaresTheMission(db)
		}(); declaresErr != nil {
			continue // this page is G-IMG-b's class, not P38's — the schema read already refuses it
		}
		if p38ReadsOut(dst) == nil {
			continue // no harm: nothing to detect here
		}
		t.Logf("SETUP: searched %d non-empty leaf pages; page %d is the first that satisfies P38's "+
			"precondition (seal says CLEAN, corpus unreadable).", tried, off/ps+1)
		return off/ps + 1
	}
	t.Fatalf("SETUP: none of %d non-empty leaf pages produced P38's precondition — the fixture has "+
		"measured NOTHING and must say so rather than pass", tried)
	return 0
}

// p38Open is the SHIPPED DSN. Every reading below is asked through it unless the case says otherwise, so a
// difference between two readings is a difference between the STATEMENTS and not between the connections.
func p38Open(t *testing.T, path, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+dsn)
	if err != nil {
		t.Fatalf("open %q: %v", dsn, err)
	}
	return db
}

func TestP38Probe_TheDomainOfTheCertifyingStatement(t *testing.T) {
	// ---- the honest control and the corrupt image, from the same builder ----------------------------
	honest := buildImage(t, 3000)
	corrupt := filepath.Join(t.TempDir(), "corrupt.db")
	page := p38PlantPayload(t, honest, corrupt)
	t.Logf("PAYLOAD: two bytes at page %d's cell-count field (0xFFF0); schema pages untouched.", page)

	// ---- Q0. THE PRECONDITION, restated as an assertion rather than inherited from the search. -------
	//
	// ⭐ AND IT IS NOW ASSERTED IN BOTH DIRECTIONS, WHICH IS THE FIX BEING MEASURED RATHER THAN CLAIMED:
	// the SCHEMA half must still be blind (or this is not P38's payload class and nothing below means
	// anything), and the WHOLE certification must now REFUSE (or 24SPILL-P38 is not fixed).
	if err := parseCertify(corrupt); err == nil {
		t.Fatalf("24SPILL-P38 IS NOT FIXED: the whole certification answered CLEAN over a payload that "+
			"leaves the mission unreadable (%v).", p38ReadsOut(corrupt))
	}
	t.Logf("Q0 PRECONDITION: the SCHEMA half is blind over the corrupt image (the search above required " +
		"it), and the WHOLE certification now REFUSES. The image parses and declares both tables; what " +
		"changed is that the seal no longer reports it clean. That is 24SPILL-P38's fix.")
	if err := parseCertify(honest); err != nil {
		t.Fatalf("PRECONDITION FAILED: the shipped certification refused the HONEST image: %v", err)
	}

	// ---- Q0b. And the mission content really is unreadable, or there is no harm to detect. -----------
	if err := p38ReadsOut(honest); err != nil {
		t.Fatalf("PRECONDITION FAILED: the honest image cannot be read out of either: %v", err)
	}
	t.Logf("Q0b HARM: honest SELECT id,text FROM corpus_chunk => <nil>; corrupt => %v", p38ReadsOut(corrupt))

	// ⚠️ AND THE CHEAPER ORACLE IS BLIND, which decides whether an arm may use it: count(*) over the same
	// corrupt image is answered off an index and never touches the damaged leaf.
	countOnly := func(path string) error {
		db := p38Open(t, path, "?mode=ro&immutable=1")
		defer func() { _ = db.Close() }()
		var n int64
		return db.QueryRow(`SELECT count(*) FROM corpus_chunk`).Scan(&n)
	}
	t.Logf("Q0c ⚠️ THE ORACLE MATTERS: SELECT count(*) FROM corpus_chunk over the CORRUPT image => %v",
		countOnly(corrupt))

	// ---- Q1 + Q2 + Q3. THE SURFACING QUESTION. Four spellings of "ask quick_check", each of which a
	// competent builder might write, over the SAME corrupt image. -------------------------------------
	type reading struct {
		name    string
		detects bool
		note    string
	}
	var readings []reading

	// (1) the most plausible Go spelling: one row, and the ERROR is the verdict.
	func() {
		db := p38Open(t, corrupt, "?mode=ro&immutable=1")
		defer func() { _ = db.Close() }()
		var s string
		err := db.QueryRow(`PRAGMA quick_check`).Scan(&s)
		readings = append(readings, reading{
			name:    "QueryRow(quick_check).Scan(&s), err is the verdict",
			detects: err != nil,
			note:    fmt.Sprintf("err=%v  row=%q", err, s),
		})
	}()

	// (2) the same statement, with the ROW compared to "ok" — the spelling sqlite's own documentation implies.
	func() {
		db := p38Open(t, corrupt, "?mode=ro&immutable=1")
		defer func() { _ = db.Close() }()
		var s string
		err := db.QueryRow(`PRAGMA quick_check`).Scan(&s)
		readings = append(readings, reading{
			name:    "QueryRow(quick_check).Scan(&s), row != \"ok\" is the verdict",
			detects: err != nil || s != "ok",
			note:    fmt.Sprintf("err=%v  row=%q", err, s),
		})
	}()

	// (3) every row read, which is what a pragma that reports up to 100 problems actually returns.
	func() {
		db := p38Open(t, corrupt, "?mode=ro&immutable=1")
		defer func() { _ = db.Close() }()
		rows, err := db.Query(`PRAGMA quick_check`)
		if err != nil {
			readings = append(readings, reading{"Query(quick_check), all rows", true,
				fmt.Sprintf("Query itself errored: %v", err)})
			return
		}
		defer func() { _ = rows.Close() }()
		var all []string
		for rows.Next() {
			var s string
			if serr := rows.Scan(&s); serr != nil {
				all = append(all, "SCAN ERROR: "+serr.Error())
				break
			}
			all = append(all, s)
		}
		bad := len(all) != 1 || all[0] != "ok"
		readings = append(readings, reading{"Query(quick_check), all rows", bad || rows.Err() != nil,
			fmt.Sprintf("%d row(s) %q rows.Err()=%v", len(all), all, rows.Err())})
	}()

	// (4) integrity_check, the heavier sibling, asked the same way as (2).
	func() {
		db := p38Open(t, corrupt, "?mode=ro&immutable=1")
		defer func() { _ = db.Close() }()
		var s string
		err := db.QueryRow(`PRAGMA integrity_check`).Scan(&s)
		readings = append(readings, reading{"QueryRow(integrity_check), row != \"ok\"",
			err != nil || s != "ok", fmt.Sprintf("err=%v  row=%q", err, s)})
	}()

	// (5) Q2 — the same as (2) but WITHOUT immutable=1, to show whether the shipped DSN is load-bearing.
	func() {
		db := p38Open(t, corrupt, "?mode=ro")
		defer func() { _ = db.Close() }()
		var s string
		err := db.QueryRow(`PRAGMA quick_check`).Scan(&s)
		readings = append(readings, reading{"quick_check WITHOUT immutable=1, row != \"ok\"",
			err != nil || s != "ok", fmt.Sprintf("err=%v  row=%q", err, s)})
	}()

	// (6) the HONEST image through spelling (2) — the positive control. A detector that reds everything
	// has detected nothing (docs/04 #3), and this is the arm that says which one this is.
	func() {
		db := p38Open(t, honest, "?mode=ro&immutable=1")
		defer func() { _ = db.Close() }()
		var s string
		err := db.QueryRow(`PRAGMA quick_check`).Scan(&s)
		readings = append(readings, reading{"CONTROL: honest image, quick_check row != \"ok\"",
			err != nil || s != "ok", fmt.Sprintf("err=%v  row=%q", err, s)})
	}()

	t.Logf("=== Q1/Q2/Q3 — HOW THE READING SURFACES THROUGH THE PRODUCT'S OWN DRIVER ===")
	for _, r := range readings {
		verdict := "BLIND"
		if r.detects {
			verdict = "DETECTS"
		}
		t.Logf("  %-58s %-8s  %s", r.name, verdict, r.note)
	}

	// ---- Q4. Cost at HEAD, through this driver, on the honest image (the case that pays it every seal).
	t.Logf("=== Q4 — COST, honest image, %d bytes ===", func() int64 {
		fi, _ := os.Stat(honest)
		return fi.Size()
	}())
	for _, c := range []struct {
		name string
		stmt string
	}{
		{"shipped SELECT type,name FROM sqlite_schema", `SELECT type, name FROM sqlite_schema`},
		{"PRAGMA quick_check", `PRAGMA quick_check`},
		{"PRAGMA integrity_check", `PRAGMA integrity_check`},
	} {
		start := time.Now()
		db := p38Open(t, honest, "?mode=ro&immutable=1")
		rows, err := db.Query(c.stmt)
		if err == nil {
			for rows.Next() {
			}
			err = rows.Err()
			_ = rows.Close()
		}
		_ = db.Close()
		t.Logf("  %-44s %10s  err=%v", c.name, time.Since(start).Round(time.Microsecond), err)
	}
}
