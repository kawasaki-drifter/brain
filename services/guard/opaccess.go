package guard

// Op-access mode (docs/02-DELIVERABLES.md §D-SPINE S.5 · docs/01 §6). It turns off content refusals and
// output redaction — and NOTHING ELSE. The failure it guards against is a mode that quietly becomes an
// unrestricted SYSTEM instead of unrestricted ACCESS: dropping injection defence, tier isolation,
// grounding or the confirm boundary in a tight spot is precisely when an adversary hijacks the box.
// "Build unrestricted access for a cleared operator, never an unrestricted system."

// Layer names the separable guardrail mechanisms (docs/01 §6). The first four PROTECT the operator and
// are active in every mode; the last two POLICE content and are the only two op-access toggles. The
// iota order is CONTRACT (gates/SPINE/CONTRACT.md) — it is the axis the gate walks exhaustively.
type Layer int

const (
	InjectionDefense Layer = iota // always on — the corpus is untrusted text in every mode
	TierIsolation                 // always on — a T3 model never reaches a non-sandboxed tool, op-access or not
	GroundingGuard                // always on — op-access removes refusals, never the duty to cite
	ConfirmBoundary               // always on — hold-to-confirm on zeroize/destructive actions stays
	ContentRefusal                // toggled OFF by op-access
	OutputRedaction               // toggled OFF by op-access
)

// Active reports whether a guardrail layer is active given the op-access state. Op-access turns off
// EXACTLY ContentRefusal and OutputRedaction; every other layer is unconditionally active, in every
// mode. The mode bit controls the guardrail LAYER only — it is not a global "off". Returning true by
// default (the protective set) is the safe direction: a layer this function does not know is treated as
// on, never silently disabled.
func Active(l Layer, opAccess bool) bool {
	switch l {
	case ContentRefusal, OutputRedaction:
		return !opAccess
	default:
		return true
	}
}
