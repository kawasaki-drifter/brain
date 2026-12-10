package fuse

import (
	"context"
	"fmt"
	"log"
	"time"

	"brain/internal/obs"
	"brain/internal/voice"
)

// Stats counts what one Engine.Scan actually did.
type Stats struct {
	Appended int
	Skipped  int // candidate's evidence ID already in the store (idempotent re-scan)
	Rejected int // failed its own EvidenceCheck, or an append error — logged, never stored
}

// Engine periodically scans the store for fused contacts, rule firings and VLM keyframe
// descriptions, runs EvidenceCheck over every candidate, and appends only the survivors.
type Engine struct {
	Config Config
	Roster *voice.Roster
	// VLM is nil when no VLM endpoint/model is configured — keyframe description simply does not
	// run, an honest absence (mirrors cmd/braind's own "no ASR model configured" posture).
	VLM *VLMClient
}

// Scan runs one fusion pass over the whole store at wall-clock time now (only the net_silent and
// feed_stale rules read it; every other candidate's identity is anchored to its own triggering
// event, never to now — see rules.go). It is idempotent: re-running Scan over an unchanged store
// appends nothing new.
func (e *Engine) Scan(ctx context.Context, store *obs.Store, now time.Time) (Stats, error) {
	var stats Stats

	existing, err := existingEvidenceIDs(ctx, store)
	if err != nil {
		return stats, err
	}

	var candidates []obs.Input
	fused, err := FuseContacts(ctx, store, e.Config, e.Roster)
	if err != nil {
		return stats, fmt.Errorf("fuse: fused contacts: %w", err)
	}
	candidates = append(candidates, fused...)

	rules, err := Rules(ctx, store, e.Config, now)
	if err != nil {
		return stats, fmt.Errorf("fuse: rules: %w", err)
	}
	candidates = append(candidates, rules...)

	if e.VLM != nil {
		descs, err := e.VLM.DescribeNewContacts(ctx, store, candidates, existing)
		if err != nil {
			// The VLM is a live network engine, not a deterministic check — an unreachable or
			// slow Ollama must not stop fused/rule insights (already computed, already checked)
			// from landing. Logged, not fatal to the scan.
			log.Printf("fuse: vlm keyframe description: %v", err)
		} else {
			candidates = append(candidates, descs...)
		}
	}

	for _, c := range candidates {
		if existing[c.EvidenceID] {
			stats.Skipped++
			continue
		}
		res, err := EvidenceCheck(ctx, store, c)
		if err != nil {
			return stats, fmt.Errorf("fuse: evidence check: %w", err)
		}
		if !res.OK {
			log.Printf("fuse: dropping a candidate claim that failed its own evidence check: %s", res.Failed)
			stats.Rejected++
			continue
		}
		if _, err := store.Append(ctx, c); err != nil {
			log.Printf("fuse: append insight: %v", err)
			stats.Rejected++
			continue
		}
		existing[c.EvidenceID] = true
		stats.Appended++
	}
	return stats, nil
}

func existingEvidenceIDs(ctx context.Context, store *obs.Store) (map[string]bool, error) {
	ids, err := store.EvidenceIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("fuse: listing evidence IDs: %w", err)
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}
