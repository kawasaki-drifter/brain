// Package canary — a minimal sealed-at-rest store whose invariant the L2.3 whole-volume canary scan checks:
// EVERYTHING persisted is ciphertext under a DEK; plaintext exists only in memory while the DEK is live.
// Zeroize = destroy the DEK (crypto-shred). After zeroize, no plaintext canary survives anywhere on the
// volume — proven by search, not by reasoning (docs/02 L2.3 gate 2).
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

// SealedStore holds a DEK in memory and writes ONLY ciphertext to disk. This models the property the real
// services/knowledge wiring must satisfy: the SQLite DB, its WAL, journal, and any temp/scratch must never
// contain plaintext at rest — everything goes through Put/Get which seal/unseal.
type SealedStore struct {
	dir string
	dek []byte // 32-byte AES key; nil after Zeroize (crypto-shred)
}

func NewSealedStore(dir string) (*SealedStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return nil, err
	}
	return &SealedStore{dir: dir, dek: dek}, nil
}

var errShredded = errors.New("canary: store zeroized (DEK destroyed) — no plaintext recoverable")

func (s *SealedStore) seal(plain []byte) ([]byte, error) {
	if s.dek == nil {
		return nil, errShredded
	}
	blk, err := aes.NewCipher(s.dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

// Put writes value under name — CIPHERTEXT ONLY reaches the disk. Mirrors the WAL trap: even the
// "durability" file (name+".wal") is written sealed, not plaintext.
func (s *SealedStore) Put(name string, plain []byte) error {
	ct, err := s.seal(plain)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, name+".db"), ct, 0o600); err != nil {
		return err
	}
	// a second sealed file to model the WAL/journal — MUST also be ciphertext
	wal, err := s.seal(plain)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, name+".db-wal"), wal, 0o600)
}

// Zeroize crypto-shreds: destroys the DEK. Nothing on disk changes — but nothing on disk is readable,
// and (the gate's point) nothing on disk was ever plaintext.
func (s *SealedStore) Zeroize() {
	for i := range s.dek {
		s.dek[i] = 0
	}
	s.dek = nil
}
