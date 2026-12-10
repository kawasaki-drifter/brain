package fuse

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"time"

	"brain/internal/obs"
)

// casevacTypes is the closed set of CoT types this package treats as a CASEVAC/MEDEVAC report —
// MIL-STD-2525/CoT's own "emergency" branch under the "b-r" (reports) root, matched by prefix so
// a more specific sub-type still fires.
var casevacTypes = []string{"b-r-f-h-c"}

// Rules runs every deterministic, config-driven rule over the whole store and returns the firings
// not already recorded (the caller's existing-evidence-ID set decides that; see engine.go). Each
// rule's own evidence ID is anchored to the EVENT it fires on (the triggering observation's own
// t_source), not wall-clock "now" — so re-running Rules over the same store always re-derives the
// identical ID for the identical firing (idempotent), rather than minting a new "receipt" every
// scan tick.
func Rules(ctx context.Context, store *obs.Store, cfg Config, now time.Time) ([]obs.Input, error) {
	all, err := store.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("fuse: loading observations: %w", err)
	}
	return rulesFromObservations(all, cfg, now)
}

func rulesFromObservations(all []obs.Observation, cfg Config, now time.Time) ([]obs.Input, error) {
	var out []obs.Input
	out = append(out, newContactRule(all)...)
	out = append(out, areaEntryRule(all, cfg.Areas)...)
	out = append(out, casevacRule(all)...)
	out = append(out, netSilentRule(all, cfg, now)...)
	out = append(out, feedStaleRule(all, cfg, now)...)
	return out, nil
}

func mintRuleInsight(ruleID string, kind obs.InsightKind, text string, cited []string, tSource time.Time) (obs.Input, error) {
	payload := obs.InsightPayload{
		Kind: kind, Class: obs.ClassComputed, Text: text,
		CitedEvidenceIDs: dedupeStrings(cited), TWindowStart: tSource, TWindowEnd: tSource,
		RuleID: ruleID,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return obs.Input{}, err
	}
	return obs.Input{
		Lane: obs.LaneInsight, Door: obs.DoorFuse,
		TSource:    &tSource,
		EvidenceID: obs.EvidenceIDForRule(ruleID, tSource),
		Payload:    raw,
		Producer:   obs.Producer{Kind: "rule", RuleID: ruleID},
	}, nil
}

func newContactRule(all []obs.Observation) []obs.Input {
	tracks := collectTracks(all)
	names := make([]string, 0, len(tracks))
	for k := range tracks {
		names = append(names, k)
	}
	sort.Strings(names)

	var out []obs.Input
	for _, key := range names {
		t := tracks[key]
		_, tSrc, ok := t.representative()
		if !ok {
			continue
		}
		ruleID := fmt.Sprintf("new-contact/%s", t.TrackEvID)
		text := fmt.Sprintf("New contact: track %s on stream %s (%s).", t.TrackID, t.StreamID, t.Label)
		in, err := mintRuleInsight(ruleID, obs.InsightNewContact, text, []string{t.TrackEvID}, tSrc)
		if err != nil {
			continue
		}
		out = append(out, in)
	}
	return out
}

func areaEntryRule(all []obs.Observation, areas []Area) []obs.Input {
	if len(areas) == 0 {
		return nil
	}
	tracks := collectTracks(all)
	names := make([]string, 0, len(tracks))
	for k := range tracks {
		names = append(names, k)
	}
	sort.Strings(names)

	var out []obs.Input
	for _, key := range names {
		t := tracks[key]
		for _, d := range t.Dets {
			if d.Geo == nil || d.TSource == nil {
				continue
			}
			for _, a := range areas {
				if distanceM(d.Geo.Lat, d.Geo.Lon, a.CenterLat, a.CenterLon) > a.RadiusM {
					continue
				}
				ruleID := fmt.Sprintf("area-entry/%s/%s", a.Name, t.TrackEvID)
				text := fmt.Sprintf("Track %s on stream %s entered area %s.", t.TrackID, t.StreamID, a.Name)
				in, err := mintRuleInsight(ruleID, obs.InsightAreaEntry, text, []string{t.TrackEvID}, *d.TSource)
				if err == nil {
					out = append(out, in)
				}
				break // one firing per track per area; a track loitering inside fires once, not per frame
			}
		}
	}
	return out
}

func casevacRule(all []obs.Observation) []obs.Input {
	var out []obs.Input
	for _, o := range all {
		if o.Lane != obs.LaneCoT || o.TSource == nil {
			continue
		}
		var p obs.CoTPayload
		if json.Unmarshal(o.Payload, &p) != nil {
			continue
		}
		if !slices.Contains(casevacTypes, p.Type) {
			continue
		}
		ruleID := fmt.Sprintf("casevac/%s", o.EvidenceID)
		text := fmt.Sprintf("CASEVAC reported: %s (%s).", nonEmpty(p.Callsign, p.UID), p.Type)
		in, err := mintRuleInsight(ruleID, obs.InsightCASEVAC, text, []string{o.EvidenceID}, *o.TSource)
		if err == nil {
			out = append(out, in)
		}
	}
	return out
}

// netSilentRule fires once a voice net has gone cfg.NetSilentMinutes with no voice observation —
// anchored at the LAST call's own time plus the threshold (not at "now"), so repeated scans past
// that instant keep deriving the identical evidence ID rather than re-firing on every tick
// (G-FUS-5: "fires on its scripted event and not otherwise").
func netSilentRule(all []obs.Observation, cfg Config, now time.Time) []obs.Input {
	if cfg.NetSilentMinutes <= 0 {
		return nil
	}
	lastByNet := map[string]obs.Observation{}
	for _, o := range all {
		if o.Lane != obs.LaneVoice || o.TSource == nil {
			continue
		}
		var p obs.VoicePayload
		if json.Unmarshal(o.Payload, &p) != nil || p.Net == "" {
			continue
		}
		if cur, ok := lastByNet[p.Net]; !ok || o.TSource.After(*cur.TSource) {
			lastByNet[p.Net] = o
		}
	}
	nets := make([]string, 0, len(lastByNet))
	for net := range lastByNet {
		nets = append(nets, net)
	}
	sort.Strings(nets)

	threshold := time.Duration(cfg.NetSilentMinutes * float64(time.Minute))
	var out []obs.Input
	for _, net := range nets {
		last := lastByNet[net]
		anchor := last.TSource.Add(threshold)
		if now.Before(anchor) {
			continue
		}
		ruleID := fmt.Sprintf("net-silent/%s/%s", net, last.EvidenceID)
		text := fmt.Sprintf("Net %s has been silent for %.0f minutes.", net, cfg.NetSilentMinutes)
		in, err := mintRuleInsight(ruleID, obs.InsightNetSilent, text, []string{last.EvidenceID}, anchor)
		if err == nil {
			out = append(out, in)
		}
	}
	return out
}

// feedStaleRule fires once a video stream has gone cfg.FeedStaleSeconds with no klv or detection
// observation — same "anchored at the last-activity instant plus the threshold" idempotency
// shape as netSilentRule.
func feedStaleRule(all []obs.Observation, cfg Config, now time.Time) []obs.Input {
	if cfg.FeedStaleSeconds <= 0 {
		return nil
	}
	lastByStream := map[string]obs.Observation{}
	note := func(streamID string, o obs.Observation) {
		if streamID == "" || o.TSource == nil {
			return
		}
		if cur, ok := lastByStream[streamID]; !ok || o.TSource.After(*cur.TSource) {
			lastByStream[streamID] = o
		}
	}
	for _, o := range all {
		switch o.Lane {
		case obs.LaneKLV:
			var p obs.KLVPayload
			if json.Unmarshal(o.Payload, &p) == nil {
				note(p.StreamID, o)
			}
		case obs.LaneDetection:
			var p obs.DetectionPayload
			if json.Unmarshal(o.Payload, &p) == nil {
				note(p.StreamID, o)
			}
		}
	}
	streams := make([]string, 0, len(lastByStream))
	for s := range lastByStream {
		streams = append(streams, s)
	}
	sort.Strings(streams)

	threshold := time.Duration(cfg.FeedStaleSeconds * float64(time.Second))
	var out []obs.Input
	for _, streamID := range streams {
		last := lastByStream[streamID]
		anchor := last.TSource.Add(threshold)
		if now.Before(anchor) {
			continue
		}
		ruleID := fmt.Sprintf("feed-stale/%s/%s", streamID, last.EvidenceID)
		text := fmt.Sprintf("Feed %s has been stale for %.0f seconds.", streamID, cfg.FeedStaleSeconds)
		in, err := mintRuleInsight(ruleID, obs.InsightFeedStale, text, []string{last.EvidenceID}, anchor)
		if err == nil {
			out = append(out, in)
		}
	}
	return out
}
