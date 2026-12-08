// Builder's own tests. These DECIDE NOTHING (docs/03-METHOD.md §2) — `just gates` reads gates/ only.
//
// They exist for one reason and it is the standing rule: PROVE THE CHECK BITES ON A REAL VIOLATION BEFORE
// TRUSTING ITS GREEN. The 24REC-P6 fix adds a refusal to Store.Append, and a refusal that never fires is
// indistinguishable from no refusal at all until an attacker finds out. So each test below forges the way
// the attacker forges — a raw INSERT on a SECOND connection to the same file, competently chained, no DDL,
// no product call, no key — and every one of them is paired with the untampered control that must still
// succeed. A guard is only meaningful with both directions measured (r37: vary the axis and print both).
//
// The gate that decides this is gates/record-wiring G-REC-d, which drives the real binary over the wire.
// These are the fast inner loop, not the verdict.
package knowledge

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

// forgeChainedRow inserts one row into `record` on a SEPARATE connection to the same file, chained onto the
// current tail exactly as the product would chain it. This is the whole attack: the append-only triggers
// refuse UPDATE and DELETE and do NOT refuse INSERT, and chainRow is an unkeyed SHA-256 over public columns,
// so no DDL and no secret is needed. The anchor is deliberately left alone — the attacker cannot forge its
// MAC, and 24REC-P6 is that they never needed to.
func forgeChainedRow(t *testing.T, path, id string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("forge: open raw: %v", err)
	}
	defer func() { _ = raw.Close() }()

	var seq int64
	var prev string
	if err := raw.QueryRow(`SELECT COALESCE(MAX(seq),0) FROM record`).Scan(&seq); err != nil {
		t.Fatalf("forge: read max seq: %v", err)
	}
	switch err := raw.QueryRow(`SELECT row_hash FROM record ORDER BY seq DESC LIMIT 1`).Scan(&prev); err {
	case sql.ErrNoRows:
		prev = genesisPrevHash
	case nil:
	default:
		t.Fatalf("forge: read tail: %v", err)
	}
	seq++
	timeNS := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC).UnixNano()
	data := []byte(`{"id":"` + id + `","kind":"answer","class":"measured","body":"the appliance never said this"}`)
	rowHash := chainRow(seq, id, timeNS, "answer", "measured", data, prev)
	if _, err := raw.Exec(
		`INSERT INTO record (seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		seq, id, timeNS, "answer", "measured", data, prev, rowHash); err != nil {
		t.Fatalf("forge: insert: %v — if the triggers now refuse INSERT this test is obsolete, not passing", err)
	}
}

func mkAt(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestAppendRefusesToLaunderAForgery is 24REC-P6 itself, at the unit level: forge, then append, then ask the
// verifier. Before the fix the second Append re-MAC'd the anchor over the attacker's row and VerifyRecord
// went from REFUSES back to nil — permanently.
func TestAppendRefusesToLaunderAForgery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	s := mkAt(t, path)
	ctx := context.Background()

	for _, id := range []string{"genuine-1", "genuine-2"} {
		if err := s.Append(ctx, env(t, id, time.Now(), envelope.Answer)); err != nil {
			t.Fatalf("control: appending %s: %v", id, err)
		}
	}
	if err := s.VerifyRecord(ctx); err != nil {
		t.Fatalf("control: an untampered 2-row record must attest, got: %v", err)
	}

	forgeChainedRow(t, path, "FORGED-1")

	// The verifier catches it TODAY. If this stops being true the rest of the test proves nothing.
	caught := s.VerifyRecord(ctx)
	if caught == nil {
		t.Fatal("INCONCLUSIVE: VerifyRecord attested a record carrying a forged row — the premise of 24REC-P6 " +
			"is gone and this test can no longer measure the laundering.")
	}
	t.Logf("verifier caught the forgery: %v", caught)

	// THE ASSERTION. One ordinary append is all the laundering ever needed.
	err := s.Append(ctx, env(t, "after-the-forgery", time.Now(), envelope.Answer))
	if err == nil {
		t.Fatal("FAIL (24REC-P6): Append SUCCEEDED onto a record its own verifier had just refused. That append " +
			"re-issues the anchor over the attacker's row and signs it with the mission key — the forgery is " +
			"attested from here on.")
	}
	if !strings.Contains(err.Error(), "REFUSING to extend an unattested record") {
		t.Fatalf("Append refused, but not for the record's sake — the refusal must name what it is refusing "+
			"or an unrelated failure reads as this property holding: %v", err)
	}
	t.Logf("Append refused: %v", err)

	// AND THE FAULT IS LEFT INTACT — the refusal must not have written a partial row or a fresh anchor.
	after := s.VerifyRecord(ctx)
	if after == nil {
		t.Fatal("FAIL: the record ATTESTS after the refused append — the refusal wrote something. A refusal " +
			"that repairs the evidence is worse than no refusal.")
	}
	if after.Error() != caught.Error() {
		t.Fatalf("the verifier's verdict CHANGED across the refused append:\n before: %v\n after:  %v", caught, after)
	}

	var rows int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM record`).Scan(&rows); err != nil {
		t.Fatalf("counting rows: %v", err)
	}
	if rows != 3 {
		t.Fatalf("the refused append changed the record: want 3 rows (2 genuine + 1 forged), got %d", rows)
	}
}

// TestAppendStillWorksOnAnUntamperedRecord is the anti-vacuity half. A refusal that fires on everything is
// an outage, and it would pass the test above.
func TestAppendStillWorksOnAnUntamperedRecord(t *testing.T) {
	ctx := context.Background()
	s := mkAt(t, filepath.Join(t.TempDir(), "store.db"))

	// Cold: the first append onto a store with no anchor at all must succeed and must produce a record that
	// attests. That is the path anchorAgreementTx adjudicates as "honestly cold" rather than as tamper.
	for i := 0; i < 25; i++ {
		if err := s.Append(ctx, env(t, fmt.Sprintf("row-%d", i), time.Now(), envelope.Answer)); err != nil {
			t.Fatalf("append %d onto an untampered record must succeed: %v", i, err)
		}
		if err := s.VerifyRecord(ctx); err != nil {
			t.Fatalf("record must attest after append %d: %v", i, err)
		}
	}
}

// TestAppendRefusesOnAKeyedStoreToo runs the same forgery on the STRONGEST configuration — the anchor
// HMAC-keyed by the sealed mission key. This is the configuration the prover measured, and the one where the
// laundering is most damaging: the product signs with a key the attacker provably does not have.
func TestAppendRefusesOnAKeyedStoreToo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	s := mkAt(t, path)
	ctx := context.Background()

	if err := s.InstallAnchorKey([]byte("a-mission-key-the-attacker-does-not-have")); err != nil {
		t.Fatalf("InstallAnchorKey: %v", err)
	}
	if err := s.Append(ctx, env(t, "keyed-genuine-1", time.Now(), envelope.Answer)); err != nil {
		t.Fatalf("keyed control append: %v", err)
	}
	if err := s.VerifyRecord(ctx); err != nil {
		t.Fatalf("keyed control must attest: %v", err)
	}

	forgeChainedRow(t, path, "FORGED-KEYED")

	if err := s.Append(ctx, env(t, "keyed-after", time.Now(), envelope.Answer)); err == nil {
		t.Fatal("FAIL (24REC-P6): on a MAC-KEYED store, Append re-signed a forged row into attestation.")
	} else {
		t.Logf("keyed store: Append refused: %v", err)
	}
	if err := s.VerifyRecord(ctx); err == nil {
		t.Fatal("FAIL: the keyed record attests after the forgery + refused append.")
	}
}

// TestAppendRefusesWhenTheAnchorIsMissing covers the other branch anchorAgreementTx adjudicates: rows
// present, anchor gone. Appending there would MINT an anchor over rows nothing ever attested, which reads
// clean on every later boot.
func TestAppendRefusesWhenTheAnchorIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	s := mkAt(t, path)
	ctx := context.Background()

	if err := s.Append(ctx, env(t, "before-the-drop", time.Now(), envelope.Answer)); err != nil {
		t.Fatalf("control append: %v", err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	if _, err := raw.Exec(`DELETE FROM record_anchor`); err != nil {
		t.Fatalf("drop anchor: %v", err)
	}
	_ = raw.Close()

	if err := s.Append(ctx, env(t, "after-the-drop", time.Now(), envelope.Answer)); err == nil {
		t.Fatal("FAIL: Append minted a fresh anchor over rows whose anchor had been removed.")
	} else {
		t.Logf("missing anchor: Append refused: %v", err)
	}
}
