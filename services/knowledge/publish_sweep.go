package knowledge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SweepOrphanedPublish removes .tmp-* orphan files beside a sealed store path — ciphertext fragments a
// killed publishSealedCiphertext left behind before it could either rename (publish) or defer-remove the
// temp it created. Called from OpenSealed at every boot, before the mission is served.
//
// OPEN-FINDINGS 24SPILL-P41 (MED). publishSealedCiphertext creates a temp in the same directory as the
// sealed store, writes the full new ciphertext to it, syncs, renames (publish) and then the deferred
// os.Remove runs — but the defer only runs on RETURN. A SIGKILL between the write and the rename
// (or from launchd's group kill at ExitTimeOut) leaves a .tmp-* file holding the full ciphertext. Nothing
// on this box has ever removed it: the scratch sweep reclaims the RAM-scratch orphan and this one
// accumulates. Four orphans fill a 220 MB durable volume, after which every Close() permanently refuses
// to seal (measured: free 183 MB → 141 → 98 → 56 → 14 MB, then "no space left on device").
//
// THE PREDICATE IS CONSERVATIVE IN BOTH DIRECTIONS:
//   - only files whose name matches the specific sealedPath's base+".tmp-*" pattern — never any
//     other file in the directory, never a file another mission published.
//   - only files whose mode is regular (not symlinks, not directories) — a symlink at a .tmp-* name
//     is not an orphan of a crashed publish.
//
// CANNOT TAKE THE MISSION ITSELF: the sealed store's own name does not match the .tmp-* glob. A temp
// that has been renamed (published as the new sealed store) is already the sealed store and has the
// sealed store's name; it cannot be reached by this predicate. Concurrent races are bounded: this is
// called from OpenSealed, before a new publish can start in this process, so any .tmp-* found belongs
// to a predecessor and not to a concurrent in-process publish (docs/00: ONE workspace).
//
// BEST-EFFORT, PER-FILE: a file that cannot be removed is reported and does not stop the sweep reaching
// the others — the same discipline cryptoshred applies to the shred halves.
func SweepOrphanedPublish(sealedPath string) (removed []string, errs []error) {
	dir := filepath.Dir(sealedPath)
	pattern := filepath.Base(sealedPath) + ".tmp-*"

	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		errs = append(errs, fmt.Errorf("orphan publish sweep: glob %q: %w", pattern, err))
		return removed, errs
	}

	for _, m := range matches {
		fi, serr := os.Lstat(m) // Lstat: refuse to chase a symlink — the orphan is a regular file
		if serr != nil {
			errs = append(errs, fmt.Errorf("orphan publish sweep: stat %q: %w", m, serr))
			continue
		}
		if !fi.Mode().IsRegular() {
			// A non-regular file at a .tmp-* name is not an orphan of a crashed publish. Leave it alone
			// rather than silently removing something the operator may have placed there.
			errs = append(errs, fmt.Errorf("orphan publish sweep: %q is a %s, not a regular file — "+
				"skipped (an orphan ciphertext temp is always a regular file)", m, fi.Mode().Type()))
			continue
		}
		if rerr := os.Remove(m); rerr != nil {
			errs = append(errs, fmt.Errorf("orphan publish sweep: removing %q (%d bytes): %w",
				m, fi.Size(), rerr))
			continue
		}
		removed = append(removed, strings.TrimPrefix(m, dir+string(filepath.Separator)))
	}
	return removed, errs
}
