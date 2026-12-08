//go:build !unix

package knowledge

import "fmt"

// StoreLock's real implementation needs flock(2) (storelock.go, //go:build unix), which covers every
// platform this appliance actually targets — darwin (the product) and linux (CI, per
// ramscratch_other.go's own note). This stub exists only so `go build ./...` does not fail entirely
// on a platform neither serves a mission on today; it fails CLOSED rather than silently skipping the
// lock, the same posture staging_links_other.go already takes for the platform gaps it names.
type StoreLock struct{}

// AcquireStoreLock refuses outright: a platform this package cannot flock on is a platform this
// single-instance protection cannot make good on, and "serve unprotected" is the one answer this
// finding exists to rule out (this repo's own invariant: correctness that depends on operator
// discipline is a finding, not a fix).
func AcquireStoreLock(storePath string) (*StoreLock, error) {
	return nil, fmt.Errorf("store lock: unsupported platform for %q — flock(2) unavailable outside unix", storePath)
}

func (l *StoreLock) Release() error { return nil }

// StoreLockHeldError mirrors the unix build's type so callers can type-assert on either platform
// without a build-tagged switch of their own.
type StoreLockHeldError struct {
	Path      string
	HolderPID int
}

func (e *StoreLockHeldError) Error() string {
	return fmt.Sprintf("store %q is already open by another process", e.Path)
}
