package inference

import "testing"

const asrBlock = `"asr": { "model": { "path": "/x/ggml-large-v3-turbo.bin", "sha256": "ee" } }`

// A loadout with no asr block is a PROVISIONING CHOICE, not a malformed document (phase-3 brief
// item 4): the operator provisioned models and not the voice lane, and internal/door/mumble.Door
// is simply never configured. It must therefore read as (nil, nil) — an error here would make
// every non-voice loadout look broken, mirroring TestNoEntailBlockIsNotAnError exactly.
func TestNoASRBlockIsNotAnError(t *testing.T) {
	p := writeLoadout(t, `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}]}`)
	art, err := LoadASRArtifact(p)
	if err != nil {
		t.Fatalf("a models-only loadout is legitimate; got error: %v", err)
	}
	if art != nil {
		t.Fatalf("no asr block, yet an artifact was returned: %+v", art)
	}
}

func TestCompleteASRBlockIsCarried(t *testing.T) {
	p := writeLoadout(t, `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}], `+asrBlock+`}`)
	art, err := LoadASRArtifact(p)
	if err != nil {
		t.Fatal(err)
	}
	if art == nil {
		t.Fatal("the block was present and was not carried")
	}
	if art.Model.Path != "/x/ggml-large-v3-turbo.bin" {
		t.Errorf("model.path = %q, want /x/ggml-large-v3-turbo.bin", art.Model.Path)
	}
	if art.Model.SHA256 != "ee" {
		t.Errorf("model.sha256 = %q, want ee", art.Model.SHA256)
	}
}

// A PIN WITH A BLANK DIGEST ATTESTS NOTHING (docs/04 #6) — dropped independently for path and
// sha256 so the refusal cannot be satisfied by checking only one field, mirroring
// TestIncompleteEntailBlockIsRefusedFieldByField.
func TestIncompleteASRBlockIsRefusedFieldByField(t *testing.T) {
	for _, drop := range []struct{ from, to, name string }{
		{`"path": "/x/ggml-large-v3-turbo.bin"`, `"path": ""`, "model.path"},
		{`"sha256": "ee"`, `"sha256": ""`, "model.sha256"},
	} {
		body := `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}], ` + asrBlock + `}`
		mutated := replaceOnce(body, drop.from, drop.to)
		if mutated == body {
			t.Fatalf("%s: substitution %q not found in fixture", drop.name, drop.from)
		}
		p := writeLoadout(t, mutated)
		if _, err := LoadASRArtifact(p); err == nil {
			t.Errorf("%s blank: expected a refusal, got nil error", drop.name)
		}
	}
}

func replaceOnce(s, old, new string) string {
	i := indexOfSubstr(s, old)
	if i < 0 {
		return s
	}
	return s[:i] + new + s[i+len(old):]
}

func indexOfSubstr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// WrongDigestRefusedAtLoad is the carryover named explicitly in the phase-4 brief ("an automated
// test for services/inference.LoadASRArtifact"): a wrong-digest ASR model file must be refused
// at load. internal/gate/gate_voice_test.go's TestGateVOX5 already exercises voice.LoadPinnedModel
// directly with a real file; this is the loadout-parsing half — LoadASRArtifact itself carries
// whatever digest the document says, correct or not, and the refusal happens downstream in
// voice.LoadPinnedModel. What this test actually proves is that LoadASRArtifact faithfully
// carries a digest through UNCHANGED, which is the precondition for that downstream refusal to
// ever see the real pinned value rather than something this function silently altered.
func TestASRBlockDigestCarriedUnaltered(t *testing.T) {
	const wrongDigest = "0000000000000000000000000000000000000000000000000000000000000000"
	body := `{"entries":[{"name":"m","ollama_tag":"t:1","digest":"d"}], "asr": { "model": { "path": "/x/model.bin", "sha256": "` + wrongDigest + `" } }}`
	p := writeLoadout(t, body)
	art, err := LoadASRArtifact(p)
	if err != nil {
		t.Fatal(err)
	}
	if art.Model.SHA256 != wrongDigest {
		t.Fatalf("LoadASRArtifact altered the pinned digest: got %q, want %q", art.Model.SHA256, wrongDigest)
	}
}
