package analyst

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"brain/services/inference"
)

// TestActivateEntailer_WrongDigestRefused is phase-6 round-7's own proof for the brief's "NLI
// digest check skipped -> refused at load" mutant item: ActivateEntailer must refuse — ok=false,
// a non-nil error, a nil closeFn, and (critically) the package-level entailer left UNCHANGED —
// when even ONE of the four pinned artifacts' content does not match the loadout's own digest.
// Uses the REAL, on-disk artifacts this machine was provisioned with (the same ones TestMain
// already activated for this whole test binary), copying the loadout and corrupting only the
// tokenizer's own recorded digest — the files on disk are never touched, only the document that
// attests to them, so a reviewer rerunning this does not need to reprovision anything.
func TestActivateEntailer_WrongDigestRefused(t *testing.T) {
	realPath := inference.ResolveLoadoutPath()
	if realPath == "" {
		t.Skip("no loadout on this machine — nothing to corrupt a copy of")
	}
	raw, err := os.ReadFile(realPath)
	if err != nil {
		t.Fatalf("reading real loadout: %v", err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("real loadout is not JSON: %v", err)
	}
	entailRaw, ok := doc["entail"]
	if !ok {
		t.Skip("real loadout has no entail block — nothing to corrupt")
	}
	var entailBlock map[string]json.RawMessage
	if err := json.Unmarshal(entailRaw, &entailBlock); err != nil {
		t.Fatalf("entail block is not JSON: %v", err)
	}
	var tok struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(entailBlock["tokenizer"], &tok); err != nil {
		t.Fatalf("entail.tokenizer is not JSON: %v", err)
	}
	tok.SHA256 = strings.Repeat("0", 64) // a digest that cannot possibly match the real file's content
	corrupted, err := json.Marshal(tok)
	if err != nil {
		t.Fatal(err)
	}
	entailBlock["tokenizer"] = corrupted
	entailRaw2, err := json.Marshal(entailBlock)
	if err != nil {
		t.Fatal(err)
	}
	doc["entail"] = entailRaw2
	corruptedDoc, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}

	scratch := filepath.Join(t.TempDir(), "loadout-corrupted.json")
	if err := os.WriteFile(scratch, corruptedDoc, 0o600); err != nil {
		t.Fatal(err)
	}

	before := entailer
	closeFn, activated, err := ActivateEntailer(scratch)
	if err == nil {
		t.Fatal("ActivateEntailer with a corrupted tokenizer digest returned no error — the digest check is not load-bearing")
	}
	if activated {
		t.Fatal("ActivateEntailer with a corrupted tokenizer digest reported ok=true")
	}
	if closeFn != nil {
		t.Fatal("ActivateEntailer with a corrupted tokenizer digest returned a non-nil closeFn")
	}
	if entailer != before {
		t.Fatal("the package-level entailer was swapped despite a digest mismatch — a tampered artifact could reach production")
	}
}
