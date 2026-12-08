package knowledge

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

// RetrieveDense is the funnel's SECOND retrieval arm (24RETR-P3 review §3/A1-A2): brute-force cosine
// similarity over corpus_embedding, in-process — no sqlite-vec, no loadable C extension in the signing/
// custody surface, per the review's own resolution (the corpus is nowhere near the 50,000-chunk or
// 30ms-scan trigger that would revisit that). Before this, corpus_embedding was written at ingest and
// read by NOTHING (24RETR-P3's A2 finding) — this is the first reader.
//
// queryVec is the CALLER's query embedding (services/inference.OllamaEmbedder — the query-time embed
// client this review's own review found missing). RetrieveDense does not embed anything itself; it only
// scores what it is handed against what ingestion already stored, the same separation retrieveCorpus
// draws between "the caller supplies the query text" and "this method turns it into rows".
//
// Mirrors retrieveCorpus's shape closely rather than sharing code with it: same custody check, same
// provenance filter, same column set and scan discipline, same per-source locator pass — the two arms
// must be interchangeable inputs to FuseRRF, which means identical Chunk shape out, and a shared helper
// would need retrieveCorpus's BM25-specific WHERE clause and this arm's cosine-specific one to diverge
// inside one function, which is the kind of branching this codebase's own gates/scan-destination
// discipline is written against. dim mismatch is not the mission's problem, so it is not an operator-
// facing error: a corpus embedded with a DIFFERENT model than the one queryVec came from silently
// contributes no candidate, rather than failing the whole arm over a provisioning-time incompatibility a
// caller cannot act on mid-query.
func (s *Store) RetrieveDense(ctx context.Context, queryVec []float32, topK int) ([]Chunk, error) {
	out, err := s.retrieveDense(ctx, queryVec, topK)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) retrieveDense(ctx context.Context, queryVec []float32, topK int) ([]Chunk, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("knowledge: RetrieveDense needs topK > 0; got %d", topK)
	}
	if topK > MaxLimit {
		topK = MaxLimit
	}
	if len(queryVec) == 0 {
		return nil, fmt.Errorf("knowledge: RetrieveDense needs a non-empty query vector")
	}

	// Same seam, same reason as retrieveCorpus's own call: BOTH arms are forged by this custody check,
	// and it is O(schema), not O(corpus), so paying it twice per query (once per arm) costs one extra
	// sqlite_schema scan, not one extra pass over the mission.
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}

	// corpus_embedding is Ingestion-owned (ingestion/corpus.py) and reported, never removed, as a
	// foreign object by corpus_inventory.go's custody check when the Go-side schema authority does not
	// declare it — a store never ingested (or ingested before A3) may not carry this table at all. That
	// is retrieval-QUALITY absence, not a grounding/safety concern the way an absent corpus_fts would
	// be: degrade to zero dense candidates (the caller's FuseRRF still has the BM25 arm), never a hard
	// failure of the ask.
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
		        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
		        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
		        c.ingest_id, c.ingest_time, e.dim, e.embedding
		   FROM corpus_chunk c
		   JOIN corpus_embedding e ON e.chunk_id = c.id
		   LEFT JOIN corpus_parent p ON p.id = c.parent_id
		  WHERE c.provenance <> ''`)
	if err != nil {
		if isNoSuchTable(err) {
			return nil, nil // no corpus_embedding at all — an absent dense arm, not a failed one
		}
		return nil, fmt.Errorf("knowledge: retrieve dense: %w", err)
	}
	defer func() { _ = rows.Close() }()

	type scored struct {
		c     Chunk
		score float64
	}
	var candidates []scored
	for rows.Next() {
		var c Chunk
		var start, end, page, parentStart, parentEnd, dim intCell
		var blob blobCell
		if err := rows.Scan(&c.ID, &c.DocID, &c.Text, &c.RetrievalText, &c.Provenance, &c.InjectionTag,
			&start, &end, &page, &c.ParentID, &c.ParentText, &parentStart, &parentEnd,
			&c.IngestID, &c.IngestTime, &dim, &blob); err != nil {
			return nil, fmt.Errorf("knowledge: retrieve dense scan: %w", err)
		}
		if c.Provenance == "" {
			continue // unreachable given the SQL filter; the invariant is too important to leave implicit
		}
		vec, ok := unpackFloat32LE(blob, int(dim))
		if !ok || len(vec) != len(queryVec) {
			// A dimension mismatch (a corpus embedded with a different model, or a corrupt row) is silently
			// excluded from this arm's candidates rather than failing the whole ask — see the doc comment.
			continue
		}
		sim := cosineSimilarity(queryVec, vec)
		c.Locator.Start, c.Locator.End, c.Locator.Page = int(start), int(end), int(page)
		c.ParentLocator.Start, c.ParentLocator.End = int(parentStart), int(parentEnd)
		candidates = append(candidates, scored{c: c, score: sim})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Highest cosine similarity first; ties broken by ChunkID ascending for the same determinism reason
	// FuseRRF's own tie-break exists — Go's map/slice iteration must never leak into a served ranking.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].c.ID < candidates[j].c.ID
	})
	if len(candidates) > topK {
		candidates = candidates[:topK]
	}

	out := make([]Chunk, len(candidates))
	for i, cs := range candidates {
		out[i] = cs.c
	}
	for i := range out {
		srcs, err := s.chunkSources(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Sources = srcs
	}
	return out, nil
}

// RetrieveDenseScoped is RetrieveDense's scoped sibling (24REPORT-P1, gates/report-scoped-retrieval
// CONTRACT.md §2): identical cosine ranking, restricted to docIDs' candidates — via the SQL WHERE,
// before the score/sort/topK cut, never a Go-side filter applied to an already-capped result (the same
// starvation shape CONTRACT.md §4's G-RSR-b names). RetrieveDense itself is left untouched — a new
// function, not a changed signature on the 3-argument form three existing call sites and one FROZEN gate
// (gates/engine-words-seam) call today.
//
// docIDs is REQUIRED non-empty: this function has no "unscoped" meaning (callers wanting the unscoped
// arm call RetrieveDense). An empty/nil scope returns zero rows and no error — "scoped to nothing"
// refuses by absence, the same posture RSR-4 requires of the BM25 arm for an unknown id, rather than
// silently widening to every candidate.
func (s *Store) RetrieveDenseScoped(ctx context.Context, queryVec []float32, topK int, docIDs []string) ([]Chunk, error) {
	out, err := s.retrieveDenseScoped(ctx, queryVec, topK, docIDs)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) retrieveDenseScoped(ctx context.Context, queryVec []float32, topK int, docIDs []string) ([]Chunk, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("knowledge: RetrieveDenseScoped needs topK > 0; got %d", topK)
	}
	if topK > MaxLimit {
		topK = MaxLimit
	}
	if len(queryVec) == 0 {
		return nil, fmt.Errorf("knowledge: RetrieveDenseScoped needs a non-empty query vector")
	}
	if len(docIDs) == 0 {
		// Scoped to nothing: refuse by absence, never fall back to the unscoped arm (same posture as
		// RSR-4's unknown-id case — see the doc comment above).
		return nil, nil
	}

	// Same seam, same reason as retrieveDense's own call: both arms are forged by this custody check.
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}

	scopeClause, scopeArgs := docIDsInClause("c.doc_id", docIDs)
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
		        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
		        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
		        c.ingest_id, c.ingest_time, e.dim, e.embedding
		   FROM corpus_chunk c
		   JOIN corpus_embedding e ON e.chunk_id = c.id
		   LEFT JOIN corpus_parent p ON p.id = c.parent_id
		  WHERE c.provenance <> ''`+scopeClause,
		scopeArgs...)
	if err != nil {
		if isNoSuchTable(err) {
			return nil, nil // no corpus_embedding at all — an absent dense arm, not a failed one
		}
		return nil, fmt.Errorf("knowledge: retrieve dense scoped: %w", err)
	}
	defer func() { _ = rows.Close() }()

	type scored struct {
		c     Chunk
		score float64
	}
	var candidates []scored
	for rows.Next() {
		var c Chunk
		var start, end, page, parentStart, parentEnd, dim intCell
		var blob blobCell
		if err := rows.Scan(&c.ID, &c.DocID, &c.Text, &c.RetrievalText, &c.Provenance, &c.InjectionTag,
			&start, &end, &page, &c.ParentID, &c.ParentText, &parentStart, &parentEnd,
			&c.IngestID, &c.IngestTime, &dim, &blob); err != nil {
			return nil, fmt.Errorf("knowledge: retrieve dense scoped scan: %w", err)
		}
		if c.Provenance == "" {
			continue // unreachable given the SQL filter; the invariant is too important to leave implicit
		}
		vec, ok := unpackFloat32LE(blob, int(dim))
		if !ok || len(vec) != len(queryVec) {
			continue
		}
		sim := cosineSimilarity(queryVec, vec)
		c.Locator.Start, c.Locator.End, c.Locator.Page = int(start), int(end), int(page)
		c.ParentLocator.Start, c.ParentLocator.End = int(parentStart), int(parentEnd)
		candidates = append(candidates, scored{c: c, score: sim})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].c.ID < candidates[j].c.ID
	})
	if len(candidates) > topK {
		candidates = candidates[:topK]
	}

	out := make([]Chunk, len(candidates))
	for i, cs := range candidates {
		out[i] = cs.c
	}
	for i := range out {
		srcs, err := s.chunkSources(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Sources = srcs
	}
	return out, nil
}

// unpackFloat32LE decodes a little-endian float32 BLOB (ingestion/embed.py's pack(): "struct.pack('<%df'
// ...)") into a []float32 of the stated dimension. ok is false when the blob's length does not match dim
// exactly — a row this arm must not silently trust as a vector of the claimed size.
func unpackFloat32LE(blob []byte, dim int) (vec []float32, ok bool) {
	if dim <= 0 || len(blob) != dim*4 {
		return nil, false
	}
	vec = make([]float32, dim)
	for i := 0; i < dim; i++ {
		bits := binary.LittleEndian.Uint32(blob[i*4 : i*4+4])
		vec[i] = math.Float32frombits(bits)
	}
	return vec, true
}

// cosineSimilarity is the brute-force dense arm's whole ranking function: the standard dot(a,b) /
// (|a|*|b|), computed in float64 for accumulation precision over vectors whose components are float32.
// A zero-norm vector (should not occur — every stored embedding is a real model output) scores 0
// against anything rather than dividing by zero.
func cosineSimilarity(a, b []float32) float64 {
	var dot, normA, normB float64
	for i := range a {
		av, bv := float64(a[i]), float64(b[i])
		dot += av * bv
		normA += av * av
		normB += bv * bv
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// isNoSuchTable reports whether err is sqlite's "no such table" — the one query failure this arm treats
// as absence rather than error (see retrieveDense's own doc comment on why corpus_embedding may
// legitimately not exist on a store this arm is still asked to search).
func isNoSuchTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}
