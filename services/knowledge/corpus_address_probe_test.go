package knowledge

// BUILDER'S OWN PROBE for 24SPILL-P34 (gates/corpus-address). These are MY tests and they do not count —
// gates/ decides done. They exist because "measure the mutation, never reason it" applies to the DOORS a
// finding has as much as to the finding: gates/corpus-address drives ONE of them, CONTRACT.md §6.3 obliges
// the report to answer for the others, and H-r73-1 names a second one the unit deliberately does not reach.
//
// Each case runs the appliance's own custody over a store a separate writer has added ONE object to, and
// records whether the appliance can carry on. A door is a BRICK if the custody returns an error, because
// both boot seams (seal_corpus.go:397, sealed_open.go:198) turn that into a refused OpenSealed on bytes that
// never change again.

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

type doorProbe struct {
	name    string
	plant   []string // executed by a raw connection, as a writer on the mission's scratch would
	custody func(s *Store, ctx context.Context) error
}

func inventoryCustody(s *Store, ctx context.Context) error {
	return s.takeCorpusInventoryCustody(ctx, "probe")
}

func indexCustody(s *Store, ctx context.Context) error {
	return s.takeCorpusIndexCustody(ctx, "probe")
}

// TestProbeAddressDoors walks every route by which an object's NAME or KIND makes this appliance refuse.
func TestProbeAddressDoors(t *testing.T) {
	probes := []doorProbe{
		{
			name:    "door 1 — an INDEX over an appliance table under a name safeIdentifier rejects (24SPILL-P34 as filed)",
			plant:   []string{`CREATE INDEX "ix-p34-probe" ON corpus_chunk(id, doc_id, text)`},
			custody: inventoryCustody,
		},
		{
			name:    "door 1' — the same, under a name that is also a STATEMENT",
			plant:   []string{`CREATE INDEX "ix""; DROP TABLE corpus_chunk; --" ON corpus_chunk(id, doc_id, text)`},
			custody: inventoryCustody,
		},
		{
			name: "door 2 — H-r73-1: a VIEW under a name removable() admits by NAME, so removeForeignObject's default: is reached",
			plant: []string{
				`PRAGMA writable_schema=ON`,
				`INSERT INTO sqlite_schema(type,name,tbl_name,rootpage,sql) VALUES('view','sqlite_stat1','sqlite_stat1',0,'CREATE VIEW sqlite_stat1 AS SELECT 1 AS x')`,
				`PRAGMA writable_schema=RESET`,
			},
			custody: inventoryCustody,
		},
		{
			name:    "door 3 — an fts5 VIRTUAL TABLE under a name safeIdentifier rejects (fts5Tables' refusal)",
			plant:   []string{`CREATE VIRTUAL TABLE "fts-p34-probe" USING fts5(text)`},
			custody: indexCustody,
		},
		{
			name:    "door 4 — an ordinary TRIGGER over an appliance table under an unaddressable name",
			plant:   []string{`CREATE TRIGGER "tg-p34-probe" AFTER INSERT ON corpus_chunk BEGIN SELECT 1; END`},
			custody: inventoryCustody,
		},
		{
			name:    "control — the SAME index one character apart, under a name the remedy can spell",
			plant:   []string{`CREATE INDEX "ix_p34_probe" ON corpus_chunk(id, doc_id, text)`},
			custody: inventoryCustody,
		},
		{
			name:    "control — a foreign TABLE out of the removable class, unaddressable name (must be LEFT STANDING)",
			plant:   []string{`CREATE TABLE "corpus-embedding"(chunk_id TEXT PRIMARY KEY, vec BLOB)`},
			custody: inventoryCustody,
		},
	}

	for _, p := range probes {
		p := p
		t.Run(p.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "probe.db")
			s, err := Open(path)
			if err != nil {
				t.Fatalf("SETUP: %v", err)
			}
			defer func() { _ = s.Close() }()

			raw, oerr := sql.Open("sqlite", "file:"+path)
			if oerr != nil {
				t.Fatalf("SETUP: raw open: %v", oerr)
			}
			for _, stmt := range p.plant {
				if _, eerr := raw.Exec(stmt); eerr != nil {
					t.Fatalf("SETUP: the plant did not land (%s): %v", stmt, eerr)
				}
			}
			_ = raw.Close()

			cerr := p.custody(s, context.Background())
			if cerr != nil {
				t.Logf("BRICK: the custody REFUSED, so both boot seams refuse and the mission never opens again:\n    %v", cerr)
			} else {
				t.Logf("SURVIVES: the custody carried on.")
			}

			// What is left standing, and does the corpus still exist?
			after, aerr := readInventory(context.Background(), s.db)
			if aerr != nil {
				t.Fatalf("reading the inventory back: %v", aerr)
			}
			var names []string
			for _, o := range after {
				names = append(names, o.kind+":"+o.name)
			}
			t.Logf("    inventory after: %v", names)

			var chunks int
			if qerr := s.db.QueryRow(`SELECT count(*) FROM corpus_chunk`).Scan(&chunks); qerr != nil {
				t.Logf("    🚨 corpus_chunk IS GONE: %v", qerr)
			} else {
				t.Logf("    corpus_chunk rows: %d", chunks)
			}
		})
	}
}
