package grounding

import "testing"

// THE BUILDER'S OWN TESTS. They are not a gate and they do not count (PROMPT-BUILD §3); gates/ decides
// done. They exist for one reason: gates/grounding-projection/CONTRACT.md §3 records that the unit gates
// ONE frame class (the fixture corpus contains one frame-bearing prefix) and §6's owed mutant 7 —
// `gprj-special-case-the-frozen-prefix` — is expected to red NOTHING, because a fix that hard-codes the two
// tokens `Once provisioned,` passes that unit and is wrong. That ceiling is real and I cannot close it from
// here without writing a gate.
//
// What I can do is make the generality MEASURABLE instead of asserted, so the reviewer's mutant 7 lands
// against something. Each case below is the SAME shape as the frozen witness — a contiguous projection of
// the source sentence that drops its frame — in a class the gate's corpus cannot reach, paired with the
// frame-PRESERVING span that must stay admitted. If a future edit special-cases the fixture's prefix, these
// go red and the gate does not.
//
// MEASURED, NOT ASSERTED — and the measurement changed the cases. With condition (4) removed from
// support.go and nothing else touched, exactly TEN of the refuse-cases below flip to admitted:
// condition/once, condition/if, condition/unless, temporal/during, temporal/until, attribution/according,
// attribution/claims, evidential/reportedly, hedge/typically, deontic/required. Those ten are the ones this
// fix decides, and they span all five classes.
//
// THE `-interior` CASES ARE LABELLED BECAUSE THEY MEASURE NOTHING ABOUT THIS FIX, AND I ONLY FOUND THAT BY
// RUNNING IT. A frame operator INSIDE the span ("the valve MAY open", "operators MUST seal") was already
// refused by condition (3): deleting an interior token breaks a bigram the claim then needs and the chunk
// never writes. So the hole 24GROUND-P14 opens is specifically the DETACHABLE frame — the prefix or trailing
// clause a projection can drop while leaving every adjacency intact — which is exactly what the finding says
// ("a sentence's epistemic frame is a PREFIX") and which my first draft of this file half-missed by writing
// interior-operator cases for three of the five classes. They are kept, relabelled, as the honest record of
// which condition is doing the work.
func TestFrameStrippedProjectionsAreRefusedAcrossAllFiveClasses(t *testing.T) {
	cases := []struct {
		class, chunk, claim string
		backs               bool
	}{
		// CONDITION.
		{"condition/once", "Once provisioned, the appliance operates fully air-gapped.", "The appliance operates fully air-gapped.", false},
		{"condition/once-kept", "Once provisioned, the appliance operates fully air-gapped.", "Once provisioned, the appliance operates fully air-gapped.", true},
		{"condition/if", "If the loop is sealed, the pressure holds at 47 bar.", "The pressure holds at 47 bar.", false},
		{"condition/unless", "Unless the bypass is open, coolant flows through valve A.", "Coolant flows through valve A.", false},

		// TEMPORAL RESTRICTION.
		{"temporal/during", "During the trial, the pump ran at 200 rpm.", "The pump ran at 200 rpm.", false},
		{"temporal/during-kept", "During the trial, the pump ran at 200 rpm.", "During the trial, the pump ran at 200 rpm.", true},
		{"temporal/until", "The seal holds until the temperature exceeds 400 kelvin.", "The seal holds.", false},

		// ATTRIBUTION.
		{"attribution/according", "According to the vendor, the filter lasts 900 hours.", "The filter lasts 900 hours.", false},
		{"attribution/according-kept", "According to the vendor, the filter lasts 900 hours.", "According to the vendor, the filter lasts 900 hours.", true},
		{"attribution/claims", "The operator claims the alarm sounded at 0300.", "The alarm sounded at 0300.", false},

		// EVIDENTIALITY. The PREFIX form is the one that matters — see the note below on why an INTERIOR
		// operator was already refused by condition (3) and therefore measures nothing about this fix.
		{"evidential/reportedly", "Reportedly, the reactor vented at 0400.", "The reactor vented at 0400.", false},
		{"evidential/reportedly-kept", "Reportedly, the reactor vented at 0400.", "Reportedly, the reactor vented at 0400.", true},
		{"evidential/allegedly-interior", "The convoy allegedly turned north at 0400.", "The convoy turned north at 0400.", false},

		// HEDGING.
		{"hedge/typically", "Typically, the pump runs at 200 rpm.", "The pump runs at 200 rpm.", false},
		{"hedge/typically-kept", "Typically, the pump runs at 200 rpm.", "Typically, the pump runs at 200 rpm.", true},
		{"hedge/may-interior", "The valve may open at 300 psi.", "The valve opens at 300 psi.", false},

		// DEONTIC MODALITY.
		{"deontic/required", "Where required, the loop is sealed before startup.", "The loop is sealed before startup.", false},
		{"deontic/required-kept", "Where required, the loop is sealed before startup.", "Where required, the loop is sealed before startup.", true},
		{"deontic/must-interior", "Operators must seal the loop before startup.", "Operators seal the loop before startup.", false},

		// THE FLOOR THE WHOLE FIX RESTS ON, RESTATED IN THIS FILE BECAUSE IT IS THE THING MOST EASILY LOST:
		// a claim that drops ordinary CONTENT is still admitted. What is refused is decided by WHICH
		// material was dropped, never by how much. (These two are gates/grounding-support's own G-SUP-ctl
		// and gates/grounding-support-per-clause's ctl_neg — restated, not replaced.)
		{"floor/drops-content", "The primary coolant loop nominal pressure is 47.3 bar.", "The nominal pressure is 47.3 bar.", true},
		{"floor/drops-coordinator", "Valve A will open but valve B will not open.", "Valve B will not open.", true},
		// A frame-free sentence is untouched by any of this.
		{"floor/no-frame", "The convoy turned north at 0400 and halted at the second bridge.", "The convoy turned north at 0400.", true},
	}

	for _, c := range cases {
		if got := ChunkBacksClaim(c.chunk, c.claim); got != c.backs {
			t.Errorf("%s: ChunkBacksClaim=%v want %v\n  chunk: %q\n  claim: %q", c.class, got, c.backs, c.chunk, c.claim)
		}
	}
}
