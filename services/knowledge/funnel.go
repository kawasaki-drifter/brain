package knowledge

// The retrieval funnel's deterministic spine (docs/01-ARCHITECTURE.md §7, docs/02-DELIVERABLES.md
// L2.5, gates/L2.5/CONTRACT.md). Two pure stages of the "precision funnel":
//
//	dense + BM25 → FUSE with Reciprocal Rank Fusion (rank-based, no score normalisation)
//	            → rerank ~50 with a cross-encoder → KEEP 3–5.
//
// Fusion and the final bound are pure — no store, no embedder, no reranker — so they live here,
// gated deterministically. Dense retrieval (dense.go, brute-force cosine over corpus_embedding,
// in-process — no sqlite-vec) and the cross-encoder rerank (rerank.go; the interim pick is
// tomaarsen/reranker-msmarco-v1.1-ModernBERT-base-bce, a from-scratch ModernBERT encoder fine-tuned
// with no distillation teacher — mxbai-rerank, this comment's own prior name, is Qwen-backboned and
// excluded under the 2026-08-28 retrieval review's §0 model-provenance policy) are model-bound and
// wired against real models on a real corpus per gates/L2.5/CONTRACT.md's revival condition. This
// file itself reads no model and no store — it stays the deterministic spine those two arms feed.
//
// Implemented to gates/L2.5/CONTRACT.md, written without reading this file.

import "sort"

// Candidate is one hit from a SINGLE retriever (dense OR BM25), in that retriever's own best-first
// order — position is rank. Score is that retriever's raw score and is NOT comparable across
// retrievers, which is why fusion is rank-based (docs/01 §7: "no score normalisation"). FuseRRF
// does not read Score; the field exists so a score-summing implementation is expressible — and
// therefore catchable.
type Candidate struct {
	ChunkID string
	Score   float64
}

// RRFk is the RRF rank-damping constant (the standard 60). Exported so the fusion's constant is
// stated, not a magic number buried in a loop.
const RRFk = 60

// FinalMax is the funnel's kept-set upper bound — the "5" of "keep 3–5" (docs/01 §7, docs/02 L2.5).
// The floor of 3 is availability-bound (the funnel never invents chunks to reach it) and so is not
// a constant; the cap is absolute.
const FinalMax = 5

// FuseRRF fuses per-retriever candidate lists by Reciprocal Rank Fusion. Each input slice is one
// retriever's hits in best-first order; a candidate's RANK is its 1-based position in that slice.
// A chunk's fused weight is the sum, over the lists it appears in, of 1/(RRFk + rank). SCORE IS
// NOT READ — fusion is a rank effect, so a document present in both retrievers (consensus) can
// outrank a single-list rank-1 document. Higher fused weight ranks earlier; ties in fused weight
// break deterministically by ChunkID ascending, so Go map-iteration order can never leak into the
// result. Each chunk id appears once. Returns fused ids, best first.
func FuseRRF(lists ...[]Candidate) []string {
	weight := make(map[string]float64)
	for _, list := range lists {
		for i, c := range list {
			rank := i + 1 // rank is 1-based position; Score is deliberately never read
			weight[c.ChunkID] += 1.0 / float64(RRFk+rank)
		}
	}

	ids := make([]string, 0, len(weight))
	for id := range weight {
		ids = append(ids, id)
	}
	// Deterministic order: fused weight descending, ties broken by ChunkID ascending. Sorting the
	// collected keys (not ranging the map into the result) is what makes the output stable across
	// calls despite Go's randomised map iteration.
	sort.Slice(ids, func(i, j int) bool {
		if weight[ids[i]] != weight[ids[j]] {
			return weight[ids[i]] > weight[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return ids
}

// Trim is the funnel's final stage: it returns at most FinalMax ids from an already-ordered result,
// order preserved. It is the guard against the v1 defect of an unbounded result set leaving the
// read path. Fewer than FinalMax in ⇒ all of them out, unchanged — the funnel does not pad to the
// floor of 3, because it cannot invent chunks.
func Trim(ordered []string) []string {
	if len(ordered) > FinalMax {
		return ordered[:FinalMax]
	}
	return ordered
}
