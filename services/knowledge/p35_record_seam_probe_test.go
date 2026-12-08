package knowledge

// BUILDER'S DRY-PASS PROBE for OPEN-FINDINGS 24SPILL-P35 (prover pass 103, re-measured 104).
//
// NOT A FIX AND NOT A GATE — the row is OPEN · REVIEWER (gate first; then BUILDER).
//
// The row's (P-d) asks one thing of whoever gates it: ⚠️ "the cost question should be asked afresh rather
// than inherited — b75 measured the comparison at ~22.6 µs and paid it per answer, and the record read is a
// different frequency." That is a measurement, and a builder can take it without touching the product.
//
// What is being priced: takeCorpusInventoryCustodyAtRead is the seam Retrieve already pays. The row's own
// finding is ⭐ "THE REMEDY IS TABLE-AGNOSTIC AND ITS INVOCATION IS CORPUS-SCOPED", so the candidate fix is
// the SAME call from Store.Query. Its cost is therefore already-known-per-corpus-read, and the question is
// only what it costs at the record read's frequency and whether it is O(schema) or O(anything else).

import (
	"context"
	"fmt"
	"testing"
	"time"

	"brain/api/envelope"
)

func p36Envelope(id string) envelope.Envelope {
	return envelope.Envelope{
		ID:       id,
		Time:     time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC),
		Kind:     envelope.Answer,
		Class:    envelope.Ungrounded,
		Producer: envelope.Producer{Model: "probe-reason", Tier: "T3", PromptVersion: "prompt-v1"},
		Body:     []byte("the valve rating is 3000 psi, cited to the maintenance manual"),
	}
}

func TestProbeP35WhatTheExistingSeamCosts(t *testing.T) {
	ctx := context.Background()

	for _, rows := range []int{200, 5000, 40000} {
		path := buildImage(t, rows)
		s, err := Open(path)
		if err != nil {
			t.Fatalf("SETUP: %v", err)
		}

		// Warm, then the median of 21 — this is a per-request cost, so the tail matters more than the mean.
		if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
			t.Fatalf("the seam refuses on an HONEST store, so nothing below is a measurement of it: %v", err)
		}
		var samples []time.Duration
		for i := 0; i < 21; i++ {
			start := time.Now()
			cerr := s.takeCorpusInventoryCustodyAtRead(ctx)
			samples = append(samples, time.Since(start))
			if cerr != nil {
				t.Fatalf("iteration %d: %v", i, cerr)
			}
		}

		// AND THE RECORD IS SEEDED THROUGH THE PRODUCT'S OWN Append, so the read below is a read of a
		// record that exists. An empty record table makes Store.Query a floor and the ratio a fiction.
		for i := 0; i < 200; i++ {
			if aerr := s.Append(ctx, p36Envelope(fmt.Sprintf("p35-seed-%04d", i))); aerr != nil {
				t.Fatalf("seed append %d: %v", i, aerr)
			}
		}

		// And the read it would be attached to, for the ratio that actually decides the question.
		var qs []time.Duration
		for i := 0; i < 21; i++ {
			start := time.Now()
			if _, qerr := s.Query(ctx, Query{Limit: 10}); qerr != nil {
				t.Fatalf("Query: %v", qerr)
			}
			qs = append(qs, time.Since(start))
		}

		t.Logf("%6d corpus rows: seam median %-12v | Store.Query(10) median %-12v | seam is %s of the read",
			rows, median(samples), median(qs), pct(median(samples), median(qs)))
		_ = s.Close()
	}
	t.Log("READ THE NUMBERS, NOT A PASS: this test asserts nothing. It answers 24SPILL-P35 (P-d) — what the " +
		"already-shipped, table-agnostic seam costs at the frequency the record read runs at.")
}

func pct(part, whole time.Duration) string {
	if whole <= 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(part)/float64(whole))
}
