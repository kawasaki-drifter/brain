package inference

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLoadout(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "loadout.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadManifest_MapsTagToEntryName(t *testing.T) {
	p := writeLoadout(t, `{"entries":[{"name":"reason-model","ollama_tag":"olmo3-instruct:7b","capability":"reason","tier":"T1","origin":"AI2","license":"Apache-2.0","digest":"abc123","engine":"gguf","priority":1}]}`)
	m, err := LoadManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(m.Entries))
	}
	e := m.Entries[0]
	// The served identity — what open() resolves and producer.model records — is the TAG, not the nickname.
	if e.Name != "olmo3-instruct:7b" {
		t.Fatalf("Entry.Name = %q, want the ollama_tag %q (producer.model must carry the served identity)", e.Name, "olmo3-instruct:7b")
	}
	if e.Digest != "abc123" || e.Capability != "reason" || e.Tier != "T1" {
		t.Fatalf("entry fields not mapped: %+v", e)
	}
}

func TestLoadManifest_RefusesEmptyAndBlankTag(t *testing.T) {
	if _, err := LoadManifest(writeLoadout(t, `{"entries":[]}`)); err == nil {
		t.Fatal("empty loadout accepted — verifying nothing is not verification (docs/04 #6)")
	}
	if _, err := LoadManifest(writeLoadout(t, `{"entries":[{"name":"x","capability":"reason","tier":"T1","digest":"d"}]}`)); err == nil {
		t.Fatal("entry with no ollama_tag accepted — a blank tag attests nothing")
	}
	if _, err := LoadManifest(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Fatal("missing loadout file accepted")
	}
}

func TestExtractJSONObject(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"claims":[]}`, `{"claims":[]}`},
		{"```json\n{\"claims\":[{\"text\":\"a\"}]}\n```", `{"claims":[{"text":"a"}]}`},
		{`sure! {"claims":[]} hope that helps`, `{"claims":[]}`},
		{`{"text":"a brace } inside a string"}`, `{"text":"a brace } inside a string"}`},
	}
	for _, c := range cases {
		if got := extractJSONObject(c.in); got != c.want {
			t.Errorf("extractJSONObject(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
