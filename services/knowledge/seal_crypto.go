package knowledge

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
	"sync"

	"golang.org/x/sys/unix"
)

// MissionKey is the per-mission data-encryption key. Its raw bytes live in LOCKED,
// GUARDED memory: a heap buffer that is mlock'd (never paged to swap), used only by
// pointer (so the raw key is not copied onto stacks / into maps / return values), and
// zeroed + munlock'd on destroy. Zeroize destroys this key — crypto-shred, NOT
// overwrite-erasure (architecture §6).
//
// HONEST LIMITS (the reason the SPEC uses the Secure Enclave): even with a guarded
// buffer, AES key-expansion (crypto/aes) copies the key into a round-key schedule for
// the life of a cipher object, so transient copies exist during encrypt/decrypt that
// this cannot mlock. Locked-memory custody closes the big holes (swap, long-lived heap
// copies, best-effort GC leftovers) but is NOT SE-grade. Full custody — key generated
// in and never leaving the Secure Enclave, provable destruction — needs code-signing
// + entitlements and is Phase 10. This is the honest interim.
type MissionKey struct {
	mu     sync.Mutex
	buf    []byte // 32 bytes; nil once destroyed
	locked bool   // whether mlock succeeded (best-effort)
}

const keyLen = 32 // AES-256

// missionKeyFromRaw builds a guarded (mlock'd) key from an ALREADY-DERIVED 32-byte DEK — the SE-wrapped
// custody path (Phase 10, G2): at mission open the wrapped DEK is unwrapped VIA the Secure Enclave and
// the raw DEK handed here to be held mlock'd in RAM for the mission (exactly as the DEK is held today).
// The caller MUST scrub its copy of `raw` after this returns; this makes an mlock'd copy and does not
// retain the caller's slice. This takes the DEK bytes directly (the DEK is generated once and wrapped, not derived).
func missionKeyFromRaw(raw []byte) (*MissionKey, error) {
	if len(raw) != keyLen {
		return nil, fmt.Errorf("mission DEK must be %d bytes, got %d", keyLen, len(raw))
	}
	buf := make([]byte, keyLen)
	copy(buf, raw)
	k := &MissionKey{buf: buf}
	if err := unix.Mlock(buf); err == nil {
		k.locked = true
	}
	return k, nil
}

// use runs fn with the raw key bytes without exposing or copying them out. Fails if
// the key has been destroyed.
func (k *MissionKey) use(fn func(key []byte) error) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.buf == nil {
		return fmt.Errorf("mission key destroyed")
	}
	return fn(k.buf)
}

// destroy zeroes and unlocks the key buffer. Best-effort: it scrubs the buffer it
// holds and munlocks it; it cannot reach transient AES key-schedule copies.
func (k *MissionKey) destroy() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.buf == nil {
		return
	}
	for i := range k.buf {
		k.buf[i] = 0
	}
	if k.locked {
		_ = unix.Munlock(k.buf)
	}
	k.buf = nil
}

// Encrypt seals plaintext under the mission key with AES-256-GCM (authenticated). The
// random nonce is prepended.
func Encrypt(key *MissionKey, plaintext []byte) ([]byte, error) {
	var out []byte
	err := key.use(func(kb []byte) error {
		block, err := aes.NewCipher(kb)
		if err != nil {
			return err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return err
		}
		nonce := make([]byte, gcm.NonceSize())
		if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
			return err
		}
		out = gcm.Seal(nonce, nonce, plaintext, nil)
		return nil
	})
	return out, err
}

// Decrypt opens ciphertext sealed by Encrypt. GCM authentication fails for the wrong
// or destroyed key — so once the mission key is destroyed the ciphertext is
// unrecoverable, which makes crypto-shred provable.
func Decrypt(key *MissionKey, ciphertext []byte) ([]byte, error) {
	var out []byte
	err := key.use(func(kb []byte) error {
		block, err := aes.NewCipher(kb)
		if err != nil {
			return err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return err
		}
		if len(ciphertext) < gcm.NonceSize() {
			return fmt.Errorf("ciphertext too short")
		}
		nonce, sealed := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
		pt, err := gcm.Open(nil, nonce, sealed, nil)
		if err != nil {
			return err
		}
		out = pt
		return nil
	})
	return out, err
}
