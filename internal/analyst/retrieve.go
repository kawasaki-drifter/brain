package analyst

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"brain/internal/obs"
)

// RetrievalBound is the context window retrieve.go promises never to exceed — recorded here,
// not buried in a magic number, so BUILD-REPORT.md can cite the exact figure it measured against
// (brief item 2: "bound the context; record the bound").
type RetrievalBound struct {
	MaxObservations int // hard cap on how many observations/insights are selected
	MaxChars        int // hard cap on the rendered context block's length
}

// DefaultRetrievalBound is this phase's own figure: generous enough to cover the Bridge and
// AU-AIR demo scenarios' whole store in one call (both are a few dozen observations), small
// enough that a long-running op's full store is never handed to the model unbounded. Recorded
// and measured in ops/phase-6/BUILD-REPORT.md "retrieval bound".
func DefaultRetrievalBound() RetrievalBound {
	return RetrievalBound{MaxObservations: 300, MaxChars: 16000}
}

// Retrieved is Retrieve's result: the selected observations (oldest first, the chronological
// order a report or a "what happened" answer reads naturally in), what — if anything — the
// extraction matched in the question, and whether the bound actually cut anything.
type Retrieved struct {
	Observations []obs.Observation
	MatchedTerms []string // callsigns/grids/counts/words found IN THE QUESTION that narrowed selection; empty means "no terms matched — selection fell back to recency alone"
	Truncated    bool     // true when more observations matched than MaxObservations allowed
	ContextBlock string   // the rendered text handed to the model's user turn (draft.go)
}

// callsignLikeRe/gridRe mirror internal/fuse's own regexes (evidencecheck.go) — re-derived here
// rather than imported, the same posture internal/fuse.countWordRe itself takes against
// internal/voice: this package's job (what does the QUESTION ask about) is a different question
// from fuse's (does the CLAIM's text match its evidence), and a shared home for two different
// jobs is the "a shared home can red the very census that defines the class" lesson documented
// throughout services/inference.
var (
	callsignLikeRe = regexp.MustCompile(`\b[A-Z][A-Za-z]* \d+\b`)
	gridRe         = regexp.MustCompile(`\b\d{3,}\b`)
	sinceRe        = regexp.MustCompile(`(?i)\bsince\s+(\d{4}-\d{2}-\d{2}T[0-9:.]+Z?)`)
)

// Retrieve selects observations and insights deterministically — by time window, place
// (callsign-area overlap is not computed here; area names are matched as plain words), callsign
// and entity (grid/count) — bounded by bound. It is a pure lookup and string match: no model
// plans or narrows this selection, which is the honest answer to the brief's own parenthetical
// ("record what, if anything, the model plans") — nothing. The model sees only what this
// function already decided to show it.
func Retrieve(ctx context.Context, store *obs.Store, question string, roster []string, areas []string, bound RetrievalBound, now time.Time) (Retrieved, error) {
	all, err := store.All(ctx)
	if err != nil {
		return Retrieved{}, fmt.Errorf("analyst: retrieve: %w", err)
	}

	var terms []string
	terms = append(terms, callsignLikeRe.FindAllString(question, -1)...)
	terms = append(terms, gridRe.FindAllString(question, -1)...)
	lowerQ := strings.ToLower(question)
	for _, cs := range roster {
		if cs != "" && strings.Contains(lowerQ, strings.ToLower(cs)) {
			terms = append(terms, cs)
		}
	}
	for _, a := range areas {
		if a != "" && strings.Contains(lowerQ, strings.ToLower(a)) {
			terms = append(terms, a)
		}
	}

	var since *time.Time
	if m := sinceRe.FindStringSubmatch(question); m != nil {
		if t, err := time.Parse(time.RFC3339, strings.TrimSuffix(m[1], "Z")+"Z"); err == nil {
			since = &t
		}
	}

	selected := all
	if since != nil {
		selected = filterSince(selected, *since)
	}
	if len(terms) > 0 {
		filtered := filterByTerms(selected, terms)
		// A term match that selects nothing (e.g. a callsign the store has no record of at all)
		// is still reported honestly as "matched but empty" rather than silently falling back to
		// the whole store, which would hide a real "we have nothing on that" from the analyst.
		selected = filtered
	}

	sort.Slice(selected, func(i, j int) bool { return obsTime(selected[i]).Before(obsTime(selected[j])) })

	truncated := false
	if len(selected) > bound.MaxObservations {
		// Keep the MOST RECENT MaxObservations — the newest facts are the ones a live-op question
		// is almost always about — rather than the oldest, then re-sort to chronological order.
		selected = selected[len(selected)-bound.MaxObservations:]
		truncated = true
	}

	block, charTruncated := renderContext(selected, bound.MaxChars)
	return Retrieved{
		Observations: selected,
		MatchedTerms: dedupe(terms),
		Truncated:    truncated || charTruncated,
		ContextBlock: block,
	}, nil
}

func obsTime(o obs.Observation) time.Time {
	if o.TSource != nil {
		return *o.TSource
	}
	return o.TReceipt
}

func filterSince(in []obs.Observation, since time.Time) []obs.Observation {
	var out []obs.Observation
	for _, o := range in {
		if !obsTime(o).Before(since) {
			out = append(out, o)
		}
	}
	return out
}

func filterByTerms(in []obs.Observation, terms []string) []obs.Observation {
	lowerTerms := make([]string, len(terms))
	for i, t := range terms {
		lowerTerms[i] = strings.ToLower(t)
	}
	var out []obs.Observation
	for _, o := range in {
		haystack := strings.ToLower(string(o.Payload))
		for _, t := range lowerTerms {
			if strings.Contains(haystack, t) {
				out = append(out, o)
				break
			}
		}
	}
	return out
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// renderContext renders each observation as one terse, evidence-ID-first line so the model can
// copy an id verbatim and so a human reading a BUILD-REPORT.md transcript can see exactly what
// the model was shown. Truncated reports whether MaxChars cut the block short — rendering stops
// at a line boundary, never mid-line, so a cut line is never mistaken for a real (truncated)
// evidence ID.
func renderContext(obsList []obs.Observation, maxChars int) (block string, truncated bool) {
	var b strings.Builder
	for _, o := range obsList {
		line := renderLine(o)
		if b.Len()+len(line)+1 > maxChars {
			return b.String(), true
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String(), false
}

func renderLine(o obs.Observation) string {
	t := o.TReceipt
	if o.TSource != nil {
		t = *o.TSource
	}
	ts := t.UTC().Format(time.RFC3339)
	switch o.Lane {
	case obs.LaneCoT:
		var p obs.CoTPayload
		json.Unmarshal(o.Payload, &p)
		pos := ""
		if o.Position != nil {
			pos = fmt.Sprintf(" pos=(%.5f,%.5f)", o.Position.Lat, o.Position.Lon)
		}
		return fmt.Sprintf("[%s] cot t=%s uid=%q callsign=%q type=%q%s remarks=%q", o.EvidenceID, ts, p.UID, p.Callsign, p.Type, pos, p.Remarks)
	case obs.LaneTranscript:
		var p obs.TranscriptPayload
		json.Unmarshal(o.Payload, &p)
		return fmt.Sprintf("[%s] transcript t=%s text=%q", o.EvidenceID, ts, p.Text)
	case obs.LaneVoice:
		var p obs.VoicePayload
		json.Unmarshal(o.Payload, &p)
		return fmt.Sprintf("[%s] voice t=%s net=%q speaker=%q", o.EvidenceID, ts, p.Net, p.Speaker.MumbleUser)
	case obs.LaneDetection:
		var p obs.DetectionPayload
		json.Unmarshal(o.Payload, &p)
		geo := ""
		if p.Geo != nil {
			geo = fmt.Sprintf(" geo=(%.5f,%.5f,err=%.1fm)", p.Geo.Lat, p.Geo.Lon, p.Geo.ErrM)
		}
		return fmt.Sprintf("[%s] detection t=%s stream=%q track=%q label=%q conf=%.2f%s", o.EvidenceID, ts, p.StreamID, p.TrackID, p.Label, p.Confidence, geo)
	case obs.LaneKLV:
		var p obs.KLVPayload
		json.Unmarshal(o.Payload, &p)
		return fmt.Sprintf("[%s] klv t=%s stream=%q", o.EvidenceID, ts, p.StreamID)
	case obs.LaneInsight:
		var p obs.InsightPayload
		json.Unmarshal(o.Payload, &p)
		join := ""
		if p.Join != nil {
			join = fmt.Sprintf(" join=%.0fm/%.0fs", p.Join.DistanceM, p.Join.TimeGapS)
		}
		return fmt.Sprintf("[%s] insight(%s/%s) t=%s text=%q cites=%v%s", o.EvidenceID, p.Kind, p.Class, ts, p.Text, p.CitedEvidenceIDs, join)
	default:
		return fmt.Sprintf("[%s] %s t=%s payload=%s", o.EvidenceID, o.Lane, ts, string(o.Payload))
	}
}
