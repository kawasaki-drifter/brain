package inference

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// This file is the READ-ONLY, display side of the artefact binding: what the engine says about itself, for
// the System surface's inventory (GET /v1/inventory). It adds no client and no endpoint resolution — both
// methods ride the binding's ONE client (never proxied, never following a redirect) to the binding's ONE
// root, which is the engine that answers the verbs. Nothing here gates or refuses anything: a question the
// engine does not answer is reported as "not established", never as a failure of the appliance.

// apiVersionMax bounds the engine's answer to "what version are you". A real answer is under 40 bytes.
const apiVersionMax = 4 << 10

// engineVersionAsk bounds the version question on its own clock. The System surface asks it when the
// operator opens the page; a dead engine must cost that page seconds, not engineAskTimeout.
const engineVersionAsk = 3 * time.Second

// engineVersionShape is the ONLY form of host-chosen text EngineVersion returns: a short token that starts
// with a digit and carries nothing but version punctuation. The value is drawn on the operator's glass, so
// the same rule heldByEngine states for a digest applies — a fixed, narrow alphabet is not a channel, and
// an engine that answers with prose gets "not established" instead of having its prose displayed.
var engineVersionShape = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,31}$`)

// EngineRoot is the engine root this binding was constructed against — configuration, the same string the
// appliance already logs at boot, not a byte any host sent.
func (b *ArtefactBinding) EngineRoot() string { return b.root }

// EngineVersion asks the engine for its own version (`GET /api/version`, the route the content guard
// already uses as its liveness probe). ok is false when the engine did not answer, answered non-200, or
// answered with anything that is not a version-shaped token.
func (b *ArtefactBinding) EngineVersion(ctx context.Context) (version string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, engineVersionAsk)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.root+"/api/version", nil)
	if err != nil {
		return "", false
	}
	resp, err := b.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path
	if err != nil {
		return "", false
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, apiVersionMax))
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var doc struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", false
	}
	v := strings.TrimSpace(doc.Version)
	if !engineVersionShape.MatchString(v) {
		return "", false
	}
	return v, true
}

// HeldDigest reports the manifest digest the engine holds under tag, as 64 lowercase hex characters — the
// same question, asked the same way, that EstablishAtEngine asks before every answer. ok is false for
// every failure; the reason is deliberately not returned, because the only caller displays the value and a
// reason composed around a host's reply is exactly what this package withholds everywhere else.
func (b *ArtefactBinding) HeldDigest(tag string) (digest string, ok bool) {
	d, err := b.heldByEngine(tag)
	if err != nil {
		return "", false
	}
	return d, true
}
