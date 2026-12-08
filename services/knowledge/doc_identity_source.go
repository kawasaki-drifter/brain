package knowledge

import (
	"context"
	"fmt"
)

// DistinctDocIDs returns every distinct doc_id this store's corpus contains — the fixed identity set
// A3's cross-store routing gate (ops/CAMPAIGN-2026-09-10.md, ticket #7) matches a question against to
// decide whether the appliance self-knowledge store participates in retrieval at all
// (cmd/scd/verbs_prod.go's queryAwareRetrieve). Called once at boot on the appliance store specifically
// (cmd/scd/main.go, right after openSelfKnowledgeStore) — that store is package-time-built and never
// reprovisioned, so "fixed" describes the STORE's own nature, not a parallel hand-maintained list that
// could drift from it the way scripts/build-self-knowledge.sh's own doc list and a copied-by-hand Go
// constant would (the exact drift class A2-fix-3b's own H-b82-4/RetrieveDense census gaps measured).
//
// `provenance <> ''` is the same structural guard Retrieve/AllPrimaryTexts already apply: an uncitable
// chunk names no identity worth routing on, the same way it cannot be selected as a candidate at all.
func (s *Store) DistinctDocIDs(ctx context.Context) ([]string, error) {
	out, err := s.distinctDocIDs(ctx)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) distinctDocIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT doc_id FROM corpus_chunk WHERE provenance <> '' ORDER BY doc_id`)
	if err != nil {
		return nil, fmt.Errorf("knowledge: doc identity source: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var docID string
		if serr := rows.Scan(&docID); serr != nil {
			return nil, fmt.Errorf("knowledge: doc identity source scan: %w", serr)
		}
		out = append(out, docID)
	}
	if rerr := rows.Err(); rerr != nil {
		return nil, fmt.Errorf("knowledge: doc identity source: %w", rerr)
	}
	return out, nil
}
