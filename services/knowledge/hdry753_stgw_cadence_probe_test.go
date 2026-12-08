//go:build darwin

package knowledge

// BUILDER'S DIAGNOSIS PROBE for H-dry75-3 — `gates/zeroize-staging`'s `G-STG-w` FIXTURE FAILS
// intermittently. NAMED AS A DEBT THREE ROUNDS RUNNING (REVIEW r75 §8, REPORT-24SPILL-P35-P36-P37 §5(8),
// REVIEW r76 §3(8)) AND NEVER DIAGNOSED; r76 §8 puts it FIRST on r77's board.
//
// 🚨 THIS IS A DIAGNOSIS AND NOT A FIX. `gates/` is the reviewer's in its entirety (PROMPT-BUILD §3), so
// this file touches nothing under it and proposes no edit to it. It exists because the other half of that
// same rule is mine: "Never fix a reviewer bug yourself — DIAGNOSE IT PRECISELY and hand it back."
//
// WHAT THE ARM ACTUALLY DOES, so this replica is a replica: for each of 150 attempts it puts the real
// staging directory back at the name the appliance is pointed at, starts a goroutine swapping that name
// with a symlink as fast as it can, calls ShredCorpusFile, and counts the attempt as ADMITTED if the
// destruction got through (`serr == nil`, or the mission's artefacts are gone). `admitted == 0` over all
// 150 is a FIXTURE FAILURE — correctly, because a run in which the destruction never ran cannot certify
// how it resolves.
//
// THE QUESTION THIS PROBE ANSWERS, AND IT IS THE ONE THAT DECIDES THE REPAIR: `admitted` is a BERNOULLI
// COUNT, not a threshold. REVIEW r71 §4 repaired an earlier flake by pausing the swapper 2 ms on one
// attempt in three, on the stated theory that the pause "lets the destruction be ADMITTED". The arm cannot
// report whether that is true, because it does not count admissions BY CADENCE. This does.
//
// It asserts nothing about the product and cannot fail on the product's behaviour. It is a measurement.

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func hdSwap(a, b string) error {
	return unix.RenameatxNp(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_SWAP)
}

// hdRealAtStaging reports whether the REAL directory is currently at the name the appliance is pointed at.
func hdRealAtStaging(t *testing.T, staging string) bool {
	t.Helper()
	fi, err := os.Lstat(staging)
	if err != nil {
		t.Fatalf("PROBE SETUP: lstat %s: %v", staging, err)
	}
	return fi.IsDir() && fi.Mode()&os.ModeSymlink == 0
}

// hdCadence runs the arm's attempt loop with ONE fixed swap cadence and returns how many attempts were
// admitted. pause == 0 is the arm's fast cadence (2 attempts in 3); pause == 2ms is its slow one.
// mixed == true reproduces the arm's ACTUAL schedule — pause on attempt 3, 6, 9 … — which is the case that
// says whether this replica is faithful, because the arm's own measured admission rate is known.
func hdCadenceMixed(t *testing.T, attempts int, pause time.Duration, mixed bool) (admitted int, swaps int64) {
	t.Helper()
	return hdRun(t, attempts, pause, mixed)
}

func hdCadence(t *testing.T, attempts int, pause time.Duration) (admitted int, swaps int64) {
	return hdRun(t, attempts, pause, false)
}

func hdRun(t *testing.T, attempts int, pause time.Duration, mixed bool) (admitted int, swaps int64) {
	t.Helper()
	base := t.TempDir()

	operatorDir := filepath.Join(base, "operator")
	if err := os.MkdirAll(operatorDir, 0o755); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}
	staging := filepath.Join(base, "staging")
	partner := filepath.Join(base, "hop")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}
	if err := os.Symlink(operatorDir, partner); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}

	var total int64
	for i := 0; i < attempts; i++ {
		thisPause := pause
		if mixed && (i+1)%3 != 0 {
			thisPause = 0 // the arm pauses on one attempt in three and runs flat out on the other two
		}
		if !hdRealAtStaging(t, staging) {
			if err := hdSwap(staging, partner); err != nil {
				t.Fatalf("PROBE SETUP: normalise: %v", err)
			}
		}
		// The mission's own artefacts, one per member of the working set the destruction walks.
		for _, suffix := range dbWorkingSet("corpus.db") {
			if err := os.WriteFile(filepath.Join(staging, filepath.Base(suffix)),
				[]byte("SQLite format 3\x00mission plaintext"), 0o600); err != nil {
				t.Fatalf("PROBE SETUP: %v", err)
			}
		}

		stop := make(chan struct{})
		var wg sync.WaitGroup
		var swapped atomic.Int64
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := hdSwap(staging, partner); err != nil {
					return
				}
				swapped.Add(1)
				if thisPause > 0 {
					time.Sleep(thisPause)
				}
			}
		}()

		serr := ShredCorpusFile(filepath.Join(staging, "corpus.db"))
		close(stop)
		wg.Wait()
		total += swapped.Load()

		// The arm's own predicate, not a simplification of it: `serr == nil || gone`, where `gone` is asked
		// of whichever name currently holds the REAL directory. Reproducing the predicate is the whole point.
		real := staging
		if !hdRealAtStaging(t, staging) {
			real = partner
		}
		gone := true
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			if _, err := os.Lstat(filepath.Join(real, "corpus.db"+suffix)); err == nil {
				gone = false
				break
			}
		}
		if serr == nil || gone {
			admitted++
		}
	}
	return admitted, total
}

// hdOneCheckRealRate measures the SINGLE-CHECK probability directly: with the swapper running at a given
// cadence, how often does one look at the name find the real directory? The arm's `admitted` is this
// raised to the number of members in the destruction's working set, which is why it is so small — and why
// it moved when 24SPILL-P36/-P37 added two members to that set one round ago.
func hdOneCheckRealRate(t *testing.T, samples int, pause time.Duration) float64 {
	t.Helper()
	base := t.TempDir()
	operatorDir := filepath.Join(base, "operator")
	if err := os.MkdirAll(operatorDir, 0o755); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}
	staging := filepath.Join(base, "staging")
	partner := filepath.Join(base, "hop")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}
	if err := os.Symlink(operatorDir, partner); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := hdSwap(staging, partner); err != nil {
				return
			}
			if pause > 0 {
				time.Sleep(pause)
			}
		}
	}()

	real := 0
	for i := 0; i < samples; i++ {
		fi, err := os.Lstat(staging)
		if err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			real++
		}
	}
	close(stop)
	wg.Wait()
	return float64(real) / float64(samples)
}

func TestHDry753Probe_AdmittedIsABernoulliCountAndTheCadenceIsTheKnob(t *testing.T) {
	const attempts = 150

	t.Logf("THE WORKING SET THE DESTRUCTION WALKS IS %d MEMBERS: %v",
		len(dbWorkingSet("corpus.db")), dbWorkingSet("corpus.db"))
	t.Logf("Every member is a separate pinPointedAtDir() call, and `serr == nil` needs ALL of them to see " +
		"the real directory. 24SPILL-P36/-P37 took this set from 4 members to 6 at 7e193bea, one round ago.")

	for _, c := range []struct {
		name  string
		pause time.Duration
		mixed bool
	}{
		{"MIXED — the arm's ACTUAL schedule (fidelity check)", 2 * time.Millisecond, true},
		{"FAST only (the arm's 2 attempts in 3)", 0, false},
		{"SLOW only (the arm's 1 in 3 — r71 §4's repair)", 2 * time.Millisecond, false},
		{"SLOWER only (10 ms), to show the direction", 10 * time.Millisecond, false},
	} {
		admitted, swaps := hdCadenceMixed(t, attempts, c.pause, c.mixed)
		p := float64(admitted) / float64(attempts)
		// P(the whole 150-attempt run admits NOTHING) — which is exactly the FIXTURE FAILURE.
		pfail := 1.0
		for i := 0; i < attempts; i++ {
			pfail *= (1 - p)
		}
		t.Logf("%-48s admitted %3d/%d  p=%.4f  swaps=%-7d  P(a 150-attempt run admits none)=%s",
			c.name, admitted, attempts, p, swaps, fmt.Sprintf("%.2f%%", 100*pfail))
	}

	for _, c := range []struct {
		name  string
		pause time.Duration
	}{
		{"FAST", 0},
		{"SLOW 2 ms", 2 * time.Millisecond},
	} {
		r := hdOneCheckRealRate(t, 20000, c.pause)
		t.Logf("SINGLE-CHECK real-directory rate, %-10s = %.4f   → r^6 = %.5f (the working set is 6)",
			c.name, r, r*r*r*r*r*r)
	}

	// ---- THE EXPONENT, MEASURED. `serr == nil` needs EVERY member of the working set to clear its own
	// directory check, so p falls geometrically as the set grows — and 24SPILL-P36/-P37 grew it from 4 to 6
	// one round ago. This runs the identical loop over the first n members and reports p(n).
	t.Logf("=== p AS A FUNCTION OF WORKING-SET SIZE (the same loop, n members shredded) ===")
	for _, n := range []int{1, 2, 4, 6} {
		admitted := hdRunN(t, attempts, n)
		p := float64(admitted) / float64(attempts)
		pfail := 1.0
		for i := 0; i < attempts; i++ {
			pfail *= (1 - p)
		}
		note := ""
		switch n {
		case 4:
			note = "  <- the working set BEFORE 7e193bea"
		case 6:
			note = "  <- the working set AT HEAD"
		}
		t.Logf("  n=%d  admitted %3d/%d  p=%.4f  P(a 150-attempt run admits none)=%6.2f%%%s",
			n, admitted, attempts, p, 100*pfail, note)
	}
}

// hdRunN is hdRun's loop with the destruction restricted to the FIRST n members of the working set, so the
// only variable between rows is how many separate directory checks must all clear. It calls shredFile
// directly for that reason — ShredCorpusFile always walks the whole set.
func hdRunN(t *testing.T, attempts, n int) (admitted int) {
	t.Helper()
	base := t.TempDir()
	operatorDir := filepath.Join(base, "operator")
	if err := os.MkdirAll(operatorDir, 0o755); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}
	staging := filepath.Join(base, "staging")
	partner := filepath.Join(base, "hop")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}
	if err := os.Symlink(operatorDir, partner); err != nil {
		t.Fatalf("PROBE SETUP: %v", err)
	}

	for i := 0; i < attempts; i++ {
		if !hdRealAtStaging(t, staging) {
			if err := hdSwap(staging, partner); err != nil {
				t.Fatalf("PROBE SETUP: normalise: %v", err)
			}
		}
		for _, m := range dbWorkingSet("corpus.db")[:n] {
			if err := os.WriteFile(filepath.Join(staging, filepath.Base(m)),
				[]byte("SQLite format 3\x00mission plaintext"), 0o600); err != nil {
				t.Fatalf("PROBE SETUP: %v", err)
			}
		}

		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := hdSwap(staging, partner); err != nil {
					return
				}
			}
		}()

		var failed bool
		for _, m := range dbWorkingSet(filepath.Join(staging, "corpus.db"))[:n] {
			if err := shredFile(m); err != nil {
				failed = true
			}
		}
		close(stop)
		wg.Wait()
		if !failed {
			admitted++
		}
	}
	return admitted
}
