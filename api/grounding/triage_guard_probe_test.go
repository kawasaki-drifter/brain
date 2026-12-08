package grounding

// TRIAGE PROBE — 2026-09-17 FalseRefused-floor triage (Claude, with Dave), NOT part of any gate.
// Offline, deterministic replay of Tier 3's two hard-zero guards (entityGuard, claimContentFloor)
// against the 298 stable false-refusals whose answering passage was IN the admitted pool (this docket's
// own evidence archive has the archived fr_triage3/5 findings and their input). Env-gated: skips unless
// SC_TRIAGE_GUARD_PROBE points at the probe input JSON.
//
// FROZEN AS A POINT-IN-TIME MEASUREMENT, NOT UPDATED FOR THIS DOCKET'S FIX A. This file's own entity-
// match loop below (line ~82: `strings.Contains(lower, strings.ToLower(e))`) inlines entityGuard's
// PRE-FIX, CHUNK-ONLY semantics on purpose — it is the measuring instrument this docket's own "154/298"
// count was taken with, and changing it after the fix would silently rewrite the measurement it exists
// to record. Post-fix validation is the goldrun before/after re-measure (this docket's own builder
// report), not a re-run of this probe. Delete freely once the docket lands and the report is written.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

type probeChunk struct {
	ChunkID  string `json:"chunk_id"`
	Text     string `json:"text"`
	IsAnswer bool   `json:"is_answer"`
}

type probeQuestion struct {
	ID       string       `json:"id"`
	GoldFact string       `json:"gold_fact"`
	Claims   []string     `json:"claims"`
	Admitted []probeChunk `json:"admitted"`
}

func TestTriageGuardProbe(t *testing.T) {
	path := os.Getenv("BRAIN_TRIAGE_GUARD_PROBE")
	if path == "" {
		t.Skip("SC_TRIAGE_GUARD_PROBE unset — triage probe not requested")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read probe input: %v", err)
	}
	var qs []probeQuestion
	if err := json.Unmarshal(raw, &qs); err != nil {
		t.Fatalf("parse probe input: %v", err)
	}

	verdictCount := map[string]int{}
	missingFreq := map[string]int{}
	examples := map[string][]string{}

	for _, q := range qs {
		floorFailAll := len(q.Claims) > 0
		for _, cl := range q.Claims {
			if claimContentFloor(cl) {
				floorFailAll = false
				break
			}
		}
		if floorFailAll {
			verdictCount["floor-zeroed (claim is in-band refusal)"]++
			if len(examples["floor"]) < 8 {
				examples["floor"] = append(examples["floor"], q.ID)
			}
			continue
		}

		// The question refused, so EVERY (claim, chunk) pair scored under threshold. It is
		// guard-explained only if every (claim, answer-chunk) pair is deterministically zeroed;
		// if any pair passes both guards, the zero for THAT pair came from the entailer itself.
		anyPairPassesGuards := false
		qMissing := map[string]bool{}
		for _, cl := range q.Claims {
			if !claimContentFloor(cl) {
				continue
			}
			ents := extractEntityWords(cl)
			for _, c := range q.Admitted {
				if !c.IsAnswer {
					continue
				}
				lower := strings.ToLower(c.Text)
				pass := true
				for _, e := range ents {
					if !strings.Contains(lower, strings.ToLower(e)) {
						pass = false
						qMissing[e] = true
					}
				}
				if pass {
					anyPairPassesGuards = true
				}
			}
		}
		if anyPairPassesGuards {
			verdictCount["guards-pass -> entailer-stage zero (needs live model)"]++
			if len(examples["entailer"]) < 8 {
				examples["entailer"] = append(examples["entailer"], q.ID)
			}
		} else {
			verdictCount["entity-guard-zeroed (answer chunk lacks a claim entity word)"]++
			for e := range qMissing {
				missingFreq[e]++
			}
			if len(examples["entity"]) < 8 {
				examples["entity"] = append(examples["entity"], q.ID)
			}
		}
	}

	fmt.Println("== triage guard probe verdicts ==")
	for k, v := range verdictCount {
		fmt.Printf("%5d  %s\n", v, k)
	}
	type kv struct {
		K string
		V int
	}
	var freq []kv
	for k, v := range missingFreq {
		freq = append(freq, kv{k, v})
	}
	sort.Slice(freq, func(i, j int) bool { return freq[i].V > freq[j].V })
	fmt.Println("== most common claim-entity words MISSING from the answer chunk ==")
	for i, f := range freq {
		if i >= 25 {
			break
		}
		fmt.Printf("%5d  %s\n", f.V, f.K)
	}
	fmt.Println("examples entity-guard-zeroed:", examples["entity"])
	fmt.Println("examples entailer-stage:     ", examples["entailer"])
	fmt.Println("examples floor-zeroed:       ", examples["floor"])
}
