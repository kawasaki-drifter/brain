package knowledge

// BUILDER TESTS for 24STAGE-P5. THESE ARE NOT GATES AND THEY DO NOT COUNT (PROMPT-BUILD §3). They exist
// because the builder's own rule is to prove a check bites before trusting its green, and because a
// throwaway-clone certification of eleven defect classes against the five accepted gates came back 8 RED
// and 3 GREEN. Each test below is one of the three the accepted gates cannot see, written so that the
// property is exercised by SOMETHING in the repo while the report says plainly that it is not gated.
//
//	class  2  only the FIRST window is overwritten — everything past 1 MiB survives the unlink.
//	          G-PT-j's overwrite half plants a file smaller than one window, so it is invisible there,
//	          and G-STG-l's large fixture is UNLINKED, so its canary is unreachable either way.
//	class  8  the filesystem refusal applied to REGULAR FILES only. G-STG-n's subject is a regular file,
//	          so the arm that refuses a mount POINT (and the symlink the prune loop would os.Remove on
//	          the other volume) is unobserved.
//	class 11  an observation that DIED answering (true, err) instead of (false, err). Today the switch in
//	          cryptoshred.Shred tests gerr FIRST, so the outcome is identical and no gate can tell —
//	          which is exactly why it is worth pinning: it is true by statement order, not by design.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const costCanary = "BUILDER-P5-MISSION-CANARY-4a71"

// TestOverwriteCoversEveryWindow is defect class 2. The artefact is deliberately several windows long and
// carries the canary at the START, in the MIDDLE and at the END, and the inode is kept alive past the unlink
// so the bytes can be read back — the only way to see what the overwrite actually did.
//
// THE INSTRUMENT IS A HELD DESCRIPTOR, and it used to be a second NAME (os.Link). Obligation 12
// (CONTRACT.md §6, 24STAGE-P6) makes a second name a REFUSAL, so the old instrument asked the product to
// destroy exactly what it must now refuse — a test whose fixture contradicts the contract, and it failed
// loudly the moment the refusal landed rather than quietly measuring nothing. An unlinked inode stays
// readable through an open fd, so the same bytes are observed with ONE name. G-PT-j's overwrite half now
// uses the same instrument for the same reason.
func TestOverwriteCoversEveryWindow(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "corpus.db")

	const size = 3*shredWindowBytes + 4096 // more than three windows, and not a multiple of one
	body := bytes.Repeat([]byte("sqlite page filler ....."), size/23+1)[:size]
	for _, off := range []int{0, size / 2, size - len(costCanary)} {
		copy(body[off:], costCanary)
	}
	if err := os.WriteFile(p, body, 0o600); err != nil {
		t.Fatal(err)
	}

	peek, err := os.Open(p) // the descriptor outlives the name; the artefact still has exactly one
	if err != nil {
		t.Fatal(err)
	}
	defer peek.Close()

	if err := ShredCorpusFile(p); err != nil {
		t.Fatalf("the shred did not complete over an ordinary %d-byte artefact: %v", size, err)
	}
	if _, serr := os.Lstat(p); serr == nil {
		t.Fatalf("%s is still there after the shred — the instrument below would be measuring a live file", p)
	}
	got := make([]byte, size)
	if _, err := peek.ReadAt(got, 0); err != nil {
		t.Fatalf("could not read the unlinked inode back through the held descriptor: %v", err)
	}
	if n := bytes.Count(got, []byte(costCanary)); n != 0 {
		var at []int
		for i, off := 0, 0; ; i++ {
			j := bytes.Index(got[off:], []byte(costCanary))
			if j < 0 {
				break
			}
			at = append(at, off+j)
			off += j + 1
		}
		t.Errorf("the mission canary is STILL READABLE at offsets %v of a %d-byte artefact after the shred "+
			"(%d hits). The overwrite streams through a %d-byte window; a loop that writes only the first one "+
			"is a bare os.Remove for everything past it, and the plaintext stays on the medium. NO GATE "+
			"OBSERVES THIS: G-PT-j's overwrite half plants a file smaller than one window.",
			at, len(got), n, shredWindowBytes)
	}
}

// TestFilesystemRefusalCoversEveryEntryKind is defect class 8. It mounts a real volume under a staging dir
// exactly as G-STG-n does, and puts on it the two entry kinds G-STG-n does not: a SYMLINK (which the prune
// loop would os.Remove — a write to the other volume's directory) and a nested DIRECTORY holding a file
// (which the traversal would descend into). Unprivileged; skips where the host will not do it.
func TestFilesystemRefusalCoversEveryEntryKind(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the nested-mount fixture is hdiutil/diskutil, so it is darwin-only")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "staging")
	mountPoint := filepath.Join(dir, "archive")
	if err := os.MkdirAll(mountPoint, 0o755); err != nil {
		t.Fatal(err)
	}
	// The staging root's own artefact, so the destruction has real work and cannot pass by doing nothing.
	if err := os.WriteFile(filepath.Join(dir, "corpus.db"), []byte("pages\x00"+costCanary), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("hdiutil", "attach", "-nomount", "ram://8192").CombinedOutput()
	if err != nil {
		t.Skipf("cannot attach a RAM volume here (%v: %s)", err, strings.TrimSpace(string(out)))
	}
	node := strings.Fields(string(out))[0]
	t.Cleanup(func() { _ = exec.Command("hdiutil", "detach", "-force", node).Run() })
	// opr-, never sc-: an sc- name would put this volume inside the orphan sweep's blast radius.
	if o, e := exec.Command("newfs_hfs", "-v", "opr-p5builder", node).CombinedOutput(); e != nil {
		t.Skipf("cannot format the RAM volume (%v: %s)", e, strings.TrimSpace(string(o)))
	}
	if o, e := exec.Command("diskutil", "mount", "-mountPoint", mountPoint, node).CombinedOutput(); e != nil {
		t.Skipf("cannot mount at %s unprivileged (%v: %s)", mountPoint, e, strings.TrimSpace(string(o)))
	}
	t.Cleanup(func() { _ = exec.Command("diskutil", "unmount", "force", mountPoint).Run() })

	// A symlink ON the other volume, pointing INSIDE the staging root — so classifyLink would call it
	// prunable and the prune loop would os.Remove it, writing to a filesystem that is not the product's.
	link := filepath.Join(mountPoint, "shortcut")
	if err := os.Symlink(filepath.Join(dir, "corpus.db"), link); err != nil {
		t.Fatalf("could not plant the symlink on the mounted volume: %v", err)
	}
	// ...and a nested directory with a file in it, so the "do not descend" arm has something behind it.
	deep := filepath.Join(mountPoint, "notes", "deeper")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	buried := filepath.Join(deep, "operator.txt")
	const operatorText = "OPERATOR FILE, two levels down on a volume that is not the product's."
	if err := os.WriteFile(buried, []byte(operatorText), 0o644); err != nil {
		t.Fatal(err)
	}

	serr := ShredStagingDir(dir)
	if serr == nil {
		t.Errorf("ShredStagingDir returned nil over a staging dir with a volume mounted under it")
	}
	if _, lerr := os.Lstat(link); lerr != nil {
		t.Errorf("the symlink ON THE OTHER VOLUME was removed (%v). os.Remove on it writes to that volume's "+
			"directory, and a link whose target is inside the staging root is exactly what classifyLink calls "+
			"prunable — so the device check must be asked of every entry kind, not only of regular files. NO "+
			"GATE OBSERVES THIS: G-STG-n's subject is a regular file.", lerr)
	}
	if b, rerr := os.ReadFile(buried); rerr != nil || string(b) != operatorText {
		t.Errorf("the operator's file two levels down on the mounted volume did not survive (err=%v). The "+
			"mount point is refused and NOT descended into: walking it would drag a network share or a Time "+
			"Machine volume into a boot sweep that runs unauthenticated at every boot.", rerr)
	}
	if gone, gerr := stagingPlaintextGone(dir, operatorSupplied); gone {
		t.Errorf("stagingPlaintextGone answered TRUE (err=%v) over a staging dir spanning two filesystems", gerr)
	}
}
