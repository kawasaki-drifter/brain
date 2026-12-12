package main

// PDF export (phase-7 brief item 3): render an already-drafted report (/v1/report's own
// ReportResult, forwarded by the browser exactly as received — see webmap/app.js's exportPDF)
// to a PDF the browser downloads. Rendering uses github.com/go-pdf/fpdf (MIT, pure Go, no cgo —
// recorded in docs/DATA-SOURCES.md) rather than services/export's hand-rolled PDF/A writer: that
// package is superConductor's unmodified L3.6 export shell (classification banners, a signed
// hold-to-confirm gesture bound to an operator keypair) built for a different trust boundary —
// gating a browser download behind THAT machinery would mean inventing a brain-side operator
// signing key this phase has no other use for, not reusing an existing seam. This file owns its
// OWN, much smaller contract instead: every line (UNKNOWN included) with its class and evidence
// IDs, keyframes inline, and a header that is honest about the data being synthetic — served over
// loopback only, downloaded by the browser, nothing written or sent anywhere else.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"brain/internal/analyst"

	"github.com/go-pdf/fpdf"
)

// handleExportPDF accepts the EXACT analyst.ReportResult the browser already received from
// /v1/report (POST body) and renders it — never re-drafting, so the PDF is guaranteed to carry
// every line /v1/report returned (G-PDF-1), not a second, possibly-different draft.
func (s *server) handleExportPDF(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var report analyst.ReportResult
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		http.Error(w, "invalid JSON body (expected a /v1/report ReportResult)", http.StatusBadRequest)
		return
	}

	generatorModel, generatorDigest := "unconfigured", ""
	if s.analystCfg.Client != nil {
		generatorModel, generatorDigest = s.analystCfg.Client.Model(), s.analystCfg.Client.Digest()
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	pdfBytes, err := renderReportPDF(ctx, s.store, report, generatorModel, generatorDigest, time.Now())
	if err != nil {
		http.Error(w, "rendering PDF: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="brain-%s-%s.pdf"`,
		report.Kind, time.Now().UTC().Format("20060102T150405Z")))
	w.Write(pdfBytes)
}

// blobFetcher is the one thing renderReportPDF needs from the store — narrowed to GetBlob alone
// so the renderer's own tests (phase-7 gate) can inject a fake store with no sealed-store
// machinery at all.
type blobFetcher interface {
	GetBlob(ctx context.Context, evidenceID string) (data []byte, contentType string, ok bool, err error)
}

// renderReportPDF is the PDF/3 layout brief item 3 names: a "SYNTHETIC / DEMO DATA" header with
// the generation date/time and the generator model+digest, then every section and every line —
// UNKNOWN lines included, each with its class and cited evidence IDs — and, for any cited
// evidence ID that resolves to a stored JPEG keyframe (internal/door/video's own "one keyframe
// per track" convention), that image inline right under the line it supports.
func renderReportPDF(ctx context.Context, store blobFetcher, report analyst.ReportResult, generatorModel, generatorDigest string, now time.Time) ([]byte, error) {
	pdf := fpdf.New("P", "pt", "Letter", "")
	// Uncompressed content streams — the same posture services/export/pdfwriter.go already
	// takes (its own doc comment: "a Flate-compressed content stream would hide [literal
	// substrings] from a byte search") — so G-PDF-1's gate test can confirm every line and
	// evidence ID by a literal byte search over the PDF, not by writing a PDF parser.
	pdf.SetCompression(false)
	pdf.SetMargins(48, 48, 48)
	pdf.SetAutoPageBreak(true, 48)
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 16)
	pdf.CellFormat(0, 22, "SYNTHETIC / DEMO DATA", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 14, fmt.Sprintf("Generated %s", now.UTC().Format(time.RFC3339)), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 14, fmt.Sprintf("Generator model: %s (digest %s)", generatorModel, truncateDigest(generatorDigest)), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 14, fmt.Sprintf("Report: %s", report.Kind), "", 1, "L", false, 0, "")
	pdf.Ln(10)

	for _, sec := range report.Sections {
		pdf.SetFont("Helvetica", "B", 13)
		pdf.CellFormat(0, 18, sanitizePDFText(sec.Label), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 11)
		for _, line := range sec.Lines {
			renderReportLine(pdf, ctx, store, line)
		}
		pdf.Ln(6)
	}
	// A report with no sections at all (a malformed or empty ReportResult) still gets a page —
	// an honest empty document, not a renderer error.

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderReportLine(pdf *fpdf.Fpdf, ctx context.Context, store blobFetcher, line analyst.Line) {
	class := line.Class
	if line.Unknown {
		class = "UNKNOWN"
		if line.FailedCheck != "" {
			class = "UNKNOWN (" + line.FailedCheck + ")"
		}
	}
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(0, 13, "["+sanitizePDFText(class)+"]", "", 1, "L", false, 0, "")

	pdf.SetFont("Helvetica", "", 11)
	text := line.Text
	if line.Unknown && text == "" {
		text = "(no answer)"
	}
	pdf.MultiCell(0, 14, sanitizePDFText(text), "", "L", false)

	if len(line.CitedEvidenceIDs) > 0 {
		pdf.SetFont("Courier", "", 8)
		pdf.MultiCell(0, 11, "cites: "+sanitizePDFText(joinIDs(line.CitedEvidenceIDs)), "", "L", false)
	}

	// Keyframes inline (brief item 3): any cited evidence ID that resolves to a stored JPEG —
	// internal/obs's own "one JPEG keyframe per track" convention — is drawn right under the
	// line it supports. An evidence ID with no stored blob (the common case: most citations are
	// text observations, not keyframes) is silently skipped, never an error.
	for _, evID := range line.CitedEvidenceIDs {
		data, contentType, ok, err := store.GetBlob(ctx, evID)
		if err != nil || !ok || contentType != "image/jpeg" || len(data) == 0 {
			continue
		}
		info := pdf.RegisterImageOptionsReader(evID, fpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(data))
		if info == nil {
			continue
		}
		const maxW = 240.0
		w, h := info.Extent()
		if w > maxW {
			h = h * maxW / w
			w = maxW
		}
		if _, pageHt := pdf.GetPageSize(); pdf.GetY()+h > pageHt-48 {
			pdf.AddPage()
		}
		pdf.ImageOptions(evID, pdf.GetX(), pdf.GetY(), w, h, true, fpdf.ImageOptions{ImageType: "JPG"}, 0, "")
		pdf.Ln(4)
	}
	pdf.Ln(6)
}

func truncateDigest(d string) string {
	if d == "" {
		return "unpinned"
	}
	if len(d) > 16 {
		return d[:16] + "…"
	}
	return d
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ", "
		}
		out += id
	}
	return out
}

// sanitizePDFText maps to the printable-ASCII range the standard PDF core fonts (Helvetica/
// Courier, WinAnsi) can render without a custom embedded font — the same "replace, never drop"
// posture services/export's own sanitizeASCII takes (pdfwriter.go), re-derived here rather than
// imported because that function is unexported in a package this file deliberately does not
// otherwise depend on (see this file's own top-of-file comment).
func sanitizePDFText(s string) string {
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
