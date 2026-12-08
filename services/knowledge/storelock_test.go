//go:build unix

package knowledge

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestAcquireStoreLock_SecondAcquireFailsLoud(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.db")

	first, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	defer func() { _ = first.Release() }()

	_, err = AcquireStoreLock(storePath)
	if err == nil {
		t.Fatal("expected the second acquire against the same store path to fail while the first is held")
	}
	held, ok := err.(*StoreLockHeldError)
	if !ok {
		t.Fatalf("expected *StoreLockHeldError, got %T: %v", err, err)
	}
	if held.HolderPID != os.Getpid() {
		t.Fatalf("expected the holder pid to be this test process (%d), got %d", os.Getpid(), held.HolderPID)
	}
	if held.Path != storePath {
		t.Fatalf("expected the error to name the store path %q, got %q", storePath, held.Path)
	}
}

// AcquireStoreLock must return IMMEDIATELY on contention -- LOCK_NB, never a blocking wait. This is
// the "never waits silently, never proceeds" half of 1a: a test that hangs here would itself prove
// the wrong implementation was shipped.
func TestAcquireStoreLock_NonBlocking(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.db")

	first, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	defer func() { _ = first.Release() }()

	done := make(chan struct{})
	go func() {
		_, _ = AcquireStoreLock(storePath)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("second acquire did not return promptly -- it must fail fast, not block")
	}
}

func TestAcquireStoreLock_ReleaseThenReacquireSucceeds(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.db")

	first, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("release: %v", err)
	}

	second, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("expected a fresh acquire to succeed after release, got: %v", err)
	}
	defer func() { _ = second.Release() }()
}

// A crashed holder (no clean Release call at all -- the process just stops, the fd closes with it)
// must not leave the lock stuck. flock is held by the FILE DESCRIPTOR's lifetime, not by any marker
// this package writes, so simulating "the process is gone" here is exactly "the fd is closed without
// calling Release" -- this is STEP 1b(iii)'s unit-level analogue; the drill itself proves it against a
// REAL SIGKILL of a real process, this proves the mechanism the drill depends on.
func TestAcquireStoreLock_CrashedHolderDoesNotDeadlockReacquire(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.db")

	first, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	// Simulate a crash: close the underlying fd directly, WITHOUT calling Release (which would
	// unlock explicitly) -- flock's kernel-held lock is released as a consequence of the descriptor
	// closing, the same event a SIGKILL produces, not by any cooperative unlock.
	if cerr := first.f.Close(); cerr != nil {
		t.Fatalf("closing the fd to simulate a crash: %v", cerr)
	}

	second, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("expected the lock to be reacquirable after the holder's fd closed (crash), got: %v", err)
	}
	defer func() { _ = second.Release() }()
}

func TestAcquireStoreLock_WritesOwnPIDNotSomeoneElses(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.db")

	l, err := AcquireStoreLock(storePath)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer func() { _ = l.Release() }()

	buf, err := os.ReadFile(lockPath(storePath))
	if err != nil {
		t.Fatalf("reading lock file: %v", err)
	}
	if got := string(buf); got != strconv.Itoa(os.Getpid()) {
		t.Fatalf("expected the lock file to contain this process's own pid %d, got %q", os.Getpid(), got)
	}
}
