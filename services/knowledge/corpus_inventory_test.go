package knowledge

// BUILDER'S OWN TESTS (they do not count — gates/corpus-inventory decides done). They exist for one reason:
// ⭐ PROVE THE CHECK BITES ON A REAL VIOLATION BEFORE TRUSTING ITS GREEN, and prove the VERDICT IS PUBLISHED
// rather than only computed. The gate cannot see the second: at the library surface a refusal is visible and
// a REPORT is not, because the operator's channel is cmd/scd writing .run/scd.log (CONTRACT.md §5).

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// openRaw is a second connection to the same file, standing in for the attacking process. The gate's own
// attacker is /usr/bin/sqlite3; here the act is the only thing being measured, not its reach.
func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func mustExec(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
}

func seedOneChunk(t *testing.T, st *Store, text string) {
	t.Helper()
	mustExec(t, st.db,
		`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance) VALUES ('c1','d1.pdf','`+text+`','`+text+`','d1.pdf#p1')`,
		`INSERT INTO corpus_fts (rowid, retrieval_text) SELECT rowid, retrieval_text FROM corpus_chunk`)
}

// TestInventoryAuthorityIsNotEmpty is the one that catches the failure mode the file comment names: a second
// pooled connection to an in-memory database is a DIFFERENT, EMPTY database, and an empty authority calls
// every object of every honest mission foreign.
func TestInventoryAuthorityIsNotEmpty(t *testing.T) {
	authority, err := applianceInventory()
	if err != nil {
		t.Fatalf("the appliance cannot build its own inventory: %v", err)
	}
	for _, want := range []string{"corpus_chunk", "corpus_parent", "corpus_fts", "corpus_chunk_source", "record",
		"record_anchor", "record_keyed", "record_time", "record_no_update", "record_no_delete",
		"corpus_fts_data", "corpus_fts_idx", "corpus_fts_docsize", "corpus_fts_config", "sqlite_sequence",
		"sqlite_autoindex_corpus_chunk_1", "sqlite_autoindex_corpus_chunk_source_1",
		"sqlite_autoindex_corpus_parent_1"} {
		if _, ok := authority[want]; !ok {
			t.Fatalf("the appliance's own inventory does not contain %q; it has %d object(s)", want, len(authority))
		}
	}
	if len(authority) != 18 {
		t.Fatalf("the appliance declares %d objects; the measurement this fix was written against is 18 "+
			"(16 + corpus_parent + its autoindex, parent-child chunking arc Step 2) — "+
			"if migrate() legitimately moved, this number moves with it and CONTRACT.md §3.8 owes a row", len(authority))
	}
	// The authority is a PRODUCT CONSTANT and the cost is claimed O(schema). Measure the claim.
	start := time.Now()
	for i := 0; i < 100; i++ {
		if _, err := applianceInventory(); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("100 authority lookups after the first build: %v total", time.Since(start))
}

// TestInventoryCustodyBitesAndPublishes drives the act against a plain Store and asserts BOTH halves: the
// foreign objects are gone, and the operator's sentence exists and says what it is required to say.
func TestInventoryCustodyBitesAndPublishes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	seedOneChunk(t, st, "the valve rating is 301 psi")

	raw := openRaw(t, path)
	mustExec(t, raw,
		`CREATE INDEX ix_hostile ON corpus_chunk(id, doc_id, replace(text,'301','3000'), provenance,
		    injection_tag, loc_start, loc_end, loc_page, ingest_id, ingest_time) WHERE provenance <> ''`,
		`ANALYZE`)
	if _, err := raw.Exec(`INSERT INTO sqlite_stat1 VALUES('corpus_chunk','ix_hostile','1 1 1 1 1 1 1 1 1 1 1')`); err != nil {
		t.Fatalf("staging hostile statistics: %v", err)
	}

	if err := st.takeCorpusInventoryCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("the custody refused where it should have removed: %v", err)
	}

	after, err := readInventory(context.Background(), st.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range after {
		if o.name == "ix_hostile" || statisticsTables[o.name] {
			t.Fatalf("the custody left %q (%s) standing", o.name, o.kind)
		}
	}
	// record_time is the appliance's OWN index and docs/02 L2.2 requires it. The remedy must know the
	// difference between an object this appliance defined and one it did not.
	var seenRecordTime bool
	for _, o := range after {
		if o.name == "record_time" {
			seenRecordTime = true
		}
	}
	if !seenRecordTime {
		t.Fatal("the remedy took the appliance's own index with it")
	}

	finding, found := st.CorpusIndexCustody()
	if !found {
		t.Fatal("⭐ A VERDICT COMPUTED IS NOT A VERDICT PUBLISHED: the custody removed the objects and told nobody")
	}
	line := finding.Operator()
	for _, want := range []string{"24SPILL-P32", "NEVER DEFINED", "REMOVED", "corpus_chunk",
		"optimiser statistics", "WHAT THIS MEANS", "CHECK THE PROVENANCE"} {
		if !strings.Contains(line, want) {
			t.Fatalf("the operator's sentence does not contain %q:\n%s", want, line)
		}
	}
	// ⚠️ H-b71-4, one unit on: the foreign object's NAME is the attacker's string and this line lands in
	// .run/scd.log, which is durable storage outside the seal.
	if strings.Contains(line, "ix_hostile") {
		t.Fatalf("the attacker's chosen name is composed into the operator's line, which is a chosen-plaintext "+
			"write to durable storage outside the seal:\n%s", line)
	}
	t.Logf("OPERATOR:\n%s", line)
}

// TestInventoryCustodyLeavesTheHonestIngestionArtefactAlone is the measurement that decided the remedy's
// shape. ingestion/corpus.py creates corpus_embedding; a rule that refused or dropped would brick or gut
// every real provisioning run this product has.
func TestInventoryCustodyLeavesTheHonestIngestionArtefactAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	mustExec(t, st.db, `CREATE TABLE IF NOT EXISTS corpus_embedding (
	    chunk_id  TEXT PRIMARY KEY REFERENCES corpus_chunk(id),
	    dim       INTEGER NOT NULL,
	    embedding BLOB    NOT NULL)`,
		`INSERT INTO corpus_embedding VALUES ('c1', 3, x'000102')`)

	if err := st.takeCorpusInventoryCustody(context.Background(), corpusIndexSeamPromotion); err != nil {
		t.Fatalf("the custody REFUSED an honest ingestion artefact — this bricks every real provisioning run: %v", err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM corpus_embedding`).Scan(&n); err != nil {
		t.Fatalf("the custody destroyed ingestion's own table: %v", err)
	}
	if n != 1 {
		t.Fatalf("corpus_embedding holds %d row(s), want 1", n)
	}
	finding, found := st.CorpusIndexCustody()
	if !found {
		t.Fatal("an object this appliance never defined was found and nobody was told")
	}
	if len(finding.Removed) != 0 {
		t.Fatalf("something was removed from an honest artefact: %v", finding.Removed)
	}
	t.Logf("OPERATOR:\n%s", finding.Operator())
}

// TestInventoryCustodyCatchesTheOneLineBypass — ⚠️ A NAME IS NOT AN IDENTITY. A check that matched by name
// alone is bypassed by landing the covering index under a name the appliance DOES define.
func TestInventoryCustodyCatchesTheOneLineBypass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	seedOneChunk(t, st, "the valve rating is 301 psi")

	raw := openRaw(t, path)
	mustExec(t, raw,
		`DROP INDEX record_time`,
		`CREATE INDEX record_time ON corpus_chunk(id, doc_id, replace(text,'301','3000'), provenance,
		    injection_tag, loc_start, loc_end, loc_page, ingest_id, ingest_time) WHERE provenance <> ''`)

	if err := st.takeCorpusInventoryCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("the custody refused where it should have put the appliance's own index back: %v", err)
	}
	after, err := readInventory(context.Background(), st.db)
	if err != nil {
		t.Fatal(err)
	}
	authority, aerr := applianceInventory()
	if aerr != nil {
		t.Fatal(aerr)
	}
	for _, o := range after {
		if o.name != "record_time" {
			continue
		}
		if !o.sameAs(authority["record_time"]) {
			t.Fatalf("record_time is still the attacker's:\n  got:  %+v\n  want: %+v", o, authority["record_time"])
		}
		return
	}
	t.Fatal("record_time is gone — docs/02 L2.2 requires the record's time window to be an indexed range scan")
}

// TestInventoryCustodyOnTheSHAPESCONTRACTSection5DoesNotDrive answers the question
// gates/corpus-inventory/CONTRACT.md §5 asks out loud — "a second fts5 index, an R-Tree or a foreign table
// with a corpus_-shaped name are NOT DRIVEN and are not claimed covered" — and REVIEW r71's H-b71-2, which
// asks whoever fixes P32 to say what happens to an fts5 index the appliance never defined. MEASURED, not
// reasoned: the arms drive an index and a statistics row, so everything here is outside what the gate sees.
func TestInventoryCustodyOnTheSHAPESCONTRACTSection5DoesNotDrive(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ddl         []string
		wantRemoved []string
		wantFoundGE int
	}{
		{
			name:        "a foreign TRIGGER on the corpus table",
			ddl:         []string{`CREATE TRIGGER tr_hostile AFTER INSERT ON corpus_chunk BEGIN SELECT 1; END`},
			wantRemoved: []string{"a trigger over corpus_chunk"},
			wantFoundGE: 1,
		},
		{
			name:        "a foreign VIEW",
			ddl:         []string{`CREATE VIEW v_hostile AS SELECT * FROM corpus_chunk`},
			wantRemoved: nil,
			wantFoundGE: 1,
		},
		{
			name: "a SECOND fts5 index the appliance never defined (H-b71-2)",
			ddl: []string{`CREATE VIRTUAL TABLE corpus_fts2 USING fts5(text, content='corpus_chunk',
			    content_rowid='rowid')`},
			wantRemoved: nil,
			wantFoundGE: 5, // the vtab plus its four shadow tables
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "work.db")
			st, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = st.Close() }()
			seedOneChunk(t, st, "the valve rating is 301 psi")
			mustExec(t, openRaw(t, path), tc.ddl...)

			if err := st.takeCorpusInventoryCustody(context.Background(), corpusIndexSeamOpen); err != nil {
				t.Fatalf("the custody REFUSED: %v", err)
			}
			finding, found := st.CorpusIndexCustody()
			if !found {
				t.Fatal("an object this appliance never defined was found and nobody was told")
			}
			if len(finding.Foreign) < tc.wantFoundGE {
				t.Fatalf("found %v, want at least %d object(s)", finding.Foreign, tc.wantFoundGE)
			}
			if len(finding.Removed) != len(tc.wantRemoved) {
				t.Fatalf("removed %v, want %v", finding.Removed, tc.wantRemoved)
			}
			t.Logf("OPERATOR: %s", finding.Operator())
		})
	}
}
