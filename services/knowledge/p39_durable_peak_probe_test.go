package knowledge

// BUILDER'S PROBE for OPEN-FINDINGS 24SPILL-P39, gated by gates/seal-space.
//
// NOTHING HERE IS A FIX AND NOTHING HERE IS A GATE. It measures the one number
// gates/seal-space/CONTRACT.md §6.1 puts on this report — THE SEAL'S PEAK REQUIREMENT ON THE DURABLE
// VOLUME, BEFORE AND AFTER — and §5's second bullet says plainly that no arm in that unit can see it:
// G-SPC-a's volume is FULL, so it cannot tell "needs 1×" from "needs 2×".
//
// ⭐ THE MEASUREMENT IS THE BAND BETWEEN THE TWO SHAPES. A truncate-then-write publish needs
// `new` bytes of (free + the old artefact's blocks, released by its own O_TRUNC). A whole-or-nothing
// publish needs `new` bytes of FREE space, with the old artefact still standing. So there is a band —
// free < new ≤ free + old — in which the shipped shape SEALED and this one REFUSES, and that band is
// exactly what the fix costs. This probe drives a mission into it and reports both numbers.
//
// ⚠️ ITS VOLUME IS NAMED gp39-, NEVER sc-. SweepOrphanedScratch releases every RAM-backed device carrying
// an `sc-` volume name that nothing is using and it runs at the top of every OpenSealed — a durable volume
// named to the product's own convention would be detached BY THE PRODUCT between two boots of this probe's
// own mission (gates/seal-space/CONTRACT.md §4, and the reviewer's own recorded near-miss).

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

const (
	p39DurableMB = 48
	p39ScratchMB = 64
	p39Chunks    = 400
	p39GrowRows  = 12
	p39GrowBody  = 192 << 10
)

// p39Volume makes a REAL fixed-size volume with the product's own two commands.
func p39Volume(t *testing.T, sizeMB int) string {
	t.Helper()
	sectors := sizeMB * 1024 * 1024 / 512
	out, err := exec.Command("hdiutil", "attach", "-nomount", fmt.Sprintf("ram://%d", sectors)).Output() // #nosec G204
	if err != nil {
		t.Fatalf("PROBE SETUP: hdiutil attach ram://%d: %v", sectors, err)
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		t.Fatalf("PROBE SETUP: hdiutil returned no device node")
	}
	node := fields[0]
	b := make([]byte, 4)
	if _, rerr := rand.Read(b); rerr != nil {
		t.Fatalf("PROBE SETUP: naming the volume: %v", rerr)
	}
	vol := "gp39-" + hex.EncodeToString(b)
	if o, ferr := exec.Command("diskutil", "erasevolume", "HFS+", vol, node).CombinedOutput(); ferr != nil { // #nosec G204
		_ = exec.Command("hdiutil", "detach", "-force", node).Run() // #nosec G204
		t.Fatalf("PROBE SETUP: formatting %s on %s: %v: %s", vol, node, ferr, o)
	}
	t.Cleanup(func() {
		if o, derr := exec.Command("hdiutil", "detach", "-force", node).CombinedOutput(); derr != nil { // #nosec G204
			t.Logf("PROBE CLEANUP: detaching %s (%s): %v: %s", vol, node, derr, strings.TrimSpace(string(o)))
		}
	})
	return filepath.Join("/Volumes", vol)
}

// p39StageCorpus writes a staged sqlite corpus the way the product's corpus really arrives.
func p39StageCorpus(t *testing.T, n int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "staged.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("PROBE SETUP: staging store: %v", err)
	}
	tx, terr := st.db.Begin()
	if terr != nil {
		t.Fatalf("PROBE SETUP: staging transaction: %v", terr)
	}
	for i := 0; i < n; i++ {
		text := "P39-PROBE chunk " + strconv.Itoa(i) + " " + strings.Repeat("y", 4096)
		res, ierr := tx.Exec(
			`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, loc_start, loc_end, ingest_id, ingest_time)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"c"+strconv.Itoa(i), "d.pdf", text, text, "d.pdf#p1", 0, len(text), "ing-1", "2026-08-10T00:00:00Z")
		if ierr != nil {
			_ = tx.Rollback()
			t.Fatalf("PROBE SETUP: staging chunk %d: %v", i, ierr)
		}
		rowid, rerr := res.LastInsertId()
		if rerr != nil {
			_ = tx.Rollback()
			t.Fatalf("PROBE SETUP: rowid: %v", rerr)
		}
		if _, ferr := tx.Exec(`INSERT INTO corpus_fts (rowid, retrieval_text) VALUES (?, ?)`, rowid, text); ferr != nil {
			_ = tx.Rollback()
			t.Fatalf("PROBE SETUP: indexing chunk %d: %v", i, ferr)
		}
	}
	if cerr := tx.Commit(); cerr != nil {
		t.Fatalf("PROBE SETUP: committing the staged corpus: %v", cerr)
	}
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("PROBE SETUP: closing the staged corpus: %v", cerr)
	}
	return path
}

// p39FillTo writes ballast until the volume has approximately `leave` bytes free, and reports what it
// actually left. A partially-written ballast file is KEPT: removing it would hand its blocks back.
func p39FillTo(t *testing.T, dir string, leave int64) int64 {
	t.Helper()
	ballast := filepath.Join(dir, "ballast")
	if err := os.MkdirAll(ballast, 0o700); err != nil {
		t.Fatalf("PROBE: ballast dir: %v", err)
	}
	block := make([]byte, 1<<20)
	for i := 0; i < 4096; i++ {
		avail, ok := availableBytes(dir)
		if !ok {
			t.Fatalf("PROBE: statfs %s", dir)
		}
		if avail-int64(len(block)) < leave {
			break
		}
		if err := os.WriteFile(filepath.Join(ballast, fmt.Sprintf("b-%04d", i)), block, 0o600); err != nil {
			break
		}
	}
	avail, _ := availableBytes(dir)
	return avail
}

func p39Append(t *testing.T, ss *SealedStore, n int) {
	t.Helper()
	base := time.Date(2026, 8, 10, 3, 0, 0, 0, time.UTC)
	body := make([]byte, p39GrowBody)
	for i := range body {
		body[i] = byte('a' + i%26)
	}
	for i := 0; i < n; i++ {
		e, err := envelope.New("p39-rec-"+strconv.Itoa(i), base.Add(time.Duration(i)*time.Second),
			envelope.Answer, envelope.Measured,
			envelope.Producer{Model: "m", Tier: "T1", PromptVersion: "v1"}, body)
		if err != nil {
			t.Fatalf("PROBE: envelope %d: %v", i, err)
		}
		if aerr := ss.Append(context.Background(), e); aerr != nil {
			t.Fatalf("PROBE: append %d: %v", i, aerr)
		}
	}
}

// TestProbeTheDurablePeakThisPublishCosts drives a mission into the band where the two publish shapes
// disagree and reports the numbers CONTRACT §6.1 asks for.
func TestProbeTheDurablePeakThisPublishCosts(t *testing.T) {
	durable := p39Volume(t, p39DurableMB)
	id := "p39-peak"
	sum := sha256.Sum256([]byte("sc-mission:" + id))
	anchor := sha256.Sum256([]byte("sc-anchor:" + id))
	sealedPath := filepath.Join(durable, "store.db")

	open := func(stage string) *SealedStore {
		ss, err := OpenSealed(sealedPath, sum[:], id, p39ScratchMB)
		if err != nil {
			t.Fatalf("PROBE %s: OpenSealed: %v", stage, err)
		}
		if aerr := ss.InstallAnchorKey(anchor[:]); aerr != nil {
			t.Fatalf("PROBE %s: anchor: %v", stage, aerr)
		}
		return ss
	}

	// ---- BOOT 1: a mission with a corpus large enough that its ciphertext is megabytes. ----
	ss := open("boot 1")
	if _, rerr := ss.ReopenCorpus(p39StageCorpus(t, p39Chunks)); rerr != nil {
		t.Fatalf("PROBE: promoting the corpus: %v", rerr)
	}
	if cerr := ss.Close(); cerr != nil {
		t.Fatalf("PROBE: boot 1's honest Close: %v", cerr)
	}
	oldFI, serr := os.Stat(sealedPath)
	if serr != nil {
		t.Fatalf("PROBE: boot 1 left no artefact: %v", serr)
	}
	old := oldFI.Size()

	// ---- BOOT 2: the mission does a little work, so the NEW ciphertext is at least as large as the old
	// one, and the volume is filled to leave LESS than the new ciphertext and MORE than the difference.
	// That is the band: the shipped shape's O_TRUNC hands back `old` before it writes, so it fits; the
	// whole-or-nothing publish needs the room WITHOUT giving the old bytes back, so it refuses. ----
	ss = open("boot 2")
	p39Append(t, ss, p39GrowRows)
	leave := old / 2
	free := p39FillTo(t, durable, leave)
	cerr := ss.Close()
	after, _ := os.Stat(sealedPath)

	t.Logf("MEASURED (CONTRACT §6.1, the durable volume):")
	t.Logf("  the previous sealed artefact:        %d B", old)
	t.Logf("  free space at the moment of the seal: %d B", free)
	t.Logf("  the shipped (truncate-then-write) shape had %d B to write into (free + the old artefact's "+
		"own blocks, released by its O_TRUNC before the first byte was written)", free+old)
	t.Logf("  Close() => %v", cerr)
	t.Logf("  the artefact after the seal:         %d B", after.Size())

	if cerr == nil {
		t.Logf("NOTE: the seal SUCCEEDED at this fill level, so the band was not entered — the new ciphertext "+
			"fitted in %d B of free space. The peak requirement is still old+new; this run did not exercise it.",
			free)
		return
	}
	if after.Size() != old {
		t.Fatalf("PROBE: the artefact is %d B where it was %d B — the publish was NOT whole-or-nothing",
			after.Size(), old)
	}
	t.Logf("⭐ THE COST, STATED: the seal REFUSED with %d B free beside a %d B artefact, and the previous "+
		"shape would have had %d B to write into. The peak requirement on the durable volume is therefore "+
		"OLD + NEW at one instant — up to 2× the mission — where it was max(OLD, NEW) before. The mission is "+
		"INTACT at %d B and reopens below.", free, old, free+old, after.Size())

	// ---- AND THE MISSION IS STILL THERE, which is the whole trade. ----
	if rerr := os.RemoveAll(filepath.Join(durable, "ballast")); rerr != nil {
		t.Fatalf("PROBE: removing ballast: %v", rerr)
	}
	ss = open("boot 3")
	got, rerr := ss.Store.Retrieve(context.Background(), RetrieveQuery{TopK: p39Chunks + 10})
	if rerr != nil {
		t.Fatalf("PROBE: boot 3 retrieve: %v", rerr)
	}
	if len(got) != p39Chunks {
		t.Fatalf("PROBE: boot 3 serves %d chunk(s), the mission was provisioned with %d", len(got), p39Chunks)
	}
	t.Logf("boot 3 after the refused seal: the mission opened and served all %d chunks.", len(got))
	if ccerr := ss.Close(); ccerr != nil {
		t.Fatalf("PROBE: boot 3's Close: %v", ccerr)
	}
}
