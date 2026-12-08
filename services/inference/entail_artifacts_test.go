package inference

import (
	"path/filepath"
	"strings"
	"testing"
)

const entailBlock = `"entail": {
    "bin":       { "path": "/x/scd-entail", "sha256": "aa" },
    "ort_lib":   { "path": "/x/libonnxruntime.dylib", "sha256": "bb" },
    "model":     { "path": "/x/nli.onnx", "sha256": "cc" },
    "tokenizer": { "path": "/x/tokenizer.json", "sha256": "dd" }
  }`

// A loadout with no entail block is a PROVISIONING CHOICE, not a malformed document: the operator
// provisioned models and not the specialist, and the appliance keeps the lexical veto. It must therefore
// read as (nil, nil) — an error here would make every models-only loadout look broken, and the caller
// would have to tell "no specialist wanted" apart from "the document is bad" by inspecting the message.
func TestNoEntailBlockIsNotAnError(t *testing.T) {
	p := writeLoadout(t, `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}]}`)
	art, err := LoadEntailArtifacts(p)
	if err != nil {
		t.Fatalf("a models-only loadout is legitimate; got error: %v", err)
	}
	if art != nil {
		t.Fatalf("no entail block, yet artifacts were returned: %+v", art)
	}
}

func TestCompleteEntailBlockIsCarried(t *testing.T) {
	p := writeLoadout(t, `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}], `+entailBlock+`}`)
	art, err := LoadEntailArtifacts(p)
	if err != nil {
		t.Fatal(err)
	}
	if art == nil {
		t.Fatal("the block was present and was not carried")
	}
	for _, c := range []struct{ got, want, what string }{
		{art.Bin.Path, "/x/scd-entail", "bin.path"},
		{art.Bin.SHA256, "aa", "bin.sha256"},
		{art.ORTLib.SHA256, "bb", "ort_lib.sha256"},
		{art.Model.SHA256, "cc", "model.sha256"},
		{art.Tokenizer.SHA256, "dd", "tokenizer.sha256"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.what, c.got, c.want)
		}
	}
}

// A PIN WITH A BLANK DIGEST ATTESTS NOTHING, and the danger is that it does not LOOK like nothing — a
// half-filled block reads as provisioned, and an empty sha256 would be compared against a real one and
// simply refuse at spawn, which an operator would read as a corrupt artifact rather than a corrupt loadout.
// Each field is dropped INDEPENDENTLY so the refusal cannot be satisfied by checking only the first.
func TestIncompleteEntailBlockIsRefusedFieldByField(t *testing.T) {
	full := `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}], ` + entailBlock + `}`
	for _, drop := range []struct{ from, to, name string }{
		{`"path": "/x/scd-entail"`, `"path": ""`, "bin.path"},
		{`"sha256": "aa"`, `"sha256": ""`, "bin.sha256"},
		{`"path": "/x/libonnxruntime.dylib"`, `"path": ""`, "ort_lib.path"},
		{`"sha256": "bb"`, `"sha256": ""`, "ort_lib.sha256"},
		{`"path": "/x/nli.onnx"`, `"path": ""`, "model.path"},
		{`"sha256": "cc"`, `"sha256": ""`, "model.sha256"},
		{`"path": "/x/tokenizer.json"`, `"path": ""`, "tokenizer.path"},
		{`"sha256": "dd"`, `"sha256": ""`, "tokenizer.sha256"},
	} {
		body := strings.Replace(full, drop.from, drop.to, 1)
		if body == full {
			t.Fatalf("%s: the fixture did not change — this arm was asserting nothing", drop.name)
		}
		if _, err := LoadEntailArtifacts(writeLoadout(t, body)); err == nil {
			t.Errorf("%s was blank and the block was accepted", drop.name)
		}
	}
}

func TestMalformedLoadoutIsRefused(t *testing.T) {
	if _, err := LoadEntailArtifacts(writeLoadout(t, `{"entries":`)); err == nil {
		t.Error("truncated JSON was accepted")
	}
	if _, err := LoadEntailArtifacts(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Error("a missing loadout was accepted")
	}
}
