package export

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"brain/api/envelope"
	"brain/api/grounding"
	"brain/services/classification"
)

// sidecarLine is one claim's machine-truth row (docs/design L2.7-L3.6-classification-export.md,
// L3.6 bullet 2: "the envelope itself, complete, signed: the machine truth for verification, audit and
// re-import"). Field names (lowercase json tags) match gates/L3.6/g36e3469_renderfunc_contract_test.go's
// l36SidecarLine exactly — that file's own comment says its checker is RE-POINTED at the real renderer
// unchanged at acceptance, so this shape is read as part of the frozen contract, not invented alongside it.
type sidecarLine struct {
	Text    string   `json:"text"`
	Class   string   `json:"class"`
	Unknown bool     `json:"unknown"`
	Cited   []string `json:"cited"`
	// Mark is this line's portion mark. CONTRACT.md §2 describes it as "the cited source's own mark" for
	// a non-UNKNOWN line — RenderFunc's frozen signature (gates/L3.6/CONTRACT.md §2) carries no per-
	// citation mark lookup (no store handle, only (envelope, banner)), so the only mark this renderer can
	// produce for ANY line is the banner itself. That is not a loose approximation: classification.
	// UnknownMark(banner) == banner by definition (services/classification/classification.go), and the
	// banner is already Scheme.Max over every cited source (L2.7 C3) — so marking every line with the
	// banner never UNDER-marks a line, only ever at-or-above its true source mark. Recorded as a hole in
	// REPORT-EXP-b4.md (not this file — gates/ discipline) for whoever eventually wires a store-backed
	// per-citation lookup through to export.
	Mark string `json:"mark"`
}

type sidecarSummary struct {
	Total   int `json:"total"`
	Cited   int `json:"cited"`
	Unknown int `json:"unknown"`
}

// sidecar is the Artifact.Sidecar JSON shape. Banner/Lines match l36Sidecar/l36SidecarLine's structural
// contract; EnvelopeID/EnvelopeTime/Producer/Summary are additive (docs/design's "provenance block" and
// "honest N·cited·UNKNOWN header") — extra fields a json.Unmarshal into the narrower checker type ignores.
type sidecar struct {
	Banner       string            `json:"banner"`
	EnvelopeID   string            `json:"envelope_id"`
	EnvelopeTime string            `json:"envelope_time"`
	Producer     envelope.Producer `json:"producer"`
	Summary      sidecarSummary    `json:"summary"`
	Lines        []sidecarLine     `json:"lines"`
}

// decodeClaims reads the claims an envelope's Body carries — the exact wire shape services/agent.
// AssembleReport/AssembleAnswer produce (json.Marshal([]grounding.Claim), per gates/L3.6's own reference
// renderer). A malformed Body fails closed: this renderer does not guess at claims it cannot parse.
func decodeClaims(body []byte) ([]grounding.Claim, error) {
	var claims []grounding.Claim
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, fmt.Errorf("export: render: envelope body is not a []grounding.Claim: %w", err)
	}
	return claims, nil
}

// isUnknownLine is the SAME predicate gates/L3.6/g36e3469_renderfunc_contract_test.go uses to compute
// its expected answer independently — matching it here is what makes E3's check meaningful rather than
// circular (docs/01 §7 / services/agent.AssembleReport: an uncited claim is rendered as the literal text
// "UNKNOWN", never as an empty line or a silently dropped one).
func isUnknownLine(c grounding.Claim) bool {
	return c.Text == "UNKNOWN" && len(c.Citations) == 0
}

// buildSidecar turns the envelope's claims into the sidecar structure and the body lines this renderer
// draws into the PDF content stream, in one pass so the two forms cannot drift apart (E3).
func buildSidecar(e envelope.Envelope, banner classification.Mark, claims []grounding.Claim) (sidecar, []string) {
	sc := sidecar{
		Banner:       string(banner),
		EnvelopeID:   e.ID,
		EnvelopeTime: e.Time.UTC().Format(time.RFC3339),
		Producer:     e.Producer,
	}
	var body []string
	for _, c := range claims {
		unknown := isUnknownLine(c)
		mark := string(classification.UnknownMark(banner)) // == string(banner); see sidecarLine.Mark doc
		sc.Lines = append(sc.Lines, sidecarLine{Text: c.Text, Class: string(c.Class), Unknown: unknown, Cited: c.Citations, Mark: mark})
		sc.Summary.Total++
		if len(c.Citations) > 0 {
			sc.Summary.Cited++
		}
		if unknown {
			sc.Summary.Unknown++
		}
		body = append(body, fmt.Sprintf("LINE class=%s unknown=%v mark=%s text=%q", c.Class, unknown, mark, c.Text))
		if len(c.Citations) > 0 {
			body = append(body, fmt.Sprintf("  cited=%s", strings.Join(c.Citations, ",")))
		}
	}
	return sc, body
}

// documentLines assembles the full, ordered text of the PDF (docs/design L3.6 bullet 1: "classification
// banner top and bottom; per-line portion marks; per-line grounding class ... and the honest header (N
// lines · M cited · K unknown); citations footnoted ... a provenance block"). sidecarHash is rendered
// here, not inside sidecar itself — Artifact.SidecarHash is computed FROM the already-built sidecar
// bytes (E6), so it cannot be a field of the struct it is a hash of.
func documentLines(e envelope.Envelope, banner classification.Mark, sc sidecar, body []string, sidecarHash [32]byte) []string {
	bannerLine := fmt.Sprintf("BANNER=%s", banner)
	header := fmt.Sprintf("N=%d CITED=%d UNKNOWN=%d", sc.Summary.Total, sc.Summary.Cited, sc.Summary.Unknown)

	lines := []string{bannerLine, header, "", "PROVENANCE:"}
	lines = append(lines,
		fmt.Sprintf("  envelope_id=%s", e.ID),
		fmt.Sprintf("  envelope_time=%s", sc.EnvelopeTime),
		fmt.Sprintf("  envelope_kind=%s", e.Kind),
		fmt.Sprintf("  envelope_class=%s", e.Class),
		fmt.Sprintf("  producer_model=%s", e.Producer.Model),
		fmt.Sprintf("  producer_tier=%s", e.Producer.Tier),
		fmt.Sprintf("  producer_prompt_version=%s", e.Producer.PromptVersion),
		fmt.Sprintf("  producer_artefact=%s", e.Producer.Artefact),
		fmt.Sprintf("  producer_attestation=%s", e.Producer.Attestation),
		fmt.Sprintf("  sidecar_sha256=%x", sidecarHash),
		"",
		"LINES:",
	)
	lines = append(lines, body...)
	lines = append(lines, "", bannerLine) // banner top AND bottom, docs/design L3.6 bullet 1
	return lines
}

// renderPDF is the concrete work behind NewDefaultRenderFunc's returned RenderFunc: pure w.r.t. the
// filesystem (E9), deterministic in every byte (no time.Now, no randomness — every varying value comes
// from e or banner, both of which are the SAME on a repeated call by the contract's own E9 test).
func renderPDF(e envelope.Envelope, banner classification.Mark, fa *fontAssets) (Artifact, error) {
	claims, err := decodeClaims(e.Body)
	if err != nil {
		return Artifact{}, err
	}
	sc, body := buildSidecar(e, banner, claims)
	sidecarBytes, err := json.Marshal(sc)
	if err != nil {
		return Artifact{}, fmt.Errorf("export: render: marshal sidecar: %w", err)
	}
	sidecarHash := sha256.Sum256(sidecarBytes)

	lines := documentLines(e, banner, sc, body, sidecarHash)
	pdfBytes := buildPDF(lines, fa, e.ID)

	return Artifact{PDF: pdfBytes, Sidecar: sidecarBytes, SidecarHash: sidecarHash}, nil
}

// Page geometry — US Letter, 0.75in margins, a 9pt monospace body with 11pt leading. Not specified by
// CONTRACT.md §3 ("the PDF/A byte format itself... entirely the builder's") — a fixed, documented choice.
const (
	pdfPageWidth    = 612.0
	pdfPageHeight   = 792.0
	pdfMarginX      = 54.0
	pdfMarginTop    = 54.0
	pdfMarginBottom = 54.0
	pdfFontSize     = 9.0
	pdfLeading      = 11.0
)

// buildPDF lays the given lines across as many Letter-sized pages as needed and writes the complete PDF
// byte stream via pdfBuilder (services/export/pdfwriter.go) — no third-party PDF library, no subprocess.
func buildPDF(lines []string, fa *fontAssets, envelopeID string) []byte {
	usableHeight := pdfPageHeight - pdfMarginTop - pdfMarginBottom
	linesPerPage := int(usableHeight / pdfLeading)
	if linesPerPage < 1 {
		linesPerPage = 1
	}
	pages := paginate(lines, linesPerPage)
	if len(pages) == 0 {
		pages = [][]string{{}}
	}
	k := len(pages)

	b := newPDFBuilder()

	const (
		catalogNum  = 1
		pagesNum    = 2
		metadataNum = 3
		fontNum     = 4
		fontDescNum = 5
		fontFileNum = 6
	)
	firstPageNum := 7
	firstContentNum := firstPageNum + k

	kidsRefs := make([]string, k)
	for i := range k {
		kidsRefs[i] = fmt.Sprintf("%d 0 R", firstPageNum+i)
	}

	b.addDict(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /Metadata %d 0 R >>", pagesNum, metadataNum))
	b.addDict(fmt.Sprintf("<< /Type /Pages /Kids [ %s ] /Count %d >>", strings.Join(kidsRefs, " "), k))
	b.addStream("/Type /Metadata /Subtype /XML", buildXMP(envelopeID))

	widths := make([]string, len(fa.widths))
	for i, w := range fa.widths {
		widths[i] = fmt.Sprintf("%d", w)
	}
	b.addDict(fmt.Sprintf(
		"<< /Type /Font /Subtype /TrueType /BaseFont /%s /FirstChar 32 /LastChar 126 /Widths [ %s ] /FontDescriptor %d 0 R /Encoding /WinAnsiEncoding >>",
		fa.baseFontName, strings.Join(widths, " "), fontDescNum))
	b.addDict(fmt.Sprintf(
		"<< /Type /FontDescriptor /FontName /%s /Flags %d /FontBBox [ %d %d %d %d ] /ItalicAngle 0 /Ascent %d /Descent %d /CapHeight %d /StemV 80 /MissingWidth %d /FontFile2 %d 0 R >>",
		fa.baseFontName, fa.flags, fa.bbox[0], fa.bbox[1], fa.bbox[2], fa.bbox[3], fa.ascent, fa.descent, fa.capHeight, fa.widths[0], fontFileNum))
	b.addStream(fmt.Sprintf("/Length1 %d", len(fa.ttf)), fa.ttf)

	for i := range k {
		contentNum := firstContentNum + i
		b.addDict(fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [ 0 0 %g %g ] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
			pagesNum, pdfPageWidth, pdfPageHeight, fontNum, contentNum))
	}
	for i := range k {
		content := buildContentStream(pages[i])
		b.addStream("", content)
	}

	return b.finish(catalogNum)
}

func paginate(lines []string, perPage int) [][]string {
	if len(lines) == 0 {
		return nil
	}
	var pages [][]string
	for i := 0; i < len(lines); i += perPage {
		end := min(i+perPage, len(lines))
		pages = append(pages, lines[i:end])
	}
	return pages
}

// buildContentStream draws lines top-down starting just inside the top margin. Deliberately NOT
// compressed (pdfBuilder.addStream's own doc comment) and NOT word-wrapped: a claim longer than the
// usable line width runs past the right margin rather than being truncated or reflowed — a visual
// limitation (recorded in REPORT-EXP-b4.md), never a content one, since E3's bait is about whether the
// class/UNKNOWN/text SURVIVE into the PDF bytes, not about their on-page layout.
func buildContentStream(lines []string) []byte {
	var buf bytes.Buffer
	buf.WriteString("BT\n")
	fmt.Fprintf(&buf, "/F1 %.2f Tf\n", pdfFontSize)
	fmt.Fprintf(&buf, "%.2f TL\n", pdfLeading)
	fmt.Fprintf(&buf, "%.2f %.2f Td\n", pdfMarginX, pdfPageHeight-pdfMarginTop)
	for i, l := range lines {
		if i > 0 {
			buf.WriteString("T*\n")
		}
		fmt.Fprintf(&buf, "(%s) Tj\n", pdfEscapeString(sanitizeASCII(l)))
	}
	buf.WriteString("ET")
	return buf.Bytes()
}

// buildXMP is a minimal XMP packet declaring the PDF/A-1B identifier (pdfaid) — "PDF/A-shaped", never a
// certified-conformant claim (H-L36-pdfa-conformance, gates/L3.6/CONTRACT.md §6: ISO conformance is not
// mechanically checked here). No timestamp — E9 determinism depends on the ONLY varying input being
// envelopeID, which is part of (e, banner).
func buildXMP(envelopeID string) []byte {
	title := xmlEscapeText(sanitizeASCII(envelopeID))
	var xmp bytes.Buffer
	xmp.WriteString("<?xpacket begin=\"\xef\xbb\xbf\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n")
	xmp.WriteString("<x:xmpmeta xmlns:x=\"adobe:ns:meta/\">\n")
	xmp.WriteString(" <rdf:RDF xmlns:rdf=\"http://www.w3.org/1999/02/22-rdf-syntax-ns#\">\n")
	xmp.WriteString("  <rdf:Description rdf:about=\"\" xmlns:pdfaid=\"http://www.aiim.org/pdfa/ns/id/\">\n")
	xmp.WriteString("   <pdfaid:part>1</pdfaid:part>\n")
	xmp.WriteString("   <pdfaid:conformance>B</pdfaid:conformance>\n")
	xmp.WriteString("  </rdf:Description>\n")
	xmp.WriteString("  <rdf:Description rdf:about=\"\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\">\n")
	xmp.WriteString("   <dc:title><rdf:Alt><rdf:li xml:lang=\"x-default\">superConductor export ")
	xmp.WriteString(title)
	xmp.WriteString("</rdf:li></rdf:Alt></dc:title>\n")
	xmp.WriteString("  </rdf:Description>\n")
	xmp.WriteString(" </rdf:RDF>\n")
	xmp.WriteString("</x:xmpmeta>\n")
	xmp.WriteString("<?xpacket end=\"w\"?>\n")
	return xmp.Bytes()
}

func xmlEscapeText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// fontAssets is the PDF-ready form of one embedded TrueType face: Widths/FontBBox/Ascent/Descent/
// CapHeight already scaled to PDF's 1000-unit glyph space (sfnt.go), plus the raw font bytes for
// FontFile2. Built once per NewDefaultRenderFunc call and reused across every render() call — a pure
// function of the embedded font bytes, so it introduces no per-call variation (E9).
type fontAssets struct {
	ttf          []byte
	baseFontName string
	widths       [95]int
	bbox         [4]int
	ascent       int
	descent      int
	capHeight    int
	flags        int
}

// fontDescriptorFlags: FixedPitch (bit 1, value 1) | Nonsymbolic (bit 6, value 32) — IBM Plex Mono is a
// monospaced Latin face using WinAnsiEncoding's standard glyph set (PDF spec §9.8.2, Table 123).
const fontDescriptorFlags = 1 | 32

// buildFontAssets parses ttf once and produces the PDF-ready metrics buildPDF needs.
func buildFontAssets(ttf []byte, baseFontName string) (*fontAssets, error) {
	fm, err := parseSFNT(ttf)
	if err != nil {
		return nil, fmt.Errorf("export: font: %w", err)
	}
	fa := &fontAssets{ttf: ttf, baseFontName: baseFontName, flags: fontDescriptorFlags}
	for i, aw := range fm.advanceWidth {
		fa.widths[i] = scale1000(int(aw), fm.unitsPerEm)
	}
	fa.bbox = [4]int{
		scale1000(int(fm.xMin), fm.unitsPerEm),
		scale1000(int(fm.yMin), fm.unitsPerEm),
		scale1000(int(fm.xMax), fm.unitsPerEm),
		scale1000(int(fm.yMax), fm.unitsPerEm),
	}
	fa.ascent = scale1000(int(fm.ascender), fm.unitsPerEm)
	fa.descent = scale1000(int(fm.descender), fm.unitsPerEm)
	if fm.capHeight != 0 {
		fa.capHeight = scale1000(int(fm.capHeight), fm.unitsPerEm)
	} else {
		fa.capHeight = fa.ascent // no OS/2.sCapHeight available — documented approximation, sfnt.go
	}
	return fa, nil
}

// NewDefaultRenderFunc builds the concrete, in-bundle, deterministic RenderFunc this unit owes
// (REVIEW-EXP-r5.md "what's next" item 1): a hand-written PDF/A-shaped writer (pdfwriter.go) with one
// embedded IBM Plex Mono face (sfnt.go) for every character it draws. No subprocess, no new go.mod
// dependency (addendum §4) — fontTTF is the caller-supplied font bytes (superconductor.ExportFontTTF(),
// embedded at the module root alongside the existing ingestion-seam embed, embedded_fonts.go) so this
// package stays free of its own copy and of any import that would reach back into superConductor/.
func NewDefaultRenderFunc(fontTTF []byte) (RenderFunc, error) {
	fa, err := buildFontAssets(fontTTF, "IBMPlexMono")
	if err != nil {
		return nil, err
	}
	return func(e envelope.Envelope, banner classification.Mark) (Artifact, error) {
		return renderPDF(e, banner, fa)
	}, nil
}
