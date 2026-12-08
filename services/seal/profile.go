//go:build darwin

package seal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrNoProfile means no embedded provisioning profile was found — the normal state for an unsigned dev
// binary (which has no profile to expire), NOT an error condition to surface loudly.
var ErrNoProfile = errors.New("l23seal: no embedded provisioning profile (unbundled/dev)")

// ParseProfileExpiry extracts the ExpirationDate from a .provisionprofile blob. The profile is a CMS blob
// with a PLAINTEXT plist payload; we read only the expiry and do NOT validate the CMS signature — AMFI does
// that at launch. This is an OBSERVABILITY read, to warn before an expired-profile SIGKILL (the silent
// brick), never a security check.
func ParseProfileExpiry(blob []byte) (time.Time, error) {
	s := string(blob)
	i := strings.Index(s, "<key>ExpirationDate</key>")
	if i < 0 {
		return time.Time{}, errors.New("profile: no ExpirationDate key")
	}
	rest := s[i:]
	o := strings.Index(rest, "<date>")
	c := strings.Index(rest, "</date>")
	if o < 0 || c < 0 || c < o {
		return time.Time{}, errors.New("profile: malformed ExpirationDate element")
	}
	dateStr := strings.TrimSpace(rest[o+len("<date>") : c])
	t, err := time.Parse(time.RFC3339, dateStr)
	if err != nil {
		return time.Time{}, fmt.Errorf("profile: unparseable ExpirationDate %q: %w", dateStr, err)
	}
	return t, nil
}

// ProvisioningProfileExpiry locates the embedded profile (Contents/embedded.provisionprofile, relative to
// this executable) and returns its expiry. ErrNoProfile means there is no profile — the dev case, handled
// quietly by the caller. Any other error means a profile exists but could not be read/parsed.
func ProvisioningProfileExpiry() (time.Time, error) {
	exe, err := os.Executable()
	if err != nil {
		return time.Time{}, err
	}
	// .../Contents/MacOS/<exe>  ->  .../Contents/embedded.provisionprofile
	path := filepath.Join(filepath.Dir(exe), "..", "embedded.provisionprofile")
	blob, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return time.Time{}, ErrNoProfile
		}
		return time.Time{}, err
	}
	return ParseProfileExpiry(blob)
}

// ProfileStatus classifies a profile's expiry for the operator-facing warning.
type ProfileStatus int

const (
	ProfileValid ProfileStatus = iota
	ProfileNearExpiry
	ProfileExpired
)

// ClassifyProfileExpiry reports whether a profile is expired, within warnWindow of expiry, or valid. It is
// the ops signal that turns a silent expired-profile brick into an advance warning: near-expiry gives the
// operator time to re-provision an air-gapped box before SE custody fails.
func ClassifyProfileExpiry(expiry, now time.Time, warnWindow time.Duration) ProfileStatus {
	if !expiry.After(now) {
		return ProfileExpired
	}
	if expiry.Sub(now) <= warnWindow {
		return ProfileNearExpiry
	}
	return ProfileValid
}
