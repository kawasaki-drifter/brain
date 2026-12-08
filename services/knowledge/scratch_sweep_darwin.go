//go:build darwin

package knowledge

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// hdiutilBinary and diskutilBinary are the disk-image tools this file's crypto-shred boot sweep relies on,
// PINNED to their SIP-protected absolute paths exactly as services/sandbox pins its interpreter, jail binary
// and `ps` (24SBOX-P1/P3/P4). `hdiutil info` enumerates the orphan set, `hdiutil detach` releases it, and
// `diskutil info` reads the volume name that decides ownership — so which binary each name resolves to
// decides whether a predecessor mission's decrypted plaintext is found and released at all. Resolving them
// by bare name off the daemon's ambient (unpinned launchd) PATH — exec.Command("hdiutil", …) → the PATH's
// FIRST match — fails OPEN on substitution: a decoy `hdiutil info` earlier on PATH emitting an empty device
// list makes ramBackedDevices enumerate ZERO orphans, so the sweep returns detached=[] errs=[] — a
// reported-CLEAN boot sweep while a poisoned tool ran, over a REAL orphan whose decrypted plaintext survives
// mounted and remountable (OPEN-FINDINGS 24SWEEP-P4, prover pass 143). The appliance owns its scratch tools
// the same way services/sandbox owns its jail binary: by NAMING them, not by looking them up. exec.Command
// given a path containing a slash does NO PATH search, so the genuine SIP-pinned tool is bound regardless of
// PATH; and an os.Stat guard at each entry fails CLOSED — a reported error, never a silent clean report — if
// the genuine tool is absent, keeping the sweep's own "I could not look" is never "there are none" discipline.
const (
	hdiutilBinary  = "/usr/bin/hdiutil"
	diskutilBinary = "/usr/sbin/diskutil"
)

// THE ORPHAN SWEEP, and it is the third attempt at one sentence: "release every RAM scratch a crashed
// predecessor left behind" (docs/00 invariant — ONE workspace, one key, one zeroize, so any mission scratch
// that exists at startup CANNOT belong to a live mission).
//
// Two findings, measured on this box by two prover passes, and CONTRACT.md's change log is explicit that
// fixing one is not fixing the other:
//
//	24SWEEP-P1 (pass 36) — THE VERB. `diskutil unmount force` under a comment claiming it "detaches the
//	underlying RAM disk image too". It does not. The sweep reported detached=[/Volumes/sc-pv36probe-aa11]
//	errs=[], the mount point was gone, and the device was still attached, still HFS+, and an UNPRIVILEGED
//	`diskutil mount` brought the prior mission's decrypted plaintext straight back.
//
//	24SWEEP-P2 (pass 38) — THE ENUMERATION, and it is the worse of the two. The sweep globbed
//	`/Volumes/sc-*`: MOUNT POINTS. An orphan that is attached but NOT MOUNTED was invisible to it on that
//	boot and on every future one — and the sweep's own release verb is precisely what MANUFACTURES that
//	state, so the old sweep was a ratchet producing exactly what it could not see. Measured in the wild
//	across three passes: 345 -> 363 -> 372 attached ram:// devices, none mounted, therefore none reachable
//	by any future sweep; /dev/disk381 sampled = sc-p38-0f0b5a91, a mission scratch from a daemon killed
//	four minutes earlier, remounted UNPRIVILEGED, mission canary recovered verbatim by `strings` — and an
//	scd that booted in between had run the sweep over it.
//
// SO THE ENUMERATION IS AT THE DEVICE LAYER, WHICH IS THE LAYER THE RELEASE VERB ACTS ON. That is the whole
// shape of the fix and it is why swapping the verb alone would have closed nothing: a destruction must be
// enumerated over the same objects it destroys, or the set it finds is not the set it is responsible for.
// (The same sentence as 24STAGE-P1 and 24STAGE-P3 one subsystem over: a destruction is gated on the things
// it finds and never on whether finding them is the whole extension.)
//
// AND IT IS BOUNDED, which is the other direction and it has now been measured three times. The cheapest way
// to release every orphan is to detach every ram:// image on the box; that reads as thorough and is a
// destruction with no upper bound — an operator's own RAM disk, whatever is on it, gone at every boot of an
// appliance they installed to protect ONE mission. docs/00 §1 makes this box something an operator installs
// to protect a mission; it does not make the box the product's. So a device is released only when it is
// RAM-backed, carries a mission-scratch volume name, AND nothing is using it; a device that fails any of the
// three is LEFT ALONE and reported.
//
//	24SWEEP-P3 (pass 39) — THE OWNERSHIP TEST WAS A NAME, AND THE QUESTION IS A LIFETIME. `sc-` is what
//	newRAMScratch mints, so a LIVE mission scratch satisfies the bound above exactly: RAM-backed, `sc-`
//	named, indistinguishable from a dead predecessor's in everything this file used to examine. Measured: a
//	live mount with an open read/write handle on work.db -> `detached=[/Volumes/sc-p39live-5ab32e91] errs=[]`
//	-> the mount point gone, `write to the live open handle: input/output error`, device not attached. At
//	shutdown that is not an I/O error but SILENT STALENESS: Close() -> Store.Close() -> Seal() reads the
//	working file OFF that scratch, so everything since the last seal is never sealed and the at-rest store
//	is stale with nothing saying so. The reach is the supervisor's own recovery path — superd is under
//	launchd KeepAlive and spawns scd with no Setpgid, and scd never watches its parent, so a SIGKILLed
//	superd leaves a LIVE, SERVING scd with its scratch mounted, launchd restarts superd, and the new scd's
//	boot sweep detaches the live one's working store.
//
// SO LIVENESS IS OBSERVED, AND THE RELEASE VERB IS THE OBSERVATION: `hdiutil detach` WITHOUT -force. That is
// the fix and it is one word, so the reason it is the right word is worth the lines. MEASURED on this box
// before it was written, three states, real RAM disks:
//
//	mounted, no holder     -> rc 0, "disk10" ejected.                                  device gone
//	mounted, ONE handle    -> rc 16, hdiutil: couldn't unmount "disk10" - Resource busy device ATTACHED,
//	                                                            mount point PRESENT, handle STILL WRITABLE
//	attached, never mounted -> rc 0, "disk10" ejected.                                  device gone
//
// -force is therefore needed by NO legitimate orphan class, and the gentle detach releases exactly the
// devices nothing is using and refuses exactly the ones something is. There is no separate holder check
// because a check followed by a destruction has a window between them in which a mission can open the
// scratch, and because unprivileged `lsof` reports only the invoking user's processes — it would answer
// "nobody" for the holder this sweep most needs to fear. THE SWEEP NEVER ESCALATES: a device it could not
// release is reported with the manual remedy in the text, and the operator escalates or does not.
//
// The mission's OWN teardown keeps -force (ramscratch_darwin.go) and is untouched by this: there, THIS
// process is the holder, it has closed the store, and refusing to release the scratch it is finished with
// would leave mission plaintext on an attached device (24ZERO-P3).

// scratchVolumePrefix is the mission-scratch volume-name prefix newRAMScratch mints ("sc-" + missionID +
// "-" + 4 random bytes). It is the OWNERSHIP test and, since 24SWEEP-P3, only that: it answers "could this
// be ours?" and nothing about whether the mission that owns it is still alive. Its remaining weakness is
// recorded rather than hidden: an operator can create a volume with this name by hand, and nothing on a
// mission scratch is cryptographically ours. See H-p3-3 in REPORT-24STAGE-P3-24SWEEP-P2-builder.md.
const scratchVolumePrefix = "sc-"

// detachBusyExit is hdiutil's exit status when it will not take a volume out from under whatever is using it
// — MEASURED on this box: `rc=16 hdiutil: couldn't unmount "disk10" - Resource busy`, with the device still
// attached, the mount point still present and the held handle still writable.
//
// It is used ONLY to say which of two things happened in the report, never to decide whether to escalate:
// every failure to release leaves the device alone, whatever its exit status. A status this file guessed
// wrong about would therefore mis-word a message and could not destroy anything.
const detachBusyExit = 16

// detachRefusedAsBusy reports whether the detach failed because something is using the volume.
func detachRefusedAsBusy(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() == detachBusyExit
}

// ramImage is one RAM-backed disk image attached to this box.
type ramImage struct {
	// dev is the WHOLE-DISK device node, which is what `hdiutil detach` acts on.
	dev string
	// mountPoint is where the image is mounted, or "" when it is attached but NOT mounted — which is
	// 24SWEEP-P2's entire finding: the class the old /Volumes glob could not see.
	mountPoint string
}

// ramBackedDevices lists every RAM-backed disk image attached to this box, from `hdiutil info`.
//
// `ram://` is the discriminator and it is load-bearing in the too-strong direction: `diskutil info` reports
// `Virtual: Yes` for every disk image including a mounted DMG, so filtering on "virtual" would put an
// operator's disk image named sc-something inside the blast radius. Only images whose backing store is
// literally ram:// are mission scratches.
//
// It parses TEXT rather than -plist because the Go standard library has no plist decoder and this package
// will not take a dependency to read one field. The format is stable and narrow: blocks separated by a
// `====` rule, one `image-path` line per block, and TAB-separated device entries
// (`/dev/disk4s3\tApple_HFSX\t/Volumes/Google Chrome`; an unmounted whole disk is `/dev/disk10\t\t`).
func ramBackedDevices() ([]ramImage, error) {
	// Fail CLOSED if the genuine tool is absent (24SWEEP-P4): report an error rather than let a bare-name
	// lookup bind a decoy or silently return "no orphans". See hdiutilBinary for the substitution argument.
	if _, err := os.Stat(hdiutilBinary); err != nil {
		return nil, fmt.Errorf("hdiutil info: %s not found, so attached disk images cannot be enumerated with "+
			"the genuine tool and no orphan can be ruled out: %w", hdiutilBinary, err)
	}
	out, err := exec.Command(hdiutilBinary, "info").CombinedOutput() // #nosec G204 -- pinned absolute (hdiutilBinary), fixed verb, no arguments
	if err != nil {
		// "I could not look" is never "there are none" — the same rule the staging shred applies to a
		// directory it cannot read. A sweep that silently reports zero orphans because the tool failed is
		// how 375 devices accumulated behind a proxy that always answered.
		return nil, fmt.Errorf("hdiutil info: cannot enumerate attached disk images, so no orphan can be "+
			"ruled out: %w: %s", err, strings.TrimSpace(string(out)))
	}

	var images []ramImage
	isRAM := false
	var cur *ramImage
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "===="):
			if cur != nil {
				images = append(images, *cur)
			}
			isRAM, cur = false, nil
		case strings.HasPrefix(strings.TrimSpace(line), "image-path"):
			// `image-path      : ram://131072`
			if _, v, ok := strings.Cut(line, ":"); ok {
				isRAM = strings.HasPrefix(strings.TrimSpace(v), "ram://")
			}
		case isRAM && strings.HasPrefix(line, "/dev/"):
			fields := strings.Split(line, "\t")
			dev := strings.TrimSpace(fields[0])
			mp := ""
			if len(fields) >= 3 {
				mp = strings.TrimSpace(strings.Join(fields[2:], "\t"))
			}
			if cur == nil {
				// The FIRST /dev entry in a block is the whole disk, which is what detach acts on.
				cur = &ramImage{dev: dev, mountPoint: mp}
			} else if cur.mountPoint == "" {
				// A later partition entry may carry the mount point the whole-disk line does not.
				cur.mountPoint = mp
			}
		}
	}
	if cur != nil {
		images = append(images, *cur)
	}
	if serr := sc.Err(); serr != nil {
		return images, fmt.Errorf("hdiutil info: reading the image list failed part-way, so the orphan set "+
			"may be incomplete: %w", serr)
	}
	return images, nil
}

// deviceVolumeName reports a device's volume name WITHOUT mounting it, which is what makes the ownership
// test above possible at all for the attached-but-unmounted class.
//
// MEASURED: `diskutil info /dev/disk10` on an UNMOUNTED HFS+ RAM disk returns
// `Volume Name: sc-uat-mission-f187d5ac` in ~0.086s. Plain `diskutil list` is one call for the whole box
// and would be cheaper, but it TRUNCATES the name to `sc-uat-mission-f187...` — enough for the prefix test
// and useless for telling an operator which volume was released, so it is not used.
func deviceVolumeName(dev string) (string, error) {
	// Fail CLOSED if the genuine tool is absent (24SWEEP-P4): ownership cannot be established, so the device
	// is left alone — never bind a decoy `diskutil`. See hdiutilBinary for the substitution argument.
	if _, err := os.Stat(diskutilBinary); err != nil {
		return "", fmt.Errorf("diskutil info %s: %s not found, so this device's volume name cannot be read "+
			"with the genuine tool and it will NOT be touched: %w", dev, diskutilBinary, err)
	}
	out, err := exec.Command(diskutilBinary, "info", dev).CombinedOutput() // #nosec G204 -- pinned absolute (diskutilBinary), a device node parsed from hdiutil's own output
	if err != nil {
		return "", fmt.Errorf("diskutil info %s: %w: %s", dev, err, strings.TrimSpace(string(out)))
	}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if rest, ok := strings.CutPrefix(line, "Volume Name:"); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("diskutil info %s reported no Volume Name, so this device cannot be identified as "+
		"a mission scratch and will NOT be touched", dev)
}

// SweepOrphanedScratch releases every RAM-backed mission scratch left over from a crashed, killed or
// power-cut predecessor, whether or not it is still mounted, and returns what it released.
//
// Called before provisioning a new mission (sealed_open.go), and safe to call any time: it runs BEFORE this
// process attaches its own scratch, and docs/00's one-workspace invariant means anything it finds belongs
// to a predecessor.
//
// Per-device best-effort by design: a stuck detach is REPORTED and does not stop the sweep reaching the
// devices behind it — the same rule cryptoshred applies to the halves and ShredStagingDir to the artefacts.
// An orphan that cannot be released is not a reason to leave the one beside it recoverable.
//
// AND A SCRATCH SOMETHING IS SERVING OFF IS NOT AN ORPHAN (24SWEEP-P3). "Anything it finds belongs to a
// predecessor" is a CALL-ORDERING argument: it is sound in-process and says nothing about any other process,
// which is exactly the gap the supervisor's own restart path walks through. So the release verb no longer
// forces, a device in use is left attached, mounted and intact, and it is NAMED in errs — see the block
// comment at the top of this file for the three measurements that verb rests on.
func SweepOrphanedScratch() (detached []string, errs []error) {
	images, err := ramBackedDevices()
	if err != nil {
		errs = append(errs, err)
		// Fall through: a partial list is still worth sweeping, and images is empty when there is none.
	}

	for _, img := range images {
		name, nerr := deviceVolumeName(img.dev)
		if nerr != nil {
			// Ownership could not be established, so the device is LEFT ALONE. This is the G-L23u
			// direction: being wrong here detaches something that is not ours, and the operator has no
			// way to get it back.
			errs = append(errs, fmt.Errorf("orphan sweep: %s is a RAM-backed image whose volume name could "+
				"not be read, so it was left attached (it may or may not be a mission scratch): %w", img.dev, nerr))
			continue
		}
		if !strings.HasPrefix(name, scratchOwnershipPrefix()) {
			// Not a mission scratch under the prefix THIS process would itself mint under right now
			// (G-L23z/24SWEEP-P9: the same scratchOwnershipPrefix() newRAMScratch and scratchIsRAMBacked
			// use, so accept and reclaim cannot drift apart again) — not ours, not touched.
			continue
		}

		// `hdiutil detach`, NOT `diskutil unmount force` (24SWEEP-P1): the mount point is not the thing that
		// holds the bytes, and this verb serves the mounted and the unmounted class alike — which is the
		// point of enumerating the device layer.
		//
		// AND WITHOUT -force, WHICH IS 24SWEEP-P3 AND THE WHOLE LIVENESS OBSERVATION. See the paragraph on
		// scratchVolumePrefix above: the name is a proxy for a LIFETIME property. This call is not one.
		if out, derr := exec.Command(hdiutilBinary, "detach", img.dev).CombinedOutput(); derr != nil { // #nosec G204 -- pinned absolute (hdiutilBinary), device node from hdiutil's own output
			errs = append(errs, &sweepError{vol: released(img, name), msg: strings.TrimSpace(string(out)),
				err: derr, inUse: detachRefusedAsBusy(derr)})
			continue
		}
		detached = append(detached, released(img, name))
	}
	return detached, errs
}

// released names a device the operator can act on. A teardown the operator cannot see is not one they can
// rely on (24SWEEP-P1 fix property 3).
//
// The MOUNT POINT when there is one, because that is the name an operator (and every gate written before
// the device layer was in scope) already knows the volume by; otherwise the device node and the full volume
// name, because an attached-but-unmounted orphan has no path and "detached something" is not a report.
func released(img ramImage, volName string) string {
	if img.mountPoint != "" {
		return img.mountPoint
	}
	return img.dev + " (" + volName + ")"
}

// sweepError is one device the sweep did NOT release, and it distinguishes the two reasons, because they have
// opposite remedies: a device that is IN USE wants nobody to touch it (and tells the operator that a second
// appliance process may be alive, which is the single-instance signal docs/00's one-workspace invariant has
// never had anywhere else), while a device that would not release for any other reason is a prior mission's
// plaintext still recoverable off it.
//
// The distinction lives in the MESSAGE and not in an exported predicate deliberately: the sweep's report
// SHAPE is frozen once, after this row is built, with G-L23v's "the declined device is NAMED" as its first
// requirement (REVIEW-24STAGE-P3-24SWEEP-P2-accept.md §5, H-p3-5). Inventing half of that shape here is how
// the cmd/scd <-> services/knowledge seam came to be compared by nothing.
type sweepError struct {
	vol   string
	msg   string
	err   error
	inUse bool
}

func (e *sweepError) Error() string {
	if e.inUse {
		return "sweep DECLINED to release " + e.vol + ": something is using it, so it is NOT an orphan of a " +
			"crashed predecessor and it was left attached, mounted and intact — another appliance process may " +
			"be alive and serving off it (docs/00: ONE workspace). Liveness is observed rather than inferred " +
			"from the volume name (24SWEEP-P3), and this sweep never forces: " + e.msg + ": " + e.err.Error()
	}
	return "sweep " + e.vol + ": could not be released and was left attached, so a prior mission's decrypted " +
		"working store may still be recoverable off that device by an unprivileged `diskutil mount` — release " +
		"it by hand with `hdiutil detach -force` once nothing is using it: " + e.msg + ": " + e.err.Error()
}
