package sandbox

// BUILDER'S OWN TESTS — they do not count as a gate (PROMPT-BUILD.md §3) and they are not evidence of
// anything. `G1.2j` is the gate for 24SBOX-P1 and it observes the right thing: the EFFECT, through the
// production Runner, with a real mounted mission scratch as a named target. These exist for what a
// by-enforcement gate structurally cannot observe cheaply, and each one is a thing I got wrong at least once
// while establishing the profile:
//
//	(1) THE ABSENCES ARE THE FIX. /Users, /Volumes and /private/var/folders are not in the allow-list, and
//	    nothing anywhere else in the repository says so. G1.2j proves the effect on THIS box's paths; if a
//	    later edit adds /Users "because the interpreter seemed to need it", G1.2j reds on the HOME arm — but
//	    only when it is RUN, and it needs hdiutil and sandbox-exec to run at all. This is the cheap check
//	    that names the invariant directly.
//	(2) BOTH SPELLINGS. Seatbelt matches the path the process presents, so /etc and /private/etc are two
//	    strings for one file. Measured: the interpreter shim failed on /var/select/... with /private allowed
//	    and /var not. A profile that names only the canonicalized job dir silently denies the as-given one.
//	(3) ANCESTOR METADATA. Resolving /a/b/c makes the kernel look at /a and /a/b, and a subpath allowance on
//	    /a/b/c does not cover them. Measured: realpath on the interpreter's directory failed EPERM with that
//	    directory allowed and its ancestors not — and the process died with an EMPTY stderr.
//	(4) THE PROFILE IS NOT VACUOUSLY TIGHT. A profile that allowed nothing would contain everything and be
//	    useless; corpusDir and scratchDir must appear as readable and scratchDir as writable.
//
// A PROFILE-TEXT CHECK IS A PROXY FOR THE EFFECT, which is what PROMPT-PROVE §3 and this project's whole
// history warn about — so these deliberately do NOT stand in for G1.2j, and none of them asserts containment.
// They assert that the allow-list SAYS what the fix decided, so that a change of mind is visible in a cheap
// deterministic run as well as in a livegate that needs hardware.
//
// See REPORT-24STAGE-P7-24GROUND-P1-builder.md.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildProfile_DoesNotAllowReadingTheOperatorsBox(t *testing.T) {
	p := buildProfile("/tmp/corpus-x", "/tmp/scratch-x", "/tmp/work-x", "/usr/bin/python3")

	// The three trees 24SBOX-P1 was measured reading: the operator's home, the mounted mission scratch, and
	// the per-user temp tree. None may appear as a READ subpath allowance.
	for _, tree := range []string{"/Users", "/Volumes", "/private/var/folders", "/var/folders"} {
		bad := "(allow file-read* file-map-executable file-test-existence (subpath \"" + tree + "\"))"
		if strings.Contains(p, bad) {
			t.Errorf("the profile grants blanket READ on %s.\n\n"+
				"24SBOX-P1 measured, through this profile, a sandboxed job reading a mounted mission scratch's "+
				"work.db-wal (103032 bytes, canary present) — the DECRYPTED store — plus the operator's ssh "+
				"private keys, login keychain and the scd API token, all returned through Result.Stdout as the "+
				"operator-facing `computed` answer. %s is one of the three trees that carries those.", tree, tree)
		}
	}
	// ...and the blanket allowance the fix removed must not come back in any form.
	for _, blanket := range []string{"(allow file-read*)\n", "(allow file-read* (subpath \"/\"))"} {
		if strings.Contains(p, blanket) {
			t.Errorf("the profile contains the BLANKET read allowance %q — that is 24SBOX-P1 itself, and it "+
				"shipped under the comment \"Read is not the threat model; WRITE and NETWORK are.\"", blanket)
		}
	}
	// The root allowance that IS present must be metadata/existence only, never content. A job may learn
	// that /Volumes/sc-abc123 exists; it may not open a byte inside it.
	if !strings.Contains(p, "(allow file-read-metadata file-test-existence (subpath \"/\"))") {
		t.Error("the profile does not grant metadata/existence on \"/\" — nothing below it resolves, and the " +
			"failure mode is a SIGABRT with an empty stderr rather than anything legible")
	}
	if strings.Contains(p, "(allow file-read* file-map-executable file-test-existence (subpath \"/\"))") {
		t.Error("the profile grants full READ on \"/\", which is the blanket allowance wearing a subpath")
	}
}

func TestBuildProfile_NamesJobDirsInBothSpellingsWithAncestors(t *testing.T) {
	// A path whose as-given and canonical spellings differ is the whole point; /tmp -> /private/tmp on macOS
	// is the pair the product actually hits, and buildProfile canonicalizes with EvalSymlinks.
	corpus, scratch, work := "/tmp/sbx-corpus", "/tmp/sbx-scratch", "/tmp/sbx-work"
	p := buildProfile(corpus, scratch, work, "/usr/bin/python3")

	for _, d := range []string{corpus, scratch, work} {
		if !strings.Contains(p, "(subpath \""+d+"\")") {
			t.Errorf("the job dir %s is not readable AS GIVEN. Seatbelt matches the path the process presents, "+
				"so allowing only the canonical spelling denies this one — measured on the interpreter shim's "+
				"/var/select read.", d)
		}
		real, err := filepath.EvalSymlinks(d)
		if err == nil && real != d && !strings.Contains(p, "(subpath \""+real+"\")") {
			t.Errorf("the job dir %s is not readable as CANONICALIZED (%s)", d, real)
		}
		// Ancestor metadata for the chain above it, or nothing below resolves.
		for _, a := range sbAncestorsOf(d) {
			want := "(allow file-read-metadata file-test-existence (literal \"" + a + "\"))"
			if !strings.Contains(p, want) {
				t.Errorf("the ancestor %s of job dir %s carries no metadata allowance. Resolving a path makes "+
					"the kernel look at every component; a subpath allowance on the leaf does not cover them, "+
					"and the failure is EPERM from realpath with an EMPTY stderr.", a, d)
			}
		}
	}
}

// TestBuildProfile_IsNotVacuouslyTight is the both-halves check at this level: a profile that allowed nothing
// would deny every read and pass every containment assertion for free, and the job would be contained by
// being useless. G1.2j holds this by EFFECT (its two ALLOWED arms); this holds it in the text.
func TestBuildProfile_IsNotVacuouslyTight(t *testing.T) {
	corpus, scratch := "/tmp/sbx-c2", "/tmp/sbx-s2"
	p := buildProfile(corpus, scratch, "/tmp/sbx-w2", "/usr/bin/python3")

	if !strings.Contains(p, "(allow file-read* file-map-executable file-test-existence (subpath \""+corpus+"\"))") {
		t.Error("corpusDir is not readable — the job STARTS there (cmd.Dir) and a corpus it cannot read is not " +
			"a corpus")
	}
	if !strings.Contains(p, "(allow file-read* file-map-executable file-test-existence (subpath \""+scratch+"\"))") {
		t.Error("scratchDir is not readable — a job that cannot read back what it wrote is not a job")
	}
	if !strings.Contains(p, "(allow file-write* (subpath \""+scratch+"\"))") {
		t.Error("scratchDir is not WRITABLE — that is G1.2b's property and this fix must not have taken it")
	}
	if !strings.Contains(p, "(deny network*)") {
		t.Error("the network denial is gone — that is G1.2a's property")
	}
	if !strings.Contains(p, "(deny default)") {
		t.Error("the profile is not deny-default, so the scoping above decides nothing")
	}
	// The interpreter must be able to boot: its system roots are present, and the one that took bisecting the
	// filesystem to find (the root directory's own listing) is present.
	if !strings.Contains(p, "(allow file-read-data (literal \"/\"))") {
		t.Error("the root directory's own data allowance is missing — measured: a silent SIGABRT without it")
	}
	for _, root := range []string{"/usr", "/System", "/dev"} {
		if !strings.Contains(p, "(subpath \""+root+"\")") {
			t.Errorf("interpreter system root %s is missing; the interpreter does not start", root)
		}
	}
}

// TestBuildProfile_ScratchIsNotWritableThroughTheWorkDir — the work dir holds the generated script and the
// profile itself. It is readable so the job can be run; it must NOT be writable, or model-written code can
// rewrite the script it is running and the profile that contains it.
func TestBuildProfile_TheWorkDirIsReadableAndNotWritable(t *testing.T) {
	work := "/tmp/sbx-w3"
	p := buildProfile("/tmp/sbx-c3", "/tmp/sbx-s3", work, "/usr/bin/python3")
	if !strings.Contains(p, "(allow file-read* file-map-executable file-test-existence (subpath \""+work+"\"))") {
		t.Error("the work dir is not readable — the generated script lives there and the job cannot be run")
	}
	if strings.Contains(p, "(allow file-write* (subpath \""+work+"\"))") {
		t.Error("the work dir is WRITABLE — a job could rewrite the script it is running and the profile that " +
			"contains it")
	}
}

func TestSbAncestorsOf(t *testing.T) {
	got := sbAncestorsOf("/a/b/c/d")
	want := []string{"/a/b/c", "/a/b", "/a"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	// "/" has no ancestors to name: buildProfile grants the root once, explicitly.
	if a := sbAncestorsOf("/x"); len(a) != 0 {
		t.Errorf("sbAncestorsOf(\"/x\") = %v, want none", a)
	}
}
