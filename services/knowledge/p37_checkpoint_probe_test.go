package knowledge

// BUILDER'S PROBE for OPEN-FINDINGS 24SPILL-P37 (prover pass 105 §1), gated by gates/seal-image.
//
// NOTHING HERE IS A FIX AND NOTHING HERE IS A GATE. It answers the one question the whole shape of the
// P37 fix turns on and which nothing in this tree has ever asked, because gates/seal-image/CONTRACT.md
// §3.2 states the requirement ("THE CHECKPOINT MUST BE ASKED FOR, NOT INHERITED") and §3.5 forbids the
// obvious way to satisfy it ("A WAIT IS NOT A REMEDY"):
//
//	  can the product's OWN live handle still fold its WAL in while a second process holds an idle
//	  sqlite connection to the same file?
//
// If it CAN, the fix is one explicit statement whose status is read. If it CANNOT, an explicit
// checkpoint is a wait or a failure, and the fix has to materialise a recovered serialization instead.
// The contract permits both and grades neither (§3.2: "the arms assert the EFFECT and not this
// mechanism"), so the choice is a measurement, not a preference.
//
// The holder is a SEPARATE OPERATING-SYSTEM PROCESS driven exactly the way gates/seal-image drives it
// (`/usr/bin/sqlite3`, `.once` to a ready file, one SELECT, then idle). An in-process second connection
// would be a different measurement: the whole precondition is a connection this product's own Close
// cannot see.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

const probeSQLite3 = "/usr/bin/sqlite3"

// probeHolder is gates/seal-image's holdSQLiteConnection, reproduced here because a probe that shares
// the gate's fixture would be measuring the gate rather than the product.
func startProbeHolder(t *testing.T, dbPath string) func() {
	t.Helper()
	if _, err := os.Stat(probeSQLite3); err != nil {
		t.Fatalf("PROBE: %s is unavailable (%v) — the precondition of 24SPILL-P37 is a SEPARATE PROCESS's "+
			"sqlite connection and cannot be simulated in this one. NOT skipped: a skip reads as ok.", probeSQLite3, err)
	}
	ready := filepath.Join(t.TempDir(), "holder.ready")
	cmd := exec.Command(probeSQLite3, dbPath) // #nosec G204 -- a constant path and the probe's own temp file
	in, perr := cmd.StdinPipe()
	if perr != nil {
		t.Fatalf("PROBE: stdin pipe: %v", perr)
	}
	var errb strings.Builder
	cmd.Stderr = &errb
	if serr := cmd.Start(); serr != nil {
		t.Fatalf("PROBE: starting the holder: %v", serr)
	}
	stop := func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
	t.Cleanup(stop)

	if _, werr := fmt.Fprintf(in, ".timeout 10000\n.once '%s'\nSELECT count(*) FROM record;\n", ready); werr != nil {
		t.Fatalf("PROBE: driving the holder: %v", werr)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		if b, rerr := os.ReadFile(ready); rerr == nil && strings.TrimSpace(string(b)) != "" {
			t.Logf("  the holder is connected to %s and answers %q record row(s); it is now idle and will not write.",
				dbPath, strings.TrimSpace(string(b)))
			return stop
		}
		if time.Now().After(deadline) {
			t.Fatalf("PROBE: the holder never connected (stderr %q) — a probe whose precondition did not land "+
				"measures nothing.", errb.String())
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// probeStore builds a store the product's own way and appends n rows through the product's own writer,
// so whatever is in the WAL got there the way a mission's rows really get there.
func probeStore(t *testing.T, dir string, n int) (*Store, string) {
	t.Helper()
	path := filepath.Join(dir, "work.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("PROBE: Open: %v", err)
	}
	if err := st.InstallAnchorKey([]byte("sc-p37-probe-anchor-key-0123456789")); err != nil {
		t.Fatalf("PROBE: InstallAnchorKey: %v", err)
	}
	for i := 0; i < n; i++ {
		e := envelope.Envelope{
			ID:       fmt.Sprintf("p37-probe-%d", i),
			Time:     time.Now().UTC(),
			Kind:     envelope.Answer,
			Class:    envelope.Measured,
			Body:     []byte(fmt.Sprintf("P37 PROBE GROUND TRUTH row %d", i)),
			Producer: envelope.Producer{Model: "p37-probe", Tier: "T3"},
		}
		if err := st.Append(context.Background(), e); err != nil {
			t.Fatalf("PROBE: Append %d: %v", i, err)
		}
	}
	return st, path
}

func sidecar(path, suffix string) string {
	fi, err := os.Stat(path + suffix)
	if err != nil {
		if os.IsNotExist(err) {
			return "ABSENT"
		}
		return "?" + err.Error()
	}
	return fmt.Sprintf("%d B", fi.Size())
}

func describeSidecars(path string) string {
	return fmt.Sprintf("main %s  -wal %s  -shm %s", sidecar(path, ""), sidecar(path, "-wal"), sidecar(path, "-shm"))
}

// rowsInImageOnly counts record rows visible in the MAIN FILE ALONE — the bytes Seal() actually reads.
// It copies the main file to a fresh path with no sidecars beside it, which is exactly the state
// os.ReadFile + Encrypt + the next boot's OpenSealed produces.
func rowsInImageOnly(t *testing.T, path string) (int, error) {
	t.Helper()
	pt, err := os.ReadFile(path) // #nosec G304 -- the probe's own temp path
	if err != nil {
		return 0, err
	}
	tmp := filepath.Join(t.TempDir(), "image-only.db")
	if err := os.WriteFile(tmp, pt, 0o600); err != nil {
		return 0, err
	}
	st, oerr := Open(tmp)
	if oerr != nil {
		return 0, oerr
	}
	defer func() { _ = st.Close() }()
	got, qerr := st.Query(context.Background(), Query{Limit: MaxLimit})
	if qerr != nil {
		return 0, qerr
	}
	return len(got), nil
}

// TestProbeP37Q1CanTheLiveHandleStillFoldTheWalIn — 🚨 THE QUESTION THE FIX'S SHAPE TURNS ON.
//
// Two identical stores. In one, a second process holds an idle sqlite connection. In BOTH, the product's
// own handle asks for PRAGMA wal_checkpoint(TRUNCATE) and READS THE STATUS, then closes. The probe then
// reports what the main file alone carries — which is what Seal() would have encrypted.
func TestProbeP37Q1CanTheLiveHandleStillFoldTheWalIn(t *testing.T) {
	for _, held := range []bool{false, true} {
		name := "nobody"
		if held {
			name = "an idle sqlite connection from another process"
		}
		t.Run(name, func(t *testing.T) {
			st, path := probeStore(t, t.TempDir(), 3)

			if held {
				startProbeHolder(t, path)
			}
			t.Logf("  before the checkpoint: %s", describeSidecars(path))

			var busy, log, ckpt int64
			row := st.db.QueryRowContext(context.Background(), `PRAGMA wal_checkpoint(TRUNCATE)`)
			cerr := row.Scan(&busy, &log, &ckpt)
			t.Logf("  PRAGMA wal_checkpoint(TRUNCATE) → busy=%d log=%d ckpt=%d err=%v", busy, log, ckpt, cerr)
			t.Logf("  after  the checkpoint: %s", describeSidecars(path))

			// What the bytes carry BEFORE the close — Seal reads them after the close, but the fix has to
			// know whether the checkpoint alone was enough.
			if n, err := rowsInImageOnly(t, path); err != nil {
				t.Logf("  the main file ALONE, after the checkpoint and before the close: UNREADABLE: %v", err)
			} else {
				t.Logf("  the main file ALONE, after the checkpoint and before the close: %d of 3 record rows", n)
			}

			if err := st.Close(); err != nil {
				t.Logf("  Store.Close: %v", err)
			} else {
				t.Logf("  Store.Close returned <nil>.")
			}
			t.Logf("  after  Store.Close:    %s", describeSidecars(path))
			if n, err := rowsInImageOnly(t, path); err != nil {
				t.Logf("  the main file ALONE, after the close: UNREADABLE: %v", err)
			} else {
				t.Logf("  the main file ALONE, after the close: %d of 3 record rows  ← THIS IS WHAT Seal() ENCRYPTS", n)
			}
		})
	}
	t.Log("READ THE NUMBERS, NOT A PASS: this probe asserts nothing.")
}

// TestProbeP37Q2WhatTheProductsOwnCloseLeavesBehind — gates/seal-image/CONTRACT.md §6.4, and it is a
// REVIEWER OBLIGATION ON ME: the reviewer measured /usr/bin/sqlite3's close (zero-length -wal survives),
// the dry pass measured the modernc driver removing both. Neither is the product's own close WITH A
// HOLDER PRESENT, which is the only case the fix acts on.
//
// NO CHECKPOINT IS ASKED FOR HERE. This is HEAD's behaviour, measured.
func TestProbeP37Q2WhatTheProductsOwnCloseLeavesBehind(t *testing.T) {
	for _, held := range []bool{false, true} {
		name := "honest close"
		if held {
			name = "close with an idle sqlite connection held"
		}
		t.Run(name, func(t *testing.T) {
			st, path := probeStore(t, t.TempDir(), 3)
			if held {
				startProbeHolder(t, path)
			}
			t.Logf("  before Close: %s", describeSidecars(path))
			if err := st.Close(); err != nil {
				t.Logf("  Store.Close: %v", err)
			} else {
				t.Logf("  Store.Close returned <nil>   ← the value five gated units assert on")
			}
			for _, d := range []time.Duration{0, 50 * time.Millisecond, 500 * time.Millisecond} {
				time.Sleep(d)
				t.Logf("  t+%-6s %s", d, describeSidecars(path))
			}
			if n, err := rowsInImageOnly(t, path); err != nil {
				t.Logf("  the main file ALONE: UNREADABLE: %v", err)
			} else {
				t.Logf("  the main file ALONE: %d of 3 record rows  ← THIS IS WHAT Seal() ENCRYPTS", n)
			}
		})
	}
	t.Log("READ THE NUMBERS, NOT A PASS: this probe asserts nothing.")
}

// TestProbeP37Q3TheHARDERHolder — 🚨 the case Q1 does NOT cover, and the one the fix's discriminator has
// to be right about. Q1's holder is idle in autocommit: it holds no read lock, so TRUNCATE takes the
// exclusive lock and everything works. A holder sitting inside an OPEN READ TRANSACTION is different —
// it pins a snapshot, and a TRUNCATE cannot reset a WAL somebody is still reading.
//
// Three things are measured, because they can disagree and the fix must key on the right one:
//
//	busy   — could the checkpoint get the lock it wanted
//	log    — how many frames are STILL in the WAL afterwards
//	rows   — ⭐ WHAT THE MAIN FILE ALONE CARRIES, which is the only thing Seal() actually encrypts
//
// A checkpoint can report busy=1 and STILL have copied every frame into the main file. If it does, then
// "busy" is the WRONG discriminator and "log" is the right one — and if even `log` can be non-zero over a
// complete main file, then neither is, and the fix has to materialise instead.
func TestProbeP37Q3TheHarderHolder(t *testing.T) {
	st, path := probeStore(t, t.TempDir(), 3)

	if _, err := os.Stat(probeSQLite3); err != nil {
		t.Fatalf("PROBE: %s unavailable (%v). NOT skipped: a skip reads as ok.", probeSQLite3, err)
	}
	ready := filepath.Join(t.TempDir(), "txn.ready")
	cmd := exec.Command(probeSQLite3, path) // #nosec G204 -- a constant binary and the probe's own temp path
	in, perr := cmd.StdinPipe()
	if perr != nil {
		t.Fatalf("PROBE: stdin pipe: %v", perr)
	}
	var errb strings.Builder
	cmd.Stderr = &errb
	if serr := cmd.Start(); serr != nil {
		t.Fatalf("PROBE: starting the holder: %v", serr)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	// BEGIN, then a read — the transaction stays open and the snapshot stays pinned.
	if _, werr := fmt.Fprintf(in, ".timeout 10000\nBEGIN;\n.once '%s'\nSELECT count(*) FROM record;\n", ready); werr != nil {
		t.Fatalf("PROBE: driving the holder: %v", werr)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		if b, rerr := os.ReadFile(ready); rerr == nil && strings.TrimSpace(string(b)) != "" {
			t.Logf("  the holder is INSIDE AN OPEN READ TRANSACTION and sees %q record row(s).", strings.TrimSpace(string(b)))
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("PROBE: the holder never opened its transaction (stderr %q).", errb.String())
		}
		time.Sleep(25 * time.Millisecond)
	}

	t.Logf("  before the checkpoint: %s", describeSidecars(path))
	for _, mode := range []string{"TRUNCATE", "FULL", "PASSIVE"} {
		var busy, log, ckpt int64
		cerr := st.db.QueryRowContext(context.Background(), `PRAGMA wal_checkpoint(`+mode+`)`).Scan(&busy, &log, &ckpt)
		n, rerr := rowsInImageOnly(t, path)
		t.Logf("  PRAGMA wal_checkpoint(%-8s) → busy=%d log=%d ckpt=%d err=%v | main file ALONE: %d of 3 rows (%v) | %s",
			mode, busy, log, ckpt, cerr, n, rerr, describeSidecars(path))
	}

	// AND THE FALLBACK: a recovered serialization, which needs no checkpoint lock at all.
	// gates/seal-image/CONTRACT.md §3.2 names it as equally sound; this is whether it WORKS here.
	recovered := path + "-recovered"
	start := time.Now()
	_, verr := st.db.ExecContext(context.Background(), `VACUUM INTO '`+recovered+`'`)
	took := time.Since(start)
	if verr != nil {
		t.Logf("  VACUUM INTO (the fallback): FAILED after %v: %v", took, verr)
	} else {
		n, rerr := rowsInImageOnly(t, recovered)
		t.Logf("  VACUUM INTO (the fallback): %v, %s → %d of 3 rows (%v)", took, describeSidecars(recovered), n, rerr)
	}
	t.Log("READ THE NUMBERS, NOT A PASS: this probe asserts nothing.")
}

// TestProbeP37Q4TheReaderThatArrivedFIRST — 🚨 the case that actually loses rows, and the reason the
// discriminator cannot be `busy` and cannot be `log`.
//
// Q3's holder opened its read transaction AFTER the mission had written. sqlite could therefore copy every
// frame (ckpt == log) and only the WAL *reset* was refused. Reverse the order — the reader pins a snapshot
// FIRST, the mission then appends — and the checkpoint may only copy up to the oldest reader's mark. That is
// ckpt < log, and the frames past it are the session's work.
//
// ⭐ THE ONLY HONEST DISCRIMINATOR IS ckpt == log: "every frame that was in the write-ahead log is now in
// the file I am about to seal". busy is about a LOCK and log is about the WAL's LENGTH; neither is about
// whether the image is whole.
func TestProbeP37Q4TheReaderThatArrivedFirst(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "work.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("PROBE: Open: %v", err)
	}
	if err := st.InstallAnchorKey([]byte("sc-p37-probe-anchor-key-0123456789")); err != nil {
		t.Fatalf("PROBE: InstallAnchorKey: %v", err)
	}
	appendRows := func(from, n int) {
		for i := from; i < from+n; i++ {
			e := envelope.Envelope{
				ID: fmt.Sprintf("p37-probe-%d", i), Time: time.Now().UTC(),
				Kind: envelope.Answer, Class: envelope.Measured,
				Producer: envelope.Producer{Model: "p37-probe", Tier: "T3"},
				Body:     []byte(fmt.Sprintf("P37 PROBE GROUND TRUTH row %d", i)),
			}
			if aerr := st.Append(context.Background(), e); aerr != nil {
				t.Fatalf("PROBE: Append %d: %v", i, aerr)
			}
		}
	}
	appendRows(0, 1) // one row so the holder has something to count

	// THE READER PINS ITS SNAPSHOT FIRST.
	ready := filepath.Join(t.TempDir(), "txn.ready")
	cmd := exec.Command(probeSQLite3, path) // #nosec G204 -- a constant binary and the probe's own temp path
	in, perr := cmd.StdinPipe()
	if perr != nil {
		t.Fatalf("PROBE: stdin pipe: %v", perr)
	}
	if serr := cmd.Start(); serr != nil {
		t.Fatalf("PROBE: starting the holder: %v", serr)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	if _, werr := fmt.Fprintf(in, ".timeout 10000\nBEGIN;\n.once '%s'\nSELECT count(*) FROM record;\n", ready); werr != nil {
		t.Fatalf("PROBE: driving the holder: %v", werr)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		if b, rerr := os.ReadFile(ready); rerr == nil && strings.TrimSpace(string(b)) != "" {
			t.Logf("  the holder pinned its snapshot at %q record row(s) BEFORE the mission did its work.",
				strings.TrimSpace(string(b)))
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("PROBE: the holder never pinned a snapshot.")
		}
		time.Sleep(25 * time.Millisecond)
	}

	// … AND ONLY THEN DOES THE MISSION DO ITS WORK.
	appendRows(1, 3)
	t.Logf("  4 rows appended in total. before the checkpoint: %s", describeSidecars(path))

	var busy, log, ckpt int64
	cerr := st.db.QueryRowContext(context.Background(), `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &log, &ckpt)
	n, rerr := rowsInImageOnly(t, path)
	t.Logf("  PRAGMA wal_checkpoint(TRUNCATE) → busy=%d log=%d ckpt=%d err=%v", busy, log, ckpt, cerr)
	t.Logf("  the main file ALONE: %d of 4 rows (%v)   ← THIS IS WHAT Seal() WOULD ENCRYPT", n, rerr)
	t.Logf("  discriminators: busy==0 says %v | log==0 says %v | ⭐ ckpt==log says %v",
		busy == 0, log == 0, ckpt == log)

	recovered := path + "-recovered"
	start := time.Now()
	if _, verr := st.db.ExecContext(context.Background(), `VACUUM INTO '`+recovered+`'`); verr != nil {
		t.Logf("  VACUUM INTO (the fallback): FAILED after %v: %v", time.Since(start), verr)
	} else {
		rn, rrerr := rowsInImageOnly(t, recovered)
		t.Logf("  VACUUM INTO (the fallback): %v → %d of 4 rows (%v), %s",
			time.Since(start), rn, rrerr, describeSidecars(recovered))
	}
	_ = st.Close()
	t.Log("READ THE NUMBERS, NOT A PASS: this probe asserts nothing.")
}
