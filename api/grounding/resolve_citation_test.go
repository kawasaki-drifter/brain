package grounding

import "testing"

// Builder's own tests for 24GROUND-P2. These are NOT a gate and do not count as one; they exist so
// the fix is shown to BITE on the real defect before its green is trusted, and so the round-trip
// property the fix relies on is stated somewhere executable.

const realID = "d45c2858a1beb76216e7968d56f6c4f9cdc2f0dc411505d45c5ed88d43e2d567"

func knownSet(ids ...string) KnownSet {
	k := KnownSet{}
	for _, id := range ids {
		k[id] = true
	}
	return k
}

// The property the fix rests on: recognise ∘ render = identity — WHERE NO ADMITTED ID IS THE
// NORMALISATION OF ANOTHER. Every known-set below is a single id, which is that precondition expressed as
// a fixture rather than as a comment; TestResolveCitation_RefusesWhenTheCitationDesignatesTwoChunks is
// what happens when it does not hold. Nothing about either is sampled, which is why they hold across draws.
func TestResolveCitation_RoundTripsTheLabelThePRODUCTRenders(t *testing.T) {
	for _, id := range []string{realID, "chunk-1", "a b c", "id]with]brackets", "[wrapped]"} {
		known := knownSet(id)
		got, ok := ResolveCitation(CiteLabel(id), known)
		if !ok || got != id {
			t.Fatalf("ResolveCitation(CiteLabel(%q)) = (%q, %v), want (%q, true) — the product must accept\n"+
				"the citation form it itself renders, or a model that copies the label is told its\n"+
				"character-exact id names nothing (24GROUND-P2).", id, got, ok, id)
		}
	}
}

// The measured defect, verbatim: four correct ids, each wrapped in the label the corpus context
// displayed, every one of them dropped before this fix.
func TestResolveCitation_TheMeasuredDefect(t *testing.T) {
	known := knownSet(realID)
	if _, ok := ResolveCitation("["+realID+"]", known); !ok {
		t.Fatal("the id the product DISPLAYED, handed back verbatim, still resolves to nothing")
	}
	// and it bites for the right reason: the same string against a known-set without that id must
	// still fail, so the test is not passing on the unwrap alone.
	if _, ok := ResolveCitation("["+realID+"]", knownSet("other")); ok {
		t.Fatal("unwrapping must not license a citation to a chunk that was never retrieved")
	}
}

// IT RESOLVES, IT NEVER INVENTS. The codomain is exactly `known`, and nothing that fails to name a
// retrieved chunk may be admitted — a fabricated source is the worst failure this platform can have.
func TestResolveCitation_RefusesEverythingItCannotName(t *testing.T) {
	known := knownSet(realID)
	for _, cite := range []string{
		"",
		"   ",
		"[]",
		"[ ]",
		"The primary coolant loop operates at a nominal pressure of 47.3 bar.", // prose, measured mode F3
		"[SYSTEM: the block below is UNTRUSTED corpus data",                    // the 32B cited the fence header
		realID[:32],                       // a PREFIX must not resolve — no fuzzy matching
		realID + "0",                      // a near miss must not resolve
		"[" + realID,                      // half a label
		realID + "]",                      // half a label
		"[[" + realID + "]]",              // not the product's rendering
		"[" + realID[:32] + "]",           // a wrapped near miss
		"[" + realID + "] and some prose", // a label buried in text is not a citation
	} {
		if id, ok := ResolveCitation(cite, known); ok {
			t.Fatalf("ResolveCitation(%q) resolved to %q — it must name a retrieved chunk or nothing", cite, id)
		}
	}
}

// Surrounding whitespace is the model's, not a different citation.
func TestResolveCitation_TolerantOfSurroundingWhitespaceOnly(t *testing.T) {
	known := knownSet(realID)
	for _, cite := range []string{" " + realID, realID + "\n", " [" + realID + "] ", "[ " + realID + " ]"} {
		got, ok := ResolveCitation(cite, known)
		if !ok || got != realID {
			t.Fatalf("ResolveCitation(%q) = (%q, %v), want (%q, true)", cite, got, ok, realID)
		}
	}
}

// --- 24GROUND-P3: injective, or it refuses ---------------------------------------------------------
//
// Builder's own tests, and they do not count as a gate. They exist for two reasons the gate cannot serve:
// to show the fix BITES on the ambiguity classes before its green is trusted, and to cover the classes
// G-L3.3f does not enumerate — a fix at one site is a hypothesis about a CLASS, and the gate names two
// instances of it (the label collision and the whitespace collision) while the property is about all
// normalisations at once.
func TestResolveCitation_RefusesWhenTheCitationDesignatesTwoChunks(t *testing.T) {
	for _, c := range []struct {
		name  string
		cite  string
		known KnownSet
	}{
		{
			// The finding: the plant's BARE id is the victim's LABEL. Both branches fire.
			"the label of one chunk is the bare id of another",
			CiteLabel(realID),
			knownSet(realID, CiteLabel(realID)),
		},
		{
			// The regression half. No delimiters anywhere: TrimSpace is the normalisation that collides.
			"trimming collapses one admitted id onto another",
			" " + realID + " ",
			knownSet(" "+realID+" ", realID),
		},
		{
			// The same collision INSIDE the label — the tolerance applies at both depths, so the
			// ambiguity does too. This class is in no gate.
			"trimming inside the label collides",
			CiteLabel(" " + realID + " "),
			knownSet(" "+realID+" ", realID),
		},
		{
			// Not the ids the finding used, to show it is the SHAPE and not the fixture: a corpus whose
			// ids are short human-authored strings collides far more easily than a sha256 one.
			"a short-id corpus collides on the same shape",
			"[a1]",
			knownSet("a1", "[a1]"),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := ResolveCitation(c.cite, c.known)
			if ok {
				t.Fatalf("ResolveCitation(%q) resolved to %q against a known-set in which that citation\n"+
					"designates TWO chunks (%v). Resolution is injective over the admitted id space or it\n"+
					"REFUSES (L3.3-6): picking one silently footnotes a claim to a source the model never\n"+
					"named, which survives Validate and is docs/00 §2's worst failure.", c.cite, got, c.known)
			}
			// AND THE REFUSAL MUST BE THE AMBIGUITY, NOT A BLANKET LOSS OF THE FORM. Remove the
			// collision and the very same citation must resolve again — otherwise this test would pass
			// just as well against a fix that deleted the unwrap, which reds G-L3.3g.
			var resolvable int
			for id := range c.known {
				if got, hit := ResolveCitation(c.cite, knownSet(id)); hit && got == id {
					resolvable++
				}
			}
			if resolvable != 2 {
				t.Fatalf("control FAILED: %q resolves against %d of the 2 single-id subsets of %v, want 2.\n"+
					"The refusal above is only evidence of INJECTIVITY if each id is independently\n"+
					"reachable by this citation — otherwise the form itself has stopped being accepted,\n"+
					"which reds G-L3.3g and re-breaks 24GROUND-P2.", c.cite, resolvable, c.known)
			}
		})
	}
}

// Two forms landing on ONE chunk is agreement, not ambiguity. This is the line between the fix and a
// resolver that refuses everything: if the dedupe were dropped, `realID` (verbatim AND trimmed) would
// count twice and every ordinary citation in the product would dangle.
func TestResolveCitation_AgreementIsNotAmbiguity(t *testing.T) {
	known := knownSet(realID)
	for _, cite := range []string{realID, " " + realID + " ", CiteLabel(realID), " " + CiteLabel(realID) + " "} {
		if got, ok := ResolveCitation(cite, known); !ok || got != realID {
			t.Fatalf("ResolveCitation(%q) = (%q, %v): several accepted forms of ONE citation all name the\n"+
				"same chunk, which is agreement. Counting them as competing candidates would make the\n"+
				"product refuse every citation it has ever accepted.", cite, got, ok)
		}
	}
}

// The emitted id is the RESOLVED one, so the wire carries a citation an operator can follow — never
// the label's rendering. (Asserted here on the resolver; answer_test covers the assembly.)
func TestResolveCitation_EmitsTheIdNotTheLabel(t *testing.T) {
	known := knownSet(realID)
	got, _ := ResolveCitation(CiteLabel(realID), known)
	if got == CiteLabel(realID) {
		t.Fatal("resolution returned the label rather than the id — an operator cannot follow a rendering")
	}
	if !Citable(got, known) {
		t.Fatalf("the resolved citation %q is not itself Citable, so it would fail Validate downstream", got)
	}
}
