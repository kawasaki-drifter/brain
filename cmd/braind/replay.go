package main

// Replay (phase-7 brief item 2): a timeline over the SAME sealed store the live surfaces read,
// never a re-run of any model. /v1/replay/timeline reports the op's time bounds (so the UI can
// size its scrubber); /v1/replay/snapshot?t=<RFC3339> reports the map/insights/transcript state
// AS OF that instant, built from the exact same buildTracks/buildVoice/buildDetections/
// buildInsights functions the live /v1/tracks, /v1/voice, /v1/detections and /v1/insights
// handlers use — the only difference is the slice of observations handed in is filtered to
// "receipt or source time <= t" first. G-REP-1 (replay shows the same insights at the same times
// as the live run) is a consequence of sharing that code, not a separately maintained promise.

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"brain/internal/obs"
)

// effectiveTime is the one notion of "when" every lane agrees on: the source-stamped time when
// the feed carried one (CoT, detections, transcripts, insights computed from them), falling back
// to receipt time only for whatever never carries a source time of its own — the SAME fallback
// handleInsights already uses, generalised here so replay's cutoff test and the live endpoints'
// own display logic can never disagree about which side of "now" an observation falls on.
func effectiveTime(o obs.Observation) time.Time {
	if o.TSource != nil {
		return *o.TSource
	}
	return o.TReceipt
}

// replayTimelineResponse is the scrubber's own bounds — empty store reports has_data=false
// rather than a zero-width [now,now] range, which would silently draw a scrubber that can never
// move.
type replayTimelineResponse struct {
	HasData bool   `json:"has_data"`
	Start   string `json:"start,omitempty"`
	End     string `json:"end,omitempty"`
	Count   int    `json:"count"`
}

func (s *server) handleReplayTimeline(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resp := replayTimelineResponse{Count: len(all)}
	for i, o := range all {
		t := effectiveTime(o)
		if i == 0 {
			resp.HasData = true
			resp.Start, resp.End = t.Format(time.RFC3339), t.Format(time.RFC3339)
			continue
		}
		if ts := t.Format(time.RFC3339); ts < resp.Start {
			resp.Start = ts
		} else if ts > resp.End {
			resp.End = ts
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// replaySnapshotResponse is the map/insights/transcript state the Op surface would have shown
// AT exactly time t, live — same field shapes as /v1/tracks, /v1/voice, /v1/detections and
// /v1/insights so the SAME app.js draw functions render it (brief item 2: "the map, insight feed
// and transcript in step").
type replaySnapshotResponse struct {
	T          string          `json:"t"`
	Tracks     []*track        `json:"tracks"`
	Voice      []voiceEntry    `json:"voice"`
	Detections []*trackSummary `json:"detections"`
	Insights   []insightEntry  `json:"insights"`
	Transcript []voiceEntry    `json:"transcript"` // same entries as Voice, ascending (oldest first)
}

func (s *server) handleReplaySnapshot(w http.ResponseWriter, r *http.Request) {
	tParam := r.URL.Query().Get("t")
	if tParam == "" {
		http.Error(w, "t (RFC3339) is required", http.StatusBadRequest)
		return
	}
	cutoff, err := time.Parse(time.RFC3339, tParam)
	if err != nil {
		http.Error(w, "t must be RFC3339", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// filtered holds only observations whose effective time has happened by t — the whole of
	// replay's "never re-runs models" property is this one filter: everything downstream
	// (buildTracks/buildVoice/buildDetections/buildInsights) is the exact live code, reading
	// what was already stored, never calling a model or the fusion engine again.
	filtered := make([]obs.Observation, 0, len(all))
	for _, o := range all {
		if !effectiveTime(o).After(cutoff) {
			filtered = append(filtered, o)
		}
	}

	voiceEntries := buildVoice(filtered, s.roster)
	transcript := make([]voiceEntry, len(voiceEntries))
	copy(transcript, voiceEntries)
	sort.Slice(transcript, func(i, j int) bool { return transcript[i].sortTime.Before(transcript[j].sortTime) })

	resp := replaySnapshotResponse{
		T: tParam, Tracks: buildTracks(filtered), Voice: voiceEntries,
		Detections: buildDetections(filtered), Insights: buildInsights(filtered), Transcript: transcript,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
