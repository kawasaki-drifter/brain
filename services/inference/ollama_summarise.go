package inference

// D-49 bind 2 (`24SUMM-P1`, `gates/summarise/CONTRACT.md` §0 exception 3): the SUMMARISE-bound
// provider. Additive — NewOllamaProvider/ollamaModel (ollama.go, the ask/report path) and
// NewOllamaCodeProvider/ollamaCodeModel (ollama_code.go, the Code path) are untouched. This provider's
// Turn sends frozen, UNCONDITIONAL constants — reasoning_effort "low", options.num_ctx 65536,
// max_tokens 16384 (the existing maxTurnTokens, reused unwidened) — regardless of transcript size,
// never D-48's ASK-scoped byte-threshold branch (ollama.go) and never the Code-bound provider's own
// constants (ollama_code.go). A DISTINCT engine type, not a branch inside ollamaModel.Turn — the same
// precedent ollama_code.go itself set for CODE (D-16).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"brain/services/agent"
	"brain/services/router"
)

// summariseReasoningEffort and summariseContextWindow are CONTRACT.md §0 exception 3's frozen
// constants: unconditional on transcript size (unlike askRetrievalEffortThresholdBytes's own branch in
// ollama.go) and distinct from reasoningEffort/turnContextWindow (the ASK-bound provider's own
// "high"/32768, ollama.go) and from the Code-bound provider's own constants (ollama_code.go). 65536 is
// 2^16, the hand's measured GO window for an on-demand whole-document read (`24SUMM-P1`'s row: "52% fit
// 32k, 76% fit 64k ... GO at 64k on demand").
const summariseReasoningEffort = "low"
const summariseContextWindow = 65536

// summariseBytesPerToken is SUMMARISE's own corpus-calibrated bytes-per-token estimate (`24COST-P12`),
// distinct from contextBudgetByteDivisor (ollama_code.go's D-23/D-C13 constant, derived for the Code
// path's short, dense tool-call JSON transcripts — not prose). The deployed corpus's measured prose
// density is 5.45 chars/token median, p10 4.89 (ops/24SUMM-P1-evidence/corpus-tokens.json,
// tiktoken-calibrated against Ollama's own prompt_eval_count). 4.5 is deliberately conservative, below
// the measured p10.
const summariseBytesPerToken = 4.5

// summariseContextBudgetBytes is this unit's own pre-send refusal threshold (`24COST-P10`/`24COST-P12`,
// `gates/context-budget-closure/CONTRACT.md` §1/§5): the same shape `askContextBudgetBytes` (ollama.go)
// uses — window minus the maxTurnTokens output reserve, in bytes — substituting SUMMARISE's own,
// deliberately WIDER window (summariseContextWindow, 65536) AND SUMMARISE's own prose-calibrated
// bytes-per-token (summariseBytesPerToken), never contextBudgetByteDivisor: that constant is CODE's own
// and reusing it here silently refused real, LIVE-measured prose documents that should have fit
// (24COST-P12).
const summariseContextBudgetBytes = int((summariseContextWindow - maxTurnTokens) * summariseBytesPerToken)

// SummariseContextBudgetBytes exposes summariseContextBudgetBytes to callers outside this package that
// must decide whether a document fits as a single pass BEFORE any Turn call is made (SUMM-SECT-4,
// `24SUMM-P16`: `cmd/scd/verbs.go`'s retrieveWholeKnownWindows decides whether to window AT ALL from
// this same number) — one source of truth for the byte ceiling, never a second hand-picked constant.
func SummariseContextBudgetBytes() int { return summariseContextBudgetBytes }

// ollamaSummariseProvider is ollamaProvider's SUMMARISE-bound analogue.
type ollamaSummariseProvider struct {
	endpoint string
	client   *http.Client
}

// NewOllamaSummariseProvider builds the SUMMARISE-bound provider. It refuses an empty endpoint, the
// same fail-closed shape every provider in this package uses. No network call happens here: binding is
// per-Session, in For.
func NewOllamaSummariseProvider(endpoint string) (agent.ModelProvider, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, fmt.Errorf("inference: empty Ollama endpoint — the provider cannot reach an engine, so it refuses (docs/08 §2)")
	}
	return &ollamaSummariseProvider{
		endpoint: strings.TrimRight(endpoint, "/"),
		client: &http.Client{
			// Same two properties NewOllamaProvider's/NewOllamaCodeProvider's own clients carry
			// (24SPILL-P15, 24SPILL-P10) — cloned rather than shared, same precedent noProxyTransport's
			// own doc comment states for why a shared home would camouflage the census that defines the
			// class.
			Transport:     noProxyTransport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// For binds the verified Session to a driveable Model — identical contract to ollamaProvider.For.
func (p *ollamaSummariseProvider) For(_ context.Context, s router.Session) (agent.Model, error) {
	if s.Model.Name == "" {
		return nil, fmt.Errorf("inference: session carries no model name — nothing to drive")
	}
	return &ollamaSummariseModel{provider: p, tag: s.Model.Name}, nil
}

// ollamaSummariseModel drives one resolved SUMMARISE-bound model.
type ollamaSummariseModel struct {
	provider *ollamaSummariseProvider
	tag      string
}

// Turn sends the running transcript exactly as ollamaModel.Turn does (ollama.go) — the same
// claims-JSON response_format/systemGuide/schema, the same reply parsing and the same error shapes —
// but with CONTRACT.md §0 exception 3's frozen constants, unconditional on transcript size: a DISTINCT
// engine type from both ollamaModel.Turn (D-48's byte-threshold branch) and ollamaCodeModel.Turn
// (native tool-calling).
func (m *ollamaSummariseModel) Turn(ctx context.Context, transcript []agent.Message) (agent.Step, error) {
	msgs := make([]chatMessage, 0, len(transcript)+1)
	msgs = append(msgs, chatMessage{Role: "system", Content: systemGuide})
	for _, t := range transcript {
		msgs = append(msgs, chatMessage{Role: openAIRole(t.Role), Content: t.Content})
	}

	// 24COST-P10 item 1: the real rendered transcript is bounded against SUMMARISE's own, wider window
	// BEFORE any request is built — the same pre-send discipline D-50 bind 3 already applies to the
	// ASK-bound Turn (ollama.go), never a silently-sent over-window prompt for Ollama to truncate
	// server-side with no finish_reason and no error.
	if n := transcriptContentBytes(transcript); n > summariseContextBudgetBytes {
		return agent.Step{}, SummariseContextBudgetExceededError{TranscriptBytes: n, BudgetBytes: summariseContextBudgetBytes}
	}

	body, err := json.Marshal(chatRequest{
		Model:           m.tag,
		Messages:        msgs,
		Stream:          false,
		Temperature:     0,
		Seed:            deterministicSeed,
		MaxTokens:       maxTurnTokens,
		ReasoningEffort: summariseReasoningEffort,
		Options:         chatOptions{NumCtx: summariseContextWindow},
		ResponseFormat:  map[string]any{"type": "json_schema", "json_schema": claimsSchema},
	})
	if err != nil {
		return agent.Step{}, fmt.Errorf("inference: marshalling summarise chat request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.provider.endpoint+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return agent.Step{}, fmt.Errorf("inference: building summarise chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.provider.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path
	if err != nil {
		return agent.Step{}, transportFailure(ctx, m.provider.endpoint, err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return agent.Step{}, hostFailure(fmt.Sprintf("the engine host returned HTTP %d", resp.StatusCode), raw)
	}

	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return agent.Step{}, hostFailure("the engine host's reply is not the JSON this layer asked for", raw)
	}
	if cr.Error != nil {
		return agent.Step{}, hostFailure("the engine host reported an error", []byte(cr.Error.Message))
	}
	if len(cr.Choices) > 0 && cr.Choices[0].FinishReason == "length" {
		return agent.Step{}, TurnTruncatedError{MaxTurnTokens: maxTurnTokens}
	}
	if len(cr.Choices) == 0 || strings.TrimSpace(cr.Choices[0].Message.Content) == "" {
		return agent.Step{}, fmt.Errorf("inference: engine returned no content")
	}
	return agent.Step{Final: extractJSONObject(cr.Choices[0].Message.Content)}, nil
}

// SummariseContextBudgetExceededError reports a SUMMARISE-path transcript too large to send at all
// (`24COST-P10` item 1), as a TYPED error — mirroring AskContextBudgetExceededError's shape (ollama.go)
// but deliberately a DISTINCT type, because summariseContextBudgetBytes is derived from SUMMARISE's own
// window, not the ASK path's. The Error() method has a VALUE receiver so both
// SummariseContextBudgetExceededError and *SummariseContextBudgetExceededError satisfy error.
type SummariseContextBudgetExceededError struct {
	// TranscriptBytes is the measured byte count (transcriptContentBytes) that tripped the refusal.
	TranscriptBytes int
	// BudgetBytes is summariseContextBudgetBytes at the time of the call.
	BudgetBytes int
}

func (e SummariseContextBudgetExceededError) Error() string {
	return fmt.Sprintf("inference: summarise transcript of %d bytes exceeds the %d-byte context budget", e.TranscriptBytes, e.BudgetBytes)
}
