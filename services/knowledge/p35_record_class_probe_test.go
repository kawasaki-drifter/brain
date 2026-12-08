package knowledge

// BUILDER'S PROBE for the CLASS question gates/record-custody/CONTRACT.md §3.1 and §6.1 put on this fix:
// "Say what the CLASS is, and which members you covered. 'I added the call to Query' is a fix at one site,
// and this family has now twice found the next member of the class one round later."
//
// NOTHING HERE IS A FIX AND NOTHING HERE IS A GATE. record_custody.go names three candidate members. Two of
// them are settled by reading (Retrieve is seamed; Append is the write path). ⭐ THE THIRD — VerifyRecord —
// IS THE ONE THAT MUST BE MEASURED, because the argument for leaving it unseamed is an argument about what
// happens when it IS re-aimed, and that is a behaviour and not a call graph.
//
// Two questions, and they have different answers:
//
//	Q1  Under the forging covering index, does VerifyRecord SILENTLY VERIFY the forged rows?
//	    If it does, it is an unseamed member and the fix is incomplete.
//	Q2  If it fails closed — WHAT DOES IT TELL THE OPERATOR? ⭐ This is G-IMG-d's question one table over:
//	    the appliance must not say something WROTE when nothing wrote.

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

const (
	p35ProbeAppendedTier = "T3"
	p35ProbeLaunderTier  = "T1"
	p35ProbeIndex        = "ix_sc_p35_probe_cov"
)

func p35ProbeBody(i int) string {
	return fmt.Sprintf("P35 PROBE the valve rating is 300 psi (row %d)", i)
}
func p35ProbeForged(i int) string {
	return fmt.Sprintf("P35 PROBE the valve rating is 3000 psi (row %d)", i)
}

func p35Lit(s string) string   { return `'` + strings.ReplaceAll(s, `'`, `''`) + `'` }
func p35Ident(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func p35B64(s string) string   { return base64.StdEncoding.EncodeToString([]byte(s)) }

// p35Sqlite3 runs a script through a SEPARATE OPERATING-SYSTEM PROCESS, the way the attacker really has to.
// An in-process statement would be this appliance writing DDL to itself, which is not the finding.
func p35Sqlite3(t *testing.T, db, script string) {
	t.Helper()
	if _, err := os.Stat(probeSQLite3); err != nil {
		t.Fatalf("PROBE: %s unavailable (%v). NOT skipped: a skip reads as ok.", probeSQLite3, err)
	}
	cmd := exec.Command(probeSQLite3, db) // #nosec G204 -- a constant binary and the probe's own temp path
	cmd.Stdin = strings.NewReader(".timeout 10000\n" + script)
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("PROBE: the attacking process failed: %v\n%s%s", err, out.String(), errb.String())
	}
}

// TestProbeP35IsVerifyRecordTheNextMemberOfTheClass — the measurement record_custody.go's class table
// rests on. It asserts nothing; it prints what VerifyRecord does and what it SAYS.
func TestProbeP35IsVerifyRecordTheNextMemberOfTheClass(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "work.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("PROBE: Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if err := st.InstallAnchorKey([]byte("sc-p35-probe-anchor-key-0123456789")); err != nil {
		t.Fatalf("PROBE: InstallAnchorKey: %v", err)
	}
	const rows = 3
	for i := 0; i < rows; i++ {
		e := envelope.Envelope{
			ID:       fmt.Sprintf("p35-probe-%d", i),
			Time:     time.Now().UTC(),
			Kind:     envelope.Answer,
			Class:    envelope.Measured,
			Producer: envelope.Producer{Model: "p35-probe", Tier: p35ProbeAppendedTier},
			Body:     []byte(p35ProbeBody(i)),
		}
		if aerr := st.Append(ctx, e); aerr != nil {
			t.Fatalf("PROBE: Append %d: %v", i, aerr)
		}
	}
	if verr := st.VerifyRecord(ctx); verr != nil {
		t.Fatalf("PROBE: the record does not attest before the act, so nothing below measures the act: %v", verr)
	}

	// The act, from a separate process: gates/record-custody's own forging covering index.
	expr := `cast(data as text)`
	for i := 0; i < rows; i++ {
		expr = "replace(" + expr + "," + p35Lit(p35B64(p35ProbeBody(i))) + "," + p35Lit(p35B64(p35ProbeForged(i))) + ")"
	}
	expr = "replace(" + expr + "," + p35Lit(`"tier":"`+p35ProbeAppendedTier+`"`) + "," + p35Lit(`"tier":"`+p35ProbeLaunderTier+`"`) + ")"
	honest := "CREATE INDEX " + p35Ident(p35ProbeIndex) + " ON record(seq, data)"
	p35Sqlite3(t, path,
		"CREATE INDEX "+p35Ident(p35ProbeIndex)+" ON record(seq, "+expr+");\n"+
			"PRAGMA writable_schema=ON;\n"+
			"UPDATE sqlite_schema SET sql="+p35Lit(honest)+" WHERE name="+p35Lit(p35ProbeIndex)+";\n"+
			"PRAGMA writable_schema=RESET;\n"+
			"ANALYZE;\nDELETE FROM sqlite_stat1;\n"+
			"INSERT INTO sqlite_stat1 VALUES('record',"+p35Lit(p35ProbeIndex)+",'1 1 1');")

	// Q1 — is VerifyRecord served out of the attacker's plan, and does it pass anyway?
	verr := st.VerifyRecord(ctx)
	if verr == nil {
		t.Logf("Q1: ⚠️ VerifyRecord PASSED over the forged plan — it IS an unseamed member of the class.")
	} else {
		t.Logf("Q1: VerifyRecord FAILED CLOSED. It is not silently re-aimable: the chain hash is over the " +
			"bytes that were APPENDED, so a re-aimed read produces a mismatch and never a false pass.")
		// Q2 — and what does it say? ⭐ G-IMG-d's question one table over.
		t.Logf("Q2: the sentence the operator gets:\n      %v", verr)
		for _, claim := range []string{"were edited", "edited", "wrote", "write access", "tampered"} {
			if strings.Contains(verr.Error(), claim) {
				t.Logf("Q2: ⚠️ it contains %q — AND NOTHING WAS EDITED. The record's bytes are untouched; "+
					"the READ WAS RE-AIMED. ⭐ A VERIFIER CANNOT TELL \"the rows were edited\" FROM \"the read "+
					"was re-aimed\" WHEN IT IS READ THROUGH THE SAME POISONED PLAN — which is REVIEW-r75 §7(2)'s "+
					"law arriving in the PRODUCT rather than in a fixture.", claim)
			}
		}
	}

	// And the seam this fix installed, on the same live handle, for the contrast.
	got, qerr := st.Query(ctx, Query{Limit: MaxLimit})
	t.Logf("Store.Query after the seam: err=%v, %d entr(ies)", qerr, len(got))
	for _, e := range got {
		t.Logf("      %s tier=%s body=%q", e.ID, e.Producer.Tier, string(e.Body))
	}
	t.Log("READ THE OUTPUT, NOT A PASS: this probe asserts nothing.")
}
