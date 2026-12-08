//go:build !darwin

package knowledge

import (
	"fmt"
	"os"
	"strings"
)

// newRAMScratch uses Linux tmpfs (/dev/shm) for the RAM-backed working DB. The appliance is
// macOS (hdiutil path); this keeps the fail-closed default meaningful on Linux CI.
func newRAMScratch(missionID string, _ int) (dir string, cleanup func() error, err error) {
	base := "/dev/shm"
	if _, serr := os.Stat(base); serr != nil {
		return "", nil, fmt.Errorf("no RAM-backed scratch available (%s missing): %w", base, serr)
	}
	dir, err = os.MkdirTemp(base, "sc-"+missionID+"-")
	if err != nil {
		return "", nil, err
	}
	// The error is returned rather than dropped for the same reason the darwin detach's is
	// (OPEN-FINDINGS 24ZERO-P3, fix property 3): a scratch dir that survives teardown is mission
	// plaintext that survived it.
	return dir, func() error { return os.RemoveAll(dir) }, nil
}

func scratchIsRAMBacked(dir string) bool { return strings.HasPrefix(dir, "/dev/shm/") }
