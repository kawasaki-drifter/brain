package knowledge

// BUILDER'S OWN PROBE, third half — gates/corpus-address/CONTRACT.md §6.4:
//
//	"Say what happens to a mission ALREADY SEALED with such an object in it. Every box in the field that
//	 was attacked before this fix ships is in that state, and a fix that only prevents new ones has not
//	 answered docs/00 §3."
//
// ⚠️ AND THE GATE DOES NOT ANSWER IT, WHICH IS WHY THIS EXISTS. G-ADR-a and G-ADR-b plant the object and then
// call the citing path, so 24SPILL-P33's READ SEAM removes it before Close is ever reached — what those arms
// seal is a mission that has already been cleaned. The field box is the other case: attacked while nobody
// asked it anything, sealed with the object INSIDE the ciphertext, and then upgraded.
//
// So this plants and seals with NO read in between, and opens the artefact with the fixed binary.

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sealedFixture(t *testing.T, tag string) (path string, dek, anchor []byte) {
	t.Helper()
	id := "adr-sealed-" + tag
	sum := sha256.Sum256([]byte("sc-mission:" + id))
	ah := sha256.Sum256([]byte("sc-anchor:" + id))
	return filepath.Join(t.TempDir(), "store.db"), sum[:], ah[:]
}

func plantViaSqlite3(t *testing.T, db string, stmts ...string) {
	t.Helper()
	const bin = "/usr/bin/sqlite3"
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("%s is unavailable (%v); this probe's writer is a SEPARATE PROCESS by construction", bin, err)
	}
	cmd := exec.Command(bin, db)
	cmd.Stdin = strings.NewReader(".timeout 10000\n" + strings.Join(stmts, ";\n") + ";\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the writer failed against %s: %v\n%s", db, err, out)
	}
}

func liveWorkDB(t *testing.T, ss *SealedStore) string {
	t.Helper()
	for _, n := range []string{"work.db", "work.reopen.db"} {
		p := filepath.Join(ss.WorkingDir(), n)
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	t.Fatalf("no working DB under %s", ss.WorkingDir())
	return ""
}

// TestProbeAMissionSEALEDWithTheObjectStillInside is the field box. The object goes in, nothing reads, the
// mission seals, and the artefact is opened again — twice, because "permanent" is a claim about the second.
func TestProbeAMissionSEALEDWithTheObjectStillInside(t *testing.T) {
	for _, name := range []string{"ix-p34-field", `ix"; DROP TABLE corpus_chunk; --`, "ix_p34_field"} {
		t.Run(name, func(t *testing.T) {
			path, dek, anchor := sealedFixture(t, "f")
			id := "adr-sealed-f"

			ss, err := OpenSealed(path, dek, id, 64)
			if err != nil {
				t.Fatalf("SETUP: first provision: %v", err)
			}
			if aerr := ss.InstallAnchorKey(anchor); aerr != nil {
				t.Fatalf("SETUP: anchor: %v", aerr)
			}
			// The corpus arrives the way the product's corpus really arrives — a staged sqlite file promoted
			// through ReopenCorpus. An out-of-band INSERT would trip 24SPILL-P28's digest and this probe
			// would be measuring THAT finding instead (measured: it does, first draft).
			staged := filepath.Join(t.TempDir(), "staged.db")
			st, serr := Open(staged)
			if serr != nil {
				t.Fatalf("SETUP: staging: %v", serr)
			}
			if _, ierr := st.db.Exec(
				`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, loc_start, loc_end, ingest_id, ingest_time)
				 VALUES ('c1','d1.pdf','the valve rating is 300 psi','the valve rating is 300 psi','d1.pdf#p1',0,27,'ing-1','2026-08-10T00:00:00Z')`); ierr != nil {
				t.Fatalf("SETUP: staging a chunk: %v", ierr)
			}
			if _, ferr := st.db.Exec(`INSERT INTO corpus_fts (rowid, retrieval_text) VALUES (1, 'the valve rating is 300 psi')`); ferr != nil {
				t.Fatalf("SETUP: indexing the staged chunk: %v", ferr)
			}
			if cerr := st.Close(); cerr != nil {
				t.Fatalf("SETUP: closing the staged corpus: %v", cerr)
			}
			if _, perr := ss.ReopenCorpus(staged); perr != nil {
				t.Fatalf("SETUP: promoting through the product's own route: %v", perr)
			}

			work := liveWorkDB(t, ss)

			// ⭐ THE PLANT, AND THEN NOTHING. No Retrieve, so 24SPILL-P33's read seam never fires and the
			// object is still standing when the mission seals.
			plantViaSqlite3(t, work, `CREATE INDEX `+quoteIdentifier(name)+` ON corpus_chunk(id, doc_id, text)`)

			if cerr := ss.Close(); cerr != nil {
				t.Fatalf("Close (seals the working DB back to ciphertext) was refused: %v", cerr)
			}
			t.Logf("the mission SEALED with %q standing inside it (Close: <nil>).", name)

			for _, boot := range []string{"BOOT 2", "BOOT 3"} {
				ss2, oerr := OpenSealed(path, dek, id, 64)
				if oerr != nil {
					t.Fatalf("🚨 %s: THE SEALED MISSION WILL NOT OPEN. A box attacked before this fix shipped is "+
						"still bricked after it: %v", boot, oerr)
				}
				if aerr := ss2.InstallAnchorKey(anchor); aerr != nil {
					t.Fatalf("%s: anchor: %v", boot, aerr)
				}
				got, rerr := ss2.Store.Retrieve(context.Background(), RetrieveQuery{TopK: 50})
				if rerr != nil {
					t.Fatalf("%s: the mission opened and then refused to answer: %v", boot, rerr)
				}
				if len(got) != 1 || got[0].Text != "the valve rating is 300 psi" {
					t.Fatalf("%s: the library arm served %d chunk(s) %v; the corpus did not survive the remedy",
						boot, len(got), got)
				}
				if f, ok := ss2.Store.CorpusIndexCustody(); ok {
					t.Logf("%s: opened, served the ingested text, and said so — seam=%q foreign=%v removed=%v",
						boot, f.Seam, f.Foreign, f.Removed)
				} else {
					t.Logf("%s: opened and served the ingested text; nothing foreign was found (already removed).", boot)
				}
				if cerr := ss2.Close(); cerr != nil {
					t.Fatalf("%s: Close: %v", boot, cerr)
				}
			}
		})
	}
}
