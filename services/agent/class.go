package agent

import "brain/api/envelope"

// THE CLASS SET IS CLOSED BY THE PRODUCT'S OWN ALGEBRA, AT THE CLAIM AND NOT ONLY AT THE ENVELOPE.
//
// OPEN-FINDINGS 24GROUND-P13 (MED, prover pass 152), gates/provenance-class-closure PCC-1.
// docs/07-APP-API.md §4 (frozen) — *"`class` ∈ measured | inferred | computed | ungrounded — the CLOSED SET;
// the server rejects its own attempt to emit anything else"*; docs/00-PRODUCT.md:47 (IMMUTABLE) — *"no input
// yields a measured, cited fabrication"*; :105 — the guarantee is *"model-independent"*.
//
// THE DEFECT, and it is 24GROUND-P12 one level up. P12 was: nobody checked which CALLERS reach the veto's
// door. P13 is: nobody checked which INPUTS that doorway RECOGNISES. Every rule on this path is guarded by an
// equality against `envelope.Measured` — the uncited-measured downgrade (answer.go), the support veto
// (backing.go) — and a class token the product never recognised satisfies NONE of them. `envelope.Class` is a
// string type and `cmd/scd`'s envClass is a raw cast, so the MODEL's own token travelled all the way to the
// wire. The set looked closed because `envelope.New` validates the ENVELOPE's class, and the lattice meet
// (api/grounding) folds an unrecognised token down to `ungrounded` before it gets there — so the envelope
// said `ungrounded` while the claim inside it said `Measured` and kept its corpus footnote. MEASURED on the
// box: one capital letter, and a claim its cited chunk flatly contradicts reached /v1/ask, /v1/report and the
// append-only record the operator reviews.
//
// WHY THE PRODUCT'S HALF MATTERS WHEN THE ENGINE ALREADY ENFORCES IT. 24GROUND-P13 measured the inference
// engine's response-schema `enum` holding on 2/2 roster models. That is the OTHER party's guarantee: true of
// today's engine, unasserted of tomorrow's, and silent on the day it changes. docs/00:105 records the
// provenance guarantee as MODEL-INDEPENDENT, so it has to be closed here as well.
//
// THE DISPOSITION IS A DOWNGRADE, NEVER A REFUSAL (gates/provenance-class-closure/CONTRACT.md §2, frozen
// before this fix existed). A claim whose class is not recognised is served `ungrounded`, its TEXT INTACT and
// its citation dropped — the move the product already makes for a measured claim whose citation does not
// survive. Refusing the answer would convert a provenance defect into an availability one (docs/01 §7's
// over-refusal wall), and it is what HEAD did by accident: `meet` can fold an unrecognised token to the ZERO
// class, which `envelope.New` then rejects, so a miscased token could 500 the whole answer depending only on
// what the OTHER claims classed as. Neither outcome is a rule.

// closeClass is docs/07 §4's closed set, applied to a class the PRODUCT is about to serve. A canonical class
// passes through unchanged; anything else — a miscased token, a synonym, an invention, the empty string —
// becomes `ungrounded`, the floor, which is the one class that claims nothing.
//
// It asks `envelope.Class.Known()` rather than listing the four tokens again: the closed set has one home
// (api/envelope), and a second copy here would be a second version of the laundering boundary. Falling to the
// floor can never launder UP, which is why this is the safe closure and not merely a convenient one.
func closeClass(c envelope.Class) envelope.Class {
	if c.Known() {
		return c
	}
	return envelope.Ungrounded
}
