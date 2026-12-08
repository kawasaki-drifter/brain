//go:build darwin && cgo

// The FROZEN test seam of gates/L2.3/CONTRACT.md § "Persistent fail-closed — FROZEN test seam", and nothing
// else. It lives in its own file so that what it is — the one exported symbol in this package with no
// production caller — is visible without reading past it.
//
// WHY IT CANNOT LIVE IN THE GATE. `gates/L2.3` cannot construct a *PersistentKey: the field is unexported,
// and cgo is not permitted in _test.go files (`use of cgo in test ... not supported`), so no test can name
// the C type even if the field were exported. Without this seam the shipping family's two fail-closed
// refusals are executable on any darwin host in 0.01s and executed by nobody — which is OPEN-FINDINGS
// 24SEAL-P4, closed by a sentence declaring them unobservable.
//
// NO `import "C"` HERE, DELIBERATELY. A composite literal never names the field's type, so this file needs
// no cgo preamble of its own; it needs only the SAME build constraint as seal_darwin.go, which is what makes
// PersistentKey and EphemeralKey exist at all. (Measured by the prover in /tmp/pv32d before the seam was
// asked for.)
package seal

// PersistentKeyFromEphemeralForTest returns the shipping *PersistentKey type carrying e's key reference, so
// gates/L2.3 can execute SealDEKPersistent/UnsealDEKPersistent outside a signed bundle. It creates nothing,
// wraps nothing, and bypasses no check: every refusal inside those two functions runs unchanged — in
// particular SealDEKPersistent's `l23_is_se_resident` test still runs against whatever key e actually holds,
// so passing a software key here is REFUSED exactly as the product refuses it. That is the point: this seam
// can only be used to observe the refusals, never to manufacture a sealed blob under a software key. An
// exported wrap-without-the-residency-check would be the v1 fail-open with a ForTest suffix on it, and A03
// does not protect against it (gaining a production caller REMOVES a symbol from the A03 list).
//
// OWNERSHIP: the returned key BORROWS e's SecKeyRef. The caller releases via e.Release() and must NOT call
// Close() on the returned value, or the ref is freed twice.
//
// COST: one row on the standing A03 exported-with-no-production-caller ledger (floor 13 -> 14), the same
// trade MakeOrphanScratchForTest already carries, accepted in gates/L2.3/CONTRACT.md.
func PersistentKeyFromEphemeralForTest(e *EphemeralKey) *PersistentKey {
	if e == nil {
		// Not a panic: G-L23m asserts on a nil return, so a seam that has stopped carrying the key is a
		// legible gate failure rather than a stack trace in the middle of a security assertion.
		return nil
	}
	return &PersistentKey{k: e.k}
}
