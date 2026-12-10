package fuse

import (
	"encoding/json"
	"math"
	"sort"
	"time"

	"brain/internal/obs"
)

// absSeconds is the unsigned gap between two times, in seconds — every join/rule threshold in
// this package compares against this, never a signed duration.
func absSeconds(d time.Duration) float64 {
	s := d.Seconds()
	if s < 0 {
		return -s
	}
	return s
}

// detPoint is one detection's time+geo, the pieces a track's representative() needs; everything
// else on obs.DetectionPayload (label, confidence, box) is irrelevant to fusion.
type detPoint struct {
	TSource *time.Time
	Geo     *obs.GeoPoint
}

// trackInfo is one video track's detections, collected across the whole store.
type trackInfo struct {
	StreamID, TrackID, TrackEvID, Label string
	Dets                                []detPoint
}

// representative returns a track's first time-anchored, geo-registered detection — the earliest
// point this track can be joined by, not an average (which would invent a position no single
// detection actually reported).
func (t *trackInfo) representative() (geo obs.GeoPoint, tSource time.Time, ok bool) {
	for _, d := range t.Dets {
		if d.Geo != nil && d.TSource != nil {
			return *d.Geo, *d.TSource, true
		}
	}
	return obs.GeoPoint{}, time.Time{}, false
}

func collectTracks(all []obs.Observation) map[string]*trackInfo {
	out := map[string]*trackInfo{}
	for _, o := range all {
		if o.Lane != obs.LaneDetection {
			continue
		}
		var p obs.DetectionPayload
		if json.Unmarshal(o.Payload, &p) != nil || p.TrackEvID == "" {
			continue
		}
		key := p.StreamID + "/" + p.TrackID
		t := out[key]
		if t == nil {
			t = &trackInfo{StreamID: p.StreamID, TrackID: p.TrackID, TrackEvID: p.TrackEvID, Label: p.Label}
			out[key] = t
		}
		t.Dets = append(t.Dets, detPoint{TSource: o.TSource, Geo: p.Geo})
	}
	return out
}

// transcriptEntry is one transcript observation plus the voice observation it cites (for the
// speaker's Mumble user, net/channel and call start time) — joined here once so fused.go never
// has to re-resolve VoiceObs itself.
type transcriptEntry struct {
	EvID    string
	TSource time.Time
	Payload obs.TranscriptPayload
	Voice   obs.VoicePayload
}

func collectTranscripts(all []obs.Observation) []transcriptEntry {
	voiceByID := map[string]obs.VoicePayload{}
	for _, o := range all {
		if o.Lane != obs.LaneVoice {
			continue
		}
		var p obs.VoicePayload
		if json.Unmarshal(o.Payload, &p) == nil {
			voiceByID[o.EvidenceID] = p
		}
	}
	var out []transcriptEntry
	for _, o := range all {
		if o.Lane != obs.LaneTranscript || o.TSource == nil {
			continue
		}
		var p obs.TranscriptPayload
		if json.Unmarshal(o.Payload, &p) != nil {
			continue
		}
		vp, ok := voiceByID[p.VoiceObs]
		if !ok {
			continue // a transcript whose own voice observation does not resolve cites nothing usable
		}
		out = append(out, transcriptEntry{EvID: o.EvidenceID, TSource: *o.TSource, Payload: p, Voice: vp})
	}
	return out
}

// cotPoint is one CoT position report for one UID, with the fields fusion needs: when, where,
// and the evidence ID it must cite.
type cotPoint struct {
	EvID     string
	TSource  time.Time
	Position obs.Position
	Callsign string
}

func collectCoTByUID(all []obs.Observation) map[string][]cotPoint {
	out := map[string][]cotPoint{}
	for _, o := range all {
		if o.Lane != obs.LaneCoT || o.Position == nil || o.TSource == nil {
			continue
		}
		var p obs.CoTPayload
		if json.Unmarshal(o.Payload, &p) != nil || p.UID == "" {
			continue
		}
		out[p.UID] = append(out[p.UID], cotPoint{EvID: o.EvidenceID, TSource: *o.TSource, Position: *o.Position, Callsign: p.Callsign})
	}
	for uid := range out {
		pts := out[uid]
		sort.Slice(pts, func(i, j int) bool { return pts[i].TSource.Before(pts[j].TSource) })
	}
	return out
}

// nearestCoT returns the position report in points closest in time to t — "the relevant CoT" the
// brief names, resolved by nearest time rather than "most recent", so a report a few seconds AFTER
// a call still anchors it correctly.
func nearestCoT(points []cotPoint, t time.Time) (cotPoint, bool) {
	var best cotPoint
	bestDiff := math.MaxFloat64
	found := false
	for _, p := range points {
		diff := absSeconds(p.TSource.Sub(t))
		if diff < bestDiff {
			bestDiff, best, found = diff, p, true
		}
	}
	return best, found
}
