// Package grounding is the governance algebra over the record's provenance classes
// (docs/02-DELIVERABLES.md §D-SPINE S.2 & S.3, docs/01-ARCHITECTURE.md §7, docs/00-PRODUCT.md §3).
//
// It owns two independent guardrails over api/envelope's four classes:
//
//   - S.2 grounding validation (this file): PER-CLAIM, not per-answer. One uncited grounded
//     assertion fails even if every other claim is cited, and a citation nobody can resolve is a
//     fabricated footnote. The other half is just as load-bearing: a claim marked "general
//     reasoning, not grounded" needs no citation and must NOT be rejected — over-refusal breaks
//     ANSWER's most common case (docs/01 §7).
//   - S.3 provenance non-laundering (provenance.go): no class launders UP into a more
//     authoritative one.
//
// Implemented to gates/SPINE/CONTRACT.md, written without reading this file. Python-free by
// living under api/ (docs/05 §2) — the core reasons about grounding without a runtime.
package grounding

import (
	"fmt"
	"strings"

	"brain/api/envelope"
)

// Claim is one assertion in an answer or report, with the ids it cites and its provenance class.
// Citations index into some id space; an empty slice means the claim is uncited.
type Claim struct {
	Text      string
	Citations []string
	Class     envelope.Class
	// GroundedChildOnly is true iff this claim survived the veto ONLY because a citation's enclosing
	// PARENT section existed and was skipped: it would have truncated the entailer's window, so the
	// premise actually reasoned over was the child chunk alone (24ENTAIL-P3/P4, parent-child chunking
	// arc Step 2). It is set exactly when ChunkBacksClaimWithFallback's usedFallback comes back true for
	// a kept citation (services/agent/backing.go's keptCitations) — never guessed, never set for a chunk
	// that IS its own parent or a section that fit: those are not fallbacks, and flagging them would make
	// the marker noise, not a fact (docs/00 §3's "attestation says what was established and to what
	// depth" — the same reasoning as Producer.Attestation, at claim granularity instead of the answer's).
	GroundedChildOnly bool
	// UnverifiedCitations is L3.8/X8's additive observation (gates/L3.8/CONTRACT.md §1, 24RETR-P21
	// closure): the citations THIS claim carried that RESOLVED into the known-set but were REFUSED by the
	// entailment veto (services/agent/backing.go's keptCitations) — distinct from a citation that never
	// resolved at all. It changes no existing disposition: Citations/Class above are computed exactly as
	// they always were (a measured claim with none of its citations surviving still downgrades in
	// AssembleAnswer and still becomes the literal Unknown in AssembleReport). This field exists so a
	// LAYER ABOVE the claim (the span assembler) can render the three-state distinction X8 requires
	// (measured / unknown / unverified) without the claim's own, pre-existing meaning changing underneath
	// it. Nil when the claim has no such citation — the ordinary case, and the zero value.
	UnverifiedCitations []string
	// CitationWithheld is D-40's mechanism-independent wire reframe (docs/07-APP-API.md §4 rev 4,
	// RETIRING the rev-3 closed-set `DowngradeReason` string this field replaces): true on a
	// `class=ungrounded` claim that carried an ATTEMPTED citation — model-supplied or product-
	// upgrade-attached — which ANY product-side mechanism (frame/projection/adjunct, the base support
	// veto, class-token closure, the absence cap, or any mechanism found later) declined to let stand
	// as `measured`. Asserts PRESENCE ONLY, never WHICH mechanism or why (docs/04 #5) — false/absent is
	// the ordinary case: either the claim is still `measured`, or it was refused for a reason that is
	// not an attempted-citation withholding (an entity-guard/content-floor mismatch, or a claim the
	// model never attempted to cite at all — B7's own target, unchanged).
	//
	// DUAL-PURPOSE, same idiom as Class above (the input claims AssembleAnswer/AssembleReport receive
	// are the model's PROPOSAL; the emitted claims they return are the DECIDED result): on an input
	// claim this is attribute()'s own candidate HINT for an uncited claim its upgrade path could not
	// attach a citation to, or capped one it did attach (cmd/scd/attribute.go, door 2); on an emitted
	// claim it is the FINAL verdict, set only when the claim was actually downgraded
	// (services/agent/answer.go).
	CitationWithheld bool
}

// KnownSet is the union of every VALID id across every id space in play. The caller supplies it
// whole: if it does not cover an id space, valid citations into that space read as dangling.
//
// An empty set is NOT "everything valid" — it is "nothing is known", so every citation into it
// dangles. Treating empty as a wildcard is the forbidden vacuity (CONTRACT §S.2).
type KnownSet map[string]bool

// Violation names a failing claim by index and why. The Reason is for the audit record.
type Violation struct {
	ClaimIndex int
	Reason     string
}

// CitableID reports whether id is an IDENTIFIER at all — something an operator could follow to a source.
// It is obligation L3.3-5 (gates/L3/CONTRACT.md §L3.3 amendment, OPEN-FINDINGS 24GROUND-P1).
//
// MEMBERSHIP IN A KnownSet IS NECESSARY AND NOT SUFFICIENT, and that is the whole finding. `known[""]` is
// `true` when an empty id is in the set, so a guard that counts surviving citations sees one and a Measured
// claim ships corpus-grounded with a footnote pointing at nothing — docs/04 #3, reached WITHOUT ever leaving
// `known`. The id space was assumed to contain only ids: sqlite permits the empty string in a TEXT PRIMARY
// KEY, the store's own reader hands the row back, and nothing between there and the class decision asked the
// question.
//
// WHY TrimSpace AND NOT `id != ""`. The latter is not wrong, it is SHORT — and the difference is one space in
// a hand-edited corpus or a trailing newline from a text pipeline. A citation made of whitespace is not
// something an operator can follow, and a fix that special-cases the empty string leaves it.
//
// AND WHY IT STOPS THERE, because a predicate that rejects too much is the same defect wearing the other hat
// (docs/01 §7's over-refusal): an appliance that can never report anything measured has no reason to hold a
// corpus. This does not police an id's FORM — the sanctioned ingester writes a 64-hex sha256
// (ingestion/ingest.py), but a corpus the product did not write may legitimately use any non-blank scheme, and
// inventing a format rule here would be freezing architecture docs/ does not pin.
func CitableID(id string) bool { return strings.TrimSpace(id) != "" }

// Citable reports whether a citation may be EMITTED: it must be an identifier, and it must be known.
//
// IT EXISTS SO THAT THERE IS EXACTLY ONE COPY OF THE RULE. Before 24GROUND-P1 the rule was `known[cite]`
// written out informally at three sites — Validate below, services/agent's AssembleAnswer and its
// AssembleReport — and the defect was reachable at every one of them because none of them was the place the
// rule lived. A guardrail duplicated per consumer is a guardrail each consumer can drift from silently, which
// is what the gates/L3 contract's own note about `CanCiteAs` having no production caller is describing.
func Citable(id string, known KnownSet) bool { return CitableID(id) && known[id] }

// --- the citation LABEL: what the model is invited to quote, and what that quote resolves to -------
//
// THE INVITATION AND THE ACCEPTANCE ARE ONE OBJECT, HERE, OR THEY DRIFT. The corpus context offers each
// retrieved chunk to the model under a rendered label; the model quotes that label back; the algebra
// then decides whether the quote names a known chunk. Those are a RENDER and a RECOGNISE of the same
// thing, and while they lived in two packages that never referred to each other they disagreed —
// services/guard rendered `[<id>] <text>` and api/grounding accepted only `<id>`, so a model that
// copied the id EXACTLY AS THE PRODUCT DISPLAYED IT was told its citation named nothing.
//
// MEASURED, not reasoned (24GROUND-P2, REPORT-24GROUND-P2-builder.md §2): asked one question whose
// answer is in the corpus, olmo3-instruct:7b returned
// `"citations":["[d45c2858…]","[782b40d4…]","[6e48a934…]","[ecafc2e4…]"]` — four ids, every one of them
// correct to the character, every one of them DROPPED, and the answer downgraded to `ungrounded`
// against a corpus that contained it. This is docs/04's check-then-use shape on a citation: the same
// NAME rendered two ways, compared as if it were the same OBJECT.
//
// The delimiters are declared ONCE, below, and both directions are derived from them, so render and
// recognise cannot drift by two authors disagreeing. Nothing about that is sampled, so a model that
// quotes the label wins on every draw or on none.
//
// AND THE ROUND TRIP IS CONDITIONAL, WHICH THIS COMMENT USED TO DENY. It said
// "`ResolveCitation(CiteLabel(id), known) == id` holds by construction" and, two paragraphs down, that no
// match may "let a citation designate a chunk the model never named". The second named exactly the failure
// the first permitted: CiteLabel's domain and codomain OVERLAP, because this package deliberately polices
// no id FORM (CitableID), so `[X]` is at once the LABEL of chunk `X` and a legal BARE ID of some other
// chunk. Where `known` holds both, the citation was silently REDIRECTED to a chunk the model never named,
// shipped `Class:"measured"`, and Validate below returned zero violations because the hijacked citation is
// well-formed, known and non-dangling. MEASURED end to end (OPEN-FINDINGS 24GROUND-P3, prover pass 69): a
// 47.3-bar claim footnoted to a 3.0-bar chunk, at BOTH assembly sites. What is true, and what ResolveCitation
// now enforces rather than assumes, is obligation L3.3-6:
//
//	where no admitted id is the normalisation of another, ResolveCitation(CiteLabel(id), known) == id;
//	where one is, resolution REFUSES — it never returns the other chunk.
//
// docs/04 #14 is testing the property a comment asserts. This comment was the strongest claim in the file
// and the only false one; the gate that now holds it is G-L3.3g, whose statement carries the precondition.
const (
	citeOpen  = "["
	citeClose = "]"
)

// CiteLabel renders a citable id as the model SEES it in the corpus context — the invitation to cite.
// services/guard's context renderer calls this rather than formatting brackets of its own, because a
// second place that knows the label's shape is a second place that can drift from the acceptance below.
func CiteLabel(id string) string { return citeOpen + id + citeClose }

// ResolveCitation maps a citation string the model RETURNED to the known id it designates, reporting
// ok=false when it designates nothing. It is the acceptance half of CiteLabel.
//
// IT RESOLVES, IT NEVER INVENTS. Its codomain is exactly `known` — the chunks the product itself
// retrieved and put in the model's context — so no path through it can produce a citation to something
// outside the known-set, and a claim it cannot resolve is dropped exactly as before. It is a pure
// function of its arguments: no model, no corpus text, no similarity, nothing sampled.
//
// TWO FORMS, AND WHY IT STOPS THERE. The bare id is form one. The LABEL THIS PACKAGE ITSELF RENDERS is
// form two — the product accepting its own output back. Surrounding whitespace is tolerated on both
// because the model emits the label inside prose and a trailing newline is not a different citation.
// Nothing else is accepted, and in particular NO similarity, prefix or fuzzy match: those would let a
// citation designate a chunk the model never named, which is a fabricated source (docs/00 §2) wearing
// the costume of a fix. A citation this function cannot resolve is still DANGLING and still dropped.
//
// IT IS INJECTIVE OVER THE ADMITTED ID SPACE, OR IT REFUSES — obligation L3.3-6, and it is the reason this
// is a candidate SET and not a preference order. Those forms are NORMALISATIONS, and this package admits
// any non-blank id, so two of them can land on two DIFFERENT known chunks at once: `known` holding both `X`
// and `CiteLabel(X)` makes the one string `[X]` mean either, and `known` holding both `" x "` and `"x"`
// makes the one string `" x "` mean either. The code this replaced tried each form in a fixed order and
// returned the first hit, so it did not fail on that input — it CHOSE, silently, and shipped a claim
// footnoted to the chunk the model never named (24GROUND-P3, measured at both assembly sites).
//
// A PREFERENCE ORDER CANNOT BE MADE RIGHT, which is why the shape had to change rather than the order.
// "Prefer the exact match" fixes the whitespace collision and re-commits the label one: there the exact
// match IS the impostor. There is no ranking of these forms under which the winner is always the chunk the
// model meant, because the model emitted one string and the string genuinely denotes two sources.
//
// SO AMBIGUITY IS A DROP, and a drop is the outcome the product already handles honestly: the claim
// downgrades to "general reasoning, not grounded in your data" (ANSWER) or the line becomes the literal
// UNKNOWN (REPORT). Both are VISIBLE. A wrong footnote is not — it is the failure docs/00 §2 puts at the
// top, and it survives Validate, which is why the choice is not close.
func ResolveCitation(cite string, known KnownSet) (string, bool) {
	candidates := resolutionCandidates(cite, known)
	if len(candidates) != 1 {
		// Zero: the citation designates nothing — dangling, exactly as before. More than one: it
		// designates two known chunks and this function will not pick between them.
		return "", false
	}
	return candidates[0], true
}

// citationForms enumerates every string a citation is READ AS — the acceptance rule itself, stated once and
// in one place. It is the only declaration of what this package will recognise, and both readers of that
// rule are below it: resolutionCandidates asks which of these forms names a KNOWN chunk, and DerivedFrom
// asks whether one admitted id is among another's forms.
//
// IT IS ONE DECLARATION BECAUSE A SECOND ONE DRIFTED (OPEN-FINDINGS 24GROUND-P5, prover pass 71).
// DerivedFrom used to hand-restate the rule — `derived == CiteLabel(canonical) || TrimSpace(derived) ==
// canonical` — two SINGLE-STEP forms, twenty lines under a candidate enumeration that COMPOSES them into
// four. It shipped already out of step: of the 90 strings this package accepts as a citation of one id, that
// restatement recognised 10. So a chunk whose id was any of the other 80, planted beside its victim, made
// one string designate two chunks while the collision check saw nothing, and the victim's fact left the
// answer as `ungrounded` and the report as the literal UNKNOWN with `dropped` empty. That is 24GROUND-P2's
// render/recognise drift at the shortest distance there is — two functions in one file — inside the fix
// written to prevent it. A rule with two copies has no home; it has two houses that disagree.
//
// The forms, and each one is here because a real producer emits it:
//
//   - the citation VERBATIM. The id the model actually wrote, unmodified. It is first because it is the
//     only form that is not a normalisation of something else, and omitting it was the whitespace half of
//     24GROUND-P3: TrimSpace ran unconditionally, so a cited id that was itself admitted was never asked
//     about and was answered with its trimmed neighbour.
//   - the citation with surrounding whitespace removed. The model emits a citation inside prose and a
//     trailing newline is not a different citation.
//   - the LABEL unwrapped, and the unwrapped label trimmed. The product's own rendering handed back
//     (24GROUND-P2), plus the same in-prose tolerance inside the delimiters.
//
// ONE UNWRAP, NEVER A CLOSURE. The enumeration is not re-applied to its own output, and that is a property
// and not an omission: `[[X]]` unwraps ONCE, to `[X]`, and stops. So `[[X]]` does not designate `X` and is
// not a collision with it — a recursion here would make it one and refuse a legal corpus id for its SHAPE,
// which is the over-refusal CitableID exists not to do (24GROUND-P1, docs/01 §7).
//
// EVERY FORM BUT THE FIRST IS STRICTLY SHORTER THAN THE CITATION. TrimSpace only removes; the unwrap removes
// exactly the two delimiters; each later form is taken from an earlier one. DerivedFrom's antisymmetry — the
// property that lets services/guard drop one member of a colliding pair in a single sweep, with no fixpoint
// and no dependence on chunk order — is that fact and nothing weaker.
func citationForms(cite string) []string {
	forms := []string{cite}
	add := func(form string) {
		for _, seen := range forms {
			if seen == form {
				return
			}
		}
		forms = append(forms, form)
	}

	trimmed := strings.TrimSpace(cite)
	add(trimmed)
	if inner, wrapped := unwrapCiteLabel(trimmed); wrapped {
		add(inner)
		add(strings.TrimSpace(inner))
	}
	return forms
}

// resolutionCandidates returns every DISTINCT known chunk the citation could designate, under each form
// the product accepts. Order is enumeration order and carries no authority — ResolveCitation refuses on
// any length but one, so nothing may be read into which candidate came first.
//
// Nothing here invents: every candidate is filtered through Citable, so the codomain is exactly `known`.
// The forms it ranges over are citationForms' and are not restated here.
func resolutionCandidates(cite string, known KnownSet) []string {
	var found []string
	for _, candidate := range citationForms(cite) {
		if !Citable(candidate, known) {
			continue
		}
		// Two forms landing on ONE chunk is agreement, not ambiguity: `"x"` and `TrimSpace("x")` are the
		// same citation, and counting them twice would refuse every ordinary citation. citationForms
		// already de-duplicates, so this holds even if a later form is added that can repeat an earlier.
		duplicate := false
		for _, seen := range found {
			if seen == candidate {
				duplicate = true
				break
			}
		}
		if !duplicate {
			found = append(found, candidate)
		}
	}
	return found
}

// unwrapCiteLabel is CiteLabel read backwards, and it is written from the SAME delimiter declaration so
// the unwrap cannot come to know a bracket independently of the render. It reports wrapped=false for
// anything that is not a label, including the empty label `[]` — which is not the rendering of any
// citable id, since CitableID admits no blank one.
func unwrapCiteLabel(s string) (inner string, wrapped bool) {
	if len(s) <= len(citeOpen)+len(citeClose) {
		return "", false
	}
	if !strings.HasPrefix(s, citeOpen) || !strings.HasSuffix(s, citeClose) {
		return "", false
	}
	return s[len(citeOpen) : len(s)-len(citeClose)], true
}

// DerivedFrom reports whether a citation of the id `derived` would ALSO designate the DIFFERENT id
// `canonical` — that is, whether `canonical` is among the forms this package reads `derived` as. It is the
// pairwise relation obligations KS-1 and KS-2 are stated over (gates/known-set/CONTRACT.md §3, §3b;
// OPEN-FINDINGS 24GROUND-P4 and 24GROUND-P5), and `canonical` is the name of the thing that must SURVIVE the
// pair: where both are admitted, the one string `derived` means two chunks, ResolveCitation refuses it, and
// the refusal is exactly what the chunk's planter wanted.
//
// IT IS DERIVED FROM citationForms AND NOT RESTATED BESIDE IT, and that is the whole of 24GROUND-P5's fix.
// The previous body named two single-step normalisations where the enumeration composes four; it recognised
// 10 of the 90 strings this package accepts as a citation of one id, so 80 plants collided invisibly. THE
// LAW IT DECLARED WAS TRUE AND ITS DOMAIN WAS WRONG — prover pass 71 and reviewer r40 each failed to break
// the antisymmetry over 8100 pairs, before and after. A fix at one site is a hypothesis about a CLASS
// (docs/04, and the gate/mutant laws), and the earlier one covered one shape of the class it named.
//
// IT LIVES HERE BECAUSE THE FORMS DO. The collision is not a property of a corpus or of a guard; it is a
// property of what THIS package agrees to accept back from the model, and the admission layer that consumes
// it must not come to know that independently. A `strings.TrimSpace` and a bracket rule written a second time
// in services/guard is 24GROUND-P2 verbatim — render in one package, recognise in another, the two drifting
// apart while every gate over each half stayed green. The file was never the defect; the claim that it held
// ONE declaration was, and now it does.
//
// WHY THE RELATION AND NOT THE AMBIGUITY. "Is there some string that designates both" is a wider question,
// and answering THAT would be a policy on an id's FORM by the back door — it would refuse ids that no
// citation of an admitted id ever reaches. This asks only what the resolver itself would do with the id, so
// a chunk is never refused for how it LOOKS: standing alone it is derived from nothing, whatever its shape.
// The residue that remains is chains rather than pairs (H-b40-2, H-ks-4): three ids where A is a form of B
// and B a form of C drop two rows, and the alternative — a least-drop fixpoint — is ORDER-DEPENDENT, so the
// same corpus retrieved in a different order would silence a different chunk. That is worse, and it is
// recorded as a hole rather than papered over.
//
// The relation is ANTISYMMETRIC, which is what lets a caller drop one member of the pair in a single sweep
// without ordering or a fixpoint: every form but the citation itself is STRICTLY SHORTER than it, so
// DerivedFrom(a, b) implies len(b) < len(a) and no two ids can each be derived from the other.
func DerivedFrom(derived, canonical string) bool {
	if derived == canonical {
		return false
	}
	for _, form := range citationForms(derived) {
		if form == canonical {
			return true
		}
	}
	return false
}

// Validate checks EACH claim independently and returns every violation, in claim order.
//
// Per-claim, not per-answer: there is no "≥ N% cited ⇒ pass" whole-answer shortcut. A report is
// only as honest as its least-grounded line, and a confabulated line hides best among cited ones.
//
// The rules, exactly as the contract and docs pin them:
//
//   - A citation naming an id absent from known is DANGLING and fails, whatever the claim's class
//     — a footnote pointing at nothing (docs/04 #3 for citations). So is a citation that is not an
//     IDENTIFIER, even when the known-set contains it: see CitableID. An empty or whitespace-only
//     entry is a footnote pointing at nothing that happens to be MEMBERS of the id space, and the
//     two are the same defect (obligation L3.3-5, OPEN-FINDINGS 24GROUND-P1).
//   - A MEASURED claim with no citation fails — a corpus-grounded fact must name its source.
//   - An UNGROUNDED claim needs no citation and is never flagged for lacking one (docs/01 §7:
//     the policy is NEITHER refuse NOR fabricate — answer, and say so).
//   - inferred and computed are NOT flagged for a missing citation: their citation duty is a
//     design point docs/ does not settle, so this gate deliberately does not freeze it (recorded
//     as a hole in CONTRACT §S.2). It bites only where docs is unambiguous; S.3 is what stops any
//     class being presented AS measured.
//
// A dangling citation and a missing citation are distinct: a measured claim can only be one or
// the other (dangling requires a citation to exist), so a claim yields at most one violation here.
func Validate(claims []Claim, known KnownSet) []Violation {
	var violations []Violation
	for i, c := range claims {
		if dangling, id := firstDangling(c.Citations, known); dangling {
			// The two reasons are distinguished because the audit record is what an operator reads to decide
			// what to DO: "not in the known-set" points at retrieval, and "not an identifier" points at the
			// corpus. One remedy is re-running a query; the other is a row nothing should have written.
			reason := fmt.Sprintf("dangling citation: id %q is not in the known-set", id)
			if !CitableID(id) {
				reason = fmt.Sprintf("ill-formed citation: %q is not an identifier, so it names no source "+
					"whatever the known-set says about it", id)
			}
			violations = append(violations, Violation{ClaimIndex: i, Reason: reason})
			continue
		}
		if c.Class == envelope.Measured && len(c.Citations) == 0 {
			violations = append(violations, Violation{
				ClaimIndex: i,
				Reason:     "uncited measured claim: a corpus-grounded fact must name its source",
			})
		}
	}
	return violations
}

// firstDangling reports the first citation that may not be emitted. Absent id and present-but-false both
// dangle — that is what makes an empty known-set reject rather than wave everything through — and so does an
// entry that is not an identifier, however present it is.
//
// It asks Citable rather than `known[id]` for the reason Citable exists: the rule has one home now.
func firstDangling(citations []string, known KnownSet) (bool, string) {
	for _, id := range citations {
		if !Citable(id, known) {
			return true, id
		}
	}
	return false, ""
}
