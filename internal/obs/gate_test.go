package obs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testDEK() []byte {
	return []byte("0123456789abcdef0123456789abcdef")
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "test.sealed"), testDEK())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// G-OBS-1: a record that fails its lane schema is rejected and counted; the store is unchanged.
func TestGateOBS1_SchemaRejection(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	before, err := s.All(ctx)
	if err != nil {
		t.Fatal(err)
	}

	bad := Input{
		Lane:       LaneCoT,
		Door:       DoorTAK,
		Payload:    json.RawMessage(`{"type":"a-f-G-U-C","how":"m-g"}`), // missing uid
		EvidenceID: "ev:cot:bogus@2026-01-01T00:00:00.000Z",
	}
	if _, err := s.Append(ctx, bad); err == nil {
		t.Fatalf("expected schema rejection, got nil error")
	}

	after, err := s.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("store changed on a rejected record: before=%d after=%d", len(before), len(after))
	}

	rej := s.Rejected()[LaneCoT]
	if rej.Count != 1 {
		t.Fatalf("rejected count = %d, want 1", rej.Count)
	}
	if rej.LastReason == "" {
		t.Fatalf("last rejection reason not recorded")
	}
}

// G-OBS-3: no observation is ever mutated; a supersede leaves both.
func TestGateOBS3_SupersedeLeavesBoth(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	tSource := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	first, err := s.Append(ctx, Input{
		Lane: LaneCoT, Door: DoorTAK,
		Payload:    json.RawMessage(`{"uid":"U1","type":"a-f-G-U-C","how":"m-g","remarks":"first"}`),
		TSource:    &tSource,
		EvidenceID: EvidenceIDForCoT("U1", tSource),
	})
	if err != nil {
		t.Fatalf("first append: %v", err)
	}

	second, err := s.Append(ctx, Input{
		Lane: LaneCoT, Door: DoorTAK,
		Payload:    json.RawMessage(`{"uid":"U1","type":"a-f-G-U-C","how":"m-g","remarks":"corrected"}`),
		TSource:    &tSource,
		EvidenceID: EvidenceIDForCoT("U1", tSource),
		Supersedes: first.ObsID,
	})
	if err != nil {
		t.Fatalf("second append: %v", err)
	}

	all, err := s.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected both observations to remain, got %d rows", len(all))
	}
	var sawFirst, sawSecond bool
	for _, o := range all {
		if o.ObsID == first.ObsID {
			sawFirst = true
			var p CoTPayload
			json.Unmarshal(o.Payload, &p)
			if p.Remarks != "first" {
				t.Fatalf("first observation was mutated: remarks=%q", p.Remarks)
			}
		}
		if o.ObsID == second.ObsID {
			sawSecond = true
			if o.Supersedes != first.ObsID {
				t.Fatalf("second observation lost its Supersedes link")
			}
		}
	}
	if !sawFirst || !sawSecond {
		t.Fatalf("supersede did not leave both observations: first=%v second=%v", sawFirst, sawSecond)
	}
}

// G-OBS-4: t_source is never filled from t_receipt.
func TestGateOBS4_TSourceNeverFromTReceipt(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	o, err := s.Append(ctx, Input{
		Lane:       LaneCoT,
		Door:       DoorTAK,
		Payload:    json.RawMessage(`{"uid":"U2","type":"a-f-G-U-C","how":"m-g"}`),
		TSource:    nil, // the source gave no time
		EvidenceID: "ev:cot:U2@unknown",
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if o.TSource != nil {
		t.Fatalf("t_source was filled (%v) when the input had none — must stay nil, never t_receipt", *o.TSource)
	}

	all, err := s.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range all {
		if row.ObsID == o.ObsID && row.TSource != nil {
			t.Fatalf("stored t_source is not nil after reload: %v (t_receipt=%v)", *row.TSource, row.TReceipt)
		}
	}
}

// G-OBS-6 (round-2 fix, REVIEW.md finding 1): PutBlob never silently overwrites an evidence ID
// with different content. A second write under an existing ID with DIFFERENT bytes is refused
// (ErrBlobConflict) and counted, leaving the original blob in place; the identical bytes written
// again under the same ID is accepted as idempotent, not a conflict (a caller retrying after a
// transient error must not be penalized for repeating itself).
func TestGateOBS6_BlobConflictNeverOverwrites(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	const evID = "ev:track:patrol-1/t1#0-0"

	if err := s.PutBlob(ctx, evID, "image/jpeg", []byte("first track's keyframe")); err != nil {
		t.Fatalf("PutBlob (first write): %v", err)
	}

	if err := s.PutBlob(ctx, evID, "image/jpeg", []byte("first track's keyframe")); err != nil {
		t.Errorf("PutBlob (identical re-write) = %v, want nil (idempotent, not a conflict)", err)
	}
	if got := s.BlobConflicts(); got != 0 {
		t.Errorf("BlobConflicts = %d after an identical re-write, want 0", got)
	}

	// A second, DISTINCT track's content landing on the SAME evidence ID — the exact shape of
	// REVIEW.md finding 1's collision, were it ever to recur — must be refused, not applied.
	err := s.PutBlob(ctx, evID, "image/jpeg", []byte("a DIFFERENT track's keyframe"))
	if !errors.Is(err, ErrBlobConflict) {
		t.Fatalf("PutBlob (conflicting write) = %v, want ErrBlobConflict", err)
	}
	if got := s.BlobConflicts(); got != 1 {
		t.Errorf("BlobConflicts = %d, want 1", got)
	}

	data, _, ok, err := s.GetBlob(ctx, evID)
	if err != nil || !ok {
		t.Fatalf("GetBlob after a refused conflict: ok=%v err=%v", ok, err)
	}
	if string(data) != "first track's keyframe" {
		t.Errorf("GetBlob after a refused conflict = %q, want the ORIGINAL bytes unchanged", data)
	}
}

func TestMain(m *testing.M) {
	code := m.Run()
	os.Exit(code)
}
