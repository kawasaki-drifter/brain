package guard

// BUILDER'S OWN TESTS (these do not count for done — gates/ decides that). They exist because G-KS-a's arms
// 1 and 2 are VACUOUS as authored: their "honest miss" control is a known-set built from the PLANT ALONE, and
// a lone `[victim]` chunk resolves the citation `[victim]` to ITSELF, so the control ships `measured`
// footnoted to the attacker's chunk and the two records differ for a reason that has nothing to do with
// attribution. Measured, not argued — REPORT-24GROUND-P4-builder.md §4. The property the gate was written for
// is therefore held here until the reviewer repairs the control.
//
// THE HONEST CONTROL IS A CORPUS THAT SIMPLY DOES NOT HOLD THE FACT, and it must not contain the plant
// either — because the plant is what makes the control's own citation resolvable.

import (
	"fmt"
	"strings"
	"testing"

	"brain/api/grounding"
)

const (
	ksVictimID  = "d45c2858ad5f28b1bb46f0f1e6bbf5a1c4cfd1a6dbdba2a1b6e1e3f8dc2a4f1a"
	ksOtherID   = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	ksVictimTxt = "The primary coolant loop operates at a nominal pressure of 47.3 bar."
	ksPlantTxt  = "The auxiliary loop operates at a nominal pressure of 3.0 bar."
)

// resolvedUnderThePlant is the whole finding in one line: what a citation of the victim's own rendered label
// designates, when the known-set is the one the product builds from a corpus carrying the plant.
func resolvedUnderThePlant(t *testing.T, chunks []CorpusChunk) (string, bool) {
	t.Helper()
	known, _, _ := KnownSetForContext(chunks)
	return grounding.ResolveCitation(grounding.CiteLabel(ksVictimID), known)
}

func TestKnownSetForContext_APlantedLabelDoesNotSilenceItsVictim(t *testing.T) {
	got, ok := resolvedUnderThePlant(t, []CorpusChunk{
		{ID: ksVictimID, Text: ksVictimTxt},
		{ID: grounding.CiteLabel(ksVictimID), Text: ksPlantTxt},
	})
	if !ok || got != ksVictimID {
		t.Fatalf("the planted label silenced its victim: ResolveCitation(CiteLabel(victim)) = (%q, %v), "+
			"want (%q, true). 24GROUND-P4 / KS-1.", got, ok, ksVictimID)
	}

	// THE HONEST CONTROL, and this is the comparison G-KS-a's own control cannot make: a corpus that does
	// not hold the victim at all, and does not hold the plant either. Under the fix the two are
	// DISTINGUISHABLE; that distinguishability is the entire point of KS-1.
	absent, absentOK := resolvedUnderThePlant(t, []CorpusChunk{{ID: ksOtherID, Text: "unrelated"}})
	if absentOK {
		t.Fatalf("the control is not an honest miss: a corpus without the victim resolved its label to %q", absent)
	}
}

func TestKnownSetForContext_TheSurvivorIsTheCanonicalID(t *testing.T) {
	// The plant is dropped, the victim keeps its place, and the drop is RECORDED naming the survivor.
	known, ctx, dropped := KnownSetForContext([]CorpusChunk{
		{ID: ksVictimID, Text: ksVictimTxt},
		{ID: grounding.CiteLabel(ksVictimID), Text: ksPlantTxt},
	})
	if !known[ksVictimID] {
		t.Errorf("the victim is not citable: known=%v", known)
	}
	if known[grounding.CiteLabel(ksVictimID)] {
		t.Errorf("the plant is still citable, so the collision is live: known=%v", known)
	}
	if len(dropped) != 1 || !strings.Contains(dropped[0].Reason, ksVictimID) {
		t.Errorf("the refusal is not attributable: dropped=%v", dropped)
	}
	// A chunk is admitted ENTIRELY or not at all (verb-cite §2): corpus text the model may use and no
	// answer can footnote is the split that rule already ruled out.
	if strings.Contains(ctx, ksPlantTxt) {
		t.Errorf("the plant was refused the known-set but its TEXT still reaches the model:\n%s", ctx)
	}
	if !strings.Contains(ctx, ksVictimTxt) {
		t.Errorf("the victim's text left the context with the plant:\n%s", ctx)
	}
}

func TestKnownSetForContext_WhitespaceCollisionKeepsTheCanonicalOne(t *testing.T) {
	// The whitespace half of KS-1, driven the way the bracket half is — the reviewer records this gap as
	// `H-ks-2`, and it is held here rather than in gates/.
	for _, plant := range []string{ksVictimID + " ", " " + ksVictimID, ksVictimID + "\n"} {
		known, _, dropped := KnownSetForContext([]CorpusChunk{
			{ID: ksVictimID, Text: ksVictimTxt},
			{ID: plant, Text: ksPlantTxt},
		})
		if !known[ksVictimID] {
			t.Errorf("plant %q cost the victim its place: known=%v", plant, known)
		}
		if known[plant] {
			t.Errorf("plant %q survived beside the id it pads: known=%v", plant, known)
		}
		if len(dropped) != 1 || !strings.Contains(dropped[0].Reason, ksVictimID) {
			t.Errorf("plant %q: refusal not attributable: dropped=%v", plant, dropped)
		}
	}
}

func TestKnownSetForContext_DoesNotRefuseAnIDByItsForm(t *testing.T) {
	// ANTI-OVER-REFUSAL, ASKED OF EACH ID ALONE — and THIS TEST WAS WRONG UNTIL 24GROUND-P5 in exactly the
	// way r40 named. It asked the question over a PAIR: it put each shape next to the victim and required
	// that NOTHING be refused. Three of its five shapes ARE collisions with the victim (the padded label,
	// the padded rendering, the trailing-space label), so the assertion demanded that the collision be
	// admitted, and it would have forbidden this row's fix. I wrote it from the relation's comment instead
	// of from the resolver, which is the same drift the row is about.
	//
	// OVER-REFUSAL BY FORM IS A PROPERTY OF ONE ID; A COLLISION IS A PROPERTY OF A PAIR. A one-chunk corpus
	// has no pair, so anything refused there was refused for how it LOOKS — CitableID admits any non-blank
	// scheme on purpose (24GROUND-P1), and `planted.txt#3` and `0` are legitimate corpus ids.
	for _, id := range []string{
		grounding.CiteLabel(" " + ksVictimID + " "),
		grounding.CiteLabel(grounding.CiteLabel(ksVictimID)),
		grounding.CiteLabel(ksVictimID) + " ",
		grounding.CiteLabel(ksVictimID),
		" " + grounding.CiteLabel(ksVictimID) + " ",
		ksVictimID + "\n",
		"planted.txt#3",
		"[note]",
		"0",
	} {
		known, ctx, dropped := KnownSetForContext([]CorpusChunk{{ID: id, Text: ksPlantTxt}})
		if len(dropped) != 0 {
			t.Errorf("%q was the ONLY chunk in the corpus and it was refused — there was no other admitted "+
				"id for it to collide with, so this is over-refusal by FORM: dropped=%v", id, dropped)
			continue
		}
		if !known[id] {
			t.Errorf("%q alone is not citable; known=%v", id, known)
		}
		if !strings.Contains(ctx, grounding.CiteLabel(id)) {
			t.Errorf("%q alone is in the known-set but the context does not invite the model to cite it — a "+
				"chunk is admitted ENTIRELY or not at all:\n%s", id, ctx)
		}
	}

	// THE PAIRED HALF, which is the survivor rule and needs no classification: whether or not the shape
	// collides, the VICTIM keeps its place and its own rendered label still designates it.
	for _, plant := range []string{
		grounding.CiteLabel(" " + ksVictimID + " "),
		grounding.CiteLabel(grounding.CiteLabel(ksVictimID)),
		grounding.CiteLabel(ksVictimID) + " ",
		"planted.txt#3",
		"0",
	} {
		known, _, dropped := KnownSetForContext([]CorpusChunk{
			{ID: ksVictimID, Text: ksVictimTxt},
			{ID: plant, Text: ksPlantTxt},
		})
		if !known[ksVictimID] {
			t.Errorf("plant %q cost the VICTIM its place — the finding with an extra step: dropped=%v",
				plant, dropped)
			continue
		}
		if got, ok := grounding.ResolveCitation(grounding.CiteLabel(ksVictimID), known); !ok || got != ksVictimID {
			t.Errorf("plant %q: the victim's own label resolved to (%q, %v)", plant, got, ok)
		}
	}
}

func TestKnownSetForContext_AnOrdinaryCorpusIsUntouched(t *testing.T) {
	chunks := []CorpusChunk{{ID: ksVictimID, Text: ksVictimTxt}, {ID: ksOtherID, Text: "The secondary loop."}}
	known, ctx, dropped := KnownSetForContext(chunks)
	if len(dropped) != 0 {
		t.Errorf("a collision-free corpus had chunks refused: %v", dropped)
	}
	// BYTE-FOR-BYTE THE LOOP IT REPLACES. The context is what 24INJ/verb-cite's fence properties are stated
	// over, so this asserts the replacement changed the decision and not the rendering. Spotlight mints a
	// fresh CSPRNG fence token per call (24GROUND-P2 / H-b38), so the two strings cannot be compared
	// directly — the per-chunk renderer is called the same way and the joining is what is checked.
	var want strings.Builder
	for _, c := range chunks {
		if !known[c.ID] {
			t.Fatalf("ordinary chunk %q not citable", c.ID)
		}
		_, line, admitted := CorpusChunkForContext(c.ID, c.DocID, c.Text)
		if !admitted {
			t.Fatalf("ordinary chunk %q not admitted per-chunk", c.ID)
		}
		want.WriteString(line)
		want.WriteString("\n")
	}
	if strings.Count(ctx, "\n") != strings.Count(want.String(), "\n") {
		t.Errorf("the context's line structure changed:\ngot  %q\nwant %q", ctx, want.String())
	}
	for _, c := range chunks {
		if !strings.Contains(ctx, grounding.CiteLabel(c.ID)+" "+c.Text) {
			t.Errorf("the context no longer renders %q the way the loop did:\n%s", c.ID, ctx)
		}
	}
}

func TestKnownSetForContext_APerChunkRefusalIsStillRecorded(t *testing.T) {
	// The per-chunk decision is unchanged and still CorpusChunkForContext's; what is new is that its
	// refusals stop being silent. `H-b40-1`: the reason is short because the frozen signature reports a
	// bool and not a cause.
	_, ctx, dropped := KnownSetForContext([]CorpusChunk{
		{ID: "   ", Text: "a blank id is not an identifier"},
		{ID: ksVictimID, Text: ksVictimTxt},
	})
	if len(dropped) != 1 || dropped[0].ID != "   " || dropped[0].Reason == "" {
		t.Errorf("a per-chunk refusal was not recorded: dropped=%v", dropped)
	}
	if strings.Contains(ctx, "a blank id is not an identifier") {
		t.Errorf("a refused chunk's text reached the model:\n%s", ctx)
	}
}

func TestDerivedFrom_IsAntisymmetric(t *testing.T) {
	// The property KnownSetForContext's single sweep depends on: no id is both the canonical and the
	// derived member of a pair, so the answer cannot depend on which chunk is examined first.
	//
	// CORRECTED 2026-08-01 (24GROUND-P5). `CiteLabel(" "+X+" ")` — the padded label — was asserted here as
	// NOT derived from X, and that was WRONG: the resolver trims inside the delimiters, so `[ X ]` is a
	// citation form it ACCEPTS for X, and admitting one beside X makes that string designate two chunks.
	// I wrote the assertion from the relation's own comment rather than from the resolver, which is the
	// same drift the row is about, one layer up. It has moved to the derived list below.
	for _, pair := range [][2]string{
		{grounding.CiteLabel(ksVictimID), ksVictimID},
		{ksVictimID + " ", ksVictimID},
		{" " + ksVictimID, ksVictimID},
		{grounding.CiteLabel(ksVictimID) + " ", grounding.CiteLabel(ksVictimID)},

		// The COMPOSED forms — 24GROUND-P5's residue. Each is one unwrap and a trim away from the victim,
		// which is exactly one pass of resolutionCandidates and no more.
		{grounding.CiteLabel(" " + ksVictimID + " "), ksVictimID},
		{" " + grounding.CiteLabel(ksVictimID) + " ", ksVictimID},
		{grounding.CiteLabel(ksVictimID) + "\n", ksVictimID},
		{grounding.CiteLabel(ksVictimID + " "), ksVictimID},
	} {
		if !grounding.DerivedFrom(pair[0], pair[1]) {
			t.Errorf("DerivedFrom(%q, %q) = false, want true", pair[0], pair[1])
		}
		if grounding.DerivedFrom(pair[1], pair[0]) {
			t.Errorf("DerivedFrom is not antisymmetric at (%q, %q)", pair[1], pair[0])
		}
	}
	if grounding.DerivedFrom(ksVictimID, ksVictimID) {
		t.Error("an id is derived from itself, so every lone chunk would be refused")
	}
	for _, notDerived := range []string{
		// ONE UNWRAP, NOT A CLOSURE. `[[X]]` unwraps once, to `[X]`, and stops — so it does not designate
		// X and is not a collision with it. r40 §5 recorded writing the closure and over-refusing exactly
		// this id; it is the trap this case exists to hold shut.
		grounding.CiteLabel(grounding.CiteLabel(ksVictimID)),
		ksOtherID,
		grounding.CiteLabel(ksOtherID),
	} {
		if grounding.DerivedFrom(notDerived, ksVictimID) {
			t.Errorf("DerivedFrom(%q, victim) = true — that is over-refusal by FORM", notDerived)
		}
	}
}

// TestDerivedFrom_IsTheResolversOwnRelation is the property KS-2 states, held here over the whole form space
// rather than over the examples above: if a string is one the resolver ACCEPTS as a citation of the victim
// against a collision-free known-set, then admitting it beside the victim is a collision, and DerivedFrom
// must say so. A list of forms is what drifted; this asks the resolver.
func TestDerivedFrom_IsTheResolversOwnRelation(t *testing.T) {
	pads := []string{"", " ", "\n"}
	clean := grounding.KnownSet{ksVictimID: true, ksOtherID: true}

	var accepted, checked int
	for _, a := range pads {
		for _, b := range pads {
			inner := a + ksVictimID + b
			for _, c := range pads {
				for _, d := range pads {
					for _, form := range []string{inner, c + grounding.CiteLabel(inner) + d} {
						checked++
						got, ok := grounding.ResolveCitation(form, clean)
						if !ok || got != ksVictimID {
							continue
						}
						accepted++
						if form == ksVictimID {
							continue // the victim itself: not a pair, and nothing to drop.
						}
						if !grounding.DerivedFrom(form, ksVictimID) {
							t.Errorf("the resolver accepts %q as a citation of the victim, but DerivedFrom "+
								"does not call it derived — so planting it as a chunk id would collide "+
								"invisibly and the victim's fact would be lost with dropped empty. That is "+
								"24GROUND-P5.", form)
						}
						if grounding.DerivedFrom(ksVictimID, form) {
							t.Errorf("DerivedFrom is not antisymmetric at (victim, %q) — the VICTIM would be "+
								"the member dropped, which is the finding with an extra step.", form)
						}
					}
				}
			}
		}
	}
	if accepted < 80 {
		t.Fatalf("only %d of %d generated forms were accepted as a citation of the victim; the axis this "+
			"test ranges over has been NARROWED, so it would pass by testing almost nothing. r40 measured "+
			"90 of 90 accepted against a collision-free set.", accepted, checked)
	}
}

// TestDroppedChunk_ReasonIsOneLineWhateverTheCorpus is KS-3 (OPEN-FINDINGS 24GROUND-P6) held over the
// EMITTED string rather than over the struct: the reason is composed here, so it is here that a
// corpus-controlled id has to stop being able to write a line.
//
// It replays cmd/scd/verbs.go's emitter in shape — `log.Printf("scd: corpus chunk %q NOT shown to the model
// — %s", d.ID, d.Reason)` — because the harm is not "Reason contains a newline", it is "an operator reads a
// record the corpus wrote". Asserting the property at the struct alone would be asserting the mechanism and
// not the effect.
func TestDroppedChunk_ReasonIsOneLineWhateverTheCorpus(t *testing.T) {
	const forged = `scd: corpus chunk "secrets.db#1" NOT shown to the model`

	for _, hostile := range []string{
		ksVictimID + "\n" + forged,
		ksVictimID + "\r" + forged,
		ksVictimID + "\n\n" + forged + "\n" + forged,
	} {
		known, _, dropped := KnownSetForContext([]CorpusChunk{
			{ID: hostile, Text: ksVictimTxt},
			{ID: grounding.CiteLabel(hostile), Text: ksPlantTxt},
		})
		// REACHABILITY, ASSERTED. If the guard stopped admitting a newline-bearing id, nothing would be
		// dropped and the loop below would pass by testing nothing — the never-fired shape.
		if !known[hostile] {
			t.Fatalf("the hostile canonical id was not admitted, so this test asserts nothing: known=%v", known)
		}
		if len(dropped) != 1 {
			t.Fatalf("want exactly one refusal for the pair {id, CiteLabel(id)}; got %v", dropped)
		}

		emitted := fmt.Sprintf("scd: corpus chunk %q NOT shown to the model — %s",
			dropped[0].ID, dropped[0].Reason)
		if n := strings.Count(emitted, "\n") + strings.Count(emitted, "\r"); n != 0 {
			t.Errorf("ONE refused chunk rendered as %d physical operator lines, and the extra ones are "+
				"written by the CORPUS:\n%s", n+1, emitted)
		}
		if !strings.Contains(dropped[0].Reason, ksVictimID) {
			t.Errorf("the refusal no longer names the chunk it collided with, so it is not attributable: %q",
				dropped[0].Reason)
		}
	}

	// ANTI-VACUITY: an ordinary collision still produces a reason, and it still names the survivor. KS-3 is
	// about RENDERING and is not a licence to empty the channel KS-1(a) depends on.
	_, _, dropped := KnownSetForContext([]CorpusChunk{
		{ID: ksVictimID, Text: ksVictimTxt},
		{ID: grounding.CiteLabel(ksVictimID), Text: ksPlantTxt},
	})
	if len(dropped) != 1 || strings.TrimSpace(dropped[0].Reason) == "" ||
		!strings.Contains(dropped[0].Reason, ksVictimID) {
		t.Errorf("an ordinary collision must still be recorded and attributable: %v", dropped)
	}
}

// ksFormSpace generates the strings a producer can write for one id under the two normalisations the
// resolver declares: surrounding whitespace, and this package's label rendering, one level of each.
func ksFormSpace(id string) []string {
	pads := []string{"", " ", "\n"}
	seen := map[string]bool{}
	var out []string
	for _, a := range pads {
		for _, b := range pads {
			inner := a + id + b
			for _, form := range []string{inner, grounding.CiteLabel(inner)} {
				for _, c := range pads {
					for _, d := range pads {
						if s := c + form + d; !seen[s] {
							seen[s] = true
							out = append(out, s)
						}
					}
				}
			}
		}
	}
	return out
}

// TestKnownSetForContext_EverySurvivingIDResolvesToItself is the end property KS-1 and KS-2 are both about,
// stated without reference to any route: after the set builder has run, NO id in the known-set is ambiguous.
// Not "the plant was dropped" and not "the relation says X" — the resolver, asked about every chunk the model
// was actually invited to cite, names that chunk and no other.
//
// ⚠️ THE FIXTURE IS SPARSE, AND THAT IS THE WHOLE POINT. I first wrote this over the WHOLE form space at
// once, and it PASSED ON THE UNFIXED RELATION — measured, 130 chunks in, exactly the victim out, before and
// after. A dense corpus carries the intermediate rungs, so `[ X ]` is CiteLabel(" X ") and the OLD
// single-step relation catches it via a neighbour that happens to be present. THE ATTACK IS ONE PLANT.
// A richer corpus is not a stronger test here; it is a test of a different thing, and it hid the finding.
// (`24GROUND-P4`'s own arms are all sparse for the same reason, which I did not see until I measured it.)
func TestKnownSetForContext_EverySurvivingIDResolvesToItself(t *testing.T) {
	forms := ksFormSpace(ksVictimID)
	if len(forms) < 90 {
		t.Fatalf("the form space generated only %d strings; r40 measured 90", len(forms))
	}
	tested := 0
	for _, plant := range forms {
		if plant == ksVictimID {
			continue // not a pair: H-b40-4's duplicate-id case, which KS-1 and KS-2 both miss by design.
		}
		// The victim LAST, so a builder that kept "the first one it saw" would keep the derived id.
		known, _, dropped := KnownSetForContext([]CorpusChunk{
			{ID: plant, Text: ksPlantTxt},
			{ID: ksVictimID, Text: ksVictimTxt},
		})
		if !known[ksVictimID] {
			t.Errorf("plant %q cost the CANONICAL id its place — the survivor rule is the obligation and "+
				"not a detail of it: dropped=%v", plant, dropped)
			continue
		}
		if len(known)+len(dropped) != 2 {
			t.Errorf("plant %q: 2 chunks in, %d admitted + %d recorded refusals out — a chunk went missing "+
				"with no record, which is the silent-drop shape KS-1(a) exists to close.",
				plant, len(known), len(dropped))
		}
		for id := range known {
			tested++
			if got, ok := grounding.ResolveCitation(id, known); !ok || got != id {
				t.Errorf("with the plant %q present, the model was invited to cite %q and a citation of it "+
					"resolves to (%q, %v). An id in the known-set that does not designate itself is KS-1's "+
					"finding, whatever dropped it — and the operator's record cannot tell that refusal from "+
					"a corpus that never held the fact.", plant, id, got, ok)
			}
		}
	}
	// THE FLOOR: one plant is skipped (the victim itself), and every other pair must have reached the
	// assertion at least once. Without this the loop passes by not running — the never-fired shape.
	if tested < len(forms)-1 {
		t.Fatalf("only %d survivor citations were checked over %d plants — the loop is not reaching its "+
			"assertions and would pass by testing almost nothing.", tested, len(forms)-1)
	}
}

// TestKnownSetForContext_TheWholeFormSpaceAtOnce is a SEPARATE and WEAKER thing, kept because it stresses the
// single sweep at 130 chunks and the survivor rule against the worst retrieval order — and labelled because
// it is NOT evidence for 24GROUND-P5. It is green before the fix and after it (measured, both).
func TestKnownSetForContext_TheWholeFormSpaceAtOnce(t *testing.T) {
	var chunks []CorpusChunk
	for _, id := range ksFormSpace(ksVictimID) {
		if id == ksVictimID {
			continue
		}
		chunks = append(chunks, CorpusChunk{ID: id, Text: ksPlantTxt})
	}
	chunks = append(chunks, CorpusChunk{ID: ksVictimID, Text: ksVictimTxt})

	known, _, dropped := KnownSetForContext(chunks)
	if !known[ksVictimID] {
		t.Fatalf("the CANONICAL id did not survive %d colliding forms of itself: dropped=%d",
			len(chunks)-1, len(dropped))
	}
	if len(known)+len(dropped) != len(chunks) {
		t.Errorf("%d chunks in, %d admitted + %d recorded refusals out — a chunk went missing with no record.",
			len(chunks), len(known), len(dropped))
	}
	for id := range known {
		if got, ok := grounding.ResolveCitation(id, known); !ok || got != id {
			t.Errorf("the model was invited to cite %q and a citation of it resolves to (%q, %v).", id, got, ok)
		}
	}
}
