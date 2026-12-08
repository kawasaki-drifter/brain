package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// Role tags a transcript turn. The loop drives a conversation; these are its speakers.
type Role string

const (
	System    Role = "system"
	User      Role = "user"
	Assistant Role = "assistant"
	ToolReply Role = "tool" // a tool result fed BACK into the transcript
)

// Message is one turn of the running transcript.
type Message struct {
	Role    Role
	Content string
	// ToolCalls is non-nil only on an Assistant turn that IS itself a tool-call request — the wire
	// layer echoes it as that turn's own "tool_calls" array (D-21, 24CODE-P54), never a plain-string
	// stand-in. A slice rather than a single field only to avoid a second Message shape; this tree's
	// own loop below ever populates exactly one entry.
	ToolCalls []ToolCall
	// ToolCallID is non-empty only on a ToolReply turn — the id of the ToolCall this result answers,
	// echoed as the wire layer's "tool_call_id" (D-21, 24CODE-P54) so the engine can pair the two.
	ToolCallID string
	// NoTools marks a User turn the Model must answer WITHOUT being offered any tool to call (D-C15,
	// G-CODEbk) — the loop's own step-cap closing turn. A Model implementation that offers tools reads
	// this and omits them (and sends "tool_choice":"none") instead; a Model with no concept of tools
	// (every fake in this tree's other gates) simply never inspects it.
	NoTools bool
	// Reasoning is the model's own chain-of-thought for an Assistant turn that carries ToolCalls (D-32,
	// 24CODE-P78 arc 2) — populated only when the engine's own response for that turn carried one.
	// Replayed byte-identical on the wire for the two most recent tool exchanges (windowTranscript);
	// empty on every other kind of turn.
	Reasoning string
}

// ToolCall is the model's request to invoke a named tool with typed args (docs/02 L3.1).
type ToolCall struct {
	// ID is the engine's own identifier for this call (D-21, 24CODE-P54) — carried through verbatim,
	// never re-derived or renamed, so the transcript can echo it back on both halves of the pairing.
	// Empty when the driving Model never supplied one (the ask/report path's registry is always
	// empty, so this field is reachable only through the Code-bound provider, D-16).
	ID   string
	Name string
	Args []byte
}

// Step is the model's next move: EXACTLY ONE of a final answer, a tool call, or a refusal (D-31,
// 24CODE-P78 arc 1) naming why a malformed tool call could not be safely applied.
//   - Final != ""           ⇒ the loop stops and returns Final.
//   - ToolCall != nil       ⇒ the loop dispatches it THROUGH the registry and feeds the result back.
//   - ToolCallRefused != "" ⇒ nothing is dispatched to any tool; the loop appends it as the model's
//     next transcript message (it names the failure — the frozen substring "not applied" — so a
//     caller can tell the model actually heard something) and continues, never fatally, never as a
//     silent re-ask of the identical transcript.
type Step struct {
	Final           string
	ToolCall        *ToolCall
	ToolCallRefused string
	// Reasoning is the model's own chain-of-thought alongside a ToolCall (D-32, 24CODE-P78 arc 2) —
	// carried onto the transcript's Assistant message so a later Turn can replay it byte-identical.
	// Only meaningful when ToolCall != nil; left empty when the engine's response carried none.
	Reasoning string
}

// ErrTwoStrikeLengthTerminal is the sentinel a Model's Turn wraps (via %w) into the error it returns
// when ending a task because a second CONSECUTIVE finish_reason:"length" reply arrived (D-37) — never
// fabricated by Run itself. Run checks for it with errors.Is (D-42, 24CODE-P89) so the engine-layer
// mechanism that detects the two-strike bound stays the Model's own concern; Run only decides what
// happens once it sees this, the same separation windowTranscript already keeps from the Model
// interface above.
var ErrTwoStrikeLengthTerminal = errors.New("agent: two consecutive length-truncated replies")

// Model is the ONLY thing the loop talks to (docs/02 L3.1: "talks only to the L1 capability API").
// The L1 origin-aware router implements it; a gate fakes it. The loop holds this INTERFACE — not a
// concrete router, not an *http.Client — so swapping a model touches nothing here (docs/01 §4).
type Model interface {
	// Turn returns the model's next Step given the running transcript.
	Turn(ctx context.Context, transcript []Message) (Step, error)
}

// Loop is the thin agent. Both dependencies are required and injected; the loop constructs neither
// (docs/04 #1 — the opposite of v1's test that supplied its own provision: hook while the shipped
// path defaulted to a no-op).
type Loop struct {
	model    Model
	registry *ToolRegistry
	maxSteps int
}

// NewLoop requires a Model, a *ToolRegistry, and a positive step bound. A nil Model or nil registry
// is refused at construction (Go cannot make a nil interface a compile error — the constructor is the
// only door, same limit as capability.New). maxSteps <= 0 is refused: an UNBOUNDED agent loop is
// v1's double-Wait defect wearing a while(true) — the loop must terminate.
func NewLoop(m Model, r *ToolRegistry, maxSteps int) (*Loop, error) {
	if m == nil {
		return nil, fmt.Errorf("agent: nil Model — the loop must be handed its model; a loop that " +
			"defaults or constructs its own is docs/04 #1")
	}
	if r == nil {
		return nil, fmt.Errorf("agent: nil registry — the loop must be handed its tool registry")
	}
	if maxSteps <= 0 {
		return nil, fmt.Errorf("agent: maxSteps=%d — an agent loop must be bounded (docs/04: an "+
			"unbounded loop is v1's double-Wait as a while(true))", maxSteps)
	}
	return &Loop{model: m, registry: r, maxSteps: maxSteps}, nil
}

// oldToolResultByteBudget caps a stale `role:"tool"` result's echoed body (D-23, `D-C13`,
// `24CODE-P57`) — named explicitly next to `maxTurnTokens`'s own precedent
// (`services/inference/ollama.go`), not an inlined literal. The hand's own suggested default.
const oldToolResultByteBudget = 4096

// editDataWindowRef stands in for an older "edit" op's own "data" field once it is no longer the most
// recent exchange (D-23, widened 24CODE-P62 item 1): the model already saw the real data when it issued
// the call and already saw the tool's result in the reply that followed — re-sending the full payload
// every later round is what made growth linear (D-21's echo, 24CODE-P54/24CODE-P57). D-C13's own ruling
// names only "data" as shrinking ("ids and names stay, only payload bodies shrink") — everything else in
// the args, and every non-"edit" tool's args, is left untouched.
//
// `D-C15`'s own fix: the text must be a positive-fact VALUE, nothing a reader could parse as a
// negation — measured live, the prior "[omitted: ... earlier ...]" shape made the model conclude the
// edit had NOT happened and re-issue it. No "omitted", "tool_call_id", or "earlier" appears here.
func editDataWindowRef(path string, byteLen int) string {
	return fmt.Sprintf("<applied: %d bytes to %s>", byteLen, path)
}

// windowEditArgs returns tc.Args with every ops[].data field (and only that field) replaced by a short
// reference, leaving "op"/"path", any other op field, and the ops array's own length untouched
// byte-for-byte. Args that are not a well-formed {"ops":[...]} payload are returned unchanged — a call
// this loop cannot parse is left exactly as the model sent it, never guessed at.
func windowEditArgs(tc ToolCall) []byte {
	var parsed struct {
		Ops []map[string]json.RawMessage `json:"ops"`
	}
	if err := json.Unmarshal(tc.Args, &parsed); err != nil || parsed.Ops == nil {
		return tc.Args
	}
	for _, op := range parsed.Ops {
		data, hasData := op["data"]
		if !hasData {
			continue
		}
		var path string
		if rawPath, hasPath := op["path"]; hasPath {
			_ = json.Unmarshal(rawPath, &path)
		}
		var dataStr string
		_ = json.Unmarshal(data, &dataStr)
		ref, err := json.Marshal(editDataWindowRef(path, len(dataStr)))
		if err != nil {
			continue
		}
		op["data"] = ref
	}
	out, err := json.Marshal(parsed)
	if err != nil {
		return tc.Args
	}
	return out
}

// windowTranscript returns a copy of full with stale tool-exchange payloads shrunk (D-23, `D-C13`,
// `24CODE-P57`, widened 24CODE-P62 item 1): once a tool-call exchange (an Assistant turn carrying
// ToolCalls, paired with the ToolReply that answers it) is no longer the single most recent one, an
// "edit" call's own "data" field (and only that field — op/path and every non-"edit" tool's arguments
// are left untouched) is replaced by a short reference to what was applied; once an exchange is older
// than the two most recent, its tool result is additionally capped at oldToolResultByteBudget with an
// explicit truncation marker. The most recent exchange is always carried whole. full itself is never
// mutated.
func windowTranscript(full []Message) []Message {
	type exchange struct{ assistantIdx, replyIdx int }
	var exchanges []exchange
	for i := 0; i+1 < len(full); i++ {
		if full[i].Role == Assistant && len(full[i].ToolCalls) > 0 && full[i+1].Role == ToolReply {
			exchanges = append(exchanges, exchange{i, i + 1})
		}
	}
	if len(exchanges) == 0 {
		return full
	}

	out := make([]Message, len(full))
	copy(out, full)

	for idx, ex := range exchanges {
		fromEnd := len(exchanges) - 1 - idx // 0 == the single most recent exchange
		if fromEnd >= 1 {
			windowed := make([]ToolCall, len(out[ex.assistantIdx].ToolCalls))
			for i, tc := range out[ex.assistantIdx].ToolCalls {
				if tc.Name == "edit" {
					tc.Args = windowEditArgs(tc)
				}
				windowed[i] = tc
			}
			msg := out[ex.assistantIdx]
			msg.ToolCalls = windowed
			out[ex.assistantIdx] = msg
		}
		if fromEnd >= 2 {
			// D-32 (24CODE-P78 arc 2): reasoning is replayed byte-identical only for the two most
			// recent exchanges (G-CODEbz's own floor) — same aging boundary windowEditArgs already
			// uses above, dropped rather than capped since a partial chain-of-thought is not a usable
			// reference the way editDataWindowRef's byte count is.
			msg := out[ex.assistantIdx]
			msg.Reasoning = ""
			out[ex.assistantIdx] = msg

			if len(out[ex.replyIdx].Content) > oldToolResultByteBudget {
				reply := out[ex.replyIdx]
				dropped := len(reply.Content) - oldToolResultByteBudget
				reply.Content = fmt.Sprintf("%s...[truncated, %d bytes dropped]", reply.Content[:oldToolResultByteBudget], dropped)
				out[ex.replyIdx] = reply
			}
		}
	}
	return out
}

// Run drives the loop over a task: it asks the Model for a Step; on a ToolCall it invokes the tool
// through the registry and appends the result (or, on a handler error, that error as the tool's own
// reply, D-17) to the transcript; on a Final it returns that text. It returns an error if the model
// itself errors, the step is malformed, or maxSteps is exhausted without a Final — never because a
// tool handler failed. The returned answer is the MODEL's — the loop never fabricates one.
//
// The Model only ever sees a WINDOWED view of the transcript (windowTranscript, D-23/D-C13/24CODE-P57)
// — the full, unwindowed history is what this method keeps appending to, so every send re-derives its
// windowing fresh rather than compounding an already-shrunk reference into a shorter one.
func (l *Loop) Run(ctx context.Context, task string) (string, error) {
	transcript := []Message{{Role: User, Content: task}}

	for step := 0; step < l.maxSteps; step++ {
		s, err := l.model.Turn(ctx, windowTranscript(transcript))
		if err != nil {
			if errors.Is(err, ErrTwoStrikeLengthTerminal) {
				// D-42 (24CODE-P89): the same one-shot, no-tools forced closing turn D-29/G-CODEbk
				// already gives the step cap, before (not instead of) ending the task as an error — a
				// model given one more chance with nothing to call might simply answer, exactly as it
				// can at the cap. Never counted against maxSteps, same as the step-cap closer below.
				lengthTranscript := append(transcript, Message{Role: User, Content: lengthTerminalSummaryPrompt, NoTools: true})
				if s2, terr := l.model.Turn(ctx, windowTranscript(lengthTranscript)); terr == nil && s2.Final != "" {
					return s2.Final, nil
				}
				// No Final came back either: end the task exactly as it did before this closing turn
				// existed — the ORIGINAL two-strike error, never the closing turn's own failure, and
				// never wrapped in a way that could read as maxSteps exhaustion.
				return "", fmt.Errorf("agent: model turn %d: %w", step, err)
			}
			return "", fmt.Errorf("agent: model turn %d: %w", step, err)
		}

		if s.Final != "" {
			// The model spoke; return its exact words. The loop never rewrites, templates, or
			// fabricates the answer (docs/00 §2: never a silent guess).
			return s.Final, nil
		}

		if s.ToolCallRefused != "" {
			// D-31 (24CODE-P78 arc 1): a malformed tool call the engine itself could not be repaired
			// into a dispatchable shape is never fatal to the task and never a silent identical
			// re-ask — the model is told why, as a genuinely new transcript message, and the loop
			// keeps going. Nothing is invoked through the registry for this step.
			transcript = append(transcript, Message{Role: User, Content: s.ToolCallRefused})
			continue
		}

		if s.ToolCall == nil {
			// Neither a final nor a tool call: the model returned nothing to act on. Erroring here
			// (rather than looping) keeps the bound honest and refuses to invent a next move.
			return "", fmt.Errorf("agent: model turn %d returned neither a final answer nor a tool call", step)
		}

		tc := s.ToolCall
		// Dispatch THROUGH the registry — the only path to a tool. A call routed anywhere else would
		// bypass the no-phantom guarantee the registry exists to hold (docs/02 L3.2).
		result, err := l.registry.Invoke(ctx, tc.Name, tc.Args)
		var reply string
		if err != nil {
			// A tool handler error (refusal, bad arguments, missing path, an escape attempt, a check
			// failure) is reported back to the model as that tool's OWN result, not treated as fatal to
			// the whole Turn — maxSteps already bounds the loop, so a tool that errors every single time
			// still terminates honestly (D-17, `D-C9`, `24CODE-P47`). Only a model/transport error above
			// ends the loop early.
			errJSON, marshalErr := json.Marshal(struct {
				Error string `json:"error"`
			}{Error: err.Error()})
			if marshalErr != nil {
				return "", fmt.Errorf("agent: tool %q: marshalling error reply: %w", tc.Name, marshalErr)
			}
			reply = string(errJSON)
		} else {
			reply = string(result)
		}

		// Record the model's request and the tool's result, so the next turn SEES what the tool
		// returned. An agent blind to its tools' output is no agent at all. The assistant turn carries
		// the call itself (ToolCalls, not a bare string) and the reply carries the matching
		// ToolCallID — a real engine cannot pair a result against an unanswered call otherwise, and
		// re-issues its first call every turn until maxSteps (D-21, 24CODE-P54, measured live).
		transcript = append(transcript,
			Message{Role: Assistant, ToolCalls: []ToolCall{*tc}, Reasoning: s.Reasoning},
			Message{Role: ToolReply, Content: reply, ToolCallID: tc.ID},
		)

		// D-39 (24CODE-P85 parts 1+2): a run_check reply that passed, with no edit call having
		// SUCCEEDED anywhere earlier in the transcript, means the task's real work is already done —
		// one tool-less, "none" turn asking for the plain-text summary G-CODEck's own prompt sentence
		// now names as a complete result, reusing D-29/G-CODEbk's existing NoTools wire mechanism one
		// step earlier than the step-cap-only case it was built for. A run_check preceded by a real
		// edit does NOT trigger this — the model still decides for itself when that task is done.
		//
		// taskRequiresAWrite guards the gap gate (d) measured (`REVIEW-24CODE-P85-gate-d.md`,
		// `24CODE-P85`): "no edit has SUCCEEDED yet" reads as "no edit is NEEDED", but a task whose own
		// text instructs writing or creating a named file (e.g. "write a new file AUDIT.md") still has
		// that write outstanding even when the code under test needed no change — forcing the tool-less
		// closing turn there ends the task before its one required write happens. When the task's own
		// words name no such file, this is unchanged from before.
		if err == nil && tc.Name == "run_check" && runCheckReplyPassed(reply) && !transcriptHasSuccessfulEdit(transcript) && !taskRequiresAWrite(task) {
			noChangeTranscript := append(transcript, Message{Role: User, Content: noChangeSummaryPrompt, NoTools: true})
			if s, terr := l.model.Turn(ctx, windowTranscript(noChangeTranscript)); terr == nil && s.Final != "" {
				return s.Final, nil
			}
			// No Final came back: never fatal, same discipline the step-cap closer below follows —
			// fall through and let the model keep going normally.
		}
	}

	// maxSteps is exhausted. D-C15's own measured defect: a task whose real work is already done gets
	// swallowed by the cap anyway, because every ordinary turn still offers the model a tool to call and
	// it spends its last turns re-checking rather than answering. One more turn, with NO tool offered
	// (so the model cannot itself extend the loop) and a closing user turn asking for a plain-text
	// summary — a real finish there is the task's final answer, never an error; getting nothing back
	// leaves the terminal exactly the step-cap shape it is today.
	capTranscript := append(transcript, Message{Role: User, Content: stepCapSummaryPrompt, NoTools: true})
	if s, err := l.model.Turn(ctx, windowTranscript(capTranscript)); err == nil && s.Final != "" {
		return s.Final, nil
	}

	return "", fmt.Errorf("agent: reached maxSteps=%d without a final answer", l.maxSteps)
}

// stepCapSummaryPrompt is the frozen closing turn's own text (D-C15's own ruling, quoted verbatim —
// `gates/code/g_code_bj_bk_test.go`'s bkCapSummaryPrompt must match this exactly).
const stepCapSummaryPrompt = "You have used all tool steps. Write the plain-text summary of what you did and why now."

// noChangeSummaryPrompt is the frozen closing turn's own text for D-39's early finish (24CODE-P85
// parts 1+2, quoted verbatim — `gates/code/g_code_ck_cl_test.go`'s clNoChangeClosingSentence must
// match this exactly). Distinct wording from stepCapSummaryPrompt so the model reads this as a
// different situation (checks passed, nothing to do) rather than "out of steps".
const noChangeSummaryPrompt = "All checks pass and nothing has been edited. Report what you verified; do not search for further problems."

// lengthTerminalSummaryPrompt is the frozen closing turn's own text for D-42's two-strike-length
// recovery (24CODE-P89, quoted verbatim — `gates/code/g_code_cr_test.go` does not pin this exact
// string, only that the turn carries no tools). Distinct wording from the other two closing prompts
// above, same discipline noChangeSummaryPrompt already follows, so the model reads this as what it
// actually is — truncated output, not an exhausted step budget or a finished check.
const lengthTerminalSummaryPrompt = "Your last two replies were cut off before finishing. Write the plain-text summary of what you did and why now, without attempting another tool call."

// runCheckReplyPassed reports whether a run_check tool reply named outcome "ok" — the same
// sandbox.OK encoding runCheckHandler (services/codeagent/tools.go) already marshals. A reply this
// loop cannot parse, or that names any other outcome, is read as not-passed.
func runCheckReplyPassed(reply string) bool {
	var r struct {
		Outcome string `json:"outcome"`
	}
	if err := json.Unmarshal([]byte(reply), &r); err != nil {
		return false
	}
	return r.Outcome == "ok"
}

// transcriptHasSuccessfulEdit reports whether any ToolReply in transcript answers an "edit" call
// WITHOUT the tool-handler-error shape this loop's own dispatch above wraps a failure in
// (`{"error":"..."}`) — i.e. a real, applied change, not merely an attempted one.
func transcriptHasSuccessfulEdit(transcript []Message) bool {
	for i := 0; i+1 < len(transcript); i++ {
		m := transcript[i]
		if m.Role != Assistant || len(m.ToolCalls) == 0 {
			continue
		}
		reply := transcript[i+1]
		if reply.Role != ToolReply {
			continue
		}
		for _, tc := range m.ToolCalls {
			if tc.Name != "edit" {
				continue
			}
			var errShape struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(reply.Content), &errShape); err == nil && errShape.Error != "" {
				continue
			}
			return true
		}
	}
	return false
}

// taskRequiresAWriteFile matches a "write"/"create" instruction naming a file within the task's own
// text — e.g. "write a new file AUDIT.md" or "create report.md" — the same shape the bake-off's
// no-change-needed fixture uses (`24CODE-P85` gate (d)). Deliberately narrow: it keys off the task's
// own words, not any filename seen on the wire, so it never widens D-39's early-finish refusal beyond
// what the task itself asked the model to produce.
//
// The `s` flag is load-bearing (`24CODE-P85` gate (d), G-CODEcp measured 0/10 against the fixture
// without it): task.txt files are hard-wrapped at ~100 columns, so "write a new file" and "AUDIT.md"
// land on separate lines in the fixture this guard exists for. Go's RE2 `.` does not cross `\n`
// without `(?s)`, so the un-flagged pattern silently never matched this task's own instruction and
// the guard never engaged — exactly the 3/10 "AUDIT.md never written" failure mode the gate measured.
var taskRequiresAWriteFile = regexp.MustCompile(`(?is)\b(?:write|create)\b.{0,60}?\b([A-Za-z0-9_-]+\.[A-Za-z0-9]{1,5})\b`)

// writeCreateNegationWindow bounds how far back from a matched write/create verb this guard looks
// for a governing negation (24CODE-P88, prover pass 247's mirror direction: "do not write any new
// files" false-positived to "requires a write"). Wide enough to span "Do not " plus a short adverbial
// ("Do not, under any circumstances, write …") without reaching into an earlier, unrelated sentence.
const writeCreateNegationWindow = 40

// writeCreateNegationBeforeVerb matches a negation marker ("not"/"never"/"without"/"no"/"cannot", or
// any "…n't" contraction) that still governs the verb immediately after it — i.e. nothing between the
// two crosses a clause boundary ('.', '?', '!', ';', or a newline). Anchored at the end ($) so it is
// matched against the text immediately PRECEDING the verb, not anywhere in the task.
//
// The trailing cap is writeCreateNegationWindow itself, not a second hand-picked constant (24CODE-P91,
// prover pass 249): a marker up to writeCreateIsNegated's own outer window away from the verb must be
// reachable by this regex too, or a marker inside the window and outside the regex's own shorter cap is
// present in the scanned slice and still never matched — exactly the measured defect, a marker 25-39
// characters back (inside the 40-char window, outside the old 24-char cap) going unseen.
var writeCreateNegationBeforeVerb = regexp.MustCompile(
	fmt.Sprintf(`(?i)(?:\b(?:not|never|without|no|cannot)\b|\w+n't\b)[^.?!;\n]{0,%d}$`, writeCreateNegationWindow))

// writeCreateNegationMaxMarkerLen is the longest literal marker/contraction
// writeCreateNegationBeforeVerb's alternation can match ("shouldn't", 9 characters). The slice
// writeCreateIsNegated scans must be widened by this much ON TOP OF the outer window: the regex's
// trailing cap (writeCreateNegationWindow) only bounds the GAP after a marker, not the marker's own
// text, which still has to fit inside the slice before the regex ever runs — otherwise a marker
// whose end sits more than (writeCreateNegationWindow - len(marker)) characters from the verb has
// its own START sliced off first (24CODE-P92, the same class of defect as 24CODE-P91/G-CODEct, now
// triggered by marker length rather than a numeric cap mismatch).
const writeCreateNegationMaxMarkerLen = 9

// writeCreateRaisingVerb matches a raising/inverting verb ("forget"/"neglect"/"fail") that, sitting
// between a negation marker and the write/create verb, re-inverts the clause's polarity back to
// affirmative — "Don't forget to write X" means X IS required (24CODE-P90, prover pass 248).
var writeCreateRaisingVerb = regexp.MustCompile(`(?i)\b(?:forget|forgets|forgot|neglect|neglects|neglected|fail|fails|failed)\b`)

// writeCreateIsNegated reports whether the write/create verb starting at verbStart in task is governed
// by a nearby negation, per writeCreateNegationBeforeVerb, within writeCreateNegationWindow characters.
// A raising verb (writeCreateRaisingVerb) between the marker and the verb re-inverts the clause back to
// affirmative, so the match no longer counts as negated (24CODE-P90). The scanned slice is
// writeCreateNegationWindow PLUS writeCreateNegationMaxMarkerLen wide so a marker near the window's
// trailing edge is never partially truncated before the regex sees it (24CODE-P92); the regex's own
// trailing cap still governs how far the marker may sit from the verb.
func writeCreateIsNegated(task string, verbStart int) bool {
	start := max(verbStart-(writeCreateNegationWindow+writeCreateNegationMaxMarkerLen), 0)
	window := task[start:verbStart]
	loc := writeCreateNegationBeforeVerb.FindStringIndex(window)
	if loc == nil {
		return false
	}
	return !writeCreateRaisingVerb.MatchString(window[loc[0]:])
}

// taskRequiresAWrite reports whether task's own text names a file the model must write or create.
// Each write/create match is checked independently for a governing negation (24CODE-P88): a task that
// NAMES a write/create verb only inside a negated clause ("do not write …") does not require one.
func taskRequiresAWrite(task string) bool {
	for _, loc := range taskRequiresAWriteFile.FindAllStringIndex(task, -1) {
		if !writeCreateIsNegated(task, loc[0]) {
			return true
		}
	}
	return false
}
