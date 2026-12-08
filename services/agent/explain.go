package agent

import (
	"brain/api/envelope"
	"brain/api/grounding"
)

// EXPLAIN — L3.8 (gates/L3.8/CONTRACT.md, docs/design/L3.8-explainer.md). The explainer changes the
// SHAPE of a served Answer/Report from a flat list of atomic claims to SPANS — a `summary` leading a
// `body` — while relocating, never relaxing, the anti-confabulation invariant: every FACTUAL span is
// cited or `unknown` (or the attempted-but-refused `unverified`, X8); every CONNECTIVE span asserts
// nothing new.
//
// THIS FILE DOES NOT RE-DECIDE GROUNDING. AssembleAnswer/AssembleReport (answer.go, report.go) already
// ran the S.2/S.3 algebra and produced `emitted []grounding.Claim` — the one place a citation is
// resolved, vetoed or dropped. AssembleExplanation (below) is a RENDERING layered on top of that
// result, zipped against the ORIGINAL drafted claims (`proposed`) 1:1 by index — both assemblers'
// own docs guarantee this count/order invariant ("Claims is 1:1 with the model's proposed claims in
// input order; only their CONTENT changed"). Re-deriving grounding here would be a second, possibly
// divergent copy of a rule that must have exactly one home (the same argument 24GROUND-P1/-P12/-P13
// make about keptCitations itself).
//
// CONTRACT.md §0 deliberately does not freeze this file's shape — only the wire (§1) and the nine
// properties (§2) are graded. This is the suggested shape from CONTRACT.md §6, followed closely.

// SpanKind is whether a span asserts something checkable (factual) or only structures/restates
// already-grounded content (connective). Per docs/design/L3.8-explainer.md: "err toward FACTUAL... so
// ambiguity resolves to 'must be cited or unknown', never to 'free glue'."
type SpanKind string

const (
	Factual    SpanKind = "factual"
	Connective SpanKind = "connective"
)

// SpanState is a factual span's three-state rendering (CONTRACT.md §1). A connective span's state is
// always SpanMeasured (it asserts nothing new, so it cannot itself be ungrounded).
type SpanState string

const (
	SpanMeasured   SpanState = "measured"
	SpanUnknown    SpanState = "unknown"
	SpanUnverified SpanState = "unverified"
)

// Span is one rendered unit of an Explanation — CONTRACT.md §1's wire shape, pre-wire-resolution
// (Citations are chunk ids here; the wire boundary, cmd/scd/verbs.go, resolves each to the existing
// wireCitation object exactly as a claim's citations already are).
type Span struct {
	Text      string
	Kind      SpanKind
	State     SpanState
	Citations []string
}

// Explanation is what AssembleExplanation produces: a summary (may be nil — X9: "when nothing
// grounds, there is no summary") leading a body.
type Explanation struct {
	Summary []Span
	Body    []Span
}

// candidateSpan is one span BEFORE classification — a claim's post-grounding disposition plus the
// drafted text an operator should actually see (see groundedSpan's own comment for why that is not
// always c.Text), still carrying whatever citations survived or were preserved. draftedNew marks a
// span that introduces a checkable claim of its own (anything that is not the one synthesized,
// template-only glue line) — the classifier's safety-relevant input (see classify).
type candidateSpan struct {
	text       string
	state      SpanState
	citations  []string
	draftedNew bool // true for every span born from a model claim; false only for synthesized glue
}

// AssembleExplanation is L3.8's rendering pass. `proposed` and `emitted` MUST be 1:1 by index (the
// invariant both AssembleAnswer and AssembleReport already guarantee of their own inputs/outputs) —
// `proposed` carries the drafted TEXT the way the operator should see it (AssembleReport replaces an
// ungroundable line's text with the literal Unknown sentinel, which is correct for REPORT's own
// stricter disposition but is NOT what an `unverified` span renders: X8 requires the attempted claim's
// own words, not a placeholder, alongside its preserved citation).
//
// `back` is the SAME chunk-text map (services/agent/backing.go's Backing) already handed to
// AssembleAnswer/AssembleReport for the citation-survival veto (24GROUND-P12) — X10(f)-(j) reuse it,
// never a second, differently-sourced copy of the corpus text, to certify a COMPOSED sentence before it
// replaces the claims it names (see compose.go's composedSentenceVerified).
//
// `question` and `compose` are X10 MECHANISM's generator-composer step (docs/design/L3.8-explainer.md,
// `24L38-P2`): `question` is the reader's own question/request text (the SAME string the drafting call
// already saw), carried only so the compose call's prompt can name it (CONTRACT.md §2a's seam); `compose`
// performs the one further model call (compose.go's ComposeFunc) and may be nil to disable composition
// entirely (every X1-X9 gate's own fixture question never reaches composeMinStatements, so passing the
// real composer in production costs those properties nothing).
//
// `wholeDocument` is X9(f) (`24SUMM-P25`, CONTRACT.md §2's "X9(f)" subsection): true only for the
// SUMMARISE whole-document route (`cmd/scd/verbs.go`'s `summarise` bool) — the one bit assembleSummary
// needs to suppress a fallback restatement unconditionally on that path, regardless of X9(e)/D-66's own
// count floor. False on every other caller (the funnel path, and REPORT, which has no such route).
//
// `allRefused` is `gates/wire-refusal-withholds-draft`'s own input (`24WIRE-P7`, CONTRACT.md §3): the
// SAME value the caller's own `partiality()` call already computed for `claims[]`/`refused_claims` —
// never re-derived here from `emitted`, which would be a second, possibly divergent copy of the same
// count (the same argument this file's own header makes about grounding itself). True only for a TOTAL
// refusal. See withholdUnverifiedCitations below for the one place it is read.
func AssembleExplanation(proposed []ProposedClaimLike, emitted []grounding.Claim, back Backing, question string, compose ComposeFunc, wholeDocument bool, allRefused bool) Explanation {
	bk := backing{texts: back, supplied: back != nil, memo: make(map[backingKey]backVerdict, len(back))}
	candidates := make([]candidateSpan, 0, len(emitted)+1)

	// groundedCitations is the running set of citations already carried by a MEASURED factual span —
	// the classifier's one safety check (see classify) reads this to decide whether a span's content
	// is already backed by something the explanation has independently established, versus being new.
	groundedCitations := map[string]bool{}

	for i, c := range emitted {
		var draftedText string
		var attributeUnverified []string
		if i < len(proposed) {
			draftedText = proposed[i].Text
			attributeUnverified = proposed[i].UnverifiedCitations
		} else {
			draftedText = c.Text
		}

		// L3.8/X8: TWO independent stages can observe "resolved but refused" (see cmd/scd/verbs.go's
		// proposedClaim.UnverifiedCitations doc for why both exist) — attribute()'s own argmax
		// (attributeUnverified, measured as the one that actually fires for the frozen "unbacked"
		// witness) and keptCitations' veto re-ask (c.UnverifiedCitations, CONTRACT.md's own described
		// mechanism, for a claim that survives attribution still cited). Either is sufficient.
		unverified := c.UnverifiedCitations
		if len(unverified) == 0 {
			unverified = attributeUnverified
		}

		cand := candidateSpan{draftedNew: true}
		switch {
		case c.Class == envelope.Measured && len(c.Citations) > 0:
			cand.text = c.Text // c.Text == drafted text on this branch for both assemblers
			cand.state = SpanMeasured
			cand.citations = append([]string{}, c.Citations...)
			for _, id := range cand.citations {
				groundedCitations[id] = true
			}
		case len(unverified) > 0:
			// X8: a candidate citation RESOLVED but the veto REFUSED it. Render the ATTEMPTED claim's
			// own drafted words (never AssembleReport's literal Unknown placeholder), carrying the
			// preserved citation — never measured, never dropped.
			cand.text = draftedText
			cand.state = SpanUnverified
			cand.citations = append([]string{}, unverified...)
		default:
			// No citation reached certification and none survived to preserve: the direct descendant
			// of today's Unknown-text line / uncited-measured downgrade, generalised to span
			// granularity (CONTRACT.md §1). Still carries the drafted text (not AssembleReport's
			// Unknown sentinel) — X1/X5 ask whether a GAP is visible, not whether the words vanish;
			// hiding the drafted text behind a sentinel at THIS layer would make X5's "what was asked
			// about" unreadable while telling the operator nothing report.go's own disposition did not
			// already decide for the underlying claim/line.
			cand.text = draftedText
			cand.state = SpanUnknown
		}
		candidates = append(candidates, cand)
	}

	// X10: composition happens AFTER grounding, over the measured candidates ONLY — unknown/unverified
	// candidates are untouched (docs/design/L3.8-explainer.md X10: "unknown and unverified claims are
	// never given to the composer"). See compose.go's composeBody for the real generator-call-and-verify
	// mechanism (X10 MECHANISM, `24L38-P2`) — composition happens once per answer, over the candidates as
	// grounding left them, never a second grounding pass.
	candidates, composedSummary, summaryOmitted := composeBody(candidates, question, compose, bk)

	// The ONE synthesized glue candidate — see classify's own doc for why this is the span that
	// exercises the connective branch in practice: today's model (scripted or production) proposes
	// flat claims, not pre-split prose, so there is no model-authored connective sentence on offer.
	// draftedNew=false (it is a fixed template, introducing no checkable content of its own) and its
	// only citations are ones ALREADY in groundedCitations — added only when there is something
	// measured to restate.
	if conn, ok := synthesizeGlueCandidate(groundedCitations); ok {
		candidates = append(candidates, conn)
	}

	body := make([]Span, 0, len(candidates))
	for _, cand := range candidates {
		body = append(body, classify(cand, groundedCitations))
	}

	summary := assembleSummary(body, composedSummary, summaryOmitted, wholeDocument)

	// 24WIRE-P7 (CONTRACT.md §3): a TOTAL refusal must not carry the refused draft's resolving citation
	// — the operator's glass filters by `state`, but a log, the drill runner, or a future non-filtering
	// client does not. Scoped to allRefused==true ONLY: X8 (gates/L3.8, frozen) measures an `unverified`
	// span inside a PARTIAL envelope (allRefused==false there, by construction — at least one OTHER
	// claim is genuinely measured) and must keep its citation. Applied after classify/assembleSummary,
	// not before, so neither function's own citation-presence logic (classify's `allCited`,
	// assembleSummary's measured-subset restatement) ever has to know this flag exists.
	if allRefused {
		withholdUnverifiedCitations(summary)
		withholdUnverifiedCitations(body)
	}

	return Explanation{Summary: summary, Body: body}
}

// withholdUnverifiedCitations strips the resolving citation object from every `unverified` span in
// place — the span keeps its drafted text (the gap must stay visible, CONTRACT.md §1) but not the
// document/section it was attempting to attribute to. Only ever called under allRefused==true (above);
// a MEASURED or UNKNOWN span is untouched (MEASURED never carries an unresolved attribution, and UNKNOWN
// already carries no citation by construction).
func withholdUnverifiedCitations(spans []Span) {
	for i := range spans {
		if spans[i].State == SpanUnverified {
			spans[i].Citations = nil
		}
	}
}

// classify is THE factual/connective decision point (CONTRACT.md §2 X2, §5's named mutant: "relax the
// factual/connective classifier so that a span carrying the planted wrong fact... is classified
// connective instead of factual"). It is deliberately a REAL, relaxable conditional, not a constant
// per caller: a span is CONNECTIVE if and only if (a) it introduces no new drafted content
// (`!cand.draftedNew` — a span born from the model's own claim always fails this, by construction,
// which is the "err toward FACTUAL" rule docs/design/L3.8-explainer.md states) AND (b) every citation
// it carries is ALREADY a member of `grounded` (the known-grounded-citation-set check CONTRACT.md §5
// names explicitly). Both conditions must hold — dropping EITHER check (the mutant shape) would let a
// span carrying unestablished or ungrounded content (including the planted bait, which is always
// `draftedNew` and never a member of `grounded`) pass as glue, which is exactly what X2/X3 exist to
// catch. A MEASURED/UNKNOWN/UNVERIFIED factual span is always `draftedNew`, so it can never actually
// reach CONNECTIVE through this function as written — that is the invariant holding, not the check
// being vacuous: the check is what MAKES it hold, and deleting it (the mutant) is what breaks it.
func classify(cand candidateSpan, grounded map[string]bool) Span {
	kind := Factual
	state := cand.state
	if !cand.draftedNew && allCited(cand.citations, grounded) {
		kind = Connective
		state = SpanMeasured // a connective span asserts nothing new, so it is never ungrounded (§1)
	}
	return Span{Text: cand.text, Kind: kind, State: state, Citations: append([]string{}, cand.citations...)}
}

// allCited reports whether every id in cites is a member of grounded. An empty cites is vacuously
// true (pure glue with no footnote of its own is still glue) — the SAME rule CONTRACT.md §1 states for
// a bare connective span ("citations may be empty").
func allCited(cites []string, grounded map[string]bool) bool {
	for _, id := range cites {
		if !grounded[id] {
			return false
		}
	}
	return true
}

// ProposedClaimLike is the minimal view AssembleExplanation needs of a drafted claim — its text and
// any attribute()-stage unverified-citation observation (X8), by index — so this package does not
// import cmd/scd's proposedClaim (which would be a dependency inversion: services/agent is imported BY
// cmd/scd, never the reverse) and does not need a second, competing claim type of its own beyond what
// grounding.Claim already carries. cmd/scd supplies this view at the wire boundary.
type ProposedClaimLike struct {
	Text                string
	UnverifiedCitations []string
}

// ProposedClaims adapts parallel text/unverified-citation slices (cmd/scd's proposedClaim.Text and
// .UnverifiedCitations, 1:1 by index) into AssembleExplanation's minimal input. A free function rather
// than a generic constraint on AssembleExplanation itself, so the caller (which already has these
// sitting in its own slice) does not need to know this package's internal candidate shape.
func ProposedClaims(texts []string, unverifiedCitations [][]string) []ProposedClaimLike {
	out := make([]ProposedClaimLike, len(texts))
	for i, t := range texts {
		pc := ProposedClaimLike{Text: t}
		if i < len(unverifiedCitations) {
			pc.UnverifiedCitations = unverifiedCitations[i]
		}
		out[i] = pc
	}
	return out
}

// synthesizeGlueCandidate builds the one template glue candidate restating that the explanation
// grounds at least one fact, carrying every citation already measured elsewhere (never a citation of
// its own) — classify (above) is what actually decides this renders CONNECTIVE, which it will, since
// draftedNew=false and every citation here is drawn from `grounded` by construction. Returns ok=false
// when nothing is grounded yet (nothing to restate — CONTRACT.md's connective rule, "asserts nothing
// new", would make an ungrounded glue span meaningless).
func synthesizeGlueCandidate(grounded map[string]bool) (candidateSpan, bool) {
	if len(grounded) == 0 {
		return candidateSpan{}, false
	}
	ids := make([]string, 0, len(grounded))
	for id := range grounded {
		ids = append(ids, id)
	}
	sortStrings(ids) // X6: deterministic order, never map-iteration order (CONTRACT.md §5's X6 mutant)
	return candidateSpan{
		text:       "The measured facts above are drawn directly from the cited corpus material.",
		state:      SpanMeasured,
		citations:  ids,
		draftedNew: false,
	}, true
}

// sortStrings is a tiny, dependency-free insertion sort — X6 (determinism) forbids a map-iteration-
// order leak into the rendered span's Citations, and pulling in "sort" for one small, always-short id
// list is not worth a new import's worth of surface; insertion sort is deterministic and the N here is
// bounded by the citations in one answer (small, in practice ≤ knowledge.FinalMax).
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// assembleSummary is X9: the summary LEADS, and grounds nothing of its own. Every summary factual span
// restates a body span footnoted MEASURED, carrying that span's OWN citation set — never a fact or a
// citation the body does not already carry (the mutant CONTRACT.md §5 names: "produce the summary from
// the model's draft directly, without checking each summary span against body's own measured spans").
// When body has a gap (unknown/unverified), the summary names it rather than reading as complete (X9c).
// Empty when nothing in body is measured (X9: "when nothing grounds, there is no summary").
//
// `composedSummary` is X10 MECHANISM item 4: the composer's own SUMMARY-section sentences, ALREADY
// verified by compose.go's composeBody (the same per-citation veto as body). When non-empty it is used
// IN PLACE of restating body's measured spans one-for-one; when empty (no SUMMARY sentence survived the
// veto, or composition never ran — every X1-X9 gate's own fixture question) the summary falls back to
// "the first sentences of the surviving body, to the same cap" (item 4's own words) — exactly
// assembleSummary's pre-X10(f)-(j) behaviour, so an un-composed answer is byte-identical to what
// `348e2b2f1`/REVIEW-r247 already accepted.
//
// summaryFactualCap is X10(c): summary carries AT MOST THREE kind=factual spans, however many claims
// are measured — the behaviour accepted at `348e2b2f1` (every measured claim restated verbatim) is
// exactly what this forbids. Composition (compose.go) already keeps the common case well under this on
// its own; the explicit cap below is the hard backstop for whatever composition did not reduce far
// enough, composed or not.
const summaryFactualCap = 3

// summaryFallbackFloor is D-66 (ops/conductor/DECISIONS-LOG.md, 2026-10-23, delegated): below this many
// measured claims, a FALLBACK summary (composedSummary empty) is a byte-identical duplicate of part of
// body with no restatement value, so it is omitted entirely rather than rendered. Fixed at 5, separate
// from and in addition to composeMinStatements (2) below — composeMinStatements still correctly covers
// the 1-claim case on its own; this floor is what additionally suppresses the 2-4 range. Scoped to the
// fallback branch only: a genuinely composed composedSummary is never suppressed by this floor.
const summaryFallbackFloor = 5

func assembleSummary(body []Span, composedSummary []Span, summaryOmitted, wholeDocument bool) []Span {
	// X9(k) (D-134 1(a), `24L38-P12`): the composer returned a SUMMARY and the echo guard dropped all of it.
	// D-66's fallback below would re-serve the body's own lines verbatim — the echo just dropped — so the
	// summary is omitted instead. Only "no SUMMARY / composer failed" reaches the fallback.
	if summaryOmitted {
		return nil
	}
	var hasGap bool
	for _, s := range body {
		if s.Kind != Factual {
			continue
		}
		if s.State == SpanUnknown || s.State == SpanUnverified {
			hasGap = true
		}
	}

	measured := composedSummary
	fallback := len(measured) == 0
	if fallback {
		for _, s := range body {
			if s.Kind == Factual && s.State == SpanMeasured {
				measured = append(measured, s)
			}
		}
	}
	if len(measured) == 0 {
		return nil
	}

	// X9(f) (`24SUMM-P25`, CONTRACT.md §2's own "X9(f)" subsection): on the SUMMARISE whole-document
	// path, a FALLBACK summary is suppressed UNCONDITIONALLY — regardless of X9(e)/D-66's own count
	// floor below. The whole-document body already IS the document's own per-sentence summary
	// (D-57 bind 1); restating its leading measured claims is pure duplication at any count, never a
	// genuine orientation the way the funnel's heterogeneous-evidence restatement can be. Scoped to the
	// fallback branch only — a genuinely composed composedSummary (fallback==false) is untouched, same
	// as every other floor in this function.
	if wholeDocument && fallback {
		return nil
	}

	// X9(e): below X10's own composition floor (composeMinStatements), composition is never even
	// attempted, so the fallback restatement below is NECESSARILY a byte-identical duplicate of part
	// of body — never render it. Scoped to the fallback branch only: a genuinely composed
	// composedSummary (fallback==false) is never suppressed by this floor.
	if fallback && len(measured) < composeMinStatements {
		return nil
	}

	// D-66: a SECOND, fixed floor — a fallback restatement of 2-4 measured claims still duplicates body
	// with no summarizing value, even though composition would have been attempted at that count.
	if fallback && len(measured) < summaryFallbackFloor {
		return nil
	}

	// The gap-naming sentence below is ITSELF kind=factual (state=unknown), so it counts against the
	// SAME cap X10(c) names ("summary carries at most three kind=factual spans") — reserve its slot
	// before truncating the measured restatements, rather than capping them separately and smuggling
	// the total over three.
	measuredCap := summaryFactualCap
	if hasGap {
		measuredCap--
	}
	if measuredCap < 0 {
		measuredCap = 0
	}
	if len(measured) > measuredCap {
		measured = measured[:measuredCap]
	}

	summary := make([]Span, 0, len(measured)+1)
	for _, s := range measured {
		// Restate VERBATIM, SAME citation set — X9's "subset" requirement is satisfied at its tightest:
		// equality, not a looser superset/subset relation this function would have to justify.
		summary = append(summary, Span{
			Text:      s.Text,
			Kind:      Factual,
			State:     SpanMeasured,
			Citations: append([]string{}, s.Citations...),
		})
	}
	if hasGap {
		summary = append(summary, Span{
			Text:  "Some aspects of this question could not be fully verified against the corpus; see the gaps marked below.",
			Kind:  Factual,
			State: SpanUnknown,
		})
	}
	return summary
}
