package knowledge

// BUILDER'S PROBE for the ⚠️ OBSERVED-NOT-FILED paragraph of AUDIT-FINDINGS-2026-08-10-PROVER108 §2.
//
// NOTHING HERE IS A FIX AND NOTHING HERE IS A GATE. It answers ONE question the prover left explicitly
// open, and asked the next pass not to re-run blind:
//
//	sealed_open.go:547 — `if err := s.Store.Close(); err != nil { return err }` — sits ABOVE the teardown
//	8693f157 deliberately made unconditional. On that one exit there is no Seal, no shred and NO
//	detachScratch, so the mission's plaintext stays on a MOUNTED RAM volume: gates/seal-space §2 P5's
//	exact words. The prover could not drive sql.DB.Close() to fail WITHOUT AN ADVERSARY and therefore
//	filed no row: "reasoned, not measured".
//
// ⭐ THE DOOR THE PROVER DID NOT TRY IS THE ONE THIS FAMILY ALREADY OPENED. 24SPILL-P40 established a
// FULL MISSION SCRATCH as reachable with no attacker, no second process and no key — it is the ordinary
// end state of an honest mission that outgrows half its own volume. sqlite's close is not a bookkeeping
// operation: the last connection out of a WAL database checkpoints and then unlinks its sidecars. So the
// question is whether a full scratch reaches db.Close()'s return value, and that is a measurement, not
// an argument.
//
// ⚠️ WHAT WOULD MAKE THE ANSWER "NO", AND IT IS WHY THIS HAD TO BE RUN RATHER THAN REASONED. Store.Close
// (store.go:164) calls foldWalIntoImage FIRST, and that function CAPTURES its error into walFoldIn
// instead of returning it (seal_image.go:170-177, setImageFoldIn). So the checkpoint failing is NOT by
// itself a non-nil Close — every ENOSPC could be absorbed one line above the only line that returns.
//
// The probe reports the state at the seam either way: Close's error, whether the scratch is STILL
// MOUNTED afterwards, and whether the mission's plaintext is still readable on it.
//
// ⚠️ ITS DURABLE VOLUME IS p39Volume's — REUSED, not re-spelled, and the reuse is the safe direction:
// that helper already names its volumes gp39- and NEVER sc-, because SweepOrphanedScratch releases every
// RAM-backed device carrying an `sc-` volume name that nothing is using, at the top of every OpenSealed
// (gates/seal-space/CONTRACT.md §4, and the reviewer's own recorded near-miss at r77 §5). A second
// spelling of a fixture whose naming rule is load-bearing is a second place for that rule to rot.

import (
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	p41DurableMB = 48
	p41ScratchMB = 16
	p41Chunks    = 300
)

// p41ScratchIsMounted answers the question detachScratch exists to make false, and it asks it the way
// gates/seal-space's own acceptance arm does: st_dev against the PARENT's. An unmounted mount point can
// linger as an empty directory, so os.Stat alone would answer "mounted" for a volume that is gone.
func p41ScratchIsMounted(t *testing.T, dir string) bool {
	t.Helper()
	out, err := exec.Command("df", "-P", dir).CombinedOutput() // #nosec G204
	if err != nil {
		t.Logf("PROBE: df %s: %v: %s", dir, err, strings.TrimSpace(string(out)))
		return false
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return false
	}
	// The mount point is df's last field. If the directory is gone or unmounted, the row that answers
	// for it is the PARENT filesystem's, and the mount point will not be the scratch itself.
	fields := strings.Fields(lines[len(lines)-1])
	return len(fields) > 0 && fields[len(fields)-1] == dir
}

// TestProbeCanAFullScratchReachTheEarlyReturnInSealedStoreClose drives an honest mission onto a scratch
// with no room left and reports what SealedStore.Close does with it.
func TestProbeCanAFullScratchReachTheEarlyReturnInSealedStoreClose(t *testing.T) {
	durable := p39Volume(t, p41DurableMB)
	id := "p41-close"
	sum := sha256.Sum256([]byte("sc-mission:" + id))
	anchor := sha256.Sum256([]byte("sc-anchor:" + id))
	sealedPath := filepath.Join(durable, "store.db")

	open := func(stage string) *SealedStore {
		ss, err := OpenSealed(sealedPath, sum[:], id, p41ScratchMB)
		if err != nil {
			t.Fatalf("PROBE %s: OpenSealed: %v", stage, err)
		}
		if aerr := ss.InstallAnchorKey(anchor[:]); aerr != nil {
			t.Fatalf("PROBE %s: anchor: %v", stage, aerr)
		}
		return ss
	}

	// ---- THE CONTROL, AND IT RUNS FIRST. An arm whose Close fails proves nothing unless the same
	// mission on the same volumes closes cleanly when there IS room. ----
	ctl := open("control")
	ctlScratch := ctl.scratchDir
	if _, rerr := ctl.ReopenCorpus(p39StageCorpus(t, p41Chunks)); rerr != nil {
		t.Fatalf("PROBE control: promoting the corpus: %v", rerr)
	}
	ctlAvail, _ := availableBytes(ctlScratch)
	ctlErr := ctl.Close()
	ctlMounted := p41ScratchIsMounted(t, ctlScratch)
	t.Logf("CONTROL  scratch=%s free-before-Close=%d B  Close()=>%v  still-mounted=%v",
		ctlScratch, ctlAvail, ctlErr, ctlMounted)
	if ctlErr != nil {
		t.Fatalf("PROBE: the CONTROL's Close failed (%v) — this probe cannot attribute anything to a full "+
			"scratch until an ordinary Close on these volumes is clean.", ctlErr)
	}
	if ctlMounted {
		t.Fatalf("PROBE: the CONTROL left its scratch %s MOUNTED after a clean Close — the observation "+
			"below would be Bernoulli, not attributable.", ctlScratch)
	}

	// ---- ARM 1 — THE MECHANISM, ASKED OF THE ONE CALL THAT DECIDES IT. ----
	//
	// ⚠️ THE FIRST RUN OF THIS PROBE GOT THIS WRONG AND IT IS WORTH THE COMMENT. It filled the scratch,
	// called SealedStore.Close, saw a non-nil error and concluded the early return had fired. It had not:
	// the error was SEAL's ("the image about to be sealed could not be certified: … work.db-sealcheck: no
	// space left on device"), raised BELOW line 549 by the teardown that then ran correctly. A non-nil
	// SealedStore.Close is not evidence about line 547 — there are two more error sources under it. So
	// the mechanism is asked of s.Store.Close() DIRECTLY, which is the only call the early return reads.
	mech := open("mechanism")
	mechScratch := mech.scratchDir
	if _, rerr := mech.ReopenCorpus(p39StageCorpus(t, p41Chunks)); rerr != nil {
		t.Fatalf("PROBE mechanism: promoting the corpus: %v", rerr)
	}
	mechLeft := p39FillTo(t, mechScratch, 0)
	if err := os.WriteFile(filepath.Join(mechScratch, "proof"), make([]byte, 1<<20), 0o600); err == nil {
		t.Fatalf("PROBE SETUP FAILED: %s still accepts a 1 MB write after the fill (avail %d B).", mechScratch, mechLeft)
	}
	storeCloseErr := mech.Store.Close()
	t.Logf("MECHANISM  scratch %s FULL (%d B free)  s.Store.Close() => %v", mechScratch, mechLeft, storeCloseErr)
	// Whatever it answered, this mission's scratch must not be left mounted BY THE PROBE.
	if derr := mech.detachScratch(); derr != nil {
		t.Logf("PROBE cleanup: detaching the mechanism arm's scratch: %v", derr)
	}

	// ---- ARM 2 — THE CONSEQUENCE: the same mission, reopened, closed through the PRODUCT's own Close. ----
	ss := open("arm")
	scratch := ss.scratchDir
	work := filepath.Join(scratch, "work.db")

	// The plaintext canary is read from the working DB the product itself made, not injected: what is at
	// stake is whether the MISSION's own plaintext survives on a mounted device.
	before, rerr := os.Stat(work)
	if rerr != nil {
		t.Fatalf("PROBE: the arm's working DB is not where the product puts it (%s): %v", work, rerr)
	}

	left := p39FillTo(t, scratch, 0)
	// A volume the fill could not actually corner makes every observation below vacuous.
	if err := os.WriteFile(filepath.Join(scratch, "proof"), make([]byte, 1<<20), 0o600); err == nil {
		t.Fatalf("PROBE SETUP FAILED: %s still accepts a 1 MB write after the fill (avail reported %d B). "+
			"Nothing below would be attributable to a full scratch.", scratch, left)
	}
	t.Logf("PRECONDITION: scratch %s is FULL — statfs reports %d B free and the next 1 MB write was refused. "+
		"work.db is %d B.", scratch, left, before.Size())

	closeErr := ss.Close()
	mounted := p41ScratchIsMounted(t, scratch)

	after, aerr := os.Stat(work)
	plaintextSurvives := aerr == nil
	survivingSize := int64(-1)
	if plaintextSurvives {
		survivingSize = after.Size()
	}

	sealedFI, serr := os.Stat(sealedPath)
	sealedSize := int64(-1)
	if serr == nil {
		sealedSize = sealedFI.Size()
	}

	t.Logf("ARM      Close()=>%v", closeErr)
	t.Logf("ARM      scratch %s still-mounted=%v", scratch, mounted)
	t.Logf("ARM      work.db present=%v size=%d B (was %d B)", plaintextSurvives, survivingSize, before.Size())
	t.Logf("ARM      sealed artefact %s size=%d B (stat err: %v)", sealedPath, sealedSize, serr)

	// ---- THE VERDICT. IT IS ARM 1 THAT DECIDES IT, BECAUSE ARM 1 IS THE ONLY ARM THAT ASKED LINE 547. ----
	switch {
	case storeCloseErr == nil:
		t.Logf("ANSWER: NO — a FULL SCRATCH DOES NOT REACH THE EARLY RETURN, measured at the call itself: "+
			"s.Store.Close() returned <nil> on a volume with %d B free that had just refused a 1 MB write. "+
			"⭐ THE ENOSPC IS REAL AND IT SURFACES SOMEWHERE ELSE: foldWalIntoImage's TRUNCATE checkpoint "+
			"CAPTURES its error into walFoldIn rather than returning it (store.go:169, seal_image.go:176), "+
			"and db.Close() does not raise it either — so the failure arrives BELOW line 549, at Seal, where "+
			"the unconditional teardown handles it. Arm 2 is that path end to end: Close()=>%v, "+
			"scratch still-mounted=%v, plaintext present=%v. The prover's paragraph stands as written — "+
			"reasoned, not measured — and this route is now CLOSED rather than untried.",
			mechLeft, closeErr, mounted, plaintextSurvives)
	case mounted:
		t.Errorf("ANSWER: YES, AND IT COSTS WHAT THE PROVER REASONED IT WOULD. s.Store.Close() returned %v, "+
			"so SealedStore.Close returned at sealed_open.go:548, and the mission's scratch %s is STILL "+
			"MOUNTED with work.db (%d B) readable on it. No Seal, no shred, no detachScratch — "+
			"gates/seal-space §2 P5 word for word, with no attacker: the precondition is a full scratch, "+
			"which 24SPILL-P40 already establishes as an honest mission's own end state.", storeCloseErr, scratch, survivingSize)
	default:
		t.Errorf("ANSWER: PARTIAL — s.Store.Close() returned %v, so the early return IS reachable and the "+
			"Seal is skipped; but arm 2's scratch is no longer mounted, so the plaintext half of the "+
			"prover's paragraph does not follow from this route. The missing Seal still does.", storeCloseErr)
	}
}
