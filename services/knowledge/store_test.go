// Builder's own tests. These DECIDE NOTHING (docs/03-METHOD.md §2) — `just gates` reads gates/ only.
// They exist to prove the store is REAL: that data round-trips, that append-only is enforced at the
// storage layer and not merely by the absence of a Go method, and that the provenance filter bites.
// A gate can pass over a store that never persists; these make sure this one is not that.
package knowledge

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"brain/api/envelope"
)

func mk(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func env(t *testing.T, id string, when time.Time, k envelope.Kind) envelope.Envelope {
	t.Helper()
	e, err := envelope.New(id, when, k, envelope.Measured,
		envelope.Producer{Model: "m", Tier: "T1", PromptVersion: "v1"}, []byte("body-"+id))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// The store actually stores: an appended envelope comes back out of Query, verbatim in the fields
// that matter. If this fails the store is a stub and the gates were passing over nothing.
func TestAppendRoundTrips(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	base := time.Unix(1_700_000_000, 0).UTC()

	e := env(t, "e1", base, envelope.Answer)
	e.Links = []string{"q1"}
	if err := s.Append(ctx, e); err != nil {
		t.Fatalf("Append: %v", err)
	}
	got, err := s.Query(ctx, Query{Limit: 10})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 row, got %d", len(got))
	}
	r := got[0]
	if r.ID != "e1" || r.Kind != envelope.Answer || r.Class != envelope.Measured {
		t.Fatalf("bad round-trip: %+v", r)
	}
	if !r.Time.Equal(base) {
		t.Fatalf("time: want %v got %v", base, r.Time)
	}
	if string(r.Body) != "body-e1" {
		t.Fatalf("body: %q", r.Body)
	}
	if len(r.Links) != 1 || r.Links[0] != "q1" {
		t.Fatalf("links: %v", r.Links)
	}
	if r.Producer.Model != "m" || r.Producer.Tier != "T1" || r.Producer.PromptVersion != "v1" {
		t.Fatalf("producer: %+v", r.Producer)
	}
}

// Time window + kinds + ordering + limit are a real bounded scan, not a slice of everything.
func TestQueryWindowedAndOrdered(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	t0 := time.Unix(1_700_000_000, 0).UTC()
	for i, k := range []envelope.Kind{envelope.Question, envelope.Answer, envelope.Report} {
		if err := s.Append(ctx, env(t, string(rune('a'+i)), t0.Add(time.Duration(i)*time.Hour), k)); err != nil {
			t.Fatal(err)
		}
	}
	// Most-recent-first.
	got, err := s.Query(ctx, Query{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != "c" || got[2].ID != "a" {
		t.Fatalf("order/count wrong: %+v", got)
	}
	// Kind filter.
	only, err := s.Query(ctx, Query{Kinds: []envelope.Kind{envelope.Answer}, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(only) != 1 || only[0].Kind != envelope.Answer {
		t.Fatalf("kind filter: %+v", only)
	}
	// Time window excludes the last hour.
	win, err := s.Query(ctx, Query{Until: t0.Add(90 * time.Minute), Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(win) != 2 {
		t.Fatalf("window: want 2 got %d", len(win))
	}
	// Limit truncates.
	one, err := s.Query(ctx, Query{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 {
		t.Fatalf("limit: got %d", len(one))
	}
}

// Append-only is STRUCTURAL: even a hand-written UPDATE/DELETE against the file is refused by the
// trigger. This is the property gate G2.2a checks by absence-of-method; here it is checked by effect.
func TestRecordAppendOnlyAtStorageLayer(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	if err := s.Append(ctx, env(t, "e1", time.Unix(1_700_000_000, 0).UTC(), envelope.Answer)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE record SET id = 'tampered' WHERE id = 'e1'`); err == nil {
		t.Fatal("UPDATE on record succeeded — the record is editable, it is a diary not an audit trail")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM record WHERE id = 'e1'`); err == nil {
		t.Fatal("DELETE on record succeeded — append-only is not enforced at the storage layer")
	}
	// And the row is still there, unchanged.
	got, err := s.Query(ctx, Query{Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != "e1" {
		t.Fatalf("record was mutated despite the trigger: %+v (err %v)", got, err)
	}
}

func TestQueryBounds(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	for _, lim := range []int{0, -1, MaxLimit + 1} {
		if _, err := s.Query(ctx, Query{Limit: lim}); err == nil {
			t.Fatalf("Query accepted Limit %d", lim)
		}
	}
	if _, err := s.Query(ctx, Query{Limit: MaxLimit}); err != nil {
		t.Fatalf("Query rejected the exact MaxLimit: %v", err)
	}
}

// The provenance filter bites: a hand-seeded corpus (MY injection — this is not the field-real gate,
// which uses real ingestion; G2.2e owns that) with one empty-provenance chunk must never surface it.
func TestRetrieveDropsEmptyProvenance(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	// Reach past the public surface deliberately — this is a test proving the READ guard, not a
	// corpus write path on Store (there is none; that is G2.2b).
	seed := [][5]string{
		{"c1", "d1", "the quick brown fox", "doc-d1#0", ""},
		{"c2", "d1", "lazy dog sleeps", "", ""}, // no provenance — must be dropped
		{"c3", "d2", "brown bear", "doc-d2#0", "suspicious"},
	}
	for _, row := range seed {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, injection_tag) VALUES (?,?,?,?,?,?)`,
			row[0], row[1], row[2], row[2], row[3], row[4]); err != nil {
			t.Fatal(err)
		}
	}
	// Text match: "brown" hits c1 and c3, both citable.
	got, err := s.Retrieve(ctx, RetrieveQuery{Text: "brown", TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got {
		if c.Provenance == "" {
			t.Fatalf("empty-provenance chunk %q left Retrieve", c.ID)
		}
	}
	// Empty text: bounded scan of the whole corpus — c2 must still be excluded.
	all, err := s.Retrieve(ctx, RetrieveQuery{TopK: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("want 2 citable chunks, got %d: %+v", len(all), all)
	}
	for _, c := range all {
		if c.ID == "c2" {
			t.Fatal("the empty-provenance chunk c2 surfaced")
		}
	}
	// InjectionTag travels for S.1's re-check at assembly.
	var sawTag bool
	for _, c := range all {
		if c.ID == "c3" && c.InjectionTag == "suspicious" {
			sawTag = true
		}
	}
	if !sawTag {
		t.Fatal("injection_tag did not travel from the corpus to the Chunk")
	}
}

// Parent-child chunking arc, Step 2: corpus_chunk.parent_id resolves (via a LEFT JOIN) to corpus_parent's
// text/loc_start/loc_end, landing on Chunk.ParentID/ParentText/ParentLocator — on BOTH Retrieve SQL paths.
func TestRetrieveCarriesParentLocator(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO corpus_parent (id, text, loc_start, loc_end) VALUES ('p1', 'the enclosing section', 0, 120)`); err != nil {
		t.Fatal(err)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, loc_start, loc_end, parent_id)
		 VALUES ('c1', 'd1', 'the quick brown fox', 'the quick brown fox', 'doc-d1#0', 10, 29, 'p1')`)
	if err != nil {
		t.Fatal(err)
	}
	// corpus_fts is EXTERNAL-content (content='corpus_chunk'): an insert into corpus_chunk does not
	// populate it — the real writer (ingestion/corpus.py) inserts both explicitly, and this hand-seeded
	// test must too or the Text-matched query path below finds nothing.
	rowID, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO corpus_fts (rowid, retrieval_text) VALUES (?, 'the quick brown fox')`, rowID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Retrieve(ctx, RetrieveQuery{Text: "brown", TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 chunk, got %d", len(got))
	}
	if got[0].ParentID != "p1" || got[0].ParentText != "the enclosing section" ||
		got[0].ParentLocator.Start != 0 || got[0].ParentLocator.End != 120 {
		t.Fatalf("parent fields = %+v, want ParentID:p1 ParentText:%q ParentLocator:{0 120}",
			got[0], "the enclosing section")
	}
	// The plain (no Text) scan path uses a separate SQL statement — both must carry the join.
	all, err := s.Retrieve(ctx, RetrieveQuery{TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].ParentText != "the enclosing section" {
		t.Fatalf("plain-scan Retrieve did not carry the parent join: %+v", all)
	}
}

// A chunk whose parent_id names no row in corpus_parent (the default '', or a dangling reference) must
// still be retrievable — ParentText empty, not an error. The grounding path falls back to the child's own
// Text in that case, which stays safe (docs/00 §2: it can only refuse more, never admit more).
func TestRetrieveToleratesMissingParent(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance) VALUES ('c1', 'd1', 'orphan chunk', 'orphan chunk', 'doc-d1#0')`); err != nil {
		t.Fatal(err)
	}
	all, err := s.Retrieve(ctx, RetrieveQuery{TopK: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].ParentText != "" || all[0].ParentID != "" {
		t.Fatalf("a chunk with no parent_id should retrieve with empty parent fields, got %+v", all)
	}
}

func TestRetrieveBounds(t *testing.T) {
	if _, err := mk(t).Retrieve(context.Background(), RetrieveQuery{Text: "x", TopK: 0}); err == nil {
		t.Fatal("Retrieve accepted TopK 0")
	}
}

// ChunksByID is a TARGETED lookup (24THREAD-P1, the production backing for threadChunks's uncapped
// re-fetch) — this proves it is real: it resolves exactly the ids asked for, in no particular bulk-scan
// order dependency, honestly omits an id with no matching row, and enforces the same provenance guard
// Retrieve does (an uncitable chunk never leaves either read path).
func TestChunksByID(t *testing.T) {
	s := mk(t)
	ctx := context.Background()
	seed := [][5]string{
		{"c1", "d1", "the quick brown fox", "doc-d1#0", ""},
		{"c2", "d1", "lazy dog sleeps", "", ""}, // no provenance — must be dropped
		{"c3", "d2", "brown bear", "doc-d2#0", ""},
	}
	for _, row := range seed {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, injection_tag) VALUES (?,?,?,?,?,?)`,
			row[0], row[1], row[2], row[2], row[3], row[4]); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.ChunksByID(ctx, []string{"c3", "c2", "nonexistent", "c1"})
	if err != nil {
		t.Fatalf("ChunksByID: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 resolvable ids (c2 uncitable, nonexistent absent), got %d: %+v", len(got), got)
	}
	byID := make(map[string]Chunk, len(got))
	for _, c := range got {
		byID[c.ID] = c
	}
	if c, ok := byID["c1"]; !ok || c.Text != "the quick brown fox" || c.DocID != "d1" {
		t.Fatalf("c1 did not resolve correctly: %+v", byID["c1"])
	}
	if c, ok := byID["c3"]; !ok || c.Text != "brown bear" || c.DocID != "d2" {
		t.Fatalf("c3 did not resolve correctly: %+v", byID["c3"])
	}
	if _, ok := byID["c2"]; ok {
		t.Fatal("the empty-provenance chunk c2 was resolved — the citability guard did not hold")
	}

	// Empty/all-absent input is a no-op, not an error — no query is even issued.
	none, err := s.ChunksByID(ctx, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("ChunksByID(nil) = %+v, %v; want (nil, nil)", none, err)
	}
}
