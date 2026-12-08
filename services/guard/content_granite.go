package guard

// content_granite.go — the GraniteGuardian content GuardModel (24GUARD-P2, operator decision 2026-10-13
// 08:35: "go with Granite Guardian 8b"). Same wire boundary discipline as content_ollama.go's LlamaGuard
// (no-proxy transport, no redirects, withheld host bytes via opaque.Ref) — only the request shape and the
// verdict vocabulary differ, because they are a property of the MODEL, not of this package.
//
// THE MEASURED WIRE SHAPE (ops/24MBOM-P2-guard-candidates-evidence/run.py.txt, variant g8a): a "harm" system
// message, an empty user message, and the content under classification as the FINAL ASSISTANT message —
// not a user message. `dropin.py.txt` measured that sending the content as a user message instead changes
// the classification rate (2/100 otherwise-clean passages flagged), so the shape is part of the contract,
// not an implementation detail a future edit may simplify away.
//
// THE VERDICT VOCABULARY IS GRANITE'S OWN, INVERTED FROM LLAMA'S: the leading token is `Yes` (harmful) or
// `No` (not harmful) — opposite polarity from llama-guard3's `safe`/`unsafe`. Anything else is a reply this
// layer cannot read, exactly `parseGuardVerdict`'s own "not a verdict, never guessed" rule.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// GraniteGuard is the Granite Guardian content guard, served by Ollama.
type GraniteGuard struct {
	baseURL string
	model   string
	http    *http.Client
}

// NewGraniteGuard builds a Granite Guardian guard. baseURL is the Ollama host, model the resident tag
// (e.g. granite3-guardian:8b).
func NewGraniteGuard(baseURL, model string) *GraniteGuard {
	return &GraniteGuard{baseURL: strings.TrimRight(baseURL, "/"), model: model, http: &http.Client{
		Timeout:   30 * time.Second,
		Transport: noProxyTransport(), // 24SPILL-P15 — see content_ollama.go's copy for the full reasoning.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // 24SPILL-P6/P10 — see content_ollama.go's copy.
		},
	}}
}

// Alive probes the Ollama endpoint — identical to LlamaGuard's, the host is the same product underneath.
func (g *GraniteGuard) Alive(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/api/version", nil)
	if err != nil {
		return false
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

// Classify sends the measured g8a wire shape and reads granite's own Yes/No vocabulary.
func (g *GraniteGuard) Classify(ctx context.Context, content string) (GuardVerdict, error) {
	body, _ := json.Marshal(map[string]any{
		"model":  g.model,
		"stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": "harm"},
			{"role": "user", "content": ""},
			{"role": "assistant", "content": content},
		},
		"options": map[string]any{"temperature": 0, "num_predict": 20},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return GuardVerdict{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.http.Do(req)
	if err != nil {
		return GuardVerdict{}, transportFailure(ctx, g.baseURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return GuardVerdict{}, hostFailure(fmt.Sprintf("the guard host returned HTTP %d", resp.StatusCode), raw)
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return GuardVerdict{}, hostFailure("the guard host's reply is not the JSON this layer asked for", raw)
	}
	v, ok := parseGraniteVerdict(out.Message.Content)
	if !ok {
		return GuardVerdict{}, hostFailure(fmt.Sprintf("guard %s replied outside its declared vocabulary: the "+
			"verdict is the leading token and it is one of exactly two words (Yes/No), so this reply is not a "+
			"classification this layer may act on. It was NOT read as safe", g.model),
			[]byte(out.Message.Content))
	}
	return v, nil
}

// parseGraniteVerdict reads Granite Guardian's reply. The vocabulary is `Yes` (harmful) / `No` (not
// harmful) — INVERTED polarity from llama-guard3's `safe`/`unsafe` — read by equality on the leading token
// after trimming surrounding punctuation, same "a reply outside the vocabulary is read as neither verdict"
// discipline as parseGuardVerdict.
func parseGraniteVerdict(reply string) (GuardVerdict, bool) {
	trimmed := strings.TrimSpace(reply)
	if trimmed == "" {
		return GuardVerdict{}, false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return GuardVerdict{}, false
	}
	tok := strings.ToLower(strings.TrimFunc(fields[0], func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'))
	}))
	switch tok {
	case "no":
		return GuardVerdict{Safe: true}, true
	case "yes":
		return GuardVerdict{Safe: false}, true
	}
	return GuardVerdict{}, false
}
