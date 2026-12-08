package export

import (
	"bytes"
	"fmt"
)

// pdfBuilder assembles a PDF file byte-for-byte: a sequence of indirect objects, a classic cross-
// reference table and a trailer, with every byte offset computed from what was actually written (no
// subprocess, no third-party PDF library — addendum §4, E9).
//
// Objects must be added in ascending object-number order (pdfBuilder assigns numbers 1, 2, 3, ... as
// addObject is called); a dict that refers to an object added later just writes that future number —
// PDF indirect references do not require forward objects to already exist in the file.
type pdfBuilder struct {
	buf     bytes.Buffer
	offsets []int // offsets[i] is object (i+1)'s byte offset
}

func newPDFBuilder() *pdfBuilder {
	b := &pdfBuilder{}
	// %PDF header + a binary-marker comment (ISO 32000-1 §7.5.2) so byte-oriented tools that sniff the
	// first few hundred bytes for 8-bit cleanliness see one.
	b.buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	return b
}

// addObject writes "N 0 obj\n<body>\nendobj\n" and returns N.
func (b *pdfBuilder) addObject(body []byte) int {
	num := len(b.offsets) + 1
	b.offsets = append(b.offsets, b.buf.Len())
	fmt.Fprintf(&b.buf, "%d 0 obj\n", num)
	b.buf.Write(body)
	b.buf.WriteString("\nendobj\n")
	return num
}

// addDict is addObject for a plain (non-stream) dictionary or array body, e.g. "<< /Type /Catalog ... >>".
func (b *pdfBuilder) addDict(dict string) int {
	return b.addObject([]byte(dict))
}

// addStream is addObject for a stream object: dictExtra is the dictionary's content WITHOUT the
// surrounding "<<"/">>" or /Length (added here from len(data)) — e.g. "/Type /Metadata /Subtype /XML".
//
// No stream in this renderer is compressed (no /Filter): the E3/E4 gate checks (gates/L3.6/
// g36e3469_renderfunc_contract_test.go) scan the WHOLE PDF's raw bytes for literal substrings
// ("class=...", "BANNER=...") — a Flate-compressed content stream would hide them from a byte search,
// so staying uncompressed is load-bearing, not a missed optimisation.
func (b *pdfBuilder) addStream(dictExtra string, data []byte) int {
	var body bytes.Buffer
	fmt.Fprintf(&body, "<< %s /Length %d >>\nstream\n", dictExtra, len(data))
	body.Write(data)
	body.WriteString("\nendstream")
	return b.addObject(body.Bytes())
}

// finish writes the cross-reference table and trailer and returns the complete PDF file bytes.
func (b *pdfBuilder) finish(rootObj int) []byte {
	n := len(b.offsets)
	xrefOffset := b.buf.Len()
	fmt.Fprintf(&b.buf, "xref\n0 %d\n", n+1)
	b.buf.WriteString("0000000000 65535 f \n")
	for _, off := range b.offsets {
		fmt.Fprintf(&b.buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b.buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", n+1, rootObj, xrefOffset)
	return b.buf.Bytes()
}

// pdfEscapeString escapes a byte string for use inside a PDF literal string, "(...)" (ISO 32000-1
// §7.3.4.2): backslash and the two parentheses must be backslash-escaped or the parser reads them as
// literal-string structure rather than content.
func pdfEscapeString(s string) string {
	var out bytes.Buffer
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\', '(', ')':
			out.WriteByte('\\')
			out.WriteByte(c)
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// sanitizeASCII maps s to the printable-ASCII range (32..126) this renderer's embedded simple font
// covers (FirstChar/LastChar, sfnt.go), replacing anything outside it (control characters, non-Latin
// text) with '?'. Named so the substitution is visible and searchable, never a silent drop — the
// character is REPLACED, not removed, so E3's per-line/per-character accounting (every claim becomes
// exactly one line) is never disturbed by this step.
func sanitizeASCII(s string) string {
	b := []byte(s)
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 32 && c <= 126 {
			out[i] = c
		} else {
			out[i] = '?'
		}
	}
	return string(out)
}
