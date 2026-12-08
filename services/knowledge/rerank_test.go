package knowledge

import (
	"context"
	"errors"
	"testing"
)

// fakeReranker scores by a fixed lookup keyed on passage text, so tests can assert on the resulting
// order without depending on a real model.
type fakeReranker struct {
	scores map[string]float64
	err    error
}

func (f *fakeReranker) Score(_ context.Context, _, passage string) (float64, error) {
	if f.err != nil {
		return 0, f.err
	}
	return f.scores[passage], nil
}

// withReranker installs r for the duration of the test and restores whatever was configured before —
// defaultReranker is package-global, so every test that touches it must clean up after itself.
func withReranker(t *testing.T, r Reranker) {
	t.Helper()
	prev := defaultReranker
	defaultReranker = r
	t.Cleanup(func() { defaultReranker = prev })
}

func TestRerankAndTrim_NoRerankerDegradesToFusedOrder(t *testing.T) {
	withReranker(t, nil)
	chunks := []Chunk{{ID: "a", Text: "a"}, {ID: "b", Text: "b"}, {ID: "c", Text: "c"}}
	got := RerankAndTrim(context.Background(), "query", chunks, 2)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("expected the first 2 of the fused order unchanged, got %+v", got)
	}
}

func TestRerankAndTrim_ReordersByScore(t *testing.T) {
	withReranker(t, &fakeReranker{scores: map[string]float64{
		"low": 0.1, "high": 0.9, "mid": 0.5,
	}})
	chunks := []Chunk{{ID: "a", RetrievalText: "low"}, {ID: "b", RetrievalText: "high"}, {ID: "c", RetrievalText: "mid"}}
	got := RerankAndTrim(context.Background(), "query", chunks, 3)
	if len(got) != 3 || got[0].ID != "b" || got[1].ID != "c" || got[2].ID != "a" {
		t.Fatalf("expected order [b,c,a] by descending score, got %+v", got)
	}
}

func TestRerankAndTrim_TrimsToMax(t *testing.T) {
	withReranker(t, &fakeReranker{scores: map[string]float64{"x": 1, "y": 2, "z": 3}})
	chunks := []Chunk{{ID: "a", RetrievalText: "x"}, {ID: "b", RetrievalText: "y"}, {ID: "c", RetrievalText: "z"}}
	got := RerankAndTrim(context.Background(), "query", chunks, 1)
	if len(got) != 1 || got[0].ID != "c" {
		t.Fatalf("expected exactly the top-1 (c, score 3), got %+v", got)
	}
}

func TestRerankAndTrim_ScoringErrorDegradesToFusedOrder(t *testing.T) {
	withReranker(t, &fakeReranker{err: errors.New("scd-rerank down")})
	chunks := []Chunk{{ID: "a"}, {ID: "b"}}
	got := RerankAndTrim(context.Background(), "query", chunks, 2)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("a scoring failure must degrade to the fused order whole, not partially reorder: got %+v", got)
	}
}

func TestRerankAndTrim_FallsBackToTextWhenRetrievalTextEmpty(t *testing.T) {
	withReranker(t, &fakeReranker{scores: map[string]float64{"cited-text": 1}})
	chunks := []Chunk{{ID: "a", Text: "cited-text", RetrievalText: ""}}
	got := RerankAndTrim(context.Background(), "query", chunks, 1)
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("expected the fallback-to-Text chunk scored and kept, got %+v", got)
	}
}

func TestRerankAndTrim_EmptyInputReturnsNil(t *testing.T) {
	withReranker(t, &fakeReranker{})
	if got := RerankAndTrim(context.Background(), "query", nil, 5); got != nil {
		t.Fatalf("expected nil for an empty admitted set, got %+v", got)
	}
}

func TestRerankAndTrim_ZeroMaxReturnsNil(t *testing.T) {
	withReranker(t, &fakeReranker{})
	chunks := []Chunk{{ID: "a"}}
	if got := RerankAndTrim(context.Background(), "query", chunks, 0); got != nil {
		t.Fatalf("expected nil for max<=0, got %+v", got)
	}
}
