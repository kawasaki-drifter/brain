// Package classification makes a document markable (docs/02 L2.7; gates/L2.7/CONTRACT.md §2). It is a
// pure, dependency-free package: no DB, no HTTP, no I/O. The vocabulary type and the four ingest-time
// decisions (C1/C2/C3/C4) are functions over Mark values the caller already has in hand — wiring a real
// document's machine-readable mark and a provisioning manifest into Resolve's two arguments is the
// caller's job (gates/L2.7/CONTRACT.md §1/§3).
package classification

import (
	"errors"
	"fmt"
)

// Mark is one value from a CLOSED, facility-configured vocabulary — never free text. "" is never a
// valid Mark on the wire or in storage. Unmarked is the explicit "carries no mark" literal: an operator
// CHOOSES it at provision; ingestion never defaults an unmarked document to it silently (C2).
type Mark string

const Unmarked Mark = "UNMARKED"

// Scheme is the facility's configured vocabulary, ascending by sensitivity. Unmarked is implicitly a
// member of every Scheme at the bottom rank; Levels must not repeat it.
type Scheme struct {
	Levels []Mark
}

var ErrOutOfScheme = errors.New("classification: mark is outside the configured scheme")
var ErrNoMark = errors.New("classification: document carries no machine-readable mark and no operator-supplied mark")

// NewScheme refuses a scheme that cannot classify anything: zero levels, a duplicate, an empty level, or
// one that lists Unmarked explicitly (ambiguous with the implicit rank-0 member).
func NewScheme(levels []Mark) (Scheme, error) {
	if len(levels) == 0 {
		return Scheme{}, fmt.Errorf("classification: a scheme needs at least one level")
	}
	seen := make(map[Mark]bool, len(levels))
	for _, l := range levels {
		if l == "" {
			return Scheme{}, fmt.Errorf("classification: a level cannot be the empty string")
		}
		if l == Unmarked {
			return Scheme{}, fmt.Errorf("classification: %q is implicit at rank 0, not a configurable level", Unmarked)
		}
		if seen[l] {
			return Scheme{}, fmt.Errorf("classification: duplicate level %q", l)
		}
		seen[l] = true
	}
	out := make([]Mark, len(levels))
	copy(out, levels)
	return Scheme{Levels: out}, nil
}

// Valid reports whether m is Unmarked or one of s.Levels.
func (s Scheme) Valid(m Mark) bool {
	return s.rank(m) >= 0
}

// rank returns Unmarked's implicit rank 0, a configured Level's 1-based position, or -1 if m is neither.
func (s Scheme) rank(m Mark) int {
	if m == Unmarked {
		return 0
	}
	for i, l := range s.Levels {
		if l == m {
			return i + 1
		}
	}
	return -1
}

// Resolve is the ingest-time decision (C1, C2, C4). See CONTRACT.md §2 for the full branch table: the
// document's own machine mark always wins when present and valid; an out-of-scheme machine mark refuses
// outright and never falls through to operatorMark; absent both, Resolve fails closed with ErrNoMark.
func (s Scheme) Resolve(machineMark, operatorMark Mark) (Mark, error) {
	if machineMark != "" {
		if !s.Valid(machineMark) {
			return "", ErrOutOfScheme
		}
		return machineMark, nil
	}
	if operatorMark != "" {
		if !s.Valid(operatorMark) {
			return "", ErrOutOfScheme
		}
		return operatorMark, nil
	}
	return "", ErrNoMark
}

// Max returns the highest-ranked member of ms under s (C3). Unmarked ranks BELOW every configured Level.
// ms must be non-empty and every element Valid(s); an invalid or absent mark errors rather than being
// silently treated as Unmarked or dropped.
func (s Scheme) Max(ms []Mark) (Mark, error) {
	if len(ms) == 0 {
		return "", fmt.Errorf("classification: Max needs at least one mark")
	}
	best := -1
	var bestMark Mark
	for _, m := range ms {
		r := s.rank(m)
		if r < 0 {
			return "", ErrOutOfScheme
		}
		if r > best {
			best = r
			bestMark = m
		}
	}
	return bestMark, nil
}

// UnknownMark is the portion mark an UNKNOWN (uncited) line carries: always the envelope's own banner
// (C3) — named rather than inlined so a caller cannot quietly substitute Unmarked for an uncited line.
func UnknownMark(envelopeBanner Mark) Mark { return envelopeBanner }
