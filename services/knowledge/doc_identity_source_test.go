package knowledge

import (
	"context"
	"path/filepath"
	"sort"
	"testing"
)

// A3 (ops/CAMPAIGN-2026-09-10.md, ticket #7) unit acceptance: DistinctDocIDs is the fixed identity set
// source cmd/scd's cross-store routing gate queries once at boot.

func TestDistinctDocIDs_ReturnsEveryDocOnce(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = st.Close() }()

	mustExec(t, st.db,
		`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance) VALUES
			('c1','00-PRODUCT.md','a','a','00-PRODUCT.md#1'),
			('c2','00-PRODUCT.md','b','b','00-PRODUCT.md#2'),
			('c3','01-ARCHITECTURE.md','c','c','01-ARCHITECTURE.md#1')`)

	ids, err := st.DistinctDocIDs(context.Background())
	if err != nil {
		t.Fatalf("DistinctDocIDs: %v", err)
	}
	sort.Strings(ids)
	want := []string{"00-PRODUCT.md", "01-ARCHITECTURE.md"}
	if len(ids) != len(want) {
		t.Fatalf("expected %v (each doc once, not once per chunk), got %v", want, ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, ids)
		}
	}
}

func TestDistinctDocIDs_UncitableChunkContributesNoIdentity(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// provenance='' — the same structural guard Retrieve/AllPrimaryTexts already apply: an uncitable
	// chunk names no identity worth routing on.
	mustExec(t, st.db,
		`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance) VALUES
			('c1','uncitable.md','a','a','')`)

	ids, err := st.DistinctDocIDs(context.Background())
	if err != nil {
		t.Fatalf("DistinctDocIDs: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("an uncitable chunk must contribute no doc identity, got %v", ids)
	}
}

func TestDistinctDocIDs_EmptyStoreReturnsEmpty(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = st.Close() }()

	ids, err := st.DistinctDocIDs(context.Background())
	if err != nil {
		t.Fatalf("DistinctDocIDs: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("a freshly-opened, never-ingested store must report zero doc identities, got %v", ids)
	}
}
