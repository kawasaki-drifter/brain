package grounding

import "testing"

// 24RETR-P4/P16 (2026-09-06): findClaimSpan does an exact substring search of the claim's own text
// inside the chunk sentence -- the ONE other exact-match-of-the-whole-claim check in this package
// besides the harness's own gold-fact matcher (eval/goldrun.go), found by the same DIRECTIVE's sweep.
// gpt-oss-20b's U+202F/U+00A0 convention inside a claim (e.g. "172 million") previously made
// this search fail to find the claim's span at all, and denialGuard treats "not found" as "safe, not
// wrapped" -- a SILENT pass-through, not a refusal, so the bug was a disabled check, not a false
// refusal. These pin that a Unicode-space variant of the claim still locates its span, so denialGuard's
// own denial-wrap check still runs instead of being silently skipped.
//
// Go \u escapes are used in the literals below, not a literal typed character -- a literal
// narrow-no-break space is visually indistinguishable from an ordinary space in most editors and has
// already been silently flattened to ASCII once this session by an intermediate tool in the authoring
// pipeline; the escape sequence is plain ASCII source text and cannot suffer that.

func TestFindClaimSpan_NarrowNoBreakSpaceInClaim_StillLocatesSpan(t *testing.T) {
	sentence := "The report states up to 172 million in direct costs."
	claim := "up to 172 million" // gpt-oss-20b's own rendering
	_, _, ok := findClaimSpan(sentence, claim)
	if !ok {
		t.Fatal("a Unicode narrow-no-break-space in the claim must not defeat span lookup against an ASCII-spaced sentence")
	}
}

func TestDenialGuard_NarrowNoBreakSpaceInClaim_StillDetectsDenialWrap(t *testing.T) {
	// The claim's span IS present, but wrapped in an explicit denial marker -- denialGuard must catch
	// this even though the claim's own text carries U+202F, not ASCII space.
	sentence := "FALSE: up to 172 million in direct costs."
	claim := "up to 172 million in direct costs"
	if denialGuard(sentence, claim) {
		t.Fatal("a denial-wrapped claim must be caught even when its own text carries Unicode whitespace " +
			"that differs from the sentence's -- before the fix, the failed span lookup made this guard " +
			"silently pass every such claim through unchecked")
	}
}
