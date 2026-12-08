//go:build unix

package knowledge

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// destructionOpenFlags are the flags the DESTRUCTION opens an artefact with, and each one is an obligation
// rather than a preference (gates/zeroize-plaintext/CONTRACT.md §6, OPEN-FINDINGS 24STAGE-P6).
//
// They live here, beside hardLinkCount, because seal_db.go carries NO BUILD TAG and syscall.O_NOFOLLOW does
// not exist on every platform Go compiles for. This file pair is already the platform seam for every
// question the destruction asks about an object; the flags it must ask them THROUGH belong in it too.
//
//   - O_NOFOLLOW is obligation 11. open(2) follows a symlink, and shredFile's open used to be the whole
//     mechanism by which a name outside the staging directory got overwritten with crypto/rand and reported
//     clean. MEASURED on this box: it gives ELOOP on a symlink whose target exists AND on a dangling one —
//     the second matters, because ENOENT there would have been read as an absence and answered nil.
//   - O_NONBLOCK is obligation 12's precondition, and it is the difference between a refusal and a HANG.
//     open(2) O_WRONLY on a named pipe with no reader BLOCKS FOREVER, so an fstat that decides the bound is
//     never reached — MEASURED: ShredCorpusFile over a fifo at <staging>/corpus.db.staging had not returned
//     after 8s, which is the hang G-STG-k gates in the TRAVERSAL, at the entry point that performs none.
//     It has no effect on regular-file I/O (measured: WriteAt and Sync both nil under it), which is the only
//     reason it is safe to ask for on the one irreversible path in the product.
const destructionOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// pinnedDirOpenFlags are the flags the destruction opens the DIRECTORY IT WAS POINTED AT with, and they are
// obligation 15 (gates/zeroize-staging/CONTRACT.md §14, OPEN-FINDINGS 24STAGE-P8).
//
// The same O_NOFOLLOW, one component up, for a reason destructionOpenFlags' own comment states and then does
// not follow through on: O_NOFOLLOW constrains ONLY THE FINAL COMPONENT of a pathname. At the five
// ShredCorpusFile sites the final component is `corpus.db` (or a sidecar) and the directory above it is the
// operator's staging path — so a staging directory REPLACED BY A SYMLINK pointed the same fixed name at
// somewhere else entirely, and the destruction overwrote and unlinked what it found there and RETURNED nil.
//
// O_DIRECTORY is the second half and it is not decoration: without it a staging path that is a regular file
// (or a fifo, or a device) opens successfully and the refusal never fires, so the flag is what makes "that
// directory must be a directory rather than a NAME for one" a question the kernel answers.
//
// ASKED OF THE KERNEL, NOT OF AN LSTAT'S MODE BIT, for the reason openRefusedALink gives below: an
// lstat-then-open is two decisions about two different objects.
//
// [RETRACTED 2026-07-30] This comment used to finish: "It does not close the window between THIS decision and
// the destruction's own open — that is §12's TIME axis, which §14 explicitly does not gate at these sites and
// which is recorded as a residual rather than implied away." The residual was recorded accurately and then
// MEASURED — OPEN-FINDINGS 24STAGE-P9 (HIGH, prover pass 46): a directory swap landing in that window
// destroyed an operator artefact outside the validated directory, 5/5 runs, with the call returning <nil>.
// The window is closed by pinnedDir below: the descriptor this open returns is now KEPT, and the artefact's
// final component is resolved through it. Obligation 17.
const pinnedDirOpenFlags = syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_DIRECTORY

// pinnedDir is THE DIRECTORY THE DESTRUCTION VALIDATED, HELD OPEN — obligation 17
// (gates/zeroize-staging/CONTRACT.md §16, OPEN-FINDINGS 24STAGE-P9).
//
// THE DEFECT IT CLOSES: `pointedAtDirRefusal` opened the directory, asked the kernel whether it was a
// directory rather than a NAME for one — and then CLOSED IT. `shredTarget` opened the artefact by re-resolving
// the same pathname from its first component, so the object that ANSWERED the check and the object the final
// component was resolved THROUGH were the same only by assumption. A check and a use over one NAME are two
// decisions about two objects; what makes them one decision about one object is the DESCRIPTOR.
//
// MEASURED by the prover with an atomic `RENAME_SWAP` landing between the two calls: an operator artefact
// outside the validated directory UNLINKED 5/5 runs, `ShredCorpusFile` returning `<nil>`, and the refusal the
// operator reads saying *"Nothing was overwritten and nothing was unlinked"* in the same call that unlinked
// their file.
//
// WHY THE *at FAMILY AND NOT os.Root, MEASURED BEFORE IT WAS CHOSEN. `os.Root` FOLLOWS a relative in-root
// symlink even when the open asks for `O_NOFOLLOW` (the same behaviour H-p7-1 recorded from the other side),
// and it declines an ESCAPING one with an error that is not `ELOOP`. Either one moves obligation 11's
// final-component refusals off the branches that carry them — and at these five sites nothing classified the
// artefact, so `want` is nil and `identityRefusal` would not catch what the flags stopped catching.
// `openat`/`unlinkat`/`fstatat` keep every errno exactly where it was (measured through a pinned dirfd:
// symlink ⇒ ELOOP, fifo with no reader ⇒ ENXIO, missing ⇒ ENOENT, regular ⇒ opens and writes), so this is a
// RE-ANCHORING of the existing decisions and not a new set of them.
//
// darwin's stdlib `syscall` has no `Openat` (measured: undefined), so the calls come from `golang.org/x/sys/unix`,
// which is already in this module's graph — nothing is downloaded, which matters on an appliance built offline.
type pinnedDir struct {
	f    *os.File // owns the descriptor's lifetime; the fd is what everything below resolves through
	path string   // DISPLAY ONLY — what the operator reads. Nothing here resolves it a second time.
}

// pinDirectory opens dir the way obligation 15 requires and KEEPS it. The error is the open's, unwrapped, so
// pointedAtDirRefusal can classify it exactly as it classified the old throw-away open's.
func pinDirectory(dir string) (*pinnedDir, error) {
	f, err := os.OpenFile(dir, pinnedDirOpenFlags, 0) // #nosec G304 -- the directory is what is being examined
	if err != nil {
		return nil, err
	}
	return &pinnedDir{f: f, path: dir}, nil
}

// close releases the pin. A nil pin closes nothing: "the directory is not there" is a state this destruction
// has to be able to hold without a special case at every call site.
func (p *pinnedDir) close() {
	if p == nil || p.f == nil {
		return
	}
	_ = p.f.Close()
}

// display renders the artefact's absolute path for the operator. It is not resolved and nothing is opened
// through it.
func (p *pinnedDir) display(name string) string { return filepath.Join(p.path, name) }

// openForWrite opens the artefact THROUGH THE PINNED DIRECTORY, with destructionOpenFlags unchanged — the
// same O_NOFOLLOW and the same O_NONBLOCK, so obligations 11 and 12 keep their kernel-answered branches.
func (p *pinnedDir) openForWrite(name string) (*os.File, error) {
	fd, err := unix.Openat(int(p.f.Fd()), name, os.O_WRONLY|destructionOpenFlags, 0)
	if err != nil {
		return nil, &os.PathError{Op: "openat", Path: p.display(name), Err: err}
	}
	return os.NewFile(uintptr(fd), p.display(name)), nil //nolint:gosec // the fd is this call's own
}

// remove unlinks the entry THROUGH THE PINNED DIRECTORY. It is the second of the three re-derivations
// 24STAGE-P7 named, and the reason it needs the pin as much as the open does is that unlinking the wrong
// object is not recoverable by noticing afterwards.
func (p *pinnedDir) remove(name string) error {
	if err := unix.Unlinkat(int(p.f.Fd()), name, 0); err != nil {
		return &os.PathError{Op: "unlinkat", Path: p.display(name), Err: err}
	}
	return nil
}

// entryPresent is the ORACLE through the pin, and it is AT_SYMLINK_NOFOLLOW for the same reason the oracle
// was Lstat and not Stat: what has to be gone is the DIRECTORY ENTRY, and a dangling symlink left by a partial
// removal is not an absence.
//
// It answers (false, nil) for absent, (true, nil) for present, and (false, err) for "I could not tell" —
// which is never "it is gone".
func (p *pinnedDir) entryPresent(name string) (bool, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(int(p.f.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, &os.PathError{Op: "fstatat", Path: p.display(name), Err: err}
	}
	return true, nil
}

// openFoundNoDirectory reports whether an open(2) failure with pinnedDirOpenFlags means the path is not a
// directory at all — ENOTDIR, which is what O_DIRECTORY gives back for a regular file, a fifo or a device.
func openFoundNoDirectory(err error) bool { return errors.Is(err, syscall.ENOTDIR) }

// openRefusedALink reports whether an open(2) failure is the kernel declining a SYMLINK because of
// O_NOFOLLOW. It is asked of the ERROR the kernel returned rather than of a second lstat, and that is the
// point: an lstat-then-open is two decisions about two different objects with a window between them.
//
// [RETRACTED 2026-07-30] This comment used to finish that sentence with "...which is the race obligation 12
// exists to close", and that claim was FALSE — OPEN-FINDINGS 24STAGE-P7 (HIGH, prover pass 42). O_NOFOLLOW
// constrains only the FINAL COMPONENT of a pathname, so obligations 11 and 12 close the window about the
// object at the END of the path and leave every INTERMEDIATE directory re-resolved at each call. Measured with
// both obligations green: the operator's 69 MB file outside the staging root overwritten with crypto/rand and
// unlinked. What this line does establish is real and narrower than what it claimed; obligation 11 of
// gates/zeroize-staging/CONTRACT.md §12 is what closes the rest, and it is the PIN and the classified identity
// (see destructionTarget), not a flag.
func openRefusedALink(err error) bool { return errors.Is(err, syscall.ELOOP) }

// openFoundNothingWritable reports whether an open(2) failure means there is no object here that can be
// opened for writing at all — ENXIO, which under O_NONBLOCK is what a named pipe with no reader gives back
// (measured on this box) and what a device node with nothing behind it gives back.
//
// It is a REFUSAL and not a cause, for the reason obligation 12 gives: a bound that has to be decided about
// the object that gets written cannot be decided about an object that never yields a descriptor, and
// "I could not establish it" is never "it is gone".
func openFoundNothingWritable(err error) bool { return errors.Is(err, syscall.ENXIO) }

// hardLinkCount reports how many NAMES the entry's bytes have, and whether that could be established at all.
//
// It exists because os.FileInfo has no portable link count and staging_shred.go carries no build tag
// (gates/zeroize-staging/CONTRACT.md §7: "the gate observes the effect and says nothing about the
// mechanism"). st.Nlink is uint16 on darwin and uint64 on linux, hence the conversion rather than a bare
// return: this file compiles for both, and the caller only ever compares against 1.
//
// The ok result is not decoration. A count that could not be read is the difference between "these bytes
// have one name" and "I do not know how many names these bytes have", and obligation 5 turns on that
// distinction: "I could not establish it" is never "it is gone".
func hardLinkCount(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return uint64(st.Nlink), true
}

// inodeOf reports WHICH OBJECT on its filesystem the entry is, and whether that could be established.
//
// It is the second half of obligation 11 (gates/zeroize-staging/CONTRACT.md §12, OPEN-FINDINGS 24STAGE-P7) and
// it reads the SAME *syscall.Stat_t the link count and the device come from — st_ino sits beside st_dev and
// always has, which is why the sixth axis needed no new platform split either.
//
// It is meaningless ALONE and that is worth stating in the file rather than only in the contract: an inode
// number is unique only within a filesystem, so the pair (st_dev, st_ino) is the identity and either half on
// its own is a coincidence waiting to happen. See objectIdentity.
//
// The ok result carries the weight it does above: "this is the object the traversal classified" and "I do not
// know which object this is" are different answers, and only the first one licenses an overwrite.
func inodeOf(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return uint64(st.Ino), true //nolint:unconvert // Ino is uint64 on darwin and linux; the conversion is the contract
}

// deviceOf reports which FILESYSTEM the entry is on, and whether that could be established.
//
// It is obligation 10 (gates/zeroize-staging/CONTRACT.md §10) and it reads the SAME *syscall.Stat_t the
// link count comes from, which is why the fifth axis needed no new platform split: st_dev sits beside
// st_nlink and always has. st.Dev is int32 on darwin and uint64 on linux, hence the conversion; the caller
// only ever compares two of them for equality.
//
// The ok result carries the same weight it does above: "these bytes are on the root's filesystem" and "I
// do not know which filesystem these bytes are on" are different answers, and only the first one licenses
// a destruction.
func deviceOf(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return uint64(st.Dev), true //nolint:unconvert,gosec // Dev is int32 on darwin and uint64 on linux
}

// allocatedBytes reports what the artefact actually OCCUPIES, as opposed to what it claims. The gap
// between the two is 24STAGE-P5: a file truncated out to 1<<52 that occupies one block is a regular file
// with mission plaintext in it, one name, and an apparent size no destruction can process.
//
// st_blocks is in 512-byte units on both darwin and linux by definition (not st_blksize units), and it is
// the only portable way to see through a sparse extent.
func allocatedBytes(fi os.FileInfo) (int64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return int64(st.Blocks) * 512, true
}

// availableBytes reports how much room the volume holding path has left for an unprivileged writer
// (f_bavail, not f_bfree — the reserve is not the destruction's to spend).
//
// Statfs and not a size the caller supplies: the question "can this overwrite be carried out" is a
// question about the VOLUME, and the artefact is on whichever one it is on. That is also why it takes a
// path rather than an *os.File — the entry may be one this function must NOT open.
func availableBytes(path string) (int64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), true //nolint:gosec,unconvert // Bsize is uint32 on darwin, int64 on linux
}
