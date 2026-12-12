// Package analyst is brain's analyst engine (phase-6 brief): it retrieves relevant observations
// and insights from the store deterministically, asks a text LLM (the magazine/loadout-pinned
// model through brain's own Ollama — qwen3:30b-a3b-instruct-2507-q4_K_M as of round 3, see
// BUILD-REPORT.md "Round 3") to draft structured claims over them, and runs the design doc's §4.3
// evidence check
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
	model    string // the Ollama tag, e.g. "qwen3:30b-a3b-instruct-2507-q4_K_M"
	digest   string // the loadout's pinned manifest digest; "" means unpinned, recorded honestly
	client   *http.Client
}

// Model/Digest expose the attribution every drafted claim is stamped with (docs/00 §3:
// "every line names its producer") and the judgement call recorded in BUILD-REPORT.md.
func (c *Client) Model() string  { return c.model }
func (c *Client) Digest() string { return c.digest }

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
func New(endpoint, model, pinnedDigest string) (*Client, error) {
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
		// A generous "never hang forever" ceiling against a wedged engine — NOT the latency
		// target. The binding target (G-ANA-8's 180s SITREP bound, handler timeouts with
		// headroom) is enforced by the CALLER's own ctx deadline (cmd/braind/server.go's
		// handleAsk/handleReport; a gate test measuring real latency passes context.Background()
		// deliberately, so it is not cut off here before the number is even measured — phase-6
		// round-2 REVIEW.md Finding 3/4: the old 180s HERE double-counted as both, and was
		// shorter than real measured latency on this M5 besides).
		Timeout:       600 * time.Second,
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	if pinnedDigest != "" {
		if err := verifyDigestAtEngine(httpClient, strings.TrimRight(endpoint, "/"), model, pinnedDigest); err != nil {
			return nil, err
		}
	}

	return &Client{
		endpoint: strings.TrimRight(endpoint, "/"), model: model, digest: pinnedDigest,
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

// DefaultNumCtx bounds the context window this package asks Ollama to allocate per request —
// MEASURED LIVE as the actual fix for a severe, real latency problem, not a hypothetical: both
// qwen3:32b (default context_length 40960) and qwen3:30b-a3b (default 262144) were left to their
// own per-model default when unset, and Ollama pre-allocates KV cache for the FULL default
// context (times OLLAMA_NUM_PARALLEL slots) up front — on this M5's unified memory, that alone
// drove ordinary calls past 600s (qwen3:30b-a3b: timed out entirely) before a single token even
// generated. Set explicitly to 16384 (generous past DefaultRetrievalBound's own 16000-char context
// block plus system prompt and a long reasoning chain), eval_duration dropped to ~2-10s per call —
// see BUILD-REPORT.md "latency" for the measured before/after.
const DefaultNumCtx = 16384

// DefaultNumPredict caps the model's own output tokens per call — a worst-case latency bound,
// not a quality target. Round 2 set this to 1500 against qwen3:30b-a3b's own (thinking) runaway
// reasoning chains (observed past 4,800 tokens with no cap at all). Round 3's pinned default,
// qwen3:30b-a3b-instruct-2507-q4_K_M, has no such chain to run away in — its own real, full
// claims-JSON replies on the bridge/AU-AIR scenarios (bake-off below) measured 100-270 output
// tokens (`n_gen`, read directly from this engine's own slot_print_timing log, not estimated) at
// ~40 tokens/s uncontended. 700 is kept as the cap: >2.5x headroom over every output length
// actually observed (so no real answer is cut short) while still bounding worst case per call —
// at this engine's measured, CONTENDED throughput under five concurrent SITREP sections (Fix 1a)
// of roughly half the uncontended rate, 700 tokens is well under a minute even in the worst
// section, with large margin under both the 60s/180s targets. See BUILD-REPORT.md "Round 3
// bake-off" for the measured table this was set from.
//
// Round 5 (brief item 4, "check num_predict is not what truncates the reply"): re-measured
// `eval_count` (Ollama's own output-token count in its /api/chat response, read directly, not
// estimated) with claimsResponseSchema now sent as format — Ask and all five SITREP sections on
// the Bridge scenario: 6, 94, 160, 168, 168, 168 tokens. The highest real reply observed (168) is
// still under a quarter of the 700 cap, so num_predict was never the cause of round-4's
// truncation (the reply that came back missing its final "}" was itself only ~150-200 chars, a
// small fraction of 700 tokens) — confirms that bug was a decoding artifact (Fix 1's own schema
// constraint is what fixed it), not a cutoff, and that 700 keeps its >4x headroom unchanged.
const DefaultNumPredict = 700

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatOptions struct {
	Temperature float64 `json:"temperature"`
	Seed        int     `json:"seed"`
	NumCtx      int     `json:"num_ctx"`
	NumPredict  int     `json:"num_predict"`
}

// DefaultSeed is set alongside Temperature:0 on every analyst call (phase-6 round-4 Fix 3: "set
// temperature 0 and a fixed seed in every analyst call; record whether outputs are then
// identical run to run"). Measured live, with both set: NOT always — Report's five sections run
// concurrently (report.go's own Fix 1a), and this engine's batched decoding is not strictly
// associative across different concurrent-batch compositions, so the identical request can
// still land in a different batch shape run to run and occasionally produce different output
// even at temperature 0 with a fixed seed (draft.go's own maxDraftAttempts/retryDelay is the
// mitigation for that, not this constant) — greedy decoding has no sampling randomness for a
// seed to pin in the first place; recorded here as the honest result of actually measuring it,
// not assumed. Still set, because it is free and correct for the one path that WOULD vary
// without it: a serving setup or future model where temperature is ever non-zero.
const DefaultSeed = 42

type chatReq struct {
	Model    string          `json:"model"`
	Messages []chatMsg       `json:"messages"`
	Stream   bool            `json:"stream"`
	Format   json.RawMessage `json:"format,omitempty"`
	Options  chatOptions     `json:"options"`
}
type chatResp struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Error string `json:"error"`
}

// chat is the one place this package ever calls the engine. Stream is always false (CLAUDE.md
// lesson from superConductor: "never stream or show draft model text before it has been checked")
// — the full response is read, then and only then handed to the caller, which is check.go's
// evidence check, never the API or UI directly (G-ANA-4).
//
// No "/no_think" prompt prefix and no <think>-block stripping here (round 2 had both, as a crutch
// for qwen3:30b-a3b's thinking variant): round-2 REVIEW.md confirmed live that neither the
// "/no_think" prefix nor Ollama's native "think":false request field actually suppressed that
// model's reasoning chain on this serving setup, so the prefix was dead weight, and the pinned
// default (round 3: qwen3:30b-a3b-instruct-2507-q4_K_M, operator ruling 2026-12-11 17:23) is a
// non-thinking variant that has no "<think>" block to strip in the first place. If a future
// loadout swap re-introduces a thinking model, that is a model choice to revisit (as this round
// did), not a prompt-prefix workaround to re-add here.
//
// format, when non-nil, is passed straight through as Ollama's own structured-output "format"
// field (round-5 Fix 1): a JSON Schema the engine enforces token-by-token via grammar-constrained
// decoding, not a hint the model is free to ignore. Measured live (round 5): this is what the
// round-4 truncation actually was — the SAME prompt, unconstrained, produces a reply missing
// exactly its own final "}" a large fraction of the time (round-4 REVIEW.md Finding 1,
// reproduced again here: 2/5 of one `TestGateANA` suite run failed this way before this fix);
// with the claims schema passed as format, the engine's own grammar makes that shape structurally
// unreachable — see BUILD-REPORT.md "Round 5" for the before/after count.
func (c *Client) chat(ctx context.Context, systemPrompt, userPrompt string, format json.RawMessage) (string, error) {
	body, err := json.Marshal(chatReq{
		Model: c.model,
		Messages: []chatMsg{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Stream:  false,
		Format:  format,
		Options: chatOptions{Temperature: 0, Seed: DefaultSeed, NumCtx: DefaultNumCtx, NumPredict: DefaultNumPredict},
	})
	if err != nil {
		return "", fmt.Errorf("analyst: marshalling request: %w", err)
	}

	// Ollama's NATIVE /api/chat, not the OpenAI-compatible /v1/chat/completions — the OpenAI
	// shape has no field for "options" (num_ctx), and DefaultNumCtx's own doc comment is the
	// measured reason that matters here.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/api/chat", bytes.NewReader(body))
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
	if cr.Error != "" {
		return "", fmt.Errorf("analyst: engine reported an error: %s", cr.Error)
	}
	content := strings.TrimSpace(cr.Message.Content)
	if content == "" {
		// Named explicitly rather than falling through to parseClaims' generic "not the JSON
		// shape" error on "" — round-2 REVIEW.md Finding 1 (qwen3:30b-a3b spending its whole
		// num_predict budget inside its own thinking chain and never emitting visible content)
		// must be a loud, distinguishable failure in the engine log and in a gate's own -v output,
		// not indistinguishable from any other malformed reply. Still just an error to the caller
		// (Draft -> Ask/Report degrade it to one UNKNOWN line, same as any other drafting
		// failure) — an empty reply carries no unsafe content either way, only a diagnosis.
		return "", fmt.Errorf("analyst: model %q returned empty content (num_predict=%d exhausted before any visible output — possible thinking-mode runaway)", c.model, DefaultNumPredict)
	}
	return content, nil
}
