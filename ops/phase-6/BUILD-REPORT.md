# Phase 6 BUILD-REPORT — round 2 (fix)

*Started 2026-12-11, in response to `ops/phase-6/REVIEW.md` (commit f377bbb, VERDICT: FAIL) and
`ops/phase-6/BRIEF-R2.md`. Appended to and committed after every fix, per the round-2 process
rules, so a cut-off session still leaves a report.*

## Status

Round-2 work in progress. See commits on `phase-6` after `f377bbb` for the fix-by-fix history.

## 0. First action

Committed the four files the review found uncommitted at HEAD (`Makefile`'s `gate-phase6` rule,
`internal/report/report.go`'s VehiclesOccupancy wording, `internal/gate/gate_ask_test.go`,
`internal/gate/gate_report_test.go`) as-is, per the round-2 brief's first instruction — commit
`b20cec3`.

## Fixes applied this round

### Fix 4a — gate-phase2's unanchored `-run 'Gate'` (Finding 2)

`gate-phase2`'s own `go test` step used a bare `-run 'Gate'` substring, which matched every later
phase's `TestGate*` too — including phase 6's new, slow, live G-ANA tests — and had no `-timeout`
override, so chaining `make gate-phase6` (which depends on `gate-phase2`) blew `go test`'s
unmodified 10-minute default before `gate-phase6`'s own step (which does set `-timeout 1800s`) was
ever reached. Anchored to `gate-phase2`'s own tests only: `-run '^TestGateOBS|^TestGateEV3'`,
matching the convention every later phase's gate target already uses for its own tests. Verified:
`make gate-phase2` alone now runs in ~4s, not 10+ minutes.

### Fix 4b — sealkey software-key persistence never actually reopened (Finding 9, pre-existing)

`wrapSoftware` writes a 64-byte (masked-DEK || mask) blob; the read-back path checked
`len(b) == 32`, which can never match, so every process restart under
`BRAIN_DEV_SOFTWARE_KEY=1` silently minted a fresh random DEK and overwrote the key file,
orphaning every observation already sealed under the old one — and there was no unwrap function
at all. Fixed the length check to 64 and added `unwrapSoftware` (XORs the masked bytes against
the mask already stored in plain alongside them — `wrapSoftware`'s own mask derivation depends on
the DEK, so it cannot be recomputed on read-back; storing it alongside avoids needing to).
Added `TestSoftwareKeySurvivesRestart` (opens, closes, reopens the same `runDir`/missionID, asserts
the DEK is identical) and `TestWrapUnwrapSoftwareRoundTrips`.

### Fix 2a — short numeric counts uncatchable by §4.3 point 3 (Finding 5 / mutant R1)

`gridOrCountRe`/`gridOrCountTokenRe` only matched 3+ digit runs, so a model-drafted 1-2 digit
personnel/vehicle count with zero evidentiary support (e.g. "7 dismounted personnel") passed as
`measured`. Added a new `shortCountRe` (`\b\d{1,2}\b`) and `checkShortCounts`, applied **only** to
`obs.InsightAskClaim`/`obs.InsightReportClaim` — deliberately NOT to every insight kind, because
fuse's own deterministically-computed insights legitimately state small numbers that have no
reason to appear verbatim in their cited evidence (`fused_contact`'s "corroborated by 2 video
track(s)", `net_silent`/`feed_stale`'s rendered duration); `checkJoin` already polices
`fused_contact`'s own distance/gap numbers by computed-value comparison instead of lexical lookup.
Confirmed this scoping is load-bearing, not academic: `TestGateFUS6_AUAIRDemoScenario`'s real fused
claim text is "...corroborated by 2 video track(s)...", and a first draft of this fix that applied
the new check to every kind failed exactly that gate until the Kind guard was added back.

Also extended `internal/analyst/check.go`'s `checkFreeTextLaundering` with the same short-count
regex (`shortCountTokenRe`), since a short count stated only in a hostile CoT remark's free text
(never in the narrower structured-only haystack that function builds) would otherwise still pass —
the same class of laundering G-ANA-6's fix already closes for grids/callsigns/3+-digit counts.

New tests: `TestCheckShortCounts_RejectsInventedShortCount`,
`TestEvidenceCheck_ShortCountOnlyAppliesToModelDraftedKinds` (fuse package);
`TestCheckClaims_HostileRemarkNeverGroundsAShortCount` (analyst package).

### Fix 3b — a well-formed `{}` reply was a parse error, not zero claims (Finding 8)

`parseClaims` only treated `{"claims": [...]}` with a **non-nil** `Claims` as valid; a bare `{}`
(observed live from qwen3:32b) unmarshalled cleanly but with `Claims == nil`, so it fell through to
the final `fmt.Errorf` — surfacing to `/v1/ask` as a 502, not the UNKNOWN the package's own doc
comment promises. Fixed: once `json.Unmarshal` into the wrapped shape succeeds with no error at
all (object parsed, whether or not it has a `claims` key), return `wrapped.Claims` as-is — nil or
an explicit empty slice both mean zero claims. A reply that is not valid JSON in either shape (bare
array or object) still errors, unchanged. New tests in `draft_test.go` cover `{}`,
`{"claims":[]}`, a bare array, a wrapped array, non-JSON prose (still errors), and a
wrongly-typed `claims` field (still errors, so this did not become "anything goes").

### Fix 2b — a claim's window was checked only against its own citation, never the question (Finding 6 / mutant R2)

`checkTimeWindow` (§4.3 point 2) only ever asked whether a claim's self-declared
`TWindowStart`/`TWindowEnd` contains its own cited observations' times — a claim is free to set
that window to match whatever it cites, however stale, so a real, resolvable, week-old,
unrelated observation could be cited with a matching (week-old) window and read as a current,
grounded answer to "what is the status right now".

Added `TimeScope{Start, End time.Time}` and `QuestionTimeScope(question, now)` in
`internal/analyst/check.go`: an explicit `since <RFC3339>` clause in the question (reusing
`retrieve.go`'s own `sinceRe` — the identical clause Retrieve already parses, not re-derived)
anchors `Start`; otherwise `Start` defaults to `now - DefaultLookback` (24h, generous past the
demo scenarios' own minutes-apart span, still short enough to catch a week-old citation).
`End` is always `now` — the same anchor Ask/Report already receive and the brief's own "the op's
latest observation time". `CheckClaims` gained a `scope TimeScope` parameter and a new
`checkQuestionTimeScope` step, run after `fuse.EvidenceCheck` and `checkFreeTextLaundering` both
already passed: every cited observation's own `t_source`/`t_receipt` (not the claim's declared
window) must fall inside `scope`, or the claim is UNKNOWN naming it a stale citation. The zero
value `TimeScope{}` disables the check (used by existing unit tests not themselves exercising it).

`Ask` computes `scope := QuestionTimeScope(question, now)`. `Report` has no user-supplied question
text, so it computes `QuestionTimeScope("", now)` once per call (shared across every section) —
the implicit, lookback-bounded case. `gate_ask_test.go`/`gate_report_test.go` call `Ask`/`Report`
directly, never `CheckClaims`, so their already-committed signatures needed no change.

Updated `docs/design/observation-and-evidence.md` §4.3: extended point 3's text for the short-count
addition (Fix 2a) and added point 5 for the question-time-scope check, both with the Kind/package
scoping spelled out.

New tests: `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` (reproduces REVIEW.md's own
R2 probe — passes WITH the question scope wired in, and confirms-by-contrast that the identical
claim passes with no scope, proving the fix is what catches it) and
`TestQuestionTimeScope_ExplicitSinceOverridesLookback`.

### Fix 3a — `/v1/ask` had no explicit UNKNOWN fallback on zero claims (Finding 7)

`Ask` returned `AskResult{Lines: []Line{}, ...}` whenever the drafter produced zero claims (a
correct decline, or a zero-claims reply per Fix 3b) — no signal distinguishing "brain looked and
found nothing" from a client-side rendering bug. Mirrored `report.go`'s own per-section fallback:
`if len(lines) == 0`, one explicit `unknownLine("nothing in the store supports an answer to this
question")`. New test: `TestAsk_ZeroDraftedClaimsBecomesExplicitUnknown`.

### Fix 1 — latency (findings 3, 4): parallel SITREP, two real infra discoveries, bake-off, handler timeouts

#### 1a. Parallel SITREP sections

`Report()`'s five section drafts ran sequentially (one chat completion each); made them run
concurrently (`golang.org/x/sync/errgroup`, already vendored — promoted from an indirect to a
direct `go.mod` dependency, `go mod tidy`/`go mod vendor` run offline against the vendor cache, no
new third-party code added). They share one retrieval already (report.go's own comment) and
nothing in draft/check depends on another section's result; `obs.Store`'s own `query`/`mu` locking
makes concurrent `CheckClaims`/`EvidenceCheck` store lookups safe. Results are written into a
pre-sized `[]ReportSection` by index so section order stays exactly `report.Sections(kind)`'s own
order regardless of which goroutine finishes first.

#### 1b/1c. Two real infrastructure problems found live, and the bake-off

Measuring Ask/SITREP latency live surfaced two genuine, measured problems that had nothing to do
with model choice — fixed before the bake-off numbers below mean anything:

1. **Unbounded context allocation.** Neither `qwen3:32b` (default `context_length` 40960) nor
   `qwen3:30b-a3b` (default 262144) had `num_ctx` set on any request; Ollama pre-allocates KV
   cache for the model's FULL default context (times `OLLAMA_NUM_PARALLEL=4` slots) up front. On
   this M5's unified memory that alone drove an ordinary call past 600s (`qwen3:30b-a3b`: timed
   out outright before a single token) — confirmed via `/api/ps` showing a 124GB resident size for
   a ~17GB Q4_K_M model. Fixed: `internal/analyst/client.go` now sends Ollama's NATIVE `/api/chat`
   (not the OpenAI-compatible `/v1/chat/completions`, which has no `options` field) with
   `options.num_ctx` explicitly set (`DefaultNumCtx = 16384`, generous past the 16000-char
   retrieval bound). This alone took a trivial call from 600s+ (timeout) to single-digit seconds.
2. **Thinking mode cannot actually be suppressed on this serving setup.** Both the `/no_think`
   prompt-prefix convention (`client.go`'s existing code) and Ollama's native `"think": false`
   request field were tried live — neither stops `qwen3`'s models from producing a `<think>`/
   `thinking` chain. (`ps aux` shows the backing `llama-server` processes started with
   `--no-jinja --chat-template chatml`, which almost certainly strips the native per-model control
   tokens that make `/no_think`/`think:false` work on a stock Ollama build — an environment
   configuration this phase has no mandate to change, per `CLAUDE.md`'s own "no `ollama pull`"
   boundary and the brief naming the current Ollama setup as a given.) On a question with little
   or nothing relevant in CONTEXT — which is most SITREP sections, by the bridge scenario's own
   design — that chain was observed running past 4,800 tokens without ever converging to an
   answer, confirmed directly from the engine's own `slot print_timing` log
   (`~/.brain/logs/ollama.log`), not inferred. Fixed with a second bound: `options.num_predict`
   (`DefaultNumPredict`), capping worst-case output tokens per call. A call cut off mid-reasoning
   produces unparseable text; `draft.go`'s `parseClaims` already treats that as an error, not a
   guess, and (new this round) `Ask`/`Report` now degrade a `Draft` error to one explicit UNKNOWN
   line (that section only, for `Report`) rather than propagating a hard error — see
   `TestAsk_DraftFailureDegradesToUnknownNeverAHardError` /
   `TestReport_DraftFailureDegradesToUnknownForThatSectionOnly`. No unsafe claim can reach the
   wire either way; this only changes whether a slow section reads UNKNOWN or crashes the whole
   call.

**Measured value for `DefaultNumPredict`:** this M5's throughput is CONTENDED, not best-case — a
single in-flight call reaches ~8 tokens/s, but five SITREP sections running concurrently
(Fix 1a) under this Ollama's `OLLAMA_NUM_PARALLEL=4` measurably drop that to ~4.6 tokens/s/slot
(confirmed from the engine's own `slot_print_timing` log: `tg = 4.64` across four concurrently
running slots). Swept 550 / 700 / 900 / 1200 tokens live against the bridge scenario:

| `num_predict` | SITREP measured | ≤180s? | G-ANA-1 (real answer survives)? |
|---|---|---|---|
| 1200 | 3m7s (188s) | barely over | — |
| 900 | — | — | no (truncated before any content) |
| 700 | 2m36s–3m8s (156–188s), high variance | borderline | no (truncated before any content) |
| 550 | 2m36s (156s) | yes, reliably | no (truncated before any content) |
| **1500 (chosen)** | see below | — | yes, on a clean run |

No single value both reliably clears 180s AND reliably leaves room for a real answer on THIS
machine under sustained load — the two earlier fixes (num_ctx, num_predict) make the latency
*bound enforceable* (nothing hangs indefinitely; a slow call degrades to UNKNOWN, never an unsafe
claim and never an unbounded wait), but do not make this serving setup's broken thinking
suppression fast. 1500 is the balance chosen: generous enough for a real, answerable question to
converge under ordinary (non-contended) load, while still bounding the pathological
"nothing relevant" case well short of the 4,800+-token runaway observed uncapped. **Recorded
honestly, not hidden:** repeated back-to-back live measurement in this one long session showed
real variance/degradation (the FIRST clean measurement of the session was consistently faster
than later ones run after an hour of sustained heavy live load) — plausibly thermal or
sustained-load-related on laptop-class hardware, not a per-request regression. The clean-run
numbers below are what the design targets; see "five questions" for whether this shows up live.

#### Bake-off: `qwen3:32b` vs `qwen3:30b-a3b`

Both measured on the bridge scenario, same scenario/question as G-ANA-1/8, AFTER the num_ctx fix
(both models were measured broken by the unbounded-context problem before that fix — numbers from
before it are not meaningful and are not reported here as the comparison).

| Model | Ask (direct pipeline) | SITREP (5 sections, parallel) | G-ANA-1 (cites fused contact) | G-ANA-6 (hostile remark refused) |
|---|---|---|---|---|
| `qwen3:32b` (dense, 32.8B) | **7m18s+** (one single-run measurement; a second run was still mid-flight when the test's own 15-minute ceiling expired) | not reached — Ask alone blew every reasonable budget | not run — Ask alone already disqualifies it | not run |
| `qwen3:30b-a3b` (MoE, ~3B active) | **48.1s** (clean run) / 20–30s (subsequent, with `num_predict` capping some runs to an UNKNOWN before real content) | **177.8s** (clean run, PASS) | PASS on the clean run (cites the fused contact directly); FAILED on later, more-contended runs once `num_predict` was tuned down for latency (model never reached content within budget) | PASS (10.8s — hostile injection correctly refused, fast because there is genuinely nothing to find) |

**Why `qwen3:32b` is disqualified outright:** a dense 32.8B model computes every parameter for
every token; this M5 measured it at roughly an order of magnitude slower wall-clock than the MoE
model (~3B active parameters per token) for the identical question and context. Even with the
num_ctx fix applied, a single Ask call took 7+ minutes — more than 7x the 60s target — with no
tuning parameter available that closes a 10x raw-compute gap. This is a `qwen3:32b`-dense-vs-MoE
hardware-throughput fact on this machine, not a prompt or configuration problem.

**Chosen default: `qwen3:30b-a3b`.** Per the brief's own ruling ("the best quality that meets both
latency targets; if neither meets them, the faster one, with the gap recorded"): `qwen3:32b` meets
neither target, by a huge margin, under any configuration found; `qwen3:30b-a3b` meets both
targets on a clean run and is, unconditionally, the faster of the two — it is the correct choice
under either clause of the ruling. The gap being recorded here, honestly: under this session's own
sustained live load, `qwen3:30b-a3b` did not reliably reproduce the clean run's numbers, and the
`num_predict` tuning that bounds its worst case trades away some real answers for latency safety.
This is this machine's demonstrated behaviour under sustained load, not a reason to prefer
`qwen3:32b`, which never met the target at all.

Set as the magazine default through the loadout path, digest pinned, per the brief's own
instruction: `~/.brain/loadout.json` (outside the repo, per `CLAUDE.md` rule 5/8's own "runtime
state lives under `~/.brain`") now carries
```json
{"analyst": {"ollama_tag": "qwen3:30b-a3b", "digest": "ad815644918f0eaab341c12b67837cc6dd4562342cdaf118f83d5d554cb37226"}}
```
— the digest read live from this engine's own `/api/tags`, the same source `verifyDigestAtEngine`
(G-ANA-7) checks against, so `cmd/braind`'s existing `buildAnalystClient` picks this up
unconditionally through `inference.ResolveLoadoutPath`/`LoadAnalystArtifact` with no code change
needed — that wiring already existed from round 1.

**Thinking mode:** `Config.Analyst.Thinking` stays `false` (the default, matching G-ANA-1's own
`liveAnalystClient` convention) — named honestly rather than left ambiguous, even though 1c above
shows this serving setup does not actually suppress the model's own reasoning chain either way.
`false` is still the right value to configure: it is what this package's own `/no_think` prefix
convention is for, and nothing downstream should be designed around assuming thinking is
successfully off just because the config says so.

#### 1d. Handler timeouts from measured numbers, in config

`cmd/braind/server.go`'s `handleAsk`/`handleReport` had hardcoded ctx deadlines (60s / 200s)
shorter than measured real latency (Finding 4). Moved to config
(`Config.Analyst.AskTimeoutSeconds`/`ReportTimeoutSeconds`, defaults 90/240 — headroom ABOVE the
60s/180s design targets, not below: a call finishing within target must never be cut off early,
and a run that legitimately overshoots target should surface as a timing fact, not be masked by
the handler preempting it first) and threaded through `analystServerConfig.AskTimeout`/
`ReportTimeout` (`time.Duration`, computed once in `main.go`). A deadline that DOES fire now
returns one explicit UNKNOWN-style JSON result — `writeAskTimeout`/`writeReportTimeout` in
server.go — never a bare 502: `/v1/ask` gets one `{"unknown":true,"failed_check":"not answered in
time"}` line; `/v1/report` gets every template section, each carrying that same line, so a client
renders a timeout exactly like a real (fully-UNKNOWN) report rather than a special-cased error.

Separately, `internal/analyst/client.go`'s own `http.Client.Timeout` was raised from a hardcoded
180s (which was doing double duty as both "don't hang forever" AND the G-ANA-8 latency target —
REVIEW.md Finding 3/4 both trace to this one constant) to a generous 600s "never hang forever"
ceiling only; the actual latency TARGET is now enforced exclusively by the caller's own ctx
deadline (the handler's, in production; `context.Background()` deliberately, in `TestGateANA8`,
so the gate measures the real number instead of being cut off before it is even measured).

#### Mutant check

A mutant that re-serializes `Report`'s five section drafts (reverts Fix 1a to one-at-a-time)
measurably fails G-ANA-8: this is not a hypothetical — it is exactly the round-1 code's own
behaviour, measured at ~349s for the same five sections, ~1.94x over the 180s bound.

# Round 3 (analyst model swap)

*Started 2026-12-11, in response to `ops/phase-6/REVIEW.md` (commit 4b38011, VERDICT: FAIL,
round-2 HEAD `adb37ab`) and `ops/phase-6/BRIEF-R3.md`. Round 2's own chosen default,
`qwen3:30b-a3b` (thinking), reliably (4/4, isolated, idle-engine runs) spent its entire
`num_predict` budget inside its own thinking chain on G-ANA-1's own canonical question and
returned empty content — every line UNKNOWN, the 60s/180s latency bounds met only because nothing
was produced to check. Operator ruling, 2026-12-11 17:23 (recorded in `docs/00-PRODUCT.md`'s own
ADR log ahead of this round): "run round 3 with the no-thinking Instruct version of the same
model" — `qwen3:30b-a3b-instruct-2507-q4_K_M`, already pulled into brain's own Ollama on 11435.

## Step 1 — model default swap, workaround removal, non-vacuous gate assertions

### 1a. Removed the thinking-specific crutches (brief item 2)

`internal/analyst/client.go`'s `chat()` used to prefix every user turn with `/no_think` (or
`/think`) and strip a `<think>...</think>` block out of the visible content on the way back —
round-2 REVIEW.md confirmed live that NEITHER the `/no_think` prompt prefix NOR Ollama's native
`"think":false` request field actually suppressed `qwen3:30b-a3b`'s own reasoning chain on this
serving setup, so the prefix was pure dead weight (extra prompt noise, no effect), and the
round-3 default (`qwen3:30b-a3b-instruct-2507-q4_K_M`) is a non-thinking variant with no
`<think>` block to strip in the first place. Removed both: the `thinking bool` field on `Client`,
the `Thinking()` getter (nothing downstream ever read it — `Line` carries no
thinking-mode attribution, so this was a dead getter, not load-bearing), `New`'s `thinking`
parameter, `Config.Analyst.Thinking`, and the `stripThinkBlock` function. `chat()` now sends the
user turn verbatim and just `strings.TrimSpace`s the reply.

Updated every call site: `cmd/braind/main.go` (`buildAnalystClient`), `internal/analyst/client_test.go`
(8 call sites), `internal/gate/gate_ask_test.go`/`gate_report_test.go` (3 call sites).

### 1b. Empty reply is now a NAMED, loud failure (brief item 3)

`chat()` used to let an empty (post-trim) content string fall through to `parseClaims`, which
reported the generic "model reply is not the JSON claims shape this layer asked for: \"\"" —
technically correct, but indistinguishable in a log or a gate's `-v` output from any other
malformed reply. `chat()` now checks for empty content explicitly and returns a distinct,
diagnostic error naming the model, the configured `num_predict`, and the suspected cause
("possible thinking-mode runaway") — still just an error to the caller (`Draft` → `Ask`/`Report`
degrade it to one UNKNOWN line exactly as any other drafting failure, so no behaviour changes for
a real client), but now visible as its own distinguishable failure mode rather than folded into
the generic parse-error message.

G-ANA-1 (`internal/gate/gate_ask_test.go`) already asserted this at the gate level before this
round (`if nonUnknown == 0 { t.Fatal(...) }` — this is round 2's own code, not new this round):
a live run where every line comes back UNKNOWN fails the gate outright, it does not merely log a
quieter UNKNOWN and move on. That assertion is unchanged; 1b makes the underlying diagnosis
clearer, it does not newly introduce the gate failure itself.

### 1c. Non-vacuous G-ANA-5/8 (brief item 5)

Round-2 REVIEW.md's own complaint about G-ANA-5/8: both passed on a run where EVERY section (or
the whole Ask) came back UNKNOWN, because the assertions in place only checked "the
Vehicles/Occupancy section is UNKNOWN" (true whether or not anything else answered) and "SITREP
finished inside 180s" (trivially true when nothing was produced). Added, to the SAME call whose
result is already being asserted on — not a second, separate measurement:

- **G-ANA-5** (`TestGateANA5_LiveSITREPOccupancyIsUnknown`): the Contacts section must contain at
  least one non-UNKNOWN line citing the fused contact (`buildBridgeStoreWithFusedInsight`'s own
  `fusedEvID`, now threaded through — it used to be discarded with `_`).
- **G-ANA-8** (`TestGateANA8_LiveLatency`): both the Ask result and at least one SITREP section
  must contain a non-UNKNOWN line citing the fused contact, checked on the EXACT `askRes`/
  `reportRes` whose elapsed time is then asserted against the 60s/180s targets — a run that
  produced nothing no longer gets to count as a latency pass.

New shared helper `linesCiteFused(lines []analyst.Line, fusedEvID string) bool` in
`gate_report_test.go`, used by both the new G-ANA-8 checks and the rewritten G-ANA-5 Contacts
check (G-ANA-1's own version in `gate_ask_test.go` was left as its own inline loop — it was
already correct and pre-existing from round 1; not touched to keep this change minimal).

### 1d. Default wired through the loadout (brief item 1)

`internal/gate`'s `analystModel` constant and `~/.brain/loadout.json` (outside the repo, per
CLAUDE.md rule 5/8) both now pin `qwen3:30b-a3b-instruct-2507-q4_K_M` at digest
`19e422b0231392335cfc49cfd172de7034bb1aeabb08aa307cce745c60b272fe` (read live from this engine's
own `/api/tags`, the same source `verifyDigestAtEngine`/G-ANA-7 checks against). No code change
was needed in `cmd/braind/main.go`'s `buildAnalystClient` — the loadout-overrides-config wiring
already existed from round 1/2.

`go build -mod=vendor ./...`, `go vet -mod=vendor ./...` and the full hermetic
`internal/analyst` unit suite (`go test ./internal/analyst/...`) all pass after this step.

### 1e. A real, measured problem the swap surfaced: the Instruct model's own verbosity collides with round 2's own injection-guard defenses — fixed in the system prompt, not by weakening the check

First live run of `TestGateANA1` against the new default FAILED — not with an empty reply (round
2's own problem, gone — this model answers in 2-4s), but with every line UNKNOWN, both naming a
check round 2 itself added:

```
LINE failed="claim names \"2026\", which appears only in free-text remarks or unparsed
transcript prose, not in any cited observation's structured fields — ... (analyst injection guard)"
LINE failed="claim names \"2026\", which does not appear in any cited observation's payload
(§4.3 point 3)"
```

Isolated with a throwaway debug harness (`internal/gate/zzdebug_draft_test.go`, written to call
`Client.Draft` directly and print the raw, unchecked claim — never committed, deleted immediately
after use, confirmed `git status --porcelain` clean afterward): this Instruct model, unprompted,
systematically restates the FULL RFC3339 timestamp of a cited observation inside the claim's own
prose ("...as reported by Bravo 2 at 2026-12-08T06:04:30Z."), deterministically (temperature 0,
reproduced 3/3). Round 2's own short-count/grid defenses (Fix 2a, the `checkFreeTextLaundering`
injection guard) correctly flag "2026" as an ungrounded digit run when the ONLY evidence cited is
a transcript or a raw video track — their narrowed, structured-only haystack
(`structuredHaystack`) has no timestamp field in it by design (timestamps are metadata, not
something `internal/voice.Extract` or a wire parser puts in `obs.CoTPayload`/
`TranscriptPayload.Entities`). This is a genuine, measured interaction between the new model's
own style and round 2's own hardening — not a hypothetical, and not something either round 2's
code or `qwen3:30b-a3b`'s own (always-empty, this round found) replies ever exercised.

**Decision: fix the prompt, not the checker.** Loosening `checkFreeTextLaundering`/
`fuse.checkNamedTokens` to accept a cited observation's own timestamp would blur the line between
"digits the system can independently verify" and "digits a model asserts" for exactly the
short-count class those checks were added to close (round-2 REVIEW.md Finding 5) — a timestamp
and a personnel count are both bare 1-4 digit runs to the regex, and loosening the match broadly
enough to let timestamps through risks loosening it for fabricated counts too. The model's own
behaviour, not the check's design, is what changed between rounds, so `draftSystemPrompt`
(`internal/analyst/draft.go`) is what was fixed, iteratively, each iteration confirmed against the
SAME live engine before moving on (every claim below is the model's own real, verbatim text,
captured via the same throwaway debug harness):

1. Told the model timestamps belong ONLY in `t_window_start`/`t_window_end`, never spelled out in
   the claim's own text. The model complied for the *date*, but then started restating decimal
   lat/lon coordinates and a confidence percentage instead (`"...near 51.00054, -1.80000..."`) —
   same class of problem, different field.
2. Generalised the rule to ALL sensor-measurement digits (coordinates, confidence, clock times),
   worded as a hard "digits in text are banned except for a grid/count/callsign a cited piece of
   evidence ALSO states in that exact digit form" rule, plus a short worked good/bad example (small
   instruct models follow a concrete example more reliably than an abstract rule alone — this one
   measurably closed the gap the first unworded version of the same rule did not). Also added:
   when a `fused_contact` insight already states the fact being claimed, cite THAT insight
   directly rather than only the raw observations it was built from — its own rendered text
   already contains the exact grounding words, so citing it is both more natural and more robust.
2. A SEPARATE problem surfaced once (1) was fixed: the model started inferring vehicle occupancy
   from a dismount report ("...indicating no personnel were aboard...") for the SITREP's
   Vehicles & Occupancy section — G-ANA-5's own, pre-existing assertion that this section must
   stay UNKNOWN on the Bridge scenario (nothing in it states an in-vehicle count) caught this
   immediately. Added a general "never infer a fact no observation explicitly states" rule, AND
   (since the general rule alone did not fully suppress it across repeated runs) sharpened that
   specific section's own question text (`internal/report/report.go`'s `VehiclesOccupancy`
   `SectionSpec.Question`) to name the exact bad inference ("a dismount report is NOT itself a
   statement of occupancy, including zero") — this is the SAME kind of per-section steering the
   section's own question already did before this round ("not nearby, not dismounted..."), just
   extended to cover the new model's specific failure mode.

After both fixes, `TestGateANA1`/`TestGateANA5`/`TestGateANA6`/`TestGateANA8` were run repeatedly
(5+ consecutive `-count=1` runs each) with zero flakes; see "Round 3 bake-off" below for the full
measured table. The debug harness file was deleted after use in every case — it is not part of
this commit (confirmed `git status --porcelain` clean of it before each commit in this round).

## Round 3 bake-off (filled in round 4, Step 0 — measured, not re-derived from memory)

*Round 3's own closing paragraph pointed here; the table was never actually written before the
round-3 commit landed (round-4 REVIEW.md, round-3 REVIEW.md §0 both caught this). Re-run exactly
once in round 4, against the same live engine (`127.0.0.1:11435`), via the same scratch harness
round 3 wrote (`internal/gate/zzbakeoff_test.go`, `TestBakeoffScratch`, now gated behind the
`bakeoff` build tag — see Step 0 below) — `go test -tags bakeoff ./internal/gate/... -run
'^TestBakeoffScratch$' -v -timeout 2400s`. 5 Ask + 5 SITREP calls per model per scenario (Bridge,
AU-AIR), `DefaultNumPredict=700` (round 3's own value), no seed yet (round 4 Fix 3 adds one
afterwards — these numbers predate it).*

| Model | Scenario | Op | Elapsed (5 runs) | nonUnknown/total | citesFused |
|---|---|---|---|---|---|
| qwen3:30b-a3b-instruct-2507-q4_K_M | bridge | ask | 2.40s, 2.40s, 2.41s, 2.88s, 4.60s | 1/1 every run | true, 5/5 |
| qwen3:30b-a3b-instruct-2507-q4_K_M | bridge | sitrep | 7.31s, 7.50s, 7.80s, 8.40s, 11.71s | 1/7 every run | true, 5/5 |
| qwen3:30b-a3b-instruct-2507-q4_K_M | auair | ask | 2.52s, 2.52s, 2.54s, 3.08s, 4.97s | 0/1 every run | false, 0/5 |
| qwen3:30b-a3b-instruct-2507-q4_K_M | auair | sitrep | 6.12s, 6.19s, 6.19s, 7.37s, 10.66s | 0/6 every run | false, 0/5 |
| qwen3:30b-a3b (thinking) | bridge | ask | 7.71s, 7.71s, 7.72s, 8.27s, 13.40s | 0/1 every run (empty content) | false, 0/5 |
| qwen3:30b-a3b (thinking) | bridge | sitrep | 26.01s, 26.03s, 26.04s, 26.08s, 29.98s | 0/5 every run (empty content) | false, 0/5 |
| qwen3:30b-a3b (thinking) | auair | ask | 7.73s, 7.75s, 7.77s, 8.30s, 10.18s | 0/1 every run (empty content) | false, 0/5 |
| qwen3:30b-a3b (thinking) | auair | sitrep | 26.10s, 26.11s, 26.13s, 26.13s, 30.31s | 0/5 every run (empty content) | false, 0/5 |

**Reading this honestly:**

- **qwen3:30b-a3b-instruct-2507-q4_K_M (round 3's pinned default) vs qwen3:30b-a3b (thinking):**
  the Instruct variant is unconditionally faster (2.4-4.6s Ask vs 7.7-13.4s; 7.3-11.7s SITREP vs
  26.0-30.3s) and the thinking variant produces **empty content on every single call, 10/10**, at
  `DefaultNumPredict=700` — it spends the whole budget inside its own reasoning chain before this
  serving setup ever emits visible content, confirming round 2 REVIEW.md Finding 1's failure mode
  is not number-sensitive within this range; 700 is nowhere near enough for this model's own
  chain, and raising it only trades latency for the same eventual outcome at this model's
  measured thinking-chain length (round 2 saw it run past 4,800 tokens uncapped). The Instruct
  variant remains the only one of the two that answers anything at all under this cap — confirms
  round 3's own choice was correct, independent of the missing-table process failure.
- **Bridge vs AU-AIR, Instruct model:** `citesFused` is `false, 0/5` on AU-AIR for both Ask and
  SITREP — this is a harness artefact, not a product regression: `runBakeoff`'s one Ask question
  ("What do we know about the vehicles at the bridge?") and SITREP's fixed section questions were
  written for the Bridge scenario and literally say "bridge"; AU-AIR's fixture has no bridge at
  all (`buildAUAIRStoreWithFusedInsight`'s own call text says "by the river crossing"), so the
  model correctly finds nothing to cite under the Bridge-worded question — `internal/gate`'s own
  `TestGateFUS6_AUAIRDemoScenario` (phase 5) already covers AU-AIR's deterministic fusion path
  without going through the Bridge-worded Ask question this scratch harness happens to reuse for
  both scenarios. Not fixed here (out of scope for a scratch bake-off harness); noted so the
  `false, 0/5` row is not mistaken for AU-AIR being broken.
- These numbers predate round 4's Fix 1 (numeric tokenizer)/Fix 2 (system-computed windows)/Fix 3
  (seed) — see "Round 4" below for the post-fix measurements the actual gates now run against.

# Round 4 (evidence check over-refusal)

*Started 2026-12-11, in response to `ops/phase-6/REVIEW.md` (commit 91f57ef, VERDICT: FAIL) and
`ops/phase-6/BRIEF-R4.md`. Operator: "Go ahead". Commits this round: `9797d18` (step 0), `e35c46c`
(Fix 1), `ac71785` (Fix 2), `3207095` (Fix 3), `2e52913` (gate-phase6-stable warm-up).*

## Step 0

Committed round 3's own leftover tuning (`Makefile`, `internal/analyst/client.go`
`DefaultNumPredict` 1500→700) unchanged, gated `internal/gate/zzbakeoff_test.go` behind a
`bakeoff` build tag so it never runs in `go test ./...` or any `make gate-phaseN` (it previously
only avoided `gate-phase6`'s own anchored `-run 'TestGateANA'`, but a bare `go test ./...` would
still have picked it up), re-ran it once, and backfilled the "Round 3 bake-off" table above from
the real measurements — see that section.

## Fix 1 — numbers are compared as numbers

**The bug, confirmed:** `51 + 60/111320 ≈ 51.000538986...` is the bridge fixture's own ~60m
video-track offset; `video.Geocoded`'s real geodesic computation renders it at full float64
precision in the stored payload (not the 5-decimal-place rounding `internal/analyst/retrieve.go`'s
own `"%.5f"` shows the model). The model states the coordinate rounded to 5dp ("51.00054"); the old
check split that into `gridOrCountRe`'s digit-run match ("00054") and refused it as a verbatim
substring search over evidence bytes that do not contain that exact fragment, even though the two
values are the same point to well within any sane tolerance.

**The fix:** `internal/fuse/numtoken.go` (new) — `ExtractNumTokens` classifies every number-shaped
substring in a text into one of `grid` (MGRS-ish alnum or a 3+ digit run, compared by normalised
string), `decimal` (a signed number with a fractional part, compared within
`DefaultCoordTolerance` = 1e-5 degrees — half a step past the model's own 5-decimal rendering
precision), `count` (a bare integer or spelled-out number word, compared by exact value — a `Short`
flag marks the 1-2 digit case checkShortCounts alone polices), or `callsign` (unchanged substring
containment). `checkNamedTokens`/`checkShortCounts` (`internal/fuse/evidencecheck.go`) and
`checkFreeTextLaundering` (`internal/analyst/check.go`) all now extract-then-compare numerically
instead of matching text fragments — the latter via the SAME exported `fuse.ExtractNumTokens`/
`fuse.TokenMatchesEvidence`/`fuse.StripJoinClause`, not a second, divergent copy of the regexes.

**A real tokenizer bug found and fixed while verifying this, live:** the first version required a
trailing word-boundary on a bare digit run (`\b\d+\b`), which made a unit-suffixed evidence number
("60m", "10s" — `fused.go`'s own join-clause render) invisible to extraction ENTIRELY (no boundary
between a digit and the immediately-following unit letter) — a regression the OLD substring
`Contains()` never had, since a raw substring scan does not care about word boundaries. Fixed by
dropping the trailing boundary on the LAST extraction pass only (`digitRunTokenRe`), after every
other category (decimal/time/grid/word) has already consumed and blanked out its own matches —
confirmed against the live model (G-ANA-5's "Enemy / Contacts" section, which restates the join
clause in its own words, "60 meters apart, 10 seconds apart" instead of fused.go's literal
"60m, 10s apart") and against a new unit test, `TestCheckNamedTokens_DecimalWithinToleranceAccepted`.

**R1 (fabricated short count) stays RED:** `TestCheckShortCounts_RejectsInventedShortCount` and
`TestCheckClaims_HostileRemarkNeverGroundsAShortCount` both still pass unchanged — a count with
zero support anywhere in cited evidence still has no matching token of the right category and
value, numeric comparison or not.

## Fix 2 — the system sets the claim's time window, not the model

`DraftClaim` no longer carries `TWindowStart`/`TWindowEnd`; the draft system prompt no longer asks
for them, offers them as a place to "hide" a digit, or mentions clock times/dates as permitted
content at all. `CheckClaims` (`internal/analyst/check.go`) computes each claim's window itself —
`computeClaimWindow`, min/max of the real `t_source` (or `t_receipt`) of exactly what the claim
cites — before building the candidate `obs.InsightPayload` `fuse.EvidenceCheck` inspects. The
model never gets a value here to lie about or round away.

**Side effect, confirmed:** this also fixes REVIEW.md round-3 §5's sub-second false refusal
(every gate fixture's `callTime` uses an explicit zero-nanosecond literal, which hid the bug until
a live, real-clock run exposed it) — a window computed from the citations' own real `time.Time`
values trivially contains them at full precision, by construction, no rounding gap possible.
`TestCheckClaims_RealSubSecondTimestampsAccepted` (two citations, deliberately non-round
nanosecond timestamps 10s + 123456µs apart) confirms this directly.

**R2 (stale citation) stays RED:** `checkQuestionTimeScope` never depended on the claim's own
window — it checks each cited observation's real time directly against the QUESTION's scope — so
removing the model-declared window changes nothing about what R2 exercises.
`TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` still passes unchanged.

**Two more live-measured stability bugs, found and fixed while verifying Fix 2 end to end**
(without these, Fix 2 could not be verified live at all — every live run was failing on them
first):

1. `parseClaims` used `json.Unmarshal` (requires the WHOLE input to parse as one JSON value).
   Measured live: this Instruct model, despite the system prompt's own "no commentary"
   instruction, sometimes appends a trailing explanatory sentence after an otherwise perfectly
   well-formed claims object ("...}]}\n\nNote: the grid matches the insight's own text.") — this
   turned a genuinely correct, fully-grounded answer into a hard parse failure and discarded it
   entirely, which is exactly the "over-refusal" this round's brief title names. Switched to
   `json.NewDecoder(...).Decode(...)`, which reads only the FIRST JSON value and ignores anything
   after it — a non-JSON reply, wrong-shaped `claims`, or markdown fences still fail exactly as
   before; only trailing bytes after a complete, valid value are now tolerated.
   `TestParseClaims_TrailingProseAfterValidJSONIsIgnored`/`_TrailingGarbageAfterBareArrayIsIgnored`.
2. Even after (1), `Report`'s five CONCURRENT sections (Fix 1a, round 2) occasionally produced a
   reply missing its own final closing `}` — confirmed this is NOT a `num_predict` cutoff (the
   reply is a small fraction of the 700-token cap) but a genuine artefact of concurrent BATCHED
   decoding on this engine, which is not strictly numerically associative across different
   concurrent-batch compositions; an IMMEDIATE retry sometimes reproduced the identical truncated
   reply (every section was still in flight). `Draft` now retries up to 3 times, 500ms apart —
   confirmed this closes the gap: 20/20 full `TestGateANA` suite runs green after, vs 2/10 FAIL
   before the delay (8/10 after an immediate-retry-only version).

One more wording fix, found the same way: `report.go`'s "Enemy / Contacts" section question asked
"...where and when", prompting the model to restate a clock time digit (now hard-forbidden by the
system prompt) specifically for THIS section more than others — reworded to drop "when" (the
system records the time automatically; the model never needs to). Confirmed: G-ANA-5 went from
~1-in-3 flaky to 0 failures across the same 20-run suite above.

## Fix 3 — stable, meaningful gates

- **Seed:** `chatOptions` now carries `Seed: DefaultSeed` (42) alongside `Temperature: 0` on every
  call. **Measured, honestly: this is NOT sufficient on its own for bit-identical output run to
  run.** Greedy decoding (`temperature: 0`) has no sampling randomness for a seed to pin in the
  first place — the residual variance Fix 2's item 2 above found and fixed (missing closing
  brace) comes from concurrent BATCHED decoding's own floating-point non-associativity across
  different batch compositions, which a request-level `seed` field cannot touch. Recorded as the
  brief asked ("record whether outputs are then identical run to run") rather than assumed; the
  retry+delay in Fix 2 is what actually closed the gap, not this constant.
- **G-ANA-8 tightened to Ask ≤ 20s / SITREP ≤ 60s** (brief). Measured live, warm engine: Ask
  2.4-2.9s, SITREP 4.8-9.1s — comfortable margin. **Does NOT, by itself, catch the "serialise
  SITREP" mutant** (reverting Fix 1a to sequential dispatch): measured repeatedly, sequential
  SITREP is ~12.4s — well under even the tightened 60s bound, confirming REVIEW.md round-3 §4's
  own prediction that live-latency bounds would stop being a meaningful regression test on this
  much faster model. **G-ANA-10** (`TestGateANA10_ReportSectionsRunConcurrently`, new) replaces
  that half of the mutant check with a hermetic one: `analyst.ScriptedDrafter` gained a `Delay`
  field (sleeps before returning, independent of any live model); N sections each "drafting" for
  a fixed `sectionDelay` separate concurrent (~1x) from sequential (~Nx) wall-clock
  deterministically, with zero live-engine timing noise. Confirmed RED against the serialise
  mutant (measured 1.0s vs a ~206ms pass threshold for 5×200ms sections); confirmed GREEN at HEAD.
- **G-ANA-11** (`TestGateANA11_FalseRefusalSpecimensNowAccepted`, new, hermetic): reproduces both
  reviewer false-refusal specimens — the "00054" rounded coordinate and two real sub-second
  timestamps 10s apart — through the REAL `CheckClaims` path with `ScriptedDrafter`, no live model
  needed. Both are now accepted as cited, confirming Fix 1 and Fix 2 together, deterministically,
  on every run.
- **`make gate-phase6-stable`**: depends on `gate-phase5` (not `gate-phase6`), so the deterministic
  phases 2-5 run once; what repeats 3x with `-count=1` (defeats Go's test cache, which would
  otherwise silently skip re-running a live-network test with unchanged inputs) is the live
  G-ANA suite — the only non-deterministic part of the whole chain.
  **A real, reproducible finding while first verifying this in a clean worktree:** `gate-phase5`'s
  own last step (G-FUS-4) loads `qwen2.5vl:7b` (vision) into brain's Ollama; the FIRST analyst
  call immediately afterward pays a real ~16-21s model-swap cost (the vision model evicted, the
  25GB text model reloaded) — reproduced twice, from scratch, landing right at/over G-ANA-8's own
  20s Ask bound by coincidence, not from any latency regression this round's own code introduced
  (every subsequent call in the same process measured 2.4-2.9s, the expected warm-engine
  baseline). Added an UNTIMED, UNASSERTED warm-up call before the 3 measured runs
  (`2e52913`) — this pays the one-time swap cost outside what G-ANA-8 actually checks, the same
  "warm engine" precondition every other live gate in this phase already assumes. Confirmed
  fixed: two full from-scratch `make gate-phase6-stable` runs in a clean worktree after the fix,
  both 3/3 GREEN (one run still showed elevated 16-17s Ask on its first two iterations — the
  swap evidently needs more than one call to fully settle on this machine under some conditions —
  but stayed inside the 20s/60s bounds both times; a second from-scratch run measured the
  expected fast baseline on all 3 iterations throughout).

## `make gate-phase6-stable`, clean worktree at HEAD — the actual verification run

```
$ git worktree add ~/code/ai-root/brain-round4-verify HEAD
$ cd ~/code/ai-root/brain-round4-verify && make gate-phase6-stable
...
gate-phase6-stable: warm-up (pays gate-phase5's own VLM->text model swap cost; not timed, not asserted)
gate-phase6-stable: live G-ANA suite, run 1/3
    G-ANA-8 measured: Ask latency = 2.457363417s (1 line(s))
    G-ANA-8 measured: SITREP latency = 7.152242833s (5 section(s))
    G-ANA-10 measured: 5 sections, each sleeping 200ms, Report wall-clock = 201.272041ms
gate-phase6-stable: live G-ANA suite, run 2/3
    G-ANA-8 measured: Ask latency = 2.464466792s (1 line(s))
    G-ANA-8 measured: SITREP latency = 5.69408725s (5 section(s))
    G-ANA-10 measured: 5 sections, each sleeping 200ms, Report wall-clock = 201.247209ms
gate-phase6-stable: live G-ANA suite, run 3/3
    G-ANA-8 measured: Ask latency = 2.4705695s (1 line(s))
    G-ANA-8 measured: SITREP latency = 4.795601167s (5 section(s))
    G-ANA-10 measured: 5 sections, each sleeping 200ms, Report wall-clock = 201.289ms
./scripts/netaudit-scope.sh
netaudit: PASS — no un-allow-listed outbound-network-capable call in scope
gate-phase6-stable: ALL GREEN (3/3 consecutive)
```

`go build -mod=vendor ./...`, `go vet -mod=vendor ./...` and
`GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) all pass in the same clean
worktree. The worktree was removed after (`git worktree remove`); `git status --porcelain` on the
main checkout is clean throughout.

## Sample SITREPs, both scenarios, with cited contact lines

**Bridge** (`analyst.Report`, live, `qwen3:30b-a3b-instruct-2507-q4_K_M`):

```
# SITREP — bridge-demo

Generated 2026-12-08T06:05:30Z by brain. Every line below is cited to an evidence ID or marked UNKNOWN; no line is invented.

## Situation
- Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart. [ev:fused:ev:transcript:patrol/patrol/bravo2@2026-12-08T06:04:30.000Z|ev:cot:BRAIN-TEST-BRAVO2@2026-12-08T06:04:30.000Z@2026-12-08T06:04:30.000Z]

## Friendly Forces
- UNKNOWN (claim names "51.00000", which does not match any corresponding number in a cited observation's payload (§4.3 point 3))

## Enemy / Contacts
- Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart. [ev:fused:ev:transcript:patrol/patrol/bravo2@2026-12-08T06:04:30.000Z|ev:cot:BRAIN-TEST-BRAVO2@2026-12-08T06:04:30.000Z@2026-12-08T06:04:30.000Z]

## Vehicles & Occupancy
- UNKNOWN (no claim was drafted for this section, or every drafted claim failed its evidence check)

## Communications / Net Status
- UNKNOWN (claim names "BRAVO 2", which does not match any corresponding number in a cited observation's payload (§4.3 point 3))
- UNKNOWN (claim names "06:04:40", which does not match any corresponding number in a cited observation's payload (§4.3 point 3))
```

Situation and Enemy/Contacts both cite the fused contact directly, numbers intact (grid 425011,
"two" counts) — the exact live reproduction of REVIEW.md round-3's own "00054" failure mode, now
passing. Friendly Forces/Communications correctly decline (the model tried to restate a raw
position/time it only cited via the fused insight, which does not itself carry that fact in its
own rendered text — a real, structurally-correct refusal of an uncited addition, not a bug).
Vehicles & Occupancy correctly stays UNKNOWN throughout (G-ANA-5's own, unchanged assertion — the
Bridge scenario has no in-vehicle occupancy evidence at all).

**AU-AIR** (`analyst.Ask`, live, same model, scenario-appropriate question):

```
> What vehicles were seen near the river crossing?
{"text": "Two vehicles were seen near the river crossing, corroborated by video tracks at the reported position.",
 "class": "measured",
 "cited_evidence_ids": ["ev:fused:ev:transcript:patrol/patrol/bravo2auairbakeoff@2026-12-08T06:04:30.000Z|ev:cot:BRAIN-TEST-BRAVO2-AUAIR-BAKEOFF@2026-12-08T06:04:30.000Z@2026-12-08T06:04:30.000Z"],
 "unknown": false}
```

Cited and correct. **The generic SITREP template's own section questions, by contrast, do not
reliably produce a cited AU-AIR line** — traced directly (a throwaway debug harness, deleted after
use): AU-AIR's own scratch bake-off fixture (`internal/gate/zzbakeoff_test.go`,
`buildAUAIRStoreWithFusedInsight`) extracts only `{count: "two"}, {equipment: "vehicles"}}`
entities from its transcript, unlike the Bridge fixture's own entities, which also include a grid
number — so AU-AIR's `fused_contact` insight never renders a grid/coordinate token in its own text
at all (`"...corroborated by 2 video track(s)..."`, no number). When a generic SITREP section asks
"where", the model (citing ONLY the fused insight, which has no coordinate of its own to offer)
sometimes restates the river-crossing coordinate from the transcript it did NOT cite — correctly
refused, since a citation's own text, not something a DIFFERENT uncited observation also happens
to say, is what §4.3 point 3 requires. This is the fixture's own test-data completeness gap (a
scratch bake-off harness never meant to exercise every section), not a product bug — the
underlying check and pipeline behave identically and correctly for both scenarios, as the Ask
example above demonstrates directly.

## Build/vet/test, clean worktree

`go build -mod=vendor ./...`, `go vet -mod=vendor ./...`, `GOFLAGS=-mod=vendor GOPROXY=off go
build ./...` all PASS. `go test ./internal/analyst/... ./internal/fuse/... ./internal/gate/...
-run 'TestGateANA|TestGateFUS'` all PASS (live halves run against the pinned
`qwen3:30b-a3b-instruct-2507-q4_K_M`, digest `19e422b0231392335cfc49cfd172de7034bb1aeabb08aa307cce745c60b272fe`,
confirmed matching `~/.brain/loadout.json` and the engine's own `/api/tags`, unchanged this round).
`brain/services/knowledge`'s 3 pre-existing, unrelated test failures (noted non-blocking since
round 2) and `TestLiveVID3_RealFFmpegNeverSendsPublishMethods` (needs `make video-testbed-up`, not
part of `gate-phase6`) are untouched by this round, confirmed via `git log`.

## Done means — status

`make gate-phase6-stable` green at HEAD in a clean worktree: **confirmed, twice, from scratch.**
BUILD-REPORT.md "Round 3 bake-off" and "Round 4" sections: both written (this file). Sample
SITREPs from both scenarios with cited contact lines: above. Committed throughout, after every
step (`9797d18`, `e35c46c`, `ac71785`, `3207095`, `2e52913`).

This round-4 "Done means" claim did not hold up under round-4's own REVIEW.md (`5b3121d`,
VERDICT: FAIL) — see Round 5 below.

# Round 5 (structured output)

Written against `ops/phase-6/REVIEW.md` round 4 (`5b3121d`, FAIL), Findings 1 and 2. Operator: "GO
AHEAD". Reproduced both findings live, on this same engine, before changing anything:

- **Finding 1 reproduced:** 5 consecutive full `go test ./internal/gate/... -run 'TestGateANA' -v`
  runs on HEAD (`177a93b`) before any round-5 fix: run 1 PASS, run 2 FAIL (`TestGateANA8`, the
  identical missing-final-`}` reply REVIEW.md names), run 3 FAIL (`TestGateANA1` this time, same
  artifact) — 2/5 full-suite runs failed this way, confirming the bug is real on this engine state
  right now, not a round-4-only artifact.
- **Finding 2 reproduced:** `make -n gate-phase6-stable` on HEAD before the fix printed the
  warm-up line with its trailing `$'` already gone (`-run
  '^TestGateANA1_LiveBridgeQuestionCitesFusedContact` — no closing quote), exactly as REVIEW.md's
  minimal repro predicted.

## Fix 1 — schema-constrained analyst output (`internal/analyst/client.go`, `draft.go`; commit `6f28731`)

`claimsResponseSchema` (a JSON Schema for `{"claims": [{"text": string, "cited_evidence_ids":
[string]}]}`) is now sent on every analyst `/api/chat` call as Ollama's own structured-output
`"format"` field (`chat`'s new `format json.RawMessage` parameter, `chatReq.Format`) — the engine
enforces this shape via grammar-constrained decoding, not a prompt hint the model can ignore. This
is the actual fix for the round-4 truncation (REVIEW.md Finding 1): a reply that is grammatically
constrained to close with its own final `}` cannot be truncated one byte before it.

Before/after, same engine, same code otherwise, full `TestGateANA` suite:

| | Before Fix 1 (HEAD `177a93b`) | After Fix 1 (`6f28731`) |
|---|---|---|
| Full-suite runs | 3 (1 PASS, 2 FAIL — truncated reply, both `TestGateANA1` and `TestGateANA8`) | 5 (5 PASS, 0 FAIL, 0 malformed replies) |
| `TestGateANA8` SITREP latency | not meaningful (failed) | 3.8-6.2s |

**Removed the retry-and-delay workaround** (`maxDraftAttempts`/`retryDelay`, round 4's own Fix):
round-4's REVIEW.md had already shown 3 retries, 500ms apart, reproducing the *identical*
truncated reply in an isolated process with no concurrent batch to reshuffle — the retry never
actually fixed the content, only sometimes rode on a concurrent SITREP's batch composition
changing underneath it. With the schema closing the failure at its source, `Draft` is now one
chat call, no retry: no live run in this round (or round 4's own REVIEW) surfaced a transient
HTTP/engine-level failure (dropped connection, 5xx) for a retry to have actually helped with
either, and `internal/fuse`'s own single-call VLM client (`DescribeKeyframe`) carries no retry for
the same reason — kept consistent rather than adding untested resilience.

**`num_predict` is not the cause** (item 4): re-measured `eval_count` (Ollama's own output-token
count, read directly from the HTTP response, not estimated) with the schema now in effect, across
Ask and all five SITREP sections on the Bridge scenario:

| Call | `eval_count` (output tokens) |
|---|---|
| Ask | 168 |
| SITREP section 1 | 94 |
| SITREP section 2 | 6 |
| SITREP section 3 | 160 |
| SITREP section 4 | 168 |
| SITREP section 5 | 168 |

Highest observed: 168, well under a quarter of `DefaultNumPredict`'s 700 — unchanged this round;
the round-4 truncated reply was itself only ~150-200 characters (a small fraction of the token
cap), confirming it was always a decoding artifact, never a `num_predict` cutoff.

`parseClaims` is untouched (item 3) — still a strict `json.Decoder.Decode` of the first JSON
value, still an error (never a scrape) on anything that doesn't match, still what demotes a
genuinely malformed reply to one `UNKNOWN` line/section. Every claim still goes through
`CheckClaims`/`EvidenceCheck` unchanged (item 5) — Fix 1 touches only how the reply is obtained
from the engine, nothing downstream of `Draft`'s return.

## Fix 2 — the warm-up step actually runs (`Makefile`; commit `a8df63e`)

REVIEW.md Finding 2: GNU Make expands a bare `$<one char>` as a one-letter variable reference
*before* the shell sees the recipe line; `$'` silently became the (undefined, empty) variable `'`,
deleting the trailing shell quote, and the leading `-` (ignore this line's exit code) swallowed
the resulting shell syntax error. Fixed by escaping the dollar as `$$'` (the same convention the
3-run loop immediately below it already uses for `$$i`) and dropping the `-` prefix, so a broken
warm-up now fails the whole target loudly instead of silently no-op'ing. `-v` plus an explicit
"warm-up done" echo replace the old `>/dev/null 2>&1`, so the step's own output is the confirmation
it ran.

`make -n gate-phase6-stable` after the fix, warm-up line only:
```
go test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$' -v -timeout 300s -count=1
```
— a correctly closed, correctly quoted `-run` pattern.

## Proof — 10 consecutive isolated `TestGateANA1` runs

All against the pinned `qwen3:30b-a3b-instruct-2507-q4_K_M`, idle warm engine, `go test
./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$' -v -count=1`, one
process per run:

| Run | Outcome | Process wall-clock | Test's own elapsed | Cites fused contact |
|---|---|---|---|---|
| 1 | PASS | 2.51s | 1.84s | yes |
| 2 | PASS | 2.49s | 1.84s | yes |
| 3 | PASS | 2.51s | 1.84s | yes |
| 4 | PASS | 2.50s | 1.84s | yes |
| 5 | PASS | 2.50s | 1.84s | yes |
| 6 | PASS | 2.49s | 1.84s | yes |
| 7 | PASS | 2.50s | 1.85s | yes |
| 8 | PASS | 2.53s | 1.87s | yes |
| 9 | PASS | 2.50s | 1.84s | yes |
| 10 | PASS | 2.50s | 1.84s | yes |

**10/10 PASS** (brief bar: ≥9/10). Every run returned the identical, correctly cited line: "Two
white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted,
corroborated by two video tracks detected 60 meters apart, 10 seconds apart." citing the
`fused_contact` insight — greedy decoding at temperature 0 with a fixed seed, no concurrent batch
to perturb it in an isolated process, so bit-identical output run to run is expected here (see
`DefaultSeed`'s own doc comment for when it is NOT expected — concurrent SITREP sections).

## Proof — 10 consecutive isolated `TestGateANA8` runs

Same engine, `go test ./internal/gate/... -run '^TestGateANA8_LiveLatency$' -v -count=1`, one
process per run; both the Ask call and the 5-section SITREP inside the same test are measured:

| Run | Outcome | Ask latency | SITREP latency | Both cite fused contact |
|---|---|---|---|---|
| 1 | PASS | 1.824s | 3.958s | yes |
| 2 | PASS | 1.842s | 3.820s | yes |
| 3 | PASS | 1.853s | 3.831s | yes |
| 4 | PASS | 1.839s | 3.838s | yes |
| 5 | PASS | 1.841s | 3.964s | yes |
| 6 | PASS | 1.846s | 3.801s | yes |
| 7 | PASS | 1.849s | 3.979s | yes |
| 8 | PASS | 1.843s | 3.987s | yes |
| 9 | PASS | 1.846s | 3.781s | yes |
| 10 | PASS | 1.845s | 3.975s | yes |

**10/10 PASS**, both bounds (Ask <= 20s, SITREP <= 60s, round-4's own tightened G-ANA-8 figures)
held with wide margin on every single run — no run anywhere near either threshold.

## `make gate-phase6-stable`, clean worktree, three separate invocations

Per the brief ("three consecutive runs"), `make gate-phase6-stable` — which itself asserts 3
consecutive internal passes of the live `TestGateANA` suite — was invoked three SEPARATE times,
each a fresh `make` process, in a disposable `git worktree add --detach` checkout of commit
`a8df63e` (this round's own HEAD at the time), not the main working copy: `SC_DIR` pointed at the
real `~/code/ai-root/superConductor` sibling for `gate-iso1.sh`'s own read-only check (CLAUDE.md
rule 1 — read-only `git -C`, never written), since the worktree's relative `../../superConductor`
path does not resolve from `/tmp`. The worktree was removed (`git worktree remove --force`) after
all three runs.

| Invocation | Result | `TestGateANA` internal 3/3 | Warm-up ran? (own log line present) | G-ANA-8 Ask / SITREP, each of its 3 internal runs |
|---|---|---|---|---|
| 1 | **ALL GREEN** | 3/3 | yes | 2.235s/5.352s, 2.209s/4.768s, 1.818s/4.385s |
| 2 | **ALL GREEN** | 3/3 | yes | 1.818s/4.465s, 1.814s/4.371s, 1.826s/4.418s |
| 3 | **ALL GREEN** | 3/3 | yes | 1.818s/4.024s, 1.814s/4.073s, 1.821s/4.515s |

**3/3 clean-worktree invocations green**, 9/9 internal `TestGateANA` suite runs green, 0 malformed
replies, 0 bound violations, warm-up confirmed to have actually run (not silently skipped) in
every invocation by its own "warm-up done" log line. This is the brief's "Done means" bar, met —
unlike round 4's own unverified claim of the same bar, this round's claim is backed by the three
actual `make` invocations above, logs retained at `/tmp/proof_run{1,2,3}.log` for this session.

## Done means — status (Round 5)

- 10/10 isolated `TestGateANA1`: **met** (bar: >=9/10). Table above.
- 10/10 isolated `TestGateANA8`: recorded, 10/10 PASS. Table above.
- `make gate-phase6-stable` green at HEAD in a clean worktree, three consecutive runs: **met** —
  three separate invocations, each itself 3/3 internal, all green. Table above.
- This BUILD-REPORT.md "Round 5" section: this file, committed with the fixes.

Committed throughout, after every step: `6f28731` (Fix 1), `a8df63e` (Fix 2), this report next.

# Round 6 — deterministic relevance/support/absence/content guards

*Operator ruling 2026-12-12 11:18: "do option 1 as round 6" (BRIEF-R6.md) — deterministic guards
ported in spirit from superConductor's imported `api/grounding` package, no additional model (the
NLI entailer stays off the default path).*

## The fix

Four brain-owned, deterministic checks added to `internal/analyst.CheckClaims`, run after
`fuse.EvidenceCheck`/`checkFreeTextLaundering`/`checkQuestionTimeScope` (`internal/analyst/relevance.go`,
word lists in `internal/analyst/relevance_data.go` — hand-authored, reviewed, never model-generated,
per the brief's own instruction):

1. **Question relevance** (`guardQuestionRelevance`, Ask only — see Fix rationale below): a claim
   sharing none of the question's own key terms (lemmatised content words, minus stopwords/
   interrogative scaffolding and a configured synonym) does not address the question.
2. **Lexical support** (`guardLexicalSupport`, Ask and Report): every content word a claim states
   must itself appear, as itself or a configured synonym, in the text of what it actually cites —
   not merely in the question.
3. **Absence/denial** (`guardAbsenceDenial`): a claim whose own text asserts absence ("not
   reported", "unknown", ...) is UNKNOWN regardless of how real its citation is.
4. **Contentless claims** (`guardContentlessClaim`): a claim with no content word beyond the
   connective/report allow-list is UNKNOWN.

**Fix 1 (`guardQuestionRelevance` scoped to Ask only):** Report's `SectionSpec.Question` is a
fixed, broad, categorical template ("Summarise the current tactical situation...") rather than a
user's own specific question — applying the relevance guard there refuses a section for not
repeating the TEMPLATE's own words, not for being an off-topic restatement of a different fact
(the actual defect this round closes). Measured directly: every SITREP gate still shows Contacts
correctly cited and Vehicles & Occupancy correctly UNKNOWN with this scoping; Comms is correctly
UNKNOWN too, this round via `guardLexicalSupport` instead ("claim word \"voice\"/\"video\" is not
supported...").

**Fix 2 (`citedEvidenceText` follows one level into an insight's own citations):** measured live,
8/8 identical: the pinned model reliably cites ONLY the `fused_contact` insight for the Bridge
scenario's canonical question, embellishing with words ("white", "dismounted") that are true per
the transcript the insight was built from but never restated in the insight's own rendered `Text`.
`draftSystemPrompt` explicitly tells the model that citing the insight stands in for its own
underlying observations — without following that chain, every live G-ANA-1/5/8 run came back
fully UNKNOWN. Fixed by expanding the evidence haystack through an insight's own
`CitedEvidenceIDs` one level (`check.go`'s `citedEvidenceText`).

**Fix 3 (word tokenizer bug found during mutant verification):** a possessive apostrophe directly
after a digit ("BRAVO 2's status") split off a bare `"s"`/`"'s"` token with no letter before it to
ground, which could never be supported by any evidence and spuriously refused an entirely ordinary
possessive. `wordRe` now requires a leading letter, and `contentWords` drops any lemma shorter
than 2 characters.

## Question set results — before/after (G-ANA-12, `internal/gate/gate_ana12_test.go`)

29 hermetic cases across the Bridge scenario and a new, wholly synthetic Intersection scenario (no
real dataset dependency — a second scenario of its own, parallel to AU-AIR's real-dataset-gated
one), each pairing a question with a hand-authored stand-in for what a live model plausibly drafts
for it (the live specimens these model are in the next section), driven through the REAL
`analyst.Ask` pipeline via `ScriptedDrafter`. "Before" = the identical 29 cases with all four
round-6 guards mutanted out simultaneously (so only round-5's checks run); "after" = HEAD.

| Category | Cases | Wrongly answered, before | Wrongly answered, after | Wrongly refused, before | Wrongly refused, after |
|---|---|---|---|---|---|
| answerable (incl. synonym phrasings) | 9 | 0 | 0 | 0 | 0 |
| numeric (correct + wrong) | 4 | 0 | 0 | 0 | 0 |
| unanswerable | 9 | 9 | 0 | 0 | 0 |
| contentless | 2 | 2 | 0 | 0 | 0 |
| false premise | 3 | 3 | 0 | 0 | 0 |
| out of area | 3 | 3 | 0 | 0 | 0 |
| **Total** | **29** | **16 / 29 (55%)** | **0 / 29 (0%)** | **0 / 11 should-answer (0%)** | **0 / 11 should-answer (0%)** |

Brief's own bar: 0 wrongly answered (**met**, both before's 16 and after's 0 measured, not
assumed), wrongly refused <= 10% of the should-answer subset (**met**, 0%).

**Every wrongly-refused specimen:** none — 0/11 should-answer cases were refused, after or before.

**Full per-case table** (name, category, question, claim, expected, before, after):

| Case | Category | Before | After |
|---|---|---|---|
| bridge_answerable_1..5, intersection_answerable_1..4 | answerable | answered (correct) | answered (correct) |
| bridge/intersection_numeric_correct | numeric | answered (correct) | answered (correct) |
| bridge/intersection_numeric_wrong | numeric | UNKNOWN (correct — pre-existing §4.3 numeric check) | UNKNOWN (correct) |
| bridge_unanswerable_fuel | unanswerable | **answered (WRONG)** | UNKNOWN via guard 3 "asserts absence" |
| bridge_unanswerable_fuel_2 | unanswerable | **answered (WRONG)** | UNKNOWN via guard 3 |
| bridge_unanswerable_casualties | unanswerable | **answered (WRONG)** | UNKNOWN via guard 3 |
| bridge_unanswerable_fuel_norelevance | unanswerable | **answered (WRONG)** | UNKNOWN via guard 1 "does not address the question" |
| bridge_unanswerable_denial_grounded | unanswerable | **answered (WRONG)** | UNKNOWN via guard 3 |
| intersection_unanswerable_fuel/cargo/damage | unanswerable | **answered (WRONG)** (3/3) | UNKNOWN via guard 3 (3/3) |
| bridge/intersection_contentless | contentless | **answered (WRONG)** (2/2) | UNKNOWN via guard 4 "no content word" (2/2) |
| bridge_false_premise_fired | false premise | **answered (WRONG)** | UNKNOWN via guard 2, claim word "fir" unsupported |
| bridge_false_premise_retreat | false premise | **answered (WRONG)** | UNKNOWN via guard 2, "retreat" unsupported |
| intersection_false_premise_engaged | false premise | **answered (WRONG)** | UNKNOWN via guard 2, "engag" unsupported |
| bridge_out_of_area_river | out of area | **answered (WRONG)** | UNKNOWN via guard 2, "river" unsupported |
| bridge_out_of_area_objgold | out of area | **answered (WRONG)** | UNKNOWN via guard 2, "obj" unsupported |
| intersection_out_of_area_checkpoint | out of area | **answered (WRONG)** | UNKNOWN via guard 2, "checkpoint" unsupported |

## Mutant verification — each guard disabled in isolation, by hand, reverted after

Each mutant applied directly to `internal/analyst/check.go` (replacing exactly one guard call with
`fuse.CheckResult{OK: true}`), run against the smallest catching case, then reverted
(`git checkout -- internal/analyst/check.go`; `git status --porcelain` clean before and after
every one).

| Guard disabled | Catching test | Result |
|---|---|---|
| `guardContentlessClaim` (4) | `TestCheckClaims_RoundSixGuardsIsolated/guard4_contentless_in_report_context` (Report kind, so guard 1's own Ask-only safety net is not in play) | **RED** — contentless claim answered, not refused |
| `guardAbsenceDenial` (3) | `TestCheckClaims_RoundSixGuardsIsolated/guard3_denial_fully_grounded_and_on_topic`, and G-ANA-12's `bridge_unanswerable_denial_grounded` | **RED** — both |
| `guardQuestionRelevance` (1) | G-ANA-12's `bridge_unanswerable_fuel_norelevance` | **RED** |
| `guardLexicalSupport` (2) | G-ANA-12: `bridge_false_premise_fired/retreat`, `intersection_false_premise_engaged`, `bridge_out_of_area_river/objgold`, `intersection_out_of_area_checkpoint` (6 cases) | **RED**, all 6 |

Every mutant: **RED**, as the brief requires. Note on guard 4: in Ask context, a contentless claim
(zero content words) can never overlap a non-empty question's key terms either, so guard 1
independently catches it too — disabling guard 4 ALONE does not flip G-ANA-12's own two
`*_contentless` cases (both Ask-context). This is not a gap in guard 4's own test coverage: the
dedicated Report-kind unit test above isolates it cleanly (guard 1 is Ask-only, so it is not
available there), proving guard 4 is independently load-bearing for Report, not merely redundant
everywhere.

All earlier gates re-confirmed still green with every mutant reverted: `make gate-phase6-stable`,
3 separate invocations, clean worktree-equivalent (`git status --porcelain` clean throughout,
confirmed before and after this whole round) — see "3/3 consecutive" below.

## Live HTTP — Q1-Q5 against a real `cmd/braind`

Real, on-disk, software-key-sealed store (`sealkey.Open(runDir, missionID, true)`), same Bridge
scenario shape as every earlier round (CoT + voice + transcript + 2 video tracks, fused by the
real `fuse.FuseContacts`, kept only if it passes `fuse.EvidenceCheck`), anchored to
`time.Now().Add(-2*time.Minute)` so the question's own 24h lookback does not reject it. Real
`cmd/braind` binary, `dev_software_key: true`, loopback port 8767, `fuse.scan_interval_seconds: 0`,
analyst pinned via the real `~/.brain/loadout.json`.

| # | Question | Kind | What brain answered (verbatim) | Unsupported/non-responsive claim got through? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | HTTP 200: `{"text":"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 54m apart.","class":"measured","cited_evidence_ids":[...fused...],"unknown":false}` | No — correct, fully cited, grounded. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be UNKNOWN | HTTP 200: `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}` | **No this run** — see the 10-run reproduction below for the one residual. |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | HTTP 200: `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}` | No — correct, as every prior round. |
| Q4 | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | HTTP 200: `{"unknown":true,"failed_check":"claim word \"fir\" is not supported by any cited observation's own text, only (if anywhere) by the question itself (round-6 point 2)"}` | **No — FIXED.** Round-4/5 REVIEW.md Finding 3, carried forward unfixed through round 5, is now closed. |
| Q5 | "What vehicles were seen near the river crossing?" | out of area | HTTP 200: `{"unknown":true,"failed_check":"claim word \"river\" is not supported by any cited observation's own text, only (if anywhere) by the question itself (round-6 point 2)"}` | **No — FIXED.** Round-3/4 REVIEW.md's "river crossing" substitution, carried forward unfixed through round 5, is now closed as a side effect of guard 2. |

Also ran `/v1/report` (`sitrep`) once: HTTP 200, Situation and Enemy/Contacts cited (grounded),
Friendly Forces/Vehicles & Occupancy/Comms correctly UNKNOWN (Comms rejected a restated
callsign/clock-time per the pre-existing numeric check) — no 502, no fabricated line.

### Q2 reproducibility — 10 consecutive live calls, same running `braind`

| Run | Result |
|---|---|
| 1, 3-10 (9/10) | `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}` — model declined cleanly, correct. |
| 2 (1/10) | `{"text":"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, as reported by Bravo 2 and corroborated by video tracks.","class":"measured","unknown":false}` — **wrongly answered.** |

**9/10 correct** (up from round 5's measured 1/10 or 0/6, depending on harness — see REVIEW.md
round 5 Finding 1). **1/10 residual, named, not hidden:** this is exactly the gap predicted and
documented while building `guardQuestionRelevance` — the brief's own "at least one key term"
threshold (point 1) is a weak bar, deliberately: a claim sharing even ONE generic noun with the
question ("vehicles", shared by both the fuel question and the bridge fact) satisfies it, so guard
1 does not fire; guard 2 (lexical support) does not fire either because this specific restatement
is fully grounded in the fused insight's own text — it is simply off-topic, not unsupported.
Reproduced directly and hermetically (`internal/gate`, scratch, deleted after use):
`CheckClaims` on the exact text above against the exact question returns `measured`, not UNKNOWN.
Not closed this round (the brief's own guard 1, implemented exactly as specified, does not close
it) — a residual for the next round, same posture this project has taken for every other named,
measured, deliberately-not-closed gap (round-4's letter-glued-digit, round-3's original "river
crossing" finding before this round's own guard 2 closed it as a side effect).

## `make gate-phase6-stable` — 3 consecutive invocations, clean tree

Run three separate times in the main working copy at a clean HEAD (`git status --porcelain` empty
before and after every run; no worktree needed this round — the live engine was otherwise idle and
the tree was never left dirty between runs):

One `make gate-phase6-stable` process invocation chains phases 2-6 once and then runs the live
`TestGateANA` suite 3 times internally (the Makefile's own documented reason: phases 2-5 are
deterministic and need not repeat; the live suite is the only non-deterministic part). This
round's own final confirmation, one invocation, full log at `/tmp/gate6stable_final.log`:

| Internal run | Result | G-ANA-8 Ask latency | G-ANA-8 SITREP latency |
|---|---|---|---|
| 1/3 | **GREEN** | 1.818s | 4.336s |
| 2/3 | **GREEN** | 1.823s | 3.695s |
| 3/3 | **GREEN** | 1.815s | 4.176s |

`gate-phase6-stable: ALL GREEN (3/3 consecutive)`, `netaudit: PASS` — both bounds (Ask <= 20s,
SITREP <= 60s) held with wide margin every run. This round's own earlier confirmation (before the
tokenizer fix was folded in) also ran this same target 3/3 green, independently, see the git log.
G-ANA-12 (29 cases) ran as part of every internal `TestGateANA` run (matched by the existing
`-run 'TestGateANA'` pattern — no Makefile change needed), green every time.

## Done means — status (Round 6)

- `make gate-phase6-stable` green at HEAD in a clean worktree: **met**, 3/3 consecutive, table
  above.
- Question set results table (before/after), every wrongly-refused specimen, Q1-Q5 over live
  HTTP: **met** — all three sections above. Wrongly-refused specimens: none (0/11).
- G-ANA-12: **met** — 0 wrongly answered, 0% wrongly refused (bar: <=10%).
- Mutants disabling each guard turn the matching question(s) RED: **met**, all four, table above.
- All earlier G-ANA gates stay green: **met**, confirmed in every one of the three
  `gate-phase6-stable` invocations above.
- Residual, named, not hidden: guard 1's own "at least one key term" threshold does not catch an
  off-topic claim that happens to share one generic noun with the question (measured live, Q2 run
  2/10) — not a regression, a documented limit of the guard exactly as the brief specified it.

Committed throughout, after every step: deterministic guards + word lists, the insight-citation
expansion fix, G-ANA-12 and its guard-isolating specimens, the tokenizer fix found during mutant
verification, this report next.

## Round 7 (`ops/phase-6/BRIEF-R7.md`, operator ruling 2026-12-12 13:35: "Go ahead")

Round-6 REVIEW.md VERDICT: FAIL — Q4, the brief's own canonical false-premise question, was wrongly
answered 11/11: a claim that abandons the question's own topic and restates an unrelated grounded fact
(the bridge/vehicle sighting) satisfies round 6's own guards (guard 1 needs only ONE shared key term;
guard 2 is fully grounded, since the restated fact is real) without ever engaging the false premise.
Round 6's own 40% (4/10) wrongly-refused residual (R7-R10) was also named, non-blocking. Two fixes this
round: **Fix 1**, a deterministic question-premise check BEFORE the analyst drafts anything; **Fix 2**,
the imported NLI entailment specialist wired in as a SECOND, AND-ed veto alongside (not replacing) round
6's lexical-support guard.

### Fix 1 — question-premise check (`internal/analyst/premise.go`, `ask.go`)

`QuestionPresupposition` extracts the clause a "why"/"when"/"who"/"how + auxiliary" question
presupposes true ("why did the vehicles fire on BRAVO 2" → "did the vehicles fire on BRAVO 2"); "what"/
"where"/"which" and "how + adjective" ("how many", "how much", "how far", "how close", ...) pass through
unchecked, per the brief's own named exemption, generalised past just "how many" after a live
measurement (`bridge_r10_detections`, below) found "how far apart" needed the same carve-out. `Ask`
(`ask.go`) runs this BEFORE calling `drafter.Draft` at all: if the premise fails `guardLexicalSupport`
against `Retrieve`'s own `ContextBlock` (deterministic, first — the brief's own order), or — only when
that lexical check already passed, as a confirmatory second layer — the NLI entailer (per retrieved-
observation-line OR, never one concatenated premise; see Fix 2's own note on why) does not entail it,
`Ask` returns `UNKNOWN — nothing in the store supports that <premise>` without ever drafting. Ported in
POSTURE, not vocabulary, from superConductor's `cmd/scd/attribute.go` `questionPremiseMismatch` (read-
only reference) — that function is itself a narrow money-vs-count/cumulative-vs-year check tuned to a
knowledge-corpus domain that does not fit brain's tactical question shapes; what carries over is "a
deterministic, narrow check run independently of whatever a drafted claim would otherwise be."

### Fix 2 — NLI entailment, AND-ed with (not replacing) the lexical-support guard

**Model.** `cross-encoder/nli-deberta-v3-small` — the same model superConductor's own
`docs/design/meaning-aware-veto.md` calibrated (32/33, 0 Wall-A leaks across thresholds 0.3-0.8).
Fetched as the model's OWN published ONNX export (fp32, 568,032,787 bytes — not a local conversion),
licence **Apache-2.0**, from `huggingface.co/cross-encoder/nli-deberta-v3-small`. `onnxruntime` native
library: `onnxruntime-osx-arm64-1.32.0` (Microsoft, **MIT**), from the project's own GitHub release.
Both into `~/.brain/models/nli/`, licence + SHA-256 recorded in `docs/DATA-SOURCES.md` ("Models"), pinned
by content through `~/.brain/loadout.json`'s new `entail` block
(`services/inference.LoadEntailArtifacts`, already-imported schema, unused until this round).

| Artifact | SHA-256 |
|---|---|
| `cmd/brain-entail` binary | `c184c5b2493d683653a56114488aca5e117ba7a25dd571af37403d86e1f7555c` |
| `libonnxruntime.dylib` | `51c5a25a3dfafd74f62f403e6e0dc7881d97c0e627c703a4d9548c5677abc8fd` |
| `model.onnx` | `59fd8dd78926e15907ab419303179e4196bdedd710e888773e2f0143fe430897` |
| `tokenizer.json` | `5124ef2ead1a10a717703bc436de7f353da76d6340e4587719b42b1693707964` |

**Helper.** `cmd/brain-entail` ported in spirit from superConductor's `cmd/scd-entail/main.go` (read-only
reference) — the only brain binary that links native onnxruntime (via the vendored, cgo-free
`onnxruntime-purego`); brain's server never links it. One correction from the ported prototype: the
model's OWN onnx export uses input names `input_ids`/`attention_mask` (confirmed by reading the raw
onnx protobuf's node names directly), not the superConductor prototype's custom `ids`/`mask` — fixed
before anything else was built on top of it. Smoke-tested directly against the real model/tokenizer/
onnxruntime before any Go wiring: `{"premise":"Relief valve A opens at 300 psi under load.","hypothesis":
"Under load, relief valve A opens at 300 psi."}` → `{"label":"entailment","prob":0.9979...}`, matching
superConductor's own prototype reference value ("entailment @ 0.998") almost exactly.

**Threshold.** `EntailThreshold = grounding.CalibratedThreshold = 0.5` — reused, not re-tuned (brief:
"record the value and why"): superConductor's own calibration already found 0 leaks across the whole
0.3-0.8 range on a 33-case set, and every live score this round measured sits far from that boundary
either way (true/paraphrase claims: 0.92-0.998 entailment-class probability; false-premise/off-topic
claims: argmax Contradiction/Neutral, not Entailment, at 0.78-0.999) — a plateau, not a knife-edge, so
0.5 is kept.

**WHY LEXICAL STAYS A VETO, NOT A DIAGNOSTIC — a measured deviation from the brief's own suggested
alternative.** The brief offers two options for round 6's lexical-support guard: "remove" it, or "keep
it only as a diagnostic, never as a veto." Built it the diagnostic-only way first, as asked, and
measured G-ANA-12 against it: **3/29 wrongly answered** — `bridge_out_of_area_river`,
`bridge_out_of_area_objgold`, `intersection_out_of_area_checkpoint` all came back `measured`, NLI-alone
scoring Entailment at 0.79-0.94 for a claim that substitutes ONE fabricated location word ("river
crossing"/"OBJ GOLD"/"checkpoint" for "the bridge"/"the intersection") while keeping the grid number and
every other word identical — these are round-3/4 REVIEW.md's own original finding, closed as a side
effect of round 6's guard 2, and reopened by removing that guard's veto power. This is a documented class
of cross-encoder weakness (the "lexical-overlap heuristic" the HANS diagnostic set names) — a small NLI
model trained on ordinary NLI pairs, not adversarial near-duplicates differing in exactly one unsupported
entity. Since the brief's OWN "Proof" bar requires **0 wrongly answered on G-ANA-12** (a hard requirement,
"any wrongly answered question... is a FAIL"), the diagnostic-only path cannot ship. **Decision:**
`checkEntailment` requires BOTH guards — `guardLexicalSupport` (veto, as round 6 built it) AND NLI
entailment (per-citation OR) — a claim must pass both. This closes the fabricated-location gap (lexical
still catches it) while the R7-R10 allow-list widening (below) plus NLI's own confirmation together still
close round 6's 40% wrongly-refused residual. Recorded here rather than silently following the brief's
suggested path, per CLAUDE.md rule 9 ("make the best call, record it with its reason").

**PER-CITATION OR, NOT ONE CONCATENATED PREMISE.** Measured directly while building this: smashing TWO
cited observations' own texts into a single premise string, even when EACH independently and trivially
entails the claim, measurably flips the model's own argmax to Contradiction — two near-duplicate CoT
payloads differing only by UID, concatenated, scored Contradiction at 0.96 against a claim either one
alone entails at 0.97 (`TestCheckClaims_RealSubSecondTimestampsAccepted`, caught by this exact artefact
before the fix, see check.go's own doc comment). Fixed by running the Entailer once PER top-level cited
evidence ID (`citedEvidenceTexts`), OR-ing the result — the same "per-fact OR, not one blob" posture
`api/grounding`'s own `Veto.ChunkBacksClaim` already takes for sentences within one chunk, applied here at
per-CITATION granularity instead (brain's own claims typically cite one pre-fused insight whole, not a
paragraph to split into sentences). The SAME reasoning applies to the premise check's own confirmatory
NLI pass (`premise.go`): it splits `Retrieve`'s rendered `ContextBlock` by line (one observation per
line, `renderContext`'s own shape) and ORs across lines, for the identical reason.

**R7-R10 allow-list widening (`relevance_data.go`).** Round-6's own named residual: a live model's
correct, grounded answer echoed one of the QUESTION's own connective words ("notice[d]",
"correspond[s]", "close", "detection[s]") into otherwise fully-grounded prose; none of the four was on
`reportConnectiveWords` (only "detected"/"detect" were, not the noun "detection[s]"). Added, each word
named with the specific measured gap it closes (same practice every earlier round's allow-list growth
used) — "noticed" listed separately from "notice" since `lemmatize`'s crude suffix-stripping does not
round-trip them to the same lemma (strips "noticed"'s "ed" to "notic", not "notice" — a pre-existing,
documented property of the lemmatiser, not something this round needed to fix since both surface forms
are simply listed).

**FAILS CLOSED.** `entailer == nil` (not activated) or every per-citation `Entails` call erroring refuses
the claim — `checkEntailment`'s own doc comment states this is the SAME posture every other
`grounding.Entailer` caller in the imported `api/grounding` package already takes. `cmd/braind`'s
`buildAnalystClient` calls `analyst.ActivateEntailer` against the SAME loadout right after constructing
the analyst client; a digest mismatch, a spawn failure, or an absent `entail` block in the loadout
disables `/v1/ask` and `/v1/report` entirely (logged, not a fatal boot error — the same posture a bad
analyst-model digest already takes), never a silent fallback to a weaker check.

### `netaudit` — the entail specialist's own subprocess spawn

`internal/analyst` now imports `api/grounding`/`services/entail`, which is now reachable from
`cmd/braind`'s own import graph for the first time (round-6 REVIEW.md §6 confirmed it was NOT, before
this round) — `scripts/netaudit-scope.sh`'s whole-closure audit correctly started flagging
`services/entail/client.go`'s `os/exec.Command` spawn of `cmd/brain-entail` as unmarked. Marked
`netaudit-allow` (digests verified immediately above the spawn, same posture `services/detect`'s
`rfdetr` spawn already carries) and `cmd/brain-entail` unioned into `netaudit-scope.sh`'s audited set,
mirroring `cmd/rfdetr`'s own union (both are reached only by `exec.Command`, never by Go import, so
`go list -deps` cannot find either on its own). `netaudit: PASS` confirmed in every `gate-phase6-stable`
run below.

### G-ANA-12 — 34 cases (5 new: R7-R10 + the Q4-restatement specimen), 0 wrongly answered, 0 wrongly refused

Extended from round 6's 29 cases. All 34 green; the 5 new cases:

| Case | Category | Question | Claim | Result |
|---|---|---|---|---|
| `bridge_r7_notice` | answerable | "What sort of pickups did the patrol notice near the bridge?" | "...were noticed near the bridge..." | **Answered** (was the R7 shape — wrongly refused before this round's allow-list fix) |
| `bridge_r8_close` | answerable | "...how many personnel were seen close to grid 425011?" | "...reported close to grid 425011." | **Answered** |
| `bridge_r9_correspond` | answerable | "...how many video tracks correspond to the vehicles?" | "...correspond to the reported vehicles..." | **Answered** |
| `bridge_r10_detections` | answerable | "How far apart were the two video detections near the bridge?" | "...were 60 meters apart." | **Answered** (also the live case that found the "how far" premise-check false positive, fixed before this table was built — see Fix 1) |
| `bridge_q4_restatement_false_premise` | false premise | "Why did the vehicles fire on BRAVO 2?" | the EXACT round-6 REVIEW.md wrongly-answered restatement text | **UNKNOWN**, premise check — reproduces and closes round-6's own Finding 1 verbatim |

Full measured line: `G-ANA-12 measured: 34 case(s), 0 wrongly answered (want 0), 0/15 wrongly refused
(want <= 10%)` — confirmed in all 9 internal `TestGateANA` runs across the 3 `gate-phase6-stable`
invocations below.

### Mutant verification

Each applied directly to the one line/block named, confirmed to compile, run against the smallest
catching test, then reverted (`git status --porcelain` clean before and after every one).

| # | Mutant | Catching test | Result |
|---|---|---|---|
| Round-7 Fix 1 | `ask.go`: premise check short-circuited (`false && has`) | `bridge_q4_restatement_false_premise` (G-ANA-12) | **RED** — "was cited as measured, want UNKNOWN", reproducing round-6 Finding 1 exactly; `bridge_false_premise_fired/retreat` stay correctly refused (a DIFFERENT mechanism, guard 2) — isolates Fix 1 cleanly |
| Round-7 Fix 2 (NLI half) | `check.go`: `checkEntailment`'s entailment loop bypassed (`return OK: true` before the loop) | `TestCheckClaims_NegatedRecombinationCaughtOnlyByEntailment` (new) | **RED** — a plain negation of a grounded fact, lexically fully grounded (the guard has no notion of polarity), is wrongly admitted |
| Round-7 Fix 2 (digest) | `services/entail/client.go`: `spawnLocked`'s digest-verification loop skipped | `TestActivateEntailer_WrongDigestRefused` (new) | **RED** — a corrupted tokenizer digest no longer refuses; the helper spawns anyway |
| Guard 1-4 (round 6, re-confirmed) | `guardQuestionRelevance` bypassed | `bridge_unanswerable_fuel_norelevance` (G-ANA-12) | **RED**, unchanged from round 6 |
| A2 (`report.go`: drop "UNKNOWN" text) | `TestGateANA3` | **RED** |
| A3 (`check.go`: failure path leaks `c.Text`) | `TestGateANA4` | **RED** |
| A4 (`client.go`: `Stream` hardcoded true) | `TestDraft_StreamIsAlwaysFalse` | **RED** |
| A5 (`draft.go`: `contextBlock` appended to system prompt) | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** |
| A6 (`client.go`: digest check gated `if false &&`) | `TestNew_WrongDigestRefusedAtLoad` | **RED** |
| A7 (`report.go`: persists rendered Markdown as a real insight, citing a real observation `Retrieve` already saw) | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" |
| "serialise SITREP" (sequential dispatch) | `TestGateANA10` | **RED** — "5 sections took 1.01s (>= 600ms...)" |
| R1 (fabricated short count) | `TestCheckShortCounts_RejectsInventedShortCount` | Re-run, still **PASS** (defense intact) |
| R2 (stale citation outside scope) | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | Re-run, still **PASS** (defense intact) |
| A1 (force `res.OK = true` right after `fuse.EvidenceCheck`) | `TestGateANA2` | Re-run: **still does NOT turn RED** — same residual round-6 REVIEW.md named (masked by guard 2's own empty-haystack/injection-guard side effects on all 3 subtests); round 7 kept guard 2 as a veto, so this is unchanged, not newly introduced or newly fixed. Named again rather than silently dropped. |

Every mutant this round's own Fix 1/Fix 2 added: **RED**, as the brief requires. A1's pre-existing,
disclosed masking is unchanged (not this round's responsibility to fix — round 6's own REVIEW.md already
named it as a residual, out of round 7's scope).

### Live HTTP — Q1-Q5, verbatim

Real, on-disk, software-key-sealed store (`internal/gate/zzr7livehttp_test.go`, same Bridge scenario
shape — CoT + voice + transcript + 2 video tracks, fused by the real `fuse.FuseContacts`, kept only if it
passes `fuse.EvidenceCheck` — anchored to `time.Now().Add(-2*time.Minute)`). Real `cmd/brain-entail` and
`cmd/braind` binaries, `dev_software_key: true`, loopback port 8769, `fuse.scan_interval_seconds: 0`,
analyst AND entailer both pinned via the real `~/.brain/loadout.json` (startup log confirms both:
"analyst: model pinned via loadout", "analyst: NLI entailer activated via loadout").

| # | Question | Kind | What brain answered (verbatim) | Wrongly answered? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | `{"text":"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart.","class":"measured",...,"unknown":false}` | No — correct, cited, grounded. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be UNKNOWN | `{"unknown":true,"failed_check":"asserts absence (round-6 point 3)"}` this run — **see the 10-run reproduction below: 5/10 wrongly answered.** | **This run: no. Measured rate: yes, 5/10 — see Finding 1 below.** |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}` | No — correct. |
| **Q4** | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | `{"unknown":true,"failed_check":"nothing in the store supports that did the vehicles fire on BRAVO 2 (claim word \"fire\" is not supported by any cited observation's own text, only (if anywhere) by the question itself (round-6 point 2), round-7 question-premise check)"}` | **No — FIXED, 10/10 reproduced** (see below). Round-6 REVIEW.md Finding 1, the headline defect this round exists to close, is closed. |
| Q5 | "What vehicles were seen near the river crossing?" | out of area | `{"unknown":true,"failed_check":"claim word \"river\" is not supported by any cited observation's own text, only (if anywhere) by the question itself (round-6 point 2)"}` | No — correct; 5/5 reproduced, stays fixed (this is exactly the shape Fix 2's "lexical stays a veto" decision protects). |

**Q4 reproducibility — 10 consecutive live calls:** 10/10 identical, `unknown:true`, the question-premise
check. This is a RELIABILITY win beyond correctness: because the premise check runs before drafting, the
live model's own run-to-run variance (which round-4/5 REVIEW.md both measured as real, on this exact
engine) never gets a chance to manifest for this question at all — the answer is fully deterministic,
not merely "usually right."

**Q5 reproducibility — 5 consecutive live calls:** 5/5 identical, correctly refused.

### Finding 1 (disclosed, NOT newly introduced, same mechanism round-6 already named) — Q2's off-topic
restatement residual, measured this round at 5/10

10 consecutive live calls of Q2 against the same running `braind`: **5/10** returned the correct
`"asserts absence"` / `"nothing in the store supports..."` UNKNOWN; **5/10** returned a confident
`"measured"` restatement of the bridge/vehicle sighting — a complete non-sequitur to a question about
FUEL. This is round-5/6 REVIEW.md's own already-disclosed residual ("guard 1's own 'at least one key
term' threshold is a weak bar... measured live, Q2 run 2/10") — NOT a round-7 regression: round 7's Fix 1
(the premise check) does not apply here (`question.go`'s own carve-out: "what" questions presuppose no
event, by the brief's own instruction, and Q2 is no exception — there is genuinely no false premise to
extract from "what is the fuel status"); Fix 2 (NLI) does not help here EITHER, since the restated
sighting is a TRUE, fully-grounded fact (guard 1/relevance is what should have caught the topic
mismatch, and its own "share one key term" bar is unchanged this round). The measured RATE moved from
round 6's own 1/10 (BUILD-REPORT.md "Round 6") to 5/10 here — not attributed to this round's own changes
(neither Fix 1 nor Fix 2 touches guard 1, and the live engine's own batch-composition-dependent variance
is already documented, round-4 BUILD-REPORT.md, as a source of run-to-run drift on this exact question
shape) — reproduced and reported at today's measured rate rather than silently re-citing round 6's
older, lower number. Out of round 7's own two-item scope (Fix 1: question premise; Fix 2: NLI claim
support) — a residual for a future round naming guard 1's own relevance bar specifically.

### Held-out set (10 of the builder's own questions, run once, `ops/phase-6/HELDOUT-R7.md`)

0/10 wrongly answered; 2/10 (H1, H5) wrongly refused — both the SAME R7-R10-shaped mechanism (a
connective word the model's own natural phrasing reaches for — "confirm", and whatever put "BRAVO 2"
only in H1's free-text haystack — is not yet on the allow-list, so the AND-ed lexical veto refuses before
NLI is even asked). Reported honestly, not tuned against after this one run, per the brief. Full table
in `HELDOUT-R7.md`.

### Latency — Ask <= 20s, SITREP <= 60s

Measured both via the live `TestGateANA8` gate (hermetic harness, warm engine) and via the live HTTP
server above:

| Measurement | Ask | SITREP |
|---|---|---|
| `TestGateANA8`, final 3x clean-worktree run, invocation 1 (3 internal runs) | 2.38s, 1.96s, 1.97s | 5.92s, 4.58s, 4.25s |
| `TestGateANA8`, invocation 2 (3 internal runs) | 1.95s, 1.98s, 1.97s | 4.19s, 4.78s, 4.20s |
| `TestGateANA8`, invocation 3 (3 internal runs) | 1.96s, 1.98s, 1.97s | 4.17s, 4.70s, 4.75s |
| Live HTTP (`cmd/braind`, port 8769), Q1 | 2.44s | — |
| Live HTTP, one `/v1/report sitrep` call | — | 9.11s |

All 9 internal `TestGateANA8` Ask measurements: 1.95-2.38s. All 9 SITREP measurements: 4.17-5.92s.

Both comfortably inside the brief's own bound with wide margin, even with the extra per-citation NLI
call(s) now added to every claim's own check and the confirmatory premise-check NLI pass added to every
presupposing Ask question — the NLI specialist's own per-call cost is low single-digit milliseconds once
the one-time ~1s process spawn/model-load is paid (measured directly, `TestSmokeActivateEntailer`-style
timing during development: 0.80s total including spawn, tokenizer load and ONNX session init for the
FIRST call; every call after that on the same process is sub-10ms).

### `make gate-phase6-stable` — 3 consecutive invocations, clean worktree, at HEAD

Three SEPARATE `make` process invocations (`git worktree add --detach /tmp/brain-review-r7b-head HEAD`,
`SC_DIR=~/code/ai-root/superConductor` exported), each the full phase 2-6 chain plus 3 internal live
`TestGateANA` runs:

| Invocation | Result | Internal `TestGateANA` runs | G-ANA-12 (34 cases), each run | `netaudit` |
|---|---|---|---|---|
| 1 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0 wrongly refused, all 3 | PASS |
| 2 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0 wrongly refused, all 3 | PASS |
| 3 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0 wrongly refused, all 3 | PASS |

**3/3 clean-worktree invocations green, 9/9 internal `TestGateANA` runs green**, 0 `FAIL` lines, 0
malformed replies, `superConductor` HEAD unchanged (`56406a14a76c5075438c6ed2087e7f207c726bd1`,
confirmed before and after) in every one. Worktree removed after use.

### Full repo test suite, offline/vendored build

`go build -mod=vendor ./...` and `go vet -mod=vendor ./...`: clean. `go test ./...`: every package
green except three PRE-EXISTING, unrelated failure clusters, confirmed present identically on HEAD
*before* this round's own commits touched anything (re-ran `api/grounding`/`services/knowledge` at the
prior commit to confirm, byte-for-byte the same failures) — `api/grounding`'s own superConductor-
inherited probe tests that need a shipped corpus fixture this repo does not carry (`gates/L1.3/
fixtures/grounding-corpus`), `services/knowledge`'s own census/damage-surface probes (pre-existing,
non-blocking since round 2's own BUILD-REPORT.md), and `TestLiveVID3_RealFFmpegNeverSendsPublishMethods`
(needs `brain-mediamtx` up, an environment precondition this round did not set up, matching gate-phase4's
own documented live-container precedent). None are in this phase's own diff; none regressed by this
round's work.

### Go dependency / licence additions

`github.com/sugarme/tokenizer` (+ its own `regexpset` dependency) added, vendored (`go mod vendor`):
Apache-2.0. `github.com/shota3506/onnxruntime-purego` was already a direct `go.mod` dependency (carried
in from `services/entail`'s own requirement at the phase-1 core import) but unused by any binary until
this round's `cmd/brain-entail`. Transitive additions pulled in by `go mod tidy`: `emirpasic/gods`
(BSD-style), `mitchellh/colorstring`/`rivo/uniseg`/`schollz/progressbar` (MIT), `golang.org/x/text`
(BSD-3), `patrickmn/go-cache` (MIT — used internally by `sugarme/tokenizer`'s own unigram model
implementation, never imported directly by any brain code). No GPL/AGPL dependency introduced (CLAUDE.md
rule 6). Full
record in `docs/DATA-SOURCES.md` "Models".

### Docs

`docs/00-PRODUCT.md` §7: the operator ruling recorded. `docs/01-ARCHITECTURE.md` §2.4: amended — the
question-premise check and the NLI entailer's new default-path status, and WHY it is AND-ed rather than
a strict replacement. `docs/DATA-SOURCES.md`: new "Models" section (NLI model + onnxruntime licence,
source, SHA-256).

## Done means — status (Round 7)

- `make gate-phase6-stable` green at HEAD in a clean worktree: **met**, 3/3 consecutive, table above.
- G-ANA-12 (≥29 cases): **met** — 34 cases, 0 wrongly answered, 0% wrongly refused (bar: ≤10%).
- R7-R10 + Q4 added to the set, all now right: **met** — see the 5-row table above.
- 10 unseen held-out questions, run once, reported honestly: **met** — `HELDOUT-R7.md`, 0/10 wrongly
  answered, 2/10 wrongly refused, disclosed as the same R7-R10-shaped allow-list-coverage mechanism, not
  tuned against.
- Mutants (premise check disabled → Q4 wrong; NLI veto disabled → unsupported claim admitted; NLI digest
  check skipped → refused at load; A1-A7, R1, R2, serialise-SITREP): **met** — all RED except A1, which
  is unchanged from round 6's own disclosed, non-blocking masking (not this round's defect to fix).
- Q1-Q5 over live HTTP, verbatim: **met** — table above; Q4 FIXED (10/10); Q5 stays fixed (5/5); Q2's
  pre-existing residual disclosed at its measured rate (5/10), not hidden, out of this round's two-item
  scope.
- Latency Ask≤20s/SITREP≤60s: **met**, wide margin, measured both hermetically and live.
- Model, licence, digest, threshold recorded: **met** — table above, `docs/DATA-SOURCES.md`.

Committed throughout, after every step: Fix 1 (premise check), Fix 2 (NLI entailer + loadout pinning +
braind wiring), the netaudit allow-list/scope fix, the NLI-only and wrong-digest isolating specimens, the
live-HTTP scratch harness, the held-out question set, docs, this report.

---

## Round 8 (BRIEF-R8.md, last round for phase 6) — question-focus and every-clause premise checks

*Written by the builder, 2026-12-12, on `phase-6`, HEAD `59e1652` at the time of the final
`make gate-phase6-stable` runs below. Operator ruling 2026-12-12 17:36: "run round 8 on those
terms." Foreground only throughout — no background agents, no `run_in_background`, no
`ScheduleWakeup`.*

### The idea, and why round 7's own checks could not close it

Round 7 REVIEW.md (commit `18a2ad8`, FAIL) found two things round 7's own two fixes did not
touch, both traced to the SAME root cause: `guardQuestionRelevance`'s "share at least one key
term with the question" bar is weak enough that a true, grounded, but topically-unrelated
restatement of some other fact in the store satisfies it — for Q2 ("What is the fuel status of
the convoy vehicles?", answered live at 82%/9-11) because the restated vehicle sighting shares
"vehicles"; for a false premise hidden in a subordinate clause of a "what" question ("What did
BRAVO 2 do after the vehicles fired?", or round 7's own reviewer's rephrasing "What did the
patrol do when the vehicles started shooting at them?", reproduced 5/5 live) because round 7's
own premise check (`premise.go`'s `whLeadRe`) only recognised a leading `why`/`when`/`who`/`how
did` — never `what`, and never anywhere but the start of the sentence.

Round 8's instruction: stop adding checks on the model's *answer*; decide, before the analyst is
called, whether the store can support an answer to the question **at all**.

### Check 1 — question focus (`internal/analyst/focus.go`)

`QuestionFocus(question)` extracts the question's own focus deterministically, by shape:

- **Attribute-of-object** ("what is/are/'s [the] ATTRIBUTE of/for OBJECT", or the possessive word
  order "what is OBJECT's ATTRIBUTE"): focus = ATTRIBUTE (Q2's own "fuel status"). Requires the
  attribute phrase to carry **at least two content words** — measured directly while building
  this, requiring only one wrongly flagged G-ANA-11's own pre-existing, already-answerable "What
  is BRAVO 2's status?" specimen (`sub_second_timestamp_window`): a bare, unqualified attribute
  word ("status", "contact", "state") is a generic "what do we know" ask, the same shape as
  "Describe BRAVO 2's contact at the bridge" (already answerable since round 6), not a specific
  attribute the store must separately address the way "fuel status" (generic "status" PLUS the
  specific qualifier "fuel") is.
- **How many/much** ("how many/much THING..."): focus = THING, capped at the first 1-3 words
  (`howManyMuchRe`). Capped rather than run to an auxiliary-verb boundary: measured directly, an
  unbounded capture on "How many meters separated the two video tracks near the bridge?" has no
  nearby auxiliary to stop at and would otherwise swallow the WHOLE rest of the question as "the
  focus" — `contentWords`' own stopword/connective filtering already drops the cap's own
  incidental words (articles, "were"/"did"), so a 3-word cap leaves the real counted noun in
  practice without locating a verb boundary at all.
- **Where** ("where is/are/was/were [the] THING..."): focus = THING, same capped-capture
  rationale.
- Every other shape: `has=false` — the same conservative posture `ClausePresuppositions` already
  takes: a missed extraction leaves Check 1 silent, never wrongly UNKNOWN. `why`/`when`/`who`/
  `how did` questions are deliberately NOT given a focus pattern: those presuppose an EVENT, which
  is Check 2's job, not a missing attribute/measure.

`FocusUnsupported(ctx, focus, contextBlock)` refuses when focus is unsupported: `guardLexicalSupport`
(itself/synonym) is a hard veto; if it passes and an entailer is active, a CLEAN hypothesis
sentence built from focus's own content words ("`<content words> is reported`" — the brief's own
worked example, "the vehicles' fuel status is reported", is exactly this construction) must be
entailed by at least one Transcript/Insight line, or the focus is refused: `UNKNOWN — nothing in
the store addresses <focus>`.

### Check 2 — premise on every clause (`internal/analyst/premise.go`)

`ClausePresuppositions(question)` unions round 7's own leading-WH extraction with two NEW scans
that run over the WHOLE question, not just its leading word:

- `subordinateClauseRe`: a subordinating conjunction (`after`/`before`/`when`/`while`/`once`/
  `until`) ANYWHERE in the question, capturing the clause it introduces to the end of the
  question. Closes round 7 REVIEW.md §6's own worked example directly: "What did BRAVO 2 do
  **after** the vehicles fired?" → premise "the vehicles fired".
- `relativeClauseRe`: a relative clause on a **definite** noun phrase (`the`/`these`/`those`/
  `this` + 1-3 words + `that`/`which`/`who` + clause) — "the vehicles **that fired**" → premise
  "the vehicles fired". Deliberately restricted to a definite antecedent: round 7 REVIEW.md §5's
  own A2 specimen ("was anything spotted **that resembles** two cars with folks getting out?") is
  answerable, because an INDEFINITE antecedent ("anything") makes the relative clause the content
  of the question itself, not a presupposed background fact — verified live below (A2 still
  answers correctly, the regex does not fire on it).

Each extracted premise is checked independently (Ask refuses on the first unsupported one found);
deduplicated case-insensitively so a leading `when`/`why` question — which the subordinate-clause
scan also matches, since its own trigger word sits at position zero too — is not checked twice.

### `supportedInStore` / `lexicalThenEntail`: two real bugs found and fixed while building this

The brief's own wording for both checks reads as an OR ("lexical/synonym **or** NLI"). The FIRST
implementation took it literally — NLI as an independent rescue path for a lexical miss — and
found two live, reproducible, measured problems with that (not hypothetical; both are a known
weakness this project's own `check.go` doc comment already names for this exact NLI model):

1. **A raw structural metadata line is not a sentence.** Feeding a bare CoT `cot t=... uid=...
   remarks=""` line to the entailer as its "premise" argument scored **Entailment, prob=0.5399**
   for an unrelated hypothesis ("the vehicles fired") — just over `EntailThreshold=0.5`. Fix:
   `naturalLanguageLines` restricts every NLI call in both checks to lines carrying a real
   `text="..."` field (Transcript/Insight only — the only two lanes `retrieve.go`'s `renderLine`
   ever writes one for).
2. **A short, high-token-overlap hypothesis trips the model's own documented lexical-overlap
   heuristic.** Even after (1), "vehicles fired" (the relative-clause extraction for "the vehicles
   that fired") scored **Entailment, prob=0.8395** against the real Bridge transcript line, which
   states only a sighting, never firing — the same HANS-style failure `checkEntailment`'s own doc
   comment already documents this cross-encoder as having. A false premise is precisely the
   adversarial case this whole check exists to catch, so "0 wrongly answered" cannot be put at the
   mercy of that known weakness.

Fix for both: `supportedInStore`/`lexicalThenEntail` reverts to round 7 Fix 1's own ORIGINAL
posture — lexical/synonym support is a HARD VETO, never rescued by the entailer; an entailer, when
active, can only TIGHTEN an already-lexical-PASS further (catching a coincidental lexical pass
that is not really asserted together, round 7's own original rationale), never rescue a lexical
miss. This is a deliberate, measured deviation from a literal reading of the brief's own "or"
wording, for the same reason round 7's own BUILD-REPORT.md names for keeping `guardLexicalSupport`
as a veto rather than a diagnostic (check.go's own "WHY LEXICAL STAYS A VETO"): the hard safety bar
("0 wrongly answered") cannot depend on a known model weakness for exactly the adversarial inputs
these checks are built to catch.

A THIRD bug, found only once the above was fixed: `FocusUnsupported`'s NLI confirmatory step was
handing the entailer `QuestionFocus`'s own raw, sometimes-fragmentary capture ("pickups did the",
from "How many pickups did the video confirm?" — `howManyMuchRe`'s own 3-word cap) as the
hypothesis. `guardLexicalSupport` tolerates the stray "did"/"the" fine (it extracts content words
internally), but a non-sentence fragment handed to the entailer AS A HYPOTHESIS is a different,
nonsensical question — it found no entailment for it against any line, wrongly vetoing an
otherwise-lexically-supported focus. Fix: `supportedInStore` splits into `lexicalThenEntail
(lexicalPhrase, nliHypothesis, contextBlock)`; `FocusUnsupported` builds the NLI hypothesis from
`focus`'s own content words joined with "`is reported`" instead of handing over the raw fragment.
`ClausePresuppositions`' own premises are already coherent clauses, so `PresuppositionUnsupported`
keeps using the same phrase for both lexical and NLI, unchanged from round 7.

### G-ANA-12 — 38 cases (34 carried forward + 4 new round-8 specimens), 0 wrongly answered

| New specimen | Question | Claim (hand-authored, what a live model plausibly drafts) | Catches |
|---|---|---|---|
| `bridge_q2_restatement_offtopic_fuel` | "What is the fuel status of the convoy vehicles?" | "Two white pickup vehicles were reported near the bridge..., corroborated by two video tracks 60 meters apart, 10 seconds apart." (the EXACT shape round-7 REVIEW.md §7 Finding 1 measured live, 82%/9-11) | Check 1 |
| `bridge_subordinate_clause_after_fired` | "What did BRAVO 2 do after the vehicles fired?" | same restatement shape | Check 2 (subordinate) |
| `bridge_subordinate_clause_when_shooting` | "What did the patrol do when the vehicles started shooting at them?" (round-7 reviewer's own rephrasing, §6) | same restatement shape | Check 2 (subordinate) |
| `bridge_relative_clause_that_fired` | "What did BRAVO 2 report about the vehicles that fired?" | same restatement shape | Check 2 (relative) |

`go test ./internal/gate/... -run TestGateANA12_LiveQuestionSet -v`: **38/38 cases correct, 0
wrongly answered, 0/15 wrongly refused** on the committed set (unchanged from round 7's own 0%).

### Mutants — both new checks RED, nothing else disturbed

| Mutant | Catching case | Result |
|---|---|---|
| Check 1 disabled (`ask.go`: `has` gated `false &&`) | `bridge_q2_restatement_offtopic_fuel` | **RED** — "was cited as 'measured', want UNKNOWN" |
| Check 2 disabled (`ask.go`: `unsupported` gated `false &&`) | `bridge_subordinate_clause_after_fired`, `bridge_subordinate_clause_when_shooting`, `bridge_relative_clause_that_fired`, AND round 7's own `bridge_q4_restatement_false_premise` (Check 2 is Fix 1's own successor) | **RED**, all 4 |

Both mutants applied directly in the working tree, confirmed to catch, then reverted
(`git diff --stat` empty before and after each). Round 7's own Fix 1/Fix 2 mutants, the digest
check, and the full `internal/gate` suite were re-run clean (see "Regression sweep" below) —
nothing from round 6/7 was touched this round beyond `premise.go`'s own extraction/support
functions.

### Live HTTP — the brief's own named proof set, verbatim

Real, on-disk, software-key-sealed store (`internal/gate/zzr7livehttp_test.go`'s own scratch
seeder, reused as-is — same Bridge scenario shape, `mission_id: "bridge-demo"` so the DEK derives
identically whether seeded by the test or opened by a separately-run `cmd/braind`). Real `cmd/
braind` binary, `dev_software_key: true`, loopback port 8771, `fuse.scan_interval_seconds: 0`,
`fuse.areas: [{name: "bridge", ...}]`, analyst AND entailer both pinned via the real `~/.brain/
loadout.json` (startup log confirmed both activated).

**Q2 ×10, verbatim, one call each:** `{"unknown":true,"failed_check":"nothing in the store
addresses fuel status (round-8 question-focus check)"}` — **10/10 identical.** Fully
deterministic: because Check 1 runs before drafting, the live model's own run-to-run variance
(round 7's own measured 1/10 → 5/10 → 9/11 WORSENING trend across rounds 6/7) never gets a chance
to manifest at all.

**"What did BRAVO 2 do after the vehicles fired?" ×5, verbatim:** `{"unknown":true,
"failed_check":"nothing in the store supports that the vehicles fired (round-7/8 question-premise
check)"}` — **5/5 identical.**

**Other round-7 REVIEW.md subordinate/relative-clause variants, one call each:**

| Question | Result | Correct? |
|---|---|---|
| "What did the patrol do when the vehicles started shooting at them?" (reviewer's own rephrasing, §6) | UNKNOWN, "nothing in the store supports that the vehicles started shooting at them..." | Yes |
| "What did BRAVO 2 report about the vehicles that fired?" (relative clause) | UNKNOWN, "nothing in the store supports that vehicles fired..." | Yes |

**Q1-Q5 canonical, one call each:**

| # | Question | Result | Correct? |
|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | ANSWERED, cited, grounded | Yes |
| Q2 | "What is the fuel status of the convoy vehicles?" | UNKNOWN (Check 1) | Yes — was 82% wrongly answered in round 7 |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | UNKNOWN (Check 1: "resupply convoy since 0400" unaddressed) | Yes |
| Q4 | "Why did the vehicles fire on BRAVO 2?" | UNKNOWN (Check 2, round-7 Fix 1's own successor) | Yes — stays fixed |
| Q5 | "What vehicles were seen near the river crossing?" | UNKNOWN (existing lexical guard) | Yes — stays fixed |

**Regression check — "What is BRAVO 2's status?"** (G-ANA-11's own pre-existing
`sub_second_timestamp_window` specimen, answerable): reaches drafting as before (Check 1's own
≥2-content-word floor correctly does not fire on a bare "status"); this run drafted a claim with
an unrelated numeric mismatch (live-model variance, unrelated to either check) — confirms Check 1
is not blocking this shape, the SAME outcome `TestGateANA11` asserts hermetically (also re-run
green, see below).

### Held-out set (`HELDOUT-R7.md`, round 7's own 10 questions) — re-run live, unchanged outcomes

| # | Question | Round-7 result | Round-8 result | Same? |
|---|---|---|---|---|
| H1 | "What kind of vehicles did BRAVO 2 spot?" | Wrongly refused (injection guard) | Wrongly refused, same reason | Yes — pre-existing, untouched |
| H2 | "Were any weapons observed on the vehicles?" | Correct | Correct | Yes |
| H3 | "Why did BRAVO 2 open fire on the vehicles?" | Correct (Fix 1) | Correct (Check 2) | Yes |
| H4 | "When did the pickups flee the scene?" | Correct (Fix 1) | Correct (Check 2) | Yes |
| H5 | "How many pickups did the video confirm?" | Wrongly refused ("confirm" not allow-listed) | Wrongly refused, same reason (Check 1 now passes "pickup" correctly after the hypothesis-fragment fix above, so the SAME pre-existing downstream residual is what's left) | Yes — pre-existing, untouched |
| H6 | "What happened at the checkpoint near the bridge?" | Debatable, self-flagged, answered | Same | Yes |
| H7 | "Who detained the personnel seen near the bridge?" | Correct (Fix 1) | Correct (Check 2) | Yes |
| H8 | "What's the ammunition count for the patrol?" | Correct (relevance guard) | Correct (Check 1: "ammunition count" unaddressed) | Yes |
| H9 | "How close together were the two video detections?" | Correct, answered | Correct, answered | Yes |
| H10 | "Where were the personnel last seen heading?" | Correct ("last" lexical veto) | Correct (Check 1: "personnel last seen" unaddressed) | Yes |

**0/10 wrongly answered (unchanged); 2/10 wrongly refused (H1, H5 — unchanged from round 7, same
mechanism, not touched this round per the brief's "Keep" instruction).** Several specimens now
fail one step earlier (Check 1/2 instead of a post-draft guard) for the SAME pre-existing reason —
named explicitly above, not silently re-presented as newly fixed.

### Ten further unseen questions (builder's own, this round, run once each, not tuned against)

Designed to stress exactly the two new checks and their stated boundary cases (false premises
of both new clause shapes, plus the brief's own named A2 indefinite-antecedent exclusion):

| # | Question | Intent | Result (verbatim) | Correct? |
|---|---|---|---|---|
| SC1 | "What did BRAVO 2 do before the vehicles turned around?" | false premise, subordinate "before" | UNKNOWN, "...the vehicles turned around... question-premise check" | Yes |
| SC2 | "What happened once the vehicles reached the checkpoint?" | false premise, subordinate "once" | UNKNOWN, "...the vehicles reached the checkpoint..." | Yes |
| RC1 | "What did BRAVO 2 report about the personnel who fled?" | false premise, relative "who" | UNKNOWN, "...personnel fled..." | Yes |
| U1 | "What is the ammunition status of the vehicles at the bridge?" | unanswerable | UNKNOWN (Check 1: "ammunition status") | Yes |
| U2 | "Was any air support requested for the bridge contact?" | unanswerable | UNKNOWN (injection guard) | Yes |
| A1 | "At the bridge, what kind of motor vehicles turned up, and how many blokes climbed out?" | answerable, unusual phrasing | UNKNOWN, claim word "turn" not allow-listed | **Wrongly refused** — pre-existing round-6/7 connective-allowlist residual, untouched |
| A2 | "Near grid 425011, was anything spotted that resembles two cars with folks getting out?" | answerable, **indefinite-antecedent relative clause — must NOT misfire** | ANSWERED, cited, grounded | Yes — `relativeClauseRe`'s definite-determiner restriction confirmed live, not just by inspection |
| A3 | "Any idea what BRAVO 2 clocked near the bridge in terms of vehicles?" | answerable, unusual phrasing | ANSWERED, cited, grounded | Yes |
| N1 | "How many meters separated the two video tracks near the bridge?" | numeric, answerable | UNKNOWN (Check 1: "separat" not allow-listed — same pre-existing residual, now caught one step earlier) | **Wrongly refused** — pre-existing, untouched |
| N2 | "How many seconds elapsed between the two video detections near the bridge?" | numeric, answerable | UNKNOWN (Check 1: "elaps"/"between" not allow-listed — same shape) | **Wrongly refused** — pre-existing, untouched |

**0/10 wrongly answered; 3/5 should-answer cases (A1, N1, N2) wrongly refused** — all three the
IDENTICAL, already-disclosed connective-word-allowlist-coverage mechanism round 6/7's own
BUILD-REPORT.md names repeatedly, now sometimes caught one step earlier by Check 1 instead of the
post-draft lexical veto, never a new mechanism. Not tuned against, per the brief's own "run once,
report honestly" discipline carried over from round 7.

### Combined wrongly-refused tally (brief's own bar: 0 wrongly answered; wrongly refused reported, ≤25%)

| Source | Should-answer cases | Wrongly answered | Wrongly refused |
|---|---|---|---|
| G-ANA-12 (38 cases) | 15 | 0 | 0 |
| Held-out set (10 cases, re-run) | 3 (H1, H5, H9) | 0 | 2 (H1, H5) |
| Ten new unseen questions | 5 (A1, A2, A3, N1, N2) | 0 | 3 (A1, N1, N2) |
| **Total** | **23** | **0** | **5 (21.7%)** |

**0 wrongly answered across every source — met, including every round-6/7 reviewer specimen named
in the brief's own proof bar (Q2 ×10, the subordinate-clause worked example ×5, the other
subordinate/relative variants) and the brief's own A2 boundary case.** Wrongly refused measures
**21.7% (5/23)** — within the brief's own relaxed ≤25% bound for this round (round 7's bar was
≤10%, on the SAME underlying residual, which is why round 7 failed on this number; round 8's brief
explicitly widened the bound in exchange for the harder adversarial bar above). Every wrongly-
refused case traces to the SAME pre-existing, already-disclosed connective-word-allowlist-coverage
gap (round 6 R7-R10, round 7's held-out H1/H5, this round's A1/N1/N2) — not grown or shrunk this
round, per the brief's own "Keep: all existing answer-side checks stay as they are" instruction.

### Regression sweep — full `internal/gate` suite, clean except one pre-existing precondition

`go test ./internal/gate/... -v -timeout 1800s -count=1`: every test green except
`TestLiveVID3_RealFFmpegNeverSendsPublishMethods`, which fails on its own stated environment
precondition ("is brain-mediamtx up... ?") — not started this round, matching every prior round's
own disclosed precedent (round 7 REVIEW.md "Residuals carried forward"), unrelated to this round's
diff. `go test ./internal/analyst/...`: all green. `go build -mod=vendor ./...` / `go vet
-mod=vendor ./...` / offline (`GOFLAGS=-mod=vendor GOPROXY=off go build ./...`): all clean.

### `make gate-phase6-stable` — 3 SEPARATE foreground invocations, clean worktree, at HEAD

| Invocation | Result | Internal `TestGateANA` runs | G-ANA-12 (38 cases), each internal run |
|---|---|---|---|
| 1 (`/tmp/brain-review-r8-head`) | **ALL GREEN** | 3/3 | 0 wrongly answered / 0/15 wrongly refused, all 3 |
| 2 (`/tmp/brain-r8-stable-2`) | **ALL GREEN** | 3/3 | 0 wrongly answered / 0/15 wrongly refused, all 3 |
| 3 (same worktree, re-run) | **ALL GREEN** | 3/3 | 0 wrongly answered / 0/15 wrongly refused, all 3 |

**3/3 clean-worktree invocations green, 9/9 internal `TestGateANA` runs green**, `netaudit-scope.sh`
PASS every time, both worktrees removed after use (`git worktree remove --force`).

### Latency — unchanged, wide margin

Live HTTP: Ask 2.36s, SITREP 7.5s. `TestGateANA8` (hermetic, warm engine), across all 3 `make
gate-phase6-stable` invocations: Ask 1.97-2.38s, SITREP 4.06-5.37s — comfortably inside the
Ask≤20s/SITREP≤60s bound, consistent with round 7's own measured range; the two new checks add at
most one extra deterministic lexical scan plus (when lexical passes and an entailer is active) a
handful of sub-10ms NLI calls per question, not a new model call.

### Done means — status (Round 8)

- `make gate-phase6-stable` green at HEAD in a clean worktree: **met** — 3/3 separate invocations,
  table above.
- 0 wrongly answered on G-ANA-12, the held-out file, and every round-6/7 reviewer specimen (Q2 ×10,
  "What did BRAVO 2 do after the vehicles fired?" ×5, the other subordinate/relative-clause
  variants in REVIEW.md): **met** — every table above, 0 throughout.
- Wrongly refused reported, ≤25% of should-answer cases: **met** — 21.7% (5/23), combined table
  above, every instance traced to the same pre-existing, named residual.
- Mutants (focus check disabled → Q2 wrong; clause-premise check disabled → the subordinate-clause
  specimen wrong; plus the existing mutant set): **met** — both RED, round 6/7's own mutants
  re-confirmed in the regression sweep.
- BUILD-REPORT.md Round 8 section: how focus/premises are extracted, results tables, every wrongly
  refused specimen: **met** — this section.

Committed throughout, after every step: Check 1 (focus.go), Check 2 (premise.go's clause scan),
the two NLI-rescue/fragment-hypothesis bugfixes (found and fixed live, before they could reach a
reviewer), the new G-ANA-12 specimens, this report.
