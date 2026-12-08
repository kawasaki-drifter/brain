package knowledge

// BUILDER'S OWN PROBE, second half — door 2 (H-r73-1) after the fix, at the seam that decides permanence.
//
// TestProbeAddressDoors runs the custody on a store this process ALREADY HAD OPEN. That is the LIVE seam
// (24SPILL-P33's), and it is not where "permanent" is decided: the boot seams open the file fresh. A row
// forged straight into sqlite_schema under `PRAGMA writable_schema=ON` does NOT bump the schema cookie, so a
// connection that parsed the schema BEFORE the forgery never learns the object exists — and `DROP … IF
// EXISTS` is then a no-op over a name readInventory can see, because readInventory reads sqlite_schema as a
// TABLE and the DROP resolves through the connection's PARSED schema. verifyInventoryRemedy catches that
// (⭐ A REPAIR THAT DOES NOT VERIFY IS A HOPE, earning its keep) and turns it into a refusal.
//
// So the question this probe answers, by measurement rather than by argument: does that refusal SURVIVE A
// BOOT? gates/corpus-address's verdict is "is the mission still openable", and a refusal that ends at the
// next boot is a different animal from one that does not.

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestProbeForgedSchemaRowAcrossABoot(t *testing.T) {
	plants := map[string][]string{
		"a VIEW forged as sqlite_stat1 (H-r73-1's object)": {
			`PRAGMA writable_schema=ON`,
			`INSERT INTO sqlite_schema(type,name,tbl_name,rootpage,sql) VALUES('view','sqlite_stat1','sqlite_stat1',0,'CREATE VIEW sqlite_stat1 AS SELECT 1 AS x')`,
			`PRAGMA writable_schema=RESET`,
		},
		"an INDEX created normally under an unaddressable name (the cookie moves)": {
			`CREATE INDEX "ix-p34-boot" ON corpus_chunk(id, doc_id, text)`,
		},
	}

	for label, plant := range plants {
		t.Run(label, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "probe.db")
			s, err := Open(path)
			if err != nil {
				t.Fatalf("SETUP: %v", err)
			}

			raw, oerr := sql.Open("sqlite", "file:"+path)
			if oerr != nil {
				t.Fatalf("SETUP: raw open: %v", oerr)
			}
			for _, stmt := range plant {
				if _, eerr := raw.Exec(stmt); eerr != nil {
					t.Fatalf("SETUP: the plant did not land (%s): %v", stmt, eerr)
				}
			}
			_ = raw.Close()

			live := s.takeCorpusInventoryCustody(context.Background(), "live")
			t.Logf("LIVE seam (a handle that parsed the schema BEFORE the plant): %v", live)
			_ = s.Close()

			// THE BOOT. A fresh process's connection parses the schema for the first time.
			s2, oerr2 := Open(path)
			if oerr2 != nil {
				t.Fatalf("the reopen itself failed: %v", oerr2)
			}
			defer func() { _ = s2.Close() }()
			boot := s2.takeCorpusInventoryCustody(context.Background(), "boot")
			if boot != nil {
				t.Logf("🚨 BOOT seam: STILL REFUSED — this is a permanent denial: %v", boot)
			} else {
				t.Logf("BOOT seam: the mission opens. Whatever the live handle could not do, the boot did.")
			}

			after, aerr := readInventory(context.Background(), s2.db)
			if aerr != nil {
				t.Fatalf("reading the inventory back: %v", aerr)
			}
			var names []string
			for _, o := range after {
				names = append(names, o.kind+":"+o.name)
			}
			t.Logf("    inventory after the boot: %v", names)

			// And the boot after that, because permanent is a claim about the second one.
			_ = s2.Close()
			s3, oerr3 := Open(path)
			if oerr3 != nil {
				t.Fatalf("the second reopen failed: %v", oerr3)
			}
			defer func() { _ = s3.Close() }()
			t.Logf("THE BOOT AFTER THAT: %v", s3.takeCorpusInventoryCustody(context.Background(), "boot2"))
		})
	}
}
