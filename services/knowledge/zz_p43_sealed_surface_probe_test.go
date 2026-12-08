package knowledge

// BUILDER PROBE (24SPILL-P43, gates/engine-words-seam CONTRACT §5's FIRST RESIDUAL). NOT A GATE.
//
// §5: "WHETHER THE SEAM IS COMPLETE ACROSS THE PACKAGE. P3 censuses *knowledge.Store's exported methods. It
// does not census *SealedStore ... Named because it will not fall out of these arms."
//
// *SealedStore is what cmd/scd actually holds. This drives its exported surface over a mission damaged by
// 24SPILL-P38's act and reports which of its OWN methods (the ones that are not promoted from the embedded
// *Store, and so are not covered by the fix) hand the operator the engine's sentence. It reports; it fixes
// nothing. A leak here is a finding for the reviewer to scope, not a second unit's fix smuggled into this one.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// openRawForProbe is this probe's own raw handle onto a database image. It is deliberately NOT the
// product's opener: the discriminator for a damaged page must be sqlite's refusal of a specific read, which
// is independent of every line the fix touches.
func openRawForProbe(spec string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+spec)
}

func p43SealedStage(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "staged-corpus.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("SETUP: staged corpus: %v", err)
	}
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("SETUP: closing staged corpus: %v", cerr)
	}
	db, oerr := openRawForProbe(path)
	if oerr != nil {
		t.Fatalf("SETUP: raw open of staged corpus: %v", oerr)
	}
	defer func() { _ = db.Close() }()
	for i := 0; i < 20; i++ {
		text := "chunk " + strconv.Itoa(i) + " " + strings.Repeat("z", 400)
		res, ierr := db.Exec(
			`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, loc_start, loc_end, ingest_id, ingest_time)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"chunk-"+strconv.Itoa(i), "doc-"+strconv.Itoa(i)+".pdf", text, text,
			"doc-"+strconv.Itoa(i)+".pdf#p1", 0, len(text), "ingest-1", "2026-08-10T00:00:00Z")
		if ierr != nil {
			t.Fatalf("SETUP: staging chunk %d: %v", i, ierr)
		}
		rowid, rerr := res.LastInsertId()
		if rerr != nil {
			t.Fatalf("SETUP: rowid: %v", rerr)
		}
		if _, ferr := db.Exec(`INSERT INTO corpus_fts (rowid, retrieval_text) VALUES (?, ?)`, rowid, text); ferr != nil {
			t.Fatalf("SETUP: indexing chunk %d: %v", i, ferr)
		}
	}
	return path
}

// p43DamageAnchorPage finds and plants the two-byte act on the page whose damage refuses the anchor read
// while the record tail still answers — the gate's own anchorSite discriminator, in the product's package.
func p43DamageAnchorPage(t *testing.T, live string) bool {
	t.Helper()
	src, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("SETUP: reading live scratch: %v", err)
	}
	pageSize := int(binary.BigEndian.Uint16(src[16:18]))
	if pageSize == 1 {
		pageSize = 65536
	}
	inflated := uint16(pageSize / 2)
	dir := t.TempDir()
	for p := 2; (p-1)*pageSize < len(src); p++ {
		off := (p - 1) * pageSize
		if src[off] != 0x0d {
			continue
		}
		cells := binary.BigEndian.Uint16(src[off+3 : off+5])
		if cells == 0 || cells >= inflated {
			continue
		}
		cand := filepath.Join(dir, "c"+strconv.Itoa(p)+".db")
		mut := make([]byte, len(src))
		copy(mut, src)
		binary.BigEndian.PutUint16(mut[off+3:off+5], inflated)
		if werr := os.WriteFile(cand, mut, 0o600); werr != nil {
			t.Fatalf("SETUP: candidate: %v", werr)
		}
		db, oerr := openRawForProbe(cand + "?mode=ro&immutable=1")
		if oerr != nil {
			continue
		}
		var a, b, c any
		anchorErr := db.QueryRow(`SELECT count, tail_hash, mac FROM record_anchor WHERE id = 0`).Scan(&a, &b, &c)
		var h any
		tailErr := db.QueryRow(`SELECT row_hash FROM record ORDER BY seq DESC LIMIT 1`).Scan(&h)
		_ = db.Close()
		if p43EngineSentence(anchorErr) == "" || tailErr != nil {
			continue
		}
		f, ferr := os.OpenFile(live, os.O_WRONLY, 0)
		if ferr != nil {
			t.Fatalf("SETUP: opening live scratch to plant: %v", ferr)
		}
		var two [2]byte
		binary.BigEndian.PutUint16(two[:], inflated)
		if _, werr := f.WriteAt(two[:], int64(off+3)); werr != nil {
			t.Fatalf("SETUP: planting: %v", werr)
		}
		_ = f.Close()
		t.Logf("planted TWO BYTES on page %d of %d (the record_anchor page)", p, len(src)/pageSize)
		return true
	}
	return false
}

func TestP43_TheSealedSurfaceIsNotCensusedByTheGate(t *testing.T) {
	dir := t.TempDir()
	sealedPath := filepath.Join(dir, "store.db")
	id := "p43-sealed"
	dk := sha256.Sum256([]byte("sc-mission:" + id))
	ak := sha256.Sum256([]byte("sc-anchor:" + id))

	rt := reflect.TypeOf((*SealedStore)(nil))
	var own, promoted []string
	storeMethods := map[string]bool{}
	st := reflect.TypeOf((*Store)(nil))
	for i := 0; i < st.NumMethod(); i++ {
		storeMethods[st.Method(i).Name] = true
	}
	for i := 0; i < rt.NumMethod(); i++ {
		n := rt.Method(i).Name
		if storeMethods[n] {
			promoted = append(promoted, n)
		} else {
			own = append(own, n)
		}
	}
	sort.Strings(own)
	sort.Strings(promoted)
	t.Logf("*SealedStore exports %d method(s). NOT on *Store (uncensused by G-EWS-a): %v\n"+
		"  shared names with *Store (promoted or SHADOWED — a shadow is NOT covered by the *Store fix): %v",
		rt.NumMethod(), own, promoted)

	// ---- boot 1: an honest mission. ----
	ss, err := OpenSealed(sealedPath, dk[:], id, 64)
	if err != nil {
		t.Fatalf("SETUP boot 1: %v", err)
	}
	if aerr := ss.InstallAnchorKey(ak[:]); aerr != nil {
		t.Fatalf("SETUP boot 1: anchor key: %v", aerr)
	}
	if _, rerr := ss.ReopenCorpus(p43SealedStage(t)); rerr != nil {
		t.Fatalf("SETUP boot 1: ReopenCorpus: %v", rerr)
	}
	for i := 0; i < 60; i++ {
		if aerr := ss.Store.Append(context.Background(), p43Envelope(t, i)); aerr != nil {
			t.Fatalf("SETUP boot 1: append %d: %v", i, aerr)
		}
	}
	if cerr := ss.Close(); cerr != nil {
		t.Fatalf("SETUP boot 1: close: %v", cerr)
	}

	// ---- boot 2: the act lands on the LIVE scratch, then the sealed surface is driven. ----
	ss2, oerr := OpenSealed(sealedPath, dk[:], id, 64)
	if oerr != nil {
		t.Fatalf("boot 2: %v", oerr)
	}
	live := filepath.Join(ss2.WorkingDir(), "work.db")
	if _, serr := os.Stat(live); serr != nil {
		live = filepath.Join(ss2.WorkingDir(), "work.reopen.db")
	}
	if !p43DamageAnchorPage(t, live) {
		_ = ss2.Close()
		t.Fatalf("SETUP: no qualifying page on the live scratch — this probe measured nothing")
	}

	leaks := map[string]error{}
	record := func(name string, e error) {
		if s := p43EngineSentence(e); s != "" {
			leaks[name] = e
			t.Logf("LEAK on *SealedStore.%s — %q\n    %v", name, s, e)
		} else if e != nil {
			t.Logf("%s refused, in the appliance's own words (first line): %s", name, firstLine(e.Error()))
		} else {
			t.Logf("%s: <nil>", name)
		}
	}

	record("InstallAnchorKey (shadow)", ss2.InstallAnchorKey(ak[:]))
	_, reopenErr := ss2.ReopenCorpus(p43SealedStage(t))
	record("ReopenCorpus", reopenErr)
	_ = ss2.ShredHalf()
	record("Close", ss2.Close())

	// ---- boot 3: whatever the mission is now, an operator still meets it. ----
	ss3, boot3 := OpenSealed(sealedPath, dk[:], id, 64)
	record("<OpenSealed> (the boot)", boot3)
	if ss3 != nil {
		record("Zeroize", ss3.Zeroize())
	}

	// THE VERDICT IS A KNOWN SET, NOT A COUNT, AND IT BITES IN BOTH DIRECTIONS.
	//
	// ⚠️ ReopenCorpus IS MEASURED OPEN AT THIS COMMIT AND IS DELIBERATELY NOT FIXED HERE. CONTRACT §5 scopes
	// *SealedStore OUT of gates/engine-words-seam by name, and a builder does not build what no gate grades —
	// that is how a gate learns the shape of the thing it was supposed to examine. It is handed back as
	// H-b82-4 with this measurement attached, and it is IN SCOPE under RULING-H1-SCOPE-2026-08-10 (a): the
	// promotion front door, no adversary, no live box, no key.
	//
	// A BASELINE, so neither direction is silent: a NEW leaking entry point fails this probe, and so does
	// ReopenCorpus being FIXED — because then this note, and the row it points at, are the stale thing.
	knownOpen := map[string]bool{"ReopenCorpus": true}
	var unexpected, closed []string
	for n := range leaks {
		if !knownOpen[n] {
			unexpected = append(unexpected, n)
		}
	}
	for n := range knownOpen {
		if _, still := leaks[n]; !still {
			closed = append(closed, n)
		}
	}
	sort.Strings(unexpected)
	sort.Strings(closed)
	if len(unexpected) > 0 {
		t.Errorf("24SPILL-P43 §5: a *SealedStore entry point NOT on the recorded open set hands over the "+
			"engine's words: %v.\nThe recorded set is %v (H-b82-4). A new one is a new finding — measure it, "+
			"name it, and do not widen this baseline to make it quiet.", unexpected, sortedKeys(knownOpen))
	}
	if len(closed) > 0 {
		t.Errorf("24SPILL-P43 §5: %v no longer leak(s), so the recorded open set is STALE. That is good news "+
			"and it is still a failure: update this baseline and close H-b82-4 in OPEN-FINDINGS, or the next "+
			"reader believes an open row that is shut.", closed)
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
