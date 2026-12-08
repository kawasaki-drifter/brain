package knowledge

import (
	"context"
	"sort"
)

// Reranker scores one (query, passage) pair for relevance — higher is more relevant, the same posture as
// grounding.Entailer scoring one (premise, hypothesis) pair for entailment (24RETR-P3 review §3/P4: the
// interim cross-encoder reranker, a SEPARATE model doing a SEPARATE job from the veto's entailer). The
// product owns ordering and trimming; this seam only scores.
type Reranker interface {
	Score(ctx context.Context, query, passage string) (float64, error)
}

// defaultReranker is nil until UseReranker installs one at provisioning — ABSENCE IS A PROVISIONING
// CHOICE, not a failure, the same posture entail.Activate's own absence takes for the veto (lexical
// fallback stands). Rerank has no lexical-fallback equivalent: RerankAndTrim below degrades to the fused
// RRF order, unreranked, when no reranker is configured — the funnel still works, just without the
// reranker's own reordering.
var defaultReranker Reranker

// UseReranker installs the reranker specialist. Called once at provisioning (mirrors
// grounding.UseEntailer's call site and posture exactly).
func UseReranker(r Reranker) { defaultReranker = r }

// RerankerConfigured reports whether UseReranker has installed a real specialist. A caller whose own
// correctness depends on a GENUINE relevance ranking (not RerankAndTrim's own order-preserving degrade,
// which returns `admitted`'s first `max` UNCHANGED when unconfigured — see that function's own doc
// comment) checks this first, rather than discovering the degrade only by its symptom (24SUMM-P11: a
// narrowing step that silently kept list order, rather than ranking by relevance, dropped the one true
// supporting chunk for every claim whose source sat past the cut).
func RerankerConfigured() bool { return defaultReranker != nil }

// RerankedMax is the funnel's post-rerank cut (24RETR-P3 review §3: "Trim to 5-8, into the generator") —
// a SEPARATE constant from FinalMax/Trim, deliberately: gates/L2.5/CONTRACT.md freezes Trim at FinalMax=5
// for the deterministic fusion-only path, and this is a NEW stage after fusion, not a change to that one.
const RerankedMax = 8

// RerankAndTrim scores `admitted` (already fused, wide — the funnel's fused-shortlist stage) against
// query with the configured Reranker and returns the top `max` by score, best first.
//
// DEGRADES, NEVER FAILS THE ASK. When no reranker is configured (UseReranker was never called — an
// honest provisioning absence, see defaultReranker's own doc) or ANY per-candidate scoring call errors,
// this returns the first `max` of `admitted` UNCHANGED — the fused RRF order, unreranked — rather than
// inventing an order the funnel has no basis for, or silently reordering around one bad score. A
// partially-reranked list is not a ranking either arm chose; gates/L2.5/CONTRACT.md's own revival
// condition asks whether "the kept N come from the reranked order — not the fused order", which is a
// property about the WHOLE call, not a per-candidate best-effort.
func RerankAndTrim(ctx context.Context, query string, admitted []Chunk, max int) []Chunk {
	kept, _ := RerankAndTrimTraced(ctx, query, admitted, max)
	return kept
}

// FusedOnlyTrim is the RRF-only arm of the reranker A/B (26AUG-RET, Dave's DIRECTIVE 2026-08-31
// step 3, "Arm B: RRF-only... no cross-encoder"): the SAME degrade behaviour RerankAndTrimTraced
// already takes when no reranker is configured — first `max` of `admitted`, fused order, unchanged
// — as its own named entry point, so a caller can select it explicitly without touching
// `defaultReranker`'s package-level state (which stays configured; a config change, not an
// uninstall). A temporary A/B probe, not a permanent funnel change on its own — whether Arm B
// replaces the shipped funnel is this test's own result to decide.
func FusedOnlyTrim(admitted []Chunk, max int) (kept []Chunk, full []ScoredChunk) {
	if max <= 0 || len(admitted) == 0 {
		return nil, nil
	}
	full = make([]ScoredChunk, len(admitted))
	for i, c := range admitted {
		full[i] = ScoredChunk{Chunk: c}
	}
	return firstN(admitted, max), full
}

// ScoredChunk pairs a chunk with the reranker score RerankAndTrimTraced computed for it — observability
// only (26AUG-RET chunk-identity instrumentation, Dave's DIRECTIVE 2026-08-31 step 0): the reranker
// score for the discarded tail of `admitted` exists for one moment inside the sort below and this is
// that moment, exposed rather than thrown away, not recomputed by a second pass.
type ScoredChunk struct {
	Chunk Chunk
	Score float64
}

// RerankAndTrimTraced is RerankAndTrim's exact behaviour (same signature's `kept` return, byte for
// byte) PLUS the full post-rerank order of every candidate in `admitted`, best first, for a caller that
// wants to log per-candidate rank without a second reranker pass. When the reranker is absent or a
// scoring call errors, `full` is `admitted` in its own (fused, unreranked) order with Score 0 for all —
// the same degrade RerankAndTrim's own doc comment describes, visible to a caller logging it rather than
// silently indistinguishable from a real rerank that happened to agree with the fused order.
func RerankAndTrimTraced(ctx context.Context, query string, admitted []Chunk, max int) (kept []Chunk, full []ScoredChunk) {
	if max <= 0 || len(admitted) == 0 {
		return nil, nil
	}
	degrade := func() ([]Chunk, []ScoredChunk) {
		full := make([]ScoredChunk, len(admitted))
		for i, c := range admitted {
			full[i] = ScoredChunk{Chunk: c}
		}
		return firstN(admitted, max), full
	}
	if defaultReranker == nil {
		return degrade()
	}
	scoredChunks := make([]ScoredChunk, len(admitted))
	for i, c := range admitted {
		// The SAME text the dense arm embeds (A3's own reasoning, mirrored here): retrieval_text carries
		// the heading-path/table-header context that makes a bare fact legible, and that context is
		// exactly what a relevance judgment needs too. Falls back to Text for a pre-24INGEST-P3 row whose
		// RetrievalText is empty (requireCurrentCorpusSchema already refuses that shape on a real corpus;
		// this is belt-and-suspenders, not a live branch).
		passage := c.RetrievalText
		if passage == "" {
			passage = c.Text
		}
		score, err := defaultReranker.Score(ctx, query, passage)
		if err != nil {
			return degrade()
		}
		scoredChunks[i] = ScoredChunk{Chunk: c, Score: score}
	}
	// Stable sort: candidates with equal scores keep `admitted`'s own order, which is FuseRRF's already-
	// deterministic tie-break — no second tie-break is needed here.
	sort.SliceStable(scoredChunks, func(i, j int) bool { return scoredChunks[i].Score > scoredChunks[j].Score })
	n := max
	if n > len(scoredChunks) {
		n = len(scoredChunks)
	}
	out := make([]Chunk, n)
	for i := 0; i < n; i++ {
		out[i] = scoredChunks[i].Chunk
	}
	return out, scoredChunks
}

func firstN(chunks []Chunk, n int) []Chunk {
	if len(chunks) > n {
		return chunks[:n]
	}
	return chunks
}
