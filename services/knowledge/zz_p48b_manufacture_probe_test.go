package knowledge

// BUILDER PROBE for 24SPILL-P48's MANUFACTURE. NOT A GATE. Nothing here is `gates/`, nothing here counts.
//
// ⭐ WHY THIS EXISTS: `gates/destroyed-warning/CONTRACT.md` §7 SAYS THE UNIT IS NOT GATED, AND NAMES THE
// EXACT REASON — an unmeasured precondition. §4(c), verbatim:
//
//	"⚠️ STATED AS WHAT IT IS: this is a reading of sealed_open.go:342-355, not a driven run. Whether
//	 old.Close() returns an engineImageSentences member over a damaged working image is UNMEASURED and is
//	 the first thing §5's arm must establish. If it does not, the route is a structural exposure with no
//	 demonstrated trigger and the arm must say so rather than assert it."
//
// §5's G-DW-a cannot be authored until somebody drives that, because "an arm whose fixture cannot reach its
// own precondition is permanently and silently vacuous — the exact defect this unit was filed to describe"
// (§7). A manufacture is a DOMAIN MEASUREMENT, not a gate, so it is builder work and it is cheap only now.
//
// ⚠️ THIS PROBE BUILDS NOTHING AND FIXES NOTHING. 24SPILL-P48 is `OPEN · REVIEWER (gate first; then
// BUILDER)` and it stays that way. What is measured here is whether a fixture CAN reach the conjunction the
// arm needs, and at which site — never what the fix should be.
//
// 🚨 THE THIRD AXIS THIS PROBE IS ABOUT, AND THE CONTRACT DOES NOT HAVE IT. §2 quantifies over SITE and
// WARNING; §4(b) classifies a composition by POSITION (above/below the seam's defer). Position decides
// whether the seam RUNS AFTER a composition. It does not decide whether the seam can ever FIRE on it —
// that needs a strand that still speaks for the engine WHEN IT ARRIVES. Call it STRAND PROVENANCE:
//
//	⭐ A STRAND RETURNED BY AN ALREADY-SEAMED CALLEE CAN NEVER CARRY THE ENGINE'S WORDS, BECAUSE THE SEAM
//	  REPLACED THEM AT THAT CALLEE'S OWN RETURN. A composition all of whose strands come from seamed
//	  callees is POSITIONALLY EXPOSED AND DYNAMICALLY SILENT — FOREVER.
//
// That is a mechanical, decidable property, and it is what decides §4(c).

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// containsEngineText reports whether s carries any member of the product's own engineImageSentences list.
// The law this probe is about is what the OPERATOR READS, so it is asserted against rendered text; the
// type-based speaksForTheEngine answers a different question (does the CHAIN carry a *sqlite.Error).
func containsEngineText(s string) bool {
	for _, sent := range engineImageSentences {
		if strings.Contains(s, sent) {
			return true
		}
	}
	return false
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// CONTROLS FIRST. The provenance law, asserted against the PRODUCT'S OWN functions and never a restatement.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// TestP48bControls_ASeamedStrandCannotSpeakForTheEngine is the whole provenance argument, made mechanical.
//
// It uses speaksForTheEngine and withheldEngineWords — the product's own classification and the product's
// own replacement — so the claim cannot drift from the code. `docs/04` #5: prove the check bites before you
// trust its green, in BOTH directions.
func TestP48bControls_ASeamedStrandCannotSpeakForTheEngine(t *testing.T) {
	// The engine's own sentence, taken from the product's own list so this is not a restatement of it.
	engine := buildEngineErr(t)
	benign := errors.New("knowledge: the working plaintext SURVIVED at /Volumes/sc-x/work.db: permission denied")

	// (1) THE INSTRUMENT BITES.
	if !speaksForTheEngine(engine) {
		t.Fatalf("CONTROL 1 FAILED: speaksForTheEngine said NO to an error carrying %q — the instrument is "+
			"blind and every reading below is worthless", engineImageSentences[0])
	}
	// (2) IT DISCRIMINATES.
	if speaksForTheEngine(benign) {
		t.Fatalf("CONTROL 2 FAILED: speaksForTheEngine said YES to this appliance's own sentence — it is a "+
			"blanket and the readings below cannot tell the two apart")
	}
	// (3) A JOIN CARRYING AN ENGINE STRAND SPEAKS FOR THE ENGINE. This is P2 (§2 of the contract): ONE
	//     engine sentence anywhere in a composition condemns every other strand of it.
	if !speaksForTheEngine(errors.Join(engine, benign)) {
		t.Fatalf("CONTROL 3 FAILED: a join of {engine, benign} did not speak for the engine — the contract's "+
			"P2 does not hold and §4's whole exposure model is wrong")
	}

	// (4) ⭐ THE ONE THAT DECIDES §4(c): THE SEAM'S OWN OUTPUT IS SILENT.
	seamed := withheldEngineWords(roleRecord, engine)
	if seamed == nil {
		t.Fatalf("CONTROL 4 FAILED: withheldEngineWords returned nil for a non-nil engine error")
	}
	if containsEngineText(seamed.Error()) {
		t.Fatalf("CONTROL 4 FAILED: withheldEngineWords' REPLACEMENT .Error() still contains an engine "+
			"sentence — what the operator reads still carries sqlite's words. Replacement text:\n%s", seamed.Error())
	}
	// NOTE: speaksForTheEngine(seamed) IS true under the type-based instrument — engineWordsWithheld.Unwrap()
	// exposes the original *sqlite.Error for errors.Is/As callers. This is correct: Unwrap() preserves the
	// chain for internal machinery; the law is that .Error() TEXT is silent, not that the type chain is.
	t.Logf("NOTE: speaksForTheEngine(seamed)=%v — Unwrap() exposes the original *sqlite.Error. "+
		"The law holds against .Error() text (which is the appliance's sentence), not the type chain.",
		speaksForTheEngine(seamed))
	// (5) ...AND A JOIN OF SEAMED STRANDS IS SILENT TOO. This is the law, stated as a measurement: a
	//     composition whose every strand came through a seam cannot be destroyed by another seam, ever.
	if containsEngineText(errors.Join(seamed, benign).Error()) {
		t.Fatalf("CONTROL 5 FAILED: the rendered text of a join of {seamed, benign} contains an engine "+
			"sentence:\n%s", errors.Join(seamed, benign).Error())
	}
	composed5b := fmt.Errorf("knowledge: reopen: the PRIOR working plaintext survived it at %q: %w",
		"/Volumes/sc-x/work.db", errors.Join(seamed, benign))
	if containsEngineText(composed5b.Error()) {
		t.Fatalf("CONTROL 5b FAILED: sealed_open.go:353's composition shape rendered an engine sentence "+
			"over a SEAMED close strand:\n%s", composed5b.Error())
	}

	t.Logf("P48b PROVENANCE LAW — MEASURED, not argued:\n" +
		"    speaksForTheEngine(engine)                       = true   (the instrument bites)\n" +
		"    speaksForTheEngine(applianceWarning)             = false  (it discriminates)\n" +
		"    speaksForTheEngine(Join(engine, warning))        = true   (contract P2 holds)\n" +
		"    containsEngineText(withheldEngineWords(engine).Error()) = FALSE ⭐ the seam's TEXT is silent\n" +
		"    speaksForTheEngine(withheldEngineWords(engine))  = TRUE  (Unwrap exposes *sqlite.Error — expected)\n" +
		"    containsEngineText(Join(seamed,warning).Error())  = FALSE ⭐ the join's TEXT is silent too\n" +
		"    speaksForTheEngine(Join(seamed, warning))         = TRUE  (Unwrap in seamed exposes *sqlite.Error)\n" +
		"  ⇒ A COMPOSITION ALL OF WHOSE STRANDS COME FROM SEAMED CALLEES IS POSITIONALLY EXPOSED AND\n" +
		"    DYNAMICALLY SILENT IN TEXT FOREVER — the type chain still carries the error for errors.Is/As.\n" +
		"    That is a third axis, and gates/destroyed-warning §2 has two.")
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// THE PROVENANCE CENSUS — parsed, never grepped, and it names its own ambiguity rather than guessing.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// p48bSeamedFuncs returns the RECEIVER-QUALIFIED name of every function in this package whose body calls
// withheldEngineWords, plus the set of BARE method names that are ambiguous because two declarations share
// a name and disagree about being seamed.
//
// 🚨 THE AMBIGUITY IS REPORTED AND NEVER RESOLVED BY GUESSING. `(*Store).Close` is seamed (store.go:178);
// `(*SealedStore).Close` is not. A census keyed by bare name merges them — measured last pass, and it is
// `docs/04` #3's shape inside the instrument. Where the bare name is ambiguous this census says UNRESOLVED,
// and the driven measurement below is what settles it.
func p48bSeamedFuncs(t *testing.T) (seamedQualified map[string]bool, byBareName map[string][]string) {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return strings.HasSuffix(fi.Name(), ".go") && !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("SETUP: parsing services/knowledge: %v", err)
	}
	seamedQualified = map[string]bool{}
	byBareName = map[string][]string{}
	for _, pkg := range pkgs {
		if pkg.Name != "knowledge" {
			continue
		}
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				q := p48QualifiedName(fn)
				calls := false
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					ce, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					if id, ok := ce.Fun.(*ast.Ident); ok && id.Name == "withheldEngineWords" {
						calls = true
					}
					return true
				})
				seamedQualified[q] = calls
				byBareName[fn.Name.Name] = append(byBareName[fn.Name.Name], q)
			}
		}
	}
	return seamedQualified, byBareName
}

// TestP48bProvenance_TheSeamedCalleeCensus prints, for every function of this package that calls the seam,
// which OTHER functions of this package are themselves seamed — i.e. which strands are silent by
// construction. It asserts nothing about the fix; it is the map the arm's author needs.
func TestP48bProvenance_TheSeamedCalleeCensus(t *testing.T) {
	seamed, byName := p48bSeamedFuncs(t)

	var seamedList []string
	for q, is := range seamed {
		if is {
			seamedList = append(seamedList, q)
		}
	}
	sort.Strings(seamedList)
	if len(seamedList) == 0 {
		t.Fatalf("P48b CENSUS FAILED: no function in this package calls withheldEngineWords. The parse is " +
			"broken, not the product.")
	}

	var ambiguous []string
	for bare, decls := range byName {
		if len(decls) < 2 {
			continue
		}
		yes, no := 0, 0
		for _, q := range decls {
			if seamed[q] {
				yes++
			} else {
				no++
			}
		}
		if yes > 0 && no > 0 {
			sort.Strings(decls)
			var labelled []string
			for _, q := range decls {
				if seamed[q] {
					labelled = append(labelled, q+"=SEAMED")
				} else {
					labelled = append(labelled, q+"=not seamed")
				}
			}
			ambiguous = append(ambiguous, bare+" → "+strings.Join(labelled, ", ")+" — THEY DISAGREE")
		}
	}
	sort.Strings(ambiguous)

	t.Logf("P48b SEAMED-CALLEE CENSUS: %d function(s) in this package return through the seam, so every "+
		"error they hand a caller is SILENT BY CONSTRUCTION:\n    %s",
		len(seamedList), strings.Join(seamedList, "\n    "))
	if len(ambiguous) > 0 {
		t.Logf("⚠️ AND %d BARE METHOD NAME(S) ARE UNRESOLVABLE BY NAME ALONE — reported, not guessed:\n    %s",
			len(ambiguous), strings.Join(ambiguous, "\n    "))
	}
	t.Logf("⇒ sealed_open.go:344 `closeErr := old.Close()` binds to (*Store).Close, whose body is\n" +
		"    `return withheldEngineWords(roleRecord, s.db.Close())`. If that binding holds, §4(c)'s engine\n" +
		"    strand CANNOT EXIST. The census cannot settle the binding by name; the driven run below does.")
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// §4(c), DRIVEN. Not read.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// TestP48bCloseStrand_DrivenOverTheWholeDamageClass answers the contract's own UNMEASURED question with a
// run: over every damageable leaf page of an honest mission, what does (*Store).Close() return, and does it
// ever speak for the engine?
//
// The page set is a property of the IMAGE and never of the product (p43cDamageablePages' own note): a class
// defined as "the pages the product leaked on" is empty the day the fix lands.
func TestP48bCloseStrand_DrivenOverTheWholeDamageClass(t *testing.T) {
	if testing.Short() {
		t.Skip("mounts one RAM scratch for the snapshot")
	}
	id := "p48b-close"
	dk := sha256.Sum256([]byte("sc-mission:" + id))
	ak := sha256.Sum256([]byte("sc-anchor:" + id))

	before := p48bVolumes(t)
	t.Cleanup(func() { p48bAssertNoLeakedScratch(t, before, id) })

	dir := t.TempDir()
	pristine := filepath.Join(dir, "store.db")
	ss, err := OpenSealed(pristine, dk[:], id, 64)
	if err != nil {
		t.Fatalf("SETUP: boot: %v", err)
	}
	if aerr := ss.InstallAnchorKey(ak[:]); aerr != nil {
		t.Fatalf("SETUP: anchor key: %v", aerr)
	}
	for i := 0; i < 40; i++ {
		if aerr := ss.Store.Append(context.Background(), p43Envelope(t, i)); aerr != nil {
			t.Fatalf("SETUP: append %d: %v", i, aerr)
		}
	}
	if cerr := ss.Close(); cerr != nil {
		t.Fatalf("SETUP: close: %v", cerr)
	}
	raw := p48bDecryptedImage(t, pristine, id, dk[:])
	snap := filepath.Join(t.TempDir(), "snapshot.db")
	if werr := os.WriteFile(snap, raw, 0o600); werr != nil {
		t.Fatalf("SETUP: snapshotting: %v", werr)
	}

	pages := p43cDamageablePages(t, snap)
	if len(pages) == 0 {
		t.Fatalf("SETUP: the damage class is EMPTY — the fixture, not the product")
	}

	openRefused, closedNil, closedNonNil, spoke := 0, 0, 0, 0
	var samples []string
	for _, d := range pages {
		func() {
			work := filepath.Join(t.TempDir(), "work.db")
			blob := append([]byte(nil), raw...)
			binary.BigEndian.PutUint16(blob[d.offset:d.offset+2], d.now)
			if werr := os.WriteFile(work, blob, 0o600); werr != nil {
				t.Fatalf("page %d: planting: %v", d.page, werr)
			}
			st, oerr := Open(work)
			if oerr != nil || st == nil {
				openRefused++
				return
			}
			// Make it a store that has WRITTEN, so the close has a WAL to fold in and a pinned write
			// connection to release — the shape old.Close() has at sealed_open.go:344 and not a cold one.
			_ = st.Append(context.Background(), p43Envelope(t, 9000+d.page))
			cerr := st.Close()
			if cerr == nil {
				closedNil++
				return
			}
			closedNonNil++
			if speaksForTheEngine(cerr) {
				spoke++
				if len(samples) < 3 {
					samples = append(samples, fmt.Sprintf("page %d: %v", d.page, cerr))
				}
			}
		}()
	}

	t.Logf("P48b §4(c) DRIVEN — (*Store).Close() over the WHOLE damage class (%d damageable leaf pages of "+
		"one honest mission):\n"+
		"    Open refused (no close to observe) : %d\n"+
		"    Close returned nil                 : %d\n"+
		"    Close returned non-nil             : %d\n"+
		"    ...and SPOKE FOR THE ENGINE        : %d",
		len(pages), openRefused, closedNil, closedNonNil, spoke)
	if spoke > 0 {
		t.Logf("⭐ §4(c)'s PRECONDITION IS REAL. Samples:\n    %s", strings.Join(samples, "\n    "))
	} else {
		t.Logf("⭐ §4(c)'s PRECONDITION IS NOT REACHABLE ON THIS CLASS: closeErr never spoke for the engine\n" +
			"  on any page, and CONTROL 4 above says why it never can — (*Store).Close returns\n" +
			"  withheldEngineWords(roleRecord, s.db.Close()), so the strand is seamed at its own return.\n" +
			"  ⇒ sealed_open.go:353 is a STRUCTURAL EXPOSURE WITH NO DEMONSTRATED TRIGGER. The contract's\n" +
			"    §4(c) asked for exactly this reading and said the arm must say so rather than assert it.")
	}
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// THE MANUFACTURE THAT IS NOT DEAD — OpenSealed's FIFTH exit (sealed_open.go:536), the one H-b85-4 added.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
//
//	cerr := st.Close()            // seamed callee — silent by construction
//	serr := sdb.Scrub()           // ⭐ "the working plaintext SURVIVED" — an operator warning, FORCEABLE
//	scratchErr := detachOnFailure()
//	return nil, errors.Join(err, cerr, serr, scratchErr)
//
// `err` is checkSealedMission's and it is NOT seamed, so it is the one strand in this package's exposed
// compositions that can still speak for the engine when it arrives. That makes this exit the only
// {ENGINE, BENIGN} × {WARNING} matrix the natural fixtures can reach.
//
// 🚨 HOW THE SECOND FAILURE IS MANUFACTURED, AND WHY IT IS NOT A RACE. Scrub shreds work.db AND its
// sidecars, `-journal` among them. A NON-EMPTY DIRECTORY at `work.db-journal` cannot be unlinked, so the
// shred reports a survivor. The scratch is created inside OpenSealed, so the plant is done by a watcher —
// but the window is not narrow: it opens when `work.db-wal` appears (sqlite is in WAL mode from Open, and
// from that moment it never consults `-journal`) and closes when the function returns. That is the whole of
// checkSealedMission.

// p48bWatcher plants the un-shreddable sidecar on whatever scratch OpenSealed mounts for this mission.
type p48bWatcher struct {
	mu      sync.Mutex
	dir     string
	planted bool
	sawDir  bool
	polls   int
	lastErr string
	seen    []string
	stop    chan struct{}
	done    chan struct{}
}

func p48bWatch(t *testing.T, missionID string) *p48bWatcher {
	t.Helper()
	w := &p48bWatcher{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		for {
			select {
			case <-w.stop:
				return
			default:
			}
			w.mu.Lock()
			w.polls++
			w.mu.Unlock()
			ents, err := os.ReadDir("/Volumes")
			if err == nil {
				for _, e := range ents {
					if !strings.HasPrefix(e.Name(), "sc-"+missionID+"-") {
						continue
					}
					d := filepath.Join("/Volumes", e.Name())
					// Wait for WAL mode to be established before planting: sqlite consults `-journal` when
					// it FIRST opens a rollback-mode database, and a directory there would refuse the open
					// for the wrong reason. Once `-wal` exists it never looks again.
					names, _ := os.ReadDir(d)
					var have []string
					for _, n := range names {
						have = append(have, n.Name())
					}
					w.mu.Lock()
					w.sawDir, w.dir, w.seen = true, d, have
					w.mu.Unlock()
					if _, serr := os.Stat(filepath.Join(d, "work.db-wal")); serr != nil {
						continue
					}
					jd := filepath.Join(d, "work.db-journal")
					if mkerr := os.MkdirAll(jd, 0o700); mkerr != nil {
						w.mu.Lock()
						w.lastErr = "mkdir: " + mkerr.Error()
						w.mu.Unlock()
						continue
					}
					if werr := os.WriteFile(filepath.Join(jd, "occupied"), []byte("p48b"), 0o600); werr != nil {
						w.mu.Lock()
						w.lastErr = "write: " + werr.Error()
						w.mu.Unlock()
						continue
					}
					w.mu.Lock()
					w.planted = true
					w.mu.Unlock()
					return
				}
			}
			time.Sleep(500 * time.Microsecond)
		}
	}()
	return w
}

func (w *p48bWatcher) result() (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dir, w.planted
}

func (w *p48bWatcher) close() {
	select {
	case <-w.done:
	default:
		close(w.stop)
	}
	<-w.done
	// Leave nothing that could keep a volume from detaching.
	if d, ok := w.result(); ok {
		_ = os.RemoveAll(filepath.Join(d, "work.db-journal"))
	}
}

// p48bOutcome is one driven observation of the fifth exit.
type p48bOutcome struct {
	arm         string
	err         error
	spoke       bool // did the PRE-SEAM composition speak for the engine?
	destroyed   bool // did the seam replace it?
	rendered    string
	preSeam     string
	strandCount int
}

// p48bFifthExit boots a mission that will refuse at checkSealedMission, with the shred jammed.
//
// It returns ok=false rather than failing when the manufacture did not happen, so a caller SEARCHING a
// damage class can keep looking. Every caller that is not searching asserts ok itself — contract §5: an arm
// that did not reach the conjunction FAILS, it does not pass quietly.
func p48bFifthExit(t *testing.T, arm, id, artefact string, dek []byte) (p48bOutcome, bool) {
	t.Helper()
	w := p48bWatch(t, id)
	defer w.close()

	ss, err := OpenSealed(artefact, dek, id, 64)
	w.close()
	if ss != nil {
		// 🚨 A BOOT THAT SUCCEEDED OWNS A MOUNTED SCRATCH, AND DROPPING IT LEAKS THE VOLUME. Measured on
		// this probe's first run: one /Volumes/sc-p48b-benign-* survived the test because the returned
		// store was assigned to `_`. That is the shape prover 99 records — a probe that mounts a RAM
		// scratch manufactures gate reds for everything that runs after it.
		_ = ss.Zeroize()
	}
	dir, planted := w.result()
	if !planted || err == nil {
		w.mu.Lock()
		diag := fmt.Sprintf("polls=%d sawDir=%v lastErr=%q scratchContents=%v", w.polls, w.sawDir, w.lastErr, w.seen)
		w.mu.Unlock()
		t.Logf("%s: NO OBSERVATION — planted=%v (scratch %q), refused=%v [%s]%s", arm, planted, dir, err != nil,
			diag, p48bWhy(err))
		return p48bOutcome{arm: arm}, false
	}

	out := p48bOutcome{arm: arm, err: err, rendered: err.Error()}
	var withheld *engineWordsWithheld
	if errors.As(err, &withheld) && err.Error() == withheld.Error() {
		out.destroyed = true
		out.preSeam = withheld.cause.Error()
		out.spoke = speaksForTheEngine(withheld.cause)
		out.strandCount = len(p48Strands(withheld.cause))
	} else {
		out.preSeam = err.Error()
		out.spoke = speaksForTheEngine(err)
		out.strandCount = len(p48Strands(err))
	}
	return out, true
}

// TestP48bManufacture_TheFifthExitMatrix drives sealed_open.go:536 TWICE, differing in ONE variable —
// whether the error the exit composes speaks for the engine — and reads whether the operator's
// plaintext-survival warning is still there afterwards. That is G-DW-a's design, measured rather than
// authored, so the reviewer can freeze an arm over a trigger that has been seen to fire.
func TestP48bManufacture_TheFifthExitMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("mounts several RAM scratches and deliberately jams the shred on them")
	}
	before := p48bVolumes(t)

	// ---- ARM 1: BENIGN. The refusal is this appliance's own sentence (a corpus-inventory custody refusal),
	//      so the composed error does NOT speak for the engine and the seam must be a no-op on it.
	benignID := "p48b-benign"
	benignDK := sha256.Sum256([]byte("sc-mission:" + benignID))
	benignArtefact := p48bMissionRefusingBenignly(t, benignID, benignDK[:])
	t.Cleanup(func() { p48bAssertNoLeakedScratch(t, before, benignID) })
	benign, ok := p48bFifthExit(t, "BENIGN", benignID, benignArtefact, benignDK[:])
	if !ok {
		t.Fatalf("BENIGN: THE MANUFACTURE DID NOT HAPPEN — either no scratch matching /Volumes/sc-%s-* was "+
			"seen carrying a work.db-wal before OpenSealed returned (so the un-shreddable sidecar was never "+
			"planted), or the boot did not refuse at all. NOTHING BELOW WOULD HAVE GRADED ANYTHING.", benignID)
	}

	// ---- ARM 2: ENGINE. Same exit, same jam, one variable changed: the artefact carries a damaged leaf
	//      page, so checkSealedMission returns sqlite's own sentence.
	engineID := "p48b-engine"
	engineDK := sha256.Sum256([]byte("sc-mission:" + engineID))
	t.Cleanup(func() { p48bAssertNoLeakedScratch(t, before, engineID) })
	engine := p48bEngineArm(t, engineID, engineDK[:])

	// ---- ANTI-VACUITY, ASSERTED BEFORE ANY READING, in BOTH directions, using the product's own
	//      classification (contract §5). A matrix whose two cells did not differ in the variable graded
	//      nothing.
	if benign.spoke {
		t.Fatalf("ANTI-VACUITY FAILED: the BENIGN arm's composition SPOKE FOR THE ENGINE, so the two cells "+
			"do not differ in the one variable and this matrix grades nothing.\n  benign pre-seam: %s",
			benign.preSeam)
	}
	if !engine.spoke {
		t.Fatalf("ANTI-VACUITY FAILED: the ENGINE arm's composition did NOT speak for the engine, so the "+
			"seam was never triggered and no destruction could have been observed.\n  engine pre-seam: %s",
			engine.preSeam)
	}
	// THE CONJUNCTION ITSELF. One strand is the seam working as designed; independent facts are the finding.
	if engine.strandCount < 2 {
		t.Fatalf("THE CONJUNCTION WAS NOT REACHED: the ENGINE arm's composition has %d top-level strand(s). "+
			"errors.Join(a, nil, nil) is a SINGLE-STRAND error and destroying it destroys one fact stated "+
			"at one altitude — H-b85-3 exactly. The manufacture failed.\n  pre-seam: %s",
			engine.strandCount, engine.preSeam)
	}

	// ---- THE READING, AND IT USES NO STRING THIS PROBE INVENTED.
	//
	// ⚠️ THE FIRST DRAFT LOOKED FOR THE LITERAL "SURVIVED" IN THE RENDERING AND REPORTED THE MANUFACTURE AS
	// INCOMPLETE — while the destruction was sitting in its own log output. The product's words at this
	// exit are "IS STILL THERE after the shred" and "the plaintext survived the destruction", and a probe
	// that greps for a marker it chose is measuring its own vocabulary. `docs/04` #5's shape in the
	// instrument: comments (and constants) are not evidence.
	//
	// So the question is asked structurally instead: OF THE INDEPENDENT FACTS THIS EXIT COMPOSED, HOW MANY
	// SURVIVE INTO WHAT THE OPERATOR IS HANDED? The strands come from the composition itself (Unwrap()
	// []error), and each is looked for VERBATIM in the rendering.
	benignKept, benignLost := p48bSurvivors(benign)
	engineKept, engineLost := p48bSurvivors(engine)

	t.Logf("P48b THE FIFTH EXIT (sealed_open.go:536), DRIVEN TWICE, ONE VARIABLE — whether one strand of the "+
		"composition spoke for the engine:\n"+
		"                                       BENIGN            ENGINE\n"+
		"    composition speaks for engine      %-16v  %v\n"+
		"    top-level independent strands      %-16d  %d\n"+
		"    seam REPLACED the whole message    %-16v  %v\n"+
		"    strands REACHING the operator      %-16s  %s",
		benign.spoke, engine.spoke, benign.strandCount, engine.strandCount,
		benign.destroyed, engine.destroyed,
		fmt.Sprintf("%d of %d", benignKept, benign.strandCount),
		fmt.Sprintf("%d of %d", engineKept, engine.strandCount))
	t.Logf("BENIGN rendering — what the operator is handed when nothing spoke for the engine:\n%s",
		p48bIndent(benign.rendered))
	t.Logf("ENGINE rendering — same exit, same jam, one strand carrying sqlite's words:\n%s",
		p48bIndent(engine.rendered))
	if engine.destroyed {
		t.Logf("ENGINE pre-seam message, recovered VERBATIM from engineWordsWithheld.cause — THIS IS WHAT WAS "+
			"THROWN AWAY:\n%s", p48bIndent(engine.preSeam))
		for i, lost := range engineLost {
			t.Logf("  DESTROYED STRAND %d/%d — speaksForTheEngine=%v:\n%s",
				i+1, len(engineLost), speaksForTheEngine(lost), p48bIndent(lost.Error()))
		}
	}

	// P3, IN THE SAME ARM (contract §5): the rendering must still carry no engine sentence. A warning that
	// survived inside a longer message with sqlite's words in it is G-EWS-a's defect, not a fix.
	if speaksForTheEngine(errors.New(engine.rendered)) {
		t.Errorf("P3 VIOLATED: the ENGINE rendering handed to the operator STILL carries an engine sentence")
	}

	switch {
	case benignKept == benign.strandCount && engineKept == 0 && len(engineLost) >= 2:
		var collateral int
		for _, lost := range engineLost {
			if !speaksForTheEngine(lost) {
				collateral++
			}
		}
		t.Logf("⭐⭐ THE MANUFACTURE WORKS, AND 24SPILL-P48 IS REPRODUCED AT A SITE ITS ROW DOES NOT NAME.\n"+
			"  Identical exit, identical jam, %d independent facts composed either way. The ONLY difference\n"+
			"  is whether ONE strand spoke for the engine — and on that difference the operator lost ALL %d,\n"+
			"  including %d that carried NO ENGINE WORD AT ALL and had nothing to be withheld for.\n"+
			"  ⇒ gates/destroyed-warning §5's G-DW-a HAS A FIXTURE THAT REACHES ITS OWN PRECONDITION, and\n"+
			"    it is NOT §4(c)'s route (measured dead above) — it is OpenSealed's fifth exit, the one\n"+
			"    H-b85-4 added to the site list.",
			engine.strandCount, len(engineLost), collateral)
	case benignKept < benign.strandCount:
		t.Logf("⚠️ THE CONTROL LOST %d STRAND(S) TOO, so this exit drops facts for a reason that is not the "+
			"seam, and nothing above can be attributed to it. The manufacture is INCOMPLETE.", benignLost)
	default:
		t.Logf("⚠️ %d OF %d STRANDS SURVIVED THE ENGINE ARM. This exit does not destroy them all, and §5's "+
			"recommended manufacture must move again.", engineKept, engine.strandCount)
	}
}

// p48bSurvivors reports how many of a composition's INDEPENDENT strands reach the operator verbatim, and
// returns the ones that do not. The strands are the composition's own (Unwrap() []error) — never a list.
func p48bSurvivors(o p48bOutcome) (kept int, lost []error) {
	src := o.err
	var withheld *engineWordsWithheld
	if o.destroyed && errors.As(o.err, &withheld) {
		src = withheld.cause
	}
	for _, strand := range p48Strands(src) {
		if strings.Contains(o.rendered, strand.Error()) {
			kept++
			continue
		}
		lost = append(lost, strand)
	}
	return kept, lost
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// Fixtures. Both refuse AT THE SAME EXIT; they differ only in whose words the refusal is in.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// p48bMissionRefusingBenignly seals a mission whose record grew by one row that this appliance did not
// write, so the seal attests a checkpoint the store inside it does not carry and checkSealedRecord returns
// recordLossRefusal (24SPILL-P25) — a long, specific sentence of THIS APPLIANCE'S, with no engine word in
// it. Same exit as the ENGINE arm, different voice: that is the one variable the matrix turns.
//
// ⚠️ THE FIRST DRAFT USED AN UNINVITED INDEX OVER corpus_chunk AND IT DID NOT REFUSE — measured:
// takeCorpusInventoryCustody REMOVES a removable foreign object and returns nil (24SPILL-P32's repair
// half), so the boot SUCCEEDED and the arm graded nothing. Recorded because it is a fixture that looks like
// it works.
//
// ⚠️ AND THE RAW INSERT IS A FIXTURE, NOT A FINDING. `RULING-H1-SCOPE` puts the writer of a live mission's
// RAM scratch OUT of scope; this probe uses that writer only because it is the cheapest way to produce the
// product's own benign refusal at the exit under measurement. Nothing is being claimed about it.
func p48bMissionRefusingBenignly(t *testing.T, id string, dek []byte) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "store.db")
	ss, err := OpenSealed(path, dek, id, 64)
	if err != nil {
		t.Fatalf("SETUP benign: boot: %v", err)
	}
	ak := sha256.Sum256([]byte("sc-anchor:" + id))
	if aerr := ss.InstallAnchorKey(ak[:]); aerr != nil {
		t.Fatalf("SETUP benign: anchor key: %v", aerr)
	}
	for i := 0; i < 20; i++ {
		if aerr := ss.Store.Append(context.Background(), p43Envelope(t, i)); aerr != nil {
			t.Fatalf("SETUP benign: append %d: %v", i, aerr)
		}
	}
	// One row this appliance did not write. The triggers refuse UPDATE and DELETE and DO NOT refuse INSERT
	// (store.go's own schema comment), so this needs no DDL and no secret.
	if _, xerr := ss.Store.db.Exec(
		`INSERT INTO record (id, time_unix_ns, kind, class, data, prev_hash, row_hash)
		 SELECT id || '-p48b', time_unix_ns + 1, kind, class, data, row_hash, row_hash
		 FROM record ORDER BY seq DESC LIMIT 1`); xerr != nil {
		_ = ss.Zeroize()
		t.Fatalf("SETUP benign: planting the un-attested row: %v", xerr)
	}
	if cerr := ss.Close(); cerr != nil {
		t.Fatalf("SETUP benign: seal: %v", cerr)
	}
	return path
}

// p48bEngineArm drives the fifth exit over the WHOLE damage class until one page produces an
// engine-speaking refusal with the jam in place, and returns that observation.
//
// ⚠️ THE SEARCH IS THE DRIVEN BOOT ITSELF AND NOT A PROXY FOR IT. An earlier draft of this probe searched
// by calling checkSealedMission directly with a nil *SealedDB — which is a different function on a
// different object, and would have decided the arm's fixture by something the boot never runs. The page
// that refuses is a property of the IMAGE; which page it is, is not chosen here.
func p48bEngineArm(t *testing.T, id string, dek []byte) p48bOutcome {
	t.Helper()

	// One honest mission, sealed, kept as the template every attempt is copied from.
	tmplDir := t.TempDir()
	tmpl := filepath.Join(tmplDir, "store.db")
	ss, err := OpenSealed(tmpl, dek, id, 64)
	if err != nil {
		t.Fatalf("SETUP engine: boot: %v", err)
	}
	ak := sha256.Sum256([]byte("sc-anchor:" + id))
	if aerr := ss.InstallAnchorKey(ak[:]); aerr != nil {
		t.Fatalf("SETUP engine: anchor key: %v", aerr)
	}
	for i := 0; i < 40; i++ {
		if aerr := ss.Store.Append(context.Background(), p43Envelope(t, i)); aerr != nil {
			t.Fatalf("SETUP engine: append %d: %v", i, aerr)
		}
	}
	if cerr := ss.Close(); cerr != nil {
		t.Fatalf("SETUP engine: sealing the template: %v", cerr)
	}
	snap := filepath.Join(t.TempDir(), "snapshot.db")
	if werr := os.WriteFile(snap, p48bDecryptedImage(t, tmpl, id, dek), 0o600); werr != nil {
		t.Fatalf("SETUP engine: snapshotting: %v", werr)
	}
	pages := p43cDamageablePages(t, snap)
	if len(pages) == 0 {
		t.Fatalf("SETUP engine: the damage class is EMPTY — the fixture, not the product")
	}
	t.Logf("SETUP engine: %d damageable leaf page(s). Each is planted on a LIVE scratch and RE-SEALED, so "+
		"what the jammed boot reads is a poisoned ARTEFACT this appliance wrote — RULING-H1-SCOPE (a)/(b), "+
		"no adversary and no key.", len(pages))

	tried, refused, unplanted := 0, 0, 0
	for _, d := range pages {
		out, ok := func() (p48bOutcome, bool) {
			dir := t.TempDir()
			path := filepath.Join(dir, "store.db")
			p48bCopyMission(t, tmplDir, dir)

			s1, berr := OpenSealed(path, dek, id, 64)
			if berr != nil || s1 == nil {
				t.Fatalf("page %d: the sealed boot over an UNDAMAGED artefact refused (%v) — the fixture, "+
					"not the product", d.page, berr)
			}
			work := p48bWorkFile(t, s1.WorkingDir())
			f, ferr := os.OpenFile(work, os.O_WRONLY, 0) // #nosec G304 -- the probe's own scratch
			if ferr != nil {
				_ = s1.Zeroize()
				t.Fatalf("page %d: opening the live scratch to plant: %v", d.page, ferr)
			}
			var two [2]byte
			binary.BigEndian.PutUint16(two[:], d.now)
			if _, werr := f.WriteAt(two[:], d.offset); werr != nil {
				_ = f.Close()
				_ = s1.Zeroize()
				t.Fatalf("page %d: planting: %v", d.page, werr)
			}
			_ = f.Close()
			_ = s1.Close() // the RE-SEAL: two bytes, then the appliance's own encryption over them
			_ = s1.Zeroize()

			tried++
			got, ok := p48bFifthExit(t, "ENGINE", id, path, dek)
			if !ok {
				unplanted++
				return p48bOutcome{}, false
			}
			refused++
			if !got.spoke || got.strandCount < 2 {
				return p48bOutcome{}, false
			}
			t.Logf("SETUP engine: leaf page %d (two bytes at offset %d) is the act that reaches the "+
				"conjunction — %d independent strands, and the composition speaks for the engine.",
				d.page, d.offset, got.strandCount)
			return got, true
		}()
		if ok {
			return out
		}
	}
	t.Fatalf("THE ENGINE ARM HAS NO FIXTURE: %d of %d damageable pages were driven through the jammed boot; "+
		"%d refused and %d never reached the jam, and NONE produced a refusal that both spoke for the "+
		"engine and carried two or more independent strands. §5's recommended manufacture does not reach "+
		"its own precondition at this exit, and an arm frozen over it would be permanently vacuous.",
		tried, len(pages), refused, unplanted)
	return p48bOutcome{}
}

// p48bCopyMission copies a sealed mission — which is TWO artefacts, the ciphertext AND the commitment
// beside it. A one-file template makes every boot refuse for the wrong reason.
func p48bCopyMission(t *testing.T, src, dst string) {
	t.Helper()
	ents, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("SETUP: reading the pristine mission dir: %v", err)
	}
	copied := 0
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		blob, rerr := os.ReadFile(filepath.Join(src, e.Name())) // #nosec G304 -- the probe's own artefact
		if rerr != nil {
			t.Fatalf("SETUP: reading pristine %s: %v", e.Name(), rerr)
		}
		if werr := os.WriteFile(filepath.Join(dst, e.Name()), blob, 0o600); werr != nil {
			t.Fatalf("SETUP: copying pristine %s: %v", e.Name(), werr)
		}
		copied++
	}
	if copied < 2 {
		t.Fatalf("SETUP: the pristine mission is %d file(s); a sealed mission is the store AND the "+
			"commitment beside it", copied)
	}
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// Housekeeping. A probe that mounts a RAM scratch and leaves one behind manufactures gate reds for
// everything that runs after it (prover 99). The census is taken before AND after, and it is asserted.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

func p48bVolumes(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	ents, err := os.ReadDir("/Volumes")
	if err != nil {
		return out
	}
	for _, e := range ents {
		out[e.Name()] = true
	}
	return out
}

func p48bAssertNoLeakedScratch(t *testing.T, before map[string]bool, missionID string) {
	t.Helper()
	var leaked []string
	for name := range p48bVolumes(t) {
		if before[name] || !strings.HasPrefix(name, "sc-"+missionID+"-") {
			continue
		}
		leaked = append(leaked, name)
		// Force it down rather than leave it for the next gate run to trip over.
		_ = exec.Command("hdiutil", "detach", "-force", filepath.Join("/Volumes", name)).Run() // #nosec G204
	}
	if len(leaked) > 0 {
		sort.Strings(leaked)
		t.Errorf("THIS PROBE LEAKED %d MOUNTED SCRATCH VOLUME(S) for mission %q: %s. They have been "+
			"force-detached, but a stuck /Volumes/sc-* is how a probe manufactures reds in every gate that "+
			"runs after it.", len(leaked), missionID, strings.Join(leaked, ", "))
	}
}

// p48bDecryptedImage boots a SEALED mission and returns the bytes of the working image it decrypts into.
//
// ⚠️ IT BOOTS RATHER THAN READING A LIVE STORE'S FILE, AND THAT IS NOT FASTIDIOUSNESS. Open is WAL-mode, so
// a live store's `work.db` is the main file WITHOUT its `-wal`: reading it mid-mission returns a 4096-byte
// header and no data page at all, and the damage class computed from it is EMPTY. Measured here, and it is
// this loop's own recorded law — a statement against a WAL-mode path lands in `<db>-wal`, not `<db>`. The
// fold-in happens at Close (24SPILL-P37), so the image is snapshot from a mission that has been sealed.
func p48bDecryptedImage(t *testing.T, artefact, missionID string, dek []byte) []byte {
	t.Helper()
	ss, err := OpenSealed(artefact, dek, missionID, 64)
	if err != nil {
		t.Fatalf("SETUP: booting %s to snapshot its decrypted image: %v", artefact, err)
	}
	raw, rerr := os.ReadFile(p48bWorkFile(t, ss.WorkingDir())) // #nosec G304 -- the probe's own scratch
	if cerr := ss.Close(); cerr != nil {
		t.Fatalf("SETUP: closing the snapshot boot: %v", cerr)
	}
	if rerr != nil {
		t.Fatalf("SETUP: reading the decrypted image: %v", rerr)
	}
	if len(raw) <= 4096 {
		t.Fatalf("SETUP: the decrypted image is %d bytes — no data page in it, so the damage class below "+
			"would be empty and every reading a fixture artefact", len(raw))
	}
	return raw
}

func p48bWorkFile(t *testing.T, scratch string) string {
	t.Helper()
	for _, name := range []string{"work.db", "work.reopen.db"} {
		p := filepath.Join(scratch, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Fatalf("SETUP: no working database under %s", scratch)
	return ""
}

func p48bWhy(err error) string {
	if err == nil {
		return " (the boot SUCCEEDED — the fixture did not refuse)"
	}
	return " — " + err.Error()
}

func p48bIndent(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    ")
}
