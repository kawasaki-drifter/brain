package agent

import (
	"encoding/json"
	"time"

	"brain/api/envelope"
	"brain/api/grounding"
	"brain/api/prompts"
)

// ANSWER — L3.3 (docs/02-DELIVERABLES.md L3.3 · docs/00 §2, §3 · docs/01 §7 · docs/04 #3, #15).
//
// Implemented to gates/L3/CONTRACT.md §L3.3, written without reading this file.
//
// Grounding is STRUCTURAL, not a prompt instruction (docs/00 §3): assembly runs the S.2 grounding
// algebra (api/grounding) and ACTS on it, so an answer cannot ship a claim that fails its own
// grounding check. The one load-bearing invariant beneath every property here:
//
//	grounding.Validate(a.Claims, known) is EMPTY for ANY input.
//
// An answer is only as honest as its least-grounded line; this is the line that makes ANSWER
// structurally unable to emit one.

// Answer is what ANSWER produces: the record envelope destined for the store, plus the claims AS
// EMITTED — after grounding. Claims is 1:1 with the model's proposed claims in input order; only
// their CONTENT changed (a dangling citation dropped; an uncited-measured claim downgraded).
// Exposing the emitted claims is what lets a gate observe the ACT, not the call (docs/04 #2, #10).
type Answer struct {
	Envelope envelope.Envelope // Kind==Answer; Producer.PromptVersion stamped (property 4)
	Claims   []grounding.Claim // emitted claims, post-grounding (properties 1 & 2)
}

// AssembleAnswer is L3.3. It grounds every proposed claim against `known` (api/grounding, S.2) and
// ACTS on the result, producing the ANSWER envelope. It NEVER emits a citation to an id outside
// `known`, NEVER presents an uncited measured claim as grounded, and returns a valid Ungrounded
// answer rather than a refusal when there is nothing to cite (docs/01 §7).
//
// The version is DERIVED here from promptText (prompts.VersionOf), so the logged
// Producer.PromptVersion cannot drift from the text the answer was actually produced with — the
// same content-derived discipline as api/prompts (docs/04 #15). It errors ONLY for a genuinely
// un-constructable envelope (empty id, zero time) — NEVER for an ungrounded answer (property 3).
//
// `in` is the trailing option list (backing.go): the ARTEFACT the tokens came out of (24LOADOUT-P7; see
// artefact.go for why it is trailing and variadic rather than positional) and the BACKING — the text of the
// chunks this answer may cite, without which the veto below cannot be asked anything (24GROUND-P12).
// `tier` is the tier CLAIMED for this answer, which is not necessarily the roster tier of `model` — see
// router.Session.AttestedTier.
func AssembleAnswer(
	id string, t time.Time,
	model, tier, promptText string,
	claims []grounding.Claim, known grounding.KnownSet,
	in ...assembleInput,
) (Answer, error) {
	from, back := splitInputs(in)

	// Emit each proposed claim, post-grounding, preserving input order and count (1:1).
	emitted := make([]grounding.Claim, len(claims))
	classes := make([]envelope.Class, len(claims))
	for i, c := range claims {
		// Property 1: a citation to an id outside `known` is a footnote pointing at nothing
		// (docs/04 #3). It is DROPPED — never emitted, and never made an error for the whole
		// answer. Valid citations survive.
		//
		// AND MEMBERSHIP IN `known` IS NECESSARY, NOT SUFFICIENT (obligation L3.3-5, gates/L3
		// §L3.3 amendment, OPEN-FINDINGS 24GROUND-P1). This line was `if known[cite]`, and
		// `known[""]` is true — so an empty citation survived, `len(kept)` was 1, the downgrade
		// below NEVER FIRED, and the claim shipped corpus-grounded with a footnote pointing at
		// nothing. MEASURED: whole-answer class `measured` where `ungrounded` is required. The
		// hole is reachable WITHOUT ever leaving `known`, which is why neither the "is it in
		// known" gate nor the "what if there are none" gate could see it: the id space was
		// assumed to contain only ids. grounding.Citable is the one place that rule lives now —
		// this function used to be one of three informal copies of it.
		//
		// AND IT IS grounding.ResolveCitation, NOT grounding.Citable, BECAUSE THE PRODUCT MUST ACCEPT
		// THE CITATION FORM IT ITSELF RENDERS (24GROUND-P2). The corpus context offers each chunk under
		// grounding.CiteLabel — `[<id>] <text>` — and a model that copies that label back was having a
		// correct, character-exact id dropped as dangling, which downgraded the whole answer to
		// `ungrounded` against a corpus that contained the answer. MEASURED: four such citations in one
		// reply, all four correct, all four dropped. What is EMITTED is the RESOLVED id, so the wire
		// carries the citation an operator can follow and never the label's rendering.
		//
		// AND RESOLVING IS NECESSARY, NOT SUFFICIENT — THE CHUNK MUST ALSO BACK THE CLAIM (24GROUND-P12,
		// gates/grounding-veto-coverage VCV-1). This loop asked only whether a citation POINTED SOMEWHERE
		// REAL, never whether what it pointed at said the thing. The product's veto existed and was correct,
		// and it sat on the OTHER path: attribute() puts a claim to grounding.ChunkBacksClaim only when the
		// answer turn left it uncited, so a claim the MODEL cited itself — about half of them, by docs/00:115's
		// own measurement — reached this line with the model asserting both the citation and the class, and
		// left it unchallenged. MEASURED on the box, 4 draws of 4, benign question, no adversary: "Pump QX-1190
		// has a rated flow of 220 litres per minute." served `measured` citing a chunk that states no such
		// thing. docs/00:115's shape is `model asserts / PRODUCT vetoes`; on that path nobody vetoed.
		// keptCitations (backing.go) is now the one place both assemblers ask both questions.
		kept, groundedChildOnly, refusedResolved, citeCitationWithheld := keptCitations(c, known, back)

		// PCC-1 (24GROUND-P13, gates/provenance-class-closure): the class SERVED is one of docs/07 §4's
		// four, byte for byte, whatever the model proposed — class.go carries the argument. It runs BEFORE
		// the downgrade below and that order is deliberate: every rule on this path selects with an equality
		// against `measured`, so a token the product does not recognise must be resolved into the closed set
		// first or it simply walks past each of them in turn. The claim's TEXT is untouched (CONTRACT §2:
		// downgrade, never delete, never refuse) and its citations have already died in keptCitations, so
		// what reaches the operator is the model's sentence marked as general reasoning — which is what it
		// is, once the product cannot vouch for the class it arrived under.
		class := closeClass(c.Class)
		// Property 2: an uncited MEASURED claim cannot be shown as corpus-grounded (laundering,
		// docs/00 §3) and cannot be silently dropped (a guess by omission). The one honest move is
		// to DOWNGRADE it to Ungrounded — "general reasoning, not grounded in your data" — text
		// intact, no invented citation. A dropped-dangling claim that leaves a measured claim with
		// no surviving citation lands here too, which is correct: it is now uncited-and-measured.
		// SO DOES A VETOED ONE (24GROUND-P12) — and it needed no new disposition, which is the sign the
		// fix is in the right place: a citation the cited chunk does not support is not a footnote the
		// answer gets to keep, and a measured claim without one is exactly what this line already knew
		// how to be honest about.
		if class == envelope.Measured && len(kept) == 0 {
			class = envelope.Ungrounded
		}
		// citationWithheld (D-40, docs/07 §4 rev 4): true on ANY claim that ends up ungrounded — whether
		// downgraded just above or already proposed/closed to ungrounded (class-token closure, class.go,
		// runs BEFORE this branch and can itself be the mechanism that withheld the citation) — AND
		// carried an attempted citation some product-side mechanism declined to let stand. citeCitation-
		// Withheld covers door 1 (the model self-cited, keptCitations' own b.backs or class check refused
		// it); c.CitationWithheld is attribute()'s own candidate HINT for door 2 (the claim arrived
		// uncited and its upgrade path could not attach one, or attached one the absence cap then capped,
		// cmd/scd/attribute.go) — the two never both fire for the same claim, since a claim with a
		// surviving resolved citation never reaches `class == Ungrounded` and an uncited claim has
		// nothing for keptCitations' loop to refuse.
		citationWithheld := false
		if class == envelope.Ungrounded {
			citationWithheld = citeCitationWithheld || c.CitationWithheld
		}

		// GroundedChildOnly is meaningless once the claim has no surviving citation (kept == nil): there
		// is nothing left for "child-only" to describe, so it is only set on the branch that kept one.
		emitted[i] = grounding.Claim{Text: c.Text, Citations: kept, Class: class, GroundedChildOnly: len(kept) > 0 && groundedChildOnly, UnverifiedCitations: refusedResolved, CitationWithheld: citationWithheld}
		classes[i] = class
	}

	// The whole-answer class is the lattice MEET of its emitted claims (api/grounding S.3): the
	// answer is never more authoritative than its weakest claim, and an all-ungrounded (or claimless)
	// answer falls to Ungrounded — property 3, docs/01 §7's returnable honest fallback. Reusing the
	// landed non-laundering algebra means the whole-answer class can never launder UP past a claim.
	// (The MIXED-answer class is a rule docs/ does not freeze — this is the honest, non-laundering
	// choice; recorded as a hole for the reviewer. The gate pins only the all-ungrounded case.)
	class := grounding.Derive(classes...)

	// Body carries the emitted claims as the answer's real content. The wire format is not frozen
	// (the model-output parse is the builder's, per the contract) — this is real content, not a stub.
	body, err := json.Marshal(emitted)
	if err != nil {
		return Answer{}, err
	}

	prod := stamp(envelope.Producer{
		Model: model,
		Tier:  tier,
		// Property 4: the version is DERIVED from the exact prompt text, never hand-set — so it
		// cannot drift from what produced the answer (docs/04 #15). This is where S.6's "prompt
		// version logged in every answer" effect lands (REPORT-SPINE-prompts.md H1).
		PromptVersion: prompts.VersionOf(promptText),
	}, from)

	// envelope.New is the only door; it validates. The only error path reachable here is an
	// un-constructable identity (empty id / zero time) — Kind is always Answer and class always a
	// known class, so an ungrounded answer NEVER errors (property 3).
	env, err := envelope.New(id, t, envelope.Answer, class, prod, body)
	if err != nil {
		return Answer{}, err
	}

	return Answer{Envelope: env, Claims: emitted}, nil
}
