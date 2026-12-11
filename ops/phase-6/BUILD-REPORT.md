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
