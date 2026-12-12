package main

// Phase 7 gate G-PDF-1: "The exported SITREP contains every line from /v1/report, UNKNOWN lines
// included, with evidence IDs; a mutant that drops UNKNOWN lines → RED."

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"brain/internal/analyst"
)

// fakeBlobFetcher is a minimal blobFetcher double — G-PDF-1 does not need a real sealed store,
// just something that can answer one evidence ID with a real JPEG.
type fakeBlobFetcher struct {
	blobs map[string][]byte
}

func (f *fakeBlobFetcher) GetBlob(_ context.Context, evidenceID string) ([]byte, string, bool, error) {
	b, ok := f.blobs[evidenceID]
	if !ok {
		return nil, "", false, nil
	}
	return b, "image/jpeg", true, nil
}

func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 50, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encoding test JPEG: %v", err)
	}
	return buf.Bytes()
}

func testReportResult() analyst.ReportResult {
	return analyst.ReportResult{
		Kind: "sitrep",
		Sections: []analyst.ReportSection{
			{Field: "Situation", Label: "Situation", Lines: []analyst.Line{
				{Text: "Two vehicles reported near the bridge at grid 425011.", Class: "measured",
					CitedEvidenceIDs: []string{"ev:transcript:bravo2@0"}, Unknown: false},
			}},
			{Field: "FriendlyForces", Label: "Friendly Forces", Lines: []analyst.Line{
				{Unknown: true, FailedCheck: "no claim was drafted for this section"},
			}},
			{Field: "Contacts", Label: "Enemy / Contacts", Lines: []analyst.Line{
				{Text: "Two personnel dismounted.", Class: "measured",
					CitedEvidenceIDs: []string{"ev:transcript:bravo2@0", "ev:track:au-air/t1#0-0"}, Unknown: false},
			}},
		},
	}
}

func TestGatePDF1_EveryLineIncludingUnknownIsPresent(t *testing.T) {
	report := testReportResult()
	store := &fakeBlobFetcher{blobs: map[string][]byte{"ev:track:au-air/t1#0-0": testJPEG(t)}}

	pdfBytes, err := renderReportPDF(context.Background(), store, report, "qwen3:30b-a3b-instruct-2507-q4_K_M", "deadbeef1234", time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("renderReportPDF: %v", err)
	}
	pdf := string(pdfBytes)

	if !strings.HasPrefix(pdf, "%PDF-") {
		t.Fatalf("output does not start with a PDF header")
	}
	for _, want := range []string{
		"SYNTHETIC / DEMO DATA",
		"2026-12-12T12:00:00Z",
		"qwen3:30b-a3b-instruct-2507-q4_K_M",
		"Two vehicles reported near the bridge at grid 425011.",
		"ev:transcript:bravo2@0",
		"Two personnel dismounted.",
		"ev:track:au-air/t1#0-0",
		"UNKNOWN",
		"no claim was drafted for this section",
	} {
		if !strings.Contains(pdf, want) {
			t.Errorf("G-PDF-1 FAIL: exported PDF is missing %q", want)
		}
	}

	// The keyframe (cited by the Contacts line) must be embedded as a real JPEG image object,
	// not just referenced by evidence ID text.
	if !strings.Contains(pdf, "/Subtype /Image") || !strings.Contains(pdf, "/Filter /DCTDecode") {
		t.Errorf("G-PDF-1: keyframe JPEG does not appear to be embedded as an Image XObject")
	}
}
