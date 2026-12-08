package knowledge

// BUILDER'S CENSUS for 24SPILL-P38 (P-f) / gates/seal-readback §2 P4 — THE OPERATOR IS NEVER HANDED THE
// ENGINE'S OWN SENTENCE, WHICHEVER READER FOUND IT.
//
// ⭐ A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS, AND THIS IS THE TEST OF THE HYPOTHESIS. G-RBK-d
// inspects five messages over one payload. The class is "every operator-facing exit of this package that can
// carry sqlite's own words", and patching the three the arm happens to look at would be the same shape of
// error as the finding itself — a statement whose LOGIC is right and whose DOMAIN is one arm wide.
//
// So this drives the whole exported reader surface of *Store over 24SPILL-P38's own payload and reports,
// per method, whether what comes back speaks for the engine. It is a MEASUREMENT and it is allowed to find
// leaks: what it must not do is stay silent about them. Anything it finds that this fix did not close is a
// named residual in REPORT-seal-readback-builder.md, not a silent one.
//
// ⚠️ IT IS LIBRARY-LEVEL AND IT DOES NOT BOOT A SEALED MISSION. The sealed boot's two seams are driven by
// gates/seal-readback itself (G-RBK-d over the record half; G-RBK-a/2's refusal over the corpus half); what
// no test here reaches is the delivery through cmd/scd, which is H-r72-1's territory and is stated rather
// than claimed covered.

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

// p38SpeaksForTheEngine is the census's own oracle and it is deliberately NOT the product's
// speaksForTheEngine — a census that asked the fix whether the fix worked would agree with itself. The list
// is gates/seal-readback's own engineSentences, copied here because the gate cannot be imported.
var p38EngineSentences = []string{
	"database disk image is malformed",
	"malformed database schema",
	"file is not a database",
	"file is encrypted or is not a database",
}

func p38EngineWordsIn(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, s := range p38EngineSentences {
		if strings.Contains(msg, s) {
			return s
		}
	}
	return ""
}

// p38CorruptMission builds an honest mission and then performs 24SPILL-P38's act on it: two bytes at one
// file offset, on a leaf the mission's own content lives on, SEARCHED FOR rather than guessed.
func p38CorruptMission(t *testing.T, table string) string {
	t.Helper()
	honest := p38BuildMission(t, 400, 200)
	src, err := os.ReadFile(honest) //nolint:gosec // a path this test created
	if err != nil {
		t.Fatalf("SETUP: %v", err)
	}
	pageSize := p38PageSize(src)
	inflated := uint16(pageSize / 2) //nolint:gosec // pageSize is a 16-bit field by sqlite's own format
	dst := filepath.Join(t.TempDir(), "corrupt.db")

	for p := 2; (p-1)*pageSize < len(src); p++ {
		off := (p - 1) * pageSize
		if src[off] != 0x0d {
			continue
		}
		cells := binary.BigEndian.Uint16(src[off+3 : off+5])
		if cells == 0 || cells >= inflated {
			continue
		}
		mutated := make([]byte, len(src))
		copy(mutated, src)
		binary.BigEndian.PutUint16(mutated[off+3:off+5], inflated)
		if werr := os.WriteFile(dst, mutated, 0o600); werr != nil {
			t.Fatalf("SETUP: %v", werr)
		}
		// 24SPILL-P38 (P-e)'s discriminator: it must PARSE and DECLARE and refuse to be READ OUT OF — and
		// the half it refuses on must be THE ONE THIS CENSUS ASKED FOR. The schema half must still be
		// blind, or this is G-IMG-b's payload and the census would be measuring the wrong finding.
		declares, _ := p38CertifyHalves(dst)
		if declares == nil && p38HarmTable(dst, table) != nil {
			t.Logf("SETUP (%s half): 24SPILL-P38's payload is two bytes at page %d (cell count %d -> %d). "+
				"The image parses, declares both appliance tables, and %s cannot be read out of.",
				table, p, cells, inflated, table)
			return dst
		}
	}
	t.Fatalf("SETUP FAILED: no page produced 24SPILL-P38's own state on the %s half, so this census would "+
		"measure NOTHING about it.", table)
	return ""
}

// ⭐ BOTH HALVES ARE DRIVEN, AND THAT IS A CORRECTION MADE BY MEASUREMENT RATHER THAN A STYLE. The first run
// of this census searched for "a page that harms the mission", landed on a corpus_chunk leaf, and reported
// Store.Query answering <nil> — a reader it therefore said nothing about. gates/seal-readback §2 P2 drives
// both halves because they fail differently and no single observable sees both; a census that drove one
// would have the same defect this finding is about, one level up.
func TestP38Census_NoReaderSpeaksForTheEngine(t *testing.T) {
	for _, table := range []string{"record", "corpus_chunk"} {
		t.Run(table, func(t *testing.T) { p38CensusOverHalf(t, table) })
	}
}

func p38CensusOverHalf(t *testing.T, table string) {
	t.Helper()
	path := p38CorruptMission(t, table)

	st, oerr := Open(path)
	if oerr != nil {
		// Not a failure of the census: it is a fact about the payload, and it is reported as one.
		if s := p38EngineWordsIn(oerr); s != "" {
			t.Errorf("knowledge.Open itself speaks for the engine (%q): %v", s, oerr)
		}
		t.Fatalf("this payload cannot be opened at all (%v), so the reader surface below is unreachable "+
			"and this census measured nothing about it.", oerr)
	}
	// No deferred Close: Store.Close is the LAST probe below, because it is the seal's own first step and
	// its sentence is as operator-facing as any read's. A deferred close as well would close twice.

	ctx := context.Background()
	e, eerr := envelope.New("p38-census", time.Unix(0, 1).UTC(), envelope.Answer, envelope.Measured,
		envelope.Producer{Model: "m", Tier: "T1", PromptVersion: "v1"}, []byte(`{"n":1}`))
	if eerr != nil {
		t.Fatalf("SETUP: envelope: %v", eerr)
	}

	type probe struct {
		name string
		run  func() error
	}
	probes := []probe{
		{"Store.Query (the operator's record read)", func() error {
			_, err := st.Query(ctx, Query{Limit: 500})
			return err
		}},
		{"Store.Retrieve (the CITING path, library arm)", func() error {
			_, err := st.Retrieve(ctx, RetrieveQuery{TopK: 500})
			return err
		}},
		{"Store.Retrieve (the CITING path, FTS arm)", func() error {
			_, err := st.Retrieve(ctx, RetrieveQuery{TopK: 500, Text: "valve"})
			return err
		}},
		{"Store.VerifyRecord (the record's own verification)", func() error {
			return st.VerifyRecord(ctx)
		}},
		{"Store.Append (the write path)", func() error { return st.Append(ctx, e) }},
		{"Store.corpusExtent (24SPILL-P28's boot attestation)", func() error {
			_, err := st.corpusExtent(ctx)
			return err
		}},
		{"Store.Close (the seal's own first step)", func() error { return st.Close() }},
	}

	t.Logf("=== §2 P4 CENSUS (%s half) — the exported reader surface of *Store over 24SPILL-P38's payload ===",
		table)
	leaks := 0
	answered := 0
	for _, p := range probes {
		err := p.run()
		switch {
		case err == nil:
			t.Logf("  %-52s answered <nil>", p.name)
		default:
			answered++
			if s := p38EngineWordsIn(err); s != "" {
				leaks++
				t.Errorf("  %-52s ⛔ SPEAKS FOR THE ENGINE (%q)\n      %v", p.name, s, err)
				continue
			}
			t.Logf("  %-52s refused in THIS APPLIANCE'S words: %s", p.name, p38FirstLine(err))
		}
	}
	t.Logf("  %d reader(s) refused; %d handed over the engine's sentence.", answered, leaks)
	if answered == 0 {
		t.Fatalf("CENSUS VACUOUS: not one reader refused over a payload this test PROVED leaves the mission "+
			"unreadable, so nothing was inspected. %s", path)
	}
}

func p38FirstLine(err error) string {
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 150 {
		s = s[:150] + " …"
	}
	return s
}
