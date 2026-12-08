package guard

// MY OWN TEST — it does not count. It is the evidence that KS-4 holds beyond the row's single fixture, over
// the same shape of space prover pass 72 censused when it found the defect (nested labels and padding, every
// triple driven through the real assembly). One fixture greening is how `H-b40-7` and `H-b41-1` both got
// missed; a fix at one site is a hypothesis about a CLASS, so the class gets measured.

import (
	"strconv"
	"strings"
	"testing"

	"brain/api/grounding"
)

// censusIDs builds the id space by closing {X, Y} under the three operations the resolver's own forms
// invert — wrap in the product's label, pad left, pad right — to depth 3, which is one deeper than the
// longest chain any single record has to walk. Built from CiteLabel rather than from literal brackets, so a
// delimiter change carries the space with it rather than rotting it.
func censusIDs() []string {
	const y = "9f3c1b77e2a04d5688cf10b3ad72e9c41f6b0d8e5a3c2719b4e6f8d0a1c3e5f7"
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	level := []string{bVictim, y}
	for _, s := range level {
		add(s)
	}
	for depth := 0; depth < 3; depth++ {
		var next []string
		for _, s := range level {
			for _, f := range []string{grounding.CiteLabel(s), " " + s, s + " "} {
				if !seen[f] {
					next = append(next, f)
				}
				add(f)
			}
		}
		level = next
	}
	return out
}

// censusNames reports whether a record NAMES an id, and it reads the product's OWN escaping rather than the
// raw id. That is the whole difference between this helper and `G-KS-d`'s `ksdNames`, and the difference is
// forced — MEASURED HERE, not reasoned (H-b43-6).
//
// Over the padded corpus {" Y", "  Y", "[  Y]"} the record for `[  Y]` correctly names `"  Y"`, which is the
// unique chunk `ResolveCitation("[  Y]", known)` reaches. A raw substring test reads that record as ALSO
// naming `" Y"` — admitted, in `known`, and NOT the resolver's target — so KS-5(a) fires on a product that
// is right. `H-r42-1` says a proxy's error direction belongs to the quantifier it is used under; the extra
// clause it needs is that it belongs to the PREDICATE too. Under `G-KS-d` arm 1 the spurious name must
// merely be in `known`, and it is, so the bias is safe. Under KS-5(a) the named id must be THE TARGET, and a
// spurious admitted name that is not the target fails it. Same ∀, same proxy, opposite outcome.
//
// A gate may not do this — the escaping is the builder's choice and `H-r41-2` is why `ksdNames` must not
// freeze one. A census of my own fix may, and must, or it measures its own proxy.
func censusNames(d DroppedChunk, id string) bool {
	return strings.Contains(d.Reason, strconv.Quote(id))
}

// TestKS4AndKS5CensusOverTriples asks BOTH obligations of every triple.
//
//	KS-4  no refusal record's REASON may name a corpus id absent from the known-set the same call returned.
//	      The ID field is excluded deliberately — it is the refused chunk's own id and carries no claim
//	      about a survivor (H-b42-1).
//	KS-5  (a) every admitted id a record names must be the one ResolveCitation reaches from the refused id;
//	      (b) wherever ResolveCitation reaches an admitted chunk, the record must name it.
//
// THE TWO ARE MEASURED IN ONE SWEEP BECAUSE THE SECOND WAS INVISIBLE UNDER THE FIRST. At the parent commit
// this census reported C1 = 0 misattributions over the whole space — KS-4 held everywhere — while prover
// pass 73 counted 329 records whose SENTENCE was false. A census that measures the obligation the last round
// closed will keep saying yes; the point of adding (a) and (b) here is that the NEXT one has to survive both
// at once, over ids nobody chose as a fixture.
func TestKS4AndKS5CensusOverTriples(t *testing.T) {
	ids := censusIDs()
	t.Logf("census space: %d ids", len(ids))

	var triples, dropping, records, misattributions, named int
	var falseClaims, silentClaims, resolvable int
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			for k := j + 1; k < len(ids); k++ {
				chunks := []CorpusChunk{
					{ID: ids[i], Text: bText},
					{ID: ids[j], Text: bPlantTxt},
					{ID: ids[k], Text: bOtherTxt},
				}
				known, _, dropped := KnownSetForContext(chunks)
				triples++
				if len(dropped) == 0 {
					continue
				}
				dropping++
				records += len(dropped)
				for _, d := range dropped {
					target, reaches := grounding.ResolveCitation(d.ID, known)
					namesASurvivor := false
					for _, c := range chunks {
						if c.ID == d.ID || !censusNames(d, c.ID) {
							continue
						}
						if !known[c.ID] {
							misattributions++
							t.Errorf("KS-4 violated: the reason for %q names %q, not in known=%v\n  corpus: %q\n  %s",
								d.ID, c.ID, known, []string{ids[i], ids[j], ids[k]}, d.Reason)
							continue
						}
						namesASurvivor = true
						if !reaches || target != c.ID {
							falseClaims++
							t.Errorf("KS-5(a) violated: the reason for %q names %q and a citation of it "+
								"resolves to (%q, %v)\n  corpus: %q\n  %s",
								d.ID, c.ID, target, reaches, []string{ids[i], ids[j], ids[k]}, d.Reason)
						}
					}
					if namesASurvivor {
						named++
					}
					if reaches {
						resolvable++
						if !censusNames(d, target) {
							silentClaims++
							t.Errorf("KS-5(b) violated: a citation of %q resolves to %q and the record names "+
								"it nowhere\n  corpus: %q\n  %s",
								d.ID, target, []string{ids[i], ids[j], ids[k]}, d.Reason)
						}
					}
				}
			}
		}
	}
	t.Logf("triples=%d dropping=%d records=%d | KS-4 misattributions=%d records-naming-a-survivor=%d | "+
		"KS-5 resolvable-records=%d false-claims=%d silent-claims=%d",
		triples, dropping, records, misattributions, named, resolvable, falseClaims, silentClaims)
	if dropping == 0 {
		t.Fatal("the census dropped nothing anywhere — it is measuring nothing")
	}
	if named == 0 {
		t.Fatal("no record anywhere named a survivor: KS-4 held vacuously, which is the anti-vacuity failure")
	}
	// ANTI-VACUITY FOR KS-5 ITSELF. Direction (a) is satisfied perfectly by a record that names nobody, and
	// direction (b) is satisfied perfectly if no refused id ever resolves. If either count is zero, this
	// census agreed with the fix instead of testing it.
	if resolvable == 0 {
		t.Fatal("no refused id anywhere resolved to a survivor: KS-5 held vacuously in both directions")
	}
}
