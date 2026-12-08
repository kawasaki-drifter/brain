package knowledge

// BUILDER'S MEASUREMENT PROBE for the fix to OPEN-FINDINGS 24SPILL-P38 (gates/seal-readback).
//
// NOTHING HERE IS A GATE. gates/seal-readback/CONTRACT.md §6 puts five measurements on the builder's REPORT
// and §5 names one residual the reviewer's r79 §7 asks this round to try to turn into a number:
//
//	§6.1  WHAT DOES THE CERTIFICATION NOW READ, AND OVER WHAT FRACTION OF THE IMAGE — "as a claim about the
//	      whole file, not as a statement name". ⭐ r79 §7: "if that fraction is stateable it is gateable, and
//	      the round that reads the answer should say whether it now can."
//	§6.3  THE COST, on this host, at two sizes, as a MEASUREMENT and not a recommendation.
//	§6.4  THE SCRATCH PEAK. sealScratchCopies = 2 is 24SPILL-P40's number and §3.3 forbids moving it silently.
//	§6.5  THE HONEST CASE BY CADENCE, NOT ONCE. ⭐ A REFUSAL RATE IS A BERNOULLI COUNT (H-dry75-3).
//	 —    AND THE ATTRIBUTION FOR gates/seal-image's g-img-b, which this fix measured going VACUOUS.
//
// ⭐ THE COVERAGE ANSWER IS A SWEEP AND NOT AN ARGUMENT. §5's first bullet says no arm can prove the
// certification COMPLETE, because the class is "corruption anywhere in the image" and no arm enumerates it.
// A sweep cannot prove completeness either — but it can enumerate one whole ACT over one whole IMAGE, which
// is a fraction with a denominator, and that is what the reviewer asked for instead of an adjective.

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"brain/api/envelope"
)

// p38CertifyHalves reports which halves of the shipped certification refused over one image.
//
// PRIMARY ORACLE: parseCertify — the product's own certification path (seal_image.go). A detector called
// directly measures the detector; going through parseCertify measures the product. 24SPILL-P44: the previous
// version called certifyImageDeclaresTheMission and certifyImageReadsOut directly on a fresh connection,
// so the census warrant measured the detectors whose connection to parseCertify is NOT checked — unwiring
// either from parseCertify left the warrant at 130/130 (100.0 %) on a product with one statement deleted.
//
// ATTRIBUTION (only when parseCertify refuses): separate detector calls to identify which half failed.
// Attribution uses the detectors directly, which is fine — what must go through parseCertify is the
// verdict that counts toward the coverage warrant, not the per-half attribution of a refused image.
func p38CertifyHalves(path string) (declares, readsOut error) {
	// The coverage warrant: parseCertify is the product's gate.
	if certErr := parseCertify(path); certErr == nil {
		return nil, nil // certified — neither half refused
	}
	// Attribution: which half(s) caught it?
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return err, err
	}
	defer func() { _ = db.Close() }()
	return certifyImageDeclaresTheMission(db), certifyImageReadsOut(db)
}

// p38Harm is the harm oracle, and it is a FULL ROW READ of both appliance tables and never a count(*).
// Measured twice before it was written down (builder dry pass §3.2 trap 1; reviewer r79): count(*) over the
// corrupt image returns <nil> and the right number, because it is answered off sqlite_autoindex_* and never
// touches the damaged leaf. AN ARM THAT PROVES HARM WITH count(*) PROVES NOTHING.
func p38Harm(path string) error {
	for _, table := range []string{"corpus_chunk", "record"} {
		if err := p38HarmTable(path, table); err != nil {
			return err
		}
	}
	return nil
}

// p38HarmTable is the harm oracle for ONE half of the mission.
//
// ⚠️ IT EXISTS BECAUSE THE FIRST VERSION OF THIS PROBE DID NOT HAVE IT, AND THAT COST A MEASUREMENT. The
// census below searched for "a page whose mutation harms the mission", found one on a corpus_chunk leaf, and
// then reported Store.Query answering <nil> — because the RECORD was untouched. ⭐ AN OBSERVABLE CHOSEN BY
// THE HALF THE FIXTURE HAPPENED TO DRIVE IS THIS FINDING'S OWN LAW ONE LEVEL UP, and gates/seal-readback
// §2 P2 drives both halves for exactly this reason.
func p38HarmTable(path, table string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	col := "text"
	if table == "record" {
		col = "data"
	}
	var n sql.NullInt64
	return db.QueryRow(`SELECT sum(length(` + col + `)) FROM ` + table).Scan(&n)
}

// p38BuildMission makes an image with BOTH appliance tables populated, through the product's own schema, so
// the sweep below covers the pages the record lives on as well as the corpus's.
//
// ⭐ THE RECORD ROWS ARRIVE THROUGH Store.Append AND THE ANCHOR IS INSTALLED FIRST, WHICH IS NOT COSMETIC.
// An earlier version wrote them with direct SQL and synthetic hashes; VerifyRecord then refused with a
// CHAIN BREAK before it ever reached the damaged page, and Append refused for a missing anchor — so the
// census below was inspecting two refusals that had nothing to do with 24SPILL-P38. ⭐ FIELD-REAL MEANS THE
// INPUT COMES FROM THE REAL PRODUCER; a fixture that injects the record is not measuring the record's
// readers. The corpus still arrives by direct SQL because that IS how the product's corpus arrives.
func p38BuildMission(t *testing.T, chunks, rows int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "work.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("SETUP: open: %v", err)
	}
	if aerr := s.InstallAnchorKey([]byte("p38-probe-anchor-key-0123456789ab")); aerr != nil {
		t.Fatalf("SETUP: install anchor key: %v", aerr)
	}
	tx, terr := s.db.Begin()
	if terr != nil {
		t.Fatalf("SETUP: begin: %v", terr)
	}
	for i := 0; i < chunks; i++ {
		text := fmt.Sprintf("chunk %d — the valve rating is %d psi, padded so this image has many leaf "+
			"pages rather than one page of schema %s", i, 3000+i, strings.Repeat("z", 600))
		res, ierr := tx.Exec(
			`INSERT INTO corpus_chunk(id,doc_id,text,retrieval_text,provenance) VALUES(?,?,?,?,?)`,
			fmt.Sprintf("c%06d", i), "doc-1", text, text, "probe://p38")
		if ierr != nil {
			t.Fatalf("SETUP: insert chunk %d: %v", i, ierr)
		}
		rowid, _ := res.LastInsertId()
		if _, ferr := tx.Exec(`INSERT INTO corpus_fts(rowid,retrieval_text) VALUES(?,?)`, rowid, text); ferr != nil {
			t.Fatalf("SETUP: fts %d: %v", i, ferr)
		}
	}
	if cerr := tx.Commit(); cerr != nil {
		t.Fatalf("SETUP: commit: %v", cerr)
	}
	base := time.Date(2026, 8, 10, 3, 0, 0, 0, time.UTC)
	for i := 0; i < rows; i++ {
		e, eerr := envelope.New(fmt.Sprintf("r%06d", i), base.Add(time.Duration(i)*time.Second),
			envelope.Answer, envelope.Measured,
			envelope.Producer{Model: "m", Tier: "T1", PromptVersion: "v1"},
			[]byte(fmt.Sprintf(`{"n":%d,"pad":"%s"}`, i, strings.Repeat("y", 400))))
		if eerr != nil {
			t.Fatalf("SETUP: envelope %d: %v", i, eerr)
		}
		if aerr := s.Append(context.Background(), e); aerr != nil {
			t.Fatalf("SETUP: append record %d: %v", i, aerr)
		}
	}
	if cerr := s.Close(); cerr != nil {
		t.Fatalf("SETUP: close: %v", cerr)
	}
	return path
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// §6.1 — THE COVERAGE FRACTION, SWEPT RATHER THAN ARGUED.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

func TestP38Coverage_TheFractionOfTheImageTheCertificationNowReads(t *testing.T) {
	honest := p38BuildMission(t, 400, 200)
	src, err := os.ReadFile(honest) //nolint:gosec // a path this test created
	if err != nil {
		t.Fatalf("SETUP: %v", err)
	}
	pageSize := p38PageSize(src)
	pages := len(src) / pageSize
	inflated := uint16(pageSize / 2) //nolint:gosec // pageSize is a 16-bit field by sqlite's own format

	// THE CONTROL FIRST. A sweep whose honest image is already refused measures nothing (docs/04 #3).
	if d, r := p38CertifyHalves(honest); d != nil || r != nil {
		t.Fatalf("PRECONDITION FAILED: the HONEST image is refused — declares=%v readsOut=%v", d, r)
	}
	if h := p38Harm(honest); h != nil {
		t.Fatalf("PRECONDITION FAILED: the honest image cannot be read out of: %v", h)
	}

	dir := t.TempDir()
	cand := filepath.Join(dir, "cand.db")

	var (
		leaves          int // pages carrying 24SPILL-P38's act at all
		harmful         int // ... whose mutation costs the mission a full row read
		harmfulSchema   int // ... of those, caught by the PRE-24SPILL-P38 reading alone
		harmfulReadsOut int // ... of those, caught by the reading this fix adds
		harmless        int // pages whose mutation costs the mission nothing
		harmlessRefused int // ... and which the new reading refuses anyway (the over-refusal direction)
	)
	var missed []int

	for p := 2; p <= pages; p++ {
		off := (p - 1) * pageSize
		if src[off] != 0x0d { // a LEAF TABLE b-tree page — the finding's own act
			continue
		}
		cells := binary.BigEndian.Uint16(src[off+3 : off+5])
		if cells == 0 || cells >= inflated {
			continue
		}
		leaves++

		mutated := make([]byte, len(src))
		copy(mutated, src)
		binary.BigEndian.PutUint16(mutated[off+3:off+5], inflated)
		if werr := os.WriteFile(cand, mutated, 0o600); werr != nil {
			t.Fatalf("writing candidate for page %d: %v", p, werr)
		}

		harm := p38Harm(cand)
		declares, readsOut := p38CertifyHalves(cand)
		switch {
		case harm != nil:
			harmful++
			if declares != nil {
				harmfulSchema++
			}
			if readsOut != nil {
				harmfulReadsOut++
			} else if declares == nil {
				missed = append(missed, p) // ⭐ THE SET THAT MATTERS: harm the whole certification is blind to
			}
		default:
			harmless++
			if readsOut != nil {
				harmlessRefused++
			}
		}
	}

	sort.Ints(missed)
	t.Logf("=== §6.1 COVERAGE — %d-byte image, %d pages of %d bytes, %d chunks + %d record rows ===",
		len(src), pages, pageSize, 400, 200)
	t.Logf("  leaf pages carrying 24SPILL-P38's act ................ %d", leaves)
	t.Logf("  ... whose mutation COSTS THE MISSION a full row read . %d", harmful)
	t.Logf("      caught by the PRE-P38 reading (sqlite_schema) .... %d  <-- the finding", harmfulSchema)
	t.Logf("      caught by the reading THIS FIX ADDS .............. %d", harmfulReadsOut)
	t.Logf("      caught by NEITHER (still laundered) .............. %d  %v", len(missed), missed)
	t.Logf("  ... whose mutation costs the mission NOTHING ......... %d", harmless)
	t.Logf("      refused by the new reading anyway ............... %d  (the over-refusal direction)", harmlessRefused)

	if harmful == 0 {
		t.Fatalf("THE SWEEP MEASURED NOTHING: not one page's mutation harmed the mission, so every number "+
			"above is vacuous. %d leaf pages were tried.", leaves)
	}
	t.Logf("⭐ THE FRACTION, STATED AS §6.1 ASKS: of %d single-act corruptions that COST THIS MISSION ITS "+
		"DATA, the certification before this fix caught %d (%.1f %%) and the certification after it catches "+
		"%d (%.1f %%).", harmful, harmfulSchema, 100*float64(harmfulSchema)/float64(harmful),
		harmfulReadsOut, 100*float64(harmfulReadsOut)/float64(harmful))
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// THE ATTRIBUTION — which half answers which act. This is CONTRACT §2 P3's table, re-measured against the
// fix rather than against HEAD, and it is what says whether gates/seal-image's g-img-b is still about its
// own statement.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

func TestP38Attribution_WhichHalfAnswersWhichAct(t *testing.T) {
	type row struct {
		act      string
		build    func(t *testing.T, path string)
		wantHarm bool
	}
	acts := []row{
		{"a forged sqlite_schema row (24SPILL-P36 / G-IMG-b's act)", func(t *testing.T, p string) {
			forgeMalformed(t, p, "sc_p38_attrib_mismatch")
		}, true},
		{"DROP TABLE record (the membership half)", func(t *testing.T, p string) {
			raw, err := sql.Open("sqlite", "file:"+p)
			if err != nil {
				t.Fatalf("SETUP: %v", err)
			}
			defer func() { _ = raw.Close() }()
			if _, err := raw.Exec(`DROP TABLE record`); err != nil {
				t.Fatalf("SETUP: drop: %v", err)
			}
		}, false},
		{"a WELL-FORMED foreign covering index", func(t *testing.T, p string) {
			raw, err := sql.Open("sqlite", "file:"+p)
			if err != nil {
				t.Fatalf("SETUP: %v", err)
			}
			defer func() { _ = raw.Close() }()
			if _, err := raw.Exec(`CREATE INDEX sc_p38_attrib_foreign ON corpus_chunk(id, text)`); err != nil {
				t.Fatalf("SETUP: index: %v", err)
			}
		}, false},
	}

	t.Logf("=== ATTRIBUTION — the two halves of parseCertify, asked separately ===")
	t.Logf("  %-56s %-9s %-9s %s", "act", "declares", "readsOut", "mission readable")
	for _, a := range acts {
		path := p38BuildMission(t, 60, 40)
		a.build(t, path)
		declares, readsOut := p38CertifyHalves(path)
		verdict := func(e error) string {
			if e != nil {
				return "REFUSES"
			}
			return "blind"
		}
		readable := "yes"
		if p38Harm(path) != nil {
			readable = "NO"
		}
		t.Logf("  %-56s %-9s %-9s %s", a.act, verdict(declares), verdict(readsOut), readable)
	}
	t.Logf("⭐ READ THE FIRST ROW AGAINST gates/seal-image's g-img-b. That mutant replaces the schema ROW " +
		"READ with PRAGMA schema_version and holds everything else constant — and if BOTH halves refuse the " +
		"forged row, the mutation leaves a second detector standing and G-IMG-b cannot go red. Measured " +
		"with the runner: GREEN, i.e. VACUOUS. See REPORT-seal-readback-builder.md §5.")
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// §6.3 THE COST · §6.4 THE SCRATCH PEAK · §6.5 THE HONEST CASE BY CADENCE.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

func TestP38Cost_PriceItOnThisHostAtTwoSizes(t *testing.T) {
	for _, size := range []struct {
		name         string
		chunks, rows int
	}{
		{"small", 60, 40},
		{"large", 4000, 800},
	} {
		path := p38BuildMission(t, size.chunks, size.rows)
		fi, _ := os.Stat(path)
		var declaresNS, readsOutNS, wholeNS int64
		const reps = 20
		for i := 0; i < reps; i++ {
			db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			start := time.Now()
			_ = certifyImageDeclaresTheMission(db)
			mid := time.Now()
			_ = certifyImageReadsOut(db)
			end := time.Now()
			_ = db.Close()
			declaresNS += mid.Sub(start).Nanoseconds()
			readsOutNS += end.Sub(mid).Nanoseconds()
			wholeNS += end.Sub(start).Nanoseconds()
		}
		t.Logf("=== §6.3 COST — %s image, %d bytes (%d chunks, %d record rows), mean of %d ===",
			size.name, fi.Size(), size.chunks, size.rows, reps)
		t.Logf("  the PRE-P38 reading (sqlite_schema + membership) . %v",
			time.Duration(declaresNS/reps).Round(time.Microsecond))
		t.Logf("  the reading THIS FIX ADDS ....................... %v",
			time.Duration(readsOutNS/reps).Round(time.Microsecond))
		t.Logf("  the whole certification now ..................... %v",
			time.Duration(wholeNS/reps).Round(time.Microsecond))
	}
}

func TestP38ScratchPeak_TheCertificationMaterialisesNoThirdCopy(t *testing.T) {
	path := p38BuildMission(t, 2000, 400)
	fi, _ := os.Stat(path)
	dir := filepath.Dir(path)

	pt, err := os.ReadFile(path) //nolint:gosec // a path this test created
	if err != nil {
		t.Fatalf("SETUP: %v", err)
	}

	// ⚠️ THE PEAK IS SAMPLED, AND SAYING SO IS THE POINT. There is no hook inside certifySealedImage to
	// assert on, so this polls the directory the certification runs in while it runs. A sampled maximum can
	// only UNDER-report, so a measurement of "never more than 2 copies" is the weaker claim of the two and
	// is the one recorded — CONTRACT §3.8, a cost is a measurement, not a recommendation.
	var (
		stop     atomic.Bool
		mu       sync.Mutex
		peak     int64
		peakList []string
		wg       sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			var total int64
			var names []string
			ents, rerr := os.ReadDir(dir)
			if rerr == nil {
				for _, e := range ents {
					info, ierr := e.Info()
					if ierr != nil || !info.Mode().IsRegular() {
						continue
					}
					total += info.Size()
					names = append(names, fmt.Sprintf("%s(%d)", e.Name(), info.Size()))
				}
			}
			mu.Lock()
			if total > peak {
				peak, peakList = total, names
			}
			mu.Unlock()
		}
	}()

	cerr := certifySealedImage(pt, path)
	stop.Store(true)
	wg.Wait()

	mu.Lock()
	gotPeak, gotList := peak, peakList
	mu.Unlock()

	sort.Strings(gotList)
	t.Logf("=== §6.4 SCRATCH PEAK — certifySealedImage over a %d-byte image ===", fi.Size())
	t.Logf("  certification verdict ......... %v", cerr)
	t.Logf("  sampled PEAK bytes in the working directory ... %d (%.2f x the image)",
		gotPeak, float64(gotPeak)/float64(fi.Size()))
	t.Logf("  the files at that peak ........................ %v", gotList)
	t.Logf("  sealScratchCopies (the product's own constant) . %d", sealScratchCopies)

	// AND THE SIDECARS ARE GONE AFTERWARDS. ?mode=ro&immutable=1 is the DSN that creates neither -wal nor
	// -shm, which is seal_image.go's §3.4 and gates/seal-image's own arm; this re-measures it rather than
	// inheriting it, because the statement asked through that connection is new.
	var leftovers []string
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.Name() != filepath.Base(path) {
			leftovers = append(leftovers, e.Name())
		}
	}
	sort.Strings(leftovers)
	t.Logf("  files beside the image after the certification . %v", leftovers)
}

func TestP38HonestCadence_ARefusalRateIsABernoulliCount(t *testing.T) {
	// ⭐ H-dry75-3's law, arriving BEFORE the fix ships rather than after it. CONTRACT §5's third bullet:
	// G-RBK-c drives ONE honest mission, and "a certification that refuses one honest shutdown in fifty" is
	// 24SPILL-P40's shape coming through the other door — which one arm cannot see.
	//
	// The cadence is over DISTINCT honest images as well as repeats, because a false accusation that
	// depended on a size or a page boundary would be invisible in N repeats of one image.
	shapes := []struct{ chunks, rows int }{
		{1, 1}, {17, 3}, {60, 40}, {211, 97}, {800, 250},
	}
	const repeats = 40
	refused := 0
	total := 0
	var sentences []string
	for _, s := range shapes {
		path := p38BuildMission(t, s.chunks, s.rows)
		pt, err := os.ReadFile(path) //nolint:gosec // a path this test created
		if err != nil {
			t.Fatalf("SETUP: %v", err)
		}
		for i := 0; i < repeats; i++ {
			total++
			if cerr := certifySealedImage(pt, path); cerr != nil {
				refused++
				if len(sentences) < 3 {
					sentences = append(sentences, fmt.Sprintf("%d chunks/%d rows: %v", s.chunks, s.rows, cerr))
				}
			}
		}
	}
	t.Logf("=== §6.5 THE HONEST CASE, BY CADENCE ===")
	t.Logf("  honest certifications run ..... %d (over %d distinct images)", total, len(shapes))
	t.Logf("  REFUSED ....................... %d", refused)
	if refused > 0 {
		t.Errorf("THE CERTIFICATION FALSELY ACCUSED %d OF %d HONEST IMAGES. gates/seal-readback §2 P5: an "+
			"appliance that will not shut down cleanly on the ordinary case has answered 24SPILL-P38 by "+
			"becoming the failure it describes. First sentences: %v", refused, total, sentences)
	}
}
