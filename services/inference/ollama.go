package inference

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"brain/core/opaque"
	"brain/core/wallablate"
	"brain/services/agent"
	"brain/services/router"
)

// ollamaProvider is the production agent.ModelProvider (docs/08 §2): it binds a resolved,
// artefact-verified router.Session to a callable agent.Model driven by real weights through Ollama's
// OpenAI-compatible endpoint (docs/01 §3). It is the ONE place an Entry becomes a Model in the field —
// the verb handlers depend on the agent.ModelProvider interface, never on this concrete engine.
type ollamaProvider struct {
	endpoint string // OpenAI-compatible base, e.g. http://127.0.0.1:11434/v1
	client   *http.Client
}

// NewOllamaProvider constructs the LIVE provider against an OpenAI-compatible endpoint. It refuses an
// empty endpoint — a provider that cannot reach an engine is not a provider (the fail-closed shape of
// router.New). No network call happens here: binding is per-Session, in For.
func NewOllamaProvider(endpoint string) (agent.ModelProvider, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, fmt.Errorf("inference: empty Ollama endpoint — the provider cannot reach an engine, so it refuses (docs/08 §2)")
	}
	return &ollamaProvider{
		endpoint: strings.TrimRight(endpoint, "/"),
		client: &http.Client{
			// AND NOWHERE AN AMBIENT PROXY VARIABLE RE-TARGETS IT EITHER (24SPILL-P15, the same property one
			// layer down). `http.DefaultTransport` — what an `http.Client` with no Transport uses — sets
			// `Proxy: http.ProxyFromEnvironment`, so `http_proxy`/`HTTPS_PROXY` and darwin's system network
			// configuration choose the socket while this package's configured URL is obeyed as a STRING.
			//
			// THIS IS NOT A LIVE HOLE IN THIS CLIENT TODAY AND IT IS STILL THE FIX. Go's `httpproxy.useProxy`
			// exempts loopback, so at `defaultOllamaEndpoint` the standard library declines to proxy and an
			// arm asserting it would be green by construction — `gates/remote-host/CONTRACT.md` §7 declares
			// exactly that, and `H-r54-4` records the LATENT EXTENSION that discharges it: point
			// `SC_OLLAMA_ENDPOINT` off-loopback, a configuration `cmd/scd/endpoint.go` supports, and ALL
			// THREE of this appliance's outbound clients proxy, Go included. The reviewer wrote the
			// discharge condition down: *a fix at the CLIENT in all three languages discharges this; a fix
			// that satisfies `G-RH-h`'s three arms does not.* `ingestion/embed.py` is where the property was
			// MEASURED false (Python has no loopback exemption); this is the same property at the member of
			// the class where the standard library happens to be holding it up. ⭐ A CLEARED PROBE IS
			// CLEARED FOR A CENSUS, AND THE CENSUS MOVES — pass 85's C7 cleared this channel for the two Go
			// clients, correctly, and nothing re-runs a prover's CLEARED column when the endpoint changes.
			//
			// `Proxy: nil` is "never proxy", read on every request by the transport itself — not a list of
			// variable names refused, which is fail-OPEN on every name its author did not think of and
			// cannot reach a system-configured proxy at all. Cloned from the default so the dial, pool and
			// timeout behaviour of the field client is unchanged; the ONE field that differs is this one.
			Transport: noProxyTransport(),
			// THE APPLIANCE'S OUTBOUND HTTP GOES WHERE ITS OWN CONFIGURATION POINTS AND NOWHERE A REMOTE
			// PEER REDIRECTS IT (24SPILL-P10). `docs/00`'s transmit row is "Nothing leaves the box" and §1
			// says the box is provisioned while briefly online, then RUNS DARK, and that IT CAN BE CAPTURED.
			//
			// WHAT WAS MEASURED, AND IT IS THE LARGER PAYLOAD OF THE TWO CLIENTS. With the configured
			// endpoint on loopback and the host answering 307 at it, Go re-sends the body on 307/308: the
			// prover posted 1056 bytes of the REQUEST — the prompt, the retrieved corpus chunks, and the
			// operator's question (verbs.go composes them) — to this box's non-loopback LAN address, and
			// `Turn` returned err == nil. NOTHING BELOW THIS LINE CONFINES IT: `services/sandbox` builds the
			// Seatbelt `(deny network*)` profile for the COMPUTE verb's GENERATED CODE, not for the daemon,
			// so the destination was any host `scd` can route to.
			//
			// "LOOPBACK-ONLY" IS A PROPERTY OF THE CONFIGURED ENDPOINT, NOT OF THE CONNECTION. The
			// confinement documented at `cmd/scd/verbs_prod.go:34` binds `defaultOllamaEndpoint`; it does
			// not bind the socket that actually carries the mission text, because the redirect target is
			// chosen by whatever answers on the endpoint.
			//
			// AND THE SILENCE IS WHY NO OBSERVER IN THE TREE CAUGHT IT. There is no error and no log line
			// on this leg — it is an outbound connection on the SUCCESS path, and every gate watching a
			// CHANNEL is looking at the wrong KIND of thing. Worse than silent: the off-endpoint host's
			// answer came back through this method as a completed turn, so the appliance would have served
			// a reply from a host the loadout never pinned.
			//
			// WHY ErrUseLastResponse AND NOT AN ERROR OF OUR OWN: it turns a 3xx into an ordinary non-200,
			// which takes the withholding path below (hostFailure) that already exists — the two halves of
			// this file's fix compose instead of each needing its own branch. It also leaves every
			// *url.Error carrying a URL THIS PACKAGE composed from its own configuration, never one the host
			// chose. The sibling client states both reasons verbatim (services/guard/content_ollama.go:35).
			//
			// [b55, 2026-08-02: THE SECOND REASON IS FALSE AS WRITTEN AND IS NO LONGER WHAT MAKES THE `%w`
			// BELOW SAFE. It is a sentence about `*url.Error`.URL; the socket's bytes are in `.Err`, and
			// http.Client parses the `Location` header at the top of its redirect loop, BEFORE it consults
			// this policy at all — so a well-formed 307 whose Location is a valid header line and an
			// invalid URL produced `failed to parse Location header "<the host's bytes>"` at HEAD, through
			// this client, with the refusal in place. MEASURED, not reasoned. The first reason stands and
			// is untouched; what makes the transport error safe now is transportFailure, and this field's
			// job is what `24SPILL-P10` says it is — the DESTINATION, not the disclosure.]
			//
			// Ollama does not redirect, so nothing in the field changes — that is the argument that this is
			// FREE, and it was never the argument that the hole was unreal.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// noProxyTransport is `http.DefaultTransport` with the one field that lets something other than this
// package choose the destination removed: `Proxy`. Everything else — the dialer, the keep-alive pool, the
// TLS and expect-continue timeouts — is the standard library's, cloned rather than re-declared so this
// client's field behaviour is the default's in every respect except the one 24SPILL-P15 is about.
//
// IT IS DELIBERATELY DUPLICATED IN services/guard/content_ollama.go RATHER THAN SHARED. b54 measured that
// ⭐ A SHARED HOME FOR A CLASS CAN RED THE VERY CENSUS THAT DEFINES THE CLASS: `gates/remote-host`'s
// perimeter (`G-RH-a`) is *every linked package that imports an outbound-capable package*, so a new package
// existing only to hold this would enter the census as a member and have to be rostered or declared
// server-only, neither of which is true of it. b55 set the same precedent for `transportFailure` and b56
// for the default endpoint literal — the rule this tree has converged on is that a two-line safety property
// is stated at each member of the class, in full, and the CENSUS is what keeps the members enumerated.
func noProxyTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return tr
}

// For binds the verified Session to a driveable Model. It NEVER re-verifies the blob — router.Serve
// already hashed it against the attested digest and refused otherwise (§2.3). It reads the served
// model's identity (Session.Model.Name, which the loadout set to the Ollama tag).
//
// [24LOADOUT-P4, 2026-08-02: THE SENTENCE THAT USED TO CLOSE THIS COMMENT WAS FALSE AND IS STRUCK RATHER
// THAN QUIETLY DELETED. It read: *"so the client drives exactly the artefact the router verified — no
// name-to-name indirection where a swap could hide."* What this line hands the engine is `s.Model.Name`, A
// TAG, and the engine resolves that tag in ITS OWN store. The router verified bytes on THIS box's
// filesystem. Prover pass 89 measured the two being different artefacts under one tag, end to end, with
// §2.3 alive and fail-closed throughout and a `T1` producer envelope on the answer. The indirection this
// sentence denied is exactly what the line does; what closes it is `BindStoreToEngine` in
// `artefact_binding.go`, wired into the router's TWO seams, which refuse BEFORE `Serve` returns a Session —
// so by the time this method is reached, the claim is true because something made it true, not because a
// comment said so. ⭐ A COMMENT IS NOT EVIDENCE.]
//
// [24LOADOUT-P5/-P6, 2026-08-02: AND THE CLAIM ABOVE IS BOUNDED, WHICH IS WHY IT IS NOT RE-STATED AS A
// GUARANTEE. What the binding establishes at the far end is the engine's own REPORT of a manifest name,
// re-established on every ask (`EstablishAtEngine`) but not deeper than the peer chose to answer. So the
// tag this line hands the engine resolves in the engine's own store, and the appliance no longer claims the
// roster tier for the tokens that come back — `router.Session.AttestedTier` is where that is decided and
// why. The indirection is bounded and disclosed; it is not gone.]
func (p *ollamaProvider) For(_ context.Context, s router.Session) (agent.Model, error) {
	if s.Model.Name == "" {
		return nil, fmt.Errorf("inference: session carries no model name — nothing to drive")
	}
	return &ollamaModel{provider: p, tag: s.Model.Name}, nil
}

// ollamaModel drives one resolved model. Turn is the only method the agent loop calls (agent.Model).
type ollamaModel struct {
	provider *ollamaProvider
	tag      string // the Ollama tag the router verified — what we ask the engine to run
}

// claimsSchema forces the engine's reply into the builder's model-output shape
// ({claims:[{text,citations,class}]}, verbs.go modelOutput) so cmd/scd parses it without coaxing prose.
// class is an enum of the closed provenance set the grounding algebra acts on (envelope.Class); a value
// outside it never becomes a shipped class (AssembleAnswer → envelope.New refuses). This shapes only
// FORM — the model's proposed class is still just a proposal; grounding downgrades an uncited measured
// claim regardless (docs/00 §3). Ollama honours this via its OpenAI-compatible json_schema support.
var claimsSchema = map[string]any{
	"name":   "grounded_claims",
	"strict": true,
	"schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"claims": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"text":      map[string]any{"type": "string"},
						"citations": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"class":     map[string]any{"type": "string", "enum": []string{"measured", "inferred", "ungrounded"}},
					},
					"required":             []string{"text", "citations", "class"},
					"additionalProperties": false,
				},
			},
		},
		"required":             []string{"claims"},
		"additionalProperties": false,
	},
}

// systemGuide tells the engine the output contract the schema enforces, in words — belt and braces, and
// the human-readable half of what the schema says. It is NOT where grounding is enforced (docs/00 §42:
// the prompt asks, the algebra enforces); the served ask/report prompt already carries the answer
// instruction, and this only fixes the RESPONSE SHAPE the builder's parse expects.
const systemGuide = "Reply ONLY as a JSON object {\"claims\":[{\"text\":string,\"citations\":[string]," +
	"\"class\":\"measured|inferred|ungrounded\"}]}. Cite an id only from the provided corpus context; use " +
	"class \"measured\" only for a claim taken from a cited corpus chunk, otherwise \"ungrounded\"."

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// ToolCalls and ToolCallID are D-21's wire pairing (24CODE-P54) — populated only by the Code-bound
	// path (ollama_code.go's Turn, from an agent.Message's own ToolCalls/ToolCallID); the ask/report
	// path's registry is always empty (cmd/scd/compute.go, cmd/scd/verbs.go), so Loop.Run never
	// produces a transcript with either set and these stay omitted there, byte-for-byte unchanged.
	ToolCalls  []chatToolCallWire `json:"tool_calls,omitempty"`
	ToolCallID string             `json:"tool_call_id,omitempty"`
	// Reasoning is D-32's wire pairing (24CODE-P78 arc 2) — populated only by the Code-bound path
	// (ollama_code.go's Turn, from an agent.Message's own Reasoning), only on a tool-call-carrying
	// turn, and only when the engine itself returned one for that turn. omitempty so the ask/report
	// path, which never sets it, emits byte-for-byte what it always has.
	Reasoning string `json:"reasoning,omitempty"`
}

// chatToolCallWire is one entry of an assistant message's "tool_calls" array — the OpenAI/Ollama
// wire shape docs/08 §2 names, echoed back verbatim from what the engine itself returned (D-21,
// 24CODE-P54): never re-derived, renamed, or re-serialized from a re-parsed value.
type chatToolCallWire struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// chatOptions carries Ollama's engine-level request options. NumCtx lives here (Ollama's native
// `/api/chat` endpoint takes it nested inside "options"; the OpenAI-compatible endpoint this client
// calls accepts the same object as a passthrough) rather than at the top level, matching D-15/D-C6's
// own wire note that the field's path is the builder's choice and only its name is pinned.
type chatOptions struct {
	NumCtx int `json:"num_ctx"`
}

type chatRequest struct {
	Model          string         `json:"model"`
	Messages       []chatMessage  `json:"messages"`
	Stream         bool           `json:"stream"`
	Temperature    float64        `json:"temperature"`
	Seed           int            `json:"seed"`
	MaxTokens      int            `json:"max_tokens"`
	Options        chatOptions    `json:"options"`
	ResponseFormat map[string]any `json:"response_format,omitempty"`
	// ReasoningEffort is sent by the compose call (complete.go, ComposeText; `24L38-P3`) and by the
	// Code-bound Turn (ollama_code.go, D-15 / G-CODEan). Empty — omitted from the request — everywhere
	// else, so the ANSWER and attribution requests are byte-identical to what they were before this
	// field existed.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

// reasoningEffort and turnContextWindow are D-15/D-C6's frozen candidate-definition constants
// (`24CODE-P44`, HIGH; ruled by the operator's hand 2026-10-14 12:08, recorded in full at
// docs/07-APP-API.md's D-C6 entry). C11 names an explicit context window and a pinned reasoning
// level "requirements, not tuning" — gpt-oss's published coding scores were reproduced only with
// native tool-calling, an explicit window AND a pinned reasoning level together, and until this
// change neither field existed anywhere on the wire, so every real Turn call ran at whatever Ollama's
// own unset default was. Frozen like deterministicSeed below, not a knob.
const reasoningEffort = "high"
const turnContextWindow = 32768

// maxTurnTokens is the fixed output bound on every Turn request (24CODE-P40/D-14, HIGH; re-derived
// under D-15/D-C6, 24CODE-P44). Run-1 of Q-CODE-EVAL measured a real engine run ONE `/chat/completions`
// turn for ~100 minutes and 250,392 tokens after the driver's own watchdog had closed the client,
// because this request carried no bound at all and an engine whose decode never emits EOS (a
// grammar-constrained temperature-0 decode can simply never stop) then holds the appliance's single
// inference slot indefinitely.
//
// D-14's original arithmetic (recorded in full at docs/07-APP-API.md's D-14 entry) sized this off the
// largest legitimate Turn output the gates' own NON-REASONING scripted corpus is measured to produce —
// 1,638 bytes (gates/L3.8/g_l38_x10_composed_prose_test.go's `l38ComposeQuestion`), roughly 410 tokens
// at 4 bytes/token, ×4 headroom, rounded up to 2048. That arithmetic never priced in reasoningEffort
// above: a model reasoning at HIGH effort spends output tokens on a chain-of-thought BEFORE its
// answer, a cost no non-reasoning corpus measurement can see. D-15/D-C6 re-derives the floor to 16384 —
// 8x D-14's original ceiling, comfortably above the 8192 floor the ruling names, sized to cover a
// high-reasoning chain-of-thought on top of the same scripted-corpus answer ceiling D-14 measured.
// Frozen like deterministicSeed below, not a knob.
const maxTurnTokens = 16384

// askRetrievalEffortThresholdBytes and askLoweredReasoningEffort are `24COST-P8`/`D-48`'s builder-measured
// recording obligation (`gates/ask-retrieval-effort/CONTRACT.md` §1-2; ruled 2026-10-17, delegated).
// Originally (`D-48` bind (1)): below this threshold, ASK-class turns kept `reasoning_effort: "high"`
// unchanged; at or above it, a lower value was sent instead, with `maxTurnTokens` untouched on both
// branches. **Retired by `24COST-P13`/`D-64` bind (1), 2026-10-23**: an ordinary, byte-small funnel ask
// still ran at `"high"` and died at the output bound, so no byte threshold can bound a model's own
// chain-of-thought length — ASK-class turns now send `"low"` unconditionally and this constant is no
// longer read by `Turn`. Kept, unreferenced, as the frozen derivation record (`D-64` bind 4: "the
// threshold constant ... survive[s] this amendment"). Scoped to `(*ollamaModel).Turn` only, by
// construction — `(*ollamaCodeModel).Turn` (ollama_code.go) is a different Go type this constant is never
// referenced from.
//
// THE DERIVATION. Two measured data points bound this threshold, not a guess: (a) the real failure
// (`24COST-P8`, l39c, 2026-10-17) — a whole-document summary ask fused 150 chunks to 74,058 bytes of
// retrieval text and hit `finish_reason: "length"` at `reasoning_effort: "high"` twice; (b) the common,
// already-working case's own measured ceiling — an ORDINARY (non-whole-document) ask keeps at most
// `knowledge.RerankedMax` (8) chunks after rerank/trim (`cmd/scd/verbs.go`'s `retrieveKnown`), each
// bounded at `ingestion/ingest.py`'s `_CHUNK_CHAR_LIMIT` (4,500 chars) — an 8 x 4,500 = 36,000-byte
// theoretical ceiling even in the worst case where every kept chunk is maximally sized, and `24PERF-P2`
// measured real narrow asks on this exact build completing well within budget at `"high"` (258s/61s).
// 40,000 sits with clean headroom above that 36,000-byte worst-case ordinary ceiling (so the proven-good
// path never crosses into the lowered branch) and comfortably below the measured 74,058-byte failure (so
// the exact case that failed is caught). `D-48`'s own starting candidate for the lowered value was
// `"medium"` — but two LIVE operator asks at 47,987 bytes (well inside this 40,000+ band, under the
// 74,058-byte size that succeeded at `"medium"`) still hit the 16,384-token output bound twice at
// `"medium"`, ~5 minutes each (`24COST-P11`). `D-51` (`ops/conductor/DECISIONS-LOG.md`, ruled 2026-10-18,
// delegated) re-derives the lowered value to `"low"` instead: the per-claim veto's correctness is
// deterministic regardless of effort (a lower-effort draft can under-propose claims, producing more
// refusals, but never serves an ungrounded one), and the record already carries a positive data point at
// `"low"` on this exact model (`D-49`'s 21k-token whole-document probe: 34s, 801 completion tokens).
// `D-51` bind (2) still owes a fresh several-ask re-measurement at `"low"` against the 16384 ceiling,
// the same discipline `D-C6`/`D-48` used to derive it — named as a HOLE below, not a silent assumption.
const askRetrievalEffortThresholdBytes = 40000
const askLoweredReasoningEffort = "low"

// askContextBudgetBytes is the ASK-path pre-send refusal threshold (`24COST-P9`/`D-50` bind 3,
// `gates/ask-context-budget/CONTRACT.md` §1): the real rendered transcript is bounded against
// turnContextWindow minus the maxTurnTokens output reserve, in bytes. Reuses ollama_code.go's own D-23
// constants (contextBudgetTokens, contextBudgetByteDivisor) by reference — one source of truth for the
// byte ceiling, not a second hand-picked number — scoped to (*ollamaModel).Turn only, exactly as
// askRetrievalEffortThresholdBytes above is: (*ollamaCodeModel).Turn keeps its own pre-existing,
// untouched D-23 guard.
const askContextBudgetBytes = contextBudgetTokens * contextBudgetByteDivisor

// transcriptContentBytes sums the byte length of every message's Content in transcript — the retrieval-
// size "equivalent" signal CONTRACT.md §1 names: measured off the transcript Turn itself receives
// (dominated by the same contextText `cmd/scd/verbs.go:1605` folds into one task string), never threaded
// in as a new parameter across agent.Model's shared interface.
func transcriptContentBytes(transcript []agent.Message) int {
	n := 0
	for _, t := range transcript {
		n += len(t.Content)
	}
	return n
}

// deterministicSeed is fixed, not random: Temperature 0 alone does not guarantee byte-identical
// output across separate calls on a batched/parallel inference backend (llama.cpp/Metal's
// non-associative floating-point accumulation order is a documented source of run-to-run drift even
// under greedy decoding) — Ollama's OpenAI-compatible endpoint also accepts `seed`, and pinning it
// removes one more axis of variance between an eval "before" and "after" (26AUG-RET, Dave's
// DIRECTIVE 2026-08-31 step 2a: "pin the generator to deterministic settings... whatever the
// runtime exposes"). Fixed rather than configurable: this product's own design principle is that
// refusal and grounding are system properties, never a generator utterance (docs/00 §6) — a fixed
// seed is consistent with that stance, not a special eval-only mode.
const deterministicSeed = 42

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		// FinishReason is D-14 item 2's own signal (24CODE-P40): a value of "length" means the engine
		// stopped because maxTurnTokens was reached, not because the model finished — the content, even
		// if it happens to parse as syntactically complete JSON, is a budget-truncated fragment, never
		// the model's honest, finished answer.
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Turn drives one model turn: it sends the running transcript to the engine and returns the reply as a
// final Step. The returned Final is the model's proposed claims JSON, which the caller parses and then
// GROUNDS — the loop never rewrites it (docs/00 §2). Errors (unreachable engine, HTTP error, engine
// error, empty reply) surface as loop errors, never a fabricated answer.
func (m *ollamaModel) Turn(ctx context.Context, transcript []agent.Message) (agent.Step, error) {
	msgs := make([]chatMessage, 0, len(transcript)+1)
	msgs = append(msgs, chatMessage{Role: "system", Content: systemGuide})
	for _, t := range transcript {
		msgs = append(msgs, chatMessage{Role: openAIRole(t.Role), Content: t.Content})
	}

	// 24COST-P9/D-50 bind 3: the real rendered transcript is bounded against turnContextWindow's output
	// headroom BEFORE any request is built — never a silently-sent over-window prompt for Ollama to
	// truncate server-side with no finish_reason and no error (a failure class D-48's output-side
	// maxTurnTokens/finish_reason mechanism cannot see, because by the time a truncated-but-unflagged
	// answer comes back, the input the model never actually saw is already gone).
	transcriptBytes := transcriptContentBytes(transcript)
	if transcriptBytes > askContextBudgetBytes {
		return agent.Step{}, AskContextBudgetExceededError{TranscriptBytes: transcriptBytes, BudgetBytes: askContextBudgetBytes}
	}

	// 24COST-P8/D-48, retired by 24COST-P13/D-64 bind 1: the byte-threshold branch's DISTINCTION is gone
	// for ASK-class turns — D-64 LIVE-measured an ordinary, byte-small funnel ask (well under
	// askRetrievalEffortThresholdBytes) still running at "high" and dying at the output bound, because
	// gpt-oss:20b's chain-of-thought length at "high" is a function of the model's own reasoning
	// behaviour on the question, not of transcript size, so no byte threshold can bound it. Every
	// ASK-class Turn call now sends reasoning_effort "low" unconditionally.
	effort := askLoweredReasoningEffort
	// 24RETR-P43 unit 1 (gates/wall-ablate/CONTRACT.md §1): measurement-only override, armed only on a
	// staged/dev boot (core/wallablate.Arm's own staged gate) — D-64/24COST-P13's unconditional "low"
	// for every ASK-class Turn still governs production.
	if wallablate.Ablated(wallablate.GuardEffortLow) {
		effort = reasoningEffort
	}
	log.Printf("scd: effort-trace effort=%s transcript_bytes=%d", effort, transcriptBytes)

	body, err := json.Marshal(chatRequest{
		Model:           m.tag,
		Messages:        msgs,
		Stream:          false,
		Temperature:     0,
		Seed:            deterministicSeed,
		MaxTokens:       maxTurnTokens,
		ReasoningEffort: effort,
		Options:         chatOptions{NumCtx: turnContextWindow},
		ResponseFormat:  map[string]any{"type": "json_schema", "json_schema": claimsSchema},
	})
	if err != nil {
		return agent.Step{}, fmt.Errorf("inference: marshalling chat request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.provider.endpoint+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return agent.Step{}, fmt.Errorf("inference: building chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.provider.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path
	if err != nil {
		// THE WITHHOLDING STARTS HERE, AT THE CALL, AND NOT AT THE RESPONSE (24SPILL-P11 — see
		// transportFailure). This line used to be `fmt.Errorf("… %w", err)`, and the boundary comment
		// twelve lines below — "FROM HERE DOWN EVERY BYTE IS THE HOST'S" — was written one line too low:
		// a *url.Error carries .URL AND .Err, and net/http fills .Err with what it read off the socket.
		return agent.Step{}, transportFailure(ctx, m.provider.endpoint, err)
	}
	defer resp.Body.Close()
	// FROM HERE DOWN EVERY BYTE IS THE HOST'S, AND NONE OF THEM IS RENDERED INTO AN ERROR (24SPILL-P9 —
	// see engineHostError). That sentence is written in the sibling client too, where it was true of its
	// own file and never true of the product; this is the second site, and what makes it a claim about the
	// PRODUCT rather than about a file is `gates/remote-host`'s census, not this comment.
	//
	// WHAT THIS LINE READS IS MISSION-DERIVED BY core/opaque's OWN DEFINITION — "the output of any program
	// whose input is the corpus". The request this host is answering carries the prompt, THE RETRIEVED
	// CORPUS CHUNKS and the operator's question (verbs.go:479), so a host that merely restates what it was
	// sent — which is what a general model does — hands back the corpus.
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		// There was never a length cap on this arm: the WHOLE body went into the error, uncapped, measured
		// at 1130 bytes. A cap would not have helped — A LENGTH CAP IS NOT A PERIMETER (b52: an 89-byte
		// mission string arrived intact inside a 120-byte cap).
		//
		// THIS IS ALSO THE ARM A REFUSED REDIRECT ARRIVES ON. CheckRedirect above returns
		// ErrUseLastResponse, so a 3xx reaches here as an ordinary non-200 and is withheld like any other.
		return agent.Step{}, hostFailure(fmt.Sprintf("the engine host returned HTTP %d", resp.StatusCode), raw)
	}

	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		// The decoder's own error is withheld WITH the body rather than reported beside it. A
		// json.SyntaxError quotes the offending character — this arm used to render as `invalid character
		// 'H' looking for beginning of value`, which is ONE byte of the host's reply, and one byte of the
		// host's reply is still a byte of the host's reply. It sat below `gates/remote-host`'s token
		// detector and the reviewer declared it rather than asserted it (`H-r51-1`); a disclosure a gate
		// cannot see is not a disclosure that is allowed. What an operator needs from this line is that the
		// engine answered and the answer was not the JSON this layer asked for, and that is what it says.
		return agent.Step{}, hostFailure("the engine host's reply is not the JSON this layer asked for", raw)
	}
	if cr.Error != nil {
		// THIS LEG NEEDS NO HTTP ERROR AT ALL: a 200 whose `error.message` restates the request leaked 1059
		// bytes through a wholly successful response. Withholding only the non-200 arm would have left the
		// class open on the arm that does not look like a failure.
		return agent.Step{}, hostFailure("the engine host reported an error", []byte(cr.Error.Message))
	}
	if len(cr.Choices) > 0 && cr.Choices[0].FinishReason == "length" {
		// D-14 item 2 (24CODE-P40): a reply cut off by maxTurnTokens is parsed as a Step and applied
		// exactly never — even when its content happens to be syntactically complete JSON, it is a
		// budget-truncated fragment, not the model's honest, finished answer. The task ends on the
		// bounded, honest incomplete terminal (C11, cmd/scd/code.go) the same way a step-cap exhaustion
		// already does, never as agent.Step{Final: ...}.
		return agent.Step{}, TurnTruncatedError{MaxTurnTokens: maxTurnTokens}
	}
	if len(cr.Choices) == 0 || strings.TrimSpace(cr.Choices[0].Message.Content) == "" {
		return agent.Step{}, fmt.Errorf("inference: engine returned no content")
	}
	return agent.Step{Final: extractJSONObject(cr.Choices[0].Message.Content)}, nil
}

// TurnTruncatedError reports a reasoning-budget truncation (Ollama's finish_reason:"length") as a TYPED
// error, not a string a caller would have to parse. `cmd/scd/verbs.go`'s ask error site recognises this
// via errors.As and adds a "class":"truncated" key to the error SSE event; a string convention (like the
// existing "compute:" prefix hack) has nothing on the Go side enforcing it hasn't drifted (CONTRACT.md §3,
// `24COST-P8` ask (2)). The Error() method has a VALUE receiver so both TurnTruncatedError and
// *TurnTruncatedError satisfy error, matching whichever form a given call site returns.
type TurnTruncatedError struct {
	// MaxTurnTokens is the frozen output bound (D-15/D-C6) the reply was cut off at.
	MaxTurnTokens int
}

func (e TurnTruncatedError) Error() string {
	return fmt.Sprintf("inference: engine reply was truncated at the %d-token output bound (finish_reason \"length\")", e.MaxTurnTokens)
}

// AskContextBudgetExceededError reports an ASK-path transcript too large to send at all (`24COST-P9`/
// `D-50` bind 3), as a TYPED error, not a string a caller would have to parse — mirroring
// TurnTruncatedError's own shape above. Distinct from (*ollamaCodeModel).Turn's own, pre-existing,
// unexported D-23 refusal (`ollama_code.go`): that mechanism is untouched, unconverted, and does not
// satisfy errors.As against this type (CONTRACT.md §1, G-ACB-code-scope). The Error() method has a VALUE
// receiver so both AskContextBudgetExceededError and *AskContextBudgetExceededError satisfy error.
type AskContextBudgetExceededError struct {
	// TranscriptBytes is the measured byte count (transcriptContentBytes) that tripped the refusal.
	TranscriptBytes int
	// BudgetBytes is askContextBudgetBytes at the time of the call.
	BudgetBytes int
}

func (e AskContextBudgetExceededError) Error() string {
	return fmt.Sprintf("inference: ask transcript of %d bytes exceeds the %d-byte context budget", e.TranscriptBytes, e.BudgetBytes)
}

// engineHostError is how this package reports a failure whose CAUSE IS BYTES THE ENGINE HOST SENT.
//
// OPEN-FINDINGS `24SPILL-P9` (MED, prover pass 84), `gates/remote-host/CONTRACT.md` `G-RH-b`.
//
// THE FINDING, IN ONE SENTENCE. THE PRODUCT HAS TWO OLLAMA CLIENTS AND `24SPILL-P6` SWEPT ONE. b52
// established and r50 accepted 4/4 that a host's reply bytes must not be composed into a product error
// string — and the file that says so says it about ITSELF. `services/inference` is the REASONING model's
// client against the SAME host, and it composed the whole reply body, uncapped, into an error: 1130 bytes
// on the non-200 arm and 1059 on the 200/`error.message` arm, measured through the real
// NewOllamaProvider→For→Turn against a host that invents nothing and merely restates what it was sent.
//
// AND THE PAYLOAD IS STRICTLY LARGER THAN THE SWEPT CLIENT'S. The guard's request carries the assembled
// answer; this one carries `promptText + "\n\nCorpus context:\n" + contextText + "\nQuestion: " + question`
// (verbs.go:479) — the retrieved corpus chunks and the operator's question. The channel is also UPSTREAM of
// the content screen (verbs.go:220 precedes :237), so `24REDACT-P2`'s ordering law does not cover it.
//
// WHY IT SURVIVED THREE ROUNDS OF SWEEPS, WHICH IS THE PART WORTH KEEPING. `gates/durable-channel`'s
// `G-DUR-a` is frozen as "imports superconductor/services/guard and uses ONLY this" — simultaneously its
// correctness guarantee and its coverage bound, so no mutant written against the guard's `hostFailure` can
// red anything here. THE PROJECT'S OWN LAW IS THAT A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS, and
// nobody had re-derived the class's MEMBERSHIP. `gates/remote-host`'s `G-RH-a` is the machine that now
// does: it asks the LINKER which packages the shipped commands link, parses them, and reds on a client no
// gate drives. This type is the application at the second site; the census is what makes it a claim about
// the product.
//
// WHY THE WITHHOLDING IS HERE AND NOT AT A CALLER. A perimeter over call sites is blind to a value that
// arrives wrapped in an ERROR (`24SPILL-P4`'s law), and the caller rendering this has no idea what is
// inside it — `cmd/scd` puts `err.Error()` on the operator's SSE at verbs.go:220, :307 and compute.go:132.
// So the discrimination is carried by the TYPE, at the SOURCE (b47's law): every error this file composes
// out of the host's reply carries an `opaque.Ref`, and therefore EVERY renderer gets the withheld form —
// today's SSE, a future logger, and a `%v` in a caller that has never heard of this package.
//
// WHAT IT IS NOT. It is not silence: `op` is product-fixed prose that still says the host answered and what
// was wrong with the answer, and the error is still returned, so the ask still fails loudly. A degraded
// appliance that has merely stopped speaking is a different defect wearing this one's clothes.
//
// AND IT IS DELIBERATELY THE SAME RULE, SPELT THE SAME WAY, AS services/guard's. `hostFailure` has the
// identical name and signature in both packages, so `grep -rn 'func hostFailure' services/` returns the
// membership of the class — which is the visibility that was missing when this file went unswept. The DRY
// move (one shared home) is NOT taken here and the reason is measured, not aesthetic: `G-RH-a` reds when a
// roster package stops constructing its own client, and all three `gates/durable-channel/mutants/gdur-a-*`
// scripts carry a precondition that greps `func hostFailure` inside `services/guard/content_ollama.go`.
// See `TODO-24SPILL-P9-P10-builder.md` §1 and `H-b54-1`.
type engineHostError struct {
	// op names what the host did. It is product-fixed prose, identical on a blank box, and therefore
	// outside core/opaque's perimeter by that package's own definition.
	op string
	// reply is what the host sent. It renders as a count and a keyed handle, never as itself; the handle is
	// the correlation token `24SPILL-P1` resolution (B) promises, and Reveal is the audited route for
	// anyone who genuinely needs the bytes.
	reply opaque.Ref
}

// Error renders the failure with the host's bytes withheld.
//
// THERE IS DELIBERATELY NO Unwrap. `G-RH-b` reads every error in the chain under Error(), %v, %s, %q and
// %+v, and an Unwrap that handed back a wrapped host error would put the bytes one call away from a
// renderer that has never heard of this package — which is the whole shape of `24SPILL-P4`.
func (e *engineHostError) Error() string { return fmt.Sprintf("inference: %s: %v", e.op, e.reply) }

func hostFailure(op string, reply []byte) error {
	return &engineHostError{op: op, reply: opaque.Wrap(string(reply))}
}

// transportFailure is hostFailure for the errors composed ABOVE the response — the ones net/http builds on
// this package's behalf when the exchange never produced a reply this client could use.
//
// OPEN-FINDINGS `24SPILL-P11` (MED, prover pass 85), `gates/remote-host/CONTRACT.md` §4a `G-RH-d`.
//
// THE FINDING, IN ONE SENTENCE. THE WITHHOLDING PERIMETER WAS DRAWN ONE LINE TOO LOW AND THE HOST CHOSE
// WHICH SIDE OF IT ITS BYTES ARRIVED ON. Every arm below `resp` withheld; the arm above it wrapped the
// transport's error with `%w`. Measured through the real NewOllamaProvider→For→Turn against a raw
// net.Listen host that reads this appliance's own request and hands a fragment back inside a MALFORMED
// reply: 508 bytes of the mission text, the prompt and the corpus context back through
// `malformed HTTP response "…"`, and UNCAPPED — 1000, 4000, 8000 and 60000 host-chosen bytes all arrived
// verbatim. The same host answering CORRECTLY was withheld in the same run. A control the defended-against
// party steps around at will, by malforming its own reply, is not a perimeter.
//
// WHY THE REASON THIS FILE ALREADY GAVE WAS NOT ENOUGH, AND IT IS THE PART WORTH KEEPING. The constructor
// above argues that refusing the peer's redirect "leaves every *url.Error carrying a URL THIS PACKAGE
// composed from its own configuration". That sentence is about `.URL`. A `*url.Error` has TWO fields, and
// `.Err` is where the socket's bytes are. b55 measured a second route with the same shape and no malformed
// reply at all: a well-formed `307` whose `Location` is a valid header line and an invalid URL produces
// `failed to parse Location header "<the host's bytes>"` — composed by `http.Client`'s own redirect loop,
// which parses `Location` BEFORE it consults the redirect policy, so the refusal never sees it.
//
// SO THE WITHHOLDING IS APPLIED TO WHATEVER `Do` RETURNED, WITHOUT ASKING WHAT KIND OF FAILURE IT WAS, and
// that breadth is the fix rather than a rough edge. A perimeter that classified the transport's errors
// would be drawn around the failures this package's author had heard of — net/http's error strings are
// unexported, version-dependent and composed in more than one place, and `24SPILL-P12` is the record of
// what a detector whose vocabulary is someone else's grammar costs. STATE THE PERIMETER BY ITS SAFE SIDE.
//
// WHAT IS EMITTED IS A CLOSED, PRODUCT-FIXED VOCABULARY OF TWO SENTENCES, chosen on this appliance's OWN
// context and on nothing the host sent. The host chooses a branch; it does not choose a byte or a
// position. That is `24REDACT-P4`'s law one channel over, and it is why a cap or a scrub is not offered
// here: A LENGTH CAP IS NOT A PERIMETER (b52 — an 89-byte mission string arrived intact inside a 120-byte
// cap), and the whole of what a length cap would truncate is the host's.
//
// THE ENDPOINT STAYS IN THE MESSAGE. It is configuration — `cmd/scd/verbs_prod.go`'s
// `defaultOllamaEndpoint` or its environment override — identical on a blank box, and therefore outside
// core/opaque's perimeter by that package's own definition. The sibling client makes the same argument for
// `g.model`. What an operator needs from this line is that the engine at the endpoint they configured did
// not complete an exchange, and that is what it says.
//
// AND IT IS NOT SILENCE. The error is returned, it renders non-empty, and it still says a HOST failed —
// `G-RH-d` clause 2 and `G-DUR-a` clause 5 are the same clause, and the cheapest green on this property is
// an appliance that has quietly stopped talking.
func transportFailure(ctx context.Context, endpoint string, err error) error {
	// The branch is taken on THIS APPLIANCE'S OWN state, never on the error's text: a deadline or a
	// cancellation is something this side did, and saying so is true without reading a byte the host sent.
	op := fmt.Sprintf("the HTTP exchange with the engine host at %s failed before a usable reply was in hand", endpoint)
	if ctx.Err() != nil {
		op = fmt.Sprintf("the request to the engine host at %s was cut short by this appliance (deadline or cancellation)", endpoint)
	}
	return &engineHostError{op: op, reply: opaque.Wrap(err.Error())}
}

// openAIRole maps an agent transcript role to the OpenAI chat role. ToolReply -> "tool" is D-16's own
// branch (24CODE-P46): the ask/report path registers no tools, so agent.Loop.Run never appends a
// ToolReply message to ITS transcript and this branch stays unreached there; the Code-bound path
// (ollama_code.go) is what actually exercises it.
func openAIRole(r agent.Role) string {
	switch r {
	case agent.System:
		return "system"
	case agent.Assistant:
		return "assistant"
	case agent.ToolReply:
		return "tool"
	default:
		return "user"
	}
}

// extractJSONObject returns the outermost balanced JSON object in s, stripping any code fence or stray
// prose a model might wrap around it. The engine's json_schema mode returns bare JSON, so this is a
// defensive fallback; it returns s unchanged when no object is found, letting the caller's parse fail
// legibly rather than silently swallowing a malformed reply.
func extractJSONObject(s string) string {
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return s
	}
	depth, inStr, esc := 0, false, false
	for i := start; i < len(s); i++ {
		c := s[i]
		switch {
		case esc:
			esc = false
		case c == '\\' && inStr:
			esc = true
		case c == '"':
			inStr = !inStr
		case inStr:
			// skip
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return s
}
