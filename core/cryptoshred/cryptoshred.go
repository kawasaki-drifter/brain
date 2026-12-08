// Package cryptoshred composes the ONE irreversible act out of its halves and reports what it OBSERVED,
// never what it attempted. An operator standing at the confirm boundary is entitled to an observed
// absence, not an issued command.
//
// It exists because of a measured defect (OPEN-FINDINGS 24ZERO-P2, HIGH, prover pass 34).
// `cmd/scd/provision.go`'s crypto-shred closure was three statements with no error variable in scope:
//
//	keyShred = func() error {
//	    shred()                     // the SE-key delete; its error was already discarded at :58
//	    _ = os.Remove(wrappedPath)  // the wrapped-DEK blob; discarded here
//	    return nil                  // unconditional
//	}
//
// and `/v1/operator/zeroize` answered 200 {"zeroized":true} on the strength of that `return nil`. Both
// halves fail independently and both were MEASURED on this box: LoadOrCreatePersistentKey → OSStatus
// -25308, the status a LOCKED data-protection keychain returns, which is exactly the state a captured box
// is in when the operator fires zeroize; os.Remove on a non-unlinkable directory → EACCES with the blob
// still present. On either, the SE key survives, the mission stays fully recoverable, sealed.Zeroize()
// scrubs the plaintext so the box LOOKS shredded, and the operator is told at the confirm boundary that it
// is destroyed. docs/00 §3: "destroying the key destroys the data — mathematically, not physically."
//
// WHY A PACKAGE AND NOT AN ERROR VARIABLE IN THAT CLOSURE (gates/zeroize-shred/CONTRACT.md §2, a reviewer
// design decision recorded so it stays contestable). The error-variable fix is correct and UNOBSERVABLE:
// it lives in an unexported closure in package main, which no gate can import, on a path that needs a
// signed bundle to reach. The measurement that settles it — a planted panic() as that closure's first
// statement left the whole suite's verdict set BYTE-IDENTICAL across 38 gate dirs. Nothing executes it.
// So the composition moves where the gates can drive it, and the failing sub-operation becomes an
// argument rather than a hardware state.
//
// L0 core: stdlib only (the core-is-the-floor depguard rule, .golangci.yml). No crypto, no keychain, no
// privilege — the decision here is purely "did the thing I was told to destroy stop being there".
// Implemented to gates/zeroize-shred/CONTRACT.md, which was written before this file existed.
package cryptoshred

import (
	"errors"
	"fmt"
	"strings"
)

// Half is one destructible thing on the irreversible path: the operation that destroys it, and an
// INDEPENDENT observation of whether it is still there afterwards. The two must not be the same call —
// "Destroy returned nil" is precisely the evidence this package exists to stop accepting.
type Half struct {
	// Name is operator-facing and appears verbatim in the failure: "Secure-Enclave wrapping key",
	// "wrapped-DEK blob". A partial shred that does not say WHICH half survived is not legible.
	Name string

	// Destroy performs the destruction. Its error is never discarded.
	Destroy func() error

	// Gone observes, AFTER Destroy has run, whether the thing is no longer there. It reports (false, nil)
	// for something still present, and a non-nil error when it cannot tell — which is never "it is gone".
	Gone func() (bool, error)
}

// survivor is one half that was not observed destroyed, with the reason an operator needs in order to
// know what to do next: -25308 is a locked keychain (unlock and retry), -34018 is a missing entitlement
// (this binary can never shred), EACCES on the blob's directory is a filesystem problem.
type survivor struct {
	name  string
	cause error // nil when Destroy and Gone both succeeded and the thing was simply STILL THERE
}

// ShredError is the refusal. It carries the survivors as a typed value rather than only as a sentence,
// so Survived does not have to re-parse the message it just formatted — a report that can drift from the
// error it describes is the same class of defect one layer up.
type ShredError struct{ survivors []survivor }

// Error names every surviving half and its cause, in the order the halves were given. The message is
// what an operator reads at the confirm boundary, so it leads with the count: "some of it failed" and
// "all of it failed" are different situations and the first word should already say which.
func (e *ShredError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "cryptoshred: %d half(s) survived the crypto-shred — the mission is still recoverable", len(e.survivors))
	for _, s := range e.survivors {
		b.WriteString("; ")
		b.WriteString(s.name)
		if s.cause != nil {
			b.WriteString(" (")
			b.WriteString(s.cause.Error())
			b.WriteString(")")
		} else {
			b.WriteString(" (destroy reported success and it is STILL THERE)")
		}
	}
	return b.String()
}

// Unwrap exposes the causes so errors.Is/As reach the underlying failure — the operator shell wraps this
// error and gates/operator's G-OP-e asserts the cause survives the wrapping. A refusal that replaces the
// cause with a generic one is a partial shred reported as an authorization problem.
func (e *ShredError) Unwrap() []error {
	var out []error
	for _, s := range e.survivors {
		if s.cause != nil {
			out = append(out, s.cause)
		}
	}
	return out
}

// Shred runs EVERY half — including the ones after a failure — and returns nil IF AND ONLY IF every half
// was destroyed without error AND then observed gone. Any other outcome returns a non-nil error naming
// every half that survived or could not be observed, together with the cause for each.
//
// A HALF THAT DOES NOT RETURN IS ONE OF THOSE OUTCOMES, and it is the one this composition had no
// vocabulary for (obligation 5, gates/zeroize-shred/CONTRACT.md §5): a half whose Destroy or Gone panics
// is a SURVIVOR whose cause carries what killed it, the halves after it are still attempted, and the
// panic does not escape. Nothing else about the report changes — see deathError. The alternative, making
// every half individually panic-proof, is refused in §5 with the argument: it is per-half, unobservable,
// and spread across three packages, so it is one new half away from being false again, and this project
// has now added a fourth half once.
//
// deathError is what a half that DID NOT RETURN becomes: an ordinary error, in the ordinary place
// (survivor.cause), so Error(), Unwrap() and Survived() need no special case for it. That is the whole
// reason the recovery lives here rather than at the call sites — the report's shape does not change.
//
// OPEN-FINDINGS 24STAGE-P5, gates/zeroize-shred/CONTRACT.md §5. MEASURED before this type existed: the
// fourth half's Destroy allocated an artefact's APPARENT size (services/knowledge/seal_db.go), so a sparse
// file past the allocator killed it mid-flight; the staging half is LAST, so the key halves had already
// run; and what the operator received at /v1/operator/zeroize was a bare EOF — no status, no body, no
// survivor list, ShredError never assembled. A third outcome this package had no vocabulary for: not
// destroyed, not survived-and-named, but the destroyer died holding the pen.
//
// THE WORD "panic" IS DELIBERATELY NOT IN THE MESSAGE. It is operator-facing text at a confirm boundary,
// and "the destruction of X did not complete" is what they can act on; the runtime's own words for what
// went wrong follow it verbatim.
type deathError struct {
	name  string // the half, as the operator reads it
	stage string // "destruction" or "observation" — different remedies, so they are never merged
	value any    // whatever was thrown
}

func (e *deathError) Error() string {
	return fmt.Sprintf("the %s of the %s DID NOT COMPLETE — it stopped mid-flight and was caught here so that "+
		"this report could be made at all: %v", e.stage, e.name, e.value)
}

// Unwrap reaches the thrown value when it is itself an error, so errors.Is/As keep working through a death
// exactly as they do through a returned failure (gates/operator's G-OP-e depends on that chain). A thrown
// value that is not an error has nothing to unwrap to, and saying so is better than inventing a cause.
func (e *deathError) Unwrap() error {
	if err, ok := e.value.(error); ok {
		return err
	}
	return nil
}

// attempt runs one half's destruction and converts a death into a failure. It does NOT convert a death into
// a success: the returned error is non-nil, so the half takes exactly the path a half that errored takes,
// and the observation below still decides the verdict.
func attempt(name, stage string, f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &deathError{name: name, stage: stage, value: r}
		}
	}()
	return f()
}

// observe runs one half's observation under the same rule, and the direction it fails in is the one that
// matters: an observation that DIED reports (false, err) — "I could not tell" — and never (true, ...).
// CONTRACT.md §3's sentence for an observation that did not merely fail but stopped.
func observe(name string, f func() (bool, error)) (gone bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			gone, err = false, &deathError{name: name, stage: "observation", value: r}
		}
	}()
	return f()
}

// Zero halves is an error: a composition that destroys nothing may never report success.
func Shred(halves ...Half) error {
	if len(halves) == 0 {
		return &ShredError{survivors: []survivor{{
			name:  "(no halves)",
			cause: errors.New("Shred was called with nothing to destroy — a composition that destroys nothing may never report success"),
		}}}
	}

	var survivors []survivor
	for i, h := range halves {
		name := h.Name
		if name == "" {
			name = fmt.Sprintf("(unnamed half %d)", i)
		}

		// A half that cannot be run is a survivor, not a skip. Both nil shapes return `nil` from the
		// idiomatic guard, which is indistinguishable at the handler from a shred that worked.
		if h.Destroy == nil || h.Gone == nil {
			survivors = append(survivors, survivor{name: name, cause: fmt.Errorf(
				"half is not wired (Destroy==nil: %v, Gone==nil: %v) — nothing was destroyed and nothing was observed",
				h.Destroy == nil, h.Gone == nil)})
			continue
		}

		// EVERY half is attempted, and only then is the report assembled. Returning here on the first
		// failure — the loop anyone writes without thinking — leaves more of the mission recoverable
		// than the operator asked for, and the report cannot name every survivor unless every half was
		// tried. A locked keychain is not a reason to also leave the wrapped blob sitting on disk.
		//
		// ...AND A HALF THAT DOES NOT RETURN AT ALL IS ONE OF THOSE FAILURES (obligation 5). attempt() is
		// what makes "every half is attempted" true for a half that DIES rather than only for one that
		// errors: without it the panic unwinds past this loop and the report is never assembled at all.
		derr := attempt(name, "destruction", h.Destroy)

		// THE ORACLE IS THE OBSERVATION, NEVER THE ATTEMPT. Gone is asked even when Destroy failed: a
		// Destroy that errors after doing the work is possible (SecItemDelete's status is not the
		// keychain's state), and the operator's question is about the thing, not about the call. It is
		// asked even when Destroy DIED, for the same reason and more so: a destruction that stopped
		// half-way is exactly the state the observation exists to describe.
		gone, gerr := observe(name, h.Gone)
		switch {
		case gerr != nil:
			// "I cannot tell whether it is gone" is never "it is gone". This is the direction in which
			// being wrong is unrecoverable, so only positive evidence counts.
			cause := gerr
			if derr != nil {
				cause = fmt.Errorf("%w; and the observation could not be made either: %w", derr, gerr)
			}
			survivors = append(survivors, survivor{name: name, cause: cause})
		case !gone:
			survivors = append(survivors, survivor{name: name, cause: derr}) // derr may be nil: THE finding
		case derr != nil:
			// Observed gone, but the destruction reported an error. The observation is the oracle and it
			// says the thing is not there — but an error on the irreversible path is never discarded, so
			// it is reported as a survivor rather than silently accepted. Fail-closed: an operator who
			// re-runs zeroize on a mission that is already destroyed loses nothing.
			survivors = append(survivors, survivor{name: name, cause: fmt.Errorf(
				"destroy reported an error and the thing was then observed GONE — refusing to call that a "+
					"clean shred: %w", derr)})
		}
	}

	if len(survivors) == 0 {
		return nil
	}
	return &ShredError{survivors: survivors}
}

// Survived returns the names of the halves that were still there, or could not be observed, after a
// failed Shred — in the order they were given. It returns nil for a nil error and for any error that did
// not come from Shred.
func Survived(err error) []string {
	var se *ShredError
	if err == nil || !errors.As(err, &se) {
		return nil
	}
	names := make([]string, 0, len(se.survivors))
	for _, s := range se.survivors {
		names = append(names, s.name)
	}
	return names
}
