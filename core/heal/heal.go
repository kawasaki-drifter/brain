// Package heal composes the already-built recovery cores — supervisor (semantic canary + classify) and
// repair (playbook select + allow-listed broker + flight recorder) — into the running self-heal loop
// (BUILD-QUEUE Phase 5 / Track B). docs/01-ARCHITECTURE.md §5, items 1–7.
//
// It invents no policy: each Step sequences frozen cores. The composition lives HERE, above supervisor
// and repair, because repair already imports supervisor — putting the loop in either would make an
// import cycle (gates/heal/CONTRACT.md, H-heal-b). core/ is Python-free; the self-heal reasoning
// depends on it.
//
// Implemented to gates/heal/CONTRACT.md and the four effects in gates/heal/g_heal_loop_test.go, both
// written without reading this file.
package heal

import (
	"context"
	"time"

	repair "brain/core/repair-broker"
	"brain/core/supervisor"
)

// Outcome is what one Step DID — exposed so a gate observes the ACT, not merely the call (docs/04 #2,
// #10). Every field records an effect the loop produced this cycle.
type Outcome struct {
	Class      supervisor.Class  // the classification the loop computed from the raw Signal
	Playbook   repair.PlaybookID // the playbook Select returned for a non-Healthy class ("" if Healthy)
	Remediated bool              // the allow-listed playbook actually RAN (broker.Execute returned nil)
	Escalated  bool              // hysteresis tripped: same playbook n-in-window — go red, stop flapping
	Err        error             // broker.Execute's refusal/error, surfaced (never swallowed)
}

// Loop is the self-heal supervisor's run loop: it holds the frozen cores it composes. Fields are
// unexported so NewLoop is the only door.
type Loop struct {
	broker   *repair.Broker
	recorder *repair.FlightRecorder
	clock    func() time.Time
}

// NewLoop composes the built cores. clock supplies each firing's timestamp, so hysteresis stays a pure
// function of recorded history (core/repair-broker/flightrecorder.go) rather than the wall clock.
func NewLoop(broker *repair.Broker, recorder *repair.FlightRecorder, clock func() time.Time) *Loop {
	return &Loop{broker: broker, recorder: recorder, clock: clock}
}

// Step runs one heal cycle over one observed Signal and returns what it did:
//
//	classify -> (Healthy? stop) -> select -> allow-listed remediate -> record the firing -> read hysteresis
//
// A Healthy signal selects nothing, runs nothing, and records nothing — it only reads the escalation
// state back (docs/01 §5, items 1–7). A non-Healthy signal is classified, its playbook selected (the
// selector, not the loop, guarantees a throttle never selects restart — docs/02 L0.2), then executed
// through the broker whose allow-list is the second line of defence (§5.4): a non-allow-listed playbook
// is refused and RUNS NOTHING, surfaced as Remediated=false with a non-nil Err.
//
// Only a firing that actually RAN is recorded (Execute returned nil): the flight recorder is a record of
// playbook firings (§5.5), and a refused playbook did not fire — recording it would misrepresent history
// and let a config error, not genuine oscillation, trip escalation. (Recorded as a HOLE — the contract's
// pipeline lists record unconditionally; no gate disambiguates.)
//
// repair.NoAutonomousRemedy (D-73, gates/heal/CONTRACT.md amendment, G-HEAL-f/g/h) never reaches Execute:
// it is the selector's explicit "detected, deliberately inert" answer, not a playbook id a broker config
// happens to refuse — branching on the PlaybookID itself (not on Execute's error text) keeps this from
// ever colliding with G-HEAL-c's/G-HEAL-e's genuine allow-list-misconfiguration refusal, which must stay
// a non-nil Err. The Class is still returned (G-HEAL-g) and nothing is recorded, so there is nothing for
// an unrelated playbook's own hysteresis to pick up (G-HEAL-h).
func (l *Loop) Step(ctx context.Context, s supervisor.Signal) Outcome {
	class := supervisor.Classify(s)
	if class == supervisor.Healthy {
		return Outcome{Class: class, Escalated: l.recorder.Escalated()}
	}

	playbook := repair.Select(class)
	if playbook == repair.NoAutonomousRemedy {
		return Outcome{Class: class, Playbook: playbook, Escalated: l.recorder.Escalated()}
	}

	err := l.broker.Execute(ctx, playbook)
	if err == nil {
		l.recorder.Record(repair.Firing{ID: playbook, At: l.clock()})
	}
	return Outcome{
		Class:      class,
		Playbook:   playbook,
		Remediated: err == nil,
		Escalated:  l.recorder.Escalated(),
		Err:        err,
	}
}
