package grounding

import "brain/api/envelope"

// D1 PRE-IMPLEMENTATION SCAFFOLDING — ops/PHASE-D-ONE-PAGERS-2026-09-17.md ("D1 — the inferred class,
// made real"), built under the "PHASE D, session 1" directive's D4 instrument-growth item: "the
// structural premises-certified check as a gate-shaped unit... metric definitions committed before any
// D1 code exists". NOT WIRED INTO ANY SERVING PATH — no caller in cmd/scd, no wire shape, no pipeline
// stage. D1 itself (the inference-authoring step) is unbuilt; this is the mechanical half of its
// acceptance boundary, built first so D1's own acceptance bar is measured rather than assumed when it
// lands — this campaign's own repeated discipline (0a/0b before A, the 64-screen before full runs).

// PremisesCertified is the MECHANICAL half of D1's closure rule (the one-pager's hard boundary): every
// citation an inference claims as a premise must already be a citation on a class=Measured claim in the
// SAME served set — never a new retrieval, never a new veto call, never a citation the model invents at
// the inference step. This is the ENTIRE check: it says nothing about whether the conclusion actually
// follows from the premises (D4's "conclusion follows" half is a reviewer-sampled judgment over a
// natural-language argument, not something a structural function can decide — see eval.InferenceFalseAnswered's
// doc comment for the full two-part bar this is one half of).
//
// premiseCitations is the citation id list the candidate inference names as its premises. served is the
// FULL claim set this turn already produced (the same set servedOnly/partiality reason about elsewhere) —
// PremisesCertified never retrieves, never re-verifies; it only asks whether each named premise citation
// already belongs to a claim in served whose Class is Measured.
//
// Returns false when:
//   - premiseCitations is empty (no premise, no inference);
//   - any citation is blank (CitableID's own rule — a citation made of whitespace names nothing);
//   - any citation does not appear on a Measured claim in served (an uncertified or invented premise —
//     "premise not entailed", D4's named bad-inference shape);
//   - fewer than TWO DISTINCT citations survive the above. One premise restated is a paraphrase, not an
//     inference — the ≥2-distinct-chunk-premise floor is load-bearing, not a tuning knob: without it,
//     "inferred" would be a laundering path for a refused single-source draft to get served anyway,
//     exactly the correct-idea/unvalidated-implementation shape this campaign has stopped four times on
//     other units.
func PremisesCertified(premiseCitations []string, served []Claim) bool {
	if len(premiseCitations) == 0 {
		return false
	}
	measured := measuredCitations(served)
	distinct := make(map[string]bool, len(premiseCitations))
	for _, c := range premiseCitations {
		if !CitableID(c) {
			return false
		}
		if !measured[c] {
			return false
		}
		distinct[c] = true
	}
	return len(distinct) >= 2
}

// measuredCitations is the set of every citation id carried by a Class==Measured claim in claims —
// PremisesCertified's own closed set of certifiable premises. A citation that appears ONLY on a
// non-measured claim (inferred, computed, ungrounded) is not in this set, so it can never certify a
// premise — measured is the lattice's unique top (provenance.go) and premises inherit that requirement
// unchanged.
func measuredCitations(claims []Claim) map[string]bool {
	out := map[string]bool{}
	for _, c := range claims {
		if c.Class != envelope.Measured {
			continue
		}
		for _, cite := range c.Citations {
			if CitableID(cite) {
				out[cite] = true
			}
		}
	}
	return out
}
