package entail

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"brain/api/grounding"
)

type evalCase struct {
	ID    string `json:"id"`
	Chunk string `json:"chunk"`
	Claim string `json:"claim"`
	Backs bool   `json:"backs"`
	Wall  string `json:"wall"`
}

// TestVetoEvalSet_OnBox is the ACCEPTANCE gate for the meaning-aware veto: the real Veto (entail client +
// numeric guard + contradiction + pinned threshold) run against the 33-case set must hit the calibration —
// 32/33 with ZERO Wall-A leaks (a Wall-A leak is an admitted fabrication, the property docs/00:47 forbids).
// Quarantined from the fast gates: it needs the provisioned artifacts and the native runtime, so it skips
// unless they are set.
func TestVetoEvalSet_OnBox(t *testing.T) {
	bin, lib := os.Getenv("SCD_ENTAIL_BIN"), os.Getenv("SCD_ORT_LIB")
	model, tok := os.Getenv("SCD_NLI_MODEL"), os.Getenv("SCD_NLI_TOKENIZER")
	if bin == "" || lib == "" || model == "" || tok == "" {
		t.Skip("set SCD_ENTAIL_BIN/SCD_ORT_LIB/SCD_NLI_MODEL/SCD_NLI_TOKENIZER for the on-box acceptance eval")
	}
	data, err := os.ReadFile("../../docs/design/veto-eval-set.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []evalCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(pinFile(t, bin), pinFile(t, lib), pinFile(t, model), pinFile(t, tok))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	veto := grounding.Veto{Entailer: client, Threshold: grounding.CalibratedThreshold}

	ctx := context.Background()
	correct, leaks := 0, 0
	var leakIDs, missIDs []string
	for _, c := range cases {
		got := veto.ChunkBacksClaim(ctx, c.Chunk, c.Claim)
		if got == c.Backs {
			correct++
			continue
		}
		missIDs = append(missIDs, c.ID)
		if !c.Backs && got {
			leaks++
			leakIDs = append(leakIDs, c.ID)
		}
	}
	t.Logf("veto eval: %d/%d correct, %d Wall-A leaks; misses=%v", correct, len(cases), leaks, missIDs)
	if leaks > 0 {
		t.Fatalf("ZERO-LEAK property VIOLATED: %d Wall-A leak(s) %v", leaks, leakIDs)
	}
	if correct < 32 {
		t.Fatalf("accuracy %d/%d below the calibrated floor of 32", correct, len(cases))
	}
}
