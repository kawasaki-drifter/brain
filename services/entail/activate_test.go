package entail

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"testing"

	"brain/api/grounding"
)

func fileDigest(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestActivate_OnBox drives the ATTESTED activation with the real artifacts: it pins each to its true
// digest, calls Activate, and confirms the veto is then live (the free ChunkBacksClaim governs). On-box
// only. It is the end-to-end proof that verify-then-activate works on the actual provisioned files.
func TestActivate_OnBox(t *testing.T) {
	bin, lib := os.Getenv("SCD_ENTAIL_BIN"), os.Getenv("SCD_ORT_LIB")
	model, tok := os.Getenv("SCD_NLI_MODEL"), os.Getenv("SCD_NLI_TOKENIZER")
	if bin == "" || lib == "" || model == "" || tok == "" {
		t.Skip("set the SCD_* artifact vars for the on-box activation test")
	}
	if err := Activate(
		Pinned{Path: bin, SHA256: fileDigest(t, bin)},
		Pinned{Path: lib, SHA256: fileDigest(t, lib)},
		Pinned{Path: model, SHA256: fileDigest(t, model)},
		Pinned{Path: tok, SHA256: fileDigest(t, tok)},
	); err != nil {
		t.Fatalf("attested activation with true digests must succeed: %v", err)
	}
	// The veto is now live through the free function: the floor paraphrase is admitted, and a
	// cross-sentence recombination fabrication is refused — behaviour the lexical floor cannot both do.
	if !grounding.ChunkBacksClaim("The primary coolant loop nominal pressure is 47.3 bar.", "The nominal pressure is 47.3 bar.") {
		t.Fatal("after activation: the floor paraphrase must be admitted")
	}
	if grounding.ChunkBacksClaim("Valve A opens at 300 psi. Valve B opens at 500 psi.", "Valve A opens at 500 psi.") {
		t.Fatal("after activation: the recombination fabrication must be refused")
	}
}
