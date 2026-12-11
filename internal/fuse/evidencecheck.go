// Evidence check: docs/design/observation-and-evidence.md §4.3, run over every claim this
// package emits before it reaches the store, and directly over a hand-built obs.Input by the
// gate's own mutant tests (G-EV-1, G-EV-2). No model runs here — every check is a lookup, a time
// comparison, or a substring/arithmetic comparison.
package fuse

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"brain/internal/obs"
)

// CheckResult is what EvidenceCheck returns: OK, or the first failed check named — "shown as
// UNKNOWN with the failed check named" per the brief, never a bare boolean a caller would have to
// re-derive a reason for.
type CheckResult struct {
	OK     bool
	Failed string // "" when OK; otherwise names which §4.3 point failed
}

// unknown is CheckResult's one non-OK constructor, so every failure path reads the same way.
func unknown(reason string) CheckResult { return CheckResult{OK: false, Failed: reason} }

// EvidenceCheck runs design doc §4.3 over one candidate claim, looking only at the store (no
// model, nothing the claim itself asserts is trusted without a lookup):
//  1. every cited evidence ID resolves;
//  2. the claim's own declared time window contains every cited observation's t_source (or
//     t_receipt when t_source is nil);
//  3. every grid, callsign, count and number in the claim's text appears in a cited observation's
//     payload;
//  4. a claim that names a join (Join != nil) states it in its own text, and the stated numbers
//     match Join's own computed fields exactly (never generated independently of them).
func EvidenceCheck(ctx context.Context, store *obs.Store, in obs.Input) (CheckResult, error) {
	var p obs.InsightPayload
	if err := json.Unmarshal(in.Payload, &p); err != nil {
		return unknown("payload is not a valid insight"), nil
	}

	cited := make([]obs.Observation, 0, len(p.CitedEvidenceIDs))
	for _, id := range p.CitedEvidenceIDs {
		obsForID, err := store.ByEvidenceID(ctx, id)
		if err != nil {
			return CheckResult{}, fmt.Errorf("fuse: resolving %q: %w", id, err)
		}
		if len(obsForID) == 0 {
			return unknown(fmt.Sprintf("cited evidence ID %q does not resolve (§4.3 point 1)", id)), nil
		}
		cited = append(cited, obsForID...)
	}
	if len(cited) == 0 {
		return unknown("cites no evidence (§4.3 point 1)"), nil
	}

	if res := checkTimeWindow(p, cited); !res.OK {
		return res, nil
	}
	// checkNamedTokens polices STRUCTURED facts a deterministically-constructed claim (fused_contact,
	// a rule firing) states as if established, every token of which this package itself copied
	// verbatim from a cited observation's own payload. A VLM keyframe description is free prose,
	// already classed `inferred` and attributed — the brief's own gate (G-FUS-4) asks that it be
	// attributed and cite its keyframe, not that every number it mentions be pre-recorded in a
	// detection payload with no count field at all. Scoped out here, deliberately, rather than
	// silently never failing it (checkTimeWindow and checkJoin still apply to every kind).
	if p.Kind != obs.InsightKeyframeDescription {
		if res := checkNamedTokens(p, cited); !res.OK {
			return res, nil
		}
	}
	// Short numeric counts (1-2 digit numerals, and number words via checkNamedTokens' own
	// countWordRe) are policed ONLY for the two model-drafted kinds. fuse's own computed insights
	// (fused_contact's "corroborated by 2 video track(s)", net_silent/feed_stale's rendered
	// duration) legitimately state a small number THIS PACKAGE computed, that has no reason to
	// appear verbatim in any cited observation's payload — checkJoin already polices fused_contact's
	// distance/gap numbers the same way, by computed-value comparison rather than lexical lookup.
	// A free-drafted ask/report claim has no such excuse: every digit it states is either grounded
	// in a cited observation or invented, so it alone gets the stricter scan (phase-6 round-2
	// REVIEW.md Finding 5 / mutant R1).
	if p.Kind == obs.InsightAskClaim || p.Kind == obs.InsightReportClaim {
		if res := checkShortCounts(p, cited); !res.OK {
			return res, nil
		}
	}
	if res := checkJoin(p); !res.OK {
		return res, nil
	}
	return CheckResult{OK: true}, nil
}

// checkTimeWindow is §4.3 point 2: the claim's declared [TWindowStart, TWindowEnd] must contain
// every cited observation's t_source, or t_receipt when t_source is nil.
func checkTimeWindow(p obs.InsightPayload, cited []obs.Observation) CheckResult {
	for _, o := range cited {
		t := o.TReceipt
		if o.TSource != nil {
			t = *o.TSource
		}
		if t.Before(p.TWindowStart) || t.After(p.TWindowEnd) {
			return unknown(fmt.Sprintf("cited observation %s at %s falls outside the claim's own time window [%s, %s] (§4.3 point 2)",
				o.EvidenceID, t, p.TWindowStart, p.TWindowEnd))
		}
	}
	return CheckResult{OK: true}
}

// joinClauseRe matches the exact inline shape fused.go's joinClause renders: "<dist>m, <gap>s
// apart" — used both to verify a cross-lane claim actually names its join (§4.3 point 4) and to
// strip that substring out before §4.3 point 3's stray-number scan, so the computed join figures
// (which are not expected to appear anywhere in the cited evidence — that is the whole point of a
// JOIN, not a restated fact) are never mistaken for an uncited number.
var joinClauseRe = regexp.MustCompile(`(-?\d+(?:\.\d+)?)m, (-?\d+(?:\.\d+)?)s apart`)

// StripJoinClause removes the join-clause substring joinClauseRe matches — exported so
// internal/analyst's checkFreeTextLaundering strips the SAME pattern before its own numeric-token
// scan, rather than keeping a second, divergent copy of this regex.
func StripJoinClause(text string) string { return joinClauseRe.ReplaceAllString(text, "") }

// checkJoin is §4.3 point 4: a cross-lane claim (Join != nil) must name its join in its own text,
// and the named numbers must equal Join's own fields — never a number the model or a bug invented
// independently of the computed value this package actually derived.
func checkJoin(p obs.InsightPayload) CheckResult {
	if p.Join == nil {
		return CheckResult{OK: true}
	}
	m := joinClauseRe.FindStringSubmatch(p.Text)
	if m == nil {
		return unknown("claim carries a Join but its text does not name it as \"<dist>m, <gap>s apart\" (§4.3 point 4)")
	}
	distText, _ := strconv.ParseFloat(m[1], 64)
	gapText, _ := strconv.ParseFloat(m[2], 64)
	if !closeEnough(distText, p.Join.DistanceM, 0.6) || !closeEnough(gapText, p.Join.TimeGapS, 0.6) {
		return unknown(fmt.Sprintf("claim text names the join as %sm/%ss but Join computed %.2fm/%.2fs — generated, not computed (§4.3 point 4)",
			m[1], m[2], p.Join.DistanceM, p.Join.TimeGapS))
	}
	return CheckResult{OK: true}
}

func closeEnough(a, b, tol float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= tol
}

// evidencePayloadBlob concatenates every cited observation's raw payload bytes — the same
// haystack checkNamedTokens/checkShortCounts have always scanned, now tokenised numerically
// (numtoken.go) rather than matched as text fragments.
func evidencePayloadBlob(cited []obs.Observation) string {
	var b strings.Builder
	for _, o := range cited {
		b.Write(o.Payload)
		b.WriteByte('\n')
	}
	return b.String()
}

// checkNamedTokens is §4.3 point 3: every grid/count/callsign/decimal/time-shaped number the
// claim's text states (outside the join clause, which point 4 governs separately) must match a
// NUMBER a cited observation's raw payload actually states — compared numerically (numtoken.go),
// not as a text fragment (phase-6 round-4 Fix 1: text-fragment matching used to split a decimal
// like "51.00054" at its own decimal point and refuse the fractional remainder on its own).
// Short (1-2 digit) counts are skipped here — see checkShortCounts, which applies to
// model-drafted kinds only.
func checkNamedTokens(p obs.InsightPayload, cited []obs.Observation) CheckResult {
	text := joinClauseRe.ReplaceAllString(p.Text, "")
	claimTokens := ExtractNumTokens(text)

	evidenceText := evidencePayloadBlob(cited)
	evidenceTokens := ExtractNumTokens(evidenceText)
	lowerEvidence := strings.ToLower(evidenceText)

	for _, tok := range claimTokens {
		if tok.Short {
			continue
		}
		if !TokenMatchesEvidence(tok, evidenceTokens, lowerEvidence) {
			return unknown(fmt.Sprintf("claim names %q, which does not match any corresponding number in a cited observation's payload (§4.3 point 3)", tok.Text))
		}
	}
	return CheckResult{OK: true}
}

// checkShortCounts is the Finding-5 fix, called only for obs.InsightAskClaim/InsightReportClaim
// (see EvidenceCheck): every 1-2 digit numeral the claim's text states, outside the join clause,
// must numerically match a count a cited observation's raw payload actually states — the same
// rule checkNamedTokens already applies to grids/callsigns/decimals/spelled-out counts, extended
// down to short numerals for free-drafted claims only.
func checkShortCounts(p obs.InsightPayload, cited []obs.Observation) CheckResult {
	text := joinClauseRe.ReplaceAllString(p.Text, "")
	claimTokens := ExtractNumTokens(text)

	evidenceText := evidencePayloadBlob(cited)
	evidenceTokens := ExtractNumTokens(evidenceText)
	lowerEvidence := strings.ToLower(evidenceText)

	for _, tok := range claimTokens {
		if !tok.Short {
			continue
		}
		if !TokenMatchesEvidence(tok, evidenceTokens, lowerEvidence) {
			return unknown(fmt.Sprintf("claim names %q, which does not match any corresponding number in a cited observation's payload (§4.3 point 3, short count)", tok.Text))
		}
	}
	return CheckResult{OK: true}
}
