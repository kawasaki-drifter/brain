package knowledge

// BUILDER'S OWN TESTS for RepairRecordAnchor (24REC-P15 discharge (a)). **THEY DECIDE NOTHING** —
// `PROMPT-BUILD.md` §3: gates/ decides done. They exist because the same prompt's standing rule is to prove a
// check BITES on a real violation before trusting its green, and the check this act turns on is a REFUSAL:
// the difference between this act and the one a repair author would copy out of `updateAnchorTx` is
// invisible on the state the act exists for and total on the state the record exists for
// (`REPORT-dry-b95` §2.4).
//
// The boot-level halves — the act is handed over on both channels, runs as printed, and the mission comes
// back — are `gates/record-fault-performable-act` `G-PRF-a`/`G-PRF-b`'s and are not re-asserted here.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"brain/api/envelope"
)

func p15rSeed(t *testing.T, s *Store, n int) {
	t.Helper()
	for i := range n {
		if err := s.Append(context.Background(), env(t, fmt.Sprintf("p15r-row-%d", i), time.Now(), envelope.Answer)); err != nil {
			t.Fatalf("SETUP: append %d through the product's own writer: %v", i, err)
		}
	}
	if err := s.VerifyRecord(context.Background()); err != nil {
		t.Fatalf("SETUP: the record must attest before anything is done to it: %v", err)
	}
}

// p15rBox seeds a store through the product's writer and CLOSES it, the way the act meets a file: cold, and
// already in whatever state it is in.
func p15rBox(t *testing.T, n int, damage func(*testing.T, *Store)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.db")
	s := mkAt(t, path)
	p15rSeed(t, s, n)
	if damage != nil {
		damage(t, s)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("SETUP: closing the seeded store: %v", err)
	}
	return path
}

func p15rBreakCountCell(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.db.ExecContext(context.Background(),
		`UPDATE record_anchor SET count = 'not-a-number' WHERE id = 0`); err != nil {
		t.Fatalf("SETUP: reaching the third state: %v", err)
	}
}

// THE STATE THE ACT EXISTS FOR: it acts, and the appliance's own verifier attests afterwards.
func TestP15RepairPutsBackTheCellItCanAuthenticate(t *testing.T) {
	path := p15rBox(t, 5, p15rBreakCountCell)

	out, err := RepairRecordAnchor(context.Background(), path)
	if err != nil {
		t.Fatalf("the act declined on the state it exists for: %v", err)
	}
	if !out.Acted || out.Count != 5 {
		t.Fatalf("acted=%v count=%d, want acted=true count=5 (%s)", out.Acted, out.Count, out.Note)
	}

	s, oerr := Open(path)
	if oerr != nil {
		t.Fatalf("reopening after the act: %v", oerr)
	}
	defer func() { _ = s.Close() }()
	if verr := s.VerifyRecord(context.Background()); verr != nil {
		t.Fatalf("the act reported success and the record still does not attest: %v", verr)
	}

	// AND THE HALF THAT AUTHENTICATED IS THE HALF IT FOUND. A repair that re-signed would pass the line
	// above and fail this one, which is the whole discrimination.
	tail, mac, present, aerr := readAnchorRaw(context.Background(), s.db)
	if aerr != nil || !present {
		t.Fatalf("reading the anchor after the act: present=%v err=%v", present, aerr)
	}
	if mac != s.anchorMAC(5, tail) {
		t.Fatalf("the anchor's tag is not the tag over (5, its own tail) — something re-signed it")
	}
}

// IDEMPOTENT: both channels print the act, so a second run is the ordinary case, not an edge.
func TestP15RepairIsIdempotent(t *testing.T) {
	path := p15rBox(t, 3, p15rBreakCountCell)
	if _, err := RepairRecordAnchor(context.Background(), path); err != nil {
		t.Fatalf("first run: %v", err)
	}
	out, err := RepairRecordAnchor(context.Background(), path)
	if err != nil {
		t.Fatalf("second run over a record that already attests must not fail: %v", err)
	}
	if out.Acted {
		t.Fatalf("the second run WROTE. It must find nothing to do: %s", out.Note)
	}
}

// ⭐⭐ THE ONE THAT MATTERS. Every state in which an honest act must decline — driven, because a refusal
// nobody has seen refuse is a comment.
func TestP15RepairDeclinesEveryStateItCannotAuthenticate(t *testing.T) {
	ctx := context.Background()

	// THE SHORT RECORD. Adversarial by construction (the append-only trigger is dropped so rows can be
	// removed) and labelled as such: a partial write that loses the tail of the table reaches the same
	// state with no actor at all, and a refusal measured against a stronger attacker is a stronger refusal.
	shortRecord := func(t *testing.T, s *Store) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, `DELETE FROM record WHERE seq > 3`); err == nil {
			t.Fatal("SETUP INVARIANT BROKEN: a raw DELETE on `record` SUCCEEDED — the append-only trigger is gone.")
		}
		if _, err := s.db.ExecContext(ctx, `DROP TRIGGER record_no_delete`); err != nil {
			t.Fatalf("SETUP: %v", err)
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM record WHERE seq > 3`); err != nil {
			t.Fatalf("SETUP: %v", err)
		}
		p15rBreakCountCell(t, s)
	}

	// THE ANCHOR REMOVED ENTIRELY — a different state, and minting one here would make a wipe read cold.
	noAnchor := func(t *testing.T, s *Store) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, `DELETE FROM record_anchor WHERE id = 0`); err != nil {
			t.Fatalf("SETUP: %v", err)
		}
	}

	// THE SECOND CELL IN THE SAME REACH. record_anchor carries no trigger, so `count` and `tail_hash` fall
	// in ONE statement; nothing then authenticates and the act must not repair it as though it were the
	// third state.
	tailRotted := func(t *testing.T, s *Store) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx,
			`UPDATE record_anchor SET count = 'not-a-number', tail_hash = 'rot' WHERE id = 0`); err != nil {
			t.Fatalf("SETUP: %v", err)
		}
	}

	// A KEYED STORE. The anchor is authenticated with the mission's own key, which this act does not hold
	// and must not be given — so it declines rather than reporting a finding it cannot have.
	keyed := func(t *testing.T, s *Store) {
		t.Helper()
		p15rBreakCountCell(t, s)
	}

	for _, tc := range []struct {
		name   string
		rows   int
		key    bool
		damage func(*testing.T, *Store)
	}{
		{"a record with rows REMOVED", 5, false, shortRecord},
		{"no anchor at all", 3, false, noAnchor},
		{"the tail damaged in the same statement", 4, false, tailRotted},
		{"a KEYED store, whose tag this act cannot compute", 4, true, keyed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "store.db")
			s := mkAt(t, path)
			if tc.key {
				if err := s.InstallAnchorKey([]byte("a-mission-key-the-operator-never-sees")); err != nil {
					t.Fatalf("SETUP: %v", err)
				}
			}
			p15rSeed(t, s, tc.rows)
			tc.damage(t, s)
			if cerr := s.Close(); cerr != nil {
				t.Fatalf("SETUP: %v", cerr)
			}

			out, err := RepairRecordAnchor(ctx, path)
			if err == nil {
				t.Fatalf("THE ACT ACTED on %s (%s). This is the laundering direction: an act that writes here "+
					"makes a damaged trail attest, and the removal becomes permanently invisible.", tc.name, out.Note)
			}
			if !errors.Is(err, ErrRecordAnchorNotRepairable) {
				t.Fatalf("the decline does not carry ErrRecordAnchorNotRepairable, so its caller cannot tell "+
					"a decline from a failure to run: %v", err)
			}
			if out.Acted {
				t.Fatalf("the act reported a decline AND says it wrote: %v", out)
			}
			t.Logf("declined, as it must: %v", err)

			// AND THE STORE IS AS IT WAS: still refusing. A decline that left the box serving would be the
			// laundering arriving by a quieter route.
			after, oerr := Open(path)
			if oerr != nil {
				t.Fatalf("reopening after the decline: %v", oerr)
			}
			defer func() { _ = after.Close() }()
			if tc.key {
				if err := after.InstallAnchorKey([]byte("a-mission-key-the-operator-never-sees")); err != nil {
					t.Fatalf("re-keying to check the state: %v", err)
				}
			}
			if verr := after.VerifyRecord(ctx); verr == nil {
				t.Fatalf("after the decline this record ATTESTS — the act put something right it said it "+
					"would not touch (%s)", tc.name)
			}
		})
	}
}
