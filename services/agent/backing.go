package agent

import (
	"crypto/sha256"
	"fmt"
	"log"

	"brain/api/envelope"
	"brain/api/grounding"
)

// ClaimHash is the frozen fingerprint CONTRACT.md (gates/perf-entail-sharing) pins for both trace
// lines below: the first 8 hex chars of sha256(claim text). Single-sourced here so
// cmd/scd/attribute.go's stage-1 trace and backs()'s stage-2 trace can never drift apart on what
// "the same claim" hashes to — the exact two-independent-readers shape backing.backs's own doc
// comment already names as the 207/350 stage-1/stage-2 disagreement's cause, one level up.
func ClaimHash(claim string) string {
	sum := sha256.Sum256([]byte(claim))
	return fmt.Sprintf("%x", sum)[:8]
}

// THE VETO GOVERNS EVERY `measured` CLAIM THAT CARRIES A CITATION — whoever supplied the citation.
//
// OPEN-FINDINGS 24GROUND-P12 (HIGH, prover pass 151), gates/grounding-veto-coverage VCV-1.
// docs/00-PRODUCT.md:47 (IMMUTABLE) — *"no input yields a measured, cited fabrication"*; :105 — the
// guarantee is *"model-independent"*; :115 — *"the model asserts, the product VETOES."*
//
// THE DEFECT, and it was a COVERAGE defect and not a verdict one. `grounding.ChunkBacksClaim` is the ONE
// home of "does this chunk back this claim" (gates/grounding-support/CONTRACT.md §2) and it was CORRECT —
// it was simply not on the path that produces most `measured` claims. `attribute()` runs only over the
// claims the answer turn left UNCITED (cmd/scd/attribute.go:55 continues past an already-cited claim), so
// a claim the MODEL cites itself was never put to the veto, and nothing downstream re-asked: both
// assemblers checked only that the citation RESOLVED. Measured end to end, 4 draws of 4 on the box, with a
// benign question and no adversary: a fabricated fact shipped `measured` with a corpus footnote.
//
// The four gates in this family all called the veto in isolation and graded its VERDICT, and every one of
// them stayed green when its only call site in the product was deleted — a unit test of a function cannot
// observe which callers reach it. That is why the fix lands HERE, at the assembly, where Claim, Citations
// and the cited chunk's TEXT meet and a served-surface gate can see the join.
//
// WHAT THIS FILE DOES NOT DO: it does not decide support. It ASKS `grounding.ChunkBacksClaim`, which keeps
// its one home. A second, differently-behaved backing test at the assembly would be a contract breach, and
// G-VCV-a would catch it — the census adjudicates with the one home, so any second opinion that disagrees
// reds the gate.

// assembleInput is the optional trailing input to both assemblers. It is a CLOSED option list — the two
// implementations below are the whole of it — and it is unexported deliberately: no package outside this
// one may add a kind of input to an assembler, while `agent.Artefact` and `agent.Backing` values remain
// perfectly passable from outside because a caller never has to name this type.
//
// IT IS A VARIADIC OPTION LIST AND THAT IS NOT A STYLE CHOICE — the same argument artefact.go records for
// `Artefact`, now load-bearing a second time. `gates/L3/CONTRACT.md` freezes both assemblers' POSITIONAL
// signature and gates/L3/l33, gates/L3/l34 and gates/known-set call them with exactly those arguments; an
// eighth positional parameter would make three frozen, accepted, mutant-certified units fail to COMPILE,
// which is a red gate and not a fix. `Artefact` was widened this way for that reason and the reason has not
// changed, so the widening 24GROUND-P12 requires joins the same list rather than breaking the signature.
type assembleInput interface{ isAssembleInput() }

// Backing carries the TEXT of each chunk an answer may cite, keyed by the citable id — the seam widening
// gates/grounding-veto-coverage/CONTRACT.md §2 authorises, and the thing without which VCV-1 cannot be
// enforced at the assembly at all: both assemblers were handed the known SET (ids) and never the text, so
// they could ask whether a citation resolved and could not ask whether it was true.
//
// It is the ADMITTED chunks — the ones that survived screening and are in `known` — because those are
// exactly the chunks a claim is allowed to cite. A citation that resolves to an id this map does not carry
// is REFUSED (see backing.backs): within a supplied backing the rule is fail-closed, so a caller that
// silently loses one chunk's text cannot thereby launder that chunk's citations past the veto.
//
// BackingText.Primary is what the veto is asked first — the enclosing SECTION when the caller has one
// (parent-child chunking arc, Step 2), the chunk's own text otherwise. Fallback is asked ONLY if Primary's
// evaluation reports ErrWouldTruncate (24ENTAIL-P3: the veto must never reason over a premise it did not
// see in full) — the chunk's own, always-shorter text, believed to fit. A caller with no parent leaves
// Fallback empty; ChunkBacksClaimWithFallback treats an empty or identical Fallback as nothing further to
// try, so this degrades to exactly the pre-arc single-premise behaviour when there is no parent to widen
// the question with.
type BackingText struct {
	Primary  string
	Fallback string
	// DocID is the chunk's parent-document identity (as stored at ingest) — 24RETR-P19 Fix A: carried
	// through to grounding.ChunkBacksClaimWithFallbackDocScoped/WholeChunkBacksClaimWithFallbackDocScoped
	// so entityGuard's chunk-OR-document widening sees the same evidence scope the question-side guard
	// already used (ChunkOrDocumentMentionsAllEntities). Empty is safe — see docIDFromContext's own doc
	// comment: an empty docID behaves exactly like the pre-widening chunk-only check.
	DocID string
}

type Backing map[string]BackingText

func (Backing) isAssembleInput() {}

// AttributionVerdict is one stage-1 (attribution, cmd/scd/attribute.go's scoreCandidates) entailment
// verdict for a (chunk, claim) pair — 24PERF-P1: stage 1 already asked the identical (premise, claim)
// question backs() below would otherwise ask again for the same ask's citation veto. Reason is the raw
// zeroReason (CitationWithheldFor maps it onto D-40's bool, same posture as backVerdict.reason).
type AttributionVerdict struct {
	ChunkID      string
	Claim        string
	Backed       bool
	UsedFallback bool
	Reason       string
}

// AttributionVerdicts is the additive, optional assembleInput carrying every stage-1 verdict computed
// for this ask (gates/perf-entail-sharing/CONTRACT.md). Omitted (nil) is always safe: splitInputs below
// seeds nothing, backs() finds no memo hit and dispatches the backend fresh — exactly the pre-24PERF-P1
// behaviour. This seam never REMOVES backs()'s own dispatch, only skips it when stage 1 already
// computed the identical (premise, claim) answer.
type AttributionVerdicts []AttributionVerdict

func (AttributionVerdicts) isAssembleInput() {}

// backing is the assembler-side view of the option list: the texts, plus whether a Backing was supplied at
// all. The distinction is load-bearing and it is the honest reading of an omitted option — the same rule
// `stamp` already applies to `Artefact`: an assembler told nothing about the chunks claims no knowledge of
// them, rather than pretending to a veto it cannot perform. A caller that supplies no Backing gets no veto,
// which is a REAL hole in this seam and is recorded as such in REPORT §HOLES; what closes it in practice is
// that G-VCV observes the PRODUCT's two call sites end to end at the served wire, so a regression that stops
// supplying the backing reds the unit. That is the whole point of a served-surface gate: a seam gate
// certifies the home, only a served-surface gate certifies the reach.
type backing struct {
	texts    map[string]BackingText
	supplied bool
	// memo caches a verdict by (premise text, claim text) — parent-child chunking arc, Step 2: every row
	// of one table shares ONE parent, so a claim citing several of those rows would otherwise ask the NLI
	// specialist the identical question once per row. Keyed on the TEXT, not on the citation id, because
	// that is what actually decides the answer and what several ids can share; nil until first use, which
	// keeps a `backing{}` zero value (no Backing supplied, b.supplied == false) safe to construct without
	// a map literal — backs() never reaches this cache on that path (its first line returns early).
	memo map[backingKey]backVerdict
}

// backingKey is (premise, claim) — see backing.memo's comment for why the pair, not just the premise.
type backingKey struct{ premise, claim string }

// backVerdict is one memoised answer: whether the premise backed the claim, whether reaching that
// answer needed the fallback premise (24ENTAIL-P3/P4) because the primary would have truncated, and
// the raw zeroReason the refusal carried, "" when backed or not one of the guards that sets one —
// grounding.CitationWithheldFor maps it onto D-40's bool.
type backVerdict struct {
	backed       bool
	usedFallback bool
	reason       string
}

// splitInputs separates the option list into its two kinds. Artefacts keep their documented "last value
// wins" rule (stamp), and so does a Backing — one option list, one rule.
func splitInputs(in []assembleInput) ([]Artefact, backing) {
	var arts []Artefact
	var b backing
	var verdicts AttributionVerdicts
	for _, opt := range in {
		switch v := opt.(type) {
		case Artefact:
			arts = append(arts, v)
		case Backing:
			b = backing{texts: v, supplied: true, memo: make(map[backingKey]backVerdict, len(v))}
		case AttributionVerdicts:
			verdicts = v
		}
	}
	// 24PERF-P1: seed the memo from stage 1's own verdicts BEFORE backs() is ever called, so the
	// citation veto reuses an already-computed (premise, claim) answer instead of a second backend
	// dispatch. Keyed on premise TEXT (bt.Primary), matching backs()'s own memo key exactly — a
	// verdict for a chunk this ask's Backing does not carry seeds nothing (fail-closed, same posture
	// backs() itself takes for an unknown id).
	for _, v := range verdicts {
		if b.memo == nil {
			continue // no Backing supplied at all — backs() never consults memo on that path either
		}
		bt, ok := b.texts[v.ChunkID]
		if !ok {
			continue
		}
		b.memo[backingKey{premise: bt.Primary, claim: v.Claim}] = backVerdict{backed: v.Backed, usedFallback: v.UsedFallback, reason: v.Reason}
	}
	return arts, b
}

// backs reports whether the cited chunk's section actually states the claim — the veto, asked at its one
// home, falling back to the chunk's own (shorter) text if the section did not fit the entailer's window
// (24ENTAIL-P3/P4) — and whether reaching that answer needed the fallback, so the caller can mark the
// claim (grounding.Claim.GroundedChildOnly) rather than let the fact stop at this function's return value.
// Memoised on (premise actually asked, claim): parent-child chunking arc, Step 2 — several ids can share
// one parent, so two citations on the same claim asking about the identical section text ask the NLI
// specialist once, not once per row (the arc's own "do not triple the NLI cost").
//
// reason (D-30 bind 3) is the raw zeroReason a refusal carried — "" when backed is true. keptCitations
// below maps it onto docs/07 §4 rev 3's closed wire set via grounding.DowngradeReasonFor.
func (b backing) backs(id, claim string) (backed, usedFallback bool, reason string) {
	if !b.supplied {
		log.Printf("scd: backing-verdict-trace chunk=%s claim_hash=%s cache_hit=%v zero_reason=%s", id, ClaimHash(claim), false, "")
		return true, false, "" // nothing was established about the chunks; see the type's doc
	}
	bt, ok := b.texts[id]
	if !ok {
		log.Printf("scd: backing-verdict-trace chunk=%s claim_hash=%s cache_hit=%v zero_reason=%s", id, ClaimHash(claim), false, "")
		return false, false, "" // fail closed inside a supplied backing
	}
	// G-PERF-instrumented (gates/perf-entail-sharing/CONTRACT.md): this line is UNCONDITIONAL, on
	// every invocation of backs() regardless of outcome — its absence must mean backs() was never
	// called, never "it was a hit so nothing was logged".
	if v, hit := b.memo[backingKey{premise: bt.Primary, claim: claim}]; hit {
		log.Printf("scd: backing-verdict-trace chunk=%s claim_hash=%s cache_hit=%v zero_reason=%s", id, ClaimHash(claim), true, v.reason)
		return v.backed, v.usedFallback, v.reason
	}
	// 24RETR-P4 Phase 1, 2026-09-03 unblock directive: stage 2 (this function) must ask the challenger
	// entailer the SAME single-call-per-chunk question stage 1 (cmd/scd/attribute.go's
	// attributeByArgmax) does — the two are one shared veto, not two independent opinions, and a
	// challenger evaluated one way by stage 1 and another way by stage 2 silently disagrees with
	// itself (measured: 207 of 350 stage-1 `measured` certifications downgraded here on the first
	// production run, before this branch existed).
	//
	// 24RETR-P7 (hardening arc STEP 4): this used to independently read SC_ENTAIL_CHALLENGER_BIN —
	// the exact drift this comment already names, closed by SINGLE-sourcing rather than trusting two
	// call sites to keep re-deriving the same env var identically forever. See
	// grounding.ChallengerWholeChunkModeActive's own doc comment; unchanged behaviour when no
	// challenger is configured (the default, every deployed configuration).
	//
	// 24RETR-P19 Fix A: the DocScoped variants — bt.DocID carries the SAME chunk-OR-document evidence
	// scope into entityGuard here that cmd/scd/attribute.go's stage-1 scoring call already uses (see
	// grounding.ChunkBacksClaimWithFallbackDocScoped's own doc comment for the CRITICAL CONSISTENCY
	// CONSTRAINT this mirrors — the exact 207/350 stage-1/stage-2 disagreement shape this must not
	// reopen).
	backsClaim := grounding.ChunkBacksClaimWithFallbackDocScoped
	backsClaimReason := grounding.ChunkBacksClaimWithFallbackDocScopedReason
	if grounding.ChallengerWholeChunkModeActive() {
		backsClaim = grounding.WholeChunkBacksClaimWithFallbackDocScoped
		backsClaimReason = grounding.WholeChunkBacksClaimWithFallbackDocScopedReason
	}
	backed, usedFallback = backsClaim(bt.Primary, bt.Fallback, bt.DocID, claim)
	// D-30 bind 3: the *Reason sibling is asked ONLY on the refusal path — the common (backed) case
	// pays no second entailer pass, and backed/usedFallback above are never overwritten by it (see that
	// function's own doc comment for why its own copies of them are discarded here).
	if !backed {
		_, _, reason = backsClaimReason(bt.Primary, bt.Fallback, bt.DocID, claim)
	}
	b.memo[backingKey{premise: bt.Primary, claim: claim}] = backVerdict{backed: backed, usedFallback: usedFallback, reason: reason}
	if usedFallback {
		b.memo[backingKey{premise: bt.Fallback, claim: claim}] = backVerdict{backed: backed, reason: reason}
	}
	log.Printf("scd: backing-verdict-trace chunk=%s claim_hash=%s cache_hit=%v zero_reason=%s", id, ClaimHash(claim), false, reason)
	return backed, usedFallback, reason
}

// backsComposed is composedSentenceVerified's (compose.go) call into this package's one veto home,
// widened for a composed sentence (`24L38-P6`, the operator's LIVE read of l40f INSTALLED:
// "summary and explanation are sets of quotes from the corpus"). backs() above asks the per-citation
// veto over the WHOLE chunk/section text, which chunkEntailmentScoreOneForm then walks one sentence at
// a time — a composed sentence genuinely merging facts from two DIFFERENT sentences of the SAME chunk
// is refused by every sentence in turn, even though the chunk as a whole states both facts.
//
// constituents is the composed line's own constituent claims — the measured claims the composer's tag
// actually named, the ones composeBody is deciding whether to absorb. This narrows the premise to the
// concatenation, in the chunk's own document order, of the SPECIFIC sentences that back each of them
// (grounding.BackingSentencesDocScoped) and asks the veto ONCE more over that undecomposed premise
// (grounding.SectionBacksClaimWithReason, `24SUMM-P43`'s own single-dispatch shape) — never over the
// chunk's full, unrelated remainder (CONTRACT.md's own X10m-authoring §3 hole: "the whole chunk,
// always" would admit an un-asked-for sentence's content into a composed line's effective premise).
//
// Falls back to backs() entirely — same log line, same memo, same whole-chunk behaviour — when fewer
// than two constituents are given (nothing to widen for), when no Backing was supplied or this id is
// unknown to it (backs()'s own early returns), or when BackingSentencesDocScoped finds no sentence
// backing any constituent at all (should not happen for an already-measured constituent, but fail-safe
// to the pre-24L38-P6 behaviour rather than an unconditionally-permissive premise).
func (b backing) backsComposed(id string, constituents []string, text string) (backed, usedFallback bool, reason string) {
	if len(constituents) < 2 || !b.supplied {
		return b.backs(id, text)
	}
	bt, ok := b.texts[id]
	if !ok {
		return b.backs(id, text)
	}
	premise := grounding.BackingSentencesDocScoped(bt.Primary, bt.DocID, constituents)
	if premise == "" {
		return b.backs(id, text)
	}
	backed, reason = grounding.ComposedSentenceBacksClaimDocScoped(premise, bt.DocID, text)
	log.Printf("scd: backing-composed-verdict-trace chunk=%s claim_hash=%s zero_reason=%s", id, ClaimHash(text), reason)
	return backed, false, reason
}

// keptCitations is the ONE citation-survival rule, used by AssembleAnswer and AssembleReport alike. A
// citation survives iff it RESOLVES into `known` (24GROUND-P1, 24GROUND-P2 — unchanged) AND, for a claim
// the model presents as `measured`, the chunk it names actually backs it (24GROUND-P12).
//
// BOTH ASSEMBLERS SHARE IT RATHER THAN EACH DECIDING. report.go already carries the argument for why, in
// the comment that landed with 24GROUND-P1: *"a fix at one site is a hypothesis about a class, and this is
// the same class at the sibling site; sharing the predicate is what keeps them from drifting again."* The
// finding names both assemblers, and a fix applied to one leaves the other lying — which the report half of
// G-VCV asserts directly.
//
// WHAT HAPPENS TO A VETOED CLAIM IS EACH ASSEMBLER'S EXISTING RULE, UNCHANGED, AND THAT IS THE POINT: a
// measured claim left with no surviving citation is DOWNGRADED to ungrounded with its text intact by
// AssembleAnswer (the honest move it already made for the uncited case), and becomes the literal UNKNOWN in
// AssembleReport. The veto adds no new disposition and invents no citation — it only removes a footnote the
// corpus does not support.
//
// THE VETO IS SCOPED TO `measured`, DELIBERATELY. `measured` is the word the wire uses for *drawn from the
// corpus and citable*, and it is the class docs/00:47 is written about. `inferred` is *"the model's
// reasoning over measured material"* — a chunk it reasoned FROM does not state it, so putting an inferred
// citation to a check that asks "does this chunk state this claim" would refuse nearly all of them and
// strip the operator's route back to the basis (docs/01 §7's over-refusal, the recorded failure mode).
// Recorded as a hole: docs/ does not freeze what a citation on a non-`measured` claim means, and a model
// that self-classed `inferred` while citing would go unvetoed — but it would also be telling the operator,
// on the wire, that the line is reasoning and not corpus fact.
// L3.8/X8 (gates/L3.8/CONTRACT.md §1, 24RETR-P21 closure): `refusedResolved` is the citation-survival
// rule's THIRD outcome, additive to `kept` — a citation that RESOLVED into `known` on a `measured` claim
// but the veto (b.backs) REFUSED. Before this, that case fell straight into the `continue` above and was
// indistinguishable, from the caller's side, from a citation that never resolved at all (dangling). X8
// requires the two be told apart: a resolving-but-refused citation renders `unverified` (preserved,
// checkable) while a never-resolving one renders the bare `unknown` gap (nothing to preserve). This
// changes NO existing disposition — `kept` and `groundedChildOnly` are computed exactly as before, so
// AssembleAnswer's downgrade and AssembleReport's literal-Unknown are untouched; this is a new, read-only
// observation layered beside them for the span assembler (explain.go) to use.
//
// citationWithheld (D-40, docs/07 §4 rev 4) is true iff this claim carried an ATTEMPTED citation that
// resolved into `known` and was then declined by a product-side mechanism — either the class-token
// closure check just below (a citation on a claim the product did not recognise as `measured`), or the
// support veto (grounding.CitationWithheldFor, mapping b.backs' own refusal reason). In practice there
// is one citation per claim on every path that reaches this today, so "first mechanism found" is not a
// real choice among competing ones. False when nothing refused maps to withheld (content-floor,
// entity-guard, ...) or the claim never attempted a citation at all, matching the wire rule that the
// field is false/absent for every other case.
func keptCitations(c grounding.Claim, known grounding.KnownSet, b backing) (kept []string, groundedChildOnly bool, refusedResolved []string, citationWithheld bool) {
	for _, cite := range c.Citations {
		id, ok := grounding.ResolveCitation(cite, known)
		if !ok {
			continue
		}
		// AND NO CITATION SURVIVES A CLASS THE PRODUCT DOES NOT RECOGNISE (24GROUND-P13,
		// gates/provenance-class-closure PCC-1; class.go carries the argument). This is the same
		// coverage question the veto below is the answer to, asked of the SELECTOR rather than of the
		// caller: every rule on this path selects with an equality against `measured`, so a claim wearing
		// a token the product never recognised satisfies none of them and sails past all of them. A
		// citation is the operator's route back to the corpus (docs/00 §2-§3); the product must not serve
		// a footnote under a class it cannot even name, whatever else it does with the claim.
		//
		// IT IS HERE, IN THE ONE CITATION-SURVIVAL RULE, AND NOT BESIDE THE DOWNGRADE. A citation dying in
		// a second place is exactly the drift 24GROUND-P1's fix consolidated away, and it is what lets the
		// two assemblers keep their DIFFERENT dispositions over one shared predicate: the answer downgrades
		// a claim with no surviving citation, the report turns it into the literal UNKNOWN, and neither has
		// to learn what a non-canonical class is.
		//
		// D-40/D-38: this IS class-token closure, one of the named mechanisms `citation_withheld` must
		// cover — a resolved citation is being withheld here, from a claim whose own class the product
		// never recognised, so it sets the same bool the support veto below sets.
		if !c.Class.Known() {
			citationWithheld = true
			continue
		}
		if c.Class == envelope.Measured {
			backed, usedFallback, reason := b.backs(id, c.Text)
			if !backed {
				refusedResolved = append(refusedResolved, id)
				if !citationWithheld {
					citationWithheld = grounding.CitationWithheldFor(reason)
				}
				continue
			}
			if usedFallback {
				groundedChildOnly = true
			}
		}
		kept = append(kept, id)
	}
	return kept, groundedChildOnly, refusedResolved, citationWithheld
}
