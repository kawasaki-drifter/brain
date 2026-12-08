// Package wallablate is the SC_WALL_ABLATE measurement-only guard-bypass switch (24RETR-P43, "unit 1
// split"). It is read from both api/grounding and services/inference, which do not import each other,
// so it imports nothing beyond the standard library. gates/wall-ablate/CONTRACT.md is the frozen spec.
package wallablate

import (
	"os"
	"sort"
	"strings"
	"sync"
)

const (
	GuardEntity       = "entity"
	GuardNumeric      = "numeric"
	GuardAdjunct      = "adjunct"
	GuardFrame        = "frame"
	GuardEnumeration  = "enumeration"
	GuardContentFloor = "content-floor"
	GuardEffortLow    = "effort-low"
)

var (
	mu    sync.RWMutex
	armed bool
	names map[string]bool
)

// Arm parses SC_WALL_ABLATE (comma-separated, from the names above) and records it, but the result is
// LIVE only when staged is true. Called once, at boot, from cmd/scd/main.go, with staged set to
// whatever THIS boot's own effectiveSECustody decision resolved, inverted. Called with staged=false, or
// never called at all, Ablated returns false unconditionally for every name regardless of
// SC_WALL_ABLATE's content — the fail-closed default.
func Arm(staged bool) {
	mu.Lock()
	defer mu.Unlock()
	armed = staged
	parsed := map[string]bool{}
	for _, n := range strings.Split(os.Getenv("BRAIN_WALL_ABLATE"), ",") {
		n = strings.TrimSpace(n)
		if n != "" {
			parsed[n] = true
		}
	}
	names = parsed
}

// Ablated reports whether the named mechanism is bypassed for measurement THIS boot.
func Ablated(name string) bool {
	mu.RLock()
	defer mu.RUnlock()
	return armed && names[name]
}

// Names returns the names Arm parsed from SC_WALL_ABLATE, sorted, regardless of staged — for the boot
// log line only; it does not report whether any of them is actually live (that is Ablated's job).
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Reset clears Arm's recorded state back to the pre-boot default (never armed, nothing bypassed).
// Test-only — production code never calls it.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	armed = false
	names = nil
}

// StagedFromCustody is the ONE inversion that decides whether this boot may ever arm the switch:
// staged when, and only when, this boot did NOT resolve Secure-Enclave custody. cmd/scd/main.go calls
// wallablate.Arm(wallablate.StagedFromCustody(effectiveSECustody)) — pulling the inversion into this
// pure function makes it a package-internal fact, testable for both inputs without a real boot.
func StagedFromCustody(effectiveSECustody bool) bool {
	return !effectiveSECustody
}
