//go:build !darwin

package sealkey

import "errors"

// seOpen has no implementation off darwin (Secure Enclave is Apple Silicon only, CLAUDE.md: "The
// M5 Pro"). Open() falls back to the software key only when explicitly requested.
func seOpen(missionID string) (Source, error) {
	return nil, errors.New("sealkey: Secure Enclave custody is darwin-only")
}
