package agent

import (
	"encoding/json"
	"time"

	"brain/api/envelope"
	"brain/api/grounding"
	"brain/api/prompts"
)

// REPORT — L3.4 (docs/02-DELIVERABLES.md L3.4 · docs/00 §2 · docs/04 #3, #15).
//
// Implemented to gates/L3/CONTRACT.md §L3.4, written without reading the gate's implementation.
//
// REPORT is STRICTER than ANSWER, and that strictness is the whole reason it is its own unit. ANSWER
// downgrades an uncited MEASURED claim to Ungrounded — "general reasoning, not grounded in your data" —
// with its TEXT INTACT (answer.go, property 2). A report is a document read as fact, and "a confabulated
// report is the worst failure this platform can have" (docs/00 §2), so a line with no surviving citation
// does NOT get to state its drafted text: it becomes the literal Unknown. The one load-bearing invariant:
//
//	every emitted line is cited-into-`known` OR the literal Unknown — nothing in between —
//	and so grounding.Validate(r.Lines, known) is EMPTY for ANY input.

// Unknown is the literal an ungroundable report line carries (docs/00 §2). A line the corpus does not
// support does NOT state its drafted text — it says this, and the line is KEPT (a half-filled report is
// honest; deleting the line hides a hole). It is the one string an emitted, non-cited line is allowed to be.
const Unknown = "UNKNOWN"

// Report is what REPORT produces: the record envelope destined for the store, plus the emitted lines.
// Lines is 1:1 with the proposed lines in input order; an ungroundable line has been REPLACED by the
// Unknown sentinel (text dropped, no citation), and a partly-cited line has its dangling citations
// dropped. Exposing the emitted lines is what lets a gate observe the ACT, not the call (docs/04 #2, #10).
type Report struct {
	Envelope envelope.Envelope // Kind==Report; Producer.PromptVersion stamped
	Lines    []grounding.Claim // emitted report lines, post-grounding
}

// AssembleReport is L3.4's deterministic core. It grounds every proposed line against `known`
// (api/grounding, S.2) and produces the REPORT envelope. A line with at least one citation resolving in
// `known` is emitted as a cited claim (its dangling citations dropped); a line with no surviving citation
// is emitted as the literal Unknown — NEVER stating its drafted text, NEVER dropped.
//
// The version is DERIVED here from promptText (prompts.VersionOf), so the logged Producer.PromptVersion
// cannot drift from the text the report was actually produced with (docs/04 #15). It errors ONLY for a
// genuinely un-constructable envelope (empty id, zero time) — NEVER because a report is all-Unknown (an
// empty-but-honest report is a valid result, not a refusal).
//
// `in` is the trailing option list (backing.go): the ARTEFACT the tokens came out of (24LOADOUT-P7;
// artefact.go carries the argument for why it is trailing and variadic) and the BACKING the veto is asked
// about (24GROUND-P12). `tier` is the tier CLAIMED for this report — see router.Session.AttestedTier.
func AssembleReport(
	id string, t time.Time,
	model, tier, promptText string,
	lines []grounding.Claim, known grounding.KnownSet,
	in ...assembleInput,
) (Report, error) {
	from, back := splitInputs(in)

	// Emit each proposed line, post-grounding, preserving input order and count (1:1).
	emitted := make([]grounding.Claim, len(lines))
	classes := make([]envelope.Class, len(lines))
	for i, l := range lines {
		// Drop every citation that may not be emitted — a footnote pointing at nothing (docs/04 #3).
		// Valid citations survive.
		//
		// grounding.Citable, not `known[cite]`, and the stake here is HIGHER than it is in ANSWER
		// (obligation L3.3-5, gates/L3 §L3.3 amendment, OPEN-FINDINGS 24GROUND-P1). `known[""]` is true,
		// so an ill-formed citation used to survive, `len(kept)` was 1, and the branch below never fired —
		// which in a REPORT does not mean a downgrade, it means the drafted line gets to STATE ITSELF as a
		// cited fact. That is a confabulated report line footnoted to nothing: docs/00 §2's worst failure,
		// reached by a citation that never left `known`. The obligation is frozen on ANSWER's class
		// decision; this site is the same rule at the sibling reached by the same map, and it shares the
		// predicate rather than re-deciding it.
		//
		// AND IT IS grounding.ResolveCitation FOR THE SAME REASON ANSWER'S IS (24GROUND-P2): the corpus
		// context renders each chunk under grounding.CiteLabel, and a model that quotes that label back
		// was having a character-exact id dropped. Here the consequence is worse than a downgrade — an
		// unresolved citation turns a line the corpus DOES support into the literal UNKNOWN, so the
		// report loses a fact it holds. A fix at one site is a hypothesis about a class, and this is the
		// same class at the sibling site; sharing the predicate is what keeps them from drifting again.
		//
		// AND THE SAME THIRD QUESTION LANDS HERE, WITH THE SAME STAKE ONE STEP HIGHER (24GROUND-P12,
		// gates/grounding-veto-coverage VCV-1): a citation that resolves is not yet a citation the chunk
		// SUPPORTS. In an ANSWER an unsupported footnote costs a downgrade; in a REPORT it is what lets a
		// drafted line STATE ITSELF as a sourced fact — docs/00 §2's worst failure, reached this time not by
		// an ill-formed id but by a well-formed one pointing at a chunk that says something else. The finding
		// names both assemblers and the report half is not decoration: a fix applied only to AssembleAnswer
		// leaves this function lying, which is why the predicate is shared and not copied.
		kept, groundedChildOnly, refusedResolved, _ := keptCitations(l, known, back)

		if len(kept) == 0 {
			// No surviving citation: the line is ungroundable. It does NOT state its drafted text (that
			// would be a confabulated report line, docs/00 §2, the worst failure) and it is NOT dropped
			// (a silent hole passed off as a complete report). It becomes the literal Unknown — text
			// gone, no citation, class Ungrounded so it passes its own grounding check.
			//
			// UnverifiedCitations (L3.8/X8) rides along even on this branch: a refused-but-resolving
			// citation is exactly what distinguishes an X8 `unverified` span from a bare `unknown` one at
			// the layer above, and that distinction must survive even though the line's own class/text
			// here are unchanged (REPORT's stricter disposition, unaffected by this additive field).
			emitted[i] = grounding.Claim{Text: Unknown, Citations: nil, Class: envelope.Ungrounded, UnverifiedCitations: refusedResolved}
			classes[i] = envelope.Ungrounded
			continue
		}

		// At least one citation survives: the line is grounded. Its text stands, cited into `known`,
		// with the dangling citations already dropped. Its class is preserved — through closeClass, so
		// that what is preserved is a class docs/07 §4 contains (PCC-1, 24GROUND-P13; class.go).
		//
		// A non-canonical class cannot reach this branch today, because keptCitations refuses every
		// citation under one and the branch above takes the line instead. It is asked anyway, and NOT
		// because a belt-and-braces check is free: "unreachable given the other rule" is precisely the
		// harmless-today that 24GROUND-P1, P12 and P13 each turned into a laundering path one refactor
		// later. The class SERVED is closed at every site that serves one.
		class := closeClass(l.Class)
		emitted[i] = grounding.Claim{Text: l.Text, Citations: kept, Class: class, GroundedChildOnly: groundedChildOnly, UnverifiedCitations: refusedResolved}
		classes[i] = class
	}

	// The whole-report class is the lattice MEET of its emitted lines (api/grounding S.3): the report is
	// never more authoritative than its weakest line, and an all-Unknown (or empty) report falls to
	// Ungrounded — a valid, non-refusing result. Reusing the landed non-laundering algebra means the
	// whole-report class can never launder UP past a line. (The MIXED-report class is a rule docs/ does
	// not freeze — this is the honest, non-laundering choice, recorded as a hole; the gate pins only the
	// per-line property and Kind==Report, not the whole-report class.)
	class := grounding.Derive(classes...)

	// Body carries the emitted lines as the report's real content. The wire format and document structure
	// are not frozen (the model-output parse is the builder's, per the contract) — this is real content.
	body, err := json.Marshal(emitted)
	if err != nil {
		return Report{}, err
	}

	prod := stamp(envelope.Producer{
		Model:         model,
		Tier:          tier,
		PromptVersion: prompts.VersionOf(promptText), // DERIVED, never hand-set (docs/04 #15)
	}, from)

	// envelope.New is the only door; it validates. The only error path reachable here is an
	// un-constructable identity (empty id / zero time) — Kind is always Report and class always a known
	// class, so an all-Unknown report NEVER errors.
	env, err := envelope.New(id, t, envelope.Report, class, prod, body)
	if err != nil {
		return Report{}, err
	}

	return Report{Envelope: env, Lines: emitted}, nil
}
