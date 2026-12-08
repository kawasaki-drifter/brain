//go:build !darwin

package knowledge

import (
	"os"
	"path/filepath"
)

// SweepOrphanedScratch removes orphaned tmpfs scratch dirs (Linux /dev/shm/sc-*) from crashed prior
// missions. Same one-workspace invariant as darwin: any sc-* at startup is an orphan (24L23-F2).
func SweepOrphanedScratch() (detached []string, errs []error) {
	matches, _ := filepath.Glob("/dev/shm/sc-*")
	for _, dir := range matches {
		fi, err := os.Stat(dir)
		if err != nil || !fi.IsDir() {
			continue
		}
		if rerr := os.RemoveAll(dir); rerr != nil {
			errs = append(errs, rerr)
			continue
		}
		detached = append(detached, dir)
	}
	return detached, errs
}
