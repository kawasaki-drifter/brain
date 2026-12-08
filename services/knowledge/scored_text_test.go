package knowledge

import "testing"

// 24RETR-P8 (hardening arc STEP 4): the regression case, encoded. A chunk with a non-empty ParentText
// must be scored against the PARENT, not the chunk's own Text — the exact field a manual trace pass
// got wrong (querying corpus_chunk.text directly), producing a real, wrong "9 guard-caused false
// refusals" conclusion that stood until an unrelated later case exposed it.
func TestScoredTextOf_NonEmptyParent_PrimaryIsParentNotChunkText(t *testing.T) {
	c := Chunk{
		Text:       "| Go | **1.26.4** |",
		ParentText: "# superConductor — Repository, toolchain, topology\n## 3. Toolchain\n| | |\n| Go | **1.26.4** |",
	}
	primary, fallback := ScoredTextOf(c)
	if primary != c.ParentText {
		t.Fatalf("expected the primary scored text to be ParentText, got %q", primary)
	}
	if fallback != c.Text {
		t.Fatalf("expected the fallback to be the chunk's own Text, got %q", fallback)
	}
	if primary == c.Text {
		t.Fatal("test fixture bug: ParentText and Text must differ for this test to mean anything")
	}
}

// The other real shape: no parent at all (a standalone paragraph is its own parent, ingest.py's own
// rule) — primary and fallback both fall back to the chunk's own Text, and they are equal.
func TestScoredTextOf_EmptyParent_FallsBackToChunkText(t *testing.T) {
	c := Chunk{Text: "A standalone paragraph with no enclosing heading."}
	primary, fallback := ScoredTextOf(c)
	if primary != c.Text || fallback != c.Text {
		t.Fatalf("expected both primary and fallback to equal Text when ParentText is empty, got primary=%q fallback=%q", primary, fallback)
	}
}

// Whitespace-only ParentText must not be treated as present -- matches backingTextOf's own
// strings.TrimSpace precondition (cmd/scd/verbs.go), preserved by this single-sourced definition.
func TestScoredTextOf_WhitespaceOnlyParent_TreatedAsEmpty(t *testing.T) {
	c := Chunk{Text: "Some text.", ParentText: "   \n\t  "}
	primary, _ := ScoredTextOf(c)
	if primary != c.Text {
		t.Fatalf("expected whitespace-only ParentText to be treated as absent, got primary=%q", primary)
	}
}
