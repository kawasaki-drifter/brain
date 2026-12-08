package knowledge

// BUILDER PROBE for 24SPILL-P48 (the head of the reviewer's queue at 3dd60995). NOT A GATE.
//
// ⭐ WHY THIS EXISTS: 24SPILL-P48 IS ONE MEASURED DESTRUCTION AT ONE SEAM CALL SITE, AND THE SEAM HAS
// ELEVEN. Prover 114 measured `sealed_open.go:148` deleting ReopenCorpus's unwinding report — the appliance
// composed a fact, the seam REPLACED the message that carried it, and the fact was gone. The gate for that
// finding has not been authored yet. The question it must be frozen over is not "is that line wrong" but
// WHAT IS THE CLASS OF FACT THIS SEAM DESTROYS, AT EVERY SITE — and this unit's own law, earned three
// commits ago, is that a fix (or a finding) at one site is a hypothesis about a class.
//
// ⚠️ THE ORDER MATTERS AND IT IS THE POINT. `PROMPT-BUILD.md` §2: a unit built before its gate exists is a
// unit whose gate learns its shape. This probe BUILDS NOTHING and FIXES NOTHING — 24SPILL-P48 is
// `OPEN · REVIEWER (gate first; then BUILDER)` and it stays that way. What it does is make the domain a
// measurement before it is frozen, which is the one thing that is cheap only now.
//
// THE INSTRUMENT IS THE PRODUCT'S OWN MEMORY OF WHAT IT THREW AWAY. engineWordsWithheld keeps the whole
// pre-seam error as its `cause` and never renders it, so the destroyed message is recoverable VERBATIM from
// the returned error: no product edit, no second run with the seam removed, no restatement of any product
// string. Everything below is read off one run of the real exits over the real damage class.
//
// 🚨 AND THE DISCRIMINATOR IS MECHANICAL, NEVER TEXTUAL. A `%w` chain is ONE event described at rising
// altitude, and replacing it is exactly what the seam is for. An `errors.Join` composes INDEPENDENT facts
// about DIFFERENT events — the shred that failed, the scratch that would not detach, the reopen that
// unwound — and replacing THAT is 24SPILL-P48. The two are told apart by the `Unwrap() []error` interface,
// which is the composition itself, and not by looking at words (r79: a grep cannot tell code from prose).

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
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// The instrument.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// p48BranchKind is what one destroyed strand WAS. The three are exhaustive by construction and the third is
// the one 24SPILL-P48 is about.
type p48BranchKind string

const (
	// p48Engine — the strand carries sqlite's own sentence. Destroying it IS the seam's purpose.
	p48Engine p48BranchKind = "the ENGINE's own sentence (destroying it is the seam's purpose)"
	// p48Withheld — the strand is itself a seam replacement, i.e. this appliance's paragraph, composed by an
	// inner call site and then replaced again by an outer one. Nothing operator-facing is lost, but the ROLE
	// may change under them (24SPILL-P49's axis, recorded not graded).
	p48Withheld p48BranchKind = "an INNER SEAM's own replacement (re-issued at a different role)"
	// p48Appliance — this appliance's own composed fact, destroyed and NOT re-issued anywhere. ⭐ THIS IS
	// 24SPILL-P48's CLASS.
	p48Appliance p48BranchKind = "⭐ THIS APPLIANCE'S OWN FACT, DESTROYED AND NOT RE-ISSUED"
)

// p48Branch is one independent strand of a destroyed message.
type p48Branch struct {
	kind p48BranchKind
	text string
}

// p48Destruction is one observation of the seam replacing a message.
type p48Destruction struct {
	exit      string // the operator-facing exit that returned it
	page      int    // the damaged page the act was planted on
	destroyed string // the pre-seam message, verbatim, as the operator would have read it
	branches  []p48Branch
	joined    bool // the destroyed message composed INDEPENDENT facts (errors.Join), not one %w chain
}

// p48Strands returns the INDEPENDENT facts a destroyed message was composed of.
//
// It descends through single-wrapper frames only until the first multi-branch node, and returns that node's
// branches WHOLE. A branch that is itself a `%w` chain is ONE fact stated at its own altitude, and cutting it
// down to its leaf would be the probe restating the product's composition instead of reading it. An error
// with no multi-branch node anywhere is one fact, returned as itself.
//
// ⚠️ A JOIN NESTED INSIDE A BRANCH IS NOT FLATTENED. Stated rather than hidden: the count below is the
// TOP-LEVEL independence of the destroyed message, which is the property 24SPILL-P48 is about.
func p48Strands(err error) []error {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if m, ok := e.(interface{ Unwrap() []error }); ok {
			return m.Unwrap()
		}
	}
	return []error{err}
}

// p48Destroyed reports what the seam threw away, or ok=false if this error is not a seam replacement.
func p48Destroyed(exit string, page int, err error) (p48Destruction, bool) {
	if err == nil {
		return p48Destruction{}, false
	}
	// errors.As traverses outermost-inward, so this finds the LAST seam to fire — the one whose replacement
	// the operator actually reads.
	var w *engineWordsWithheld
	if !errors.As(err, &w) {
		return p48Destruction{}, false
	}
	if w.cause == nil {
		return p48Destruction{}, false
	}
	d := p48Destruction{exit: exit, page: page, destroyed: w.cause.Error()}
	strands := p48Strands(w.cause)
	d.joined = len(strands) > 1
	for _, s := range strands {
		b := p48Branch{text: s.Error()}
		switch {
		case speaksForTheEngine(s):
			b.kind = p48Engine
		default:
			if _, inner := s.(*engineWordsWithheld); inner {
				b.kind = p48Withheld
			} else {
				b.kind = p48Appliance
			}
		}
		d.branches = append(d.branches, b)
	}
	return d, true
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// The SITE axis is a class, and it is parsed.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// p48SiteRoute names, for every function of this package that calls the seam, how THIS PROBE reaches it.
// A site that is neither driven nor routed fails the census: a probe that measured ten of eleven sites and
// reported "the class" would be committing the defect it exists to measure.
//
// ⚠️ EVERY ENTRY IS A ROUTE THAT IS DRIVEN, NOT AN EXCUSE. There are no exclusions in this map and there is
// no room for one — every call site of this seam is on an operator-facing path by construction, because that
// is what the seam is for.
var p48SiteRoute = map[string]string{
	"OpenSealed":                  "driven directly: the sealed boot over the damaged artefact",
	"(*SealedStore).ReopenCorpus": "driven directly: the promotion front door",
	"ReopenUnsealed":              "driven directly: the operator's corpus reload",
	"(*Store).InstallAnchorKey":   "driven directly on the booted store",
	"(*Store).VerifyRecord":       "driven directly on the booted store",
	"(*Store).Append":             "driven directly on the booted store",
	"(*Store).Query":              "driven directly on the booted store",
	"(*Store).Retrieve":           "driven directly on the booted store (the citing path)",
	"(*Store).AllPrimaryTexts":    "driven directly on the booted store (the question-entity guard's corpus-scale census source, A2-fix-3b STEP 2)",
	"(*Store).DistinctDocIDs":     "driven directly on the booted store (the cross-store routing gate's fixed identity set, A3)",
	"(*Store).RetrieveDoc":        "driven directly on the booted store (the library's doc-scoped read, 24LIB-P1)",
	"(*Store).DocumentSummaries":  "driven directly on the booted store (the library's document view, 24LIB-P1)",
	"(*Store).ChunksByID":         "driven directly on the booted store (the thread citation re-fetch's targeted lookup, 24THREAD-P1)",
	"(*Store).RetrieveDense":      "driven directly on the booted store (the dense arm)",
	"(*Store).Close":              "driven INDIRECTLY: beneath SealedStore.Close, the shutdown that re-seals",
	"(*Store).corpusExtent":       "driven INDIRECTLY, twice: checkSealedCorpus at the boot, and the Seal that Close runs",
}

// p48Site is one call of the seam, with the shape that decides what can reach it.
type p48Site struct {
	fn        string // "(*Store).Close", "OpenSealed" — RECEIVER-QUALIFIED, see below
	at        string // file:line
	line      int
	inDefer   bool // the call is inside a top-level `defer func(){…}()` of the enclosing function
	deferFrom int  // the line that defer statement starts on, 0 if inline
	deferTo   int  // the line it ends on
}

// p48SeamSites parses the package and returns every call site of withheldEngineWords, keyed by the
// RECEIVER-QUALIFIED name of the function that makes it.
//
// PARSED, NEVER GREPPED. r79 paid for this: a grep cannot tell code from prose, and this package's comments
// quote the seam's name in five places.
//
// 🚨 THE RECEIVER IS PART OF THE KEY, AND THIS PROBE'S FIRST RUN IS WHY. Keyed by bare function name,
// `(*Store).Close` (which calls the seam, store.go:178) and `(*SealedStore).Close` (which does not, but
// composes an errors.Join at sealed_open.go:610) MERGED INTO ONE ENTRY, and the structural arm below
// reported the class live at a site that cannot reach it. Two methods, one name, one wrong answer —
// `docs/04` #3's shape inside the instrument built to measure it.
func p48SeamSites(t *testing.T) map[string][]p48Site {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("SETUP: parsing the knowledge package: %v", err)
	}
	out := map[string][]p48Site{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				name := p48QualifiedName(fn)
				// The top-level defer statements of this function, as line ranges, so a seam call can be
				// told from a seam DEFER — the difference decides which compositions precede it.
				type span struct{ from, to int }
				var defers []span
				for _, stmt := range fn.Body.List {
					ds, isDefer := stmt.(*ast.DeferStmt)
					if !isDefer {
						continue
					}
					defers = append(defers, span{fset.Position(ds.Pos()).Line, fset.Position(ds.End()).Line})
				}
				ast.Inspect(fn, func(n ast.Node) bool {
					call, isCall := n.(*ast.CallExpr)
					if !isCall {
						return true
					}
					id, isIdent := call.Fun.(*ast.Ident)
					if !isIdent || id.Name != "withheldEngineWords" {
						return true
					}
					pos := fset.Position(call.Lparen)
					s := p48Site{fn: name, at: filepath.Base(pos.Filename) + ":" + itoa(pos.Line), line: pos.Line}
					for _, d := range defers {
						if pos.Line >= d.from && pos.Line <= d.to {
							s.inDefer, s.deferFrom, s.deferTo = true, d.from, d.to
						}
					}
					out[name] = append(out[name], s)
					return true
				})
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("SETUP FAILED: the parser found NO call site of withheldEngineWords. This probe has no " +
			"domain and reports NOTHING about the product (docs/04 #3).")
	}
	return out
}

// p48QualifiedName renders a FuncDecl as "(*Store).Close" / "OpenSealed".
func p48QualifiedName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	switch rt := fn.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if id, ok := rt.X.(*ast.Ident); ok {
			return "(*" + id.Name + ")." + fn.Name.Name
		}
	case *ast.Ident:
		return "(" + rt.Name + ")." + fn.Name.Name
	}
	return fn.Name.Name
}

func p48SiteList(sites []p48Site) string {
	var out []string
	for _, s := range sites {
		if s.inDefer {
			out = append(out, s.at+" (inside the top-level defer at lines "+itoa(s.deferFrom)+"–"+itoa(s.deferTo)+")")
			continue
		}
		out = append(out, s.at+" (inline)")
	}
	return strings.Join(out, ", ")
}

// p48JoinsIn counts the errors.Join compositions inside each function that calls the seam. This is the
// STRUCTURAL half of 24SPILL-P48's domain: a seam site can only destroy independent facts if independent
// facts can reach it, and that is a property of the function's own composition rather than of any fixture.
//
// ⚠️ IT COUNTS COMPOSITIONS, NOT REACHABLE ONES. errors.Join(a, b, c) with b and c nil returns a
// single-strand error, so a site counted here may be dynamically degenerate on every input a given act can
// produce — which is precisely what the sweep below measures, and the two halves are only meaningful
// together.
func p48JoinsIn(t *testing.T, sites map[string][]p48Site) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("SETUP: parsing the knowledge package: %v", err)
	}
	out := map[string][]string{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				name := p48QualifiedName(fn)
				seams, calls := sites[name]
				if !calls {
					continue
				}
				ast.Inspect(fn, func(n ast.Node) bool {
					call, isCall := n.(*ast.CallExpr)
					if !isCall {
						return true
					}
					sel, isSel := call.Fun.(*ast.SelectorExpr)
					if !isSel || sel.Sel.Name != "Join" {
						return true
					}
					pkgID, isIdent := sel.X.(*ast.Ident)
					if !isIdent || pkgID.Name != "errors" {
						return true
					}
					pos := fset.Position(call.Lparen)
					out[name] = append(out[name], filepath.Base(pos.Filename)+":"+itoa(pos.Line)+
						" (of "+itoa(len(call.Args))+", "+p48Reach(pos.Line, seams)+")")
					return true
				})
			}
		}
	}
	return out
}

// p48Reach says whether a composition at this line is EXPOSED to the seam or PROTECTED from it.
//
// ⭐ THE ORDER IS THE WHOLE OF 24SPILL-P48 AND IT IS MECHANICAL. A seam registered as a top-level defer runs
// LAST, so every composition in the function body precedes it and is exposed. A seam that is a LINE INSIDE
// such a defer splits that defer in two: what the defer composes ABOVE the seam is exposed, what it composes
// BELOW is protected — which is exactly the distinction the builder of 43c5e069 made by hand at
// sealed_open.go:148 (the recover's join above it, EXPOSED; the shred's join below it, PROTECTED), and it is
// the reason the finding exists at one of those two and not the other.
func p48Reach(joinLine int, seams []p48Site) string {
	for _, s := range seams {
		if s.inDefer && joinLine > s.line && joinLine <= s.deferTo {
			return "PROTECTED: composed inside the seam's own defer, BELOW it"
		}
	}
	return "⭐ EXPOSED: composed before the seam replaces the message"
}

// TestP48Structure names every seam site at which 24SPILL-P48's class is STRUCTURALLY live — i.e. where an
// errors.Join can reach the replacement — independently of whether any fixture drives it.
func TestP48Structure_WhichSeamSitesCanEverReceiveAJoin(t *testing.T) {
	sites := p48SeamSites(t)
	joins := p48JoinsIn(t, sites)
	var live, inert []string
	exposed := 0
	for fn := range sites {
		at, ok := joins[fn]
		if !ok {
			inert = append(inert, fn)
			continue
		}
		sort.Strings(at)
		for _, j := range at {
			if strings.Contains(j, "EXPOSED") {
				exposed++
			}
		}
		live = append(live, "    "+fn+" — seam at "+p48SiteList(sites[fn])+
			"\n        joins in the same function:\n            "+strings.Join(at, "\n            "))
	}
	sort.Strings(live)
	sort.Strings(inert)
	if len(live) == 0 {
		t.Fatalf("P48 STRUCTURE FAILED (VACUOUS): not one seam site can receive a joined error, which would "+
			"make 24SPILL-P48 unreachable everywhere including at the site it was MEASURED at. The finding "+
			"says otherwise, so this arm is wrong. Sites: %v", sortedKeys2(sites))
	}
	t.Logf("P48 STRUCTURE: the class is live in %d of %d seam-calling function(s), across %d EXPOSED "+
		"composition(s) — and the finding names ONE of them:\n%s\n"+
		"    inert (no errors.Join in the function at all, so one fact per replacement by construction): %v",
		len(live), len(sites), exposed, strings.Join(live, "\n"), inert)
}

// sortedKeys2 is sortedKeys for a map whose values are not bools.
func sortedKeys2(m map[string][]p48Site) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// THE CONTROLS. Cheap, and every one of them is driven and read before the sweep's output is believed.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

func TestP48Controls_TheInstrumentBitesAndDiscriminates(t *testing.T) {
	engineSentence := engineImageSentences[0]
	applianceFact := "knowledge: the promoted plaintext corpus SURVIVED its shred — the mission's content is " +
		"readable in the clear on durable storage"

	// ---- CONTROL 1: a benign error. The seam is a no-op, so there is NOTHING destroyed, and an instrument
	// that reported a destruction here would be manufacturing its own finding.
	benign := errors.New(applianceFact)
	if speaksForTheEngine(benign) {
		t.Fatalf("CONTROL 1 FIXTURE: the benign error speaks for the engine — it is not benign")
	}
	if got := withheldEngineWords(roleMission, benign); got != benign {
		t.Fatalf("CONTROL 1: the seam is not a no-op on an error that does not speak for the engine: %v", got)
	}
	if _, ok := p48Destroyed("control1", 0, withheldEngineWords(roleMission, benign)); ok {
		t.Errorf("CONTROL 1 FAILED: the instrument reported a destruction where the seam did not fire.")
	}

	// ---- CONTROL 2: a JOIN of one appliance fact and one engine sentence. The seam replaces the whole
	// composition, so the appliance's fact is destroyed. THE INSTRUMENT MUST SEE IT.
	joined := errors.Join(errors.New(applianceFact), errors.New(engineSentence))
	if !speaksForTheEngine(joined) {
		t.Fatalf("CONTROL 2 FIXTURE: the joined error does not speak for the engine, so the seam will not " +
			"fire and this control would pass vacuously")
	}
	d, ok := p48Destroyed("control2", 0, withheldEngineWords(roleMission, joined))
	if !ok {
		t.Fatalf("CONTROL 2 FAILED: the seam fired and the instrument saw no destruction.")
	}
	if !d.joined {
		t.Errorf("CONTROL 2 FAILED: the destroyed message composed TWO independent facts and the instrument "+
			"called it one: %+v", d.branches)
	}
	var sawAppliance bool
	for _, b := range d.branches {
		if b.kind == p48Appliance && strings.Contains(b.text, "SURVIVED its shred") {
			sawAppliance = true
		}
	}
	if !sawAppliance {
		t.Errorf("CONTROL 2 FAILED: the appliance's own destroyed fact was not classified as one: %+v", d.branches)
	}

	// ---- CONTROL 3: a `%w` CHAIN carrying the same engine sentence at a lower altitude. ⭐ THIS IS THE
	// DISCRIMINATION THE GATE WILL NEED: one event described by the appliance, whose replacement is the seam
	// working as designed, and NOT 24SPILL-P48. An instrument that called this a destroyed independent fact
	// would red every seam site in the product and grade nothing.
	chained := fmt.Errorf("knowledge: reopen: carry record: %w", errors.New(engineSentence))
	if !speaksForTheEngine(chained) {
		t.Fatalf("CONTROL 3 FIXTURE: the chained error does not speak for the engine")
	}
	c, ok := p48Destroyed("control3", 0, withheldEngineWords(roleMission, chained))
	if !ok {
		t.Fatalf("CONTROL 3 FAILED: the seam fired and the instrument saw no destruction.")
	}
	if c.joined {
		t.Errorf("CONTROL 3 FAILED: a %%w chain is ONE fact at rising altitude and the instrument called it "+
			"independent facts: %+v", c.branches)
	}
	if len(c.branches) != 1 || c.branches[0].kind != p48Engine {
		t.Errorf("CONTROL 3 FAILED: the one strand of a chain carrying the engine's sentence must be the "+
			"engine's: %+v", c.branches)
	}

	// ---- CONTROL 4: an INNER seam's replacement joined with an engine sentence. The outer seam destroys a
	// paragraph this appliance already composed for the operator, at a possibly different ROLE.
	inner := withheldEngineWords(roleCorpus, errors.New(engineSentence))
	if speaksForTheEngine(inner) {
		t.Fatalf("CONTROL 4 FIXTURE: the inner replacement still speaks for the engine — the seam is broken, " +
			"and that is gates/engine-words-seam's finding, not this probe's")
	}
	outer := withheldEngineWords(roleMission, errors.Join(inner, errors.New(engineSentence)))
	o, ok := p48Destroyed("control4", 0, outer)
	if !ok {
		t.Fatalf("CONTROL 4 FAILED: the outer seam fired and the instrument saw no destruction.")
	}
	var sawInner bool
	for _, b := range o.branches {
		if b.kind == p48Withheld {
			sawInner = true
		}
	}
	if !sawInner {
		t.Errorf("CONTROL 4 FAILED: an inner seam's own replacement was destroyed and the instrument did not "+
			"say so: %+v", o.branches)
	}

	// ⚠️ THE SUMMARY IS CONDITIONAL, AND THE NEGATIVE CONTROL BELOW IS WHY. t.Errorf does not stop the
	// function, so an unconditional "all four fired" prints on a run in which none of them did — a line that
	// says the instrument is sound underneath the evidence that it is not. Measured: with p48Strands cut down
	// to `return []error{err}`, CONTROL 2 and CONTROL 4 both failed and this line still claimed four passes.
	if !t.Failed() {
		t.Logf("P48 CONTROLS: all four fired. no-op ✓ · join detected ✓ · %%w chain discriminated ✓ · " +
			"inner replacement recognised ✓")
	}
}

// ═══════════════════════════════════════════════════════════════════════════════════════════════════════
// The sweep.
// ═══════════════════════════════════════════════════════════════════════════════════════════════════════

// p48Drive runs every operator-facing exit that reaches a seam call site, over one already-damaged mission,
// and returns what each one said.
//
// ⚠️ ORDER IS LOAD-BEARING, and it is the gate's own order for the same reason: the destructive exits come
// last, and the mission is torn down with Zeroize because SealedStore.Close returns EARLY when Store.Close
// errors and therefore never detaches the scratch — a sweep that ended at Close would leave one mounted
// 64 MB RAM volume of mission plaintext per page.
func p48Drive(t *testing.T, ss *SealedStore, ak []byte, stage string, page int) []p48Destruction {
	t.Helper()
	ctx := context.Background()
	var out []p48Destruction

	record := func(exit string, err error) {
		if d, ok := p48Destroyed(exit, page, err); ok {
			out = append(out, d)
		}
	}

	record("SealedStore.InstallAnchorKey", ss.InstallAnchorKey(ak))
	record("Store.Append", ss.Store.Append(ctx, p43Envelope(t, 901)))
	_, qerr := ss.Query(ctx, Query{Limit: 50})
	record("Store.Query", qerr)
	_, rerr := ss.Retrieve(ctx, RetrieveQuery{TopK: 10})
	record("Store.Retrieve", rerr)
	// AllPrimaryTexts (A2-fix-3b STEP 2): a corpus_chunk/corpus_parent scan added for the question-entity
	// guard's corpus-scale lowercase census, routed through the SAME withheldEngineWords seam Retrieve is.
	_, aerr := ss.AllPrimaryTexts(ctx)
	record("Store.AllPrimaryTexts", aerr)
	// DistinctDocIDs (A3): a corpus_chunk scan added for the cross-store routing gate's fixed identity
	// set, routed through the SAME withheldEngineWords seam Retrieve/AllPrimaryTexts are.
	_, iderr := ss.DistinctDocIDs(ctx)
	record("Store.DistinctDocIDs", iderr)
	// RetrieveDoc/DocumentSummaries (24LIB-P1, gates/library-scoped-reads): two more corpus_chunk scans,
	// routed through the SAME withheldEngineWords seam Retrieve/AllPrimaryTexts/DistinctDocIDs are.
	_, rderr := ss.RetrieveDoc(ctx, DocQuery{DocID: "any-doc", Limit: 10})
	record("Store.RetrieveDoc", rderr)
	_, dserr := ss.DocumentSummaries(ctx)
	record("Store.DocumentSummaries", dserr)
	// ChunksByID (24THREAD-P1): a targeted corpus_chunk lookup added for threadChunks's uncapped
	// citation re-fetch, routed through the SAME withheldEngineWords seam Retrieve/DistinctDocIDs/
	// RetrieveDoc/DocumentSummaries are. The id need not resolve to a row — this exercises the SQL path
	// over the damaged mission, same as every sibling call above.
	_, cberr := ss.ChunksByID(ctx, []string{"p48-probe-any-id"})
	record("Store.ChunksByID", cberr)
	// corpus_embedding does not exist in this fixture (Ingestion-owned, never written by the Go writers
	// this probe's mission goes through) — isNoSuchTable degrades this to (nil, nil), so `record` sees a
	// no-op here, same posture as the sibling arm above on a fixture that hasn't damaged it.
	_, dnerr := ss.RetrieveDense(ctx, []float32{0.1, 0.2, 0.3}, 10)
	record("Store.RetrieveDense", dnerr)
	record("Store.VerifyRecord", ss.VerifyRecord(ctx))

	// cmd/scd/main.go:516 — the operator's corpus reload, on the served store.
	reopened, uerr := ReopenUnsealed(stage, ss.Store)
	record("ReopenUnsealed", uerr)
	if reopened != nil && reopened != ss.Store {
		_ = reopened.Close()
	}

	// THE PROMOTION FRONT DOOR — RULING-H1-SCOPE (a) by name, and 24SPILL-P48's own site.
	_, perr := ss.ReopenCorpus(stage)
	record("SealedStore.ReopenCorpus", perr)

	record("SealedStore.Close", ss.Close())
	return out
}

func TestP48Domain_WhatTheSeamDestroysAtEverySite(t *testing.T) {
	if testing.Short() {
		t.Skip("mounts one RAM scratch per damageable page, twice")
	}

	// ---- THE SITE AXIS, FIRST, because a sweep whose site list is short reports a class it never had. ----
	sites := p48SeamSites(t)
	var unrouted []string
	total := 0
	for fn, at := range sites {
		total += len(at)
		if _, routed := p48SiteRoute[fn]; !routed {
			unrouted = append(unrouted, fn+" ("+p48SiteList(at)+")")
		}
	}
	sort.Strings(unrouted)
	if len(unrouted) > 0 {
		t.Fatalf("P48 PROBE FAILED (the census is a sample in the SITE axis): withheldEngineWords is called "+
			"from %d function(s) at %d site(s); these are driven by no route:\n    %s",
			len(sites), total, strings.Join(unrouted, "\n    "))
	}
	var siteList []string
	for fn, at := range sites {
		siteList = append(siteList, "    "+fn+" — "+p48SiteList(at)+"\n        route: "+p48SiteRoute[fn])
	}
	sort.Strings(siteList)
	t.Logf("P48 SITE CENSUS: the seam has %d call site(s) in %d function(s), and 24SPILL-P48 names ONE of "+
		"them (sealed_open.go:148):\n%s", total, len(sites), strings.Join(siteList, "\n"))

	// ---- ONE honest mission, built through the product's own writers, then sealed at rest. ----
	id := "p48-destroyed"
	dk := sha256.Sum256([]byte("sc-mission:" + id))
	ak := sha256.Sum256([]byte("sc-anchor:" + id))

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

	// ---- The damage class, read off the honest live scratch (a property of the IMAGE, never of the fix). ----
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
	t.Logf("P48 PROBE: %d damageable leaf page(s) in the honest live scratch (image %d bytes). Each is "+
		"planted, RE-SEALED, and the damaged artefact is then BOOTED — so the boot's own seam is in the "+
		"domain and not only the seams beneath it.", len(pages), len(raw))

	firedOn := map[string]int{}     // exit -> destructions observed
	joinedOn := map[string]int{}    // exit -> destructions that threw away INDEPENDENT facts
	applianceOn := map[string]int{} // exit -> destructions that threw away an appliance fact re-issued nowhere
	withheldOn := map[string]int{}
	var samples []p48Destruction
	seenSample := map[string]bool{}

	for _, d := range pages {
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
					"reason and this probe would be measuring its fixture.", d.page, copied)
			}

			// ---- BOOT 1: honest artefact, plant the act on the live scratch, then RE-SEAL it in. ----
			s1, berr := OpenSealed(path, dk[:], id, 64)
			if berr != nil || s1 == nil {
				t.Fatalf("page %d: the sealed boot over an UNDAMAGED artefact refused (%v) — the fixture, "+
					"not the product", d.page, berr)
			}
			planted := false
			func() {
				defer func() {
					if !planted {
						_ = s1.Zeroize()
					}
				}()
				work := filepath.Join(s1.WorkingDir(), "work.db")
				if _, serr := os.Stat(work); serr != nil {
					work = filepath.Join(s1.WorkingDir(), "work.reopen.db")
				}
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
				planted = true
			}()
			// The re-seal is itself an exit and its refusal is a reading.
			sealErr := s1.Close()
			if sd, ok := p48Destroyed("SealedStore.Close (the re-seal)", d.page, sealErr); ok {
				firedOn[sd.exit]++
				if sd.joined {
					joinedOn[sd.exit]++
				}
				samples = append(samples, sd)
			}
			_ = s1.Zeroize()

			// ---- BOOT 2: the DAMAGED artefact, booted the way cmd/scd boots one. ----
			s2, boot := OpenSealed(path, dk[:], id, 64)
			if bd, ok := p48Destroyed("OpenSealed (the boot)", d.page, boot); ok {
				firedOn[bd.exit]++
				if bd.joined {
					joinedOn[bd.exit]++
				}
				samples = append(samples, bd)
			}
			if s2 == nil {
				return
			}
			defer func() { _ = s2.Zeroize() }()

			for _, got := range p48Drive(t, s2, ak[:], p43SealedStage(t), d.page) {
				samples = append(samples, got)
				firedOn[got.exit]++
				if got.joined {
					joinedOn[got.exit]++
				}
				for _, b := range got.branches {
					switch b.kind {
					case p48Appliance:
						applianceOn[got.exit]++
					case p48Withheld:
						withheldOn[got.exit]++
					}
				}
			}
		}()
	}

	// ⚠️ ANTI-VACUITY, AND IT IS INSIDE THE PROBE RATHER THAN BESIDE IT. A run in which the seam never fired
	// anywhere inspected NO destroyed message at all, and "nothing was destroyed" over zero replacements
	// reports NOTHING about the product (docs/04 #3, and g-img-b's own shape).
	if len(samples) == 0 {
		t.Fatalf("P48 PROBE FIXTURE FAILED (VACUOUS): %d damaged page(s) driven through every exit that "+
			"reaches a seam call site and the seam FIRED NOWHERE. Nothing below is a statement about the "+
			"product.", len(pages))
	}

	// Recount the branch classes over every destruction, including the boot's and the re-seal's.
	for _, s := range samples {
		for _, b := range s.branches {
			switch b.kind {
			case p48Appliance:
				if !seenSample["appl:"+s.exit] {
					seenSample["appl:"+s.exit] = true
				}
			case p48Withheld:
				if !seenSample["with:"+s.exit] {
					seenSample["with:"+s.exit] = true
				}
			}
		}
	}

	exits := make([]string, 0, len(firedOn))
	for e := range firedOn {
		exits = append(exits, e)
	}
	sort.Strings(exits)
	var b strings.Builder
	for _, e := range exits {
		b.WriteString("\n    ")
		b.WriteString(e)
		b.WriteString(": the seam replaced a message on ")
		b.WriteString(itoa(firedOn[e]))
		b.WriteString(" page(s); the replaced message composed INDEPENDENT facts on ")
		b.WriteString(itoa(joinedOn[e]))
		if applianceOn[e] > 0 {
			b.WriteString("; ⭐ destroyed an appliance fact re-issued NOWHERE on ")
			b.WriteString(itoa(applianceOn[e]))
		}
		if withheldOn[e] > 0 {
			b.WriteString("; destroyed an INNER seam's replacement on ")
			b.WriteString(itoa(withheldOn[e]))
		}
	}
	t.Logf("P48 DESTRUCTION MATRIX over %d damageable page(s):%s", len(pages), b.String())

	// One verbatim sample per (exit, composition) so the reviewer reads what was destroyed rather than a
	// count of it. Counts are a summary; the gate will be frozen over the CONTENT.
	printed := map[string]bool{}
	for _, s := range samples {
		key := s.exit + "|" + map[bool]string{true: "join", false: "chain"}[s.joined]
		if printed[key] {
			continue
		}
		printed[key] = true
		var kinds []string
		for _, br := range s.branches {
			text := br.text
			if len(text) > 240 {
				text = text[:240] + "…"
			}
			kinds = append(kinds, "        ["+string(br.kind)+"]\n          "+strings.ReplaceAll(text, "\n", "\n          "))
		}
		t.Logf("DESTROYED at %s (page %d, %s of %d independent fact(s)):\n%s",
			s.exit, s.page, map[bool]string{true: "a JOIN", false: "a %w chain"}[s.joined],
			len(s.branches), strings.Join(kinds, "\n"))
	}

	// ---- THE VERDICT, and it bites in both directions. ----
	//
	// The recorded set is what 24SPILL-P48 says today: ONE site, ReopenCorpus, destroying independent facts.
	// A destruction of independent facts at any OTHER exit means the finding's domain is wider than its row,
	// which the reviewer must know BEFORE the gate is frozen. And if ReopenCorpus stops destroying them, this
	// baseline is stale and the next reader must not believe it.
	recorded := map[string]bool{"SealedStore.ReopenCorpus": true}
	var unexpected, quiet []string
	for e, n := range joinedOn {
		if n > 0 && !recorded[e] {
			unexpected = append(unexpected, e)
		}
	}
	for e := range recorded {
		if joinedOn[e] == 0 {
			quiet = append(quiet, e)
		}
	}
	sort.Strings(unexpected)
	sort.Strings(quiet)
	if len(unexpected) > 0 {
		t.Errorf("24SPILL-P48 DOMAIN: an exit NOT on the finding's recorded site destroyed a message that "+
			"composed INDEPENDENT facts: %v.\nThe row names sealed_open.go:148 alone. Measure the class "+
			"before the gate is frozen over the sample.", unexpected)
	}
	if len(quiet) > 0 {
		t.Logf("24SPILL-P48 DOMAIN: %v destroyed NO independent-fact composition on any damageable page of "+
			"this fixture. The finding's own measurement (prover 114, P114-B) reaches it through the "+
			"UNWINDING exit, which needs an injected panic and is out of this fixture's act. Recorded so the "+
			"absence is read as the fixture's reach and not as the product being clean.", quiet)
	}
}
