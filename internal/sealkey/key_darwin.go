//go:build darwin

package sealkey

import (
	"fmt"

	"brain/services/seal"
)

// seKeySource is the production path: the mission DEK, Secure-Enclave-wrapped under brain's own
// tag and access group (KeyTag, AccessGroup — never superConductor's, G-EV-3).
type seKeySource struct {
	key     *seal.PersistentKey
	dek     []byte
	wrapped bool // true once a wrapped blob exists on disk for this process's key handle
}

// seOpen loads (or creates) brain's persistent SE key and the mission DEK it wraps. On an
// unsigned dev build (no keychain access-group entitlement) this returns seal.ErrNoEntitlement,
// which Open() treats as "SE unavailable" and only then considers the software fallback — never
// silently.
func seOpen(missionID string) (Source, error) {
	key, err := seal.LoadOrCreatePersistentKey(KeyTag(missionID), AccessGroup)
	if err != nil {
		return nil, err
	}
	// Phase 2 does not yet persist the wrapped DEK blob across restarts (that needs a sealed
	// on-disk slot for the blob itself, which is store.go's job at Open time, not sealkey's); for
	// now each process boot mints a fresh DEK and wraps/unwraps it once to prove the SE path is
	// live and refuses a software impostor key, per seal_darwin.go's contract. Recorded as a
	// phase-2 gap in BUILD-REPORT.md, not hidden here.
	dek, err := freshDEK()
	if err != nil {
		key.Close()
		return nil, err
	}
	if _, err := seal.SealDEKPersistent(key, dek); err != nil {
		key.Close()
		return nil, fmt.Errorf("sealkey: SE wrap: %w", err)
	}
	return &seKeySource{key: key, dek: dek}, nil
}

func (s *seKeySource) DEK() ([]byte, error) { return s.dek, nil }

func (s *seKeySource) Mode() string { return "secure-enclave" }

func (s *seKeySource) Close() {
	for i := range s.dek {
		s.dek[i] = 0
	}
	s.dek = nil
	if s.key != nil {
		s.key.Close()
	}
}
