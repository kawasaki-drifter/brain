//go:build darwin

package knowledge

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// scratchTestPrefixEnv is a FROZEN, test/gate-only override point (D-80, 24SWEEP-P6, gates/L2.3 G-L23x):
// when set, newRAMScratch mints under this prefix instead of the production scratchVolumePrefix, so a
// routine gate run's real-path mint is never indistinguishable by name from a live mission's own scratch.
// cmd/scd's own mission provisioning never sets this — only a test/gate process may.
const scratchTestPrefixEnv = "BRAIN_SCRATCH_TEST_PREFIX"

// scratchOwnershipPrefix is the ONE place that decides which volume-name prefix is "ours" for minting
// (newRAMScratch), accepting (scratchIsRAMBacked) and reclaiming (SweepOrphanedScratch's ownership test,
// scratch_sweep_darwin.go) — gates/L2.3 G-L23z/G-L23aa, 24SWEEP-P9. A single function used by all three
// is what makes "ACCEPT and RECLAIM agree" true by construction rather than by three call sites staying
// in sync by hand.
//
// testing.Testing() gates the override, not a comment: it reports true only inside a binary the `go test`
// toolchain itself built (a linker flag `go test` sets, that plain `go build` never does), so the real
// shipping cmd/scd binary — built fresh and run as a genuine subprocess by G-L23aa — returns false here
// regardless of what SC_SCRATCH_TEST_PREFIX is set to in its ambient environment. 24SWEEP-P8's hazard was
// exactly that: a misconfigured LIVE launch environment moving a real mission's own scratch off the
// namespace every other control in this unit keys on. Guarding here closes it at the one function every
// caller already goes through.
func scratchOwnershipPrefix() string {
	if !testing.Testing() {
		return scratchVolumePrefix
	}
	if testPrefix := os.Getenv(scratchTestPrefixEnv); testPrefix != "" {
		return testPrefix
	}
	return scratchVolumePrefix
}

// newRAMScratch creates a RAM-BACKED (tmpfs-equivalent) volume via hdiutil for the mission's
// decrypted working DB. This is a SECURITY control, not a convenience: a field device is exactly
// the thing whose power is yanked / battery pulled / seized mid-op, which denies the clean
// shutdown that the shred relies on. A RAM-backed working DB is cleared by PHYSICS on power loss,
// so a seized powered-off device retains no plaintext on durable storage; the shred becomes the
// clean-shutdown backstop, not the primary control. No sudo required.
//
// cleanup DETACHES the volume and RETURNS ITS ERROR (OPEN-FINDINGS 24ZERO-P3, fix property 3). It used to
// be `_ = hdiutil detach -force`, a failure that reached the floor — but once the working plaintext is a
// half of the crypto-shred, "the volume is still mounted" IS "the plaintext is still there", and it is the
// state the project already sweeps for elsewhere ("a persistently-stuck orphan", SweepOrphanedScratch).
func newRAMScratch(missionID string, sizeMB int) (dir string, cleanup func() error, err error) {
	// The crypto-shred creation tools are PINNED absolute, same as the boot sweep's (24SWEEP-P4). A decoy
	// hdiutil/diskutil off the daemon's ambient PATH could land the mission's decrypted working DB on
	// non-RAM storage (defeating the power-loss-clears-it control) or over un-erased contents; fail CLOSED if
	// the genuine SIP-pinned tools are absent. See hdiutilBinary in scratch_sweep_darwin.go for the argument.
	for _, bin := range []string{hdiutilBinary, diskutilBinary} {
		if _, serr := os.Stat(bin); serr != nil {
			return "", nil, fmt.Errorf("ram scratch: %s not found — cannot create the RAM-backed working "+
				"volume with the genuine tool, refusing (fail-closed): %w", bin, serr)
		}
	}
	sectors := sizeMB * 1024 * 1024 / 512
	out, err := exec.Command(hdiutilBinary, "attach", "-nomount", fmt.Sprintf("ram://%d", sectors)).Output() // #nosec G204 -- pinned absolute (hdiutilBinary), fixed args
	if err != nil {
		return "", nil, fmt.Errorf("hdiutil attach ram disk: %w", err)
	}
	dev := strings.Fields(string(out))
	if len(dev) == 0 {
		return "", nil, fmt.Errorf("hdiutil returned no device")
	}
	node := dev[0]
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	vol := scratchOwnershipPrefix() + missionID + "-" + hex.EncodeToString(b)
	if o, ferr := exec.Command(diskutilBinary, "erasevolume", "HFS+", vol, node).CombinedOutput(); ferr != nil { // #nosec G204 -- pinned absolute (diskutilBinary)
		_ = exec.Command(hdiutilBinary, "detach", "-force", node).Run() // #nosec G204 -- pinned absolute (hdiutilBinary)
		return "", nil, fmt.Errorf("format ram disk: %w: %s", ferr, o)
	}
	dir = filepath.Join("/Volumes", vol)
	cleanup = func() error {
		out, derr := exec.Command(hdiutilBinary, "detach", "-force", node).CombinedOutput() // #nosec G204 -- pinned absolute (hdiutilBinary)
		if derr != nil {
			return fmt.Errorf("hdiutil detach -force %s: %w: %s", node, derr, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return dir, cleanup, nil
}

// scratchIsRAMBacked reports whether the resolved scratch dir is on a RAM-backed volume (a
// /Volumes/<prefix>* hdiutil mount, where <prefix> is scratchOwnershipPrefix() — G-L23y/24SWEEP-P7: a
// genuinely RAM-backed mint under the override prefix must not be refused here just because its name
// does not carry the literal production prefix the override deliberately moved it off of; G-L23aa/
// 24SWEEP-P9: that override only ever applies inside a test/gate process, never a genuine shipping one).
func scratchIsRAMBacked(dir string) bool {
	return strings.HasPrefix(dir, "/Volumes/"+scratchOwnershipPrefix())
}
