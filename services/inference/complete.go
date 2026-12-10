package inference

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Complete is the raw-completion primitive (24GROUND-P2 F1, operator-sanctioned 2026-08-11). It returns
// the model's PLAIN-TEXT reply to a single prompt, WITHOUT the claims schema and WITHOUT systemGuide.
//
// Turn forces every reply into {claims:[...]} via Ollama's json_schema (claimsSchema) so cmd/scd parses
// the answer without coaxing prose. That is right for the ANSWER turn and wrong for the ATTRIBUTION turn,
// which must ask a constrained question — "which id contains this statement, or NONE" — and read back a
// bare id. A schema-locked model answers that in the claims shape with empty citations (the very F1
// defect this fix exists for), so attribution needs a reply the schema does not constrain. Same endpoint,
// same temperature 0; only the response shaping and the system message differ, so the ANSWER path is
// unchanged.
func (m *ollamaModel) Complete(ctx context.Context, prompt string) (string, error) {
	return m.complete(ctx, prompt, "")
}

// ComposeText is the generator call L3.8's composer makes on the LIVE provider (X10 MECHANISM,
// docs/design/L3.8-composer-prompt.md; finding `24L38-P3`). It exists because Turn is the wrong call for
// it, for the same reason Turn was the wrong call for attribution: Turn prepends systemGuide and locks the
// reply to the claims JSON schema, so a composer asked through Turn can only answer `{"claims":[…]}` —
// never the tagged sentences its reply grammar is read for — and every composition falls back to the
// span list after a full-effort generation (measured on a development instance, 2026-10-11: 70 s spent,
// nothing composed). This is Complete — same endpoint, same model, temperature 0, fixed seed, plain-text
// reply, and the SAME single HTTP call site — with the composer's instructions and its statements sent as
// one user message, and `reasoning_effort: "low"` (measured on this call: 11–13 s against 55 s, same
// format obedience). It grounds nothing: every sentence it returns still has to pass backing.backs.
func (m *ollamaModel) ComposeText(ctx context.Context, system, user string) (string, error) {
	return m.complete(ctx, system+"\n\n"+user, "low")
}

func (m *ollamaModel) complete(ctx context.Context, prompt, reasoningEffort string) (string, error) {
	// 24COST-P10 item 2: complete() shares (*ollamaModel).Turn's own engine identity and window — it now
	// sends the same explicit Options.NumCtx/MaxTokens below, so it is bounded against the SAME pre-send
	// ceiling Turn already enforces (D-50 bind 3), reusing that typed error rather than inventing a
	// third, independently hand-picked number.
	if n := len(prompt); n > askContextBudgetBytes {
		return "", AskContextBudgetExceededError{TranscriptBytes: n, BudgetBytes: askContextBudgetBytes}
	}

	body, err := json.Marshal(chatRequest{
		Model:           m.tag,
		Messages:        []chatMessage{{Role: "user", Content: prompt}},
		Stream:          false,
		Temperature:     0,
		Seed:            deterministicSeed,
		MaxTokens:       maxTurnTokens,
		Options:         chatOptions{NumCtx: turnContextWindow},
		ReasoningEffort: reasoningEffort,
		// no ResponseFormat: the reply is plain text, not the claims schema (chatRequest omits it).
	})
	if err != nil {
		return "", fmt.Errorf("inference: marshalling completion request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.provider.endpoint+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("inference: building completion request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.provider.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path
	if err != nil {
		return "", transportFailure(ctx, m.provider.endpoint, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", hostFailure(fmt.Sprintf("the engine host returned HTTP %d", resp.StatusCode), raw)
	}
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", hostFailure("the engine host's completion reply is not the JSON this layer expects", raw)
	}
	if cr.Error != nil {
		return "", hostFailure("the engine host reported an error on the completion", raw)
	}
	if len(cr.Choices) > 0 && cr.Choices[0].FinishReason == "length" {
		// 24COST-P10 item 2: a reply cut off by maxTurnTokens is a budget-truncated fragment, never
		// returned as if it were the model's honest, finished answer — the same signal every other Turn
		// in this package already turns into this typed error (ollama.go, ollama_summarise.go).
		return "", TurnTruncatedError{MaxTurnTokens: maxTurnTokens}
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("inference: the engine returned an empty completion")
	}
	return cr.Choices[0].Message.Content, nil
}
