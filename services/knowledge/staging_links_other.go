//go:build !unix

package knowledge

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// destructionOpenFlags asks for nothing here, and the consequence is stated rather than discovered: this
// platform has no O_NOFOLLOW, so obligation 11 (gates/zeroize-plaintext/CONTRACT.md §6) is not enforced at
// the open. What backstops it is obligation 12 — hardLinkCount below cannot answer, so descriptorRefusal
// refuses EVERY artefact BEFORE a byte is written and BEFORE the unlink. A symlink is therefore opened
// (which writes nothing) and then refused, rather than followed and overwritten.
//
// That is the same "the appliance can never finish a zeroize" consequence hardLinkCount already carries
// here, for the same reason, and it costs nothing today because this platform cannot provision a mission at
// all (newRAMScratch needs /dev/shm, ramscratch_other.go).
const destructionOpenFlags = 0

// pinnedDirOpenFlags asks for nothing here either, and the consequence is stated rather than discovered: with
// no O_NOFOLLOW and no O_DIRECTORY, obligation 15 (gates/zeroize-staging/CONTRACT.md §14) is not enforced at
// the directory open, so a REPLACED staging directory is not refused there. What backstops it is the same
// thing that backstops obligation 11 on this platform: hardLinkCount cannot answer, so descriptorRefusal
// refuses EVERY artefact before a byte is written and before the unlink.
//
// It costs nothing today for the third time and for the same reason — this platform cannot provision a
// mission at all (newRAMScratch needs /dev/shm, ramscratch_other.go).
const pinnedDirOpenFlags = 0

// pinnedDir carries a NAME here and not a descriptor, and the consequence is stated rather than discovered:
// this platform has no `openat`/`unlinkat`/`fstatat` in the standard library and no `O_DIRECTORY` to pin
// with, so obligation 17 (gates/zeroize-staging/CONTRACT.md §16, OPEN-FINDINGS 24STAGE-P9) is NOT enforced
// here — the artefact's pathname is re-resolved from its first component at each of the three calls exactly
// as it was before the fix, and a directory swapped between the check and the open is not caught.
//
// What backstops it is the same thing that backstops obligations 11 and 15 on this platform, for the fourth
// time: hardLinkCount cannot answer, so descriptorRefusal refuses EVERY artefact before a byte is written and
// before the unlink. And it costs nothing today for the fourth time and for the same reason — this platform
// cannot provision a mission at all (newRAMScratch needs /dev/shm, ramscratch_other.go).
//
// It is a hole with a name, not a silence. A platform that grows the *at family grows this with it.
type pinnedDir struct{ path string }

func pinDirectory(dir string) (*pinnedDir, error) {
	f, err := os.OpenFile(dir, pinnedDirOpenFlags, 0) // #nosec G304 -- the directory is what is being examined
	if err != nil {
		return nil, err
	}
	_ = f.Close() // there is nothing this platform can do with the descriptor: see the type's comment
	return &pinnedDir{path: dir}, nil
}

func (p *pinnedDir) close() {}

func (p *pinnedDir) display(name string) string { return filepath.Join(p.path, name) }

func (p *pinnedDir) openForWrite(name string) (*os.File, error) {
	return os.OpenFile(p.display(name), os.O_WRONLY|destructionOpenFlags, 0) // #nosec G304 -- see the type comment
}

func (p *pinnedDir) remove(name string) error { return os.Remove(p.display(name)) }

func (p *pinnedDir) entryPresent(name string) (bool, error) {
	if _, err := os.Lstat(p.display(name)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// openRefusedALink, openFoundNothingWritable and openFoundNoDirectory cannot be answered here: each names a
// POSIX errno. They say no rather than guessing, which routes the failure to shredFile's ordinary cause path
// — where the Lstat oracle, not the open, still has the last word on whether anything is left.
func openRefusedALink(error) bool { return false }

func openFoundNothingWritable(error) bool { return false }

func openFoundNoDirectory(error) bool { return false }

// hardLinkCount cannot be answered on this platform, and it says so rather than guessing 1.
//
// The consequence is stated rather than discovered: ShredStagingDir refuses every regular file here, so it
// can never return nil, so a zeroize can never complete. That is obligation 5 applied honestly — a bound the
// destruction cannot establish is not a bound — and it costs nothing today, because this platform cannot
// provision a mission either (newRAMScratch needs /dev/shm, ramscratch_other.go). It is recorded as H-p4-1 in
// TODO-24STAGE-P4-24SWEEP-P3-builder.md, because "the appliance can never finish a zeroize" is precisely the
// shape CONTRACT.md §7's anti-vacuity control exists to forbid, and a platform bound belongs in the contract
// rather than in this file's silence.
func hardLinkCount(os.FileInfo) (uint64, bool) { return 0, false }

// deviceOf cannot be answered here either, and the consequence is the same one, stated rather than
// discovered: an entry whose filesystem cannot be established is refused (obligation 10), which on this
// platform is every entry. See hardLinkCount — this platform cannot provision a mission at all.
func deviceOf(os.FileInfo) (uint64, bool) { return 0, false }

// inodeOf cannot be answered here, and the consequence is the SAME REFUSAL for the third time: an object whose
// identity cannot be established cannot be shown to be the object the traversal classified (obligation 11,
// gates/zeroize-staging/CONTRACT.md §12), so it is not overwritten and not unlinked.
//
// It is stated separately rather than folded into deviceOf's sentence because the two are independent
// questions, and a platform that grows one of them must not be read as having grown both.
func inodeOf(os.FileInfo) (uint64, bool) { return 0, false }

// allocatedBytes and availableBytes answer "can this overwrite be carried out on this volume" (obligation
// 8). Unanswerable here, and shredFile's own reading of that is to PROCEED with a bounded overwrite rather
// than to refuse: the working set is bounded by the buffer whatever the answer, and declining to destroy
// plaintext because a statfs could not be made is the wrong direction for this function. The staging
// traversal takes the other answer, and on this platform it has already refused the entry.
func allocatedBytes(os.FileInfo) (int64, bool) { return 0, false }

func availableBytes(string) (int64, bool) { return 0, false }
