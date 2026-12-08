package grounding

import (
	"context"
	"errors"
	"testing"
)

// 24RETR-P20 Phase 0: zero_reason instrumentation on the score-based scorers (ChunkEntailmentScore /
// WholeChunkEntailmentScore, via their WithFallbackDocScopedReason entry points) — one test per named
// reason, constructed so exactly ONE mechanism fires and every earlier-checked precondition passes, the
// same isolation posture entity_test.go's TestChunkEntailmentScoreWithFallbackDocScoped_ProductionWiring
// already takes (alwaysEntailEntailer, saved/restored defaultVeto).
//
// Every fixture below is deliberately built with NO capitalized words in the CLAIM (extractEntityWords
// finds nothing to require) so entityGuard is vacuously true and does not interfere with the reason under
// test — the one exception is the entity-guard test itself, which needs it to fire.

// reasonStubEntailer is a configurable Entailer stub: always returns the same (label, prob, err), text-
// independent — sufficient to isolate ONE zero_reason value at a time, the same posture
// alwaysEntailEntailer already takes for entityGuard's own isolation test.
type reasonStubEntailer struct {
	label Label
	prob  float64
	err   error
}

func (s reasonStubEntailer) Entails(_ context.Context, _, _ string) (Label, float64, error) {
	return s.label, s.prob, s.err
}

// premiseAwareEntailer truncates ONLY when the premise it is handed equals truncateFor — used to prove a
// fallback retry that reaches a DIFFERENT (shorter) premise can still succeed after the primary truncated.
type premiseAwareEntailer struct {
	truncateFor string
	okLabel     Label
	okProb      float64
}

func (s premiseAwareEntailer) Entails(_ context.Context, premise, _ string) (Label, float64, error) {
	if premise == s.truncateFor {
		return LabelNeutral, 0, ErrWouldTruncate
	}
	return s.okLabel, s.okProb, nil
}

func withStubEntailer(t *testing.T, e Entailer) {
	t.Helper()
	saved := defaultVeto
	t.Cleanup(func() { defaultVeto = saved })
	UseEntailer(e)
}

// --- WholeChunkEntailmentScore (challenger arm) -- the docket's own five reasons, a COMPLETE mapping for
// this path (WholeChunkEntailmentScore's own doc comment: no sentence-scoped guards apply here at all).

func TestZeroReason_WholeChunk_EntityGuard(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{}) // would certify anything -- isolates the guard itself
	chunk := "operations proceeded without incident."
	claim := "NCSC confirmed the operation succeeded." // NCSC named by the claim, absent from chunk and docID
	score, usedFallback, reason, prob := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 || usedFallback {
		t.Fatalf("expected entity-guard to hard-zero with no fallback retry, got score=%v usedFallback=%v", score, usedFallback)
	}
	if reason != "entity-guard" {
		t.Fatalf("expected reason=entity-guard, got %q (prob=%v)", reason, prob)
	}
}

func TestZeroReason_WholeChunk_ContentFloor(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "the pump requires regular maintenance to operate safely."
	claim := "I don't know."
	score, _, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected claimContentFloor to hard-zero a bare in-band refusal, got score=%v", score)
	}
	if reason != "content-floor" {
		t.Fatalf("expected reason=content-floor, got %q", reason)
	}
}

func TestZeroReason_WholeChunk_NonEntailment_CarriesRawProb(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{label: LabelNeutral, prob: 0.1234})
	chunk := "the pump operates continuously under normal load."
	claim := "the turbine operates continuously."
	score, _, reason, prob := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected a Neutral label to zero the score, got score=%v", score)
	}
	if reason != "non-entailment" {
		t.Fatalf("expected reason=non-entailment, got %q", reason)
	}
	if prob != 0.1234 {
		t.Fatalf("expected the Entailer's raw prob carried through even though label != Entailment, got %v", prob)
	}
}

func TestZeroReason_WholeChunk_NonEntailment_ContradictionAlsoCounts(t *testing.T) {
	// The "poison" path: sentenceContradicts marks non-entailment too (a Contradiction label is, at the
	// zero_reason level, still "the Entailer ran and said something other than Entailment").
	withStubEntailer(t, reasonStubEntailer{label: LabelContradiction, prob: 0.91})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump does not operate continuously."
	score, _, reason, prob := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected a Contradiction label to zero the score, got score=%v", score)
	}
	if reason != "non-entailment" {
		t.Fatalf("expected reason=non-entailment, got %q", reason)
	}
	if prob != 0.91 {
		t.Fatalf("expected the Entailer's raw contradiction prob carried through, got %v", prob)
	}
}

func TestZeroReason_WholeChunk_EntailerError(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{err: errors.New("scd-entail: transport closed")})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, _, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected a transport error to zero the score, got score=%v", score)
	}
	if reason != "entailer-error" {
		t.Fatalf("expected reason=entailer-error, got %q", reason)
	}
}

func TestZeroReason_WholeChunk_TruncatedNoFallback_EmptyFallback(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{err: ErrWouldTruncate})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, usedFallback, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 || usedFallback {
		t.Fatalf("expected truncation with no fallback offered to zero without a retry, got score=%v usedFallback=%v", score, usedFallback)
	}
	if reason != "truncated-no-fallback" {
		t.Fatalf("expected reason=truncated-no-fallback, got %q", reason)
	}
}

func TestZeroReason_WholeChunk_TruncatedNoFallback_FallbackSameAsPrimary(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{err: ErrWouldTruncate})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	// fallback == primary: "retrying identical text a second time cannot change a verdict already reached
	// over it" (ChunkBacksClaimWithFallback's own doc comment) -- treated as nothing further to try.
	score, usedFallback, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, chunk, "", claim)
	if score != 0 || usedFallback {
		t.Fatalf("expected an identical fallback to be treated as no retry, got score=%v usedFallback=%v", score, usedFallback)
	}
	if reason != "truncated-no-fallback" {
		t.Fatalf("expected reason=truncated-no-fallback, got %q", reason)
	}
}

func TestZeroReason_WholeChunk_TruncatedNoFallback_RetryAlsoTruncates(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{err: ErrWouldTruncate})
	primary := "the pump operates continuously under normal load, all day and all night, every single day."
	fallback := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, usedFallback, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(primary, fallback, "", claim)
	if score != 0 || !usedFallback {
		t.Fatalf("expected the retry to actually happen (distinct fallback offered), got score=%v usedFallback=%v", score, usedFallback)
	}
	if reason != "truncated-no-fallback" {
		t.Fatalf("expected reason=truncated-no-fallback even after a retry that ALSO truncated, got %q", reason)
	}
}

func TestZeroReason_WholeChunk_RetrySucceeds_ReasonAbsent(t *testing.T) {
	primary := "the pump operates continuously under normal load, all day and all night, every single day."
	fallback := "the pump operates continuously."
	withStubEntailer(t, premiseAwareEntailer{truncateFor: primary, okLabel: LabelEntailment, okProb: 0.88})
	score, usedFallback, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(primary, fallback, "", fallback)
	if score == 0 || !usedFallback {
		t.Fatalf("expected the fallback retry to succeed, got score=%v usedFallback=%v", score, usedFallback)
	}
	if reason != "" {
		t.Fatalf("expected reason absent once score>0, got %q", reason)
	}
}

func TestZeroReason_WholeChunk_ScoreAboveZero_ReasonAbsent(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, _, reason, _ := WholeChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score == 0 {
		t.Fatal("expected a certifying Entailer to produce a nonzero score")
	}
	if reason != "" {
		t.Fatalf("expected reason absent (empty string) when score>0, per the docket's own \"(absent when score>0)\", got %q", reason)
	}
}

// --- ChunkEntailmentScore (native, per-sentence-decomposed path) -- mirrors the five above, plus the
// three additional reasons (numeric-guard/denial-guard/redaction-guard) this file's own zeroReason doc
// comment documents as an intentional extension beyond the docket's five, unique to this path.

func TestZeroReason_Native_EntityGuard(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "operations proceeded without incident."
	claim := "NCSC confirmed the operation succeeded."
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected entity-guard to hard-zero, got score=%v", score)
	}
	if reason != "entity-guard" {
		t.Fatalf("expected reason=entity-guard, got %q", reason)
	}
}

func TestZeroReason_Native_ContentFloor(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "the pump requires regular maintenance to operate safely."
	claim := "I don't know."
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected claimContentFloor to hard-zero, got score=%v", score)
	}
	if reason != "content-floor" {
		t.Fatalf("expected reason=content-floor, got %q", reason)
	}
}

func TestZeroReason_Native_NonEntailment_CarriesRawProb(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{label: LabelNeutral, prob: 0.4321})
	chunk := "the pump operates continuously under normal load."
	claim := "the turbine operates continuously."
	score, _, reason, prob := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected a Neutral label to zero the score, got score=%v", score)
	}
	if reason != "non-entailment" {
		t.Fatalf("expected reason=non-entailment, got %q", reason)
	}
	if prob != 0.4321 {
		t.Fatalf("expected the Entailer's raw prob carried through, got %v", prob)
	}
}

func TestZeroReason_Native_EntailerError(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{err: errors.New("scd-entail: transport closed")})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected a transport error to zero the score, got score=%v", score)
	}
	if reason != "entailer-error" {
		t.Fatalf("expected reason=entailer-error, got %q", reason)
	}
}

func TestZeroReason_Native_TruncatedNoFallback(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{err: ErrWouldTruncate})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, usedFallback, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 || usedFallback {
		t.Fatalf("expected truncation with no fallback to zero without retry, got score=%v usedFallback=%v", score, usedFallback)
	}
	if reason != "truncated-no-fallback" {
		t.Fatalf("expected reason=truncated-no-fallback, got %q", reason)
	}
}

func TestZeroReason_Native_ScoreAboveZero_ReasonAbsent(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "the pump operates continuously under normal load."
	claim := "the pump operates continuously."
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score == 0 {
		t.Fatal("expected a certifying Entailer to produce a nonzero score")
	}
	if reason != "" {
		t.Fatalf("expected reason absent when score>0, got %q", reason)
	}
}

// TestZeroReason_Native_HighestProbWins_NotLastWriteWins is a regression test for a real measurement bug
// the 24RETR-P20 Phase 1 characterisation run itself caught: a multi-sentence chunk where sentence 1
// genuinely reaches the Entailer (a real, if low, non-entailment prob) and a LATER sentence carries no
// number at all, so numericGuard trivially fails it (claimQ non-empty, sentQ empty) with prob=0 -- purely
// an artifact of iteration order, unrelated to which sentence actually came closest. Before the fix,
// last-write-wins reported reason=numeric-guard (the trivial, uninformative later failure); the correct
// answer, matching what the SAME sentence reports when scored alone, is reason=non-entailment.
func TestZeroReason_Native_HighestProbWins_NotLastWriteWins(t *testing.T) {
	withStubEntailer(t, reasonStubEntailer{label: LabelNeutral, prob: 0.0652})
	// Two sentences: the first shares the claim's own "at least 6 hours" quantity (numericGuard passes,
	// reaching the Entailer stub for a real, if low, non-entailment verdict); the second has no number in
	// it at all, so numericGuard trivially fails it before the Entailer is ever consulted.
	chunk := "the pump operates continuously for at least 6 hours under normal load. " +
		"maintenance staff conduct routine inspections."
	claim := "the pump operates continuously for at least 6 hours."
	score, _, reason, prob := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected score=0 (neither sentence clears threshold), got %v", score)
	}
	if reason != "non-entailment" {
		t.Fatalf("expected the EARLIER sentence's real non-entailment verdict to win over the LATER "+
			"sentence's trivial numeric-guard failure (prob=0 < prob=0.0652), got reason=%q", reason)
	}
	if prob != 0.0652 {
		t.Fatalf("expected the winning reason's own prob carried through, got %v", prob)
	}
}

// The three sentence-scoped deterministic guards below never reach the Entailer at all -- the stub
// entailer used for all three is alwaysEntailEntailer, proving the guard itself (not an entailment
// verdict) is what produced the zero.

func TestZeroReason_Native_NumericGuard(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "the pump operates at 10 bar of pressure."
	claim := "the pump operates at 50 bar of pressure." // mismatched figure, no entity words, no refusal
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected numericGuard to hard-zero a mismatched figure, got score=%v", score)
	}
	if reason != "numeric-guard" {
		t.Fatalf("expected reason=numeric-guard, got %q", reason)
	}
}

func TestZeroReason_Native_DenialGuard(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	chunk := "false: the pump operates continuously."
	claim := "the pump operates continuously."
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected denialGuard to hard-zero a denial-wrapped claim span, got score=%v", score)
	}
	if reason != "denial-guard" {
		t.Fatalf("expected reason=denial-guard, got %q", reason)
	}
}

func TestZeroReason_Native_RedactionGuard(t *testing.T) {
	withStubEntailer(t, alwaysEntailEntailer{})
	// numericGuard must PASS first (a real "50 bar" is present and satisfies the claim's own figure) so
	// this isolates redactionGuard specifically, not numericGuard failing on a wholly-absent number.
	chunk := "the reading was 50 bar, though the earlier value was ***."
	claim := "the reading was 50 bar."
	score, _, reason, _ := ChunkEntailmentScoreWithFallbackDocScopedReason(chunk, "", "", claim)
	if score != 0 {
		t.Fatalf("expected redactionGuard to hard-zero a sentence carrying a redaction marker, got score=%v", score)
	}
	if reason != "redaction-guard" {
		t.Fatalf("expected reason=redaction-guard, got %q", reason)
	}
}
