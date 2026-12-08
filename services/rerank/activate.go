package rerank

import (
	"crypto/sha256"
	"encoding/hex"
	"io"

	"brain/core/artefact"
	"brain/services/knowledge"
)

// Pinned is a rerank artifact path with its expected content digest (sha256 hex) from the signed
// loadout — identical shape to services/entail's Pinned, duplicated for the same reason that type is not
// shared (each specialist's package is a self-contained unit gates/durable-channel's census can reason
// about independently).
type Pinned struct {
	Path   string
	SHA256 string
}

// Activate is the ATTESTED activation, mirroring services/entail's Activate exactly: verifies each rerank
// artifact's CONTENT against its pinned sha256 (no symlink following) and ONLY if all four match
// constructs the client and installs it as the funnel's reranker (knowledge.UseReranker). Any mismatch or
// read error returns WITHOUT activating — the caller decides whether that means the funnel runs unreranked
// (the interim posture: rerank is additive quality, not a trust-path component the way the veto is) or
// refuses to serve.
func Activate(rerankBin, ortLib, model, tokenizer Pinned) error {
	client, err := NewClient(rerankBin, ortLib, model, tokenizer)
	if err != nil {
		return err
	}
	knowledge.UseReranker(client)
	return nil
}

// sha256NoFollow — identical to services/entail's own, duplicated for the same reason.
func sha256NoFollow(path string) (string, error) {
	f, _, err := artefact.OpenRegularNoFollow(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
