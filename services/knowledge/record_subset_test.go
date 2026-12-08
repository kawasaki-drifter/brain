// Builder's own tests for 24REC-P9. These DECIDE NOTHING (docs/03-METHOD.md §2) — `just gates` reads gates/
// only, and the verdict is gates/record-wiring G-REC-f driving the real binary over the wire.
//
// They exist for the standing rule: PROVE THE CHECK BITES ON A REAL VIOLATION BEFORE TRUSTING ITS GREEN. The
// fix adds two tamper classes to the write path and an amortisation that lets it skip work — and an
// amortisation that skips too much is INDISTINGUISHABLE FROM THE DEFECT. So every case below tampers the way
// the attacker tampers (DROP TRIGGER + in-place UPDATE on a SECOND connection to the same file, while the
// product's own *Store is open and has already appended), and every one asserts the three values the
// writer's cheap check reads are UNCHANGED — because a tamper that moved one of them would be caught by the
// mechanism that already existed and would prove nothing about this one.
//
// The last test is the property itself rather than a class of it: for a battery of tampers, VerifyRecord
// REFUSES exactly when Append's error carries ErrRecordUnattested. That is the relation 24REC-P9 names.
package knowledge

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

func p9Envelope(id string) envelope.Envelope {
	return envelope.Envelope{
		ID:       id,
		Time:     time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
		Kind:     envelope.Answer,
		Class:    envelope.Ungrounded,
		Producer: envelope.Producer{Model: "fixture-reason", Tier: "T1", PromptVersion: "prompt-v1"},
		Body:     []byte("the unit moved north early and stopped short of the crossing"),
	}
}

// p9Seed appends n rows THROUGH THE PRODUCT, which is also what establishes the writer's verified prefix —
// so every tamper below is met by a writer that believes it has already walked this record.
func p9Seed(t *testing.T, n int) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for i := 0; i < n; i++ {
		if err := s.Append(context.Background(), p9Envelope("seeded-"+string(rune('a'+i)))); err != nil {
			t.Fatalf("seed append %d: %v", i, err)
		}
	}
	return s, path
}

// p9Shape is the writer's PRE-24REC-P9 view of the record: the three values anchorAgreementTx compares.
type p9Shape struct {
	count, maxSeq int64
	tailHash      string
}

func p9ReadShape(t *testing.T, path string) p9Shape {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("shape: open: %v", err)
	}
	defer func() { _ = raw.Close() }()
	var sh p9Shape
	if err := raw.QueryRow(`SELECT count(*), COALESCE(MAX(seq),0) FROM record`).Scan(&sh.count, &sh.maxSeq); err != nil {
		t.Fatalf("shape: count: %v", err)
	}
	if err := raw.QueryRow(`SELECT row_hash FROM record ORDER BY seq DESC LIMIT 1`).Scan(&sh.tailHash); err != nil {
		t.Fatalf("shape: tail: %v", err)
	}
	return sh
}

// p9EditInPlace is the attack: a SECOND connection drops the append-only triggers (the route the store's own
// schema comment discloses; the triggers refuse UPDATE and DELETE and cannot refuse DDL) and rewrites ONE
// non-tail row's contents. `alsoFixRowHash` chooses the class: false leaves the stored row_hash stale (row N
// hash mismatch), true recomputes it so the BREAK lands on the next row's prev_hash link (chain break).
func p9EditInPlace(t *testing.T, path string, seq int64, alsoFixRowHash bool) {
	t.Helper()
	before := p9ReadShape(t, path)

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("edit: open: %v", err)
	}
	defer func() { _ = raw.Close() }()
	for _, trg := range []string{"record_no_update", "record_no_delete"} {
		if _, err := raw.Exec("DROP TRIGGER IF EXISTS " + trg); err != nil {
			t.Fatalf("edit: drop %s: %v", trg, err)
		}
	}

	var id, kind, class, prevHash string
	var timeNS int64
	if err := raw.QueryRow(
		`SELECT id, time_unix_ns, kind, class, prev_hash FROM record WHERE seq = ?`, seq,
	).Scan(&id, &timeNS, &kind, &class, &prevHash); err != nil {
		t.Fatalf("edit: read row %d: %v", seq, err)
	}
	edited := []byte(`{"id":"` + id + `","body":"24REC-P9-THE-APPLIANCE-NEVER-SAID-THIS"}`)

	if alsoFixRowHash {
		fixed := chainRow(seq, id, timeNS, kind, class, edited, prevHash)
		if _, err := raw.Exec(`UPDATE record SET data = ?, row_hash = ? WHERE seq = ?`, edited, fixed, seq); err != nil {
			t.Fatalf("edit: update+rehash row %d: %v", seq, err)
		}
	} else if _, err := raw.Exec(`UPDATE record SET data = ? WHERE seq = ?`, edited, seq); err != nil {
		t.Fatalf("edit: update row %d: %v", seq, err)
	}

	// AND THE WRITER'S THREE VALUES DID NOT MOVE. Without this the test could be measuring the check that
	// already existed while claiming to measure the one that did not.
	after := p9ReadShape(t, path)
	if after != before {
		t.Fatalf("edit: the record's SHAPE moved — before %+v after %+v. count, the tail row_hash and MAX(seq) "+
			"are exactly what anchorAgreementTx compares; if one moved, this tamper is the class that was "+
			"already caught and the test proves nothing about 24REC-P9.", before, after)
	}
}

// TestP9_WriterRefusesAnInPlaceEditOfANonTailRow is the finding itself, at unit level: three consecutive
// ordinary appends succeeded over this record before the fix, with no verdict and nothing published.
func TestP9_WriterRefusesAnInPlaceEditOfANonTailRow(t *testing.T) {
	for _, tc := range []struct {
		name           string
		alsoFixRowHash bool
		wantSentence   string
	}{
		{"the row's contents were edited and the stored hash left stale", false, "hash mismatch"},
		{"the row was edited and re-hashed, so the break lands on the next row's link", true, "chain break"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, path := p9Seed(t, 3)
			p9EditInPlace(t, path, 2, tc.alsoFixRowHash) // seq 2 of 3: NOT the tail

			// The product's own boot-time verifier names it. That is the premise: this is a class one
			// detector already sees, so the writer failing to see it is a SUBSET failure.
			verr := s.VerifyRecord(context.Background())
			if verr == nil {
				t.Fatalf("premise gone: VerifyRecord ACCEPTS an in-place edit of seq 2. This test measures the "+
					"gap between two detectors and there is no gap if neither sees it. (%v)", verr)
			}

			err := s.Append(context.Background(), p9Envelope("after-the-edit"))
			if err == nil {
				t.Fatalf("24REC-P9 IS BACK: an ordinary Append SUCCEEDED over a record the product's own "+
					"VerifyRecord refuses (%v). The write path's published set is a proper subset of the boot "+
					"verifier's again.", verr)
			}
			if !errors.Is(err, ErrRecordUnattested) {
				t.Fatalf("the refusal does not carry ErrRecordUnattested, so cmd/scd's recordEnvelope will not "+
					"publish it and the verdict reaches one client and nobody else (24REC-P8): %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantSentence) {
				t.Fatalf("the refusal does not name the tamper (want a sentence containing %q): %v", tc.wantSentence, err)
			}
			t.Logf("refused: %v", err)

			// AND NOTHING WAS WRITTEN. A refusal that appends anyway has laundered the tamper into the anchor.
			if got := p9ReadShape(t, path); got.count != 3 {
				t.Fatalf("the refused append wrote a row anyway: count=%d, want 3", got.count)
			}
		})
	}
}

// TestP9_TheControlStillAppends is the other half of every guard: a writer that refuses everything satisfies
// the test above and is a broken appliance.
func TestP9_TheControlStillAppends(t *testing.T) {
	s, path := p9Seed(t, 3)
	for i := 0; i < 5; i++ {
		if err := s.Append(context.Background(), p9Envelope("untampered")); err != nil {
			t.Fatalf("an ordinary append onto an untampered record was REFUSED: %v", err)
		}
	}
	if err := s.VerifyRecord(context.Background()); err != nil {
		t.Fatalf("the record the product itself wrote does not verify: %v", err)
	}
	if got := p9ReadShape(t, path); got.count != 8 {
		t.Fatalf("count=%d, want 8", got.count)
	}
}

// TestP9_APlumbingFailureIsNotAVerdict is the safety half, and it is the one that matters most: the walk
// gives a cancelled client context many more places to land than the structural check did. If any of them
// produced the sentinel, cmd/scd would take both audit surfaces and all three verbs down for the rest of the
// boot because someone shut a laptop — 24REC-P7's live defect, installed at a third site.
func TestP9_APlumbingFailureIsNotAVerdict(t *testing.T) {
	cancelled := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}
	expired := func() context.Context {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		t.Cleanup(cancel)
		return ctx
	}
	for _, tc := range []struct {
		name string
		ctx  func() context.Context
		shut bool
	}{
		{"a client that hung up", cancelled, false},
		{"a client that waited too long", expired, false},
		{"the store closed under the writer", context.Background, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := p9Seed(t, 3)
			if tc.shut {
				if err := s.Close(); err != nil {
					t.Fatalf("close: %v", err)
				}
			}
			err := s.Append(tc.ctx(), p9Envelope("during-the-failure"))
			if err == nil {
				t.Fatalf("this case exists to make an Append FAIL and it succeeded — nothing was classified.")
			}
			if errors.Is(err, ErrRecordUnattested) {
				t.Fatalf("a failure that says NOTHING about the record carried the record sentinel: %v", err)
			}
			t.Logf("not a verdict, correctly untagged: %v", err)
		})
	}
}

// TestP9_TheTwoDetectorsAgree is the PROPERTY rather than a class of it: across a battery of tampers, the
// writer publishes exactly what the boot verifier detects. A new class added to one and not the other reds
// this without anyone having to think of the class again.
func TestP9_TheTwoDetectorsAgree(t *testing.T) {
	tampers := []struct {
		name string
		do   func(t *testing.T, path string)
	}{
		{"nothing at all (the control)", func(t *testing.T, path string) {}},
		{"a non-tail row's contents edited in place", func(t *testing.T, path string) {
			p9EditInPlace(t, path, 2, false)
		}},
		{"a non-tail row edited and re-hashed", func(t *testing.T, path string) {
			p9EditInPlace(t, path, 2, true)
		}},
		{"the TAIL row's contents edited in place", func(t *testing.T, path string) {
			p9RawSQL(t, path, `DROP TRIGGER IF EXISTS record_no_update`,
				`UPDATE record SET data = x'7b7d' WHERE seq = (SELECT MAX(seq) FROM record)`)
		}},
		{"a row deleted from the middle", func(t *testing.T, path string) {
			p9RawSQL(t, path, `DROP TRIGGER IF EXISTS record_no_delete`, `DELETE FROM record WHERE seq = 2`)
		}},
		{"the newest row deleted (tail truncation)", func(t *testing.T, path string) {
			p9RawSQL(t, path, `DROP TRIGGER IF EXISTS record_no_delete`,
				`DELETE FROM record WHERE seq = (SELECT MAX(seq) FROM record)`)
		}},
		{"a competently-chained row INSERTED (no DDL needed)", func(t *testing.T, path string) {
			p9Forge(t, path)
		}},
		{"the high-water anchor removed", func(t *testing.T, path string) {
			p9RawSQL(t, path, `DELETE FROM record_anchor`)
		}},
	}

	var refused, accepted int
	for _, tc := range tampers {
		t.Run(tc.name, func(t *testing.T) {
			s, path := p9Seed(t, 3)
			tc.do(t, path)

			verifierRefuses := s.VerifyRecord(context.Background()) != nil
			err := s.Append(context.Background(), p9Envelope("after-the-tamper"))
			writerPublishes := errors.Is(err, ErrRecordUnattested)

			switch {
			case verifierRefuses && !writerPublishes:
				t.Fatalf("24REC-P9: the BOOT VERIFIER refuses this record and the WRITE PATH does not publish "+
					"it — the published set is a PROPER SUBSET of the detected set, which is the whole finding. "+
					"append error: %v", err)
			case !verifierRefuses && writerPublishes:
				t.Fatalf("24REC-P7: the record ATTESTS and the writer published a record fault anyway, which "+
					"refuses both audit surfaces and all three verbs for the rest of the boot: %v", err)
			}
			if verifierRefuses {
				refused++
			} else {
				accepted++
			}
		})
	}
	// NON-DEGENERACY. The rule above is satisfied by a verifier that refuses everything and by one that
	// refuses nothing.
	if refused < 6 || accepted < 1 {
		t.Fatalf("degenerate matrix: %d refused / %d accepted — the agreement was not measured against both "+
			"answers.", refused, accepted)
	}
	t.Logf("the two detectors agreed on %d tampers and %d clean record(s)", refused, accepted)
}

func p9RawSQL(t *testing.T, path string, stmts ...string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("raw: open: %v", err)
	}
	defer func() { _ = raw.Close() }()
	for _, q := range stmts {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("raw: %q: %v", q, err)
		}
	}
}

// p9Forge appends a competently-chained row on a second connection — the cheaper attack (no DDL at all,
// because the triggers refuse UPDATE and DELETE and do not refuse INSERT). It is here so the battery above
// covers the class 24REC-P6/P8 closed as well as the two this fix adds.
func p9Forge(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("forge: open: %v", err)
	}
	defer func() { _ = raw.Close() }()
	var seq int64
	var prev string
	if err := raw.QueryRow(`SELECT COALESCE(MAX(seq),0) FROM record`).Scan(&seq); err != nil {
		t.Fatalf("forge: max seq: %v", err)
	}
	if err := raw.QueryRow(`SELECT row_hash FROM record ORDER BY seq DESC LIMIT 1`).Scan(&prev); err != nil {
		t.Fatalf("forge: tail: %v", err)
	}
	seq++
	timeNS := time.Date(2026, 8, 1, 13, 0, 0, 0, time.UTC).UnixNano()
	data := []byte(`{"id":"forged","body":"the appliance never said this either"}`)
	if _, err := raw.Exec(
		`INSERT INTO record (seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		seq, "forged", timeNS, "answer", "measured", data, prev,
		chainRow(seq, "forged", timeNS, "answer", "measured", data, prev)); err != nil {
		t.Fatalf("forge: insert: %v", err)
	}
}
