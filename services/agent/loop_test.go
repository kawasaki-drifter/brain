package agent

import "testing"

// Not a gate — the builder's own sanity check for the `24CODE-P85` gate (d) fix. Reproduces the exact
// shape G-CODEcp measured: the no-change-needed fixture's task.txt line-wraps between "write a new
// file" and "AUDIT.md", and the un-flagged regex's `.` never crossed that newline.
func TestTaskRequiresAWrite_MatchesAcrossAHardLineWrap(t *testing.T) {
	task := "If clamp() already satisfies the spec, make no change to limits.py — instead write a new file\n" +
		"AUDIT.md explaining what you checked, ending with the exact words \"no change needed\"."
	if !taskRequiresAWrite(task) {
		t.Fatalf("taskRequiresAWrite(%q) = false, want true (the instruction and filename are on separate lines)", task)
	}
}

func TestTaskRequiresAWrite_FalseWhenNoFileIsNamed(t *testing.T) {
	task := "Audit clamp() in limits.py against SPEC.md and report whether it satisfies the spec."
	if taskRequiresAWrite(task) {
		t.Fatalf("taskRequiresAWrite(%q) = true, want false (no write/create instruction names a file)", task)
	}
}
