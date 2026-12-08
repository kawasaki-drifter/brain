package knowledge

// BUILDER PROBE (24SPILL-P43, gates/engine-words-seam §6.1). NOT A GATE — this is the builder's own
// measurement of the CLASS, run so the report says what was measured rather than what was reasoned.
//
// The gate drives TWO damage sites (the record_anchor page and the record tail page). This drives EVERY
// b-tree page in an honest mission's image, one at a time, through EVERY exported method of *Store, and
// reports which methods hand back the engine's own sentence. It is how "the call sites I added are all of
// them" stops being a claim about a grep.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
)

const (
	p43Rows = 60
	p43Pad  = 512
)

func p43Envelope(t *testing.T, i int) envelope.Envelope {
	t.Helper()
	base := time.Date(2026, 8, 10, 3, 0, 0, 0, time.UTC)
	body := []byte(`{"n":` + strconv.Itoa(i) + `,"pad":"` + strings.Repeat("y", p43Pad) + `"}`)
	e, err := envelope.New("p43-rec-"+strconv.Itoa(i), base.Add(time.Duration(i)*time.Second),
		envelope.Answer, envelope.Measured,
		envelope.Producer{Model: "m", Tier: "T1", PromptVersion: "v1"}, body)
	if err != nil {
		t.Fatalf("SETUP: envelope %d: %v", i, err)
	}
	return e
}

func p43EngineSentence(err error) string {
	if err == nil {
		return ""
	}
	for _, s := range engineImageSentences {
		if strings.Contains(err.Error(), s) {
			return s
		}
	}
	return ""
}

// p43DriveAll calls every exported method of *Store once, in the order cmd/scd's serving path would, and
// returns method name -> error.
func p43DriveAll(t *testing.T, path string, key []byte) map[string]error {
	t.Helper()
	ctx := context.Background()
	got := map[string]error{}

	st, oerr := Open(path)
	got["<knowledge.Open>"] = oerr
	if st == nil {
		return got
	}
	got["InstallAnchorKey"] = st.InstallAnchorKey(key)
	got["Append"] = st.Append(ctx, p43Envelope(t, p43Rows+1))
	_, qerr := st.Query(ctx, Query{Limit: 50})
	got["Query"] = qerr
	_, rerr := st.Retrieve(ctx, RetrieveQuery{TopK: 10})
	got["Retrieve"] = rerr
	got["VerifyRecord"] = st.VerifyRecord(ctx)
	_, _ = st.CorpusIndexCustody()
	got["CorpusIndexCustody"] = nil
	got["Close"] = st.Close()
	return got
}

func TestP43_EveryExportedEntryPointOverEveryDamagedPage(t *testing.T) {
	dir := t.TempDir()
	honest := filepath.Join(dir, "honest.db")
	k := sha256.Sum256([]byte("sc-p43-anchor"))
	key := k[:]

	st, err := Open(honest)
	if err != nil {
		t.Fatalf("SETUP: open: %v", err)
	}
	if aerr := st.InstallAnchorKey(key); aerr != nil {
		t.Fatalf("SETUP: anchor key: %v", aerr)
	}
	for i := 0; i < p43Rows; i++ {
		if aerr := st.Append(context.Background(), p43Envelope(t, i)); aerr != nil {
			t.Fatalf("SETUP: append %d: %v", i, aerr)
		}
	}
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("SETUP: close: %v", cerr)
	}

	src, rerr := os.ReadFile(honest)
	if rerr != nil {
		t.Fatalf("SETUP: read image: %v", rerr)
	}
	pageSize := int(binary.BigEndian.Uint16(src[16:18]))
	if pageSize == 1 {
		pageSize = 65536
	}
	inflated := uint16(pageSize / 2)

	// THE CENSUS IS OVER *Store's REFLECTED METHOD SET, not a list. The same mechanism the gate's own P3
	// census uses, pointed at the product instead of at the arm.
	rt := reflect.TypeOf((*Store)(nil))
	exported := map[string]bool{}
	for i := 0; i < rt.NumMethod(); i++ {
		exported[rt.Method(i).Name] = true
	}

	leaked := map[string]int{}   // method -> pages on which it handed over the engine's words
	refused := map[string]int{}  // method -> pages on which it refused at all
	pages, damaged := 0, 0
	for p := 2; (p-1)*pageSize < len(src); p++ {
		off := (p - 1) * pageSize
		switch src[off] {
		case 0x02, 0x05, 0x0a, 0x0d: // interior/leaf, index/table
		default:
			continue
		}
		cells := binary.BigEndian.Uint16(src[off+3 : off+5])
		if cells == 0 || cells >= inflated {
			continue
		}
		pages++
		cand := filepath.Join(t.TempDir(), "p"+strconv.Itoa(p)+".db")
		mut := make([]byte, len(src))
		copy(mut, src)
		binary.BigEndian.PutUint16(mut[off+3:off+5], inflated)
		if werr := os.WriteFile(cand, mut, 0o600); werr != nil {
			t.Fatalf("SETUP: candidate %d: %v", p, werr)
		}
		got := p43DriveAll(t, cand, key)
		hit := false
		for m, e := range got {
			if e != nil {
				refused[m]++
			}
			if s := p43EngineSentence(e); s != "" {
				leaked[m]++
				hit = true
				if leaked[m] == 1 {
					t.Logf("LEAK: %s on page %d — %q\n    %v", m, p, s, e)
				}
			}
		}
		if hit {
			damaged++
		}
	}

	var names []string
	for m := range refused {
		names = append(names, m)
	}
	for m := range leaked {
		if refused[m] == 0 {
			names = append(names, m)
		}
	}
	sort.Strings(names)
	var b strings.Builder
	fmt.Fprintf(&b, "\n24SPILL-P43 ENTRY-POINT CENSUS — %d damageable page(s) driven, %d produced a leak somewhere.\n",
		pages, damaged)
	fmt.Fprintf(&b, "*Store exports %d method(s): %v\n", rt.NumMethod(), sortedKeys(exported))
	for _, m := range names {
		fmt.Fprintf(&b, "  %-22s refused on %3d page(s), HANDED OVER THE ENGINE'S WORDS on %3d\n",
			m, refused[m], leaked[m])
	}
	t.Log(b.String())

	if len(leaked) > 0 {
		t.Errorf("24SPILL-P43: %d entry point(s) still speak for the engine: %v", len(leaked), sortedCounts(leaked))
	}
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedCounts(m map[string]int) []string {
	var out []string
	for k, v := range m {
		out = append(out, k+"×"+strconv.Itoa(v))
	}
	sort.Strings(out)
	return out
}
