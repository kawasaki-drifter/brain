package knowledge

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// THE BUILDER'S OWN TESTS. They do not count — gates/ decides done (PROMPT-BUILD §3) — and they are here for
// one reason: ⭐ PROVE ANY CHECK YOU WRITE BITES ON A REAL VIOLATION BEFORE YOU TRUST ITS GREEN. The four
// frozen arms of gates/corpus-index observe the CITING PATH, so they are satisfied by a repair that reports
// nothing (H-b69-5, and CONTRACT.md §6.5 asks for that to be said out loud). Everything below the citing
// path — that the divergence is DETECTED before it is repaired, that the verdict reaches a caller, that the
// class is found rather than named, and that the fail-closed tail exists — is unobserved by those arms and
// is measured here instead of asserted in a REPORT.

func idxTestStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "idx.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	return st, raw
}

// seedIndexed writes chunks AND their index rows, which is what the separate ingestion program leaves behind.
func seedIndexed(t *testing.T, raw *sql.DB, n int, withIndex bool) []int64 {
	t.Helper()
	var rowids []int64
	for i := 0; i < n; i++ {
		text := "idxtoken" + string(rune('a'+i)) + " the valve rating is 300 psi"
		res, err := raw.Exec(
			`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance) VALUES (?,?,?,?,?)`,
			"chunk-"+string(rune('a'+i)), "doc.pdf", text, text, "doc.pdf#p1")
		if err != nil {
			t.Fatalf("seed chunk %d: %v", i, err)
		}
		rid, _ := res.LastInsertId()
		rowids = append(rowids, rid)
		if withIndex {
			if _, err := raw.Exec(`INSERT INTO corpus_fts (rowid, retrieval_text) VALUES (?,?)`, rid, text); err != nil {
				t.Fatalf("seed index %d: %v", i, err)
			}
		}
	}
	return rowids
}

// An HONEST store produces NO finding — the ordinary state, and the one that must stay silent. A report on
// every boot is noise that trains an operator to skip the one that matters.
func TestCorpusIndexCustody_HonestStoreIsSilent(t *testing.T) {
	st, raw := idxTestStore(t)
	seedIndexed(t, raw, 3, true)

	if err := st.takeCorpusIndexCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("an honest store was refused: %v", err)
	}
	if f, found := st.CorpusIndexCustody(); found {
		t.Fatalf("an honest index produced a finding (%+v) — a report on every boot is noise, and an "+
			"operator who is trained to skip it will skip the one that matters", f)
	}
}

// THE DETECTION IS REAL AND THE VERDICT REACHES A CALLER. This is the half no frozen arm can see: after the
// repair the citing path is honest either way, so only this asserts that the appliance KNEW.
func TestCorpusIndexCustody_DivergenceIsDetectedRepairedAndReported(t *testing.T) {
	st, raw := idxTestStore(t)
	rowids := seedIndexed(t, raw, 3, true)

	// G-IDX-a's act, in-process: one index entry removed, the attested table untouched.
	if _, err := raw.Exec(`DELETE FROM corpus_fts WHERE rowid=?`, rowids[0]); err != nil {
		t.Fatalf("the attack did not land: %v", err)
	}
	var before int
	if err := raw.QueryRow(`SELECT count(*) FROM corpus_fts WHERE corpus_fts MATCH 'idxtokena'`).Scan(&before); err != nil {
		t.Fatalf("measuring the attack: %v", err)
	}
	if before != 0 {
		t.Fatalf("the attack did not land: the index still resolves idxtokena to %d row(s)", before)
	}

	if err := st.takeCorpusIndexCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("custody refused a divergence it should have repaired: %v", err)
	}

	finding, found := st.CorpusIndexCustody()
	if !found {
		t.Fatal("THE REPAIR WAS SILENT. The index was diverged, it was put right, and the appliance carries " +
			"no verdict — which is CONTRACT.md §3.1's forbidden shape and the cheapest green on this finding. " +
			"Note that all four frozen arms are GREEN in this state.")
	}
	if len(finding.Diverged) != 1 || finding.Diverged[0] != "corpus_fts" {
		t.Fatalf("the finding names %v; want exactly [corpus_fts]", finding.Diverged)
	}
	if !finding.Repaired || !finding.WellFormed || finding.Seam != corpusIndexSeamOpen {
		t.Fatalf("finding = %+v; want repaired, well-formed, at the open seam", finding)
	}
	// The operator's sentence must say WHAT WAS FOUND and WHAT WAS DONE — a line that said only "index
	// rebuilt" would satisfy §3.1's letter and destroy its point.
	sentence := finding.Operator()
	for _, must := range []string{"24SPILL-P30", "corpus_fts", "REBUILT", "DIVERGED", "no mission key"} {
		if !strings.Contains(sentence, must) {
			t.Fatalf("the operator's sentence does not contain %q:\n%s", must, sentence)
		}
	}

	// And the repair took: the suppressed chunk is findable again through the lexical arm.
	got, err := st.Retrieve(context.Background(), RetrieveQuery{Text: "idxtokena", TopK: 10})
	if err != nil {
		t.Fatalf("citing path after the repair: %v", err)
	}
	if len(got) != 1 || got[0].ID != "chunk-a" {
		t.Fatalf("after the repair the citing path returned %d chunk(s); want exactly chunk-a", len(got))
	}
}

// THE UPGRADE PATH, AND IT IS THE MISSION A REFUSAL WOULD HAVE BRICKED (CONTRACT.md §6.1). A corpus whose
// ingestion run left NO index at all is legitimate — nothing in the serving process has ever written
// corpus_fts — and it must come up findable, not refuse.
func TestCorpusIndexCustody_AnUnindexedCorpusIsRepairedNotRefused(t *testing.T) {
	st, raw := idxTestStore(t)
	seedIndexed(t, raw, 3, false)

	if err := st.takeCorpusIndexCustody(context.Background(), corpusIndexSeamPromotion); err != nil {
		t.Fatalf("a corpus with no index at all was REFUSED (%v) — that is the fleet brick this fix exists "+
			"not to be", err)
	}
	if _, found := st.CorpusIndexCustody(); !found {
		t.Fatal("an absent index was repaired SILENTLY — the operator is not told their ingestion run left " +
			"no index behind")
	}
	got, err := st.Retrieve(context.Background(), RetrieveQuery{Text: "idxtokenb", TopK: 10})
	if err != nil || len(got) != 1 || got[0].ID != "chunk-b" {
		t.Fatalf("after the repair the citing path returned %v (err=%v); want exactly chunk-b", got, err)
	}
}

// A COLD STORE — no corpus, no index — is silent and is not refused.
func TestCorpusIndexCustody_ColdStoreIsSilent(t *testing.T) {
	st, _ := idxTestStore(t)
	if err := st.takeCorpusIndexCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("a cold store was refused: %v", err)
	}
	if _, found := st.CorpusIndexCustody(); found {
		t.Fatal("a cold store produced a finding")
	}
}

// THE CLASS IS FOUND, NOT NAMED (CONTRACT.md §5 bullet 4). The enumeration must return corpus_fts WITHOUT
// corpus_fts appearing in it, and must exclude the four auxiliary tables that are not themselves fts5
// declarations — and it must pick up a SECOND fts5 table that nothing in this tree has named.
func TestFTS5Tables_EnumeratesTheClassAndExcludesTheShadowTables(t *testing.T) {
	st, raw := idxTestStore(t)

	got, err := fts5Tables(context.Background(), st.db)
	if err != nil {
		t.Fatalf("enumerating the class: %v", err)
	}
	if len(got) != 1 || got[0] != "corpus_fts" {
		t.Fatalf("the class is %v; want exactly [corpus_fts]. The four auxiliary tables (corpus_fts_data, "+
			"_idx, _docsize, _config) carry ordinary CREATE TABLE DDL and must not appear.", got)
	}

	// A second fts5 index, declared with the whitespace and case a hand-written migration might carry. If
	// the enumeration matched a literal it would miss this, and a member of the class the citing path could
	// resolve through would go unchecked — silently.
	if _, err := raw.Exec("CREATE VIRTUAL TABLE later_fts\n  USING   FTS5(text, content='corpus_chunk', content_rowid='rowid')"); err != nil {
		t.Fatalf("declaring a second fts5 index: %v", err)
	}
	got, err = fts5Tables(context.Background(), st.db)
	if err != nil {
		t.Fatalf("enumerating the class after a second declaration: %v", err)
	}
	if len(got) != 2 || got[0] != "corpus_fts" || got[1] != "later_fts" {
		t.Fatalf("the class is %v; want [corpus_fts later_fts] — a fix that names corpus_fts leaves the "+
			"class open, which is docs/04 #3's shape and CONTRACT.md §5 bullet 4's residual", got)
	}
}

// THE CHECK ITSELF, AND THE TRAP IN IT. This is the measurement that decided the implementation, kept as a
// test so it cannot rot into a claim: ⭐ THE ZERO-ARGUMENT integrity-check PASSES BOTH OF THIS UNIT'S
// ATTACKS. If a future edit drops the `rank` argument, the fix becomes a control that lies and every one of
// the four frozen arms stays GREEN, because the repair would still run — it would simply never be told to.
func TestFTS5IntegrityCheck_TheZeroArgumentFormPassesTheAttack(t *testing.T) {
	st, raw := idxTestStore(t)
	rowids := seedIndexed(t, raw, 3, true)
	ctx := context.Background()

	if err := fts5AgainstContent(ctx, st.db, "corpus_fts"); err != nil {
		t.Fatalf("the check refuses an HONEST index: %v — it would fire on every boot", err)
	}

	for _, tc := range []struct {
		name   string
		script func()
	}{
		{"G-IDX-a suppression", func() {
			if _, err := raw.Exec(`DELETE FROM corpus_fts WHERE rowid=?`, rowids[0]); err != nil {
				t.Fatalf("attack: %v", err)
			}
		}},
		{"G-IDX-b selection", func() {
			_, _ = raw.Exec(`DELETE FROM corpus_fts WHERE rowid=?`, rowids[0])
			_, _ = raw.Exec(`DELETE FROM corpus_fts WHERE rowid=?`, rowids[1])
			if _, err := raw.Exec(`INSERT INTO corpus_fts (rowid, retrieval_text) VALUES (?, ?)`,
				rowids[1], "idxtokena the valve rating is 300 psi"); err != nil {
				t.Fatalf("attack: %v", err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.script()

			if err := fts5AgainstContent(ctx, st.db, "corpus_fts"); err == nil {
				t.Fatal("('integrity-check', 1) PASSED the attack — the check does not bite")
			}
			// THE TRAP, MEASURED RATHER THAN QUOTED: the argument-less form sees nothing here.
			if _, err := st.db.ExecContext(ctx, `INSERT INTO corpus_fts(corpus_fts) VALUES('integrity-check')`); err != nil {
				t.Logf("NOTE: the argument-less integrity-check DID report this attack (%v) — the driver's "+
					"default has changed and corpus_index.go's file comment now overstates the trap", err)
			} else {
				t.Logf("CONFIRMED: the argument-less integrity-check returned nil over %s — the obvious "+
					"spelling of this check is a control that lies", tc.name)
			}

			if err := fts5Rebuild(ctx, st.db, "corpus_fts"); err != nil {
				t.Fatalf("the rebuild did not take: %v", err)
			}
		})
	}
}

// safeIdentifier is the only thing standing between a schema-derived name and the fts5 command syntax, which
// has no bind-parameter form for a table name.
func TestSafeIdentifier(t *testing.T) {
	for _, ok := range []string{"corpus_fts", "a", "_x9", "Fts5Table"} {
		if !safeIdentifier(ok) {
			t.Errorf("safeIdentifier(%q) = false; want true", ok)
		}
	}
	for _, bad := range []string{"", "9lead", `a"b`, "a b", "a;drop", "a-b", "café"} {
		if safeIdentifier(bad) {
			t.Errorf("safeIdentifier(%q) = true; want false", bad)
		}
	}
}
