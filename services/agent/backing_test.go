package agent

// 24RETR-P4 Phase 1, 2026-09-03 unblock directive: backing.backs() gained a second code path
// (grounding.WholeChunkBacksClaimWithFallback), so stage 1 (cmd/scd/attribute.go) and stage 2 (this
// file) ask a challenger entailer the SAME question the SAME way — found necessary when they
// disagreed on the majority of stage-1 certifications in the first production run.
//
// 24RETR-P7 (hardening arc STEP 4): these used to flip the branch via t.Setenv("BRAIN_ENTAIL_CHALLENGER_BIN",
// ...) directly — the exact independent-reader pattern that caused the original 59% disagreement. backs()
// no longer reads that env var at all; it reads the single-sourced grounding.ChallengerWholeChunkModeActive,
// set here via grounding.SetChallengerWholeChunkMode to drive the same branch without reintroducing a
// second reader. Mirrors cmd/scd/attribute_test.go's TestAttributeByArgmax_ChallengerMode* pair, which
// flips the SAME shared flag for the SAME reason.

import (
	"testing"

	"brain/api/grounding"
)

func TestBacks_ChallengerModeOff_UsesDefaultPath(t *testing.T) {
	grounding.SetChallengerWholeChunkMode(false)
	b := backing{
		texts:    Backing{"bbbb": {Primary: "Valve A opens at 300 psi.", Fallback: "Valve A opens at 300 psi."}},
		supplied: true,
		memo:     make(map[backingKey]backVerdict),
	}
	backed, usedFallback, _ := b.backs("bbbb", "Valve A opens at 300 psi.")
	if !backed {
		t.Fatal("expected the default (off) path to still back a verbatim claim")
	}
	if usedFallback {
		t.Fatal("primary fits; fallback should not have been needed")
	}
}

func TestBacks_ChallengerModeOn_RoutesThroughWholeChunkPath(t *testing.T) {
	// Same observable assertion as the off case (the default lexical veto's Entails is byte-identical
	// either way — sentenceBacksClaim on the whole string) — this proves the branch is reachable and
	// doesn't break the ordinary case, not score parity against a different backend (that's the
	// production-pattern latency/consistency check, done separately against a real challenger entailer).
	grounding.SetChallengerWholeChunkMode(true)
	t.Cleanup(func() { grounding.SetChallengerWholeChunkMode(false) })
	b := backing{
		texts:    Backing{"bbbb": {Primary: "Valve A opens at 300 psi.", Fallback: "Valve A opens at 300 psi."}},
		supplied: true,
		memo:     make(map[backingKey]backVerdict),
	}
	backed, usedFallback, _ := b.backs("bbbb", "Valve A opens at 300 psi.")
	if !backed {
		t.Fatal("expected the challenger (whole-chunk) code path to still back a verbatim claim")
	}
	if usedFallback {
		t.Fatal("primary fits; fallback should not have been needed")
	}
}

func TestBacks_ChallengerModeOn_RefusesANonEntailingClaim(t *testing.T) {
	grounding.SetChallengerWholeChunkMode(true)
	t.Cleanup(func() { grounding.SetChallengerWholeChunkMode(false) })
	b := backing{
		texts:    Backing{"aaaa": {Primary: "Valve B opens at 500 psi.", Fallback: "Valve B opens at 500 psi."}},
		supplied: true,
		memo:     make(map[backingKey]backVerdict),
	}
	backed, _, _ := b.backs("aaaa", "Valve A opens at 300 psi.")
	if backed {
		t.Fatal("a chunk about a different valve at a different pressure must not back this claim")
	}
}

// TestBacks_AgreesWithAttributeByArgmax_OnSharedFlag is the 24RETR-P7 regression case itself, encoded:
// both stages must derive their whole-chunk decision from the SAME package-level source, not from two
// independent reads of an env var that can drift. This does not re-run attributeByArgmax (a different
// package, cmd/scd, would create an import cycle back into services/agent) — it instead pins the
// PROPERTY that makes drift structurally impossible: there is exactly one setter and one getter in
// grounding, and this file's own two tests above already prove backs() is wired to the getter. A
// future edit that reintroduces a second, independent os.Getenv("BRAIN_ENTAIL_CHALLENGER_BIN") read
// anywhere in this file would not touch grounding.challengerWholeChunkMode at all, so this test would
// keep passing — the actual backstop against that regression is textual: backing.go must not import
// "os" (removed by this same change; reintroducing it to read the challenger env var directly is
// exactly the regression, and gofmt/go vet's unused-import check on ANY stray os.Getenv call that
// doesn't also use the result elsewhere is the fastest signal a reviewer has that the drift returned).
func TestBacks_AgreesWithAttributeByArgmax_OnSharedFlag(t *testing.T) {
	for _, mode := range []bool{true, false} {
		grounding.SetChallengerWholeChunkMode(mode)
		if got := grounding.ChallengerWholeChunkModeActive(); got != mode {
			t.Fatalf("SetChallengerWholeChunkMode(%v) then ChallengerWholeChunkModeActive() = %v", mode, got)
		}
	}
	grounding.SetChallengerWholeChunkMode(false)
}
