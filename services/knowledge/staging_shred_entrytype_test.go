package knowledge

// BUILDER'S OWN TESTS — they do not count as a gate (PROMPT-BUILD.md §3) and they are not evidence of
// anything. They exist because five behaviours of the 24STAGE-P3 fix are decided by the implementation and
// observed by NO gate: an in-bound link must not block the zeroize, an out-of-bound one must be refused
// without touching its target, a fifo must not HANG the one irreversible act (measured pre-fix: shredFile's
// os.OpenFile(p, O_WRONLY, 0) blocked >4s waiting for a reader), a staging path that resolves to a regular
// file is a configuration refusal, and a dangling one holds nothing. Each is argued in
// REPORT-24STAGE-P3-24SWEEP-P2-builder.md; H-p3-1 and H-p3-2 say which of them nothing gates.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const entryTypeCanary = "STG-ENTRYTYPE-CANARY-7712"

func plantEntryTypeFixture(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("pages\x00"+entryTypeCanary+"\x00pages"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// P1: an inner symlink whose target is INSIDE the dir is pruned; the zeroize COMPLETES.
func TestStagingEntryType_InBoundLink(t *testing.T) {
	d := t.TempDir()
	plantEntryTypeFixture(t, filepath.Join(d, "corpus.db"))
	if err := os.Symlink(filepath.Join(d, "corpus.db"), filepath.Join(d, "alias.db")); err != nil {
		t.Fatal(err)
	}
	if err := ShredStagingDir(d); err != nil {
		t.Fatalf("in-bound link must not block the shred: %v", err)
	}
	gone, gerr := stagingPlaintextGone(d, operatorSupplied)
	if !gone || gerr != nil {
		t.Fatalf("want (true,nil), got (%v,%v) — a zeroize that cannot complete", gone, gerr)
	}
	t.Logf("OK: in-bound link pruned, zeroize completes")
}

// P2: an inner symlink OUT of the dir — target untouched, refusal named, Gone false.
func TestStagingEntryType_OutOfBoundLink(t *testing.T) {
	base := t.TempDir()
	d := filepath.Join(base, "staging")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(base, "operator", "notes.txt")
	plantEntryTypeFixture(t, out)
	orig, _ := os.ReadFile(out)
	if err := os.Symlink(out, filepath.Join(d, "corpus.db.staging")); err != nil {
		t.Fatal(err)
	}
	plantEntryTypeFixture(t, filepath.Join(d, "corpus.db"))

	err := ShredStagingDir(d)
	if err == nil {
		t.Fatal("out-of-bound link must be REFUSED, not reported clean")
	}
	if !strings.Contains(err.Error(), "OUTSIDE") {
		t.Fatalf("refusal does not name the reason: %v", err)
	}
	got, rerr := os.ReadFile(out)
	if rerr != nil || string(got) != string(orig) {
		t.Fatalf("the operator's file was touched: %v", rerr)
	}
	if b, e := os.ReadFile(filepath.Join(d, "corpus.db")); e == nil && strings.Contains(string(b), entryTypeCanary) {
		t.Fatal("the ordinary artefact beside the link was abandoned")
	}
	gone, gerr := stagingPlaintextGone(d, operatorSupplied)
	if gone {
		t.Fatalf("Gone must not say true over an unreachable path (err=%v)", gerr)
	}
	t.Logf("OK: refused, target byte-identical, neighbour destroyed, Gone=(%v,%v)", gone, gerr)
}

// P3: a FIFO does not hang the one irreversible act. Pre-fix this blocks forever in shredFile.
func TestStagingEntryType_FifoDoesNotHang(t *testing.T) {
	d := t.TempDir()
	plantEntryTypeFixture(t, filepath.Join(d, "corpus.db"))
	if err := syscall.Mkfifo(filepath.Join(d, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- ShredStagingDir(d) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a fifo must be refused, not silently ignored")
		}
		t.Logf("OK: fifo refused without opening it: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("HUNG on a fifo — shredFile opened O_WRONLY on a named pipe")
	}
}

// P4: the staging path resolving to a REGULAR FILE is a refusal, and the operator's file survives.
func TestStagingEntryType_RootIsAFile(t *testing.T) {
	base := t.TempDir()
	p := filepath.Join(base, "notafile-dir")
	plantEntryTypeFixture(t, p)
	err := ShredStagingDir(p)
	if err == nil {
		t.Fatal("want a configuration refusal")
	}
	if _, serr := os.Stat(p); serr != nil {
		t.Fatalf("the operator's path was DESTROYED: %v", serr)
	}
	t.Logf("OK: refused, path intact: %v", err)
}

// P5: a dangling staging path holds nothing and must not strand the boot sweep.
func TestStagingEntryType_DanglingRoot(t *testing.T) {
	base := t.TempDir()
	link := filepath.Join(base, "staging-link")
	if err := os.Symlink(filepath.Join(base, "nope"), link); err != nil {
		t.Fatal(err)
	}
	if err := ShredStagingDir(link); err != nil {
		t.Fatalf("dangling root must be nil, got %v", err)
	}
	if _, serr := os.Lstat(link); serr != nil {
		t.Fatal("the dangling link itself was removed — that is the operator's path")
	}
	gone, gerr := stagingPlaintextGone(link, operatorSupplied)
	if !gone || gerr != nil {
		t.Fatalf("want (true,nil), got (%v,%v)", gone, gerr)
	}
	t.Logf("OK: dangling root is nothing-there, path intact")
}
