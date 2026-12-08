package grounding

import "brain/api/envelope"

// Provenance non-laundering (docs/02-DELIVERABLES.md §D-SPINE S.3 · docs/00-PRODUCT.md §3).
//
// The four classes form a lattice with `measured` as the unique TOP — the only class citable as a
// grounded fact. `inferred`, `computed` and `ungrounded` are each strictly below it and mutually
// non-interchangeable; `ungrounded` (general reasoning, nothing to cite) is the FLOOR. The only
// laundering-safe moves are identity and DOWNGRADE — quoting a measured fact inside a less
// authoritative output. Promotion UP is the laundering the classes exist to stop.

// Derive returns the provenance class of an output built from inputs of these classes.
//
// It returns measured IFF every input is measured; any single non-measured input taints the whole
// to a non-measured class. An output is NEVER more authoritative than its weakest source — this is
// the lattice MEET (greatest lower bound) of the inputs:
//
//   - meet(x, x) = x
//   - meet(measured, x) = x   (measured is top: the identity for meet)
//   - meet of two DISTINCT non-measured classes = ungrounded, the floor — there is no single
//     class that honestly represents "inferred AND computed", so it falls to general reasoning.
//     Falling to the floor is always a downgrade, so it can never launder up.
//
// No inputs ⇒ ungrounded: an output with no source is grounded in nothing, not in everything.
func Derive(inputs ...envelope.Class) envelope.Class {
	// Start from the top so the empty-fold identity is measured; then any non-measured input
	// pulls the accumulator down and it can never climb back. All-measured is the only path that
	// leaves it at the top.
	if len(inputs) == 0 {
		return envelope.Ungrounded
	}
	acc := envelope.Measured
	for _, in := range inputs {
		acc = meet(acc, in)
	}
	return acc
}

// meet is the greatest lower bound of two classes in the authority lattice. It never returns a
// class more authoritative than either argument, so folding it can only ever downgrade.
func meet(a, b envelope.Class) envelope.Class {
	if a == b {
		return a
	}
	if a == envelope.Measured {
		return b
	}
	if b == envelope.Measured {
		return a
	}
	// Two distinct classes below measured (or any unrecognised class): no common authority above
	// the floor. Ungrounded is the safe answer — a downgrade is never laundering.
	return envelope.Ungrounded
}

// CanCiteAs reports whether material of class src may be presented in an output claiming class dst.
//
//	CanCiteAs(src, dst) == (src == dst) || (src == Measured)
//
// False whenever dst is measured and src is not: you cannot manufacture a grounded fact from
// inference, computation, or general reasoning. Identity (a class cited as itself) and the
// measured downgrade (quoting a measured fact inside a less-authoritative output) are the only
// permitted moves.
func CanCiteAs(src, dst envelope.Class) bool {
	return src == dst || src == envelope.Measured
}
