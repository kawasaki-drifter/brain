package inference

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// OllamaEmbedder is the QUERY-TIME half of embedding (24RETR-P3 review, step 3/A1-A2): the appliance had
// no way to embed a query string at ask-time before this — every embedding call was ingestion.embed.py,
// at provisioning, over CHUNK text. This is the SAME resident model (nomic-embed-text today), the SAME
// engine host, a NEW caller: knowledge.Store's dense arm needs a query vector to compare against
// corpus_embedding's stored chunk vectors, brute-force in-process (the review's resolution — no
// sqlite-vec, no loadable C extension in the signing/custody surface, and the corpus is nowhere near the
// 50,000-chunk/30ms-scan trigger that would revisit that).
//
// EVERY PROTECTION services/inference/ollama.go's ollamaProvider CARRIES APPLIES HERE, REUSED, NOT
// RE-DECLARED: noProxyTransport (24SPILL-P15 — no ambient proxy re-targets the socket), the
// CheckRedirect refusal (24SPILL-P10 — a peer's redirect is never followed), and hostFailure/
// transportFailure's withholding (24SPILL-P9/P11 — a host's bytes never reach an operator-facing error
// unredacted). This is the FOURTH outbound HTTP client in the tree (ollamaProvider, guard's
// content_ollama, ingestion/embed.py, this one) and the third in Go — gates/remote-host's census (G-RH-a)
// enumerates every linked package with an outbound-capable import, so this type is a member the moment
// cmd/scd links it, the same way ollamaProvider and the guard client already are.
type OllamaEmbedder struct {
	root   string // the native /api root — /api/embeddings lives there, not under /v1 (embed.py's _api_root, mirrored)
	model  string
	client *http.Client
}

// NewOllamaEmbedder constructs the query-time embedder against an OpenAI-compatible endpoint (the SAME
// `applianceEndpoint()` value every other engine client resolves from). Refuses an empty endpoint or
// model, same posture as NewOllamaProvider — a client that cannot name its host or its model is not a
// client.
func NewOllamaEmbedder(endpoint, model string) (*OllamaEmbedder, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, fmt.Errorf("inference: empty Ollama endpoint — the embedder cannot reach an engine, so it refuses")
	}
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("inference: empty embed model name — the embedder cannot name what it asks the engine to run")
	}
	return &OllamaEmbedder{
		root:  apiRoot(endpoint),
		model: model,
		client: &http.Client{
			Transport:     noProxyTransport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// apiRoot strips a trailing /v1 from an OpenAI-compatible base, the same derivation
// ingestion/embed.py's _api_root and scripts/run.sh:36's `${ollama_base%/v1}` make — Ollama's native
// /api/embeddings route lives at the root, not under /v1.
func apiRoot(endpoint string) string {
	base := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	return strings.TrimSuffix(base, "/v1")
}

type embedRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
}

type embedResponse struct {
	Embedding []float32 `json:"embedding"`
}

// Embed returns the query's embedding vector from the resident model, over the native /api/embeddings
// route (singular — one query per ask, never a batch; batching is ingestion's own concern, not the
// served path's). Errors mirror ollamaProvider.Turn exactly: a transport failure or a non-200/malformed
// reply is withheld via transportFailure/hostFailure, never rendered with the host's own bytes in it.
func (e *OllamaEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(embedRequest{Model: e.model, Prompt: text})
	if err != nil {
		return nil, fmt.Errorf("inference: marshalling embed request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.root+"/api/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("inference: building embed request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path
	if err != nil {
		return nil, transportFailure(ctx, e.root, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, hostFailure(fmt.Sprintf("the engine host returned HTTP %d", resp.StatusCode), raw)
	}

	var er embedResponse
	if err := json.Unmarshal(raw, &er); err != nil {
		return nil, hostFailure("the engine host's reply is not the JSON this layer asked for", raw)
	}
	if len(er.Embedding) == 0 {
		return nil, fmt.Errorf("inference: embed via %s returned no vector for the query — refusing to search unembedded", e.model)
	}
	return er.Embedding, nil
}
