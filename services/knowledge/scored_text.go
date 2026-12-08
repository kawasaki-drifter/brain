package knowledge

import "strings"

// ScoredTextOf returns the text a grounding/attribution decision is actually made against for c — the
// enclosing section (c.ParentText) when one exists, falling back to the chunk's own verbatim c.Text
// otherwise (the fallback return value is always c.Text, for the 24ENTAIL-P3/P4 truncation retry that
// re-asks against the shorter span when the primary did not fit the entailer's window).
//
// THIS IS THE ONE DEFINITION (24RETR-P8, hardening arc STEP 4): before this, `cmd/scd/verbs.go`'s
// backingTextOf carried this exact logic and nothing else read it — a manual trace pass queried
// `corpus_chunk.text` directly instead, silently assuming the chunk's own verbatim text was what got
// scored. It wasn't, for any chunk with a non-empty parent: a real "9 guard-caused false refusals"
// conclusion was built on the wrong field and stood, uncorrected, until an unrelated later case
// exposed the mismatch by accident. A future ad hoc `sqlite3` inspection of `corpus_chunk.text` alone
// will reproduce the exact same mistake — there is no way to "import" a Go function from a shell, so
// the caution belongs here in the one place both a production caller and a future Go-based trace tool
// (`eval/cmd/goldrun` or its successors) can actually share: call this function, don't re-derive it.
func ScoredTextOf(c Chunk) (primary, fallback string) {
	if strings.TrimSpace(c.ParentText) != "" {
		return c.ParentText, c.Text
	}
	return c.Text, c.Text
}
