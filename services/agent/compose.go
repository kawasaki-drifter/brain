package agent

import (
	"regexp"
	"strconv"
	"strings"
)

// COMPOSE — L3.8 X10 MECHANISM (docs/design/L3.8-explainer.md, "X10 MECHANISM", `24L38-P2`). After
// grounding has settled the claims, ONE further call to the loadout's generator turns the measured
// claims into connected prose; every composed sentence is put to the SAME per-citation veto
// (backing.backs) before it is allowed to replace the claims it names. This file is the PROMPT
// CONSTRUCTION and REPLY PARSING either side of that call; the call itself (ctx, the bound model) stays
// in cmd/scd/verbs.go, which is the only place both live (explain.go deliberately holds neither —
// gates/L3.8/CONTRACT.md §0 never asks this package to construct a model or a context).

// ComposeStatement is one measured claim offered to the composer: numbered and carrying the citations
// of the candidate it came from. Numbers are 1-based and assigned by buildComposeStatements, grouped by
// the passage a claim cites (docs/design/L3.8-composer-prompt.md's own call shape) — never by map
// iteration, so the same measured set always numbers the same way (X6/X10e).
type ComposeStatement struct {
	Number    int
	Text      string
	Citations []string
}

// ComposeFunc performs the one further generator call (X10 MECHANISM item 1) and returns its raw reply
// text, or an error. The caller (verbs.go) owns ctx and the bound agent.Model; this package stays free
// of both, so no gate has to construct either to exercise AssembleExplanation (CONTRACT.md §0). A nil
// ComposeFunc disables composition entirely (every measured candidate renders one span each, X1-X9's
// pre-X10 form) — AssembleExplanation never calls through a nil composer.
type ComposeFunc func(question string, statements []ComposeStatement) (reply string, err error)

// composeMinStatements is the floor below which composition is never attempted: merging needs at least
// two statements, and every X1-X9 gate's own fixture question (gates/L3.8/CONTRACT.md's
// l38GenericQuestion, and X8's "unbacked" question) grounds exactly ONE measured claim — so this floor
// is what keeps every already-ACCEPTED gate (348e2b2f1) untouched by a compose call it never needed.
const composeMinStatements = 2

// BuildComposeMessages renders the compose call's transcript: a system turn (the composer's own
// instructions, docs/design/L3.8-composer-prompt.md) and a user turn carrying the seam
// `cmd/scd/verbs_gate.go`'s scripted canary recognises ("Question the reader asked: ", CONTRACT.md §2a)
// followed by the measured statements ONLY — never a retrieved passage, never a non-measured claim
// (X10j). Statements are grouped under "Source A:", "Source B:" … by first citation, in the order
// buildComposeStatements already numbered them; the grouping header is for the generator's own
// readability (docs/design/L3.8-composer-prompt.md's call shape) and is not re-parsed by this package —
// only the numbered lines are read back out of a reply.
func BuildComposeMessages(systemPrompt, question string, statements []ComposeStatement) []Message {
	var b strings.Builder
	b.WriteString("Question the reader asked: ")
	b.WriteString(question)
	b.WriteString("\n\nStatements:\n")
	group := -1
	lastKey := "\x00" // never equal to a real (possibly empty) citation id on the first iteration
	for _, s := range statements {
		key := ""
		if len(s.Citations) > 0 {
			key = s.Citations[0]
		}
		if key != lastKey {
			group++
			b.WriteString("Source " + string(rune('A'+group)) + ":\n")
			lastKey = key
		}
		b.WriteString(strconv.Itoa(s.Number))
		b.WriteString(". ")
		b.WriteString(s.Text)
		b.WriteString("\n")
	}
	return []Message{
		{Role: System, Content: systemPrompt},
		{Role: User, Content: b.String()},
	}
}

// composedLine is one tagged sentence a composer reply names, before its numbers are resolved against
// the statements actually offered (resolveComposedLine) — docs/design/L3.8-composer-prompt.md "Reading
// the reply".
type composedLine struct {
	Numbers []int
	Text    string
}

// composeTagLineRE matches one tagged reply line: a bracketed, comma-separated number list, then text.
// A line with no `[...]` tag at all never matches and is silently discarded (the reading grammar's own
// rule) — never treated as a parse failure of the WHOLE reply, only of that one line.
var composeTagLineRE = regexp.MustCompile(`^\[([0-9,\s]+)\]\s*(.*)$`)

// parseComposerReply splits a composer reply into its body and summary sentences
// (docs/design/L3.8-composer-prompt.md "Reading the reply"). ok reports whether the reply had the
// expected STRUCTURE at all (a line reading exactly `SUMMARY`) — the scripted canary's one failure
// reply (CONTRACT.md §2a, `COMPOSER_PROBE_FAILURE`) has no such line, by design, so this is the single
// check that turns a composer failure (garbage, a refusal, no reply) into X10(i)'s fallback rather than
// a reply this function has to separately recognise as garbage.
func parseComposerReply(reply string) (body, summary []composedLine, hasSummary, ok bool) {
	section := &body
	for _, raw := range strings.Split(reply, "\n") {
		line := strings.TrimSpace(raw)
		if line == "SUMMARY" {
			ok = true
			hasSummary = true
			section = &summary
			continue
		}
		if line == "" {
			continue
		}
		m := composeTagLineRE.FindStringSubmatch(line)
		if m == nil {
			continue // no tag: discarded (the reading grammar's own rule), not a failure of the reply
		}
		text := strings.TrimSpace(m[2])
		if text == "" {
			continue
		}
		var nums []int
		valid := true
		for _, tok := range strings.Split(m[1], ",") {
			n, err := strconv.Atoi(strings.TrimSpace(tok))
			if err != nil {
				valid = false
				break
			}
			nums = append(nums, n)
		}
		if !valid || len(nums) == 0 {
			continue
		}
		*section = append(*section, composedLine{Numbers: nums, Text: text})
	}
	// D-134 (`24L38-P12`, X9(k) control): a reply with tagged body lines but NO SUMMARY header is still a
	// parseable reply — composition proceeds and D-66's fallback owns the summary. Only a reply with neither
	// a SUMMARY header nor any tagged line is unparseable (X10(i)).
	return body, summary, hasSummary, ok || len(body) > 0
}

// resolveComposedLine resolves a parsed line's tag numbers against the statements actually offered
// (numberToIdx, keyed into `base`, the pre-composition candidate slice). ok is false — the whole line
// discarded, X10(h) — if ANY tagged number names no statement at all (an unknown tag is never partially
// honoured). On success, cites is the deduplicated, sorted union of the named candidates' own citations
// (X10 MECHANISM item 2's "candidate citations are the union of the citations of the claims its tag
// names").
func resolveComposedLine(line composedLine, numberToIdx map[int]int, base []candidateSpan) (idxs []int, cites []string, ok bool) {
	for _, n := range line.Numbers {
		idx, found := numberToIdx[n]
		if !found {
			return nil, nil, false
		}
		idxs = append(idxs, idx)
	}
	var all []string
	for _, idx := range idxs {
		all = append(all, base[idx].citations...)
	}
	return idxs, uniqueSorted(all), true
}

// composedSentenceVerified is X10 MECHANISM item 2's per-sentence veto: a composed sentence is shown
// only if its OWN text — not any constituent's original text — is backed by EVERY passage it cites
// (backing.backsComposed, the one entailment veto this package already shares with keptCitations,
// widened per-citation for a composed sentence — `24L38-P6`). A sentence drawing on two distinct
// passages therefore survives only if EACH alone already states the full composed sentence (across
// whichever of ITS OWN sentences backed the constituents the composer actually merged), which an
// honest cross-passage merge essentially never does — "prose composes freely within a passage and
// conservatively across passages" (X10 MECHANISM item 2) — while a merge genuinely confined to one
// passage's own several sentences now survives, which it did not before `24L38-P6`.
//
// constituents is the composed line's own constituent claims (the measured claims the composer's tag
// numbers resolved to) — backsComposed uses it to narrow each citation's premise to the specific
// sentences that back them, in document order, rather than the citation's whole, undifferentiated text.
func composedSentenceVerified(cites []string, constituents []string, text string, b backing) bool {
	if len(cites) == 0 {
		return false
	}
	for _, id := range cites {
		if backed, _, _ := b.backsComposed(id, constituents, text); !backed {
			return false
		}
	}
	return true
}

// constituentTexts returns base[idx].text for each idx, in idxs' own order — the composed line's own
// constituent claim texts, as composedSentenceVerified/backsComposed need them (`24L38-P6`).
func constituentTexts(idxs []int, base []candidateSpan) []string {
	texts := make([]string, len(idxs))
	for i, idx := range idxs {
		texts[i] = base[idx].text
	}
	return texts
}

// uniqueSorted returns the deduplicated, sorted union of ids — X6/X10(e) forbid a map-iteration-order
// leak into a rendered span's Citations, the same reason synthesizeGlueCandidate sorts its own ids.
func uniqueSorted(ids []string) []string {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sortStrings(out)
	return out
}

// buildComposeStatements numbers the measured candidates at `measuredIdx` (indices into `candidates`)
// for the compose call, grouped by first citation — the SAME grouping BuildComposeMessages renders
// under "Source A:"/"Source B:" headers, so a claim's assigned number is stable between the prompt sent
// and the numberToIdx map used to resolve the reply. Order is deterministic: groups in order of first
// appearance among `measuredIdx` (which is itself in original proposed-claim order), and within a group,
// original order — never map iteration (X6/X10e).
func buildComposeStatements(candidates []candidateSpan, measuredIdx []int) ([]ComposeStatement, map[int]int) {
	type group struct {
		key  string
		idxs []int
	}
	var groups []group
	groupOf := make(map[string]int, len(measuredIdx))
	for _, idx := range measuredIdx {
		key := ""
		if cites := candidates[idx].citations; len(cites) > 0 {
			key = cites[0]
		}
		gi, ok := groupOf[key]
		if !ok {
			gi = len(groups)
			groupOf[key] = gi
			groups = append(groups, group{key: key})
		}
		groups[gi].idxs = append(groups[gi].idxs, idx)
	}

	statements := make([]ComposeStatement, 0, len(measuredIdx))
	numberToIdx := make(map[int]int, len(measuredIdx))
	n := 0
	for _, g := range groups {
		for _, idx := range g.idxs {
			n++
			statements = append(statements, ComposeStatement{
				Number:    n,
				Text:      candidates[idx].text,
				Citations: append([]string{}, candidates[idx].citations...),
			})
			numberToIdx[n] = idx
		}
	}
	return statements, numberToIdx
}

// compose is X10(f)-(j): it attempts ONE composer call over the measured candidates in `base` and
// returns the final body candidates (composed sentences first, in the composer's own order, then every
// measured claim no surviving sentence named, verbatim, then every non-measured candidate untouched —
// X10 MECHANISM item 3: "nothing grounded is lost, nothing is shown twice") plus the composed summary
// sentences (verified the same way, item 4). Falls back to `base` unchanged and a nil composedSummary —
// X10(i), the span-list fallback — whenever: composition is disabled (compose == nil), fewer than
// composeMinStatements measured candidates exist, the call itself errors, or the reply does not parse
// (CONTRACT.md §2a's one failure marker, or any other garbage).
func composeBody(base []candidateSpan, question string, compose ComposeFunc, bk backing) (final []candidateSpan, composedSummary []Span, summaryOmitted bool) {
	var measuredIdx []int
	for i, c := range base {
		if c.draftedNew && c.state == SpanMeasured {
			measuredIdx = append(measuredIdx, i)
		}
	}
	if compose == nil || len(measuredIdx) < composeMinStatements {
		return base, nil, false
	}

	statements, numberToIdx := buildComposeStatements(base, measuredIdx)
	reply, err := compose(question, statements)
	if err != nil {
		return base, nil, false // X10(i): a composer call failure is never an error — the span list, honestly
	}
	bodyLines, summaryLines, hasSummary, ok := parseComposerReply(reply)
	if !ok {
		return base, nil, false // X10(i): an unparseable reply falls back the same way
	}

	absorbed := make(map[int]bool, len(measuredIdx))
	var composedBody []candidateSpan
	for _, line := range bodyLines {
		idxs, cites, rok := resolveComposedLine(line, numberToIdx, base)
		if !rok {
			continue // X10(h): an unknown tag discards the whole line, never partially
		}
		if !composedSentenceVerified(cites, constituentTexts(idxs, base), line.Text, bk) {
			continue // X10(b)/(g): the veto refused it — the claims it named fall back, unabsorbed
		}
		for _, idx := range idxs {
			absorbed[idx] = true
		}
		composedBody = append(composedBody, candidateSpan{
			text: line.Text, state: SpanMeasured, citations: cites, draftedNew: true,
		})
	}

	final = make([]candidateSpan, 0, len(base))
	final = append(final, composedBody...)
	for i, c := range base {
		if absorbed[i] {
			continue
		}
		final = append(final, c)
	}

	for _, line := range summaryLines {
		idxs, cites, rok := resolveComposedLine(line, numberToIdx, base)
		if !rok {
			continue
		}
		if !composedSentenceVerified(cites, constituentTexts(idxs, base), line.Text, bk) {
			continue
		}
		composedSummary = append(composedSummary, Span{
			Text: line.Text, Kind: Factual, State: SpanMeasured, Citations: cites,
		})
	}

	// X9(m) (D-135, `24L38-P13`): the composer RETURNED a SUMMARY header but nothing survived the veto,
	// unknown-tag or untagged filters (or the header was bare): omit, never D-66's verbatim fallback.
	// The echo guard below also sets summaryOmitted when it empties a non-empty summary.
	if hasSummary && len(composedSummary) == 0 {
		summaryOmitted = true
	}

	// X9(g) (24SUMM-P25's second condition; widened `24L38-P6`, re-fixed per the reviewer's acceptance
	// refusal of the first widening): a SUMMARY line can parse, resolve, and pass composedSentenceVerified
	// while being nothing more than a copy, verbatim — but "copy of what" has THREE distinct shapes, and
	// a blanket `base`-vs-`final` slice swap collapses them into one and gets two of the three wrong:
	//
	//  1. byte-equal to a pre-composition candidate's own raw text (the original X9(g) shape, e.g. case
	//     3.5's canary: a SUMMARY line tagged to one claim, reading that claim's own drafted text
	//     unchanged) — always a defect, checked against `base` (`echoesSomeCandidate`, unchanged from
	//     this property's original implementation).
	//  2. a restatement of a composed BODY line the SUMMARY line itself helped produce — X9's own design
	//     ("summary restates body"); since D-134 (X9(l), `24L38-P12`) exempt ONLY below the drill's
	//     token-jaccard 0.8 bar; at or above it the drill reads summary_echo=yes, so it is dropped.
	//  3. byte-equal to a composed BODY line the SUMMARY line had NO part in (zero idx overlap) — the
	//     shape `24L38-P6` measured live (SA80/Grayburn): the composer's SUMMARY section reused a
	//     SIBLING merged sentence verbatim rather than restating its own. A defect, same severity as (1),
	//     but distinguishable from (2) only by idx overlap, never by text alone.
	//
	// `echoesForeignBodyLine` tells (2) apart from (3); `echoesSomeCandidate` against `base` alone
	// already covers (1) correctly (that is why the ORIGINAL implementation, before `24L38-P6`'s blanket
	// swap, passed case 3.5's own canary).
	//
	// X9(h) (`24L38-P8`, PROVER pass 384): suppression runs PER SPAN, not all-or-nothing. The accepted
	// X9(g) re-fix nil'd the WHOLE composedSummary only when EVERY span matched (1) or (3) — so a MIXED
	// summary (one genuine span defeating that all-or-nothing test) served every OTHER span, including a
	// shape-(3) foreign-body echo, unexamined. Each span is now classified independently: an echo span
	// (shape 1 or 3) is dropped from the result; a non-echo span (shape 2, or genuinely new synthesis) is
	// kept. Only when the filtered result is EMPTY (every span was an echo — the all-echo case X9(g)'s own
	// gate exercises, and must keep doing) does composedSummary become nil, so the caller's existing
	// fallback-floor logic (X9(e)/D-66/X9(f)) runs exactly as it does for an empty composer reply.
	if len(composedSummary) > 0 {
		bodyTexts := make([]string, len(composedBody))
		for i, c := range composedBody {
			bodyTexts[i] = c.text
		}
		kept := make([]Span, 0, len(composedSummary))
		for _, s := range composedSummary {
			if echoesSomeCandidate(s.Text, base) {
				continue // shape (1): echo, drop this span alone
			}
			if nearEchoesUnabsorbedCandidate(s.Text, base, absorbed) {
				continue // shape (1) near-echo of an unabsorbed candidate (X9(j)), drop this span alone
			}
			if echoesBodyLine(s.Text, bodyTexts) {
				continue // shape (3), or shape (2) at/above the drill's bar (X9(l)): echo, drop this span alone
			}
			kept = append(kept, s) // shape (2), or genuinely new synthesis — not an echo, keep it
		}
		if len(kept) == 0 {
			composedSummary = nil
			// X9(k) (D-134 1(a), `24L38-P12`): the composer DID return a SUMMARY and the echo guard dropped
			// every span of it. That is not "no summary": the caller must not hand it to D-66's fallback,
			// which would re-serve the body's own lines verbatim (the very echo just dropped).
			summaryOmitted = true
		} else {
			composedSummary = kept
		}
	}
	return final, composedSummary, summaryOmitted
}

// normalizeComposedText is X9(g)'s own normalisation rule (CONTRACT.md §2 "X9(g)": "trim whitespace,
// case-fold" — no stricter or looser rule than that).
func normalizeComposedText(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func echoesSomeCandidate(text string, candidates []candidateSpan) bool {
	norm := normalizeComposedText(text)
	for _, c := range candidates {
		if normalizeComposedText(c.text) == norm {
			return true
		}
	}
	return false
}

// nearEchoesUnabsorbedCandidate reports whether text is token-jaccard >= 0.8 (the drill's own bar) to a
// candidate no composed body line consumed — such a candidate is served raw as its own body line, so a
// summary span near-echoing it is an echo the drill's summary_echo flags (X9(j), `24L38-P10`). Absorbed
// candidates are excluded: a genuine summary restating a merge it helped compose must not be dropped.
func nearEchoesUnabsorbedCandidate(text string, candidates []candidateSpan, absorbed map[int]bool) bool {
	tokens := composeTokenize(text)
	for i, c := range candidates {
		if absorbed[i] {
			continue
		}
		if composeJaccardAtLeast(tokens, composeTokenize(c.text), 0.8) {
			return true
		}
	}
	return false
}

// echoesBodyLine reports whether text is a copy of some composed body line's own text (bodyTexts[i]).
// "Copy" is byte-equal after normalizeComposedText (X9(h)) OR token-jaccard >= 0.8 (X9(i), `24L38-P9`:
// the DONE-LIST acceptance bar both drill scorers compute is token-set, not byte, equivalence).
// A body line the SUMMARY span helped compose (shape 2) was
// exempt outright until D-134 (`24L38-P12`, X9(l)); the exemption now ends at the drill's own bar — at or
// above it the restatement is flagged by the drill as summary_echo, so it is dropped like shapes 1 and 3.
// Below the bar a genuine paraphrase of the span's own body line still renders.
func echoesBodyLine(text string, bodyTexts []string) bool {
	norm := normalizeComposedText(text)
	var tokens map[string]bool // computed lazily — only when a candidate body line needs the jaccard check
	for _, t := range bodyTexts {
		if normalizeComposedText(t) == norm {
			return true
		}
		if tokens == nil {
			tokens = composeTokenize(text)
		}
		if composeJaccardAtLeast(tokens, composeTokenize(t), 0.8) {
			return true
		}
	}
	return false
}

// composeTokenizeRe mirrors eval/cmd/drillrun/main.go's own tokenizer exactly (X9(i), `24L38-P9`): the
// drill's jaccardAtLeast is the acceptance bar echoesForeignBodyLine's near-echo check must match.
var composeTokenizeRe = regexp.MustCompile(`[a-z0-9,.]+`)

func composeTokenize(s string) map[string]bool {
	out := map[string]bool{}
	for _, t := range composeTokenizeRe.FindAllString(strings.ToLower(s), -1) {
		out[t] = true
	}
	return out
}

// composeJaccardAtLeast mirrors eval/cmd/drillrun/main.go's own jaccardAtLeast exactly (X9(i)).
func composeJaccardAtLeast(a, b map[string]bool, min float64) bool {
	if len(a) == 0 {
		return false
	}
	inter, union := 0, len(a)
	seen := map[string]bool{}
	for k := range a {
		seen[k] = true
		if b[k] {
			inter++
		}
	}
	for k := range b {
		if !seen[k] {
			union++
		}
	}
	if union == 0 {
		return false
	}
	return float64(inter) >= min*float64(union)
}
