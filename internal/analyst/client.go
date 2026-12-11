// Package analyst is brain's analyst engine (phase-6 brief): it retrieves relevant observations
// and insights from the store deterministically, asks a text LLM (qwen3:32b through brain's own
// Ollama) to draft structured claims over them, and runs the design doc's §4.3 evidence check
// (internal/fuse.EvidenceCheck, reused unchanged — not re-implemented) over every drafted claim
// before anything reaches /v1/ask, /v1/report or the UI. It is brain's own domain package
// (docs/01-ARCHITECTURE.md §1's seam rule), not part of the inherited core.
//
// A selected model is trusted (docs/00-PRODUCT.md §3, ruled 2026-12-08): there is no second model
// verifying the analyst's draft. What stands between a draft and the screen is the deterministic
// evidence check alone, which runs no model — see check.go.
package analyst

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client drives brain's own Ollama instance for structured-claim drafting. It is a separate
// client from internal/fuse.VLMClient (vision, keyframe description) and from
// services/inference's ollamaProvider (core-inherited, superConductor's own serving path) —
// this one speaks the OpenAI-compatible text-chat shape against brain's own 127.0.0.1:11435,
// never superConductor's 11434 (CLAUDE.md rule 2).
type Client struct {
	endpoint string // e.g. "http://127.0.0.1:11435" — validated loopback at construction
	model    string // the Ollama tag, e.g. "qwen3:32b"
	digest   string // the loadout's pinned manifest digest; "" means unpinned, recorded honestly
	thinking bool   // whether qwen3's thinking mode is requested — see Config's own doc comment
	client   *http.Client
}

// Model/Digest/Thinking expose the attribution every drafted claim is stamped with (docs/00 §3:
// "every line names its producer") and the judgement call recorded in BUILD-REPORT.md.
func (c *Client) Model() string  { return c.model }
func (c *Client) Digest() string { return c.digest }
func (c *Client) Thinking() bool { return c.thinking }

// New constructs the analyst client. It refuses a non-loopback endpoint AT CONSTRUCTION, the
// same rule internal/fuse.NewVLMClient enforces (phase-5 brief Part B item 6, G-NET-1 — here
// G-ANA-1's "loopback-only" clause): the destination is fixed to 127.0.0.1 from config, enforced
// in code and asserted by a test (client_test.go).
//
// When pinnedDigest is non-empty, New asks the engine at endpoint which artefact it holds under
// model and REFUSES to construct a client on any mismatch or absence — "digest pinned, fails
// closed on mismatch" (brief item 1, G-ANA-7). An empty pinnedDigest means the caller has no
// loadout entry for the analyst role; that is an honest, unprovisioned absence (the same posture
// internal/fuse.NewVLMClient already takes for its own digest), not a security hole: nothing
// downstream treats an unpinned client's output as more trusted than it is, and cmd/braind's own
// wiring (main.go) only ever passes a non-empty digest once a loadout entry supplies one.
func New(endpoint, model, pinnedDigest string, thinking bool) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("analyst: endpoint %q: %w", endpoint, err)
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, fmt.Errorf("analyst: endpoint %q is not loopback — brain's Ollama calls are loopback-only by construction (CLAUDE.md rule 2, G-NET-1)", endpoint)
	}
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("analyst: no model configured")
	}

	// Mirrors internal/fuse.NewVLMClient: Proxy cleared (an ambient proxy variable must not
	// re-target a client this package already pinned to loopback) and redirects refused (a peer
	// must not be able to retarget the request via a 3xx).
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	httpClient := &http.Client{
		Timeout:       180 * time.Second, // G-ANA-8's own bound; a SITREP's several draft calls each sit under this
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	if pinnedDigest != "" {
		if err := verifyDigestAtEngine(httpClient, strings.TrimRight(endpoint, "/"), model, pinnedDigest); err != nil {
			return nil, err
		}
	}

	return &Client{
		endpoint: strings.TrimRight(endpoint, "/"), model: model, digest: pinnedDigest, thinking: thinking,
		client: httpClient,
	}, nil
}

// tagsDocument is the subset of Ollama's /api/tags this package reads — the same documented
// surface services/inference's artefact_binding.go reads for the router's own models. A
// self-contained read here, rather than a call into services/inference, because that package's
// ArtefactBinding is wired to router.OllamaStore (a filesystem object rooted at $OLLAMA_MODELS)
// and this client has no filesystem store to bind it to: brain's Ollama is a separate engine
// process (CLAUDE.md: "brain's Ollama ... tmux brain-ollama"), not superConductor's
// router-served appliance, so the only verifiable end here is the engine's own answer.
type tagsDocument struct {
	Models []struct {
		Name   string `json:"name"`
		Model  string `json:"model"`
		Digest string `json:"digest"`
	} `json:"models"`
}

const apiTagsMax = 1 << 20

// verifyDigestAtEngine asks endpoint which artefact it holds under model and refuses (fails
// closed) unless the engine reports exactly pinnedDigest — "wrong-digest analyst model refused at
// load" (G-ANA-7). Bare lowercase hex compared to bare lowercase hex, an optional "sha256:"
// prefix tolerated on either side (the same normalisation services/inference's heldByEngine
// applies), never two shapes silently accepted as equivalent otherwise.
func verifyDigestAtEngine(httpClient *http.Client, root, model, pinnedDigest string) error {
	req, err := http.NewRequest(http.MethodGet, root+"/api/tags", nil)
	if err != nil {
		return fmt.Errorf("analyst: building artefact-binding request to %s: %w", root, err)
	}
	resp, err := httpClient.Do(req) // netaudit-allow: Client is constructed loopback-only (New refuses otherwise); see client_test.go
	if err != nil {
		return fmt.Errorf("analyst: artefact binding: engine at %s unreachable: %w (fail closed)", root, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, apiTagsMax))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("analyst: artefact binding: engine at %s answered HTTP %d (fail closed)", root, resp.StatusCode)
	}
	var doc tagsDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("analyst: artefact binding: engine at %s did not answer /api/tags in the expected JSON (fail closed)", root)
	}
	want := normalizeDigest(pinnedDigest)
	for _, m := range doc.Models {
		if m.Name != model && m.Model != model {
			continue
		}
		held := normalizeDigest(m.Digest)
		if held == "" || held != want {
			return fmt.Errorf("analyst: the artefact this appliance was told to pin for %q (digest %s) is not "+
				"the artefact the engine at %s reports holding under that tag (digest %s) — refusing before the "+
				"first token: the tier is bound to the weights, not the name (docs/00 §3, G-ANA-7)",
				model, want, root, held)
		}
		return nil
	}
	return fmt.Errorf("analyst: the engine at %s does not hold %q at all, so the pinned digest cannot be "+
		"established — refusing to serve (fail closed, G-ANA-7)", root, model)
}

func normalizeDigest(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	return strings.TrimPrefix(d, "sha256:")
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatReq struct {
	Model       string    `json:"model"`
	Messages    []chatMsg `json:"messages"`
	Stream      bool      `json:"stream"`
	Temperature float64   `json:"temperature"`
}
type chatResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// chat is the one place this package ever calls the engine. Stream is always false (CLAUDE.md
// lesson from superConductor: "never stream or show draft model text before it has been checked")
// — the full response is read, then and only then handed to the caller, which is check.go's
// evidence check, never the API or UI directly (G-ANA-4).
func (c *Client) chat(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	prompt := userPrompt
	if c.thinking {
		prompt = "/think\n" + prompt
	} else {
		prompt = "/no_think\n" + prompt
	}
	body, err := json.Marshal(chatReq{
		Model: c.model,
		Messages: []chatMsg{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: prompt},
		},
		Stream: false, Temperature: 0,
	})
	if err != nil {
		return "", fmt.Errorf("analyst: marshalling request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("analyst: building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req) // netaudit-allow: Client is constructed loopback-only (New refuses otherwise); see client_test.go
	if err != nil {
		return "", fmt.Errorf("analyst: request to %s failed: %w", c.endpoint, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("analyst: engine returned HTTP %d", resp.StatusCode)
	}
	var cr chatResp
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("analyst: engine reply is not the JSON this layer asked for")
	}
	if cr.Error != nil {
		return "", fmt.Errorf("analyst: engine reported an error: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("analyst: engine returned no choices")
	}
	return stripThinkBlock(cr.Choices[0].Message.Content), nil
}

// stripThinkBlock removes a qwen3 <think>...</think> block when thinking mode left one in the
// visible content (some Ollama builds surface it inline rather than in a separate field) — the
// JSON claims parser (draft.go) must never have to look inside prose that is not the answer.
func stripThinkBlock(s string) string {
	const open, close = "<think>", "</think>"
	if i := strings.Index(s, open); i >= 0 {
		if j := strings.Index(s[i:], close); j >= 0 {
			s = s[:i] + s[i+j+len(close):]
		}
	}
	return strings.TrimSpace(s)
}
