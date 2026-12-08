package knowledge

// BUILDER MEASUREMENT — dry pass after REVIEW-r94. **IT DECIDES NOTHING** (`docs/03` §2). It is not a gate,
// it is not evidence of a fix, and no arm may cite it. It exists because `OPEN-FINDINGS.md` `24REC-P15`
// offers two discharges, names the FIRST one READ RATHER THAN RUN, and names the party who must run it:
//
//	(a) make the act exist — ⚠️ READ, NOT RUN, the builder must establish it: record_chain.go:524
//	authenticates the anchor as hmac.Equal(mac, s.anchorMAC(count, tailHash)) … in the third state
//	tail_hash+mac are UNDAMAGED (only count's stored type broke) and verifyRecord already re-derives count
//	by walking the chain (:918), so a candidate count is authenticatable against material the box already
//	holds ⇒ such a repair invents nothing and launders nothing (a real wipe/truncation yields a
//	non-matching MAC and the act refuses).
//
//	(b) stop naming it — … and that escalation must not be quietly avoided by assuming (a) works.
//
// ⭐ THE POINT OF THE FILE. (b) escalates to `24REC-Q1` and a product decision nobody has ratified, so the
// cost of (a) being wrong is paid by the wrong party two rounds later. This file drives (a) instead of
// reading it. **It does not implement it** — `gates/record-fault-...-means` does not exist, and a builder who
// implements a capability before its gate exists hands the gate the shape of what he happened to build.
//
// THE THIRD STATE, throughout, is `24REC-P11`'s: ONE `UPDATE record_anchor SET count='<non-numeric>'` on a
// quiescent file — `record_anchor` carries NO append-only trigger (`record` does), so this is the cheapest
// reach in the tree and needs no adversary model at all (bit rot and a partial write reach the same cell).
//
// WHAT IS DRIVEN vs WHAT IS INFERRED is marked at every claim. Where a control is ADVERSARIAL (M5 drops the
// append-only trigger to truncate the record) it is labelled: `RULING-H1-SCOPE-2026-08-10` (b) scopes a
// FINDING, and a negative control may be stronger than the class it defends.

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

// p15aThirdState is the cell value the prover's cheapest reach writes. Non-numeric, so SQLite's INTEGER
// AFFINITY (not a constraint — 24SPILL-P7's premise) stores it as TEXT and the `intCell` scan fails.
const p15aThirdState = "not-a-number"

// p15aSeed appends n rows through the PRODUCT'S OWN WRITER (never raw SQL) and asserts the record attests
// before anything is damaged. A measurement whose baseline was not established measures the baseline.
func p15aSeed(t *testing.T, s *Store, n int) {
	t.Helper()
	ctx := context.Background()
	for i := range n {
		if err := s.Append(ctx, env(t, fmt.Sprintf("p15a-row-%d", i), time.Now(), envelope.Answer)); err != nil {
			t.Fatalf("SETUP: append %d through the product's writer: %v", i, err)
		}
	}
	if err := s.VerifyRecord(ctx); err != nil {
		t.Fatalf("SETUP: the record must attest before any damage: %v", err)
	}
}

// p15aRawAnchor reads the anchor's three cells the way a REPAIR ACT would have to — as raw strings, so a
// count cell that is not an integer arrives instead of failing the scan. This is the "material the box
// already holds" the row's discharge (a) depends on.
func p15aRawAnchor(t *testing.T, s *Store) (countRaw, tail, mac string) {
	t.Helper()
	if err := s.db.QueryRowContext(context.Background(),
		`SELECT CAST(count AS TEXT), tail_hash, mac FROM record_anchor WHERE id = 0`).
		Scan(&countRaw, &tail, &mac); err != nil {
		t.Fatalf("raw anchor read: %v", err)
	}
	return countRaw, tail, mac
}

// p15aBreakCount is the third state, driven: one UPDATE, one cell.
func p15aBreakCount(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.db.ExecContext(context.Background(),
		`UPDATE record_anchor SET count = ? WHERE id = 0`, p15aThirdState); err != nil {
		t.Fatalf("SETUP: could not reach the third state: %v", err)
	}
}

// ─────────────────────────────────────────────────────────────────────────────────────────────────────────
// M1 + M2 + M3 — the third state, the walk's reachability inside it, and the affirmative half of (a).
// ─────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestP15a_TheCandidateCountAuthenticatesInTheThirdState(t *testing.T) {
	ctx := context.Background()
	for _, keyed := range []bool{false, true} {
		name := "unkeyed-struct-tag"
		if keyed {
			name = "keyed-hmac-tag"
		}
		t.Run(name, func(t *testing.T) {
			s := mkAt(t, filepath.Join(t.TempDir(), "store.db"))
			if keyed {
				// M8's other configuration. This is what a SEALED mission's store carries.
				if err := s.InstallAnchorKey([]byte("a-mission-key-the-operator-never-sees")); err != nil {
					t.Fatalf("InstallAnchorKey: %v", err)
				}
			}
			p15aSeed(t, s, 5)

			// The pre-damage truth, for attribution only. A REPAIR ACT MAY NOT USE THIS — it is exactly what
			// `gates/record-fault-retraction`'s harness has and the operator does not (24REC-P15's own body).
			signedCount, signedTail, signedMAC := p15aRawAnchor(t, s)
			t.Logf("pre-damage anchor: count=%s tail=%s mac=%s…", signedCount, short(signedTail), signedMAC[:16])

			// ── M1: the third state, and WHICH KIND of refusal it produces.
			p15aBreakCount(t, s)
			err := s.VerifyRecord(ctx)
			if err == nil {
				t.Fatal("M1 FAILED: the third state attests — the whole fault class is not reachable here.")
			}
			t.Logf("M1 third state, VerifyRecord verbatim:\n  %s", err.Error())

			// ── M3: is the WALK reachable inside the third state? verifyRecord walks at :904 and reads the
			// anchor at :929, so the walk should COMPLETE and only the anchor read fail. DRIVEN, not read.
			walk, werr := walkChainFrom(ctx, s.db, 0, genesisPrevHash)
			if werr != nil {
				t.Fatalf("M3 FAILED: the walk does not complete in the third state (%v) — discharge (a) "+
					"cannot derive a candidate count from material the box holds.", werr)
			}
			t.Logf("M3 the walk COMPLETES in the third state: rows=%d lastSeq=%d tail=%s",
				walk.rows, walk.lastSeq, short(walk.tail))

			// ── M2: does the derived candidate authenticate against the UNDAMAGED cells?
			_, tail, mac := p15aRawAnchor(t, s)
			if tail != signedTail || mac != signedMAC {
				t.Fatalf("M2 PREMISE FALSE: the third state damaged tail_hash or mac too (tail %q→%q, mac %q→%q). "+
					"Discharge (a)'s stated premise does not hold.", short(signedTail), short(tail), signedMAC[:16], mac[:16])
			}
			candidate := s.anchorMAC(walk.rows, tail)
			if candidate != mac {
				t.Fatalf("M2 MEASURED FALSE — DISCHARGE (a) IS NOT AVAILABLE: the walked count %d does not "+
					"authenticate against the surviving cells.\n  stored mac:    %s\n  candidate mac: %s",
					walk.rows, mac, candidate)
			}
			t.Logf("M2 MEASURED TRUE: the walked count %d authenticates against the surviving (tail_hash, mac) — "+
				"tag form %q", walk.rows, strings.SplitN(mac, ":", 2)[0])
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────────────────────────────────
// M4 — the refusal half, over the whole candidate space. A repair that authenticates cannot be steered.
// ─────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestP15a_ExactlyOneCandidateCountAuthenticates(t *testing.T) {
	s := mkAt(t, filepath.Join(t.TempDir(), "store.db"))
	p15aSeed(t, s, 5)
	p15aBreakCount(t, s)
	_, tail, mac := p15aRawAnchor(t, s)

	var accepted []int64
	for c := int64(0); c <= 12; c++ {
		if s.anchorMAC(c, tail) == mac {
			accepted = append(accepted, c)
		}
	}
	t.Logf("M4 candidates 0..12 against the surviving (tail_hash, mac): authenticated = %v", accepted)
	if len(accepted) != 1 || accepted[0] != 5 {
		t.Errorf("M4 MEASURED: the authentication does not pin the count to exactly the signed value %d "+
			"(accepted %v) — a repair act could be steered to write a count the anchor never signed.", 5, accepted)
	}
}

// ─────────────────────────────────────────────────────────────────────────────────────────────────────────
// M7 — a SECOND damage inside the same one-UPDATE reach. record_anchor carries no trigger, so `count` and
// `tail_hash` fall in one statement. (a) must refuse, not repair.
// ─────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestP15a_ASecondDamagedCellRefusesTheRepair(t *testing.T) {
	s := mkAt(t, filepath.Join(t.TempDir(), "store.db"))
	ctx := context.Background()
	p15aSeed(t, s, 5)

	if _, err := s.db.ExecContext(ctx,
		`UPDATE record_anchor SET count = ?, tail_hash = 'rot' WHERE id = 0`, p15aThirdState); err != nil {
		t.Fatalf("SETUP: %v", err)
	}
	walk, werr := walkChainFrom(ctx, s.db, 0, genesisPrevHash)
	if werr != nil {
		t.Fatalf("SETUP: the walk must still complete: %v", werr)
	}
	_, tail, mac := p15aRawAnchor(t, s)
	if s.anchorMAC(walk.rows, tail) == mac {
		t.Errorf("M7 MEASURED: the candidate authenticates over a DAMAGED tail_hash — (a) would repair a "+
			"two-cell damage as though it were the third state.")
		return
	}
	t.Logf("M7 MEASURED: with tail_hash damaged in the SAME statement, no candidate over the walked count "+
		"authenticates ⇒ the act refuses. (walked rows=%d, stored tail=%q)", walk.rows, tail)
}

// ─────────────────────────────────────────────────────────────────────────────────────────────────────────
// M5 + M6 — THE ONE THAT MATTERS. Two candidate repairs, driven on BOTH states.
//
//	R1 = AUTHENTICATE, THEN RESTORE THE CELL'S TYPE.  Write the walked count back as an INTEGER only if
//	     anchorMAC(walked, storedTail) == storedMAC. Never touches the mac.
//	R2 = THE NAIVE RE-DERIVE-AND-RE-SIGN. Write the walked count AND re-compute the mac over it — which is
//	     `updateAnchorTx`'s own shape, i.e. the code a repair author would copy from the product itself.
//
// ⚠️ THE TRUNCATED STATE HERE IS ADVERSARIAL BY CONSTRUCTION: the append-only trigger is DROPPED so rows can
// be deleted. That is out of RULING-H1-SCOPE (b) as a FINDING and deliberate as a CONTROL — it is the
// canonical WIPE/TRUNCATION member `record_chain.go:958` names, and a refusal measured against a stronger
// attacker than the class needs is a stronger refusal.
// ─────────────────────────────────────────────────────────────────────────────────────────────────────────

// p15aRepairR1 is discharge (a) as the row describes it. Returns whether it acted.
func p15aRepairR1(t *testing.T, s *Store) (acted bool, why string) {
	t.Helper()
	ctx := context.Background()
	walk, werr := walkChainFrom(ctx, s.db, 0, genesisPrevHash)
	if werr != nil {
		return false, fmt.Sprintf("the record cannot be walked: %v", werr)
	}
	_, tail, mac := p15aRawAnchor(t, s)
	if s.anchorMAC(walk.rows, tail) != mac {
		return false, fmt.Sprintf("the candidate count %d does not authenticate against the surviving anchor", walk.rows)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE record_anchor SET count = ? WHERE id = 0`, walk.rows); err != nil {
		t.Fatalf("R1 write: %v", err)
	}
	return true, fmt.Sprintf("wrote count=%d as an INTEGER; mac untouched", walk.rows)
}

// p15aRepairR2 is the naive repair: derive and RE-SIGN. It always acts.
func p15aRepairR2(t *testing.T, s *Store) (acted bool, why string) {
	t.Helper()
	ctx := context.Background()
	walk, werr := walkChainFrom(ctx, s.db, 0, genesisPrevHash)
	if werr != nil {
		return false, fmt.Sprintf("the record cannot be walked: %v", werr)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE record_anchor SET count = ?, tail_hash = ?, mac = ? WHERE id = 0`,
		walk.rows, walk.tail, s.anchorMAC(walk.rows, walk.tail)); err != nil {
		t.Fatalf("R2 write: %v", err)
	}
	return true, fmt.Sprintf("wrote count=%d, tail=%s AND re-signed the mac", walk.rows, short(walk.tail))
}

// p15aTruncate deletes the newest rows. ADVERSARIAL: it drops the append-only trigger to do it.
func p15aTruncate(t *testing.T, s *Store, keepUpToSeq int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM record WHERE seq > ?`, keepUpToSeq); err == nil {
		t.Fatal("SETUP INVARIANT BROKEN: a raw DELETE on `record` SUCCEEDED — the append-only trigger is gone.")
	}
	if _, err := s.db.ExecContext(ctx, `DROP TRIGGER record_no_delete`); err != nil {
		t.Fatalf("SETUP: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM record WHERE seq > ?`, keepUpToSeq); err != nil {
		t.Fatalf("SETUP: %v", err)
	}
}

func TestP15a_TheTwoRepairsAgreeOnTheThirdStateAndDisagreeOnATruncation(t *testing.T) {
	ctx := context.Background()
	type repair struct {
		name string
		run  func(*testing.T, *Store) (bool, string)
	}
	repairs := []repair{{"R1-authenticate-then-restore-the-type", p15aRepairR1}, {"R2-re-derive-and-re-sign", p15aRepairR2}}

	// THE MEASURED MATRIX, asserted rather than reported, so that this file stays GREEN in a tree where a red
	// test is a signal and a permanently-red one is noise — and so that any future change to any cell of it
	// SHOWS UP as a failure. R2's laundering is EXPECTED HERE: R2 is a candidate repair THIS PROBE INVENTED to
	// be the naive one, copied from `updateAnchorTx`'s own shape. It is not a defect in shipped product code —
	// no such repair exists yet, which is `24REC-P15` — it is the measured reason the gate for (a) must
	// discriminate between two repairs that a green "did the surface come back?" arm cannot tell apart.
	type expect struct{ acted, attestsAfter bool }
	matrix := map[string]expect{
		"third/R1-authenticate-then-restore-the-type": {acted: true, attestsAfter: true},
		"third/R2-re-derive-and-re-sign":              {acted: true, attestsAfter: true},
		"trunc/R1-authenticate-then-restore-the-type": {acted: false, attestsAfter: false},
		"trunc/R2-re-derive-and-re-sign":              {acted: true, attestsAfter: true}, // ⭐ LAUNDERS
	}

	for _, truncated := range []bool{false, true} {
		state, key := "THE-THIRD-STATE-only-the-count-cell", "third"
		if truncated {
			state, key = "TRUNCATED-then-the-count-cell (2 of 5 rows deleted)", "trunc"
		}
		for _, r := range repairs {
			want := matrix[key+"/"+r.name]
			t.Run(state+"/"+r.name, func(t *testing.T) {
				s := mkAt(t, filepath.Join(t.TempDir(), "store.db"))
				p15aSeed(t, s, 5)
				if truncated {
					p15aTruncate(t, s, 3)
				}
				p15aBreakCount(t, s)

				if err := s.VerifyRecord(ctx); err == nil {
					t.Fatal("SETUP: the damaged state attests — nothing to repair.")
				} else {
					t.Logf("before: VerifyRecord REFUSES: %s", err.Error())
				}

				acted, why := r.run(t, s)
				after := s.VerifyRecord(ctx)
				verdict := "REFUSES"
				if after == nil {
					verdict = "ATTESTS"
				}
				t.Logf("act: acted=%v (%s)\nafter: VerifyRecord %s", acted, why, verdict)
				if after != nil {
					t.Logf("  after, verbatim: %s", after.Error())
				}

				if acted != want.acted || (after == nil) != want.attestsAfter {
					t.Errorf("THE MATRIX MOVED — re-read this file's conclusions before trusting them: "+
						"want acted=%v attests=%v, measured acted=%v attests=%v",
						want.acted, want.attestsAfter, acted, after == nil)
					return
				}
				switch {
				case truncated && want.attestsAfter:
					t.Logf("⭐ MEASURED — LAUNDERS (expected of R2, and the reason the gate must discriminate): "+
						"%s took a record with 2 rows DELETED and made it ATTEST. The removal is now "+
						"permanently invisible and the surface returns 200.", r.name)
				case truncated:
					t.Logf("⭐ MEASURED — REFUSES on the truncation, which is exactly what discharge (a) claims "+
						"of itself. ⚠️ AND THE SENTENCE THE OPERATOR THEN READS IS THE UNCHANGED "+
						"'COULD NOT BE READ' — the refusal is silent about WHY, see the report's HOLE 3.")
				default:
					t.Logf("MEASURED: acted in the third state and the record attests again — this act IS "+
						"effective on the fault class `24REC-P15` is about.")
				}
			})
		}
	}
}

// ─────────────────────────────────────────────────────────────────────────────────────────────────────────
// M9 — CAN THE ACT'S OWN INVOCATION GET A HANDLE? The ratified precedent (`cmd/scd/repair.go`,
// `gates/seal-repair` §3.5) delivers a repair as a SEPARATE ONE-SHOT INVOCATION of the binary — so the act
// must OPEN a store that is already in the fault state, from cold, and on a keyed mission it must
// `InstallAnchorKey` first. That method's own doc says it "reads record_keyed and record_anchor on EVERY OPEN
// OF EVERY KEYED STORE" — i.e. the repair's first act is a read of the very cell that is damaged.
//
// ⚠️ THIS IS PROVER 124's LAW IN A NEW PLACE: the artefact that arms the remedy, when damaged, can disarm the
// remedy. Driven, because reading it wrong is how (a) gets gated and then found unbuildable.
// ─────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestP15a_TheRepairsOwnInvocationCanOpenTheDamagedStore(t *testing.T) {
	ctx := context.Background()
	for _, keyed := range []bool{false, true} {
		name := "unkeyed"
		if keyed {
			name = "keyed-InstallAnchorKey-on-a-damaged-anchor"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "store.db")
			key := []byte("a-mission-key-the-operator-never-sees")

			// The box's own lifetime: open, key, append, damage, CLOSE.
			first := mkAt(t, path)
			if keyed {
				if err := first.InstallAnchorKey(key); err != nil {
					t.Fatalf("InstallAnchorKey: %v", err)
				}
			}
			p15aSeed(t, first, 4)
			p15aBreakCount(t, first)
			if err := first.Close(); err != nil {
				t.Fatalf("close the box's store: %v", err)
			}

			// The repair invocation's own lifetime: COLD OPEN of a store already in the fault state.
			second, err := Open(path)
			if err != nil {
				t.Fatalf("M9 MEASURED — (a) IS NOT DELIVERABLE AS A ONE-SHOT: a cold Open of the damaged "+
					"store fails: %v", err)
			}
			t.Cleanup(func() { _ = second.Close() })
			t.Logf("M9 cold Open of the damaged store: OK")
			if keyed {
				if err := second.InstallAnchorKey(key); err != nil {
					t.Fatalf("M9 MEASURED — THE REMEDY IS DISARMED BY THE DAMAGE IT REPAIRS: "+
						"InstallAnchorKey on the damaged anchor fails, so a keyed repair invocation cannot "+
						"even reach the point of computing a candidate: %v", err)
				}
				t.Logf("M9 InstallAnchorKey on the DAMAGED anchor: OK (ensureKeyedGenesis returns early on "+
					"the record_keyed marker, so it never reads the broken cell)")
			}
			if err := second.VerifyRecord(ctx); err == nil {
				t.Fatal("M9 SETUP: the reopened store attests — the damage did not survive the close.")
			}
			acted, why := p15aRepairR1(t, second)
			if !acted {
				t.Fatalf("M9 MEASURED: R1 refuses on a state it should repair (%s)", why)
			}
			if err := second.VerifyRecord(ctx); err != nil {
				t.Fatalf("M9 MEASURED: R1 acted from a cold invocation and the record still does not "+
					"attest: %v", err)
			}
			t.Logf("M9 MEASURED — DELIVERABLE: a COLD, SEPARATE invocation repaired the state and the record "+
				"attests again (%s)", why)
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────────────────────────────────
// M8 — the configuration axis (REPORT-24REC-P16 HOLE 3; REVIEW-r94 §4 "still ungraded, unowned"). What is
// (a)'s refusal WORTH? It is worth whatever the tag is, and the tag is a function of how the box was booted.
// ─────────────────────────────────────────────────────────────────────────────────────────────────────────

func TestP15a_TheTagFormIsAFunctionOfTheBoxConfiguration(t *testing.T) {
	unkeyed := mkAt(t, filepath.Join(t.TempDir(), "store.db"))
	p15aSeed(t, unkeyed, 3)
	_, _, macU := p15aRawAnchor(t, unkeyed)

	keyed := mkAt(t, filepath.Join(t.TempDir(), "store.db"))
	if err := keyed.InstallAnchorKey([]byte("a-mission-key-the-operator-never-sees")); err != nil {
		t.Fatalf("InstallAnchorKey: %v", err)
	}
	p15aSeed(t, keyed, 3)
	_, tailK, macK := p15aRawAnchor(t, keyed)

	t.Logf("M8 unkeyed (`scd --run-dir` — the box EVERY record-fault arm boots): mac = %s", macU)
	t.Logf("M8 keyed   (a sealed mission's store):                              mac = %s", macK)

	if !strings.HasPrefix(macU, "struct:") || !strings.HasPrefix(macK, "hmac:") {
		t.Errorf("M8 MEASURED: the tag forms are not what anchorMAC's own doc says (%q / %q).", macU, macK)
	}

	// ⭐ The half that decides what (a) may claim: on the unkeyed store the tag is recomputable by ANYONE who
	// can write the cell, so the same one-UPDATE reach that produces the third state can also produce a
	// FORGED anchor that (a) would authenticate. Driven, not argued.
	forged := unkeyed.anchorMAC(99, tailK)
	if _, err := unkeyed.db.ExecContext(context.Background(),
		`UPDATE record_anchor SET count = 99, tail_hash = ?, mac = ? WHERE id = 0`, tailK, forged); err != nil {
		t.Fatalf("M8 forge: %v", err)
	}
	_, _, after := p15aRawAnchor(t, unkeyed)
	t.Logf("M8 an anchor forged with the STRUCTURAL tag, written by the same reach that breaks the count "+
		"cell: mac = %s (accepted by anchorMAC: %v)", after, unkeyed.anchorMAC(99, tailK) == after)
}
