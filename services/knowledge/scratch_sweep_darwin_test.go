//go:build darwin

package knowledge

// BUILDER'S OWN TEST — it does not count as a gate (PROMPT-BUILD.md §3).
//
// It exists because the 24SWEEP-P3 fix rests on ONE fact about a tool — that `hdiutil detach` exits 16 when
// something is using the volume — and G-L23v cannot see that fact. G-L23v observes the EFFECT (the live
// scratch survives, the dead one is released), and the effect is identical whether detachRefusedAsBusy
// answers correctly or always answers false: the device is left alone either way, because the sweep never
// escalates. What would break silently is the REPORT — an operator told "a prior mission's decrypted working
// store may still be recoverable off that device, release it by hand with -force" about a volume their LIVE
// mission is serving off has been handed the exactly wrong remedy.
//
// So this pins the exec-error-to-exit-code mapping, which is the only part of that fact that is code. The
// number 16 itself was MEASURED on real RAM disks (see the block comment in scratch_sweep_darwin.go); a test
// cannot verify what hdiutil does, only that this file reads what it does correctly.

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestDetachRefusedAsBusy_ReadsTheExitStatus(t *testing.T) {
	busy := exec.Command("sh", "-c", "exit 16").Run()
	if busy == nil {
		t.Fatal("fixture: expected a non-nil error from a command that exits 16")
	}
	if !detachRefusedAsBusy(busy) {
		t.Errorf("exit 16 was not read as Resource busy (%v), so a device left attached BECAUSE SOMETHING IS "+
			"SERVING OFF IT would be reported as a prior mission's recoverable plaintext — with `hdiutil "+
			"detach -force` as the suggested remedy, which is the destruction 24SWEEP-P3 is about.", busy)
	}

	// The other direction matters as much: a genuine failure to release must NOT be dressed up as "something
	// is using it, all is well". That reading loses the 24SWEEP-P1/P2 warning entirely.
	for _, code := range []string{"1", "2", "15", "17"} {
		err := exec.Command("sh", "-c", "exit "+code).Run()
		if err == nil {
			t.Fatalf("fixture: expected a non-nil error from a command that exits %s", code)
		}
		if detachRefusedAsBusy(err) {
			t.Errorf("exit %s was read as Resource busy — a device that could not be released for any other "+
				"reason would stop reporting that a prior mission's plaintext may be recoverable off it.", code)
		}
	}

	// A non-exec error (the tool missing entirely) is not a busy volume either.
	if detachRefusedAsBusy(errors.New("hdiutil: executable file not found in $PATH")) {
		t.Error("a non-exec error was read as Resource busy")
	}
	if detachRefusedAsBusy(nil) {
		t.Error("a nil error was read as Resource busy")
	}
}

// The two report wordings are opposite instructions, so they are pinned as distinct.
func TestSweepError_DistinguishesTheTwoDeclines(t *testing.T) {
	inUse := (&sweepError{vol: "/Volumes/sc-x (dev)", msg: "Resource busy",
		err: errors.New("exit status 16"), inUse: true}).Error()
	stuck := (&sweepError{vol: "/Volumes/sc-x (dev)", msg: "boom",
		err: errors.New("exit status 1")}).Error()

	if !strings.Contains(inUse, "DECLINED") || !strings.Contains(inUse, "another appliance process may be alive") {
		t.Errorf("the in-use decline does not say that something is using it: %s", inUse)
	}
	if strings.Contains(inUse, "recoverable") {
		t.Errorf("the in-use decline tells the operator a LIVE mission's volume holds recoverable prior-mission "+
			"plaintext: %s", inUse)
	}
	if !strings.Contains(stuck, "recoverable") || !strings.Contains(stuck, "detach -force") {
		t.Errorf("the stuck-device note drops the 24SWEEP-P1/P2 warning and its manual remedy: %s", stuck)
	}
	if strings.Contains(stuck, "another appliance process may be alive") {
		t.Errorf("a device that failed to release for an unrelated reason is reported as in use: %s", stuck)
	}
}
