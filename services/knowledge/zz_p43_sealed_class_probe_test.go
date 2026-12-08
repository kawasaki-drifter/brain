package knowledge

// BUILDER PROBE for H-b82-4 (REVIEW-r82 §6 item 1). NOT A GATE.
//
// ⭐ WHY THIS EXISTS: THE SEALED SURFACE'S CENSUS IS A CLASS IN THE METHOD AXIS AND A SAMPLE IN THE PAGE
// AXIS — the exact defect CONTRACT §2 P7 was added at r82 to close, still standing one door up, on the
// surface the next unit is about to be gated over.
//
// zz_p43_sealed_surface_probe_test.go drives every exported method of *SealedStore, which is right, and it
// drives them over ONE page: p43DamageAnchorPage searches for the first leaf whose damage refuses the anchor
// read and STOPS there. So the recorded open set {ReopenCorpus} is a statement about one page of a
// thirty-seven-page image. G-EWS-d exists because "a fix shaped to two pages is a hypothesis about the
// class", and 24SPILL-P43's law does not care which axis is sampled — nor which type is under it.
//
// ⚠️ THE ORDER MATTERS AND IT IS THE POINT. The reviewer's queue item 1 is to author H-b82-4's unit
// GATE-FIRST. A gate frozen over a one-page baseline would commit the defect it grades, which is what
// REVIEW-r82 §3 (2) records the reviewer doing to itself inside this very family. This probe measures the
// page axis BEFORE that gate is written, so the domain is a fact when it is frozen and not an assumption.
//
// IT REPORTS; IT FIXES NOTHING. *SealedStore is scoped OUT of gates/engine-words-seam by CONTRACT §5 by
// name. A builder does not build what no gate grades — that is how a gate learns the shape of the thing it
// was meant to examine (REVIEW-r82 §5 (2)).
//
// H-b82-4 SUPERSEDED 2026-09-14 (ops/DEPLOY-WINDOW-RECORD-2026-09-10.md's "A2-fix-3b STEPs 2+3"
// adjudication, 5a6d9ed0f, citing this file's OWN measurement, ops/A2-FIX3B-STEP2-IMPLEMENTATION-
// 2026-09-13.md): the one-page baseline {"ReopenCorpus": true} was stale on the full 30-page sweep this
// session added AllPrimaryTexts to — ReopenCorpus leaked on NONE of the 30 damageable pages measured,
// three separate times. knownOpen below is updated to the empty set; this comment is the record the
// probe's own doc comment above (line 15-18) says a stale baseline must not be widened to make quiet —
// it is narrowed to what was actually measured, not silenced.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// p43cPageLimit bounds the fixture, not the class. Exceeding it FAILS rather than truncating: a sweep that
// silently grades a prefix of the class and reports it as the class is this family's own headline defect.
const p43cPageLimit = 200

// p43cDamage is one damageable leaf page of the honest live scratch, as an offset and the two bytes to plant.
type p43cDamage struct {
	page   int
	offset int64
	was    uint16
	now    uint16
}

// p43cDamageablePages returns the WHOLE class of damageable leaf pages in an image snapshot.
//
// ⚠️ IT IS A PROPERTY OF THE IMAGE AND NEVER OF THE PRODUCT. A page set defined as "the pages the product
// leaked on" is empty the day the fix lands and passes vacuously — G-EWS-d's own note, and the trap that
// cost this family g-img-b.
func p43cDamageablePages(t *testing.T, snapshot string) []p43cDamage {
	t.Helper()
	src, err := os.ReadFile(snapshot) // #nosec G304 -- the probe's own snapshot
	if err != nil {
		t.Fatalf("SETUP: reading the scratch snapshot %s: %v", snapshot, err)
	}
	pageSize := int(binary.BigEndian.Uint16(src[16:18]))
	if pageSize == 1 {
		pageSize = 65536
	}
	if pageSize == 0 || len(src) < pageSize*2 {
		t.Fatalf("SETUP: snapshot is %d bytes at page size %d — too small to hold a data page", len(src), pageSize)
	}
	inflated := uint16(pageSize / 2) //nolint:gosec // pageSize is a 16-bit field by sqlite's own format

	var out []p43cDamage
	for p := 2; (p-1)*pageSize < len(src); p++ {
		off := (p - 1) * pageSize
		if src[off] != 0x0d { // a LEAF table b-tree page
			continue
		}
		cells := binary.BigEndian.Uint16(src[off+3 : off+5])
		if cells == 0 || cells >= inflated {
			continue
		}
		out = append(out, p43cDamage{page: p, offset: int64(off + 3), was: cells, now: inflated})
		if len(out) > p43cPageLimit {
			t.Fatalf("SETUP FAILED: more than %d damageable leaf pages. Raise the bound deliberately rather "+
				"than letting this probe grade a prefix of the class and report it as the class.", p43cPageLimit)
		}
	}
	if len(out) == 0 {
		t.Fatalf("SETUP FAILED: no damageable leaf page in %s. This probe has no domain and reports NOTHING "+
			"about the product (docs/04 #3).", snapshot)
	}
	return out
}

// p43cCauseReachable reports whether the engine's own sentence is still behind a rendering that does not
// carry it — the seam FIRING, observed from outside. Copied in shape from G-EWS-d's theCauseIsStillReachable
// because the gate cannot be imported; it pins no product string.
func p43cCauseReachable(err error) bool {
	for c := errors.Unwrap(err); c != nil; c = errors.Unwrap(c) {
		if p43EngineSentence(c) != "" {
			return true
		}
	}
	return false
}

// p43cReading is one (entry point, outcome) observation.
type p43cReading struct {
	method string // the *SealedStore method name, "" for the boot
	err    error
}

// p43cSealedExclusions is the METHOD-axis census's declared exclusions, each with the reason it cannot carry
// an operator-facing sentence. Anything not driven and not listed here fails the census — the probe must not
// commit the sample defect in the axis it is here to widen.
var p43cSealedExclusions = map[string]string{
	"WorkingDir":    "returns a string and no error; it can carry no refusal at all (driven anyway, below)",
	"ShredHalf":     "returns a cryptoshred.Half, not an error; its Destroy/Gone are the zeroize composition's, graded by gates/zeroize-plaintext",
	"Retrieve":      "promoted from *Store unshadowed and censused by G-EWS-a over the same damage class (driven anyway, below)",
	"RetrieveDense": "promoted from *Store unshadowed, same custody check and error-wrapping as Retrieve (driven anyway, below)",
}

// p43cDriveSealedSurface drives every exported entry point of *SealedStore over one already-damaged mission
// and returns what each one said. The METHOD set is checked against reflection by the caller.
func p43cDriveSealedSurface(t *testing.T, ss *SealedStore, ak []byte, stage string) []p43cReading {
	t.Helper()
	ctx := context.Background()
	var out []p43cReading

	out = append(out, p43cReading{"InstallAnchorKey", ss.InstallAnchorKey(ak)})

	appendErr := ss.Store.Append(ctx, p43Envelope(t, 900))
	out = append(out, p43cReading{"Append", appendErr})

	_, qerr := ss.Query(ctx, Query{Limit: 50})
	out = append(out, p43cReading{"Query", qerr})

	_, rerr := ss.Retrieve(ctx, RetrieveQuery{TopK: 10})
	out = append(out, p43cReading{"Retrieve", rerr})

	// AllPrimaryTexts (A2-fix-3b STEP 2): a full corpus_chunk/corpus_parent scan over the SAME tables
	// Retrieve reads, added for the question-entity guard's corpus-scale lowercase census. Driven here
	// for the same reason Retrieve is: it is a corpus-reading entry point that can encounter the SAME
	// page damage and must degrade to the same legible operator sentence, not a silent or opaque one.
	_, aerr := ss.AllPrimaryTexts(ctx)
	out = append(out, p43cReading{"AllPrimaryTexts", aerr})

	// DistinctDocIDs (A3): a corpus_chunk scan over the SAME table Retrieve/AllPrimaryTexts read, added
	// for the appliance's cross-store routing gate's fixed identity set. Driven here for the identical
	// reason those two are.
	_, iderr := ss.DistinctDocIDs(ctx)
	out = append(out, p43cReading{"DistinctDocIDs", iderr})

	// RetrieveDoc/DocumentSummaries (24LIB-P1, gates/library-scoped-reads): two more corpus_chunk scans
	// over the SAME table Retrieve/AllPrimaryTexts/DistinctDocIDs read, added for the library's scoped
	// reads. Driven here for the identical reason those are — a damaged page on corpus_chunk must
	// degrade both to the same legible, withheld sentence, not a silent or opaque one.
	_, rderr := ss.RetrieveDoc(ctx, DocQuery{DocID: "any-doc", Limit: 10})
	out = append(out, p43cReading{"RetrieveDoc", rderr})
	_, dserr := ss.DocumentSummaries(ctx)
	out = append(out, p43cReading{"DocumentSummaries", dserr})

	// RetrieveDense: this fixture never ingests through the real Python pipeline, so corpus_embedding
	// (Ingestion-owned, dense.go's own doc comment) does not exist here — isNoSuchTable degrades this to
	// (nil, nil) before any page damage on corpus_chunk is even reached. Driven anyway so the METHOD
	// census is complete; a fixture that plants real corpus_embedding rows to measure this arm's OWN
	// damage-page behavior is a separate, not-yet-built follow-up (dense.go's arm is new).
	_, dnerr := ss.RetrieveDense(ctx, []float32{0.1, 0.2, 0.3}, 10)
	out = append(out, p43cReading{"RetrieveDense", dnerr})

	out = append(out, p43cReading{"VerifyRecord", ss.VerifyRecord(ctx)})

	// Returns (CorpusIndexFinding, bool) and NO error, so it can contribute no sentence. Driven so the
	// census is complete, and its inability to be observed is stated rather than assumed (H-b82-6).
	_, _ = ss.CorpusIndexCustody()
	out = append(out, p43cReading{"CorpusIndexCustody", nil})

	// THE FRONT DOOR. RULING-H1-SCOPE (a) names it: the poisoned provisioning artefact promoted through
	// ReopenCorpus. No adversary, no key, no live box.
	_, reopenErr := ss.ReopenCorpus(stage)
	out = append(out, p43cReading{"ReopenCorpus", reopenErr})

	_ = ss.WorkingDir()
	out = append(out, p43cReading{"WorkingDir", nil})
	_ = ss.ShredHalf()
	out = append(out, p43cReading{"ShredHalf", nil})

	out = append(out, p43cReading{"Close", ss.Close()})
	return out
}

// p43cRequireCensusIsTheClass is the METHOD-axis guard: every exported method of *SealedStore is driven or
// declared excluded with a reason.
func p43cRequireCensusIsTheClass(t *testing.T, got []p43cReading) {
	t.Helper()
	driven := map[string]bool{}
	for _, r := range got {
		if r.method != "" {
			driven[r.method] = true
		}
	}
	// Zeroize is driven by the caller as the per-page cleanup, after the surface, and recorded there.
	driven["Zeroize"] = true
	rt := reflect.TypeOf((*SealedStore)(nil))
	var missing []string
	for i := 0; i < rt.NumMethod(); i++ {
		name := rt.Method(i).Name
		if driven[name] {
			continue
		}
		if reason, ok := p43cSealedExclusions[name]; ok {
			t.Logf("census: %s NOT driven — %s", name, reason)
			continue
		}
		missing = append(missing, name)
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("H-b82-4 PROBE FAILED (the census is a sample in the METHOD axis): *SealedStore exports %d "+
			"method(s); these are driven by no arm and excluded by nothing:\n    %s\n\n"+
			"Drive them, or add them to p43cSealedExclusions with the reason they cannot carry an "+
			"operator-facing sentence.", rt.NumMethod(), strings.Join(missing, "\n    "))
	}
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// The probe.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

func TestP43Class_TheSealedSurfaceOverTheWholeDamageClass(t *testing.T) {
	if testing.Short() {
		t.Skip("mounts one RAM scratch per damageable page")
	}
	id := "p43c-sealed"
	dk := sha256.Sum256([]byte("sc-mission:" + id))
	ak := sha256.Sum256([]byte("sc-anchor:" + id))

	// ---- ONE honest mission, built through the product's own writers, then sealed at rest. ----
	// ⚠️ A SEALED MISSION IS TWO ARTEFACTS, NOT ONE — the store and the commitment published beside it
	// (24SPILL-P27). The pristine template is therefore a DIRECTORY, and each page's fresh boot copies all
	// of it: a copy that moved only store.db is the half-restore the product refuses to open, by design.
	pristineDir := t.TempDir()
	pristine := filepath.Join(pristineDir, "store.db")
	ss, err := OpenSealed(pristine, dk[:], id, 64)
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

	// ---- The damage class, read off the honest live scratch. ----
	snap := filepath.Join(t.TempDir(), "scratch-snapshot.db")
	probe, oerr := OpenSealed(pristine, dk[:], id, 64)
	if oerr != nil {
		t.Fatalf("SETUP snapshot boot: %v", oerr)
	}
	live := filepath.Join(probe.WorkingDir(), "work.db")
	if _, serr := os.Stat(live); serr != nil {
		live = filepath.Join(probe.WorkingDir(), "work.reopen.db")
	}
	raw, rerr := os.ReadFile(live) // #nosec G304 -- the probe's own scratch
	if rerr != nil {
		t.Fatalf("SETUP: reading the honest live scratch: %v", rerr)
	}
	if werr := os.WriteFile(snap, raw, 0o600); werr != nil {
		t.Fatalf("SETUP: snapshotting the live scratch: %v", werr)
	}
	_ = probe.Close()

	pages := p43cDamageablePages(t, snap)
	t.Logf("H-b82-4 PROBE: %d damageable leaf page(s) in the honest live scratch (image %d bytes). EVERY one "+
		"is driven through EVERY exported entry point of *SealedStore, on a FRESH sealed boot per page.",
		len(pages), len(raw))

	leakPages := map[string][]int{} // method -> pages on which it handed over the engine's words
	refusedOn := map[string]int{}
	withheldOn := map[string]int{}
	pagesWithARefusal := 0
	censusChecked := false
	var sample string

	for _, d := range pages {
		d := d
		func() {
			dir := t.TempDir()
			path := filepath.Join(dir, "store.db")
			ents, derr := os.ReadDir(pristineDir)
			if derr != nil {
				t.Fatalf("page %d: reading the pristine mission dir: %v", d.page, derr)
			}
			copied := 0
			for _, e := range ents {
				if e.IsDir() {
					continue
				}
				blob, cerr := os.ReadFile(filepath.Join(pristineDir, e.Name())) // #nosec G304 -- the probe's own artefact
				if cerr != nil {
					t.Fatalf("page %d: reading pristine %s: %v", d.page, e.Name(), cerr)
				}
				if werr := os.WriteFile(filepath.Join(dir, e.Name()), blob, 0o600); werr != nil {
					t.Fatalf("page %d: copying pristine %s: %v", d.page, e.Name(), werr)
				}
				copied++
			}
			if copied < 2 {
				t.Fatalf("page %d: the pristine mission is %d file(s). A sealed mission is the store AND the "+
					"commitment beside it; a one-file template makes every boot below refuse for the wrong "+
					"reason and this probe would measure the fixture.", d.page, copied)
			}

			s, berr := OpenSealed(path, dk[:], id, 64)
			if berr != nil || s == nil {
				t.Fatalf("page %d: the sealed boot over an UNDAMAGED artefact refused (%v) — the fixture, not "+
					"the product", d.page, berr)
			}
			// The RAM scratch is torn down whatever happens below. SealedStore.Close returns EARLY when
			// Store.Close errors (sealed_open.go:547) and then never reaches detachScratch, so a probe that
			// relied on Close alone would leak one mounted 64 MB volume of mission plaintext per page.
			defer func() { _ = s.Zeroize() }()

			work := filepath.Join(s.WorkingDir(), "work.db")
			if _, serr := os.Stat(work); serr != nil {
				work = filepath.Join(s.WorkingDir(), "work.reopen.db")
			}
			// The act is planted through a raw descriptor while sqlite holds the file: two bytes at one
			// offset, the same act 24SPILL-P38 measured, at THIS page rather than at the first qualifying one.
			f, ferr := os.OpenFile(work, os.O_WRONLY, 0) // #nosec G304 -- the probe's own scratch
			if ferr != nil {
				t.Fatalf("page %d: opening the live scratch to plant: %v", d.page, ferr)
			}
			var two [2]byte
			binary.BigEndian.PutUint16(two[:], d.now)
			if _, werr := f.WriteAt(two[:], d.offset); werr != nil {
				t.Fatalf("page %d: planting: %v", d.page, werr)
			}
			_ = f.Close()

			got := p43cDriveSealedSurface(t, s, ak[:], p43SealedStage(t))
			got = append(got, p43cReading{"Zeroize", s.Zeroize()})

			if !censusChecked {
				p43cRequireCensusIsTheClass(t, got)
				censusChecked = true
			}

			refusedHere := false
			for _, r := range got {
				if r.err == nil {
					continue
				}
				refusedHere = true
				refusedOn[r.method]++
				if e := p43EngineSentence(r.err); e != "" {
					leakPages[r.method] = append(leakPages[r.method], d.page)
					if sample == "" {
						sample = "*SealedStore." + r.method + " on page " + itoa(d.page) + ": " + r.err.Error()
					}
				}
				if p43cCauseReachable(r.err) {
					withheldOn[r.method]++
				}
			}
			if refusedHere {
				pagesWithARefusal++
			}
		}()
	}

	// ⚠️ ANTI-VACUITY. A run in which nothing refused on any page inspected no operator-facing sentence at
	// all, and "no engine sentence found" over zero sentences reports NOTHING (docs/04 #3).
	if pagesWithARefusal == 0 {
		t.Fatalf("H-b82-4 PROBE FIXTURE FAILED (VACUOUS): %d damaged page(s) driven through every exported "+
			"entry point of *SealedStore and NOTHING refused anywhere.", len(pages))
	}

	names := make([]string, 0, len(refusedOn))
	for n := range refusedOn {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		b.WriteString("\n    ")
		b.WriteString(n)
		b.WriteString(": refused on ")
		b.WriteString(itoa(refusedOn[n]))
		b.WriteString(" of ")
		b.WriteString(itoa(len(pages)))
		b.WriteString(" page(s), cause reachable on ")
		b.WriteString(itoa(withheldOn[n]))
		if ps, leaked := leakPages[n]; leaked {
			b.WriteString(", ⭐ SPOKE FOR THE ENGINE on ")
			b.WriteString(itoa(len(ps)))
		}
	}
	t.Logf("H-b82-4 PROBE MATRIX over %d damageable page(s):%s", len(pages), b.String())
	if sample != "" {
		t.Logf("first leak, verbatim:\n    %s", sample)
	}

	// THE VERDICT IS A KNOWN SET AND IT BITES IN BOTH DIRECTIONS — the same discipline as the one-page
	// probe, now over the whole page class. A NEW leaking entry point fails it; a KNOWN one being fixed
	// while this baseline still says otherwise also fails it — H-b82-4's own supersession (this file's own
	// doc comment above) is exactly that second case, measured, not assumed: empty until the next real leak.
	knownOpen := map[string]bool{}
	var unexpected, closed []string
	for n := range leakPages {
		if !knownOpen[n] {
			unexpected = append(unexpected, n)
		}
	}
	for n := range knownOpen {
		if _, still := leakPages[n]; !still {
			closed = append(closed, n)
		}
	}
	sort.Strings(unexpected)
	sort.Strings(closed)
	if len(unexpected) > 0 {
		t.Errorf("H-b82-4: a *SealedStore entry point NOT on the recorded open set hands the operator the "+
			"engine's own sentence: %v.\nThe recorded set is %v, and it was recorded over ONE page. This is the "+
			"page axis being a class: measure it, name it, and do NOT widen this baseline to make it quiet.",
			unexpected, sortedKeys(knownOpen))
	}
	if len(closed) > 0 {
		t.Errorf("H-b82-4: %v no longer leak(s) on ANY damageable page, so the recorded open set is STALE. "+
			"Update this baseline and close H-b82-4, or the next reader believes an open row that is shut.", closed)
	}
}

// itoa is strconv.Itoa without the import churn in a file that otherwise needs none.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
