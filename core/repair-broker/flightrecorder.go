// Flight recorder + heal-loop hysteresis (L0.4, deterministic half). Implemented to
// gates/L0/CONTRACT.md §L0.4, written without reading its gate. core/ is Python-free.
//
// The flight recorder is a structured, local record of playbook firings (docs/01 §5.5); hysteresis
// reads it back: the SAME playbook firing n times within an M-minute window stops healing and
// escalates (§5.6). This reproduces v1's fix — a self-heal loop that thrashed green-amber-green
// forever instead of escalating, "the difference between self-healing and self-thrashing." The
// decision is a pure function of recorded history and a caller-supplied timestamp per firing: the
// recorder never reads the wall clock, so the M-minute window is checkable without real waiting.

package repair

import (
	"sort"
	"time"
)

// Firing is one recorded playbook execution: which playbook ran, and WHEN. The timestamp is supplied
// by the caller (the heal loop's clock), not read from the wall clock here, so the hysteresis decision
// stays a pure function of recorded history (docs/01 §5.5, CONTRACT.md §L0.4).
type Firing struct {
	ID PlaybookID
	At time.Time
}

// FlightRecorder is the structured, local-only record of playbook firings (docs/01 §5.5) and the
// substrate for heal-loop hysteresis (§5.6). It RETAINS every firing so the decision can read the
// history back — a recorder that forgot could not escalate on repetition. n and window are the
// hysteresis threshold: n same-id firings inside a window-length span trip escalation.
type FlightRecorder struct {
	n       int
	window  time.Duration
	firings []Firing
}

// NewFlightRecorder builds an empty recorder with a hysteresis threshold: the SAME playbook firing
// `n` times within a span of length `window` ("N times in M minutes", docs/01 §5.6) trips escalation.
func NewFlightRecorder(n int, window time.Duration) *FlightRecorder {
	return &FlightRecorder{n: n, window: window}
}

// Record appends a firing to the recorder. History is retained; nothing ages out (aging/reset is an
// unfrozen policy, CONTRACT.md §L0.4 deferred).
func (r *FlightRecorder) Record(f Firing) {
	r.firings = append(r.firings, f)
}

// Escalated reports whether hysteresis has TRIPPED: true IFF SOME SINGLE playbook id has at least `n`
// recorded firings whose timestamps ALL fall within a span of length <= `window` ("the same playbook
// firing N times in M minutes", docs/01 §5.6). Both directions matter (docs/03 §4):
//   - a flapping loop (n same-id firings inside the window) MUST escalate — else it thrashes forever;
//   - too few firings, firings spread beyond the window, or n firings split across DIFFERENT playbooks
//     MUST NOT escalate — else a healthy service is taken red and nothing heals.
//
// Per playbook, the firing times are sorted and a sliding window of n consecutive firings is checked:
// if any n adjacent (in time) same-id firings span <= window, that playbook is oscillating. "Same
// playbook" is load-bearing — firings are bucketed by id, never counted in aggregate.
func (r *FlightRecorder) Escalated() bool {
	if r.n <= 0 {
		return false
	}

	byID := make(map[PlaybookID][]time.Time)
	for _, f := range r.firings {
		byID[f.ID] = append(byID[f.ID], f.At)
	}

	for _, times := range byID {
		if len(times) < r.n {
			continue
		}
		sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
		// Any n consecutive sorted firings whose outer pair spans <= window is an oscillation. The
		// tightest such span for a run of n is always between adjacent-in-time firings, so scanning
		// consecutive windows is sufficient.
		for i := 0; i+r.n-1 < len(times); i++ {
			if times[i+r.n-1].Sub(times[i]) <= r.window {
				return true
			}
		}
	}
	return false
}
