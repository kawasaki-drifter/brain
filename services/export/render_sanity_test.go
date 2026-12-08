package export

// Sanity-only, not a gate (gates/L3.6 owns the gate). Exercises the real renderer end-to-end against a
// real envelope and dumps the PDF to /tmp so it can be opened/inspected by hand.

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"brain/api/envelope"
	"brain/api/grounding"
	"brain/services/classification"
)

func sanityClaims() []grounding.Claim {
	return []grounding.Claim{
		{Text: "The widget ships in blue and red.", Citations: []string{"chunk-1"}, Class: envelope.Measured},
		{Text: "General background on widget history.", Citations: nil, Class: envelope.Ungrounded},
		{Text: "UNKNOWN", Citations: nil, Class: envelope.Measured},
	}
}

func TestSanity_RendersAnOpenablePDF(t *testing.T) {
	fontTTF, err := os.ReadFile("../../superConductor/Fonts/IBMPlexMono-Regular.ttf")
	if err != nil {
		t.Skipf("font not found at expected path: %v", err)
	}
	render, err := NewDefaultRenderFunc(fontTTF)
	if err != nil {
		t.Fatalf("NewDefaultRenderFunc: %v", err)
	}

	body, _ := json.Marshal(sanityClaims())
	env, err := envelope.New("env-sanity-1", time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC), envelope.Report, envelope.Measured,
		envelope.Producer{Model: "test-model", Tier: "T1", PromptVersion: "v1", Artefact: "deadbeef", Attestation: "manifest-sha256-verified"}, body)
	if err != nil {
		t.Fatalf("envelope.New: %v", err)
	}

	a, err := render(env, classification.Mark("SECRET"))
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if len(a.PDF) == 0 {
		t.Fatal("empty PDF")
	}

	path := "/tmp/sc-export-sanity.pdf"
	if err := os.WriteFile(path, a.PDF, 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}
	t.Logf("wrote %d bytes to %s", len(a.PDF), path)

	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext failed to parse the generated PDF (not a valid/openable PDF): %v", err)
	}
	text := string(out)
	t.Logf("pdftotext output:\n%s", text)

	for _, want := range []string{
		"BANNER=SECRET",
		"class=measured",
		"class=ungrounded",
		"unknown=true",
		"N=3 CITED=1 UNKNOWN=1",
		"env-sanity-1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("pdftotext output missing %q", want)
		}
	}
}

func sanityFontTTF(t *testing.T) []byte {
	t.Helper()
	ttf, err := os.ReadFile("../../superConductor/Fonts/IBMPlexMono-Regular.ttf")
	if err != nil {
		t.Skipf("font not found at expected path: %v", err)
	}
	return ttf
}

func sanityEnvelope(t *testing.T, id string, claims []grounding.Claim) envelope.Envelope {
	t.Helper()
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	env, err := envelope.New(id, time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC), envelope.Report, envelope.Measured,
		envelope.Producer{Model: "test-model", Tier: "T1"}, body)
	if err != nil {
		t.Fatalf("envelope.New: %v", err)
	}
	return env
}

// TestSanity_E9Deterministic — two calls over the identical (envelope, banner) must produce
// byte-identical PDF bytes (CONTRACT.md §4 E9).
func TestSanity_E9Deterministic(t *testing.T) {
	render, err := NewDefaultRenderFunc(sanityFontTTF(t))
	if err != nil {
		t.Fatalf("NewDefaultRenderFunc: %v", err)
	}
	env := sanityEnvelope(t, "env-det-1", sanityClaims())
	a1, err := render(env, classification.Mark("SECRET"))
	if err != nil {
		t.Fatalf("render #1: %v", err)
	}
	a2, err := render(env, classification.Mark("SECRET"))
	if err != nil {
		t.Fatalf("render #2: %v", err)
	}
	if !bytes.Equal(a1.PDF, a2.PDF) {
		t.Fatal("E9: two render() calls over the identical (envelope, banner) produced different PDF bytes")
	}
	if !bytes.Equal(a1.Sidecar, a2.Sidecar) {
		t.Fatal("E9: two render() calls over the identical (envelope, banner) produced different sidecar bytes")
	}
}

// TestSanity_E6SidecarHash — Artifact.SidecarHash must equal sha256(Artifact.Sidecar) (CONTRACT.md §4 E6).
func TestSanity_E6SidecarHash(t *testing.T) {
	render, err := NewDefaultRenderFunc(sanityFontTTF(t))
	if err != nil {
		t.Fatalf("NewDefaultRenderFunc: %v", err)
	}
	env := sanityEnvelope(t, "env-hash-1", sanityClaims())
	a, err := render(env, classification.Mark("SECRET"))
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if a.SidecarHash != sha256.Sum256(a.Sidecar) {
		t.Fatal("E6: Artifact.SidecarHash != sha256(Artifact.Sidecar)")
	}
}

// TestSanity_E4BannerVerbatim — the banner argument must appear verbatim in both forms, never
// substituted, across every banner in a scheme (CONTRACT.md §4 E4).
func TestSanity_E4BannerVerbatim(t *testing.T) {
	render, err := NewDefaultRenderFunc(sanityFontTTF(t))
	if err != nil {
		t.Fatalf("NewDefaultRenderFunc: %v", err)
	}
	env := sanityEnvelope(t, "env-banner-1", sanityClaims())
	for _, banner := range []classification.Mark{"UNMARKED", "OFFICIAL", "SECRET", "TOP SECRET"} {
		a, err := render(env, banner)
		if err != nil {
			t.Fatalf("render(%s): %v", banner, err)
		}
		needle := []byte(fmt.Sprintf("BANNER=%s", banner))
		if !bytes.Contains(a.PDF, needle) {
			t.Errorf("banner %q: PDF content stream has no %q", banner, needle)
		}
		var sc sidecar
		if err := json.Unmarshal(a.Sidecar, &sc); err != nil {
			t.Fatalf("banner %q: unmarshal sidecar: %v", banner, err)
		}
		if sc.Banner != string(banner) {
			t.Errorf("banner %q: sidecar banner = %q", banner, sc.Banner)
		}
	}
}

// TestSanity_Pagination — a claim set long enough to force multiple pages still opens and carries
// every line (no silent truncation at a page boundary).
func TestSanity_Pagination(t *testing.T) {
	render, err := NewDefaultRenderFunc(sanityFontTTF(t))
	if err != nil {
		t.Fatalf("NewDefaultRenderFunc: %v", err)
	}
	var claims []grounding.Claim
	for i := 0; i < 200; i++ {
		claims = append(claims, grounding.Claim{
			Text:      fmt.Sprintf("Claim number %d, cited.", i),
			Citations: []string{fmt.Sprintf("chunk-%d", i)},
			Class:     envelope.Measured,
		})
	}
	env := sanityEnvelope(t, "env-page-1", claims)
	a, err := render(env, classification.Mark("SECRET"))
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	path := "/tmp/sc-export-sanity-paginated.pdf"
	if err := os.WriteFile(path, a.PDF, 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}
	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext failed on a multi-page export: %v", err)
	}
	text := string(out)
	for _, i := range []int{0, 99, 199} {
		want := fmt.Sprintf("Claim number %d, cited.", i)
		if !strings.Contains(text, want) {
			t.Errorf("multi-page PDF missing claim %d's text", i)
		}
	}
	info, err := exec.Command("pdfinfo", path).Output()
	if err == nil {
		t.Logf("pdfinfo:\n%s", info)
	}
}
