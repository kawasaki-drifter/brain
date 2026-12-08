package operator

// The operator-authorized privileged surface — the Go backend of the L5.6 recovery shell
// (docs/01-ARCHITECTURE.md §6 "gated behind SE identity"; docs/02-DELIVERABLES.md §D-SPINE S.4/S.5,
// §D-L5 L5.6). It invents no policy: it SEQUENCES two already-accepted cores.
//
//   - core/auth.Verify    — every privileged action is bound to a domain-separated grant for ITS gate.
//   - services/guard.Active — under an engaged op-access, which guardrail layers stay on.
//
// Home. This composition consumes BOTH core/auth AND services/guard. Because core/** may not import
// superconductor/services (the core-is-the-floor depguard rule, docs/05 §1), it cannot live in core/ —
// it sits at the services layer (H-op-home). Python-free (docs/05 §2), like the core it composes.
//
// The dangerous half. Zeroize is the ONE irreversible act. The signal that it is authorised is NOT
// "auth.Verify was called" — auth.Verify passes for ANY validly-signed grant, including one signed for
// a DIFFERENT gate (SigningInput binds the gate into the bytes, so a valid op-access signature verifies
// against its own grant). So the shell must ALSO bind each action to its OWN gate: gate-match AND
// verify. Either check alone is a hole — gate-match alone runs on an unsigned grant; verify alone runs
// on a cross-gate replay (the v1 defect, S.4). The effect (shred) is observed, never the call
// (docs/04 #14, #2).

import (
	"brain/core/auth"
	"brain/services/guard"
)

// Shell is the operator-authorized privileged surface. It holds the operator's ed25519 public key
// (the private half is SE-held in production — LIVE, docs/01 §6), the injected crypto-shred effect,
// and the op-access mode bit. Op-access is off at construction: the default is the protective set,
// the safe direction (S.5).
type Shell struct {
	operatorPub []byte       // the operator's ed25519 public key; verifies every grant
	shred       func() error // the crypto-shred effect (LIVE zero-scan lives behind this, L2.3)
	opAccess    bool         // op-access mode; off until a valid OpAccess grant engages it
}

// NewShell composes the surface over the operator's public key and the crypto-shred effect. shred is
// injected so a caller (and the gate) observes whether the DESTRUCTIVE effect actually RAN, never a
// proxy for "Verify was called" (docs/04 #14). The real "write a canary, zeroize, scan the whole
// volume for zero hits" (docs/02 L2.3) lives behind shred and is LIVE.
func NewShell(operatorPub []byte, shred func() error) *Shell {
	return &Shell{operatorPub: operatorPub, shred: shred}
}

// authorize is the load-bearing composition step. A privileged action for gate g runs ONLY IF the
// grant is FOR that gate (grant.Gate == g) AND its signature verifies over the grant's own bytes.
// Both are required and neither is redundant: the gate-match rejects a cross-gate replay that would
// pass auth.Verify (S.4), and auth.Verify rejects a missing/garbage signature that would pass the
// gate-match. It returns the refusal, or nil when authorised.
func (s *Shell) authorize(g auth.Gate, grant auth.Grant, sig []byte) error {
	if grant.Gate != g {
		// The grant is for a different domain; a signature valid for it does not authorise THIS gate.
		return auth.ErrBadSignature
	}
	return auth.Verify(s.operatorPub, grant, sig)
}

// Zeroize runs the ONE irreversible act. It runs shred() ONLY IF sig is a valid operator grant for the
// auth.Zeroize gate over grant. A missing, invalid, or WRONG-GATE signature refuses and shred does NOT
// run. Returns the refusal (or the shred's own error), nil on an authorised, successful shred.
func (s *Shell) Zeroize(grant auth.Grant, sig []byte) error {
	if err := s.authorize(auth.Zeroize, grant, sig); err != nil {
		return err
	}
	if s.shred == nil {
		// A shell armed for op-access on a cold box has no shred effect (nothing sealed to destroy). A
		// validly-authorised zeroize on a box with nothing to shred is an honest no-op error, never a panic.
		return ErrNothingToShred
	}
	return s.shred()
}

// ErrNothingToShred is returned when an authorised Zeroize runs on a box with no shred effect wired (a
// cold, op-access-only shell). The authorisation was valid; there was simply nothing sealed to destroy.
var ErrNothingToShred = errShell("operator: zeroize authorised but no sealed mission to shred (cold box)")

type errShell string

func (e errShell) Error() string { return string(e) }

// EngageOpAccess turns op-access mode on ONLY IF sig is a valid operator grant for the auth.OpAccess
// gate. A missing, invalid, or wrong-gate grant refuses and the mode stays off. Returns the refusal.
func (s *Shell) EngageOpAccess(grant auth.Grant, sig []byte) error {
	if err := s.authorize(auth.OpAccess, grant, sig); err != nil {
		return err
	}
	s.opAccess = true
	return nil
}

// Guard reports whether a guardrail layer is active under the shell's CURRENT op-access state, by
// consulting guard.Active. So op-access, once verified-engaged, turns off EXACTLY ContentRefusal +
// OutputRedaction and nothing else (S.5) — and only via Active, never a shell-local "off": the four
// protective layers stay on because guard.Active keeps them on, not because this shell remembers to.
func (s *Shell) Guard(l guard.Layer) bool {
	return guard.Active(l, s.opAccess)
}

// OpAccessEngaged reports whether operational access mode is currently engaged. The verb-path content
// guard reads this to decide whether to lift the content block (docs/01 §6): true ⇒ a cleared operator
// has engaged op-access via a verified OpAccess grant.
func (s *Shell) OpAccessEngaged() bool { return s.opAccess }

// DisengageOpAccess returns to the default screening posture. It is not auth-gated: RE-engaging requires a
// fresh verified grant, but stepping BACK to the protective default never should be gated (docs/01 §6:
// the integrity controls protect the operator; returning to them is always safe).
func (s *Shell) DisengageOpAccess() { s.opAccess = false }
