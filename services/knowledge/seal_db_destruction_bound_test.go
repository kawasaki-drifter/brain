package knowledge

// BUILDER'S OWN TESTS for 24STAGE-P6 (gates/zeroize-plaintext/CONTRACT.md §6, obligations 11 and 12).
// These do not count — gates/ decides done — and they exist for the two things G-PT-k does not observe:
// the entry that never yields a descriptor at all (a fifo, measured HANGING at HEAD), and the direction of
// each refusal at a path G-PT-k asserts only for the hard link.
//
// Every one of them was run against the UNFIXED shredFile first (defect classes 1-4 below): 4/4 failed,
// three of them by hanging or by returning nil. A check that has never been seen to bite is not evidence.

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const boundCanary = "BUILDER-P6-MISSION-CANARY-9c02"

// shredBoundTimeout is generous: the property is TERMINATION. The pre-fix defect was infinite.
const shredBoundTimeout = 10 * time.Second

// TestDefectClass1_TheDestructionTerminatesOverAFifo is the sixth escape of 24STAGE-P6's own shape, and
// nothing in gates/ observes it at this entry point (H-p6-1). MEASURED at HEAD: ShredCorpusFile over a fifo
// at <staging>/corpus.db.staging — the name provision_ingest.go:74 constructs — HAD NOT RETURNED after 8s.
// G-STG-k gates precisely this hang in the TRAVERSAL, and ShredCorpusFile performs no traversal, so the ONE
// IRREVERSIBLE ACT in the product hangs forever over an entry any writer of the staging dir can plant.
func TestDefectClass1_TheDestructionTerminatesOverAFifo(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "corpus.db.staging")
	if err := syscall.Mkfifo(entry, 0o600); err != nil {
		t.Skipf("this host cannot create a named pipe (%v) — the property is real; this host cannot express it", err)
	}

	done := make(chan error, 1)
	go func() { done <- ShredCorpusFile(entry) }()

	select {
	case verdict := <-done:
		if verdict == nil {
			t.Errorf("ShredCorpusFile returned nil over a named pipe at %s: \"there is something here I did "+
				"not handle\" is not \"it is gone\"", entry)
		} else if !strings.Contains(verdict.Error(), entry) {
			t.Errorf("the refusal does not name the entry it declined (%v) — the operator's remedy is to go "+
				"and look at that path", verdict)
		}
		// AND IT IS NOT REMOVED. Nothing was overwritten, so nothing may be unlinked.
		if _, serr := os.Lstat(entry); serr != nil {
			t.Errorf("the named pipe was REMOVED anyway (%v). An entry this destruction may not overwrite is "+
				"one it may not unlink", serr)
		}
	case <-time.After(shredBoundTimeout):
		t.Fatalf("ShredCorpusFile(%s) HAS NOT RETURNED after %s, and it is not going to. open(2) O_WRONLY on "+
			"a named pipe with no reader blocks until one arrives; there is no timeout, context or deadline "+
			"anywhere on this path. /v1/operator/zeroize never answers and the ingest never completes.",
			entry, shredBoundTimeout)
	}
}

// TestDefectClass2_AnOpenableNonFileIsRefusedOnTheDescriptor is the other half of obligation 12's "it is a
// regular file": an object that DOES yield a descriptor and still is not the mission's plaintext. A fifo
// with a reader opens fine under O_NONBLOCK, so the refusal has to come from the fstat and not from the open.
func TestDefectClass2_AnOpenableNonFileIsRefusedOnTheDescriptor(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "corpus.db")
	if err := syscall.Mkfifo(entry, 0o600); err != nil {
		t.Skipf("this host cannot create a named pipe (%v)", err)
	}

	// A reader, so the writer's open SUCCEEDS and the decision must be made about the object behind it.
	reader, rerr := os.OpenFile(entry, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if rerr != nil {
		t.Skipf("cannot open the pipe for reading here (%v)", rerr)
	}
	defer reader.Close()

	done := make(chan error, 1)
	go func() { done <- ShredCorpusFile(entry) }()
	select {
	case verdict := <-done:
		if verdict == nil {
			t.Fatalf("ShredCorpusFile returned nil over a named pipe it successfully OPENED at %s. The open "+
				"succeeding is not the object being a file: without the fstat, the overwrite writes crypto/rand "+
				"INTO A PIPE somebody else is reading.", entry)
		}
		if !strings.Contains(verdict.Error(), "named pipe") {
			t.Errorf("the refusal does not say WHAT it found (%v) — a mode string is not a noun and an "+
				"operator cannot act on one", verdict)
		}
		if _, serr := os.Lstat(entry); serr != nil {
			t.Errorf("the pipe was REMOVED anyway (%v)", serr)
		}
	case <-time.After(shredBoundTimeout):
		t.Fatalf("ShredCorpusFile(%s) has not returned after %s over a pipe WITH a reader", entry, shredBoundTimeout)
	}
}

// TestDefectClass3_ARefusedSymlinkIsLeftWhereItIs is the direction G-PT-k asserts for the hard link and not
// for the link: the refusal must return BEFORE the unlink. This is the exact shape the pre-fix code had —
// the open failed, the cause was recorded, os.Remove unlinked THE LINK, and os.Lstat then read ErrNotExist
// as an absence and returned nil. A vanished link is not a vanished corpus (24STAGE-P3 obligation 2).
func TestDefectClass3_ARefusedSymlinkIsLeftWhereItIs(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "operator-notes.txt")
	if err := os.WriteFile(outside, []byte("the operator's own file"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, "corpus.db.staging")
	if err := os.Symlink(outside, entry); err != nil {
		t.Fatal(err)
	}

	verdict := ShredCorpusFile(entry)
	if verdict == nil {
		t.Fatalf("ShredCorpusFile reported clean over a symlink at %s", entry)
	}
	if _, serr := os.Lstat(entry); serr != nil {
		t.Errorf("the link itself was REMOVED (%v). Unlinking it destroys nothing and hides the evidence: the "+
			"operator's remedy is to go and look at that path, and the next re-walk would read the absence as "+
			"a clean directory.", serr)
	}
	if !strings.Contains(verdict.Error(), outside) {
		t.Errorf("the refusal does not name the TARGET (%v) — obligation 11's whole remedy is that the "+
			"operator can see where the appliance was about to write", verdict)
	}
}

// TestDefectClass4_ADanglingSymlinkIsNotAnAbsence. A dangling link gives ELOOP under O_NOFOLLOW rather than
// ENOENT (measured on this box), and that is the outcome to want: this function cannot tell a dangling link
// from one leading out of the staging directory without following it, and following it is the finding.
func TestDefectClass4_ADanglingSymlinkIsNotAnAbsence(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "corpus.db")
	if err := os.Symlink(filepath.Join(dir, "nothing-is-here"), entry); err != nil {
		t.Fatal(err)
	}
	if verdict := ShredCorpusFile(entry); verdict == nil {
		t.Fatalf("ShredCorpusFile reported clean (nil) over a DANGLING symlink at %s. ENOENT read as an "+
			"absence is how a name disappearing became a corpus disappearing.", entry)
	}
	if _, serr := os.Lstat(entry); serr != nil {
		t.Errorf("the dangling link was removed anyway (%v)", serr)
	}
}

// TestTheOrdinaryCaseSurvivesAllOfIt is the anti-vacuity half, and it is the one that matters most: a bound
// achieved by refusing the ordinary case bricks provision_ingest.go:74, which shreds a prior run's complete
// ingested corpus at the start of EVERY ingest. It goes further than G-PT-k's control by reading the bytes
// back through a held descriptor — refusing to destroy and destroying-without-overwriting are different
// failures with the same verdict.
func TestTheOrdinaryCaseSurvivesAllOfIt(t *testing.T) {
	dir := t.TempDir()
	corpus := filepath.Join(dir, "corpus.db")
	var walSize int
	for _, p := range dbWorkingSet(corpus) {
		body := []byte("sqlite pages\x00" + boundCanary + "\x00" + filepath.Base(p))
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(p, "-wal") {
			walSize = len(body)
		}
	}
	held, oerr := os.Open(corpus + "-wal") // the sidecar, because that is where the plaintext hides
	if oerr != nil {
		t.Fatal(oerr)
	}
	defer held.Close()

	if verdict := ShredCorpusFile(corpus); verdict != nil {
		t.Fatalf("the ordinary in-bound corpus was REFUSED: %v", verdict)
	}
	for _, p := range dbWorkingSet(corpus) {
		if _, serr := os.Lstat(p); serr == nil {
			t.Errorf("%s is still there after the shred", p)
		}
	}
	back := make([]byte, walSize) // the artefact's own length: a short read here would measure nothing
	if _, rerr := held.ReadAt(back, 0); rerr != nil && !errors.Is(rerr, io.EOF) {
		t.Fatalf("could not read the unlinked sidecar back: %v", rerr)
	}
	if strings.Contains(string(back), boundCanary) {
		t.Errorf("the sidecar was UNLINKED WITHOUT BEING OVERWRITTEN: the canary is still readable on the "+
			"medium at %s-wal. A bound that skips the overwrite is a bare os.Remove with extra steps.", corpus)
	}
}
