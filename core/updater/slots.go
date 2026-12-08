// A/B (blue-green) application slots (L0.5, deterministic half). Implemented to
// gates/L0/CONTRACT.md §L0.5, written without reading its gate. core/ is Python-free.
//
// The §5 recovery principle — recover by rolling back to known-good — applied to updates (docs/01
// §5.7): "Updates land in the inactive slot; a health check gates the atomic switch; failure
// auto-reverts." The deadly defect this unit exists to catch is shipping a broken slot: committing
// the switch BEFORE, or REGARDLESS OF, the health result, with no way back — the appliance frozen on
// a broken version (docs/01 §4.1). So Deploy validates the freshly-staged INACTIVE slot first and
// promotes ONLY on a passing check; a failing check leaves the current known-good serving, unchanged.
//
// This is the deterministic decision only. The real atomic filesystem switch, a real failing binary /
// injected fault, no-quarantine install, and the checksummed model store re-copying from a pristine
// cache on real corruption are the LIVE half, deferred to the appliance real-fault pass (CONTRACT.md
// §L0.5 "Deliberately NOT frozen").

package updater

import "errors"

// SlotID identifies one of the two blue-green application slots. Exactly two exist (docs/01 §5.7): the
// ACTIVE slot serves; the INACTIVE slot is where an update is staged and validated before promotion.
type SlotID string

const (
	SlotA SlotID = "a"
	SlotB SlotID = "b"
)

// SlotManager tracks which slot is currently ACTIVE (serving) and performs health-gated blue-green
// switches. It RETAINS the active slot across deploys: auto-revert means "keep the slot serving now",
// which is only possible if the manager knows which that is — a manager that forgets cannot revert
// correctly (this is why revert keeps the CURRENT active, not a hardcoded slot; CONTRACT.md §L0.5).
type SlotManager struct {
	active SlotID
}

// NewSlotManager builds a manager initially serving `active`.
func NewSlotManager(active SlotID) *SlotManager {
	return &SlotManager{active: active}
}

// Active reports the slot currently SERVING — the EFFECT every gate observes, never a proxy such as
// "a switch method was called" (docs/04: a check over the call rather than the effect is how the
// import-check regression shipped).
func (m *SlotManager) Active() SlotID {
	return m.active
}

// inactive is the slot an update stages into — the one NOT currently serving. The toggle is what makes
// auto-revert keep the CURRENT known-good: from SlotB the inactive is SlotA and vice versa, so a
// second deploy never assumes it started on SlotA (CONTRACT.md §L0.5, G-L05c).
func (m *SlotManager) inactive() SlotID {
	if m.active == SlotA {
		return SlotB
	}
	return SlotA
}

// Deploy stages an update into the INACTIVE slot and attempts to promote it, gating the atomic switch
// on `health` (which in production probes the freshly-staged inactive slot's binary; docs/01 §5.7):
//
//   - health() true  ⇒ the switch happens: the previously-inactive slot becomes Active and Deploy
//     returns nil. A healthy update MUST take, else the appliance is frozen on the old version
//     (docs/03 §4, the first half).
//   - health() false ⇒ AUTO-REVERT: the switch does NOT happen, the candidate never serves, Active is
//     UNCHANGED (stays on the current known-good), and Deploy returns a non-nil error. A broken update
//     MUST NOT take (docs/03 §4, the second half). The EFFECT (Active unchanged), not the returned
//     error, is the refusal; an error returned while the switch STILL happened is a silent-effect lie
//     (docs/04 #14).
//
// The switch is GATED BY the check: health() runs BEFORE m.active is mutated, so at the instant it runs
// Active() still returns the old known-good — validation precedes promotion, never the reverse. An
// appliance must not serve an unvalidated slot, even transiently (CONTRACT.md §L0.5, G-L05d).
func (m *SlotManager) Deploy(health func() bool) error {
	candidate := m.inactive()
	// Validate the staged (still-inactive) candidate before touching m.active. Active() observed from
	// inside health() therefore still returns the current known-good.
	if !health() {
		// Auto-revert: keep the current known-good serving, make the rejection legible to the caller.
		return errors.New("updater: deploy to slot " + string(candidate) +
			" rejected — health check failed; kept known-good slot " + string(m.active) + " serving")
	}
	// Health passed: promote the validated candidate. This is the only place m.active changes.
	m.active = candidate
	return nil
}
