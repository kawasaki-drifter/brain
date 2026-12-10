package inference

// D-16 (`D-C7`'s ruling, `24CODE-P46`, `gates/code/CONTRACT.md`): the Code-bound provider. Additive —
// NewOllamaProvider/ollamaModel (ollama.go, the ask/report path) are untouched, unedited, and still
// drive /v1/ask, /v1/report and /v1/compute exactly as before this file existed. The two shapes are
// mutually exclusive on every single request: this one always carries native `tools`/`tool_choice` and
// never `response_format`; ollama.go's always carries `response_format`/`claimsSchema`/`systemGuide`
// and never `tools`. C11 (docs/design/L3.9-L5.8-code-surface.md) names native tool-calling as the
// mechanism, not prompt text — gpt-oss's own published coding scores were measured only with it.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"brain/services/agent"
	"brain/services/router"
)

// codeToolFunction is one entry's "function" object in the wire shape docs/08 §2 names as Ollama's
// own documented native tool-calling format.
type codeToolFunction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Parameters is the tool's own real JSON-schema parameters object, read back from the registry
	// (agent.ToolRegistry.Schema) at construction time (D-17, `D-C9`, `24CODE-P47`) — H-code-m's
	// universal `{"type":"object"}` placeholder gave the engine no argument names to fill in and no
	// signal that any argument was mandatory; this is raw JSON so it is sent verbatim, unmodified.
	Parameters agent.ToolSchema `json:"parameters"`
}

type codeTool struct {
	Type     string           `json:"type"`
	Function codeToolFunction `json:"function"`
}

// codeChatRequest is ollama.go's chatRequest with the ask/report shape (response_format/claimsSchema)
// replaced by the Code shape (tools/tool_choice) — never both on the same struct, so the two paths
// cannot drift into carrying each other's field by a shared-literal accident. D-14/D-15's fields
// (MaxTokens, Options.NumCtx, ReasoningEffort, Temperature, Seed) are unchanged (CONTRACT item 2) —
// reusing ollama.go's own chatMessage/chatOptions types and reasoningEffort/turnContextWindow/
// maxTurnTokens/deterministicSeed constants rather than re-declaring them.
type codeChatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	Stream          bool          `json:"stream"`
	Temperature     float64       `json:"temperature"`
	Seed            int           `json:"seed"`
	MaxTokens       int           `json:"max_tokens"`
	ReasoningEffort string        `json:"reasoning_effort"`
	Options         chatOptions   `json:"options"`
	Tools           []codeTool    `json:"tools"`
	ToolChoice      string        `json:"tool_choice"`
}

// codeChatResponse is ollama.go's chatResponse with the one field that path never populates —
// message.tool_calls — added. A reply naming a tool is checked BEFORE finish_reason is read at all
// (see Turn below): D-C7's own named defect is a tool_calls reply with non-empty content alongside it
// being misread as a finished answer, so the tool-calls check must never come second.
type codeChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
			// Reasoning is D-32's own measured wire field (24CODE-P78 arc 2,
			// `ops/CODE-P78-evidence/wire.log`): gpt-oss's harmony chain-of-thought, carried right
			// alongside tool_calls in the engine's real reply. Read here so Turn can hand it onto the
			// Step that drives the replay (agent.Step.Reasoning); absent on any reply that never had one.
			Reasoning string `json:"reasoning"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// ollamaCodeProvider is ollamaProvider's Code-bound analogue: the registered tool set is translated to
// the wire shape and fixed HERE, at construction — never recomputed per Turn, never mutated after.
type ollamaCodeProvider struct {
	endpoint string
	client   *http.Client
	tools    []codeTool
}

// NewOllamaCodeProvider builds a Code-bound model provider (D-16). It refuses an empty endpoint (the
// same fail-closed shape NewOllamaProvider already uses), a nil or empty tool registry: a
// Code-bound Turn with no tools to call is not the Code capability (C11) — the same narrow-not-absent
// door agent.NewLoop's nil-registry refusal and agent.NewTool's nil-handler refusal already use in
// this tree — and, per D-17 (`D-C9`, `24CODE-P47`), any registered tool that carries no real schema: a
// Code-bound Turn with an unschemed tool would silently re-ship H-code-m's placeholder, which is the
// exact hole this ruling closes. No network call happens here: binding is per-Session, in For, exactly
// like NewOllamaProvider.
func NewOllamaCodeProvider(endpoint string, tools *agent.ToolRegistry) (agent.ModelProvider, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, fmt.Errorf("inference: empty Ollama endpoint — the provider cannot reach an engine, so it refuses (docs/08 §2)")
	}
	if tools == nil {
		return nil, fmt.Errorf("inference: nil tool registry — a Code-bound Turn with no tools to call is not the Code capability (C11)")
	}
	names := tools.Names()
	if len(names) == 0 {
		return nil, fmt.Errorf("inference: empty tool registry — a Code-bound Turn with no tools to call is not the Code capability (C11)")
	}
	wire := make([]codeTool, 0, len(names))
	for _, name := range names {
		tool, _ := tools.Lookup(name)
		schema, ok := tools.Schema(name)
		if !ok {
			return nil, fmt.Errorf("inference: tool %q is registered with no schema (via plain "+
				"agent.Register, not RegisterWithSchema) — a Code-bound Turn refuses construction rather "+
				"than silently re-ship a placeholder parameters object (D-17, 24CODE-P47)", name)
		}
		wire = append(wire, codeTool{
			Type: "function",
			Function: codeToolFunction{
				Name:        tool.Name(),
				Description: tool.Description(),
				Parameters:  schema,
			},
		})
	}
	return &ollamaCodeProvider{
		endpoint: strings.TrimRight(endpoint, "/"),
		client: &http.Client{
			// Same two properties NewOllamaProvider's client carries (24SPILL-P15, 24SPILL-P10) —
			// cloned rather than shared, same precedent noProxyTransport's own doc comment states for
			// why a shared home would camouflage the census that defines the class.
			Transport:     noProxyTransport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		tools: wire,
	}, nil
}

// For binds the verified Session to a driveable Model — identical contract to ollamaProvider.For.
func (p *ollamaCodeProvider) For(_ context.Context, s router.Session) (agent.Model, error) {
	if s.Model.Name == "" {
		return nil, fmt.Errorf("inference: session carries no model name — nothing to drive")
	}
	return &ollamaCodeModel{provider: p, tag: s.Model.Name}, nil
}

// ollamaCodeModel drives one resolved Code-bound model.
type ollamaCodeModel struct {
	provider *ollamaCodeProvider
	tag      string

	// repairedCalls (D-33, 24CODE-P79) counts D-31-repaired tool calls dispatched by THIS model
	// instance -- one instance per Session (ollamaCodeProvider.For), so the counter is already scoped
	// to exactly the session D-33's property is about. Starts at 0; nextRepairedID increments before
	// reading, so the first synthesized id is "repaired-1", never "repaired-0".
	repairedCalls int
}

// nextRepairedID synthesizes a non-empty id for a D-31-repaired tool call, distinct from every other
// call's id (repaired or engine-supplied) within this session (D-33, 24CODE-P79) -- "exactly as if the
// engine had returned it cleanly" extended to the id field. The "repaired-" prefix is reserved: no real
// engine's own tool-call id is observed to take this shape, and it is never used for an ordinarily-
// returned call, so it cannot collide with an engine-supplied id. Monotonic per model instance, which
// is itself per-session (ollamaCodeProvider.For mints one ollamaCodeModel per Session), so two distinct
// repairs in the same session always synthesize two distinct ids.
func (m *ollamaCodeModel) nextRepairedID() string {
	m.repairedCalls++
	return fmt.Sprintf("repaired-%d", m.repairedCalls)
}

// contextBudgetByteDivisor is the frozen bytes-per-token estimate D-23 (`D-C13`, `24CODE-P57`) names:
// 3, not the prover's own 4 — the ruling's own reasoning is that 4 under-counts code. Never
// independently gated (G-CODEbd asserts the refusal EFFECT, not this arithmetic) but honoured here as
// the frozen derivation.
const contextBudgetByteDivisor = 3

// contextBudgetTokens is the pre-send refusal threshold (D-23): the output-reserved budget
// turnContextWindow - maxTurnTokens already pins (D-14/D-15) — 32768 - 16384 = 16384 tokens.
const contextBudgetTokens = turnContextWindow - maxTurnTokens

// codeHTTP500RetryBackoff is the pause before the one bound retry D-54 bind 4 (option 2, G-CODEbt)
// names: a resilience fallback for `24CODE-P73`'s still-undiagnosed, non-content-triggered engine
// HTTP 500, not a root-cause fix. A short, explicit value, same precedent as maxTurnTokens/
// oldToolResultByteBudget above — the gate deliberately does not assert this duration (a timing
// assertion here would be exactly the flaky-gate shape this package's own precedent avoids), only the
// retry count and the two outcomes it produces.
const codeHTTP500RetryBackoff = 500 * time.Millisecond

// toolCallParseErrorPrefix/toolCallParseErrorMid bracket the raw malformed arguments inside the
// engine's own diagnosed 500 body shape (D-31, `24CODE-P78` arc 1, `ops/CODE-P78-evidence/`):
// `error parsing tool call: raw='<args>', err=<errText>`. Exact inverse of that construction — never
// a regexp, so there is nothing to backtrack ambiguously over.
const (
	toolCallParseErrorPrefix = "error parsing tool call: raw='"
	toolCallParseErrorMid    = "', err="
)

// engineErrorMessage reads the `error.message` field a 500 body carries, same shape
// codeChatResponse.Error already names — independent of that larger struct so this can run on a raw
// body before the rest of Turn decides what else to do with it. Empty if raw isn't that shape at all.
func engineErrorMessage(raw []byte) string {
	var body struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Error == nil {
		return ""
	}
	return body.Error.Message
}

// parseEngineToolCallError splits the engine's diagnosed parse-error message back into the raw
// malformed arguments and the engine's own error text, or reports ok=false for any other message
// shape (an undiagnosed 500 this amendment does not touch, D-54/D-55's own territory). Uses the LAST
// occurrence of the mid marker so a raw payload that happens to contain the prefix text as ordinary
// string content still splits at the real boundary.
func parseEngineToolCallError(message string) (rawArgs, errText string, ok bool) {
	if !strings.HasPrefix(message, toolCallParseErrorPrefix) {
		return "", "", false
	}
	rest := message[len(toolCallParseErrorPrefix):]
	idx := strings.LastIndex(rest, toolCallParseErrorMid)
	if idx < 0 {
		return "", "", false
	}
	return rest[:idx], rest[idx+len(toolCallParseErrorMid):], true
}

// repairTrailingMalformedJSON is the ONLY repair D-31 permits: appending the closing `}`/`]` for
// whatever structural nesting is still open at the end of raw, in the correct reverse order, and
// nothing else — never a closing `"`, never a rewrite of any byte before the end. Tracks string-
// literal state (with backslash-escape handling) purely so brackets INSIDE a string's own content
// never get mistaken for structural nesting.
//
// G-CODEcw (24CODE-P96, RETRACTED/corrected 2026-11-15, CONTRACT.md's own "RETRACTED" paragraph): a
// raw text whose own last string literal never closes is UNREPAIRABLE, full stop — synthesizing a
// closing quote cannot distinguish "the value was complete, only the quote was cut off" from "the
// value itself was truncated mid-content" (both produce the identical raw-bytes shape), and
// dispatching on that guess is silent data loss (the exact defect 24CODE-P96 measured: a 59-of-97-byte
// truncated value closed, validated, and dispatched as if complete). This end-only repair therefore
// never touches an open trailing string; it falls through to repairOrRefuseMalformedToolCall's own
// refuse-and-echo path (G-CODEcv), same as any other unrepairable shape. A raw text that is NOT inside
// an open string at its end is untouched by this step, exactly G-CODEbx's own shape.
func repairTrailingMalformedJSON(raw string) ([]byte, bool) {
	var stack []byte
	inString := false
	escaped := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			stack = append(stack, c)
		case '}':
			if len(stack) > 0 && stack[len(stack)-1] == '{' {
				stack = stack[:len(stack)-1]
			}
		case ']':
			if len(stack) > 0 && stack[len(stack)-1] == '[' {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if inString {
		// Unrepairable — see this function's own doc comment (G-CODEcw, 24CODE-P96): closing the
		// string here cannot be told apart from guessing at truncated content.
		return nil, false
	}
	work := raw
	if len(stack) == 0 {
		// Nothing left structurally open — this isn't a "missing trailing closer" shape at all, so
		// there is no end-only repair to attempt.
		return nil, false
	}
	out := make([]byte, len(work), len(work)+len(stack))
	copy(out, work)
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == '{' {
			out = append(out, '}')
		} else {
			out = append(out, ']')
		}
	}
	if !json.Valid(out) {
		return nil, false
	}
	return out, true
}

// codeToolCallSchema is the minimal JSON-schema shape this package's own frozen per-tool schemas use
// (D-17, `services/codeagent/tools.go`'s `toolSchema` table): a top-level object's `properties`/
// `required`, recursing exactly one level into an array property's own `items` sub-schema (the only
// nesting any registered tool uses today, `edit`'s `ops[]`). Unexported — this is parsed fresh from
// each tool's own registered schema, never hand-authored, so it can never drift from D-17's table.
type codeToolCallSchema struct {
	Properties map[string]struct {
		Type  string              `json:"type"`
		Items *codeToolCallSchema `json:"items"`
	} `json:"properties"`
	Required []string `json:"required"`
}

// objectMatchesToolSchema reports whether obj could plausibly BE a call to the tool s describes: every
// key obj carries is one s.Properties names (no unknown top-level keys — this is what keeps, e.g., a
// repaired object carrying "ops" from also matching a tool like "list" whose own schema merely has no
// required fields), and every key s.Required names is present in obj. For an array-typed property
// whose schema carries its own Items sub-schema, every element must itself match that sub-schema the
// same way (D-17's own nested `required` on edit's `ops[]` entries).
func objectMatchesToolSchema(obj map[string]any, s codeToolCallSchema) bool {
	for key := range obj {
		if _, known := s.Properties[key]; !known {
			return false
		}
	}
	for _, req := range s.Required {
		if _, present := obj[req]; !present {
			return false
		}
	}
	for key, val := range obj {
		prop := s.Properties[key]
		if prop.Type != "array" || prop.Items == nil {
			continue
		}
		arr, ok := val.([]any)
		if !ok {
			return false
		}
		for _, item := range arr {
			itemObj, ok := item.(map[string]any)
			if !ok {
				return false
			}
			if !objectMatchesToolSchema(itemObj, *prop.Items) {
				return false
			}
		}
	}
	return true
}

// matchExactlyOneCodeTool reports the single registered tool whose frozen schema obj validates
// against, and how many tools matched at all (0, 1, or >1) — the caller refuses to dispatch on
// anything but exactly 1, never a guess among several (D-31's own "never dispatched on a guess").
func matchExactlyOneCodeTool(obj map[string]any, tools []codeTool) (name string, matches int) {
	for _, t := range tools {
		var s codeToolCallSchema
		if err := json.Unmarshal(t.Function.Parameters, &s); err != nil {
			continue
		}
		if objectMatchesToolSchema(obj, s) {
			matches++
			name = t.Function.Name
		}
	}
	return name, matches
}

// codePathPattern best-effort scrapes every `"path":"VALUE"` occurrence out of a malformed call's
// raw text (D-37, G-CODEch, `24CODE-P82` part 3) — a substring scan, not a JSON decode: the whole
// text never parses (that is WHY the call is unrepairable), but an individual op's own "path" key and
// value stay well-formed even when a LATER field in the SAME object (typically "data") is where the
// truncation actually falls.
var codePathPattern = regexp.MustCompile(`"path"\s*:\s*"([^"]*)"`)

// codePathsMentionedInRawArgs returns, in order, every path codePathPattern finds in rawArgs.
func codePathsMentionedInRawArgs(rawArgs string) []string {
	var paths []string
	for _, m := range codePathPattern.FindAllStringSubmatch(rawArgs, -1) {
		paths = append(paths, m[1])
	}
	return paths
}

// codeTopLevelKeys scans rawArgs as a best-effort token stream (never a full JSON decode — the text
// is malformed, that is why this exists at all) and returns the set of keys that appear as
// `"<key>":` at the OUTERMOST object level only — directly inside the leading `{`, at brace/bracket
// depth 1. A key nested inside an array element's own object (e.g. `edit`'s `ops[].path`) sits at
// depth 2+ and is excluded. This is what keeps one tool's required key from being satisfied by a
// DIFFERENT tool's unrelated nested field of the same name (D-38, `24CODE-P84`): `read`'s own
// `"path"` must never be "found" by reading inside `edit`'s own `ops[].path`. String contents are
// skipped over (tracking escapes) so a `{`/`}`/`"` inside a value never perturbs the depth count.
func codeTopLevelKeys(rawArgs string) map[string]bool {
	keys := map[string]bool{}
	depth := 0
	inString := false
	escaped := false
	keyStart := -1
	for i := 0; i < len(rawArgs); i++ {
		c := rawArgs[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
				if keyStart >= 0 {
					key := rawArgs[keyStart:i]
					j := i + 1
					for j < len(rawArgs) && (rawArgs[j] == ' ' || rawArgs[j] == '\t' || rawArgs[j] == '\n' || rawArgs[j] == '\r') {
						j++
					}
					if depth == 1 && j < len(rawArgs) && rawArgs[j] == ':' {
						keys[key] = true
					}
					keyStart = -1
				}
			}
			continue
		}
		switch c {
		case '"':
			inString = true
			keyStart = i + 1
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		}
	}
	return keys
}

// codeToolCallFromRawArgs makes a best-effort guess at which registered tool a malformed call's raw
// (unparseable as a whole) arguments text was FOR: the ONE tool whose own frozen schema's `required`
// keys are ALL present among rawArgs's OUTERMOST-level keys (`codeTopLevelKeys`) — never a strict
// decode, derived from the SAME registry every dispatchable call is validated against
// (`matchExactlyOneCodeTool`), never a hardcoded tool name. Returns "" if nothing matches, OR if MORE
// THAN ONE registered tool's required-key set fully matches: D-38 (`24CODE-P84`) — naming one of
// several equally-consistent tools is an arbitrary pick dressed as a diagnosis, not an honest answer.
// Ambiguous falls back to the caller's tool-blind generic description, the same as "nothing matched"
// always has.
func codeToolCallFromRawArgs(rawArgs string, tools []codeTool) string {
	present := codeTopLevelKeys(rawArgs)
	name := ""
	matches := 0
	for _, t := range tools {
		var s codeToolCallSchema
		if err := json.Unmarshal(t.Function.Parameters, &s); err != nil {
			continue
		}
		if len(s.Required) == 0 {
			continue
		}
		allPresent := true
		for _, key := range s.Required {
			if !present[key] {
				allPresent = false
				break
			}
		}
		if allPresent {
			matches++
			name = t.Function.Name
		}
	}
	if matches != 1 {
		return ""
	}
	return name
}

// codeDescribeWithPaths appends every path codePathsMentionedInRawArgs finds in rawArgs to base
// ("<base> for a, b"), or returns base unchanged when none are found — the path-naming half
// codeMalformedCallDescription and its tool-blind twin codeToolBlindCallDescription both share.
func codeDescribeWithPaths(base, rawArgs string) string {
	if paths := codePathsMentionedInRawArgs(rawArgs); len(paths) > 0 {
		return fmt.Sprintf("%s for %s", base, strings.Join(paths, ", "))
	}
	return base
}

// codeMalformedCallDescription best-effort names what an unrepairable or schema-invalid malformed
// call was FOR — the tool and every path its "path" keys named — so the refusal tells the model WHICH
// of its calls failed (D-37, `24CODE-P82` part 3): the malformed call itself never enters the
// transcript (nothing to dispatch, nothing to echo), so without this the model's own next-most-recent
// transcript entry (often an unrelated "read") reads as the actual failure. Falls back to the generic
// "tool call" / omits the path clause when nothing is found — a best-effort read, never a guess
// dressed as certainty.
func codeMalformedCallDescription(rawArgs string, tools []codeTool) string {
	desc := "tool call"
	if name := codeToolCallFromRawArgs(rawArgs, tools); name != "" {
		desc = fmt.Sprintf("%q call", name)
	}
	return codeDescribeWithPaths(desc, rawArgs)
}

// codeToolBlindCallDescription is codeMalformedCallDescription's own path-naming half, with the
// tool-name clause always omitted — used wherever a message would otherwise report a structural
// match count that could disagree with the name the TEXTUAL scan (codeToolCallFromRawArgs) guessed
// (D-41, `24CODE-P87`): a repaired call can satisfy one tool's required-key PRESENCE textually while
// the structural scan (matchExactlyOneCodeTool, which also rejects an unrecognised top-level key)
// rejects every tool, including that one. Naming no tool at all is always consistent with any match
// count, so this is the ONLY description ever paired with a non-1 structural match count.
func codeToolBlindCallDescription(rawArgs string) string {
	return codeDescribeWithPaths("tool call", rawArgs)
}

// codeCvRawArgsCap bounds how much of the model's own raw malformed arguments an unrepairable-call
// refusal echoes back verbatim (24CODE-P94 part 1, G-CODEcv) — generous enough for an ordinary
// malformed call to appear in full, but never an unbounded dump of an arbitrarily large payload (the
// same context-budget concern D-23/24CODE-P78 already guards elsewhere).
const codeCvRawArgsCap = 4000

// codeCvCapRawArgs returns rawArgs verbatim if it fits codeCvRawArgsCap, else a truncated prefix
// marked as such — the model's own bytes, never rewritten, only bounded.
func codeCvCapRawArgs(rawArgs string) string {
	if len(rawArgs) <= codeCvRawArgsCap {
		return rawArgs
	}
	return rawArgs[:codeCvRawArgsCap] + "...(truncated)"
}

// repairOrRefuseMalformedToolCall is D-31's own repair-or-refuse decision (`24CODE-P78` arc 1),
// widened by D-37 (`24CODE-P82` part 3) to name the tool and path(s) every refusal below was for.
// message is the engine's 500 `error.message` text. handled=false means message is not this
// diagnosed shape at all — the caller falls through to its own, unrelated 500 handling
// (D-54/D-55's territory, an undiagnosed content-free fault). handled=true always carries either a
// dispatchable ToolCall (G-CODEbw) or a non-fatal ToolCallRefused naming the failure, frozen substring
// "not applied" (G-CODEbx/by) — never both, never neither.
func repairOrRefuseMalformedToolCall(message string, tools []codeTool) (agent.Step, bool) {
	rawArgs, errText, ok := parseEngineToolCallError(message)
	if !ok {
		return agent.Step{}, false
	}
	desc := codeMalformedCallDescription(rawArgs, tools)

	repaired, repairOK := repairTrailingMalformedJSON(rawArgs)
	if !repairOK {
		// G-CODEcv (24CODE-P94 part 1): carry the model's own raw arguments back verbatim (capped) —
		// a prior refusal named the failure but discarded the payload, so recovering cost as much as
		// drafting the call from scratch (ops/CODE-P94-evidence/). Resend corrected; never re-read.
		return agent.Step{ToolCallRefused: fmt.Sprintf(
			"your last %s was malformed JSON (%s) and could not be repaired — not applied. "+
				"Resend it corrected, do not re-read the file(s) — your call was:\n%s",
			desc, errText, codeCvCapRawArgs(rawArgs))}, true
	}

	var obj map[string]any
	if err := json.Unmarshal(repaired, &obj); err != nil {
		return agent.Step{ToolCallRefused: fmt.Sprintf(
			"your last %s repaired to something other than a JSON object (%s) — not applied. "+
				"Resend it as valid JSON.", desc, err)}, true
	}

	name, matches := matchExactlyOneCodeTool(obj, tools)
	if matches != 1 {
		return agent.Step{ToolCallRefused: fmt.Sprintf(
			"your last %s was malformed JSON; the repaired version matched %d registered "+
				"tools' schemas (need exactly 1) — not applied. Resend it as valid JSON naming exactly "+
				"one tool's required arguments.", codeToolBlindCallDescription(rawArgs), matches)}, true
	}

	return agent.Step{ToolCall: &agent.ToolCall{Name: name, Args: repaired}}, true
}

// lengthTurnRecoveryNotice is D-37's own frozen recovery message (`24CODE-P82` part 3, the finding's
// own worked phrase, verbatim) — positive-fact wording only (D-C15's "never a word a reader could
// parse as a negation" rule, same precedent editDataWindowRef set), naming what happened ("exceeded",
// "output limit") so the model does not conclude its own last TOOL call was the problem.
const lengthTurnRecoveryNotice = "your reply exceeded the output limit and was discarded — continue with one tool call."

// lastMessageIsLengthRecoveryNotice reports whether transcript's own last message is EXACTLY the
// length-recovery notice a previous Turn call fed back — the two-strike bound's own detector,
// derived entirely from the transcript (Turn holds no state of its own across calls, same stateless
// shape every other property in this file already relies on): nothing else in this tree ever appends
// this exact text, so its presence there means the IMMEDIATELY PRECEDING Turn call already hit
// finish_reason:"length" once, with nothing (no tool call, no stop turn) in between.
func lastMessageIsLengthRecoveryNotice(transcript []agent.Message) bool {
	if len(transcript) == 0 {
		return false
	}
	last := transcript[len(transcript)-1]
	return last.Role == agent.User && last.Content == lengthTurnRecoveryNotice
}

// estimateTranscriptTokens roughly sizes the outgoing prompt from its raw message bytes — a
// deliberately simple pre-send estimate (D-23), never the engine's own real tokenizer count, honest
// enough only to refuse BEFORE a request leaves this layer rather than let the engine silently
// front-truncate a prompt that is actually too large.
func estimateTranscriptTokens(transcript []agent.Message) int {
	total := 0
	for _, t := range transcript {
		total += len(t.Content)
		total += len(t.Reasoning) // D-32 (24CODE-P78 arc 2): replayed reasoning sizes the budget too
		for _, tc := range t.ToolCalls {
			total += len(tc.Name) + len(tc.Args)
		}
	}
	return total / contextBudgetByteDivisor
}

// Turn sends the running transcript as native tool-calling input — no response_format, no
// claimsSchema, no systemGuide (D-16) — and translates the reply back to an agent.Step: a tool_calls
// reply becomes a ToolCall (checked FIRST, before finish_reason, so stray content alongside it is
// never misread as a finished answer); an ordinary "stop" with content becomes Final; "length" is
// D-14's existing truncation error; anything else is a Turn error, never a silent Final.
//
// Before any of that: a pre-send context-budget check (D-23, `D-C13`, `24CODE-P57`) — the prover's own
// named worst case is a silent front-truncation that drops the original task message with no error
// signal at all, so this refuses BEFORE the network call rather than let the engine do that.
func (m *ollamaCodeModel) Turn(ctx context.Context, transcript []agent.Message) (agent.Step, error) {
	if est := estimateTranscriptTokens(transcript); est > contextBudgetTokens {
		return agent.Step{}, fmt.Errorf("inference: request would exceed the context budget (%d est. tokens > %d)", est, contextBudgetTokens)
	}

	// D-C15 (G-CODEbk): the loop's own step-cap closing turn is the LAST message in transcript and
	// carries NoTools — this Turn must not offer the engine anything to call on that one request, so it
	// cannot itself extend the loop. No other turn in this tree ever sets it.
	noTools := len(transcript) > 0 && transcript[len(transcript)-1].NoTools

	msgs := make([]chatMessage, 0, len(transcript))
	for _, t := range transcript {
		cm := chatMessage{Role: openAIRole(t.Role), Content: t.Content, ToolCallID: t.ToolCallID}
		if len(t.ToolCalls) > 0 {
			// D-21 (24CODE-P54): echo the engine's own prior call back verbatim — id, name and
			// arguments exactly as agent.Loop.Run recorded them, never re-derived — so the "tool"
			// message that follows has an assistant "tool_calls" entry to be paired against.
			wire := make([]chatToolCallWire, 0, len(t.ToolCalls))
			for _, tc := range t.ToolCalls {
				w := chatToolCallWire{ID: tc.ID, Type: "function"}
				w.Function.Name = tc.Name
				w.Function.Arguments = string(tc.Args)
				wire = append(wire, w)
			}
			cm.ToolCalls = wire
			// D-32 (24CODE-P78 arc 2, G-CODEbz): replay this turn's own reasoning byte-identical —
			// windowTranscript has already dropped it once the exchange ages past the two-most-recent
			// bar, so there is nothing more to decide here.
			cm.Reasoning = t.Reasoning
		}
		msgs = append(msgs, cm)
	}

	chatReq := codeChatRequest{
		Model:           m.tag,
		Messages:        msgs,
		Stream:          false,
		Temperature:     0,
		Seed:            deterministicSeed,
		MaxTokens:       maxTurnTokens,
		ReasoningEffort: reasoningEffort,
		Options:         chatOptions{NumCtx: turnContextWindow},
		Tools:           m.provider.tools,
		ToolChoice:      "auto",
	}
	if noTools {
		chatReq.Tools = nil
		chatReq.ToolChoice = "none"
	}

	body, err := json.Marshal(chatReq)
	if err != nil {
		return agent.Step{}, fmt.Errorf("inference: marshalling code chat request: %w", err)
	}

	// D-54 bind 4 (option 2, G-CODEbt, 24CODE-P73), WIDENED round r442 (D-55 option 2, 24CODE-P73): two
	// bound retries on an HTTP 500 from the engine host — a resilience fallback for a measured,
	// still-undiagnosed intermittent fault, never a root-cause fix, and never a fourth attempt
	// (docs/04 #1, every loop in this tree is bounded). The widen is the D-55 option-2 probe's own
	// measurement that a width-2 double-fault (two consecutive 500s) is common enough to matter
	// (~55% of post-retry outcomes across the combined sample). Any other failure shape (a non-500
	// status, a transport error) is not retried at all — D-54's own text names "an HTTP 500 from the
	// engine" specifically.
	var resp *http.Response
	var raw []byte
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.provider.endpoint+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return agent.Step{}, fmt.Errorf("inference: building code chat request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err = m.provider.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path
		if err != nil {
			return agent.Step{}, transportFailure(ctx, m.provider.endpoint, err)
		}
		raw, _ = io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == http.StatusInternalServerError {
			// D-31 (24CODE-P78 arc 1): a 500 carrying this ONE diagnosed, content-ful shape —
			// the engine naming exactly what it could not parse — is never retried: the model's own
			// malformed JSON would reproduce it identically on every attempt, so retrying would only
			// waste the bound D-54/D-55 already spends on a genuinely undiagnosed, content-free fault.
			if _, _, ok := parseEngineToolCallError(engineErrorMessage(raw)); ok {
				break
			}
		}

		if resp.StatusCode != http.StatusInternalServerError || attempt == 2 {
			break
		}
		time.Sleep(codeHTTP500RetryBackoff)
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusInternalServerError {
			if step, handled := repairOrRefuseMalformedToolCall(engineErrorMessage(raw), m.provider.tools); handled {
				// D-33 (24CODE-P79): a dispatchable repaired call carries no id of its own
				// (repairOrRefuseMalformedToolCall never sets one) -- synthesize one here, at the one
				// call site that mints a repaired ToolCall, so the refusal path above (which carries
				// no ToolCall at all) is never touched.
				if step.ToolCall != nil {
					step.ToolCall.ID = m.nextRepairedID()
				}
				return step, nil
			}
		}
		return agent.Step{}, hostFailure(fmt.Sprintf("the engine host returned HTTP %d", resp.StatusCode), raw)
	}

	var cr codeChatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return agent.Step{}, hostFailure("the engine host's reply is not the JSON this layer asked for", raw)
	}
	if cr.Error != nil {
		return agent.Step{}, hostFailure("the engine host reported an error", []byte(cr.Error.Message))
	}
	if len(cr.Choices) == 0 {
		return agent.Step{}, fmt.Errorf("inference: engine returned no content")
	}

	choice := cr.Choices[0]
	if len(choice.Message.ToolCalls) > 0 {
		tc := choice.Message.ToolCalls[0]
		// tc.ID is the engine's own call identifier — carried onto agent.ToolCall.ID (D-21,
		// 24CODE-P54) so Loop.Run can echo it back on both halves of the next request's pairing,
		// rather than discarding it as this read used to.
		// D-32 (24CODE-P78 arc 2): the engine's own reasoning for this turn travels onto the Step so
		// Loop.Run can carry it into the Assistant transcript message it appends (G-CODEbz).
		return agent.Step{
			ToolCall:  &agent.ToolCall{ID: tc.ID, Name: tc.Function.Name, Args: []byte(tc.Function.Arguments)},
			Reasoning: choice.Message.Reasoning,
		}, nil
	}
	switch choice.FinishReason {
	case "length":
		// D-14 item 2 (24CODE-P40): a reply cut off by maxTurnTokens is never applied as a Step, even
		// when its content happens to be syntactically complete — it is a budget-truncated fragment.
		// D-37 widens this into a two-strike rule (`24CODE-P82` part 3): the FIRST length in a row is
		// recoverable — fed back as a new, genuinely informative transcript message via the SAME
		// non-fatal mechanism D-31's own ToolCallRefused already uses — so the loop continues; only a
		// SECOND, CONSECUTIVE length ends the task as a terminal error, exactly as a single one did
		// before this widening.
		if lastMessageIsLengthRecoveryNotice(transcript) {
			// D-42 (24CODE-P89): wraps agent.ErrTwoStrikeLengthTerminal so Loop.Run can route this
			// specific terminal to its own forced closing turn via errors.Is, without parsing this
			// message's text or knowing anything about finish_reason/maxTurnTokens.
			return agent.Step{}, fmt.Errorf("inference: engine reply was truncated at the %d-token output bound (finish_reason \"length\") twice in a row: %w", maxTurnTokens, agent.ErrTwoStrikeLengthTerminal)
		}
		return agent.Step{ToolCallRefused: lengthTurnRecoveryNotice}, nil
	case "stop":
		if strings.TrimSpace(choice.Message.Content) == "" {
			return agent.Step{}, fmt.Errorf("inference: engine returned no content")
		}
		// Unlike ollama.go's Turn, this is the model's own prose answer, not a claims-JSON payload —
		// extractJSONObject's fence-stripping is the ask/report path's fix for a different shape and
		// would corrupt Code prose that happens to contain a brace (e.g. a quoted code snippet).
		return agent.Step{Final: choice.Message.Content}, nil
	default:
		return agent.Step{}, fmt.Errorf("inference: engine returned finish_reason %q with no tool call — refusing to treat it as a silent final answer", choice.FinishReason)
	}
}
