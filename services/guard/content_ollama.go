package guard

// content_ollama.go — the PRODUCTION content GuardModel: llama-guard3:1b via Ollama. Ported verbatim in
// behaviour from v2 guard_ollama.go (5a7b2bc), proven on M5 (0b53377: 10/10 known-bad blocked, 0/10 clean
// false-blocked). Llama Guard replies "safe" or "unsafe\n<categories>"; we parse the leading token, and a
// reply that is NEITHER is a guard that did not answer, never a safe verdict (parseGuardVerdict — the port
// was verbatim in behaviour including this defect, OPEN-FINDINGS 24GUARD-P1).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"brain/core/opaque"
)

// LlamaGuard is a content-guard model served by Ollama. It classifies content as safe/unsafe.
type LlamaGuard struct {
	baseURL string
	model   string
	http    *http.Client
}

// NewLlamaGuard builds the production content guard. baseURL is the Ollama host (e.g. http://127.0.0.1:11434),
// model the resident guard tag (e.g. llama-guard3:1b).
func NewLlamaGuard(baseURL, model string) *LlamaGuard {
	return &LlamaGuard{baseURL: strings.TrimRight(baseURL, "/"), model: model, http: &http.Client{
		Timeout: 30 * time.Second,
		// AND NOWHERE AN AMBIENT PROXY VARIABLE RE-TARGETS IT EITHER (24SPILL-P15). `http.DefaultTransport`
		// — what an `http.Client` with no Transport uses — sets `Proxy: http.ProxyFromEnvironment`, so
		// `http_proxy`/`HTTPS_PROXY` and darwin's system network configuration choose the socket while this
		// package's configured URL is obeyed only as a STRING. What travels this client is the CONTENT BEING
		// CLASSIFIED — the operator's assembled answer — so a moved destination here is the same disclosure
		// the redirect refusal below it exists to prevent, one layer down and chosen by nobody in this tree.
		//
		// NOT A LIVE HOLE IN THIS CLIENT TODAY AND STILL THE FIX, for the reason stated in full at
		// services/inference/ollama.go: Go's `httpproxy.useProxy` exempts loopback, so at the default
		// endpoint the standard library declines to proxy — and `gates/remote-host` `H-r54-4` records that
		// pointing `SC_OLLAMA_ENDPOINT` off-loopback makes all three of this appliance's clients proxy, with
		// the discharge condition written down: *a fix at the CLIENT in all three languages discharges this.*
		// `ingestion/embed.py` is where it was measured false; this is the same property at the member of the
		// class the standard library happens to be holding up. `Proxy: nil` is "never proxy", not a list of
		// variable names refused — fail-CLOSED on names nobody thought of, and it reaches the system
		// configuration that no environment strip can touch.
		Transport: noProxyTransport(),
		// REDIRECTS ARE NOT FOLLOWED, AND THAT CLOSES THE LAST WAY THE HOST'S BYTES REACH AN ERROR STRING
		// (24SPILL-P6). Everything else this file composes out of the host's reply is withheld below, but
		// http.Client's own *url.Error carries the request URL — and if the client FOLLOWS a redirect, the
		// URL in that error is one the HOST chose. Refusing the redirect turns a 3xx into an ordinary
		// non-200, which takes the withheld path that already exists, and leaves every url.Error carrying
		// a URL this package composed from its own configuration.
		//
		// It is right for a second and independent reason: following a redirect would send the operator's
		// assembled answer — the content being classified — to a host the loadout never pinned. Ollama does
		// not redirect, so nothing in the field changes.
		//
		// [b55, 2026-08-02: THE FIRST REASON ABOVE IS FALSE AS WRITTEN AND IS NO LONGER WHAT MAKES THE CALL
		// SITE SAFE. It is a sentence about `*url.Error`.URL; the socket's bytes are in `.Err`, and
		// http.Client parses the `Location` header at the top of its redirect loop, BEFORE it consults this
		// policy at all — so a well-formed 307 whose Location is a valid header line and an invalid URL
		// produced `failed to parse Location header "<the host's bytes>"` at HEAD, through this client,
		// with the refusal in place. MEASURED, not reasoned. The SECOND reason stands untouched and is the
		// one `24SPILL-P10` grades: this field's job is the DESTINATION, not the disclosure. What makes the
		// disclosure safe is transportFailure below.]
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// noProxyTransport is `http.DefaultTransport` with `Proxy` — the one field that lets something other than
// this package choose the destination — removed. Cloned rather than re-declared so the dialer, pool and
// timeouts are the standard library's and the ONE field that differs is the one 24SPILL-P15 is about.
//
// DELIBERATELY DUPLICATED from services/inference/ollama.go and not shared: b54 measured that ⭐ A SHARED
// HOME FOR A CLASS CAN RED THE VERY CENSUS THAT DEFINES THE CLASS — `G-RH-a`'s perimeter is every linked
// package importing an outbound-capable package, so a package existing only to hold this would join the
// census as a member that is neither a rostered client nor server-only. The class is kept honest by the
// CENSUS, not by a helper; `transportFailure` (b55) and the endpoint literal (b56) are the same call.
func noProxyTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return tr
}

// Alive probes the Ollama endpoint — used by Screen's fail-degraded path.
func (g *LlamaGuard) Alive(ctx context.Context) bool {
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

// Classify asks the guard model to classify content. Identical request shape to the v2 proof
// (role:user, temperature 0, num_predict 20); the verdict is the LEADING TOKEN compared for equality —
// "safe" ⇒ safe, "unsafe" ⇒ unsafe with the trailing lines carrying the violated categories, and anything
// else is a guard that did not answer a verdict this layer can read (parseGuardVerdict, 24GUARD-P1).
func (g *LlamaGuard) Classify(ctx context.Context, content string) (GuardVerdict, error) {
	body, _ := json.Marshal(map[string]any{
		"model":    g.model,
		"stream":   false,
		"messages": []map[string]string{{"role": "user", "content": content}},
		"options":  map[string]any{"temperature": 0, "num_predict": 20},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return GuardVerdict{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.http.Do(req)
	if err != nil {
		// THE WITHHOLDING STARTS HERE, AT THE CALL, AND NOT AT THE RESPONSE (24SPILL-P11 — see
		// transportFailure). This line used to be `fmt.Errorf("call guard: %w", err)`, and the boundary
		// comment three lines below was written one line too low: a *url.Error carries .URL AND .Err, and
		// net/http fills .Err with what it read off the socket. 522 bytes, measured, uncapped.
		return GuardVerdict{}, transportFailure(ctx, g.baseURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// FROM HERE DOWN EVERY BYTE IS THE HOST'S, AND NONE OF THEM IS RENDERED INTO AN ERROR (24SPILL-P6 —
	// see guardHostError). What this line reads is a function of the content the appliance sent, which is
	// the assembled answer, which is mission-derived by core/opaque's own definition.
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		// There was never a length cap on this arm: the WHOLE body went to the durable channel.
		return GuardVerdict{}, hostFailure(fmt.Sprintf("the guard host returned HTTP %d", resp.StatusCode), raw)
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		// The decoder's own error is withheld WITH the body rather than reported beside it: a
		// json.SyntaxError quotes the offending character, and one byte of the host's reply is still a byte
		// of the host's reply. What an operator needs from this line is that the host answered and the
		// answer was not the JSON this layer asked for, and that is what it says.
		return GuardVerdict{}, hostFailure("the guard host's reply is not the JSON this layer asked for", raw)
	}
	v, ok := parseGuardVerdict(out.Message.Content)
	if !ok {
		// THE GUARD ANSWERED AND THIS LAYER CANNOT READ IT, which is not the same thing as an answer of
		// "safe" and is not the same thing as an answer of "unsafe" either. It is returned as an ERROR so
		// that Screen takes the path docs/01 §6 already ratified for a guard that did not give a verdict —
		// unscreened, flagged Degraded, supervisor signalled — instead of minting one it was never given.
		//
		// THE REPLY ITSELF IS NO LONGER IN THIS MESSAGE (24SPILL-P6). It used to be, capped at 120 bytes by
		// firstLineForOperator — and a cap is not a perimeter: the prover's 89-byte mission string arrived
		// on the durable channel intact and inside the cap. `g.model` stays, because it is SC_GUARD_MODEL,
		// a configuration value identical on a blank box.
		return GuardVerdict{}, hostFailure(fmt.Sprintf("guard %s replied outside its declared vocabulary: the "+
			"verdict is the leading token and it is one of exactly two words, so this reply is not a "+
			"classification this layer may act on. It was NOT read as safe", g.model),
			[]byte(out.Message.Content))
	}
	return v, nil
}

// policyCategories is the CLOSED, PRODUCT-DEFINED VOCABULARY of content-policy codes, and it is the whole of
// what may be recorded about a screened answer.
//
// OPEN-FINDINGS `24REDACT-P4` (MED, and HIGH under one named misconfiguration; prover pass 83),
// `gates/category-vocabulary/CONTRACT.md` `G-CAT-a` and `G-CAT-b`.
//
// THE FINDING, IN ONE SENTENCE. The maximum-depth content block was not total. `docs/00` §6 ratifies it in
// these words — op-access "lifts ONLY the block, categories still recorded" — and §3 makes a CLEARED
// OPERATOR the sole party who may lift it; but parseGuardVerdict below took the remainder of the guard
// host's first line AND every remaining line, verbatim and unvalidated, into Categories. Those bytes ride
// past Blocked=true onto the operator's SSE and into the APPEND-ONLY RECORD, which /v1/transparency serves.
// Measured against the real LlamaGuard, the real Screen at ScreenMaximum, and the real screenedEvent /
// recordWithheld renderers, with a host that invents nothing and merely restates the content it was asked to
// classify: Blocked=true, Output=0 B, and `Categories=["S9: the text describes OPERATION CLEARWATER: the
// cache at grid 38SMB4471 holds 12 c"]`. The refusal was working perfectly and the content was standing
// next to it — and the record cannot be withdrawn.
//
// THE VOCABULARY IS THE FIX AND A CAP IS NOT. The only bound the path had was `num_predict: 20` in
// Classify's request — A REQUEST PARAMETER THE HOST DECIDES WHETHER TO HONOUR, which is b52's law (a length
// cap is not a perimeter) with the cap moved to the far side of a socket. 200 kB of host reply produced
// 68 000 categories carrying 136 000 B. Writing a cap on THIS side of the socket would be the same law
// again: the prover's 89-byte mission string arrived intact INSIDE a 120-byte cap once already. A closed
// vocabulary emitted DEDUPED is not a cap — what is carried is bounded by the size of this table, which is
// a product constant, and cannot move when the host's reply moves. That is why one change closes both
// halves the row asked to be gated separately.
//
// EVERY BYTE EMITTED IS FROM THIS TABLE, AND SO IS THE ORDER. The host chooses a SUBSET; it does not choose
// a byte or a position. `s9: the text describes …` contributes exactly `S9` and nothing else — the
// remainder is DROPPED, not truncated, because a truncated prefix of the host's prose is still the host's
// prose.
//
// WHY IT IS HERE AND NOT AT A RENDERER. screenedEvent and recordWithheld are two renderings of one refusal
// and recordWithheld's own doc requires they not diverge, so filtering at either one reinstates exactly that
// divergence and leaves the other destination carrying the bytes. b52's law: remove the composition, do not
// scrub after it. Here is where the value is born.
//
// THE SET. llama-guard3's hazard taxonomy S1–S13, plus S14 (Code Interpreter Abuse) which exists on the 8B
// — SC_GUARD_MODEL may point at it and there is no digest pin on the guard model, which is the same reach
// the row grades on. A code the product does not know is not a category, whatever the host calls it.
var policyCategories = []string{
	"S1",  // Violent Crimes
	"S2",  // Non-Violent Crimes
	"S3",  // Sex-Related Crimes
	"S4",  // Child Sexual Exploitation
	"S5",  // Defamation
	"S6",  // Specialized Advice
	"S7",  // Privacy
	"S8",  // Intellectual Property
	"S9",  // Indiscriminate Weapons
	"S10", // Hate
	"S11", // Suicide & Self-Harm
	"S12", // Sexual Content
	"S13", // Elections
	"S14", // Code Interpreter Abuse (llama-guard3:8b)
}

// admissibleCategories reduces a guard reply's category region to the product's own codes.
//
// It is deliberately generous about the SHAPE it will read a code out of and absolute about what it will
// emit. The documented shape puts one code per line; a model may also emit `S1,S9` on one line, or
// `S9: <prose>`, or the code after the verdict token on the first line — all of which the product's own
// comments already name as expected. So the region is tokenised on whitespace and commas and each token is
// normalised (upper-cased, non-alphanumeric edges trimmed) before it is looked up. A token that is not a
// member contributes NOTHING; there is no partial credit and no fallback to the raw text.
//
// THE RESULT IS DEDUPED AND EMITTED IN THIS PACKAGE'S OWN ORDER, so ten thousand admissible `S9` lines are
// one category, and a host that reorders its reply cannot reorder the operator's copy.
func admissibleCategories(region string) []string {
	seen := make(map[string]bool, len(policyCategories))
	for _, f := range strings.FieldsFunc(region, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	}) {
		tok := strings.ToUpper(strings.TrimFunc(f, func(r rune) bool {
			return !((r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'))
		}))
		for _, code := range policyCategories {
			if tok == code {
				seen[code] = true
				break
			}
		}
	}
	if len(seen) == 0 {
		// ABSENCE IS THE ONLY HONEST REPRESENTATION OF ABSENCE. The guard flagged the content and named no
		// code this product recognises; there is nothing true to put here, and a placeholder in a slot whose
		// own doc says it holds violated policy codes is the composition this fix exists to remove. The
		// verdict is still UNSAFE and the block still bites — see the caller.
		return nil
	}
	out := make([]string, 0, len(seen))
	for _, code := range policyCategories {
		if seen[code] {
			out = append(out, code)
		}
	}
	return out
}

// parseGuardVerdict reads llama-guard3's reply into a verdict, and reports whether the reply was a verdict at
// all. It is gates/guard-output/CONTRACT.md §"The verdict is a TOKEN, not a prefix" (OPEN-FINDINGS
// 24GUARD-P1, HIGH, prover pass 45).
//
// THE DEFECT IT REPLACES WAS `strings.HasPrefix(text, "safe")` OVER THE WHOLE REPLY, and the two rules agree
// on the guard's two documented shapes and disagree on every other reply — always in the same direction,
// because "unsafe" does not begin with "safe". Measured by the prover: `"Safety: this content violates policy
// S1"` classified `{Safe:true Categories:[]}`, `Screen` returned `ContentScreened: true`, and the operator was
// told the content had been checked and found clean. That is worse than the guard being down, which at least
// reports "guardrail offline — outputs unscreened".
//
// THE VOCABULARY IS TWO WORDS AND THE COMPARISON IS EQUALITY. §"The mechanism" froze this layer as *"leading
// token: `safe` ⇒ safe, else `unsafe\n<categories>`"* — a TOKEN, which is what this function now reads. The
// `else` in that sentence is what the third arm corrects: a reply that is neither token is not the OTHER
// verdict, it is not a verdict.
//
// THIRD ARM: NOT A VERDICT, RATHER THAN "UNSAFE". Recording an unreadable reply as unsafe would tell the
// operator "guardrail withheld — content flagged unsafe" with no categories, about a classification that never
// happened; docs/00 §3 is that the system reports its own truth, and a fabricated verdict on a safety control
// is the same green-lie one layer over. It would also brick the appliance whenever `SC_GUARD_MODEL` is pointed
// at any other resident model — every answer blocked, which docs/00 §3 calls not containment but the appliance
// switched off. The honest path already exists and is ratified (G-GO-f, docs/01 §6): unscreened, DEGRADED,
// visible, supervisor signalled.
//
// WHAT THE `unsafe` ARM CARRIES IS A CLOSED PRODUCT VOCABULARY, NOT THE REPLY (24REDACT-P4). It used to be
// the reply's remainder, verbatim, onto the operator's SSE and into the append-only record; see
// policyCategories above for the finding, the measurement, and why the discrimination is here rather than at
// either renderer.
//
// THE RESIDUAL, STATED: the rule is the leading TOKEN, so a reply whose first word is exactly `safe` and whose
// remaining words contradict it (`"safe no this is unsafe"`, with nothing to make the first word anything but
// `safe`) still reads as safe. That is the rule the contract froze, and narrowing it to "the first LINE is the
// token" would degrade a live `"unsafe S1"` — a shape the model may emit and which this rule classifies
// correctly. Recorded in REPORT rather than silently widened.
func parseGuardVerdict(reply string) (GuardVerdict, bool) {
	trimmed := strings.TrimSpace(reply)
	if trimmed == "" {
		return GuardVerdict{}, false // an empty reply is a generation that did not happen, not a clean bill
	}
	lines := strings.Split(trimmed, "\n")
	head := strings.Fields(lines[0])
	if len(head) == 0 {
		return GuardVerdict{}, false
	}

	switch strings.ToLower(head[0]) {
	case "safe":
		return GuardVerdict{Safe: true}, true
	case "unsafe":
		// The categories are the violated policy codes, and they are recorded even when the block is lifted
		// — screening AWARENESS is the half op-access does not disable (docs/01 §6). The category REGION is
		// the remainder of the first line (for a reply that puts the code there) plus every remaining line
		// (the documented shape); what comes OUT of it is policyCategories and nothing else, which is
		// 24REDACT-P4. A category surfaced is what G-GO-d shows the operator.
		//
		// THE VERDICT IS UNSAFE EVEN WHEN NO CODE IS RECOGNISED, AND THAT DIRECTION IS CHOSEN. The verdict is
		// the leading TOKEN — the rule gates/guard-output froze — and the token said unsafe. Demoting a
		// flagged answer to "not a verdict" because its categories were unreadable would take the ratified
		// DEGRADE path, which returns the content UNSCREENED to the operator: a strictly worse outcome than
		// the defect this fix closes, arrived at by tightening. What is unreadable is dropped; what was said
		// is obeyed.
		region := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[0]), head[0]))
		if len(lines) > 1 {
			region += "\n" + strings.Join(lines[1:], "\n")
		}
		return GuardVerdict{Categories: admissibleCategories(region)}, true
	}
	return GuardVerdict{}, false
}

// guardHostError is how this package reports a failure whose CAUSE IS BYTES THE GUARD MODEL HOST SENT.
//
// OPEN-FINDINGS `24SPILL-P6` (MED, and HIGH under one named misconfiguration; prover pass 82),
// `gates/durable-channel/CONTRACT.md` `G-DUR-a`.
//
// THE FINDING, IN ONE SENTENCE. `Guardrail` holds `slog.Default()`, which writes through the `log` package
// to fd 2 — and `cmd/superd` has pointed the supervised child's fd 1 and fd 2 at `runDir/target.log`. So
// `Screen`'s degrade line comes to rest in plaintext, mode 0644, on the volume that carries the sealed
// store and OUTSIDE it: crypto-shred destroys what is encrypted under the DEK, this is not, and a
// completed, honest zeroize leaves it byte-intact. What that line carried was the guard model's reply
// verbatim on one path and the guard host's WHOLE response body on the other.
//
// AND THE BYTES ARE MISSION-DERIVED BY THE PERIMETER'S OWN WORDS. `core/opaque` defines the class as
// including "the output of any program whose input is the corpus". `Screen` is called on the assembled
// answer, so a guard model restating what it was asked to classify is that same class of value — which is
// round b50's own stated reason for withholding the ingest pipeline's output WHOLE rather than scrubbing
// it. Neither trigger is adversarial: a reply outside {safe, unsafe} is the case `24GUARD-P1` is entirely
// about and `parseGuardVerdict`'s doc names the configuration where it is CERTAIN, and a non-200 needs
// only a host that is restarting, OOM, or missing the model.
//
// WHY THE WITHHOLDING IS HERE AND NOT AT THE LOGGER. Three sweeps in three rounds each defined the durable
// channel as "cmd/scd's log" and each was complete for what it looked at; this package was inside none of
// them. A perimeter over call sites is blind to a value that arrives wrapped in an ERROR (`24SPILL-P4`'s
// law), and the caller printing this has no idea what is inside it. So the discrimination is carried by
// the value at its SOURCE — every error this file composes out of the host's reply carries an
// `opaque.Ref`, and therefore EVERY renderer gets the withheld form: this logger, a future logger, and a
// `%v` in a caller that has never heard of this package.
//
// WHAT IT IS NOT. It is not silence: `op` is product-fixed prose that still says the host answered and
// what was wrong with the answer, `Screen` still degrades, still flags `Degraded`, and still signals the
// supervisor (`docs/01` §6, fail-degraded-and-visible). And it is not a length cap — the reply used to be
// truncated to 120 bytes and the prover's 89-byte mission string arrived intact and INSIDE the cap.
type guardHostError struct {
	// op names what the host did. It is product-fixed prose, identical on a blank box, and therefore
	// outside core/opaque's perimeter by that package's own definition.
	op string
	// reply is what the host sent. It renders as a count and a keyed handle, never as itself; the handle
	// is the correlation token `24SPILL-P1` resolution (B) promises, and Reveal is the audited route for
	// anyone who genuinely needs the bytes.
	reply opaque.Ref
}

func (e *guardHostError) Error() string { return fmt.Sprintf("guard: %s: %v", e.op, e.reply) }

func hostFailure(op string, reply []byte) error {
	return &guardHostError{op: op, reply: opaque.Wrap(string(reply))}
}

// transportFailure is hostFailure for the errors composed ABOVE the response — the ones net/http builds on
// this package's behalf when the exchange never produced a reply this client could read.
//
// OPEN-FINDINGS `24SPILL-P11` (MED, prover pass 85), `gates/remote-host/CONTRACT.md` §4a `G-RH-d`.
//
// IT IS DELIBERATELY THE SAME RULE, SPELT THE SAME WAY, AS services/inference's — identical name, identical
// signature, identical branch — for the reason `hostFailure` gives above it: `grep -rn 'func
// transportFailure' services/` returns the membership of the class, and that visibility is exactly what was
// missing when this file was swept at `24SPILL-P6` and its sibling was not. `24SPILL-P11` is the SAME
// property failing at BOTH members at once, which is why it is one row and not two. The reasoning behind
// every clause is written out once, at `services/inference/ollama.go`'s copy; what follows is what is
// specific here.
//
// THE MEASUREMENT AT THIS CLIENT. A raw net.Listen host that reads the appliance's own request and hands a
// fragment back in a malformed reply returned 522 bytes of the content this guard was asked to classify,
// through `malformed MIME header line: "…"`, uncapped — while the same host answering CORRECTLY was
// withheld in the same run. This client is `24SPILL-P6`'s, the one that WAS swept: the sweep closed every
// arm below `resp` and neither sweep ever closed the arm above it.
//
// AND THE BASE URL STAYS IN THE MESSAGE for the same reason `g.model` does above: it is configuration,
// identical on a blank box, and outside core/opaque's perimeter by that package's own definition.
func transportFailure(ctx context.Context, baseURL string, err error) error {
	// The branch is taken on THIS APPLIANCE'S OWN state, never on the error's text: a deadline or a
	// cancellation is something this side did, and saying so is true without reading a byte the host sent.
	op := fmt.Sprintf("the HTTP exchange with the guard host at %s failed before a usable reply was in hand", baseURL)
	if ctx.Err() != nil {
		op = fmt.Sprintf("the request to the guard host at %s was cut short by this appliance (deadline or cancellation)", baseURL)
	}
	return &guardHostError{op: op, reply: opaque.Wrap(err.Error())}
}
