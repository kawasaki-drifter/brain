package knowledge

// BUILDER'S OWN TESTS — they do not count as a gate (PROMPT-BUILD.md §3) and they are not evidence of
// anything. They exist because the 24STAGE-P7 fix has TWO halves and `G-STG-o` exercises only ONE of them.
//
// The gate's fixture swaps an INTERMEDIATE directory component for a symlink out of the staging root. That is
// caught by the PIN (`sc.root`), and it is caught before `identityRefusal` is ever consulted — so every one of
// these is true at once and no gate can tell them apart:
//
//	(a) the pin works and the identity check works;
//	(b) the pin works and the identity check is DEAD CODE;
//	(c) the pin works and the identity check would refuse everything (which would show up only as the
//	    anti-vacuity control failing on some future tree the control does not happen to build).
//
// So these tests observe the identity half DIRECTLY, on the two inputs the pin permits and obligation 11 does
// not (CONTRACT.md §12: "reaching an object inside the pinned root is not the same as reaching THE object"):
//
//	(1) the final component swapped for a DIFFERENT REGULAR FILE inside the root. Escape-proof, one name, one
//	    filesystem, perfectly regular — every other bound in both units says yes.
//	(2) the final component swapped for a SYMLINK to another artefact inside the root. This is the measured
//	    gap that makes the identity half mandatory rather than belt-and-braces: os.Root resolves in-root
//	    symlinks ITSELF, so by the time it issues the final openat the name is the target's and O_NOFOLLOW is
//	    a NO-OP through it. Obligation 11 of gates/zeroize-plaintext/CONTRACT.md §6 is not what stands here.
//	(3) that identityOf ANSWERS on this platform at all — the same thing
//	    TestStagingContainment_LinkCountIsAnswerableOnThisPlatform exists for, for the same reason: if
//	    fi.Sys() ever stopped yielding a *syscall.Stat_t, EVERY entry would take the !ok refusal and the
//	    zeroize could never complete. G-STG-o's anti-vacuity control would catch it as a mysterious refusal;
//	    this names it.
//	(4) that the pin's refusal is NOT fs.ErrNotExist. shredTarget reads ErrNotExist as "absent, and that is
//	    the outcome this function exists to produce". If os.Root's escape refusal ever satisfied
//	    errors.Is(err, fs.ErrNotExist), the destruction would report the operator's swapped-away tree CLEAN —
//	    24STAGE-P3 obligation 2 ("a vanished link is not a vanished corpus") at a new site. It is a property
//	    of the standard library, which is exactly why it is measured here rather than assumed.
//
// They are DETERMINISTIC and win no race: they call the traversal, mutate the tree, and then run the
// destruction, which is the same ordering G-STG-o proves from the filesystem but reached by having the package
// boundary rather than by watching for a byte change.
//
// See REPORT-24STAGE-P7-24GROUND-P1-builder.md.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const identityCanary = "STG-IDENTITY-CANARY-9d13"

func plantIdentityArtefact(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("pages\x00"+identityCanary+"\x00pages"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// classifiedFor finds the scan's entry by its name RELATIVE to the root, so a test can drive the destruction of
// exactly that entry after mutating the tree. It fails rather than returning a zero value: a test that silently
// exercised no entry is a test that certifies nothing.
//
// It matches on `rel` and NOT on `path`, and the reason is the macOS gotcha this project has now paid for
// three times: resolveStagingRoot EvalSymlinks the root, so a t.TempDir() under /var arrives as /private/var
// and an absolute-path comparison never matches. `rel` is the name the destruction actually resolves, which
// makes it both the stable key and the right one.
func classifiedFor(t *testing.T, sc *stagingScan, rel string) classifiedEntry {
	t.Helper()
	for _, e := range sc.plaintext {
		if e.rel == rel {
			return e
		}
	}
	t.Fatalf("the traversal did not classify %s as plaintext (plaintext=%v refusals=%v)", rel,
		sc.plaintext, sc.refusals)
	return classifiedEntry{}
}

// TestStagingIdentity_ASwappedFinalComponentIsRefused is (1): the pin permits it and obligation 11 does not.
func TestStagingIdentity_ASwappedFinalComponentIsRefused(t *testing.T) {
	root := t.TempDir()
	mission := filepath.Join(root, "sub", "corpus.db")
	plantIdentityArtefact(t, mission)

	sc := scanStagingDir(root, operatorSupplied)
	defer sc.release()
	entry := classifiedFor(t, &sc, filepath.Join("sub", "corpus.db"))

	// THE SWAP, and it stays INSIDE the root the whole time: the classified artefact is moved aside and an
	// ordinary regular file takes its name. One name, one filesystem, regular — G-STG-h, G-STG-j and G-STG-n
	// all say yes to it, and so does the pin.
	stand := filepath.Join(root, "sub", "stand-in.db")
	if err := os.Rename(mission, stand); err != nil {
		t.Fatal(err)
	}
	const substitute = "NOT THE MISSION'S: a file that took the classified artefact's NAME after the scan."
	if err := os.WriteFile(mission, []byte(substitute), 0o600); err != nil {
		t.Fatal(err)
	}

	err := shredClassified(sc.root, entry)
	if err == nil {
		t.Fatalf("shredClassified returned nil over a name that resolves to a DIFFERENT object from the one "+
			"the traversal classified. The pin cannot see this — %s never leaves the staging root — so if this "+
			"is nil, identityRefusal is dead code and obligation 11 is only half built.", mission)
	}
	if !strings.Contains(err.Error(), "DIFFERENT object") {
		t.Errorf("the refusal does not say WHICH decision refused (%v). An operator reading it has to be able "+
			"to tell 'something moved under the sweep' from 'this artefact is a hard link'.", err)
	}
	if got, rerr := os.ReadFile(mission); rerr != nil || string(got) != substitute {
		t.Errorf("the substituted file was written or removed: err=%v content=%q. Obligation 11's treatment is "+
			"refuse-and-name, not destroy-something-else.", rerr, string(got))
	}
	if got, rerr := os.ReadFile(stand); rerr != nil || !strings.Contains(string(got), identityCanary) {
		t.Errorf("the mission's own artefact at %s did not survive where the rename left it: err=%v", stand, rerr)
	}
}

// TestStagingIdentity_ASwappedFinalComponentThatIsAnInRootSymlinkIsRefused is (2), and it is the measurement
// that makes the identity half mandatory: O_NOFOLLOW does not survive os.Root.
func TestStagingIdentity_ASwappedFinalComponentThatIsAnInRootSymlinkIsRefused(t *testing.T) {
	root := t.TempDir()
	mission := filepath.Join(root, "corpus.db")
	plantIdentityArtefact(t, mission)
	// A second artefact, deeper in, whose bytes are what a followed link would land on.
	other := filepath.Join(root, "sub", "other.db")
	const otherText = "ANOTHER ARTEFACT ENTIRELY, and a followed link would overwrite THIS."
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte(otherText), 0o600); err != nil {
		t.Fatal(err)
	}

	sc := scanStagingDir(root, operatorSupplied)
	defer sc.release()
	entry := classifiedFor(t, &sc, "corpus.db")

	if err := os.Remove(mission); err != nil {
		t.Fatal(err)
	}
	// THE TARGET IS RELATIVE, AND THAT IS THE WHOLE POINT OF THIS ARM — measured while writing it, and it is
	// the difference between exercising the identity half and only re-exercising the pin. An ABSOLUTE in-root
	// target is refused by os.Root BEFORE anything is opened (the sibling arm below), because on macOS
	// resolveStagingRoot has EvalSymlinks'd the root to /private/var/... while os.Symlink recorded /var/...,
	// so the target reads as leaving the root. A RELATIVE target resolves INSIDE the pin, os.Root follows it
	// itself, and the descriptor handed back is the target's — which is the case only the identity can refuse.
	if err := os.Symlink(filepath.Join("sub", "other.db"), mission); err != nil {
		t.Fatal(err)
	}

	err := shredClassified(sc.root, entry)
	if err == nil {
		t.Fatalf("shredClassified returned nil over a classified name that became a SYMLINK to another artefact " +
			"inside the root. Note what did NOT stop this: destructionOpenFlags carries O_NOFOLLOW, and it is a " +
			"no-op through os.Root because os.Root resolves in-root links itself before it issues the final " +
			"openat. If this is nil, nothing stands here at all.")
	}
	if !strings.Contains(err.Error(), "DIFFERENT object") {
		t.Errorf("the refusal is not the identity's (%v) — measured, the open SUCCEEDS here and the descriptor "+
			"describes a perfectly ordinary regular file with one name, so no other bound in either unit "+
			"objects to it.", err)
	}
	if got, rerr := os.ReadFile(other); rerr != nil || string(got) != otherText {
		t.Errorf("the link's target was written or removed: err=%v content=%q", rerr, string(got))
	}
	if _, lerr := os.Lstat(mission); lerr != nil {
		t.Errorf("the substituted LINK was unlinked (%v). An entry this destruction may not overwrite is one it "+
			"may not unlink — and removing it here would report a clean directory over the artefact it points at.",
			lerr)
	}
}

// TestStagingIdentity_AnAbsoluteInRootSymlinkTargetIsRefusedByThePin is the sibling of the arm above, and it is
// here because the two refuse for DIFFERENT reasons and a single test would hide that. It is also the honest
// record of a macOS-specific fact: /var -> /private/var means an absolute symlink target that names a file
// genuinely inside the staging root still reads as leaving it, so the pin refuses before the identity is asked.
// That is fail-closed and correct; it is written down so the next reader does not mistake this arm's green for
// evidence about the identity check.
func TestStagingIdentity_AnAbsoluteInRootSymlinkTargetIsRefusedByThePin(t *testing.T) {
	root := t.TempDir()
	mission := filepath.Join(root, "corpus.db")
	plantIdentityArtefact(t, mission)
	other := filepath.Join(root, "sub", "other.db")
	const otherText = "ANOTHER ARTEFACT ENTIRELY."
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte(otherText), 0o600); err != nil {
		t.Fatal(err)
	}

	sc := scanStagingDir(root, operatorSupplied)
	defer sc.release()
	entry := classifiedFor(t, &sc, "corpus.db")

	if err := os.Remove(mission); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, mission); err != nil { // ABSOLUTE
		t.Fatal(err)
	}

	if err := shredClassified(sc.root, entry); err == nil {
		t.Fatal("shredClassified returned nil over a classified name that became a symlink")
	}
	if got, rerr := os.ReadFile(other); rerr != nil || string(got) != otherText {
		t.Errorf("the link's target was written or removed: err=%v content=%q", rerr, string(got))
	}
}

// TestStagingIdentity_AnUnmovedTreeIsStillDestroyed is the anti-vacuity half of the three above, held at the
// unit boundary rather than at the gate's: a refusal that fires on an ORDINARY nested tree is a bound bought by
// leaving the mission's plaintext where it was, and the boot sweep runs this path on every boot.
func TestStagingIdentity_AnUnmovedTreeIsStillDestroyed(t *testing.T) {
	root := t.TempDir()
	paths := []string{
		filepath.Join(root, "corpus.db"),
		filepath.Join(root, "sub", "deeper", "corpus.db.staging"),
		filepath.Join(root, "sub", "deeper", "corpus.db.staging-wal"),
	}
	for _, p := range paths {
		plantIdentityArtefact(t, p)
	}

	if err := ShredStagingDir(root); err != nil {
		t.Fatalf("an ordinary two-level tree was REFUSED: %v", err)
	}
	for _, p := range paths {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s is still there after the shred", p)
		}
	}
	gone, err := stagingPlaintextGone(root, operatorSupplied)
	if err != nil || !gone {
		t.Errorf("the independent observation disagrees: gone=%v err=%v", gone, err)
	}
}

// TestStagingIdentity_IdentityIsAnswerableOnThisPlatform is (3).
func TestStagingIdentity_IdentityIsAnswerableOnThisPlatform(t *testing.T) {
	p := filepath.Join(t.TempDir(), "corpus.db")
	plantIdentityArtefact(t, p)
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	id, ok := identityOf(fi)
	if !ok {
		t.Fatalf("identityOf could not answer for an ordinary regular file on this platform. Every entry would "+
			"take the !ok refusal in admittable and the appliance could NEVER complete a zeroize — the shape "+
			"CONTRACT.md §12's anti-vacuity control exists to forbid, arriving as a mysterious refusal. "+
			"(deviceOf/inodeOf read the same *syscall.Stat_t: %T)", fi.Sys())
	}
	if id.ino == 0 {
		t.Errorf("identityOf answered ok with inode 0, which is not an object: %+v", id)
	}

	// ...and it must DISTINGUISH. An identity that is constant is worse than one that cannot be read: it
	// answers ok and every comparison passes.
	q := filepath.Join(filepath.Dir(p), "other.db")
	plantIdentityArtefact(t, q)
	qfi, err := os.Lstat(q)
	if err != nil {
		t.Fatal(err)
	}
	qid, ok := identityOf(qfi)
	if !ok {
		t.Fatal("identityOf could not answer for the second file")
	}
	if qid == id {
		t.Errorf("two different files share one identity (%+v) — the comparison in identityRefusal can never "+
			"refuse anything", id)
	}
}

// TestStagingIdentity_ThePinsEscapeRefusalIsNotAnAbsence is (4), and it is a property of the STANDARD LIBRARY
// that shredTarget's ErrNotExist branch depends on. If it ever changes, the destruction reports a swapped-away
// tree CLEAN.
func TestStagingIdentity_ThePinsEscapeRefusalIsNotAnAbsence(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "operator")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	const operatorText = "THE OPERATOR'S OWN FILE, outside the staging root entirely."
	if err := os.WriteFile(filepath.Join(outside, "corpus.db"), []byte(operatorText), 0o644); err != nil {
		t.Fatal(err)
	}

	pinned, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pinned.Close() }()

	if err := os.Rename(filepath.Join(root, "sub"), filepath.Join(root, "sub.moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}

	rel := filepath.Join("sub", "corpus.db")
	for _, probe := range []struct {
		what string
		err  error
	}{
		{"OpenFile", func() error { _, e := pinned.OpenFile(rel, os.O_WRONLY, 0); return e }()},
		{"Remove", pinned.Remove(rel)},
		{"Lstat", func() error { _, e := pinned.Lstat(rel); return e }()},
	} {
		if probe.err == nil {
			t.Errorf("%s ESCAPED the pin and reached %s", probe.what, filepath.Join(outside, "corpus.db"))
			continue
		}
		if errors.Is(probe.err, fs.ErrNotExist) {
			t.Errorf("%s's escape refusal satisfies fs.ErrNotExist (%v). shredTarget reads that as \"absent, "+
				"which is the outcome this function exists to produce\" and returns nil — so a directory swapped "+
				"out from under the sweep would be reported CLEAN with the mission's plaintext still on the disk. "+
				"That is 24STAGE-P3 obligation 2 at a new site.", probe.what, probe.err)
		}
	}
	if got, rerr := os.ReadFile(filepath.Join(outside, "corpus.db")); rerr != nil || string(got) != operatorText {
		t.Errorf("the operator's file was reached through the pin: err=%v content=%q", rerr, string(got))
	}
}
