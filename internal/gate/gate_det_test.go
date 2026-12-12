package gate

// Phase 7 gate G-DET-1 (the no-leak half): "a check proves no test-flight frame appears in the
// training list." The digest-pinned/fails-closed half lives in services/detect/client_test.go
// (TestClient_FineTunedModel_DigestPinnedAndFailsClosed), next to the mechanism it exercises;
// this one reads the ACTUAL generated dataset tree scripts/rfdetr-finetune/prepare_dataset.py
// wrote, not the script's source — a real output-level proof, not a re-statement of the split
// rule the script already encodes.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var flightRe = regexp.MustCompile(`^(frame_\d+_x+)_\d+\.jpg$`)

type cocoImage struct {
	FileName string `json:"file_name"`
}
type cocoDoc struct {
	Images []cocoImage `json:"images"`
}

func flightSet(t *testing.T, cocoPath string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(cocoPath)
	if err != nil {
		t.Skipf("fine-tuning dataset split not present at %s (ops/phase-7/BUILD-REPORT.md 'Step 5'): %v", cocoPath, err)
	}
	var doc cocoDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s is not valid COCO JSON: %v", cocoPath, err)
	}
	if len(doc.Images) == 0 {
		t.Fatalf("%s names zero images — the split is empty, not just unavailable", cocoPath)
	}
	out := map[string]bool{}
	for _, im := range doc.Images {
		m := flightRe.FindStringSubmatch(im.FileName)
		if m == nil {
			t.Fatalf("%s: unrecognised AU-AIR filename shape %q", cocoPath, im.FileName)
		}
		out[m[1]] = true
	}
	return out
}

func TestGateDET1_NoTestFlightFrameInTraining(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".brain", "datasets", "au-air-rfdetr")

	trainFlights := flightSet(t, filepath.Join(root, "train", "_annotations.coco.json"))
	validFlights := flightSet(t, filepath.Join(root, "valid", "_annotations.coco.json"))
	testFlights := flightSet(t, filepath.Join(root, "test", "_annotations.coco.json"))

	for f := range testFlights {
		if trainFlights[f] {
			t.Errorf("G-DET-1 FAIL: flight %q is in BOTH train and test", f)
		}
		if validFlights[f] {
			t.Errorf("G-DET-1 FAIL: flight %q is in BOTH valid and test", f)
		}
	}
	for f := range validFlights {
		if trainFlights[f] {
			t.Errorf("G-DET-1 FAIL: flight %q is in BOTH train and valid", f)
		}
	}

	t.Logf("flight-disjoint split confirmed from the real generated dataset: %d train flights, %d valid flights, %d test flights, zero overlap",
		len(trainFlights), len(validFlights), len(testFlights))
}
