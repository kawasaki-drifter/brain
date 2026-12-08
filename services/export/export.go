// Package export is L3.6: exporting one finished envelope to local media as a classified, tamper-
// evident artifact set (docs/02-DELIVERABLES.md L3.6; docs/design/L2.7-L3.6-classification-export.md;
// gates/L3.6/CONTRACT.md §2, the frozen signatures this file implements).
//
// It invents no policy: it SEQUENCES two already-accepted seams, the same discipline
// services/operator.Shell uses for Zeroize/EngageOpAccess (S.4) —
//
//   - core/auth.Verify — Export is its OWN domain-separated gate (auth.Export); a grant signed for
//     Zeroize or OpAccess does not verify against it, because the gate is part of the signed bytes.
//   - services/classification — the banner Shell.Export is handed is Scheme.Max's own derivation
//     (gates/L2.7), never re-decided here.
//
// The confirm boundary is gate-match AND verify AND envelope-binding, exactly as CONTRACT.md §2 freezes
// it: an unauthorised Export must leave render/write/record UNRUN, observed via the injected RenderFunc/
// RecordFunc, never inferred from "Confirm() returned nil" (docs/04 #14).
//
// services/, so this package may depend on core/auth and api/envelope (core/** may not depend back on
// services/**, docs/05 §1).
package export

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"brain/api/envelope"
	"brain/core/auth"
	"brain/services/classification"
)

// ErrNetworkDestination is returned when a path is shaped like a network resource (CONTRACT.md §2) —
// named so a caller (the export verb handler) can tell "not local media" apart from any other
// construction failure.
var ErrNetworkDestination = errors.New("export: destination is not local media")

// Destination is a validated export target (E2: local media only). The live statfs/mount-table check
// that a path CLAIMING to be local truly is not a disguised, already-mounted network share is explicitly
// NOT covered here (H-L36-live-mount, CONTRACT.md §2/§6) — this is the string-shape refusal only.
type Destination struct {
	path string
}

// NewLocalDestination refuses any path shaped like a network resource — a URL (has a scheme), a UNC
// path (leading "\\" or "//"), a conventional network-automount prefix ("/net/…"), or a relative path
// — and accepts a plain absolute local filesystem path (CONTRACT.md §2). A directory and a path nested
// under one are accepted alike: the appliance does not distinguish a mounted removable volume from a
// plain directory by anything other than "resolves to a local mount" (same reasoning, no live check).
func NewLocalDestination(path string) (Destination, error) {
	if path == "" {
		return Destination{}, ErrNetworkDestination
	}
	// UNC shapes: checked before url.Parse because a leading "//" parses as a scheme-less URL whose
	// Opaque/Host would otherwise need a second code path to notice.
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") {
		return Destination{}, ErrNetworkDestination
	}
	if u, err := url.Parse(path); err == nil && u.Scheme != "" {
		return Destination{}, ErrNetworkDestination
	}
	if !filepath.IsAbs(path) {
		return Destination{}, ErrNetworkDestination
	}
	if path == "/net" || strings.HasPrefix(path, "/net/") {
		return Destination{}, ErrNetworkDestination
	}
	return Destination{path: path}, nil
}

// Confirm is E1's authorisation: a completed hold-to-confirm gesture AND a verified operator grant for
// the auth.Export gate, bound to the exported envelope's id (CONTRACT.md §2).
type Confirm struct {
	Held  bool
	Grant auth.Grant
	Sig   []byte
}

// Artifact is one export's three forms (docs/design L3.6: PDF/A primary, signed JSON sidecar, optional
// Markdown). SidecarHash is bound into the rendered PDF's own provenance block (E6) — computed from
// Sidecar by the renderer, not supplied independently, so the two cannot be assembled out of agreement.
type Artifact struct {
	PDF         []byte
	Sidecar     []byte
	Markdown    []byte // optional; nil when not requested
	SidecarHash [32]byte
}

// RenderFunc produces an Artifact for one finished envelope at the given classification banner (E3/E4/
// E6/E9, CONTRACT.md §2). H-L36-home: the concrete renderer's byte layout is not specified here.
type RenderFunc func(e envelope.Envelope, banner classification.Mark) (Artifact, error)

// RecordFunc appends ONE append-only record event per artifact (E7): operator identity, envelope id,
// artifact hashes, destination, timestamp.
type RecordFunc func(operatorID, envelopeID string, pdfHash, sidecarHash [32]byte, dest Destination) error

// ErrNotHeld is returned when Confirm.Held is false — no completed hold-to-confirm gesture.
var ErrNotHeld = errors.New("export: confirm was not held")

// ErrEnvelopeMismatch is returned when the grant's Payload is bound to a different envelope id than
// the one Export was asked to export (CONTRACT.md §2: "Grant.Payload == []byte(e.ID)").
var ErrEnvelopeMismatch = errors.New("export: grant is bound to a different envelope")

// Shell sequences render, write-to-destination and record behind Confirm — exactly as
// services/operator.Shell sequences shred behind Confirm (S.4): an unauthorised Export must leave
// render/write/record UNRUN, observed via the injected funcs.
type Shell struct {
	operatorPub []byte
	render      RenderFunc
	record      RecordFunc
}

// NewShell composes the surface over the operator's public key and the injected render/record effects
// (observed, never inferred — docs/04 #14). The private half of operatorPub is SE-held in production
// (LIVE, H-L36-home carve-out, CONTRACT.md §3).
func NewShell(operatorPub []byte, render RenderFunc, record RecordFunc) *Shell {
	return &Shell{operatorPub: operatorPub, render: render, record: record}
}

// operatorID derives a stable, non-empty per-shell identity from operatorPub for RecordFunc
// (H-L36-operator-id-derivation, gates/L3.6/CONTRACT.md §7: no frozen derivation, gated only for
// non-emptiness and per-shell stability). Hex-encoding the public key is deterministic and trivially
// stable for the life of one Shell, which is all the gate asks.
func (s *Shell) operatorID() string {
	return hex.EncodeToString(s.operatorPub)
}

// authorize is the confirm boundary (E1/E5): held AND gate-match AND verify AND bound to THIS
// envelope. Gate-match is checked before Verify, same order services/operator.Shell.authorize uses —
// a cross-gate replay (a valid Zeroize/OpAccess signature) is rejected without even reaching Verify.
func (s *Shell) authorize(e envelope.Envelope, c Confirm) error {
	if !c.Held {
		return ErrNotHeld
	}
	if c.Grant.Gate != auth.Export {
		return auth.ErrBadSignature
	}
	if err := auth.Verify(s.operatorPub, c.Grant, c.Sig); err != nil {
		return err
	}
	if string(c.Grant.Payload) != e.ID {
		return ErrEnvelopeMismatch
	}
	return nil
}

// Export runs ONLY IF c authorises exporting EXACTLY e (CONTRACT.md §2). On success: render() ran
// exactly once, the three forms were written under dest, record() ran exactly once with the hashes
// Shell computed from the bytes render() actually returned. On ANY refusal: render/write/record did
// NOT run.
func (s *Shell) Export(e envelope.Envelope, banner classification.Mark, dest Destination, c Confirm) (Artifact, error) {
	if err := s.authorize(e, c); err != nil {
		return Artifact{}, err
	}
	a, err := s.render(e, banner)
	if err != nil {
		return Artifact{}, fmt.Errorf("export: render: %w", err)
	}
	if err := writeArtifact(dest, e.ID, a); err != nil {
		return Artifact{}, fmt.Errorf("export: write: %w", err)
	}
	pdfHash := sha256.Sum256(a.PDF)
	if err := s.record(s.operatorID(), e.ID, pdfHash, a.SidecarHash, dest); err != nil {
		removeArtifact(artifactPaths(dest, e.ID, a))
		return Artifact{}, fmt.Errorf("export: record: %w", err)
	}
	return a, nil
}

// artifactPaths names the on-disk paths writeArtifact uses for one envelope's forms (E7b: the single
// source of truth for both the writer and the rollback below, so they cannot drift apart).
func artifactPaths(dest Destination, envelopeID string, a Artifact) []string {
	paths := []string{
		filepath.Join(dest.path, envelopeID+".pdf"),
		filepath.Join(dest.path, envelopeID+".sidecar.json"),
	}
	if len(a.Markdown) > 0 {
		paths = append(paths, filepath.Join(dest.path, envelopeID+".md"))
	}
	return paths
}

// removeArtifact best-effort removes already-written forms; a path never written is already absent and
// os.Remove's error for that case is not actionable here (E7b rollback, see Export/writeArtifact).
func removeArtifact(paths []string) {
	for _, p := range paths {
		os.Remove(p)
	}
}

// writeArtifact writes the three forms under dest, named by envelope id. dest.path is treated as a
// directory (every CONTRACT-named use passes a directory or a mounted-volume stand-in, never a file
// path) and created if it does not already exist — MkdirAll on an existing directory is a no-op.
//
// E7b: a failure partway through must not leave an earlier form on disk with no corresponding record —
// any form already written in THIS call is rolled back before returning the error.
func writeArtifact(dest Destination, envelopeID string, a Artifact) error {
	if err := os.MkdirAll(dest.path, 0o755); err != nil {
		return err
	}
	var written []string
	pdfPath := filepath.Join(dest.path, envelopeID+".pdf")
	if err := os.WriteFile(pdfPath, a.PDF, 0o644); err != nil {
		removeArtifact(written)
		return err
	}
	written = append(written, pdfPath)
	sidecarPath := filepath.Join(dest.path, envelopeID+".sidecar.json")
	if err := os.WriteFile(sidecarPath, a.Sidecar, 0o644); err != nil {
		removeArtifact(written)
		return err
	}
	written = append(written, sidecarPath)
	if len(a.Markdown) > 0 {
		mdPath := filepath.Join(dest.path, envelopeID+".md")
		if err := os.WriteFile(mdPath, a.Markdown, 0o644); err != nil {
			removeArtifact(written)
			return err
		}
	}
	return nil
}
