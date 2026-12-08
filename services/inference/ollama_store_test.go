package inference

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"brain/services/router"
)

// writeModel plants a fake Ollama model in a store root: a manifest under
// manifests/registry.ollama.ai/library/<name>/<tag> naming a params layer and a model layer, each
// blob present on disk. Returns the MANIFEST digest (hex, no prefix) — the artefact identity
// provisioning attests as Entry.Digest (§2.3 DECISION 2026-07-23: the pin is the manifest, the Merkle
// root over every blob digest; Open yields the manifest bytes and router.Serve hashes them to this).
func writeModel(t *testing.T, root, name, tag string, weights []byte) string {
	t.Helper()
	sum := sha256.Sum256(weights)
	digest := hex.EncodeToString(sum[:])

	blobs := filepath.Join(root, "blobs")
	if err := os.MkdirAll(blobs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blobs, "sha256-"+digest), weights, 0o644); err != nil {
		t.Fatal(err)
	}
	// The manifest also names a params layer (sha256:deadbeef); write its blob too so the §2.3
	// Available (every named blob present on disk) is satisfied. Its bytes need not hash to the
	// stated digest — Available is presence/parse only, never a content hash.
	if err := os.WriteFile(filepath.Join(blobs, "sha256-deadbeef"), []byte("params"), 0o644); err != nil {
		t.Fatal(err)
	}

	mdir := filepath.Join(root, "manifests", "registry.ollama.ai", "library", name)
	if err := os.MkdirAll(mdir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"layers": []map[string]any{
			{"mediaType": "application/vnd.ollama.image.params", "digest": "sha256:deadbeef", "size": 3},
			{"mediaType": "application/vnd.ollama.image.model", "digest": "sha256:" + digest, "size": len(weights)},
		},
	}
	b, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(mdir, tag), b, 0o644); err != nil {
		t.Fatal(err)
	}
	manSum := sha256.Sum256(b)
	return hex.EncodeToString(manSum[:]) // the manifest digest = the attested artefact identity
}

func TestOllamaStore_OpenYieldsManifestIdentity(t *testing.T) {
	root := t.TempDir()
	weights := []byte("genuine-olmo-weights")
	manDigest := writeModel(t, root, "olmo3-instruct", "7b", weights)

	store := &OllamaStore{root: root}
	if !store.Available("olmo3-instruct:7b") {
		t.Fatal("Available=false for a resolvable tag")
	}
	rc, err := store.Open("olmo3-instruct:7b")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	if len(got) == 0 {
		t.Fatal("Open yielded no bytes")
	}

	// §2.3 generalised: Open yields the manifest bytes — the artefact identity, a Merkle root over every
	// blob digest. Their sha256 is what router.Serve recomputes and compares to the attested manifest
	// digest, so it MUST equal what writeModel pinned. (For an MLX artefact with no model layer this is
	// the same path — that is the 23STORE-F1 F2 fix: whatever is Available is Openable.)
	sum := sha256.Sum256(got)
	if hex.EncodeToString(sum[:]) != manDigest {
		t.Fatal("opened bytes do not hash to the attested manifest digest")
	}
}

// The §2.3 property at unit level: attest a genuine digest, then repoint the tag at DIFFERENT weights
// (the `ollama cp` swap) and confirm router.Serve — over this store's real open — REFUSES. This is the
// bite: without the digest check it would serve the foreign blob.
func TestOllamaStore_SwapRefusedByServe(t *testing.T) {
	root := t.TempDir()
	genuineDigest := writeModel(t, root, "olmo3-instruct", "7b", []byte("genuine-olmo-weights"))
	store := &OllamaStore{root: root}

	manifest := router.Manifest{Entries: []router.Entry{{
		Name: "olmo3-instruct:7b", Capability: router.Reason, Tier: router.T1,
		Origin: "AI2", License: "Apache-2.0", Digest: genuineDigest, Priority: 1,
	}}}
	rtr, err := router.New(manifest, store.Available, store.Open)
	if err != nil {
		t.Fatal(err)
	}

	// Honest artefact serves.
	if _, err := rtr.Serve(context.Background(), router.Reason, "unclassified"); err != nil {
		t.Fatalf("genuine model refused: %v", err)
	}

	// Swap: rewrite the tag's manifest to point at foreign weights (a new blob) — attested digest unchanged.
	writeModel(t, root, "olmo3-instruct", "7b", []byte("foreign-llama-guard-weights"))
	if _, err := rtr.Serve(context.Background(), router.Reason, "unclassified"); err == nil {
		t.Fatal("Serve accepted a tag whose weights were swapped under it — §2.3 binding is cosmetic")
	}
}

func TestOllamaStore_FailsClosedOnMissing(t *testing.T) {
	store := &OllamaStore{root: t.TempDir()}
	if store.Available("nope:latest") {
		t.Fatal("Available=true for a tag with no manifest — must fail closed (docs/04 #13)")
	}
	if _, err := store.Open("nope:latest"); err == nil {
		t.Fatal("Open succeeded for a tag with no manifest")
	}

	// A manifest that NAMES a blob absent from disk fails Available closed (presence check, §2.3) —
	// note this is format-agnostic: it does NOT ask for a model layer (an MLX manifest has none and is
	// valid), it asks that every NAMED blob be present. Here the single tensor blob is absent.
	root := t.TempDir()
	mdir := filepath.Join(root, "manifests", "registry.ollama.ai", "library", "bad")
	_ = os.MkdirAll(mdir, 0o755)
	// The named shard is a WELL-FORMED content address that was simply never written — absence, which
	// is what this case is about. It used to read `sha256:absent`, which 24SEC-2's shape check now
	// refuses at loadManifest for being non-hex; that would have made this case pass for the wrong
	// reason (refused as malformed, never reaching the presence check it exists to exercise).
	_ = os.WriteFile(filepath.Join(mdir, "latest"), []byte(`{"layers":[{"mediaType":"application/vnd.ollama.image.tensor","digest":"sha256:1111111111111111111111111111111111111111111111111111111111111111"}]}`), 0o644)
	s2 := &OllamaStore{root: root}
	if s2.Available("bad:latest") {
		t.Fatal("Available=true for a manifest naming an absent blob")
	}
	// Open, by contrast, yields the artefact IDENTITY (the manifest parses and names ≥1 blob), so it
	// SUCCEEDS here even though a blob is absent — presence is Available's job, blob content is
	// VerifyArtefact's load-time job. router.Serve verifies the manifest identity; the absent weights
	// then surface honestly at load, never as a fabricated stream.
	if _, err := s2.Open("bad:latest"); err != nil {
		t.Fatalf("Open should yield the manifest identity even with an absent blob: %v", err)
	}
}

func TestParseTag(t *testing.T) {
	cases := []struct{ in, reg, ns, name, ver string }{
		{"olmo3-instruct:7b", "registry.ollama.ai", "library", "olmo3-instruct", "7b"},
		{"olmo3-instruct", "registry.ollama.ai", "library", "olmo3-instruct", "latest"},
		{"sc-live-reason:probe", "registry.ollama.ai", "library", "sc-live-reason", "probe"},
		{"myns/mymodel:v2", "registry.ollama.ai", "myns", "mymodel", "v2"},
		{"reg.example.com/team/mdl:tag", "reg.example.com", "team", "mdl", "tag"},
	}
	for _, c := range cases {
		reg, ns, name, ver := parseTag(c.in)
		if reg != c.reg || ns != c.ns || name != c.name || ver != c.ver {
			t.Errorf("parseTag(%q) = %q/%q/%q/%q, want %q/%q/%q/%q",
				c.in, reg, ns, name, ver, c.reg, c.ns, c.name, c.ver)
		}
	}
}
