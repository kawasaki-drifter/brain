// Builder's own tests. These DECIDE NOTHING (docs/03-METHOD.md §2) — `just gates` reads gates/ only.
//
// 24REC-P8's fix hangs everything on ONE discrimination: `errors.Is(err, ErrRecordUnattested)` must be true
// for a refusal that is a TAMPER VERDICT and false for every other way an append can fail. If it is too
// narrow the verdict reaches nobody and the finding is not fixed; if it is too wide, cmd/scd publishes a
// record fault because a client closed a browser tab, which is 24REC-P7's live defect installed at a second
// site and costs the operator every surface and every verb on a box with no terminal.
//
// So both directions are measured here, and the negative direction is measured TWICE — once where the
// cancellation arrives before the transaction opens, and once where it arrives INSIDE anchorAgreementTx, on
// the very reads that sit beside the refusals. A guard tested in one direction is an agreement, not a test.
//
// The gate that decides this is gates/record-wiring G-REC-e, over the wire against the real binary. Its arm 1
// can only ever RED (CONTRACT.md §3.1: it does not establish that a cancelled context reaches the writer at
// all), so the positive proof that a cancellation reaches Append and is NOT tagged has to live here.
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

// theRefusalPrefix is the sentence the operator reads and the gates match on. It is asserted separately from
// errors.Is because the two can drift apart in opposite directions: a sentinel with a reworded message stops
// satisfying G-REC-e arm 3's phrase set, and a message with no sentinel stops reaching the publish at all.
const theRefusalPrefix = "REFUSING to extend an unattested record: "

// TestATamperVerdictCarriesTheSentinel — the positive direction, across the branches an attacker can
// actually reach. Each case tampers a DIFFERENT way, so a sentinel wired onto one branch and forgotten on
// another is caught here rather than by the branch an attacker happens to choose.
func TestATamperVerdictCarriesTheSentinel(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name   string
		tamper func(t *testing.T, s *Store, path string)
		keyed  bool
	}{
		{
			name: "a competently-chained forged row (the anchor's count disagrees)",
			tamper: func(t *testing.T, s *Store, path string) {
				forgeChainedRow(t, path, "SENTINEL-FORGED-1")
			},
		},
		{
			name: "the anchor is removed from under rows that exist",
			tamper: func(t *testing.T, s *Store, path string) {
				execRaw(t, path, `DELETE FROM record_anchor`)
			},
		},
		{
			name: "a keyed store whose record AND anchor were wiped (the wipe that reads cold)",
			tamper: func(t *testing.T, s *Store, path string) {
				dropAppendOnlyTriggers(t, path) // the disclosed DDL route: triggers refuse DML, not DDL
				execRaw(t, path, `DELETE FROM record`)
				execRaw(t, path, `DELETE FROM record_anchor`)
			},
			keyed: true,
		},
		{
			name: "the tail row is replaced (the anchor's tail hash disagrees)",
			tamper: func(t *testing.T, s *Store, path string) {
				// Delete the tail and forge a different row into its place: the COUNT is restored, so this is
				// the one branch only the TAIL comparison can catch.
				dropAppendOnlyTriggers(t, path)
				execRaw(t, path, `DELETE FROM record WHERE seq = (SELECT MAX(seq) FROM record)`)
				forgeChainedRow(t, path, "SENTINEL-REPLACED-TAIL")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "store.db")
			s := mkAt(t, path)
			if tc.keyed {
				if err := s.InstallAnchorKey([]byte("a-mission-key-the-attacker-does-not-have")); err != nil {
					t.Fatalf("InstallAnchorKey: %v", err)
				}
			}
			for _, id := range []string{"genuine-1", "genuine-2"} {
				if err := s.Append(ctx, env(t, id, time.Now(), envelope.Answer)); err != nil {
					t.Fatalf("control: appending %s must succeed on an untampered record: %v", id, err)
				}
			}

			tc.tamper(t, s, path)

			err := s.Append(ctx, env(t, "after-the-tamper", time.Now(), envelope.Answer))
			if err == nil {
				t.Fatal("INCONCLUSIVE: Append SUCCEEDED over this tamper, so no verdict was computed and there " +
					"is nothing for the sentinel to carry. That is 24REC-P6's question, not this test's.")
			}
			if !errors.Is(err, ErrRecordUnattested) {
				t.Fatalf("FAIL (24REC-P8): the writer refused because the record does not satisfy its anchor — a\n"+
					"TAMPER VERDICT — and the error does not carry ErrRecordUnattested. cmd/scd discriminates on\n"+
					"exactly this, so the verdict is computed and then reaches nobody: both audit surfaces keep\n"+
					"serving the tampered record 200 as fact and the operator's log carries nothing.\ngot: %v", err)
			}
			if !strings.Contains(err.Error(), theRefusalPrefix) {
				t.Fatalf("FAIL: the refusal no longer reads %q. G-REC-e arm 3 matches the operator's LOG on this\n"+
					"wording; a sentinel that still routes the publish while the sentence has moved leaves the\n"+
					"operator with a line they cannot recognise.\ngot: %v", theRefusalPrefix, err)
			}
			t.Logf("tagged, and the sentence is intact: %v", err)
		})
	}
}

// TestOnlyATamperVerdictCarriesTheSentinel — the negative direction, and it is the one that protects the
// operator. Every case here is a REAL Append failure that is NOT a statement about the record.
func TestOnlyATamperVerdictCarriesTheSentinel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	s := mkAt(t, path)
	if err := s.Append(context.Background(), env(t, "genuine-1", time.Now(), envelope.Answer)); err != nil {
		t.Fatalf("control append: %v", err)
	}

	t.Run("a client that hangs up before the transaction opens", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := s.Append(ctx, env(t, "cancelled-early", time.Now(), envelope.Answer))
		if err == nil {
			t.Skip("INCONCLUSIVE: Append succeeded on an already-cancelled context, so there is no error to " +
				"classify. The property still holds; this case just did not exercise it.")
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("INCONCLUSIVE: expected the cancellation to surface, got: %v", err)
		}
		assertNotAVerdict(t, err)
	})

	t.Run("a client that hangs up INSIDE the agreement check", func(t *testing.T) {
		// The cancellation arrives on the reads that sit BESIDE the refusals — the closest a plumbing error
		// ever gets to being mistaken for a verdict. The transaction is opened on a live context so the
		// failure is genuinely inside anchorAgreementTx and not at BeginTx.
		tx, err := s.db.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		defer func() { _ = tx.Rollback() }()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, aerr := anchorAgreementTx(ctx, tx, s)
		if aerr == nil {
			t.Skip("INCONCLUSIVE: anchorAgreementTx returned clean under a cancelled context — nothing to " +
				"classify on this driver.")
		}
		assertNotAVerdict(t, aerr)
	})

	t.Run("an envelope the store refuses", func(t *testing.T) {
		err := s.Append(context.Background(), envelope.Envelope{}) // fails Validate
		if err == nil {
			t.Fatal("INCONCLUSIVE: the store accepted a zero envelope; this case can no longer measure anything.")
		}
		assertNotAVerdict(t, err)
	})

	t.Run("and the untampered append still succeeds", func(t *testing.T) {
		// The anti-vacuity half of the whole file: if Append refused everything, every positive case above
		// would pass and the appliance would be permanently faulted.
		if err := s.Append(context.Background(), env(t, "still-fine", time.Now(), envelope.Answer)); err != nil {
			t.Fatalf("FAIL: an ordinary append onto an untampered record was refused: %v", err)
		}
		if err := s.VerifyRecord(context.Background()); err != nil {
			t.Fatalf("FAIL: the record does not attest after an ordinary append: %v", err)
		}
	})
}

func assertNotAVerdict(t *testing.T, err error) {
	t.Helper()
	if errors.Is(err, ErrRecordUnattested) {
		t.Fatalf("FAIL (24REC-P8 / 24REC-P7): an append failure that says NOTHING about the record carries\n"+
			"ErrRecordUnattested. cmd/scd publishes a record fault on that sentinel, so this error refuses\n"+
			"/v1/transparency, /v1/worthalook and all three verbs for the rest of the boot — an operator's\n"+
			"appliance taken down by a closed browser tab, on a box with no terminal.\ngot: %v", err)
	}
	if strings.Contains(err.Error(), theRefusalPrefix) {
		t.Fatalf("FAIL: an error that is not a tamper verdict READS like one (%q). Even untagged, it lands in\n"+
			"an operator's log looking like a forged record.\ngot: %v", theRefusalPrefix, err)
	}
	t.Logf("not a verdict, correctly: %v", err)
}

// dropAppendOnlyTriggers is the attacker's DDL step, and the store's own schema comment says out loud that
// it is not prevented: *"the triggers refuse UPDATE and DELETE and do not refuse INSERT … DDL is different:
// DROP TRIGGER+DELETE or DROP TABLE can still destroy the trail"*. Two of the four tamper branches above are
// only reachable this way, so a test that declined to take the disclosed route would simply not test them.
func dropAppendOnlyTriggers(t *testing.T, path string) {
	t.Helper()
	execRaw(t, path, `DROP TRIGGER IF EXISTS record_no_update`)
	execRaw(t, path, `DROP TRIGGER IF EXISTS record_no_delete`)
}

func execRaw(t *testing.T, path, stmt string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("execRaw: open %s: %v", path, err)
	}
	defer func() { _ = raw.Close() }()
	if _, err := raw.Exec(stmt); err != nil {
		t.Fatalf("execRaw %q: %v", stmt, err)
	}
}
