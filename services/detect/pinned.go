// Package detect is the product-side client for the video lane's RF-DETR detector. It manages
// the out-of-process cmd/rfdetr helper (the only binary that dlopens the native ONNX Runtime
// library, via the vendored onnxruntime-purego) and speaks a small framed protocol to it over
// stdin/stdout: a JSON header line per frame, followed immediately by that frame's raw RGB24
// bytes — JSON alone for a 1920x1080 frame would be a multi-megabyte base64 blob per call, so only
// the reply (a handful of small boxes) is JSON; the frame itself is not reencoded to cross the
// pipe. The product owns the tracking/geo-registration decision; this client only relays the
// model's boxes (phase-4 brief item 4).
package detect

import (
	"crypto/sha256"
	"encoding/hex"
	"io"

	"brain/core/artefact"
)

// Pinned is a detector artifact path with its expected content digest (sha256 hex) from the
// signed loadout — the same shape services/entail.Pinned uses, kept as its own type here (not
// imported from entail) for the same reason entail and rerank each keep their own: it is a
// one-package-wide convention, not a shared dependency.
type Pinned struct {
	Path   string
	SHA256 string
}

// sha256NoFollow streams the file's content through sha256 without following a symlink at the
// final path element, so the digest is of the regular file itself and not of whatever a planted
// link reaches (mirrors services/entail's own helper of the same name).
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
