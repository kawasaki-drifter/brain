// Package capability is the registration primitive and the status ledger (docs/02-DELIVERABLES.md
// D0.4/D0.5). It makes two things impossible: a capability that exists as a name with no handler
// behind it (docs/04 #3), and a status that drifts from what the build has actually run (docs/04 #15).
//
// Implemented to gates/D0/CONTRACT.md, which was written without reading this file.
package capability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"

	"brain/core/artefact"
)

// Handler does the work. There is no capability without one.
type Handler func(ctx context.Context, in []byte) (out []byte, err error)

// Capability has ONLY unexported fields, so a struct literal from another package cannot set a
// handler — New is the only door. Narrow, not absent (Go cannot make a nil func a compile error).
type Capability struct {
	name string
	h    Handler
}

// New is the only constructor. h is positional and required — New("x") is a compile error. A nil
// handler is refused here, at construction: a capability with no handler is a name pointing at nothing.
func New(name string, h Handler) (Capability, error) {
	if name == "" {
		return Capability{}, fmt.Errorf("capability: empty name")
	}
	if h == nil {
		return Capability{}, fmt.Errorf("capability %q: nil handler — a capability without a handler "+
			"is a name pointing at nothing (docs/04 #3)", name)
	}
	return Capability{name: name, h: h}, nil
}

// Name returns the capability's name.
func (c Capability) Name() string { return c.name }

// State is a capability's runtime truth.
type State string

const (
	NeverFired State = "never-fired"
	Exercised  State = "exercised"
)

// Registry holds the registered capabilities and the durable, build-scoped exercised ledger.
type Registry struct {
	mu         sync.Mutex
	build      string // sha256 of the running executable — the ledger is keyed by (build, name)
	ledgerPath string
	caps       map[string]Capability
	exercised  map[string]bool
}

// ledgerFile is the on-disk format, and it is CONTRACT (gates/D0/CONTRACT.md): the G0.4f gate must be
// able to WRITE a foreign-build ledger to prove this one does not honour it.
type ledgerFile struct {
	Build     string   `json:"build"`
	Exercised []string `json:"exercised"`
}

// NewRegistry opens (or starts) the ledger at ledgerPath. The ledger is keyed by the sha256 of the
// RUNNING EXECUTABLE, not by name alone: a later build that changes a handler under a reused name must
// NOT inherit the old `exercised` (docs/04 #7 — the trust-tier-bound-to-a-tag defect wearing a status
// badge). Absent, unparseable, or a foreign build's ledger ⇒ everything never-fired — never an error
// that stops the process, because a status ledger that can refuse to boot the box is worse than none.
func NewRegistry(ledgerPath string) (*Registry, error) {
	build, err := executableHash()
	if err != nil {
		return nil, err
	}
	r := &Registry{
		build:      build,
		ledgerPath: ledgerPath,
		caps:       map[string]Capability{},
		exercised:  map[string]bool{},
	}
	r.load()
	return r, nil
}

func executableHash() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("capability: locating executable: %w", err)
	}
	f, err := os.Open(exe) // #nosec G304 -- os.Executable() is not attacker-controlled
	if err != nil {
		return "", fmt.Errorf("capability: opening executable: %w", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("capability: hashing executable: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// load reads the ledger and honours it only if the build identity matches. Any failure — missing,
// unparseable, foreign build — leaves the exercised set empty (all never-fired). Never an error.
func (r *Registry) load() {
	// BOUNDED BEFORE IT IS ATTEMPTED, and this site is NOT in gates/bounded-read/CONTRACT.md §1's enumeration
	// of eight — it is the ninth, found by firing the round's own grep at the whole tree rather than at the
	// eight the row listed (builder hole H-r10-2). The ledger is written by this product, so it is one step
	// further from "an artefact this process did not create" than the other eight; it is still a whole-file
	// read of a path in the run directory whose size no code decides, and the difference between the two is a
	// judgement about the threat model rather than about the mechanism. Bounding it costs one fstat.
	//
	// The refusal path is the one this function already had: any failure leaves the exercised set empty, all
	// capabilities never-fired. That is deliberately the pessimistic direction — an unreadable ledger must
	// never be inherited as "everything was exercised".
	b, err := artefact.ReadWhole(r.ledgerPath, artefact.ControlFileMax)
	if err != nil {
		return
	}
	var lf ledgerFile
	if json.Unmarshal(b, &lf) != nil {
		return
	}
	if lf.Build != r.build {
		return // a different build's ledger is not inherited
	}
	for _, n := range lf.Exercised {
		r.exercised[n] = true
	}
}

// Register takes a Capability — never a name. The zero value (nil handler) is refused: unexported
// fields make New the only door, and a registerable zero value would be a second entrance.
func (r *Registry) Register(c Capability) error {
	if c.h == nil {
		return fmt.Errorf("capability: refusing a capability with no handler — construct it with New")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.caps[c.name]; dup {
		return fmt.Errorf("capability %q already registered", c.name)
	}
	r.caps[c.name] = c
	return nil
}

// Names is derived from the registration map — there is no second list to drift from it.
func (r *Registry) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.caps))
	for n := range r.caps {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Invoke runs the handler and records first SUCCESS. A handler that ran and returned an error has NOT
// been exercised — it has never been shown to work (docs/04 #14: "it executed" is not "it worked").
func (r *Registry) Invoke(ctx context.Context, name string, in []byte) ([]byte, error) {
	r.mu.Lock()
	c, ok := r.caps[name]
	r.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("capability %q not registered", name)
	}
	out, err := c.h(ctx, in)
	if err != nil {
		return nil, err // a failed run is not exercised
	}
	r.markExercised(name)
	return out, nil
}

func (r *Registry) markExercised(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.exercised[name] {
		return
	}
	r.exercised[name] = true
	r.persist() // best-effort: a ledger that cannot write degrades durability, it does not fail the work
}

// persist writes the ledger atomically (temp + rename). Errors are non-fatal — the exercised fact is
// already set in memory; only its survival across a restart is at stake, never the invoke itself.
func (r *Registry) persist() {
	lf := ledgerFile{Build: r.build, Exercised: make([]string, 0, len(r.exercised))}
	for n := range r.exercised {
		lf.Exercised = append(lf.Exercised, n)
	}
	sort.Strings(lf.Exercised)
	data, err := json.Marshal(lf)
	if err != nil {
		return
	}
	tmp := r.ledgerPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil { // #nosec G306 -- status is not a secret
		return
	}
	_ = os.Rename(tmp, r.ledgerPath)
}

// Status reports each capability's state. It covers the UNION of names registered this process and
// names the (same-build) ledger records as exercised: `exercised` is a durable fact about the build,
// so a capability the build has run reports exercised on restart even before it re-registers — the
// ledger carries it, not the registration. Absent means never registered AND never exercised by this
// build: a name that is absent was never a real capability here, which is the only honest absence. Two
// states, not three — "registered" is the precondition for appearing at all, not a state.
func (r *Registry) Status() map[string]State {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make(map[string]struct{}, len(r.caps)+len(r.exercised))
	for n := range r.caps {
		names[n] = struct{}{}
	}
	for n := range r.exercised {
		names[n] = struct{}{}
	}
	out := make(map[string]State, len(names))
	for n := range names {
		if r.exercised[n] {
			out[n] = Exercised
		} else {
			out[n] = NeverFired
		}
	}
	return out
}
