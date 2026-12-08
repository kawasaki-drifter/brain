package agent

import (
	"fmt"
	"sort"
	"time"

	"brain/api/envelope"
)

// Proactivity Tier 2 — L3.5 (docs/02-DELIVERABLES.md L3.5 · docs/01 §2.4 · docs/00 §4 · docs/04 #3).
//
// Implemented to gates/L3/CONTRACT.md §L3.5, written without reading the gate's implementation.
//
// The governing rule (docs/01 §2.4): the model never decides that something is important —
// DETERMINISM decides whether/how to surface; the model only decides what to say once surfacing is
// justified. So this whole machine takes NO model, reads NO wall clock (the clock is passed), and is
// a plain function that RETURNS the list — Tier 3 (push/alarm) is unconstructable here, not merely
// unbuilt (docs/00 §4: absence is the honest representation of absence).

// Surfaced is one entry of the Tier-2 "worth a look" list: the record it points at, and WHY it
// surfaced. Why is non-empty for every emitted entry — an entry with no reason is a Tier-3 alarm
// wearing a Tier-2 badge (docs/01 §2.4). Exposing Why (not just an ordered id list) is what lets a
// gate observe the ACT — that a reason was computed — not merely a proxy for it (docs/04 #2).
type Surfaced struct {
	Entry envelope.Envelope // one of the input candidates (never a phantom — docs/04 #3)
	Why   string            // non-empty; why this record is worth a look
}

// Rank is L3.5 — the WHOLE proactivity machine. It orders the candidate records by deterministic
// salience and returns the "worth a look" list, one Surfaced per candidate. It invents none (no
// phantom) and drops none: the presentation THRESHOLD — the top-K cut the operator actually sees —
// is L5.2's concern, not the ranker's.
//
// The order is TOTAL and STABLE and a function of the candidates' CONTENT, never their input
// position: primary signal is RECENCY (a newer record is worth a look before an older one), and ties
// break by the record's ID — a content-derived key, so permuting the input yields the identical
// output order. `now` anchors recency deterministically; it is the ONLY clock (never time.Now()
// inside), which is what makes the ranking reproducible.
//
// The salience FORMULA (recency-primary, ID tie-break) is a builder choice — docs/ pins the concept
// (deterministic ordering, each entry reasoned), not a scoring function; any deterministic total
// order satisfies the frozen properties.
func Rank(now time.Time, candidates []envelope.Envelope) []Surfaced {
	// Rank a COPY — never reorder the caller's slice (the store's read must not be mutated by a
	// read-only ranking), and the copy is what the deterministic sort operates on.
	ranked := make([]envelope.Envelope, len(candidates))
	copy(ranked, candidates)

	// A STRICT total order: distinct (Time, ID) pairs never compare equal, so the result does not
	// depend on sort stability OR on input position. Newer first; ties (same Time) broken by ID,
	// a content-derived key — this is what makes the order reproducible (a) and permutation-
	// invariant (b), and it is why an unstable sort or a map range (which would fall back on input
	// position / hash order) reddens the gate.
	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if !a.Time.Equal(b.Time) {
			return a.Time.After(b.Time) // newer record is more salient
		}
		return a.ID < b.ID // content-derived tie-break — never input position
	})

	out := make([]Surfaced, len(ranked))
	for i, e := range ranked {
		out[i] = Surfaced{Entry: e, Why: whySurfaced(now, e)}
	}
	return out
}

// whySurfaced computes the reason a record is worth a look, from the record's OWN fields — a real
// computed reason, never a constant badge. It names the record's provenance (class + kind) and its
// recency relative to `now`, which is the salience signal Rank actually ordered on, so the operator
// can see WHY it rose. It is always non-empty: Kind and Class are a closed, non-empty set on any
// valid envelope (envelope.Validate), and the recency phrase is always present.
func whySurfaced(now time.Time, e envelope.Envelope) string {
	return fmt.Sprintf("%s %s record, %s", e.Class, e.Kind, recency(now, e.Time))
}

// recency renders how fresh a record is relative to now, deterministically (a function of the passed
// clock, never a hidden read). A record stamped in the future (t after now) is the freshest of all —
// reported as such rather than as a negative age.
func recency(now, t time.Time) string {
	if t.After(now) {
		return "stamped ahead of now"
	}
	age := now.Sub(t).Round(time.Minute)
	if age == 0 {
		return "just now"
	}
	return fmt.Sprintf("%s old", age)
}
