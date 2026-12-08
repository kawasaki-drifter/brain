package knowledge

// BUILDER'S DRY-PASS PROBE for OPEN-FINDINGS 24SPILL-P36 (prover pass 104 §1).
//
// NOTHING HERE IS A FIX AND NOTHING HERE IS A GATE. 24SPILL-P36 is OPEN · REVIEWER (gate first; then
// BUILDER) and no unit is gated for me this round. What a builder can honestly do with a dry pass is
// PRICE THE FIX SHAPES BY MEASUREMENT so the gate is authored against facts rather than against a guess
// (the precedent is builder r27's dry pass, 974ca2da, which priced both 24SEC-5 shapes the same way).
//
// The prover's (P-a) says the cheapest honest shape is "a schema parse of the image inside Seal, before it
// is encrypted … a FRESH CONNECTION over the bytes being sealed", and names the trap: a check asked of the
// LIVE handle greens the arm and closes nothing (H-b76-2's mechanic).
//
// Three questions (P-a) does not answer, each of which the gate's arms will rest on:
//
//	Q1  WHICH statement actually forces the parse? `sql.Open` is lazy and several plausible probes touch
//	    no schema at all. A fix that opens a connection and asks the wrong question is a check that never
//	    ran — the exact false green docs/03 §3 exists to prevent.
//	Q2  WHAT DOES IT COST, against the O(db) alternatives (quick_check / integrity_check) a reviewer will
//	    reach for, on a realistically-sized image? (P-a) claims O(schema); that is checkable.
//	Q3  🚨 THE ONE I FOUND BY READING seal_db.go:886 AND THE PROVER DID NOT NAME. Seal's first act is
//	    `pt, err := os.ReadFile(s.workPath)`. A parse of `s.workPath` is a SECOND READ OF THE SAME PATH,
//	    so the bytes parsed are not the bytes sealed, and the writer this whole family is built against is
//	    a CONCURRENT writer on that scratch. Both directions are measured below.

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// forgeMalformed is the prover's single statement: one sqlite_schema row whose `type` cell disagrees with
// its `sql` cell. Written against a CLOSED store, from a connection of its own, like the attacker.
func forgeMalformed(t *testing.T, path, name string) {
	t.Helper()
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("SETUP: raw open: %v", err)
	}
	defer func() { _ = raw.Close() }()
	stmts := []string{
		`PRAGMA writable_schema=ON`,
		fmt.Sprintf(`INSERT INTO sqlite_schema(type,name,tbl_name,rootpage,sql) `+
			`VALUES('index',%q,'corpus_chunk',0,'CREATE VIEW %s AS SELECT 1 AS x')`, name, name),
		`PRAGMA writable_schema=RESET`,
	}
	for _, s := range stmts {
		if _, err := raw.Exec(s); err != nil {
			t.Fatalf("SETUP: forgery did not land (%s): %v", s, err)
		}
	}
}

// buildImage makes a field-shaped store: the product's OWN schema (Open→migrate, so every table, index,
// trigger and fts5 shadow the appliance really ships is present) plus n corpus rows, then closes it.
func buildImage(t *testing.T, n int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "work.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("SETUP: %v", err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatalf("SETUP: begin: %v", err)
	}
	for i := 0; i < n; i++ {
		text := fmt.Sprintf("the valve rating is %d psi — chunk %d, padded so the image is a realistic size "+
			"rather than a single page of schema", 3000+i, i)
		if _, err := tx.Exec(
			`INSERT INTO corpus_chunk(id,doc_id,text,retrieval_text,provenance) VALUES(?,?,?,?,?)`,
			fmt.Sprintf("c%06d", i), "doc-1", text, text, "probe://p36",
		); err != nil {
			t.Fatalf("SETUP: insert %d: %v", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("SETUP: commit: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("SETUP: close: %v", err)
	}
	return path
}

// candidates are the plausible "is this image openable" probes, each run on a connection of its OWN.
// The verdict recorded is (detected, elapsed).
var candidates = []struct {
	name string
	run  func(path string) error
}{
	{"sql.Open ONLY (no statement)", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		return db.Close()
	}},
	{"db.Ping()", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		return db.Ping()
	}},
	{"PRAGMA schema_version", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var v int64
		return db.QueryRow(`PRAGMA schema_version`).Scan(&v)
	}},
	{"SELECT count(*) FROM sqlite_schema", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var n int64
		return db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&n)
	}},
	{"SELECT count(*) FROM corpus_chunk (a real table)", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var n int64
		return db.QueryRow(`SELECT count(*) FROM corpus_chunk`).Scan(&n)
	}},
	{"PRAGMA quick_check", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var s string
		if err := db.QueryRow(`PRAGMA quick_check`).Scan(&s); err != nil {
			return err
		}
		if s != "ok" {
			return fmt.Errorf("quick_check said %q", s)
		}
		return nil
	}},
	{"PRAGMA integrity_check", func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var s string
		if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&s); err != nil {
			return err
		}
		if s != "ok" {
			return fmt.Errorf("integrity_check said %q", s)
		}
		return nil
	}},
	{"knowledge.Open (the reference — what the next boot does)", func(path string) error {
		st, err := Open(path)
		if err != nil {
			return err
		}
		return st.Close()
	}},
}

// TestProbeP36Q1WhichStatementForcesTheParse — the anti-vacuity matrix, printed before any conclusion.
// A candidate is only a usable check if it is CLEAN on the healthy image AND errors on the forged one.
func TestProbeP36Q1WhichStatementForcesTheParse(t *testing.T) {
	t.Logf("%-52s | %-28s | %s", "candidate", "healthy image", "forged image (one row)")
	t.Logf("%s", "-----------------------------------------------------+------------------------------+-----------------------")
	for _, c := range candidates {
		healthy := buildImage(t, 200)
		hErr := c.run(healthy)

		forged := buildImage(t, 200)
		forgeMalformed(t, forged, "p36_probe")
		fErr := c.run(forged)

		t.Logf("%-52s | %-28s | %v", c.name, verdict(hErr), verdict(fErr))
	}
	t.Log("READ THE MATRIX, NOT A PASS: this test asserts nothing. It reports which statement a fix for " +
		"(P-a) would have to issue for the check to have run at all.")
}

// TestProbeP36Q5DoesTheCheckSPILL — the check runs on the mission's RAM scratch, microseconds before
// shredDBFiles. If opening the working DB to parse it CREATES sidecars (-wal, -shm, -journal), the fix for
// an availability finding has manufactured new mission plaintext on the durable side of this family's own
// TRACKB-SEAL boundary. Measured rather than assumed; ro/immutable are compared because they are the two
// knobs a fix would reach for.
func TestProbeP36Q5DoesTheCheckSpill(t *testing.T) {
	dsns := []string{
		"file:%s",
		"file:%s?mode=ro",
		"file:%s?mode=ro&immutable=1",
		"file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", // knowledge.Open's own DSN
	}
	for _, dsn := range dsns {
		path := buildImage(t, 200)
		before := siblings(t, path)
		db, err := sql.Open("sqlite", fmt.Sprintf(dsn, path))
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		var n int64
		qerr := db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&n)
		during := siblings(t, path)
		_ = db.Close()
		after := siblings(t, path)
		t.Logf("%-58s query=%v  during=%v  after-close=%v", dsn, verdict(qerr),
			added(before, during), added(before, after))
	}
}

func siblings(t *testing.T, path string) map[string]bool {
	t.Helper()
	ents, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	out := map[string]bool{}
	for _, e := range ents {
		out[e.Name()] = true
	}
	return out
}

func added(before, after map[string]bool) []string {
	var out []string
	for n := range after {
		if !before[n] {
			out = append(out, n)
		}
	}
	if out == nil {
		return []string{"(none)"}
	}
	return out
}

func verdict(err error) string {
	if err == nil {
		return "clean"
	}
	return "ERROR: " + p36short(err.Error())
}

func p36short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}

// TestProbeP36Q2WhatItCosts — (P-a) claims O(schema). Measured against the O(db) alternatives at three
// image sizes, so the reviewer can see which curve each candidate is on rather than take the claim.
func TestProbeP36Q2WhatItCosts(t *testing.T) {
	for _, n := range []int{200, 5000, 40000} {
		path := buildImage(t, n)
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		t.Logf("--- %d corpus rows, image %d bytes ---", n, fi.Size())
		for _, c := range candidates {
			// One warm run discarded (page cache), then the median of five.
			_ = c.run(path)
			var samples []time.Duration
			for i := 0; i < 5; i++ {
				start := time.Now()
				err := c.run(path)
				samples = append(samples, time.Since(start))
				if err != nil {
					t.Fatalf("%s on a HEALTHY image: %v", c.name, err)
				}
			}
			t.Logf("  %-52s %v", c.name, median(samples))
		}
	}
}

func median(d []time.Duration) time.Duration {
	for i := 1; i < len(d); i++ {
		for j := i; j > 0 && d[j] < d[j-1]; j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
	return d[len(d)/2]
}

// TestProbeP36Q3TheParseCertifiesADIFFERENTREADFROMTHESEAL — 🚨 the finding of this probe.
//
// Seal() is, in order:  pt := os.ReadFile(workPath)  →  envelopes  →  Encrypt(pt)  →  WriteFile(sealed).
// The obvious implementation of (P-a) inserts `parseCheck(s.workPath)` next to that ReadFile. That is a
// SECOND read of a path a concurrent writer owns, so the parse and the seal are claims about two different
// byte strings. Both directions measured, because they fail in opposite ways and only one of them is loud.
func TestProbeP36Q3TheParseCertifiesADifferentReadFromTheSeal(t *testing.T) {
	parse := func(path string) error {
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var n int64
		return db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&n)
	}

	t.Run("DIRECTION A — forged AFTER the read: a HEALTHY mission is refused (false denial)", func(t *testing.T) {
		path := buildImage(t, 200)
		pt, err := os.ReadFile(path) // Seal's line 886
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		forgeMalformed(t, path, "p36_after") // the writer, between the read and the check
		perr := parse(path)                  // the check a fix would add

		clean := imageIsOpenable(t, pt)
		t.Logf("bytes SEALED are openable: %v · the check on the PATH says: %v", clean, verdict(perr))
		t.Log("⇒ the seal would refuse (or report) over an image that is perfectly good. docs/00 §3: an " +
			"appliance that destroys its own data on a misread signal is worse than capture.")
	})

	t.Run("DIRECTION B — forged BEFORE the read, repaired AFTER: the BRICK IS SEALED and the check says clean", func(t *testing.T) {
		path := buildImage(t, 200)
		forgeMalformed(t, path, "p36_before")
		pt, err := os.ReadFile(path) // Seal's line 886 — reads the MALFORMED image
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		// The writer restores a good image at the same path, after the read and before the check.
		good := buildImage(t, 200)
		gb, err := os.ReadFile(good)
		if err != nil {
			t.Fatalf("read good: %v", err)
		}
		if err := os.WriteFile(path, gb, 0o600); err != nil {
			t.Fatalf("restore: %v", err)
		}
		perr := parse(path) // the check a fix would add — over bytes that are NOT the ones sealed

		sealedOK := imageIsOpenable(t, pt)
		t.Logf("bytes SEALED are openable: %v · the check on the PATH says: %v", sealedOK, verdict(perr))
		t.Log("⇒ 🚨 the permanent brick is sealed with the parse check GREEN. The check is defeated by the " +
			"same writer it was written against, and no arm that plants its forgery before Seal can see it.")
	})

	t.Run("CONTROL — the check over the BYTES, not the path", func(t *testing.T) {
		path := buildImage(t, 200)
		forgeMalformed(t, path, "p36_bytes")
		pt, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		t.Logf("bytes SEALED are openable: %v (a check that materialises pt and parses THAT cannot be raced)",
			imageIsOpenable(t, pt))
	})
}

// imageIsOpenable materialises a byte string and asks sqlite whether it will parse — the shape a
// race-free (P-a) has to take, and the thing being priced in Q4.
func imageIsOpenable(t *testing.T, pt []byte) bool {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), "check.db")
	if err := os.WriteFile(tmp, pt, 0o600); err != nil {
		t.Fatalf("materialise: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+tmp+"?mode=ro")
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	var n int64
	return db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&n) == nil
}

// TestProbeP36Q4WhatTheRaceFreeShapeCosts — the extra write+read of materialising pt, at three sizes,
// so (P-a)'s "O(schema)" claim can be compared against the shape that is actually sound.
func TestProbeP36Q4WhatTheRaceFreeShapeCosts(t *testing.T) {
	for _, n := range []int{200, 5000, 40000} {
		path := buildImage(t, n)
		pt, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		dir := t.TempDir()
		var samples []time.Duration
		for i := 0; i < 5; i++ {
			tmp := filepath.Join(dir, fmt.Sprintf("check%d.db", i))
			start := time.Now()
			if err := os.WriteFile(tmp, pt, 0o600); err != nil {
				t.Fatalf("materialise: %v", err)
			}
			db, oerr := sql.Open("sqlite", "file:"+tmp+"?mode=ro")
			if oerr != nil {
				t.Fatalf("open: %v", oerr)
			}
			var c int64
			if serr := db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&c); serr != nil {
				t.Fatalf("parse: %v", serr)
			}
			_ = db.Close()
			samples = append(samples, time.Since(start))
		}
		t.Logf("%6d rows, %8d bytes: materialise+parse median %v", n, len(pt), median(samples))
	}
}
