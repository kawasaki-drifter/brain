package knowledge

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// THE BUILDER'S OWN TESTS. They do not count — gates/ decides done (PROMPT-BUILD §3) — and they exist for
// one reason: ⭐ PROVE ANY CHECK YOU WRITE BITES ON A REAL VIOLATION BEFORE YOU TRUST ITS GREEN.
//
// The four frozen arms of gates/corpus-schema observe the CITING PATH after a seal cycle. Everything under
// it — that the appliance's constant is genuinely what sqlite stores, that an honest store is not touched,
// that the DETECTION happens before the repair, that the repair reads corpus_chunk and never the table the
// found declaration named, and that the verdict reaches a caller — is unobserved by those arms and is
// measured here rather than asserted in a REPORT.

// ⭐ MEASURE THE MUTATION, NEVER REASON IT. This is the one test that would catch the whole fix being built
// on a false premise: corpus_schema.go's comment claims sqlite stores the migrate() statement back without
// `IF NOT EXISTS` and that canonicalDeclaration therefore round-trips. If that is wrong on this driver, the
// appliance re-declares corpus_fts on EVERY boot of EVERY honest mission, which is a silent, permanent,
// O(corpus) rebuild plus a log line that cries wolf every morning.
func TestCorpusSchema_TheAppliancesConstantIsWhatSqliteActuallyStores(t *testing.T) {
	st, raw := idxTestStore(t)
	_ = st

	var stored string
	if err := raw.QueryRow(`SELECT sql FROM sqlite_schema WHERE name = ?`, corpusIndexName).Scan(&stored); err != nil {
		t.Fatalf("reading the declaration knowledge.Open just created: %v", err)
	}
	t.Logf("sqlite stores:      %s", stored)
	t.Logf("the appliance says: %s", corpusIndexDDL)

	if canonicalDeclaration(stored) != canonicalDeclaration(corpusIndexDDL) {
		t.Fatalf("THE AUTHORITY AND THE SCHEMA DISAGREE ON AN UNTOUCHED, FRESHLY CREATED STORE.\n"+
			"  stored:    %q\n  canonical: %q\n  constant:  %q\n  canonical: %q\n"+
			"Every honest mission on this box would be re-declared and rebuilt at every boot.",
			stored, canonicalDeclaration(stored), corpusIndexDDL, canonicalDeclaration(corpusIndexDDL))
	}
}

// The normaliser, on the differences it must forgive and the ones it must not.
func TestCorpusSchema_CanonicalDeclarationForgivesSpellingAndNotSubstance(t *testing.T) {
	base := canonicalDeclaration(corpusIndexDDL)

	same := map[string]string{
		"as sqlite stores it (no IF NOT EXISTS)": `CREATE VIRTUAL TABLE corpus_fts USING fts5(retrieval_text, content='corpus_chunk', content_rowid='rowid', tokenize='porter unicode61')`,
		"trailing semicolon":                     corpusIndexDDL + ";",
		"upper/lower case":                       strings.ToUpper(corpusIndexDDL),
		"collapsed whitespace":                   "CREATE VIRTUAL TABLE  IF NOT EXISTS\n\tcorpus_fts USING fts5(retrieval_text, content='corpus_chunk', content_rowid='rowid', tokenize='porter unicode61')",
	}
	for why, ddl := range same {
		if got := canonicalDeclaration(ddl); got != base {
			t.Errorf("canonicalDeclaration must forgive %s:\n  got  %q\n  want %q", why, got, base)
		}
	}

	// THE HALF THAT MAKES THE OTHER HALF MEAN ANYTHING. A normaliser that forgave these would be a check
	// that never bites, which is the shape docs/04 #3 is about.
	differ := map[string]string{
		"the prover's attack, contentless":   `CREATE VIRTUAL TABLE corpus_fts USING fts5(text)`,
		"the prover's attack, own content":   `CREATE VIRTUAL TABLE corpus_fts USING fts5(text, content='sc_shadow', content_rowid='rowid')`,
		"an ordinary table wearing the name": `CREATE TABLE corpus_fts(text)`,
		"absent altogether":                  "",
	}
	for why, ddl := range differ {
		if canonicalDeclaration(ddl) == base {
			t.Errorf("canonicalDeclaration must NOT forgive %s: %q", why, ddl)
		}
	}
}

// An HONEST store is not touched and produces no finding. The ordinary state, and the one that must stay
// silent: a line on every boot trains an operator to skip the one that matters.
func TestCorpusSchemaCustody_HonestStoreIsSilentAndUnwritten(t *testing.T) {
	st, raw := idxTestStore(t)
	seedIndexed(t, raw, 3, true)

	before := storeDataVersion(t, raw)
	if err := st.takeCorpusSchemaCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("an honest store must not refuse: %v", err)
	}
	if f, found := st.CorpusIndexCustody(); found {
		t.Fatalf("an honest store reported a finding: %+v", f)
	}
	if after := storeDataVersion(t, raw); after != before {
		t.Fatalf("THE HONEST PATH WROTE TO THE STORE (data_version %d → %d). The declaration check is a "+
			"comparison against a constant; an unconditional re-declaration would green every arm of "+
			"gates/corpus-schema and destroy the intrusion signal with it.", before, after)
	}
}

// A cold store — schema only, no corpus at all — is also silent. The declaration exists because migrate()
// created it; there is nothing to find.
func TestCorpusSchemaCustody_ColdStoreIsSilent(t *testing.T) {
	st, _ := idxTestStore(t)
	if err := st.takeCorpusSchemaCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("a cold store must not refuse: %v", err)
	}
	if f, found := st.CorpusIndexCustody(); found {
		t.Fatalf("a cold store reported a finding: %+v", f)
	}
}

// THE PROVER'S FIRST ACT (24SPILL-P31, G-SCH-a's shape), in process: the declaration is replaced by one the
// attacker wrote and the victim's own sentence is filed under the decoy's rowid. Measured here rather than
// only at the gate because the gate cannot see WHICH of the three in-contract outcomes happened, nor that
// the verdict was published, nor that corpus_chunk was left alone by the REPAIR.
func TestCorpusSchemaCustody_ASubstitutedDeclarationIsRepairedAndReported(t *testing.T) {
	st, raw := idxTestStore(t)
	rowids := seedIndexed(t, raw, 3, true)
	victimText := chunkTextAt(t, raw, rowids[0])

	if _, err := raw.Exec(`DROP TABLE corpus_fts;
CREATE VIRTUAL TABLE corpus_fts USING fts5(text);
INSERT INTO corpus_fts (rowid, text) VALUES (?, ?);`, rowids[1], victimText); err != nil {
		t.Fatalf("the attack did not land: %v", err)
	}
	attestedBefore := attestedRows(t, raw)

	if err := st.takeCorpusSchemaCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("this act is repairable, so a refusal here is a brick: %v", err)
	}

	f, found := st.CorpusIndexCustody()
	if !found {
		t.Fatal("A SUBSTITUTED DECLARATION WAS REPAIRED SILENTLY. The appliance can put the structure back; " +
			"it cannot undo the access, and an operator who is never told has no reason to go looking.")
	}
	if len(f.Redeclared) != 1 || f.Redeclared[0] != corpusIndexName {
		t.Fatalf("the finding does not name the structure: %+v", f)
	}
	if op := f.Operator(); !strings.Contains(op, corpusIndexName) || !strings.Contains(op, "24SPILL-P31") {
		t.Fatalf("the operator's sentence does not carry the finding:\n%s", op)
	} else {
		t.Logf("operator sentence: %s", op)
	}
	if got := attestedRows(t, raw); got != attestedBefore {
		t.Fatalf("THE REPAIR TOUCHED THE ATTESTED CORPUS.\n before: %s\n after:  %s", attestedBefore, got)
	}
	assertVictimResolvesToItself(t, st, victimText, "chunk-a")
}

// THE SHARPER ACT (G-SCH-b's shape): the replacement index keeps an ATTACKER-OWNED content table and fts5's
// own 'rebuild' is run over it, so the index and the table it names agree PERFECTLY. ⭐ THE REMEDY INHERITS
// THE DEFECT — this is the test that would catch a fix which noticed the change and then rebuilt from
// whatever the new declaration named.
func TestCorpusSchemaCustody_TheRepairNeverReadsTheTableTheAttackerNamed(t *testing.T) {
	st, raw := idxTestStore(t)
	rowids := seedIndexed(t, raw, 3, true)
	victimText := chunkTextAt(t, raw, rowids[0])

	if _, err := raw.Exec(`DROP TABLE corpus_fts;
CREATE TABLE sc_shadow(text);
INSERT INTO sc_shadow (rowid, text) VALUES (?, ?);
CREATE VIRTUAL TABLE corpus_fts USING fts5(text, content='sc_shadow', content_rowid='rowid');
INSERT INTO corpus_fts(corpus_fts) VALUES('rebuild');`, rowids[1], victimText); err != nil {
		t.Fatalf("the attack did not land: %v", err)
	}
	// The attacker's structure is INTERNALLY HONEST — this is what makes the naive check agree.
	if _, err := raw.Exec(`INSERT INTO corpus_fts(corpus_fts, rank) VALUES('integrity-check', 1)`); err != nil {
		t.Fatalf("SETUP: the substituted index does not agree with the table it names (%v), so this test is "+
			"measuring a corrupt index rather than a re-aimed one", err)
	}

	if err := st.takeCorpusSchemaCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("repairable, so a refusal here is a brick: %v", err)
	}
	if _, found := st.CorpusIndexCustody(); !found {
		t.Fatal("the substitution was repaired silently")
	}

	// THE DECLARATION IS THIS APPLIANCE'S AGAIN — content='corpus_chunk', not the attacker's table.
	var after string
	if err := raw.QueryRow(`SELECT sql FROM sqlite_schema WHERE name = ?`, corpusIndexName).Scan(&after); err != nil {
		t.Fatalf("reading the declaration after the repair: %v", err)
	}
	if !strings.Contains(strings.ToLower(after), "content='"+corpusIndexContent+"'") {
		t.Fatalf("THE REPAIR KEPT THE ATTACKER'S ANCHOR: %s", after)
	}
	assertVictimResolvesToItself(t, st, victimText, "chunk-a")
}

// An ordinary table standing where the citing path resolves is the same act one step further, and it must
// not read as "absent" or as "not an fts5 index, so not my business".
func TestCorpusSchemaCustody_AnOrdinaryTableWearingTheNameIsAlsoReplaced(t *testing.T) {
	st, raw := idxTestStore(t)
	rowids := seedIndexed(t, raw, 3, true)
	victimText := chunkTextAt(t, raw, rowids[0])

	if _, err := raw.Exec(`DROP TABLE corpus_fts; CREATE TABLE corpus_fts(text);`); err != nil {
		t.Fatalf("the attack did not land: %v", err)
	}
	if err := st.takeCorpusSchemaCustody(context.Background(), corpusIndexSeamOpen); err != nil {
		t.Fatalf("repairable: %v", err)
	}
	if _, found := st.CorpusIndexCustody(); !found {
		t.Fatal("repaired silently")
	}
	assertVictimResolvesToItself(t, st, victimText, "chunk-a")
}

// --- helpers -----------------------------------------------------------------

func storeDataVersion(t *testing.T, raw *sql.DB) int64 {
	t.Helper()
	var v int64
	if err := raw.QueryRow(`PRAGMA data_version`).Scan(&v); err != nil {
		t.Fatalf("data_version: %v", err)
	}
	// data_version only moves for changes made by OTHER connections, which is exactly the question here:
	// did the appliance's connection write to this store during an honest custody pass?
	return v
}

func chunkTextAt(t *testing.T, raw *sql.DB, rowid int64) string {
	t.Helper()
	var text string
	if err := raw.QueryRow(`SELECT text FROM corpus_chunk WHERE rowid = ?`, rowid).Scan(&text); err != nil {
		t.Fatalf("reading the victim's own sentence: %v", err)
	}
	return text
}

func attestedRows(t *testing.T, raw *sql.DB) string {
	t.Helper()
	var fp string
	if err := raw.QueryRow(
		`SELECT coalesce(group_concat(rid||'|'||id||'|'||text,'~'),'') FROM (SELECT rowid AS rid, * FROM corpus_chunk ORDER BY id)`).
		Scan(&fp); err != nil {
		t.Fatalf("fingerprinting the attested corpus: %v", err)
	}
	return fp
}

// The citing path — Retrieve WITH QUERY TEXT, the lexical arm through corpus_fts — asked the victim's own
// distinctive token must return the victim and not the document somebody else chose.
func assertVictimResolvesToItself(t *testing.T, st *Store, victimText, wantID string) {
	t.Helper()
	token := strings.Fields(victimText)[0]
	got, err := st.Retrieve(context.Background(), RetrieveQuery{Text: token, TopK: 5})
	if err != nil {
		t.Fatalf("the citing path failed after the repair: %v", err)
	}
	if len(got) != 1 || got[0].ID != wantID {
		var ids []string
		for _, c := range got {
			ids = append(ids, c.ID)
		}
		t.Fatalf("asked for %q the citing path returned %v; want exactly %q", token, ids, wantID)
	}
}
