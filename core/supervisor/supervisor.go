// Package supervisor is the recovery decision core's first half: the semantic canary (L0.1) and the
// failure classifier (L0.2, classify side). A minimal, Python-free watchdog — health is liveness PLUS
// a semantic canary (docs/01-ARCHITECTURE.md §5.1), and a failure is CLASSIFIED before it can reach the
// playbook selector (§5.2), so a throttled model is never handed a restart.
//
// Implemented to gates/L0/CONTRACT.md, which was written without reading this file. core/ is Python-free.
package supervisor

import "time"

// Golden is the canary's fixed expected answer. A fixed prompt + fixed seed make the served model's
// response deterministic, so the whole answer is checkable, not merely its shape. PRODUCTION owns this
// value; the gate references it rather than supplying its own (docs/04 #1).
//
// LOGIC-ONLY placeholder: the true Golden is the byte-exact completion the served model emits for the
// canary's fixed prompt/seed/max-tokens — established when the live probe is wired (L0.6-adjacent, not
// this pass). It is deliberately a non-empty, fixed string so Canary is a real answer check and not a
// "non-empty" check. Carried as a HOLE in REPORT-L0.md.
var Golden = "The recovery canary is alive."

// LatencyBound is the canary's asserted upper bound. A correct answer that arrives too late is a
// degenerate/throttled state, not a healthy one — a thermally-throttled model can still produce the
// golden text, just slowly. Non-zero so the bound is real. The true value is a measured budget for a
// tiny-max-tokens probe on the target machine (Dave's, L0.6-adjacent); this is a placeholder.
var LatencyBound = 2 * time.Second

// Canary reports whether a service's semantic-canary response is HEALTHY: true IFF the response equals
// Golden AND latency is within LatencyBound. A live-but-degenerate model — the port answered, the text
// is garbage — returns false, and so does a correct answer that breached the latency bound. It is a
// real predicate: it can, and on a degenerate model MUST, say "no" (docs/04 #8).
func Canary(response string, latency time.Duration) bool {
	return response == Golden && latency <= LatencyBound
}

// Class is the classified failure signal — the input to the selector, computed from raw health.
type Class int

const (
	Healthy                 Class = iota // live and the canary passed
	Down                                 // not answering (or degenerate with no thermal cause): restartable
	DegenerateByThrottle                 // canary failed WHILE thermal telemetry showed pressure
	ModelServerUnresponsive              // NEW: CanaryOK held, but the model server's own probe did not (24SERVE-P1)
	RosterDegraded                       // NEW: CanaryOK (and ModelServerDown) held, but the attested artefact did not (24LOADOUT-P7)
)

// String renders a Class for gate/diagnostic messages (the gates print `%v`).
func (c Class) String() string {
	switch c {
	case Healthy:
		return "Healthy"
	case Down:
		return "Down"
	case DegenerateByThrottle:
		return "DegenerateByThrottle"
	case ModelServerUnresponsive:
		return "ModelServerUnresponsive"
	case RosterDegraded:
		return "RosterDegraded"
	default:
		return "Class(unknown)"
	}
}

// Signal is the raw per-service health observation, before classification.
type Signal struct {
	Live            bool // the process answered at all (liveness)
	CanaryOK        bool // Canary(...) held for this service's response
	ThermalPressure bool // thermal telemetry showed pressure (Moderate/Heavy) at the canary failure
	ModelServerDown bool // NEW: a budgeted direct probe of the model server itself failed (24SERVE-P1)
	RosterMismatch  bool // NEW: the loadout's attested digest no longer matches the store (24LOADOUT-P7)
}

// Classify reduces a raw Signal to a Class. A passing canary is Healthy — UNLESS a separate, direct probe
// of the model server itself failed (ModelServerDown), in which case it is ModelServerUnresponsive: scd's
// own canary can hold while the model server it depends on is independently wedged (measured 2026-10-14,
// a foreign job left a shared Ollama unresponsive for ~2h while scd itself stayed up). A canary failure
// that coincides with thermal pressure is DegenerateByThrottle — NOT Down — because that distinction is
// the ONLY thing standing between a throttled model and a restart it must never receive (§5.2): restarting
// a throttled model does not cool the chip; it burns the circuit-breaker's budget against a problem
// restart structurally cannot solve. A canary failure WITHOUT thermal pressure (a genuinely dead or
// cold-but-degenerate model) folds into Down, where restart is the defensible remedy. ModelServerDown is
// consulted ONLY when CanaryOK holds — once the canary has already failed, the pre-existing
// throttle/down classification governs, undisturbed (L0.2a's own precedence rule).
//
// L0.2b amendment: a THIRD probe, RosterMismatch, is consulted the same way and under the same
// CanaryOK-only guard — scd's own canary can hold AND the model server can be responsive while the
// artefact actually loaded no longer matches what the signed loadout attests (measured 2026-10-25: the
// manifest changed under the appliance's feet and "superd reported healthy throughout" for hours). When
// both ModelServerDown and RosterMismatch are true, ModelServerDown wins: the engine being unreachable
// is the more actionable fact than a digest mismatch on an engine you cannot currently reach.
func Classify(s Signal) Class {
	if s.CanaryOK {
		if s.ModelServerDown {
			return ModelServerUnresponsive
		}
		if s.RosterMismatch {
			return RosterDegraded
		}
		return Healthy
	}
	if s.ThermalPressure {
		return DegenerateByThrottle
	}
	return Down
}
