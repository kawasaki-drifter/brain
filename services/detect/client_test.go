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
