package knowledge

// BUILDER'S OWN TESTS — they do not count as a gate (PROMPT-BUILD.md §3) and they are not evidence of
// anything. They exist because the 24STAGE-P4 fix decides three things that NO gate observes:
//
//	(1) a hard link whose OTHER name is also INSIDE the destroyed root. Both names are DESTROYED.
//	(2) that hardLinkCount actually ANSWERS on this platform. If fi.Sys() ever stopped yielding a
//	    *syscall.Stat_t, every regular file would take the !ok refusal and the zeroize could never
//	    complete — the "appliance that can never finish" shape §7's anti-vacuity control exists to forbid.
//	    G-STG-j's control would catch it, but it would catch it as a mysterious refusal; this names it.
//	(3) that the refusal is the SCAN's, not the destruction's — the entry is never opened at all. G-STG-j
//	    observes the operator's bytes, which is the property that matters; this observes the mechanism, so
//	    a future "refuse it, but overwrite it first" cannot pass by leaving the far end byte-identical for
//	    some other reason.
//
// (1) IS INVERTED AS OF OPEN-FINDINGS 24SPILL-P19, AND THE OLD ASSERTION IS WHY THIS FILE'S HEADER IS WORTH
// KEEPING. It used to read: "CONTRACT.md §7 leaves this deliberately ungated — the product may destroy it or
// refuse it — because it turns on the unresolved question of whether the product owns
// --provision-staging-dir exclusively (H-stg-1). I chose REFUSE, and a choice nothing observes is a choice
// the next edit can reverse silently." The choice was defensible for the staging tree and the hole was named
// correctly. What nothing re-asked is that TRACKB-SEAL S1 then pointed the same destruction at the COMPUTE
// root — where the only writer is model-generated code — and there the same choice let a job make its own
// output permanently indestructible and brick /v1/operator/zeroize for the life of the box.
//
//	⭐ WHEN A DESTROYER IS REUSED IN A NEW TREE, RE-ASK WHO IS ALLOWED TO WRITE THERE.
//
// The refusal is not deleted: it now discharges on a CENSUS (every name inside the root), so a name the
// traversal cannot account for is refused exactly as before — which is 24STAGE-P4 and G-STG-j, still.
//
// See REPORT-24STAGE-P4-24SWEEP-P3-builder.md and REPORT-24SPILL-P19-P20-builder.md.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const containmentCanary = "STG-CONTAINMENT-CANARY-4c81"

func plantContainmentFixture(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("pages\x00"+containmentCanary+"\x00pages"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// (1) Both names inside the destroyed root: DESTROYED — both names gone, the bytes overwritten, nil returned
// (24SPILL-P19). The descriptor is held across the call because the bytes are the question and a vanished
// name is not a vanished file (24REST-P1).
func TestStagingContainment_BothNamesInsideTheDirAreDestroyed(t *testing.T) {
	d := t.TempDir()
	first := filepath.Join(d, "corpus.db")
	plantContainmentFixture(t, first)
	second := filepath.Join(d, "corpus.db.staging")
	if err := os.Link(first, second); err != nil {
		t.Skipf("this filesystem cannot create a hard link: %v", err)
	}
	held, oerr := os.Open(second)
	if oerr != nil {
		t.Fatal(oerr)
	}
	defer func() { _ = held.Close() }()

	if err := ShredStagingDir(d); err != nil {
		t.Fatalf("a job's own output with a second name INSIDE the root it was written in was refused: %v.\n"+
			"That is 24SPILL-P19: the appliance's destruction refuses on the grounds that it cannot prove it "+
			"owns a tree whose only writer is model-generated code, and every subsequent zeroize is an HTTP "+
			"500 the operator has no terminal to act on.", err)
	}
	for _, p := range []string{first, second} {
		if _, serr := os.Stat(p); !os.IsNotExist(serr) {
			t.Errorf("%s still has a name after the destruction (stat err=%v)", p, serr)
		}
	}
	buf := make([]byte, 4096)
	n, _ := held.ReadAt(buf, 0)
	if strings.Contains(string(buf[:n]), containmentCanary) {
		t.Errorf("both names are gone but the BYTES survive through a descriptor held across the call — the "+
			"destruction unlinked the entries instead of overwriting them (24STAGE-P2), and a filepath.Walk "+
			"cannot observe an inode with no name (%d bytes still readable).", n)
	}
}

// (1b) ...and the census is what makes (1) legitimate: a name the traversal CANNOT account for still refuses.
// This is the same fixture as (1) with one name moved out of the root, and it is the half a deletion of the
// refusal would silently take with it (24STAGE-P4).
func TestStagingContainment_ANameOutsideTheRootStillRefuses(t *testing.T) {
	base := t.TempDir()
	d := filepath.Join(base, "staging")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "operator", "notes.txt")
	plantContainmentFixture(t, outside)
	entry := filepath.Join(d, "corpus.db")
	if err := os.Link(outside, entry); err != nil {
		t.Skipf("this filesystem cannot create a hard link: %v", err)
	}

	err := ShredStagingDir(d)
	if err == nil {
		t.Fatalf("an entry whose bytes are also named OUTSIDE %s was reported clean — the census discharged "+
			"a refusal it cannot discharge, and the operator's own file is inside the blast radius.", d)
	}
	if !strings.Contains(err.Error(), entry) {
		t.Errorf("the refusal does not name the entry the operator has to go and look at: %v", err)
	}
	if b, rerr := os.ReadFile(outside); rerr != nil || !strings.Contains(string(b), containmentCanary) {
		t.Errorf("the operator's file outside the root was destroyed (err=%v) — 24STAGE-P4 restored", rerr)
	}
}

// (2) The link count is READABLE here, so the refusal branch is not the normal path.
func TestStagingContainment_LinkCountIsAnswerableOnThisPlatform(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "corpus.db")
	plantContainmentFixture(t, p)

	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	n, ok := hardLinkCount(fi)
	if !ok {
		t.Fatalf("hardLinkCount could not read a link count for an ordinary file (%T from Sys()). Every "+
			"regular file would then be REFUSED and no zeroize could ever complete — the shape CONTRACT.md "+
			"§7's anti-vacuity control forbids.", fi.Sys())
	}
	if n != 1 {
		t.Fatalf("a freshly written file has %d names, want 1 — the containment test's threshold is wrong "+
			"about this filesystem and every artefact would be refused.", n)
	}
	e := classifiedEntry{path: p, rel: "corpus.db", names: n}
	if refusal := containmentRefusal(d, e, 1, true); refusal != nil {
		t.Fatalf("an ordinary single-named artefact was refused: %v", refusal)
	}
	// ...and the census's two states, at the one function that reads them. A tally that matches the object's
	// own link count discharges; an INCOMPLETE census does not, however well the numbers line up — that is
	// the precondition, and a fix that dropped it would pass every other test in this file.
	two := classifiedEntry{path: p, rel: "corpus.db", names: 2}
	if refusal := containmentRefusal(d, two, 2, true); refusal != nil {
		t.Fatalf("two names, both accounted for inside the root, still refused: %v", refusal)
	}
	if refusal := containmentRefusal(d, two, 2, false); refusal == nil {
		t.Fatal("a matching tally taken from an INCOMPLETE census discharged the refusal — the name that " +
			"would have broken the match is precisely the one that was not counted (24SPILL-P19).")
	}
	if refusal := containmentRefusal(d, two, 1, true); refusal == nil {
		t.Fatal("an entry with a name the traversal could NOT find inside the root was admitted — that is " +
			"24STAGE-P4, and the operator's file at the other name is in the blast radius.")
	}
}

// (3) The refusal happens in the SCAN: the entry is never opened, so nothing outside can be written even by
// accident. Observed on the inode's own metadata rather than on the far end's bytes.
func TestStagingContainment_TheRefusedEntryIsNeverOpened(t *testing.T) {
	base := t.TempDir()
	d := filepath.Join(base, "staging")
	outside := filepath.Join(base, "operator", "notes.txt")
	plantContainmentFixture(t, outside)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(d, "corpus.db.staging")
	if err := os.Link(outside, entry); err != nil {
		t.Skipf("this filesystem cannot create a hard link: %v", err)
	}
	before, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}

	if serr := ShredStagingDir(d); serr == nil {
		t.Fatal("a hard link out of the staging dir was reported clean — that is 24STAGE-P4 verbatim.")
	}

	after, err := os.Stat(outside)
	if err != nil {
		t.Fatalf("the operator's file is gone: %v", err)
	}
	if before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		t.Errorf("the operator's file was TOUCHED: %d bytes at %v became %d bytes at %v. The refusal is "+
			"supposed to happen in the scan, before anything is opened.",
			before.Size(), before.ModTime(), after.Size(), after.ModTime())
	}
	// And the inode is unchanged in the one way an overwrite-then-refuse would show up.
	if bs, ok := before.Sys().(*syscall.Stat_t); ok {
		if as, ok2 := after.Sys().(*syscall.Stat_t); ok2 && bs.Ino != as.Ino {
			t.Errorf("the operator's file is a DIFFERENT inode after the shred (%d -> %d)", bs.Ino, as.Ino)
		}
	}
}
