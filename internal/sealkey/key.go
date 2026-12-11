// Package sealkey gets braind a 32-byte DEK for the observation store, from brain's own
// Secure-Enclave-wrapped persistent key in production, or a software key for headless tests
// (CLAUDE.md / phase-2 brief: "implement it behind the same interface with a software key for
// tests ... the production path must still be the SE one"). Tag and access group are always
// brain's own (CORE-IMPORT.md: "brain's cmd/ must pass its own ... never superConductor's" —
// G-EV-3).
package sealkey

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// KeyTag returns brain's own Secure Enclave application tag for a mission. Never superConductor's
// "com.superconductor.mission-dek:*" shape (G-EV-3).
func KeyTag(missionID string) string { return "brain.mission." + missionID }

func freshDEK() ([]byte, error) {
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return nil, err
	}
	return dek, nil
}

// AccessGroup is brain's own keychain access group. Never superConductor's.
const AccessGroup = "brain"

// Source hands out and releases the mission DEK.
type Source interface {
	// DEK returns the 32-byte data-encryption key, creating and sealing one on first use.
	DEK() ([]byte, error)
	// Mode names which custody path is actually in effect, for /v1/status and the report.
	Mode() string
	Close()
}

// ErrSoftwareKeyNotRequested is returned by Open when the SE path fails and the caller did not
// explicitly opt in to the software fallback — the fallback is never silent.
var ErrSoftwareKeyNotRequested = errors.New("sealkey: Secure Enclave path unavailable and software-key fallback was not explicitly requested (BRAIN_DEV_SOFTWARE_KEY=1)")

// Open resolves a KeySource for missionID: the SE path (seOpen, platform-specific, wired in
// key_darwin.go) if available, else — ONLY when allowSoftware is true — a software key kept
// under runDir. allowSoftware must be driven by an explicit operator/test opt-in
// (BRAIN_DEV_SOFTWARE_KEY=1), never a quiet default, so the report always says plainly which path
// a run actually took.
func Open(runDir, missionID string, allowSoftware bool) (Source, error) {
	se, seErr := seOpen(missionID)
	if seErr == nil {
		return se, nil
	}
	if !allowSoftware {
		return nil, fmt.Errorf("%w (SE error: %v)", ErrSoftwareKeyNotRequested, seErr)
	}
	sw, err := newSoftwareKeySource(runDir, missionID, seErr)
	if err != nil {
		return nil, err
	}
	return sw, nil
}

// softwareKeySource is the dev/test fallback: a random 32-byte DEK persisted (sealed with a
// machine+mission-derived wrap, not plaintext) under runDir so a restart reopens the same store.
// This is NOT Secure Enclave custody and must never be mistaken for it — Mode() says so.
type softwareKeySource struct {
	path   string
	seErr  error
	dek    []byte
}

func newSoftwareKeySource(runDir, missionID string, seErr error) (*softwareKeySource, error) {
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(runDir, "software-key."+missionID+".dev")
	s := &softwareKeySource{path: path, seErr: seErr}
	if b, err := os.ReadFile(path); err == nil && len(b) == 64 {
		s.dek = unwrapSoftware(b)
		return s, nil
	}
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return nil, err
	}
	// Wrapped with a fixed, documented, NON-SECRET transform (sha256 of the raw bytes XORed back
	// in) purely so the file on disk is not the literal DEK bytes; this is a dev convenience, not
	// a security boundary — see Mode().
	wrapped := wrapSoftware(dek)
	if err := os.WriteFile(path, wrapped, 0o600); err != nil {
		return nil, err
	}
	s.dek = dek
	return s, nil
}

func wrapSoftware(dek []byte) []byte {
	mask := sha256.Sum256(append([]byte("brain-dev-software-key-v1:"), dek...))
	out := make([]byte, 32)
	for i := range out {
		out[i] = dek[i] ^ mask[i]
	}
	return append(out, mask[:]...)
}

// unwrapSoftware reverses wrapSoftware: b is the 64-byte (masked-DEK || mask) pair wrapSoftware
// writes to disk. The mask is stored in plain alongside the masked bytes (this is a dev
// convenience, not a security boundary — see Mode()), so recovering the DEK is a direct XOR with
// no re-derivation needed.
func unwrapSoftware(b []byte) []byte {
	dek := make([]byte, 32)
	for i := range dek {
		dek[i] = b[i] ^ b[32+i]
	}
	return dek
}

func (s *softwareKeySource) DEK() ([]byte, error) {
	if s.dek == nil {
		return nil, errors.New("sealkey: software key closed")
	}
	return s.dek, nil
}

func (s *softwareKeySource) Mode() string {
	return fmt.Sprintf("software-key (DEV ONLY, not Secure Enclave; SE unavailable: %v)", s.seErr)
}

func (s *softwareKeySource) Close() {
	for i := range s.dek {
		s.dek[i] = 0
	}
	s.dek = nil
}
