// Package envelope is the record's entry type and the core's public data contract
// (docs/01-ARCHITECTURE.md §7.0, docs/02-DELIVERABLES.md L2.1).
//
// It was v1's one decision made right the first time, and the only reason the layering held
// for a month under drift everywhere else: the core's identity is its data contract; the
// services are implementation. Design it before any service.
//
// GENERIC ONLY. No position, geo, CoT, sensor pose, confidence float, or any other domain
// vocabulary — those are pack concerns (docs/00 §4) and they ride in Domain, which the core
// carries verbatim and never reads inside. The rule that makes that decidable (docs/01 §4):
// if a core package needs a fact from Domain, the fact is generic and was misclassified —
// promote it here and let the pack map onto it. That question IS the classifier.
//
// Implemented to gates/L2.1/CONTRACT.md, which was written without reading this file.
package envelope

import (
	"encoding/json"
	"fmt"
	"time"
)

// Kind — what this entry IS. A closed set in the core.
//
// A pack may add kinds (detection, utterance, …) by extending the core deliberately. The
// core's four are the record of the system's own acts: what it was asked, what it answered,
// what it reported, what it computed.
type Kind string

const (
	Question    Kind = "question"
	Answer      Kind = "answer"
	Report      Kind = "report"
	Computation Kind = "computation"
	// Code — the workspace agent's result (L3.9, added 2026-10-11 on the surface/code branch;
	// gates/L3.9/CONTRACT.md §C8, docs/02-DELIVERABLES.md L3.9 change log). services/codeagent is the
	// only producer of this Kind, and it hardcodes Class=Inferred alongside it (NewEnvelope) — this
	// core-level amendment only widens the closed Kind set by one member; New's own refusal rule
	// (an unknown Kind still refuses) is unchanged.
	Code Kind = "code"
)

// Class — the provenance class. MANDATORY on every envelope.
//
// docs/00-PRODUCT.md §3: "Provenance classes never launder." Enforced here by the class being
// REQUIRED and IMMUTABLE — an entry with no class could be silently cited as anything, and a
// mutable class is a laundering path with extra steps.
type Class string

const (
	// Measured — drawn from the corpus and citable.
	Measured Class = "measured"
	// Inferred — the model's reasoning over measured material.
	Inferred Class = "inferred"
	// Computed — produced by ad-hoc code in the sandbox (docs/01 §8). An ad-hoc result can
	// never be silently cited in a report as a grounded observation.
	Computed Class = "computed"
	// Ungrounded — general reasoning with nothing to cite (docs/01 §7). The policy is neither
	// refuse nor fabricate: answer, and mark it "general reasoning — not grounded in your data".
	Ungrounded Class = "ungrounded"
)

// Producer — what made this, and therefore what the operator is trusting.
//
// PromptVersion is here because a prompt edit is an AI-behaviour change: prompts are versioned
// artifacts in api/prompts/, never string literals, and the version is logged in every
// answer's provenance (docs/02 S.6).
//
// Artefact and Attestation are here because docs/00 §3 says THE TIER IS BOUND TO THE WEIGHTS, NOT
// THE NAME — and Model is a name (OPEN-FINDINGS 24LOADOUT-P7, prover pass 90;
// gates/artefact-attestation AA-4). Two DIFFERENT artefacts served under one tag, each honestly
// verified, produced a byte-identical Producer, so the append-only record could not tell them
// apart and neither 24LOADOUT-P5 nor -P6 was detectable after the fact. A tier claim whose subject
// the record does not identify is not auditable, and docs/00 §3 also says the system reports its
// own truth.
type Producer struct {
	Model string `json:"model"`

	// Tier is the tier CLAIMED for this entry's content, and it is not necessarily the roster tier
	// of Model: those are two sentences (see router.Session.AttestedTier). A claim this appliance
	// cannot establish is not made — the value carries the absence rather than a caveat beside an
	// unchanged claim, which is docs/04's own shape.
	Tier          string `json:"tier"`
	PromptVersion string `json:"prompt_version"`

	// Artefact identifies the BYTES, not the name they were reached by: the manifest sha256 this
	// appliance hash-verified (docs/01 §2.3). Empty where nothing was established — an absent
	// identity is written as an absence, never as an empty claim.
	Artefact string `json:"artefact,omitempty"`

	// Attestation says, in one sentence, what was established about Artefact and to what depth, so
	// an operator auditing this row tomorrow reads the basis of Tier rather than inferring it.
	Attestation string `json:"attestation,omitempty"`
}

// Envelope — the record's entry type. GENERIC ONLY (see the package doc).
//
// Domain is opaque to the core: carried verbatim for round-trip fidelity, inspected only by
// the pack that owns its key.
type Envelope struct {
	ID       string                     `json:"id"`
	Time     time.Time                  `json:"time"`
	Kind     Kind                       `json:"kind"`
	Class    Class                      `json:"class"`
	Producer Producer                   `json:"producer"`
	Body     []byte                     `json:"body"`
	Links    []string                   `json:"links,omitempty"`
	Domain   map[string]json.RawMessage `json:"domain,omitempty"`
}

// New validates and constructs. It is the only door — same reasoning as core/capability.
//
// Refuses: an empty ID, a zero Time, an unknown Kind, an unknown or ZERO Class.
func New(id string, t time.Time, k Kind, c Class, p Producer, body []byte) (Envelope, error) {
	e := Envelope{ID: id, Time: t, Kind: k, Class: c, Producer: p, Body: body}
	if err := e.Validate(); err != nil {
		return Envelope{}, err
	}
	return e, nil
}

// Validate is what the store calls on the way in. Same rules as New.
//
// The zero-value Envelope fails here: it has no id, no time, no kind and no class — an entry
// with no class launders by default (docs/00 §3).
func (e Envelope) Validate() error {
	if e.ID == "" {
		return fmt.Errorf("envelope: empty ID")
	}
	if e.Time.IsZero() {
		return fmt.Errorf("envelope %q: zero Time — an unstamped entry cannot sit on the record's timeline", e.ID)
	}
	if !e.Kind.known() {
		return fmt.Errorf("envelope %q: unknown Kind %q — the four kinds are a closed set; a pack extends "+
			"the core deliberately, it does not pass any string", e.ID, e.Kind)
	}
	if !e.Class.Known() {
		return fmt.Errorf("envelope %q: unknown or empty Class %q — the four classes are the laundering "+
			"boundary (docs/00 §3); an entry with no class could be cited as anything", e.ID, e.Class)
	}
	return nil
}

func (k Kind) known() bool {
	switch k {
	case Question, Answer, Report, Computation, Code:
		return true
	}
	return false
}

// Known reports whether c is one of the four canonical classes, BYTE FOR BYTE — docs/07-APP-API.md §4's
// closed set, of which this switch is the one home. It is EXPORTED (OPEN-FINDINGS 24GROUND-P13,
// gates/provenance-class-closure PCC-1) because the closed set was closed only HERE, at the envelope's own
// door, and a class the product never recognised rode a CLAIM past it: the per-claim class is a string the
// model proposed and nothing on that path could ask this question, because the answer to it was unexported.
// A second copy of the four tokens in the assembler would be a second home of the laundering boundary and
// would drift; asking this one is what keeps `docs/00:105`'s model-independence a property of the product
// rather than of whatever the inference engine's response schema happens to enforce today.
func (c Class) Known() bool {
	switch c {
	case Measured, Inferred, Computed, Ungrounded:
		return true
	}
	return false
}
