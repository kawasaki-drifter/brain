//go:build unix

package knowledge

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// StoreLock is an exclusive, host-local lock on a store path, acquired before ANY process opens
// store.db and held for that process's entire serving lifetime — the single-instance invariant
// docs/01 assumes but, before this, never enforced. 24RETR-P5's own corruption trace (this repo's
// CLAUDE.md) named the mechanism precisely: `launchctl bootout` initiates shutdown but does not block
// until `scd` has actually exited (measured 5-15s to fully seal), and a relaunch inside that window
// spawns a SECOND `scd` against the SAME store path while the first is still live. Two processes
// writing the same store.db is the corruption; the race is only what supplies the second process.
// This closes the "corruption requires two processes, which the system forbids" gap by making a
// second process against the same store impossible to reach silently.
//
// flock(2), not a pidfile: a pidfile can go stale (the writer crashes, the file survives, a later
// reader has no way to know the pid it names is dead). flock's own kernel-held lock is automatically
// released when the holding process exits for ANY reason, including SIGKILL — exactly what a
// crash-then-relaunch drill needs to survive without a manual unlock step (STEP 1b(iii)'s own bar).
type StoreLock struct {
	f *os.File
}

// lockPath is the store path with a fixed suffix — a SEPARATE file from store.db itself, never the
// database file. flock-ing store.db directly would contend with SQLite's own internal locking (which
// uses fcntl byte-range locks, a different mechanism, on a different granularity) for no benefit, and
// a corrupt or half-written store.db must never block acquiring the exclusive right to inspect or
// repair it.
func lockPath(storePath string) string {
	return storePath + ".lock"
}

// AcquireStoreLock takes the exclusive lock or fails LOUD and immediately — LOCK_NB, never a blocking
// LOCK_EX: a second instance must never wait silently for the first to exit, because "wait" is
// indistinguishable from "hang" to an operator watching a boot sequence, and the whole point of this
// lock is to convert the historical race into an immediate, diagnosable refusal. (This repo's own
// standing rule from the corruption history this closes: "the fix is not a different stop command; it
// is waiting for CONFIRMED exit instead of a fixed sleep" — applied here at ACQUISITION, so a second
// process gets its answer in microseconds rather than by timing out a guess.)
//
// On success, the lock file is truncated and our own pid is written into it — not because flock
// itself needs this (the kernel already knows who holds it), but because a FAILING second process has
// no kernel API to ask "who holds this"; reading the file's content is the only way to name the
// holder in the refusal's own log line.
func AcquireStoreLock(storePath string) (*StoreLock, error) {
	f, err := os.OpenFile(lockPath(storePath), os.O_CREATE|os.O_RDWR, 0o600) // #nosec G302 -- lock marker, not secret material
	if err != nil {
		return nil, fmt.Errorf("opening store lock file: %w", err)
	}
	if ferr := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); ferr != nil {
		holder := readLockHolder(f)
		_ = f.Close()
		return nil, &StoreLockHeldError{Path: storePath, HolderPID: holder}
	}
	if terr := f.Truncate(0); terr != nil {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		_ = f.Close()
		return nil, fmt.Errorf("truncating store lock file: %w", terr)
	}
	if _, werr := f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0); werr != nil {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		_ = f.Close()
		return nil, fmt.Errorf("writing pid to store lock file: %w", werr)
	}
	_ = f.Sync()
	return &StoreLock{f: f}, nil
}

// Release unlocks and closes the lock file. The caller (main's shutdown sequence) is responsible for
// registering this to run LAST — after the seal has completed — per 1a's own requirement ("held
// through sealing, released only after the seal completes"); this type does not enforce ordering
// itself, the same posture main.go's existing shutdownVerdict/defer-ordering discipline already takes
// for the seal's own close.
func (l *StoreLock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	uerr := unix.Flock(int(l.f.Fd()), unix.LOCK_UN)
	cerr := l.f.Close()
	if uerr != nil {
		return uerr
	}
	return cerr
}

// readLockHolder is best-effort: a failure to parse (empty file, a benign race between the holder's
// own Flock and WriteAt) reports pid 0, named honestly by StoreLockHeldError rather than guessed.
func readLockHolder(f *os.File) int {
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	pid, err := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if err != nil {
		return 0
	}
	return pid
}

// StoreLockHeldError is returned when AcquireStoreLock cannot get the exclusive lock — another live
// process holds it. HolderPID is 0 when the holder's pid could not be read from the lock file.
type StoreLockHeldError struct {
	Path      string
	HolderPID int
}

func (e *StoreLockHeldError) Error() string {
	if e.HolderPID != 0 {
		return fmt.Sprintf("store %q is already open by process pid %d", e.Path, e.HolderPID)
	}
	return fmt.Sprintf("store %q is already open by another process (pid unknown)", e.Path)
}
