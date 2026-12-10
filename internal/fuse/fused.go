package fuse

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"brain/internal/obs"
	"brain/internal/voice"
)

// FuseContacts joins every transcript that reports at least one entity (grid, count, equipment or
// callsign — design doc §3's "transcript" lane) against the speaker's own last-known CoT position
// at call time and every video track's geo-registered position, by place and time (phase-5 brief,
// Part B item 1). roster resolves the speaker's Mumble username to the CoT UID whose position
// anchors "where the caller was"; a nil roster (voice door unconfigured) yields no fused claims,
// never a guess.
//
// now anchors nothing about WHICH facts join (that is entirely the cited observations' own
// t_source/position) — it is read only by the caller for staleness-style rules elsewhere in this
// package; FuseContacts itself needs no notion of "the current time" to decide a join.
func FuseContacts(ctx context.Context, store *obs.Store, cfg Config, roster *voice.Roster) ([]obs.Input, error) {
	if roster == nil {
		return nil, nil
	}
	all, err := store.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("fuse: loading observations: %w", err)
	}
	return fuseContactsFromObservations(all, cfg, roster)
}

// fuseContactsFromObservations is FuseContacts' pure core, split out so gate tests can drive it
// directly over a hand-built observation slice (no store round-trip needed to test join logic).
func fuseContactsFromObservations(all []obs.Observation, cfg Config, roster *voice.Roster) ([]obs.Input, error) {
	tracks := collectTracks(all)
	cotByUID := collectCoTByUID(all)
	transcripts := collectTranscripts(all)

	var out []obs.Input
	for _, tr := range transcripts {
		if len(tr.Payload.Entities) == 0 {
			continue // an ordinary radio check reports nothing to corroborate
		}
		uid := roster.CoTUIDFor(tr.Voice.Speaker.MumbleUser)
		if uid == "" {
			continue
		}
		cp, ok := nearestCoT(cotByUID[uid], tr.TSource)
		if !ok || absSeconds(cp.TSource.Sub(tr.TSource)) > cfg.MaxJoinTimeGapS {
			continue // no CoT close enough in time to trust as "where the caller was"
		}

		type joined struct {
			track *trackInfo
			distM float64
			gapS  float64
		}
		var hits []joined
		for _, t := range tracks {
			geo, tSrc, ok := t.representative()
			if !ok {
				continue
			}
			dist := distanceM(cp.Position.Lat, cp.Position.Lon, geo.Lat, geo.Lon)
			gap := absSeconds(tSrc.Sub(tr.TSource))
			if dist <= cfg.MaxJoinDistanceM && gap <= cfg.MaxJoinTimeGapS {
				hits = append(hits, joined{t, dist, gap})
			}
		}
		if len(hits) == 0 {
			continue
		}
		sort.Slice(hits, func(i, j int) bool { return hits[i].distM < hits[j].distM })
		primary := hits[0]

		cited := []string{tr.EvID, cp.EvID}
		for _, h := range hits {
			cited = append(cited, h.track.TrackEvID)
		}
		cited = dedupeStrings(cited)

		callsign := cp.Callsign
		text := fmt.Sprintf(
			"%s's contact report (%s) is corroborated by %d video track(s) near the reported position, %s.",
			nonEmpty(callsign, tr.Voice.Speaker.MumbleUser), entityText(tr.Payload), len(hits), joinClause(primary.distM, primary.gapS),
		)

		minT, maxT := tr.TSource, tr.TSource
		for _, t := range []time.Time{cp.TSource} {
			if t.Before(minT) {
				minT = t
			}
			if t.After(maxT) {
				maxT = t
			}
		}
		for _, h := range hits {
			_, tSrc, _ := h.track.representative()
			if tSrc.Before(minT) {
				minT = tSrc
			}
			if tSrc.After(maxT) {
				maxT = tSrc
			}
		}

		key := tr.EvID + "|" + cp.EvID
		payload := obs.InsightPayload{
			Kind: obs.InsightFusedContact, Class: obs.ClassComputed, Text: text,
			CitedEvidenceIDs: cited, TWindowStart: minT, TWindowEnd: maxT,
			Join: &obs.Join{DistanceM: primary.distM, TimeGapS: primary.gapS},
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		out = append(out, obs.Input{
			Lane: obs.LaneInsight, Door: obs.DoorFuse,
			TSource:    &tr.TSource,
			EvidenceID: obs.EvidenceIDForFused(key, tr.TSource),
			Payload:    raw,
			Producer:   obs.Producer{Kind: "rule", RuleID: "fused-contact"},
		})
	}
	return out, nil
}

// joinClause is the design doc §4.3 point 4 shape, rendered inline in a fused claim's own text:
// "<dist>m, <gap>s apart". EvidenceCheck recognises this exact format to verify both that the
// join is named at all and that the named numbers match Join's own, computed, fields.
func joinClause(distM, gapS float64) string {
	return fmt.Sprintf("%.0fm, %.0fs apart", distM, gapS)
}

// entityText renders a transcript's own extracted entities verbatim (never paraphrased, so every
// token in it is already a substring of the cited transcript's own payload) — e.g. "two vehicles,
// grid 425011".
func entityText(p obs.TranscriptPayload) string {
	var b strings.Builder
	for i, e := range p.Entities {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(e.Text)
	}
	return b.String()
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func dedupeStrings(in []string) []string {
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
