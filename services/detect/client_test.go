package detect

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func testArtifactPaths(t *testing.T) (ortLib, model string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	// A private copy under ~/.brain/models, not homebrew's /opt/homebrew/lib symlink: artefact.
	// OpenRegularNoFollow (sha256NoFollow's underlying open) refuses a symlink by design
	// (core/artefact/open.go: a content-pinned artefact's name must denote its own bytes, not
	// whatever a link currently resolves to) — fetched/copied once, exactly like the ASR and
	// RF-DETR model files already are (ops/phase-4/BUILD-REPORT.md).
	ortLib = filepath.Join(home, ".brain", "models", "libonnxruntime.1.29.0.dylib")
	model = filepath.Join(home, ".brain", "models", "rfdetr-nano.onnx")
	if _, err := os.Stat(ortLib); err != nil {
		t.Skipf("ONNX Runtime not present at %s: %v", ortLib, err)
	}
	if _, err := os.Stat(model); err != nil {
		t.Skipf("RF-DETR model not present at %s (fetch per ops/phase-4/BUILD-REPORT.md): %v", model, err)
	}
	return ortLib, model
}

func buildRFDETRHelper(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "rfdetr")
	cmd := exec.Command("go", "build", "-o", bin, "brain/cmd/rfdetr")
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/rfdetr: %v\n%s", err, out)
	}
	return bin
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find repo root (no go.mod found)")
		}
		dir = parent
	}
}

func sha256File(t *testing.T, path string) string {
	t.Helper()
	sum, err := sha256NoFollow(path)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestClient_DetectSmoke(t *testing.T) {
	ortLib, model := testArtifactPaths(t)
	bin := buildRFDETRHelper(t)

	c, err := NewClient(bin, Pinned{Path: ortLib, SHA256: sha256File(t, ortLib)}, Pinned{Path: model, SHA256: sha256File(t, model)}, "rfdetr-nano", "")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer c.Close()

	const w, h = 64, 48
	frame := make([]byte, w*h*3)
	for i := range frame {
		frame[i] = byte(i % 256)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dets, err := c.Detect(ctx, 1, w, h, frame)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	t.Logf("got %d detections on a noise frame (expected ~0): %+v", len(dets), dets)
}

func TestClient_WrongDigestRefused(t *testing.T) {
	ortLib, model := testArtifactPaths(t)
	bin := buildRFDETRHelper(t)

	_, err := NewClient(bin, Pinned{Path: ortLib, SHA256: sha256File(t, ortLib)}, Pinned{Path: model, SHA256: "0000000000000000000000000000000000000000000000000000000000000000"}, "rfdetr-nano", "")
	if err == nil {
		t.Fatal("expected a digest-mismatch error, got nil")
	}
}

// finetunedArtifactPaths mirrors testArtifactPaths exactly, for phase-7's fine-tuned AU-AIR
// detector (ops/phase-7/BUILD-REPORT.md "Step 5") — a separate helper, not a parameter on
// testArtifactPaths, so the baseline model's own gate coverage above is never silently pointed
// at the wrong artifact by a future edit.
func finetunedArtifactPaths(t *testing.T) (ortLib, model, labels string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	ortLib = filepath.Join(home, ".brain", "models", "libonnxruntime.1.29.0.dylib")
	model = filepath.Join(home, ".brain", "models", "rfdetr-nano-auair-finetuned.onnx")
	labels = filepath.Join(home, ".brain", "models", "rfdetr-nano-auair-finetuned-labels.json")
	for _, p := range []string{ortLib, model, labels} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("fine-tuned detector artifact not present at %s (ops/phase-7/BUILD-REPORT.md 'Step 5'): %v", p, err)
		}
	}
	return ortLib, model, labels
}

// TestClient_FineTunedModel_DigestPinnedAndFailsClosed is G-DET-1's "digest-pinned and fails
// closed" half, against the SPECIFIC fine-tuned AU-AIR model phase 7 pins through the magazine
// (the generic coverage above already proves the mechanism for the baseline model; this proves
// it holds for this artifact too, not just in the abstract).
func TestClient_FineTunedModel_DigestPinnedAndFailsClosed(t *testing.T) {
	ortLib, model, labels := finetunedArtifactPaths(t)
	bin := buildRFDETRHelper(t)
	correctDigest := sha256File(t, model)

	c, err := NewClient(bin, Pinned{Path: ortLib, SHA256: sha256File(t, ortLib)}, Pinned{Path: model, SHA256: correctDigest}, "rfdetr-nano-auair-finetuned", labels)
	if err != nil {
		t.Fatalf("NewClient with the correct digest: %v", err)
	}
	c.Close()

	if _, err := NewClient(bin, Pinned{Path: ortLib, SHA256: sha256File(t, ortLib)}, Pinned{Path: model, SHA256: "0000000000000000000000000000000000000000000000000000000000000000"}, "rfdetr-nano-auair-finetuned", labels); err == nil {
		t.Fatal("G-DET-1 FAIL: a wrong digest against the fine-tuned model was NOT refused")
	}
}
