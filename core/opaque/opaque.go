// Package opaque turns a MISSION-DERIVED string into a value that cannot be printed.
//
// OPEN-FINDINGS `24SPILL-P1` (HIGH, prover pass 80), `gates/operator-log/CONTRACT.md` §9 `G-OPLOG-c`.
//
// THE FINDING, IN ONE SENTENCE. `24OPLOG-P1` gave the supervised child's diagnostics somewhere durable to
// arrive — and arriving is the harm. `cmd/superd` opens `runDir/target.log` and hands it to `cmd/scd` as
// fd 1 and fd 2, so every `log.Printf` in the service lands in plaintext on the volume that carries the
// sealed store, `mode 0644`, OUTSIDE the seal. Crypto-shred destroys what is ENCRYPTED under the DEK;
// this is not, so a completed, honest zeroize leaves it byte-intact and a captured box yields it. The
// prover measured a classified document's full path there after the ORDINARY provisioning path took its
// ordinary text-only refusal — no adversary, no fault injection.
//
// THE PERIMETER, AND IT IS THE PART WORTH ARGUING WITH. A value is MISSION-DERIVED if its content is
// determined by the operator's corpus or mission: document paths, filenames, chunk ids, document ids, and
// the output of any program whose input is the corpus. Install paths, staging paths, config values and
// product-fixed prose are NOT — they exist identically on a blank box, and treating them as secret would
// leave the operator with a diagnostic channel that says nothing at all.
//
// WHY A TYPE AND NOT A CAREFUL CALL SITE. `24SPILL-P1` is exactly the shape of defect that a rule in a
// comment does not stop: the leaking line was written by a builder who had just read the contract, and it
// leaked through `%s` of a value nobody thought of as mission data. So the discrimination is carried by
// the TYPE (b47's law) rather than by the caller's care, and the value leaves only through a call named
// Reveal. Disclosure becomes a thing you have to write down, and therefore a thing a grep can find.
//
// WHY THE WALL IS NOT A METHOD, WHICH IS WHAT THIS PACKAGE FIRST SHIPPED (`24SPILL-P5`, prover pass 81).
// The first version held the value in a string field and relied on fmt.Formatter to intercept every verb.
// That is a wall exactly one method wide, and `fmt` walks round it: `printValue` consults Formatter only
// when `value.CanInterface()`, which is FALSE for a field reached through an UNEXPORTED name — so
// `struct{ r Ref }` under `%+v` fell through to reflection, and `reflect.Value.String()` reads an
// unexported string field perfectly well. 128 of 246 informative cells of `gates/opaque`'s matrix
// disclosed, and `Reveal` was called by none of them. WHETHER THE VALUE WAS WITHHELD DEPENDED ON THE FIELD
// VISIBILITY OF SOMEBODY ELSE'S STRUCT.
//
// So the value is not in a field any more: it lives in a CLOSURE. Reflection over a func yields a code
// pointer, and a closure's captured variables are not reachable through `reflect` at all — not by fmt's
// good manners but by construction, which is the difference between a wall and a convention. Format and
// String remain, and they are no longer the guarantee: they are what makes the withheld form READABLE.
// A future verb, a future container, and any reflective printer that has never heard of this package all
// get the same nothing.
//
// WHAT THIS PACKAGE DOES NOT DECIDE. It does not choose where the operator's copy goes. `24SPILL-P1`
// gives two resolutions and routes the choice to the operator; this is the machinery of the second
// ("stop the producers emitting mission-derived substrings; the operator gets a count and an opaque
// handle"), and it is silent about the first. It is also not a redactor: it does not scan text for
// secrets, because a scanner that misses is a scanner that reports success (`docs/04` #3). A caller
// declares a value mission-derived; nothing here guesses.
package opaque

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// handleKey keys the per-value handle, and it is CSPRNG material minted once per process.
//
// WHY NOT A BARE DIGEST, which is what one reaches for first. A handle exists so a developer reading the
// diagnostic channel can tell that the line refers to the same thing the operator saw in the UI. A bare
// sha256 of a mission-derived string would do that — and it would also be CONFIRMABLE BY GUESSING: a
// document filename is low-entropy, so anyone holding the captured file can test a candidate name against
// the digest and get a yes. That reinstates the finding through the fix. Under a secret key it cannot,
// and the correlation the handle exists for is unaffected because both channels are the same process.
//
// PER-PROCESS, NOT PER-VALUE. A fresh random per Ref would also be unguessable, and it would break the
// one thing handles are for: two mentions of the same document within a boot must carry the same handle.
// Across boots they must NOT, and a per-process key gives that for free.
var handleKey = mintHandleKey()

func mintHandleKey() []byte {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		// Unreachable on every platform this appliance ships to (crypto/rand does not fail on Darwin), and
		// a panic is still the right answer if it ever does: the alternative is a predictable key, which is
		// a handle that discloses, which is the finding this package exists to close. Failing loudly at
		// process start beats disclosing quietly for the life of the box.
		panic("opaque: no CSPRNG for the handle key: " + err.Error())
	}
	return k
}

// Ref is a mission-derived string that has been made unprintable.
//
// The zero Ref is a valid EMPTY ref and renders as one — a caller that forgot to Wrap gets an obviously
// empty line rather than a leak.
//
// THE VALUE IS IN THE CLOSURE, NOT IN A FIELD, and that is the whole of `24SPILL-P5`'s fix (see the package
// doc). Everything reflection can see of a Ref is a code pointer and the handle, and the handle is the one
// thing that is SAFE to see — it is what the operator correlates on, and it is keyed (above).
//
// NOTHING DERIVED FROM THE VALUE IS STORED EITHER, and that is deliberate rather than tidy: a `bytes int`
// field would be read by the same reflection that used to read the string, and the LENGTH of a document
// path is not nothing. The counts Format publishes are computed at render time, so they exist only in the
// rendering that was asked for.
//
// A func field makes Ref NON-COMPARABLE — `==` and use as a map key are compile errors. That is a real
// cost and it is accepted rather than unnoticed: a Ref is a carrier for a value you have declared you will
// not look at, so comparing two of them is a question about the values, and the answer to that question is
// Handle() (equal within a process iff the values are equal), which is the audited route.
type Ref struct {
	reveal func() string
	handle string
}

// Wrap declares v mission-derived. It is the only constructor, and it is deliberately not called
// something like New: the call site should read as an assertion about the DATA.
func Wrap(v string) Ref {
	mac := hmac.New(sha256.New, handleKey)
	_, _ = mac.Write([]byte(v)) // hash.Hash's Write never returns an error (documented, stdlib-wide)
	return Ref{
		reveal: func() string { return v },
		handle: hex.EncodeToString(mac.Sum(nil)[:8]),
	}
}

// plain is the package's own route to the value. It exists so that Format does NOT call Reveal: every
// caller of Reveal is a disclosure and the name is the audit, so a Reveal call inside this package's own
// renderer would make a grep for disclosures return a line that is not one.
//
// The nil check is the zero Ref, which is documented as valid and empty.
func (r Ref) plain() string {
	if r.reveal == nil {
		return ""
	}
	return r.reveal()
}

// Format renders the withheld form for EVERY verb, so there is exactly one rendering of a Ref no matter
// which verb a caller reached for.
//
// THIS IS NO LONGER THE GUARANTEE AND MUST NOT BE READ AS ONE (`24SPILL-P5`). fmt consults Formatter only
// when it can take the value's interface, which it cannot for a field reached through an unexported name;
// this method is therefore reached on the DIRECT routes and skipped on exactly the routes the finding was
// about. What makes those routes safe is that there is nothing in the struct to print. Format's job is to
// make the withheld form legible — the count and the handle `24SPILL-P1`'s resolution (B) promises the
// operator — rather than to be the wall.
func (r Ref) Format(f fmt.State, verb rune) {
	v := r.plain()
	_, _ = fmt.Fprintf(f, "[mission-derived value withheld (24SPILL-P1): %d bytes, %d line(s), handle=%s]",
		len(v), lines(v), r.handle)
}

// String is Format's rendering by another route, for the callers that build a string rather than a
// format. It exists so that reaching for the obvious method never reaches the value.
func (r Ref) String() string { return fmt.Sprintf("%v", r) }

// Handle is the correlation token: safe to put on any channel, and the same for the same value within one
// boot. It is what lets a withheld log line and the operator's UI refer to the same thing.
func (r Ref) Handle() string { return r.handle }

// There is deliberately no exported Len: the count `24SPILL-P1`'s resolution asks for ("the operator gets
// a COUNT and an opaque handle") is already in Format's rendering, so an exported accessor would have no
// caller — and A03 could not tell anyone, because its scan is blind to exported METHODS (a03-method-
// blindspot, measured at 34 by prover pass 75). An export the tree's own detector cannot see is one the
// author has to decline by hand.

// Reveal returns the mission-derived value itself.
//
// EVERY CALLER OF THIS IS A DISCLOSURE, AND THAT IS THE POINT: the name is the audit. It is legitimate on
// the operator's own channel — the HTTP response body a cleared operator is reading at their UI, which is
// where `24SPILL-P1`'s second resolution says their news belongs — and it is never legitimate on a
// channel that comes to rest on durable storage outside the seal.
func (r Ref) Reveal() string { return r.plain() }

func lines(v string) int {
	if v == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(v, "\n"), "\n") + 1
}
