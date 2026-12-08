package knowledge

import (
	"context"
	"fmt"
	"strings"
)

// AllPrimaryTexts returns every distinct PRIMARY backing text this store's corpus could ever hand a
// grounding decision — ScoredTextOf's own rule (a chunk's enclosing parent section when one exists and
// is non-empty, else the chunk's own narrow text) applied across the WHOLE corpus, not one candidate at
// a time. This is the evidence universe api/grounding's corpus-scale lowercase-twin census (A2-fix-3b
// STEP 2, ops/DEPLOY-WINDOW-RECORD-2026-09-10.md's "A2-fix-3 screen" adjudication) is built from —
// ExtractQuestionEntitiesFromCorpus's own doc-identity/candidate/certain vocabulary paths are each gated
// against a single chunk's worth of this SAME rule at request time (cmd/scd/attribute.go's
// backingTextOf); this function is that rule's corpus-wide sibling, called once per served store rather
// than once per request.
//
// Parent sections are deduplicated by parent id (many chunks share one parent) so the census is not
// skewed toward heavily-chunked documents; a chunk with no usable parent (empty parent_id, or a parent
// row whose own text is blank) contributes its own, undeduplicated text — the same LEFT JOIN shape
// Retrieve already uses (store.go), and the same `provenance <> ''` structural guard: an uncitable chunk
// contributes no vocabulary signal, the same way it cannot be selected as a candidate at all. Ordered by
// c.id, the same reason digestChunkTable orders by id (seal_corpus.go): a derived artifact should be a
// property of the corpus's contents, not of the order sqlite happened to return rows in.
//
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE EITHER (24SPILL-P38 (P-f), engine_words.go) — measured
// live, not assumed: this function's first cut handed the operator "knowledge: corpus census source:
// database disk image is malformed (11)" verbatim over a damaged page (services/knowledge's own P43
// probe, H-b82-4), the exact leak class Retrieve/Query/VerifyRecord were already fixed against. It reads
// the SAME corpus_chunk/corpus_parent tables those readers do, so it can fail the SAME way and must
// answer the SAME way — withheldEngineWords(roleCorpus, ...), applied once at the single return below to
// every error this function can produce, not re-derived per call site.
func (s *Store) AllPrimaryTexts(ctx context.Context) ([]string, error) {
	out, err := s.allPrimaryTexts(ctx)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) allPrimaryTexts(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.text, c.parent_id, coalesce(p.text, '')
		   FROM corpus_chunk c
		   LEFT JOIN corpus_parent p ON p.id = c.parent_id
		  WHERE c.provenance <> ''
		  ORDER BY c.id`)
	if err != nil {
		return nil, fmt.Errorf("knowledge: corpus census source: %w", err)
	}
	defer func() { _ = rows.Close() }()

	seenParent := make(map[string]bool)
	var out []string
	for rows.Next() {
		var chunkText, parentID, parentText string
		if serr := rows.Scan(&chunkText, &parentID, &parentText); serr != nil {
			return nil, fmt.Errorf("knowledge: corpus census source scan: %w", serr)
		}
		if parentID != "" && strings.TrimSpace(parentText) != "" {
			if seenParent[parentID] {
				continue
			}
			seenParent[parentID] = true
			out = append(out, parentText)
			continue
		}
		out = append(out, chunkText)
	}
	if rerr := rows.Err(); rerr != nil {
		return nil, fmt.Errorf("knowledge: corpus census source: %w", rerr)
	}
	return out, nil
}
