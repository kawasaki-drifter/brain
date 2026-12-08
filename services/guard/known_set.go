package guard

// THE KNOWN-SET'S INTERNAL CONSISTENCY (OPEN-FINDINGS 24GROUND-P4, gates/known-set/CONTRACT.md).
//
// CorpusChunkForContext decides ONE chunk, and it decides it correctly. What no function in this tree decided
// was what two ADMITTED ids mean RELATIVE TO EACH OTHER — and that is a decision, because api/grounding
// accepts a citation in more than one form. Plant one corpus chunk whose id is the literal
// `grounding.CiteLabel(victim)` and the string the product itself renders for the victim now designates two
// known chunks; L3.3-6 makes the resolver REFUSE, which is right, and the refusal is exactly what the planter
// wanted. The victim's fact leaves the answer as `ungrounded` and leaves the report as the literal UNKNOWN,
// `grounding.Validate` reports zero violations, and nothing anywhere separates "the corpus does not have it"
// from "somebody took it away". Measured end to end at both assembly sites by prover pass 70.
//
// EVERY GATE OVER THE RESOLVER IS GREEN ON THAT INPUT, and that is the structural reason this is here rather
// than one more assertion in gates/L3: G-L3.3f freezes the REFUSAL as the safe outcome, so a gate written to
// it agrees with the attack. The safe direction is still a direction and something has to hold the other side.
//
// SO THE SET-LEVEL DECISION GETS A HOME A GATE CAN REACH, which is the same move 24CITE-P1 made when the
// per-chunk rule was inline in an unexported method of package main: cmd/scd's verbEngine built the known-set
// in a loop nothing outside that package could call, and a rule that no exam can reach is a rule that survives
// eleven gates.

import (
	"strconv"
	"strings"

	"brain/api/grounding"
)

// CorpusChunk is one retrieved chunk as the corpus supplies it — all three fields untrusted, none
// privileged. A local type rather than services/knowledge.Chunk: guard must not depend on the store to
// decide admission.
//
// DocID ADDED 2026-11-17 (gates/verb-cite/CONTRACT.md §2 CITE-4, 24RETR-P41): the chunk's document
// identifier, exactly as untrusted as ID and Text (ingestion/ingest.py:711 sets it from a filename, not a
// hash the product computed) and carried through KnownSetForContext's pass 1 to the same
// CorpusChunkForContext call that already screens and fences ID and Text — that unit's CONTRACT owns the
// obligation; this is only the set-level struct's own field. Empty is not a taint verdict (CITE-4's own
// anti-vacuity rule): a chunk with no DocID is admitted exactly as before.
type CorpusChunk struct {
	ID    string
	DocID string
	Text  string
}

// DroppedChunk records a chunk the guard refused, and WHY, so that a refusal is attributable rather than
// silent. Reason is for the operator's record, not for control flow.
//
// THE TWO FIELDS ARE DIFFERENT KINDS OF THING AND THEY ARE ESCAPED IN DIFFERENT PLACES (KS-3,
// OPEN-FINDINGS 24GROUND-P6). ID is DATA — the raw corpus id, handed on unaltered so a consumer can match
// it, and escaped by whichever sink renders it (cmd/scd prints it %q). Reason is a LINE — English already
// rendered for a human, so any corpus string inside it is escaped HERE, where it is composed, because
// pre-rendering is precisely what moves the escaping decision away from the code that knows the sink.
//
// A field excluded from control flow is a field the gates treat as PROSE, and that is why nothing saw
// 24GROUND-P6: every arm in this unit read `known`, the context or the resolver's verdict, and none asked
// what this string could DO. Unquoted, one refused chunk rendered as three physical log lines, two of them
// authored entirely by the corpus.
//
// Reason must stay NON-EMPTY and ATTRIBUTING. KS-3 is about how the reason is rendered and is never a
// licence to stop giving one: `dropped` is what makes KS-1(a) honest, and a refusal an operator cannot see
// is the finding 24GROUND-P4 was built to close.
type DroppedChunk struct {
	ID     string
	Reason string
}

// KnownSetForContext decides, over the WHOLE retrieved set, which chunks the model may be shown, what it is
// invited to cite for each, and what was refused. It is the set-level sibling of CorpusChunkForContext and
// subsumes the loop that stood at cmd/scd/verbs.go:337-350.
//
//	known    the ids the emitted answer may cite, keyed by the LABEL CorpusChunkForContext returns
//	context  the model-facing corpus context, one admitted chunk's line per line, in INPUT ORDER —
//	         byte-for-byte what the loop it replaces produced, so the 24INJ/verb-cite fence properties
//	         over that string are unchanged
//	dropped  every chunk that will not be shown, and why
//
// TWO PASSES, AND THEY ANSWER DIFFERENT QUESTIONS. The first asks of each chunk alone whether it may be shown
// at all — that is CorpusChunkForContext's, unchanged and still the one home of it. The second asks of the
// SURVIVORS whether any two of them make one string mean two chunks. A chunk can pass the first and fail the
// second, and that is not a defect in the first: `[<sha256>]` is a perfectly legal corpus id, screened clean,
// and it is only in the company of `<sha256>` that it is anything at all.
//
// KS-1(a), AND THE SURVIVOR RULE IS PART OF THE OBLIGATION RATHER THAN A DETAIL OF IT. "At most one of the
// colliding ids" is satisfied just as well by keeping the plant and dropping the victim, and that loses the
// same fact by the same mechanism with an extra step. So the survivor is the CANONICAL id — the one that is
// not itself obtained from another admitted id by rendering or by padding — and grounding.DerivedFrom, which
// owns the relation because it owns the forms, is what names it.
//
// ONE SWEEP, NO FIXPOINT, NO ORDERING. DerivedFrom is antisymmetric — every form the resolver reads a
// citation as, other than the citation itself, is STRICTLY SHORTER than it — so no id is both the canonical
// and the derived member of a pair and the answer does not depend on which chunk is examined first. Nothing
// is admitted here that was not admitted by the first pass, so the second pass can only ever shrink what
// reaches the model. (The reason stated here until 24GROUND-P5 was narrower — "CiteLabel lengthens by
// exactly two, TrimSpace never lengthens" — which was the whole domain of the relation as it then was, and
// the domain was the defect. The conclusion is unchanged and the argument that carries it is now the wider
// one.)
//
// WHAT THIS IS NOT, and it is the failure mode worth naming because it is the cheap fix: a policy on an id's
// FORM. "Refuse any id containing a bracket" would green the planted case and is WRONG — CitableID admits any
// non-blank scheme on purpose (24GROUND-P1), `planted.txt#3` and `0` are legitimate corpus ids, and an
// appliance that can only cite corpora it wrote itself has no reason to hold one (docs/01 §7). The question
// asked here is never whether an id looks like one the product would have chosen; it is only whether this id,
// TOGETHER WITH ANOTHER ADMITTED ID, makes one string mean two sources.
func KnownSetForContext(chunks []CorpusChunk) (grounding.KnownSet, string, []DroppedChunk) {
	// PASS 1 — per chunk, and the decision is CALLED rather than copied.
	type admission struct {
		label string
		line  string
		ok    bool
	}
	admitted := make([]admission, len(chunks))
	labels := make([]string, 0, len(chunks))
	for i, c := range chunks {
		label, line, ok := CorpusChunkForContext(c.ID, c.DocID, c.Text)
		admitted[i] = admission{label: label, line: line, ok: ok}
		if ok {
			labels = append(labels, label)
		}
	}

	// PASS 2 — over the survivors of pass 1, and over their LABELS, because the label is what the model is
	// invited to quote and what `known` is keyed by. A chunk is derived if ANY other admitted chunk is the
	// canonical id it was obtained from.
	//
	// `canonicalOf[i]` is the chunk THIS ONE COLLIDED WITH — the first admitted label it derives from — and
	// that is all it is. It was read as the survivor until 24GROUND-P7 and as the walk's starting point
	// until 24GROUND-P8; it is neither. Its one remaining reader is the refusal record's account of what
	// became of the collision PARTNER, which is a different question from who keeps their place and is
	// answered below by `shown` rather than by this array alone.
	derived := make([]bool, len(chunks))
	canonicalOf := make([]string, len(chunks))
	for i := range chunks {
		if !admitted[i].ok {
			continue
		}
		for _, other := range labels {
			if grounding.DerivedFrom(admitted[i].label, other) {
				derived[i] = true
				canonicalOf[i] = other
				break
			}
		}
	}

	// PASS 2b — WHAT A CITATION OF EACH REFUSED ID NOW DESIGNATES (KS-5, 24GROUND-P8), resolved before a
	// single refusal is written down, because a record's claim is only true or false against the whole
	// call's outcome and the old one was composed while that outcome was still being decided.
	//
	// THE RESOLVER ANSWERS IT, AND THAT IS THE WHOLE OF THE FIX. What stood here until 24GROUND-P8 was a
	// WALK up the derivation chain to the first label still shown — and that answers a DIFFERENT QUESTION
	// from the one the record asks. The record's claim is "citing this id reaches that chunk". The walk's
	// answer was "this is who the collision that removed me ultimately left standing". Over the chain
	// {X, [X], [[X]]} the two come apart: the walk reached X, and a citation of `[[X]]` reaches NOTHING,
	// because citationForms unwraps ONCE and never closes, so X is not a form of `[[X]]` at all. The
	// operator was told the content was still recoverable through X. It was not. KS-4 made the id in that
	// sentence true and left the sentence false (census, prover pass 73: C3 = 329 of 490).
	//
	// The walk could also be wrong the other way, which nothing had measured: `canonicalOf[i]` is the FIRST
	// pass-1 label `i` derives from, so where that partner is itself dropped and a DIFFERENT form of `i` is
	// shown, the walk follows the first one's chain straight past the chunk the resolver actually lands on.
	//
	// SO THE RELATION IS ASKED OF THE CODE THAT OWNS IT rather than restated beside it — 24GROUND-P5's own
	// fix arriving at the record. There, DerivedFrom hand-restated citationForms and recognised 10 of the 90
	// strings the package accepts; a second copy of "what a citation designates" in THIS package is that
	// defect one package over, and it is the copy that would agree with a wrong implementation.
	//
	// IT IS ASKED OF THE RAW CORPUS ID, not of `admitted[i].label`, because the id is what the operator sees
	// in the record and what a citation would be written as — and because a chunk pass 1 refused has no
	// label at all while KS-5's second direction still binds its record. For an admitted chunk the two are
	// the same string (CorpusChunkForContext returns the id as the label).
	chunkOf := map[string]int{}
	for i := range chunks {
		if !admitted[i].ok {
			continue
		}
		if _, seen := chunkOf[admitted[i].label]; !seen {
			chunkOf[admitted[i].label] = i
		}
	}
	shown := func(label string) bool {
		i, ok := chunkOf[label]
		return ok && admitted[i].ok && !derived[i]
	}
	// THIS IS THE ONE PLACE THE PARTITION IS RESTATED, and the restatement is deliberate rather than
	// overlooked. `shown` answers the same question the switch below answers, over the same two arrays, both
	// already final; the alternative — building `known` in its own loop first and letting the switch merely
	// render it — was written, MEASURED, and rejected, because it moves the decision out of the switch and a
	// defect at the switch then produces a chunk that is SHOWN to the model and RECORDED AS REFUSED at the
	// same time (b42 §4, H-b42-4; it also turned g-ks-a-refuse-by-form vacuous). G-KS-f gates that state as
	// of r42 — but the state being gated is a reason to keep the single switch, not a licence to add a
	// second decision beside it.
	//
	// `kept` is a PROJECTION of `shown`, never a second decision, and BOTH directions of a disagreement with
	// the switch are gated rather than argued: a label here and not there makes the record name a chunk this
	// call did not return (G-KS-d arm 1), and a label there and not here makes the record fall silent where
	// a citation does reach a survivor (G-KS-e arm 1(b) and arm 2). ResolveCitation's codomain is exactly
	// this set, so nothing below can name anything outside it.
	kept := grounding.KnownSet{}
	for _, label := range labels {
		if shown(label) {
			kept[label] = true
		}
	}
	survivor := make([]string, len(chunks))
	survivorFound := make([]bool, len(chunks))
	for i, c := range chunks {
		survivor[i], survivorFound[i] = grounding.ResolveCitation(c.ID, kept)
	}

	known := grounding.KnownSet{}
	var context strings.Builder
	var dropped []DroppedChunk
	for i, c := range chunks {
		// KS-3 (24GROUND-P6) AND KS-5 (24GROUND-P8) MEET HERE, ONCE. The id a record is about to name is a
		// SECOND corpus-controlled string, and both recording branches below may name it, so it is escaped
		// exactly once and in the place that knows this string is destined for an operator-facing LINE.
		// Composing it here rather than in each branch is what keeps ONE escaping decision in the file: two
		// call sites are two chances for the next one to be hand-rolled, which is the defect
		// g-ks-c-hand-roll-the-quoting models.
		named := ""
		if survivorFound[i] {
			named = strconv.Quote(survivor[i])
		}
		switch {
		case !admitted[i].ok:
			// H-b40-1: CorpusChunkForContext reports admitted=false and not WHY, so this reason states the
			// fact observed and no more. Re-asking CitableID/Screen here to name the field would be a second
			// copy of a decision already made, and a reason that drifts from its decision is worse in an
			// operator's record than a reason that is merely short.
			//
			// KS-5's SECOND DIRECTION BINDS THIS BRANCH TOO, and that is why it is here rather than only one
			// case down. The obligation is over refusal RECORDS, not over collision records: a chunk the
			// SCREEN refused can still have an id that a citation resolves through — plant `[X]` beside `X`
			// with tainted text and `[X]` never reaches pass 2 at all, while a citation of `[X]` goes on
			// designating `X`. Staying silent there costs the operator the same fact for the same reason.
			// The clause is careful to claim only what is true: the resolved chunk is a DIFFERENT chunk that
			// this call kept, never a place this one's text went.
			reason := "the guard did not admit this chunk for the model context (not an identifier, or the screen refused its id or its text)"
			if survivorFound[i] {
				reason += ". A citation of this id designates " + named + ", which this call did keep — a different chunk, not this one's text."
			}
			dropped = append(dropped, DroppedChunk{
				ID:     c.ID,
				Reason: reason,
			})
		case derived[i]:
			// KS-3 (24GROUND-P6): the survivor's id IS A SECOND CORPUS-CONTROLLED STRING, and it is quoted
			// because this reason is an operator-facing line. Unquoted, one refused chunk rendered as THREE
			// physical log lines — a corpus author who put a newline and `scd: corpus chunk "x" NOT shown to
			// the model` in an id forged that record verbatim for a chunk nothing dropped, and could bury a
			// real refusal in noise the same way. `ID` was already right (cmd/scd prints it %q); this is the
			// same discipline one field over, applied where the string is BUILT rather than where it is
			// printed, because the printer is an unexported method of package main that no gate can reach
			// (H-ks-5) and a property no exam can observe is the unreachability this whole unit exists to
			// undo. Quoting here holds for every sink, including the ones not written yet.
			//
			// KS-4 (24GROUND-P7): THE ID NAMED HERE IS THE ONE THAT REALLY SURVIVED, not the one this chunk
			// collided with — and in a CHAIN those are different chunks. It is resolved in pass 2b, above
			// this loop, because a claim about who kept their place cannot be composed honestly by a loop
			// that is still deciding it.
			//
			// KS-5 (24GROUND-P8): AND THE CLAIM MADE ABOUT THAT ID MUST BE TRUE OF THE RESOLVER. "The chunk
			// that keeps its place is K" is read by an operator the only way it can be read — these two
			// collided, the content is still reachable through K, stop looking — so it may be said only
			// where a citation of THIS id really does designate K. Pass 2b asks ResolveCitation exactly
			// that, so the sentence below is now a rendering of the resolver's own answer rather than a
			// second account of it.
			//
			// AND THE SENTENCE HAD TO CHANGE WITH THE ID, because naming the root in the old sentence would
			// have swapped one false claim for another: `[[X]]` is a citation form of `[X]` and NEVER of `X`
			// (citationForms: ONE UNWRAP, NEVER A CLOSURE). So the collision partner is described and the
			// KEEPER is named, which are two different chunks in a chain and the same chunk in a pair.
			reason := "collision inside the known-set (24GROUND-P4, KS-1): this id is a citation form the " +
				"resolver accepts for another chunk admitted from this same retrieval — admitting both " +
				"would make one citation string designate two chunks, and the resolver would then refuse a " +
				"citation of that chunk which is correct. "
			if survivorFound[i] {
				reason += "The chunk that keeps its place is " + named +
					" and this one is not shown."
			} else {
				// A REFUSAL TO CLAIM, NOT A GUESS, and 24GROUND-P8 is what made this branch REACHABLE. It
				// was written for a dead end the antisymmetry argument said could not happen; the live case
				// is the chain's leaf, where a citation of `[[X]]` designates nothing at all because the
				// acceptance rule unwraps once. A record is the one place in this unit where being wrong is
				// silent, so where the claim cannot be made truthfully the operator is told less rather than
				// told something false.
				//
				// THE PARTNER CLAUSE IS ASSERTED FROM `shown`, NOT FROM THE ABSENCE OF A KEEPER. It is a
				// different fact — what became of the chunk this one collided with — and it is the
				// actionable half: it tells the operator the whole chain went, rather than leaving them to
				// infer it. Saying it only when the code has established it is docs/04 #14 read forwards.
				reason += "The chunk that keeps its place cannot be named: a citation of this id designates " +
					"no chunk this call kept."
				if !shown(canonicalOf[i]) {
					reason += " The chunk this one collides with was itself not shown."
				}
			}
			dropped = append(dropped, DroppedChunk{ID: c.ID, Reason: reason})
		default:
			known[admitted[i].label] = true
			context.WriteString(admitted[i].line)
			context.WriteString("\n")
		}
	}
	return known, context.String(), dropped
}

// THE WALK THAT STOOD HERE IS GONE (24GROUND-P8), and its absence is the fix rather than a tidy-up.
//
// `survivingCanonical` followed the derivation chain from the collision partner to the first label still
// shown, and it was the whole of KS-4's mechanism. KS-5 is the discovery that it answered the wrong
// question: the record's claim is about what a CITATION of the refused id designates, and the chain's root
// is not that — `citationForms` unwraps ONCE, so over {X, [X], [[X]]} the walk reached X while a citation of
// `[[X]]` reaches nothing. Pass 2b now asks grounding.ResolveCitation, which is the code that owns the
// question, so there is no second traversal of the relation in this package to keep in step with it.
//
// WHAT WENT WITH IT: the `derivedFrom` map, which existed only to be walked, and the bound-and-fail-safe
// this comment used to argue for. The termination argument that made the walk safe lived in api/grounding
// (DerivedFrom is antisymmetric by strict length decrease) and was depended on here — the cross-package
// obligation H-b42-3 names. That dependency is now discharged by deletion: there is no loop left to
// terminate. H-b42-3 itself is NOT closed, because the same relation still decides who is dropped.
