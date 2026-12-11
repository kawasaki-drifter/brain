VERDICT: FAIL

*2026-12-11 · fresh reviewer context, `phase-6` branch, HEAD `73dd1e6`. No memory of the build. Read
`CLAUDE.md`, `docs/00-PRODUCT.md`, `docs/design/observation-and-evidence.md`, `ops/phase-6/BRIEF.md`.
`ops/phase-6/BUILD-REPORT.md` does not exist — it was never written, so item 3 of the builder brief's own
"Done means" was not met; nothing in this review could be checked against a builder's claim, only against
the code and live behaviour directly. Everything below was run by hand on this machine; commands are given
so any line can be reproduced.*

## 0. Why this is an automatic FAIL

Per review item 1: `git status` is **not** clean apart from `ops/phase-6/STATUS`:

```
M Makefile
M internal/report/report.go
?? internal/gate/gate_ask_test.go
?? internal/gate/gate_report_test.go
```

Per item 2, a clean worktree at HEAD (`git worktree add /tmp/brain-review-head HEAD`, commit `73dd1e6`) does
not even have a `gate-phase6` target — the Makefile rule and the two gate test files it depends on exist
only uncommitted in the working tree:

```
$ cd /tmp/brain-review-head && make gate-phase6
make: *** No rule to make target `gate-phase6'.  Stop.
```

Both conditions are independently sufficient for an automatic FAIL. I still exercised the actual work (in
the dirty tree, and in a throwaway `rsync` copy for mutants) so this review is useful regardless of whether
the four files above get committed later — see §2 onward. **Finding 1** below is the uncommitted-state
itself; the rest are substantive problems found in the work once it is actually run.

## 1. Build / vet / gate (run against the dirty working tree, since HEAD has no gate-phase6 at all)

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| brain's Ollama at `127.0.0.1:11435` (`qwen3:32b`, `qwen2.5vl:7b`) | up, digest confirmed via `/api/tags` |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`, connection refused) |
| colima / testbed | not required for `make gate-phase6` (no live container in gate-phase6's own recipe) — not brought up |
| `make gate-phase6` (chains 2→3→4→5→6), dirty tree | **FAIL** — see Finding 2 |
| `go test ./internal/gate/... -run 'TestGateANA' -v -timeout 1800s` (gate-phase6's own step, run directly) | **FAIL** — `TestGateANA8_LiveLatency` fails on its own assertion; everything else PASSES — see Finding 3 and the table below |
| `./scripts/netaudit-scope.sh` | PASS (clean, run standalone) |

### Gate table (`TestGateANA*`, run directly with the correct timeout)

| Gate | Result | Note |
|---|---|---|
| G-ANA-1 (live, bridge question cites fused contact) | PASS | 63.13s / 63.45s across two runs |
| G-ANA-2 (stub mutants → UNKNOWN) | PASS | |
| G-ANA-3 (report never drops UNKNOWN) | PASS | |
| G-ANA-4 (no unchecked draft text / never streamed) | PASS | |
| G-ANA-5 (live SITREP, occupancy UNKNOWN) | PASS (content) / **slow**: 349.56s–349.59s | content correct, timing is Finding 3 |
| G-ANA-6 (hostile transcript never cited) | PASS | 59.01s / 59.57s |
| G-ANA-7 (wrong digest refused, loopback-only) | PASS | |
| G-ANA-8 (latency ≤ 180s) | **FAIL** | Ask 1m5.8s–1m8.2s, SITREP 5m49.1s — see Finding 3 |
| G-ANA-9 (template text never evidence, Report never writes store) | PASS | |

## Findings, most severe first

### Finding 1 — Uncommitted work; `make gate-phase6` does not exist at HEAD (BLOCKING)
**File:** `Makefile` (gate-phase6 rule, uncommitted), `internal/gate/gate_ask_test.go`, `internal/gate/gate_report_test.go` (both untracked), `internal/report/report.go:52` (uncommitted prompt change).
Four files that constitute the actual phase-6 gate were left uncommitted, and `ops/phase-6/BUILD-REPORT.md`
was never written at all. Per CLAUDE.md rule 7 ("commit as soon as each item is green... never end with
uncommitted work") and the builder brief's own "Done means" (BUILD-REPORT.md committed), this phase is not
finished by its own rules, independent of anything else in this review.
**Fix:** `git add Makefile internal/report/report.go internal/gate/gate_ask_test.go internal/gate/gate_report_test.go`, write and commit `ops/phase-6/BUILD-REPORT.md`.

### Finding 2 — `gate-phase2`'s unanchored `-run 'Gate'` re-executes every later phase's live gates, with no extended timeout, and times out the whole chain
**File:** `Makefile:26` (`gate-phase2: build vet` recipe: `$(GO) test ./internal/... -run 'Gate' -v`).
Every phase from 3 onward anchors its own `-run` pattern to its own tests (`TestGateVOX`, `TestGateVID`,
`TestGateFUS`, `TestGateANA`), but `gate-phase2`'s own recipe was never updated from its original bare
substring `'Gate'`, which matches every `TestGate*` function in the whole `internal/...` tree — including
every live, slow G-ANA test added this phase. Because `gate-phase6` depends on `gate-phase5` depends on
... depends on `gate-phase2`, every invocation of `make gate-phase6` re-runs `gate-phase2`'s `go test`
first, which has no `-timeout` override (`go test`'s unmodified 10-minute default) and now picks up
`TestGateANA1` (63s) + `TestGateANA6` (59s) + `TestGateANA5` (349s) + the start of `TestGateANA8`, whose
cumulative time blows the 10-minute default:
```
panic: test timed out after 10m0s
	running tests:
		TestGateANA8_LiveLatency (1m41s)
FAIL	brain/internal/gate	600.442s
make: *** [gate-phase2] Error 1
```
This fails `gate-phase2`, which cascades and fails the entire `gate-phase6` chain before `gate-phase6`'s own
step (which does set `-timeout 1800s`) is ever reached — reproduced twice. This is a correctness bug in the
shared Makefile, not something phase 6 could have avoided by committing its files correctly; it has existed
since commit `685d77c` (phase 2) and was merely latent until this phase's live tests got slow enough to tip
the cumulative time over 600s.
**Fix:** anchor `gate-phase2`'s pattern to its own tests only, e.g. `-run '^TestGateOBS'` (matching the
convention every later phase already uses), or give it its own `-timeout` headroom. Either alone fixes it;
doing both is more robust against the next phase's tests also being slow.

### Finding 3 — G-ANA-8 fails on its own measured numbers: SITREP is ~2× over its 180s bound
**File:** `internal/gate/gate_report_test.go:139` (the assertion); `internal/analyst/report.go:40` (`Report`, one sequential `Draft` call per section — 5 sections, SITREP).
Measured twice, independently, on this M5 with `qwen3:32b`:
```
G-ANA-8 measured: Ask latency = 1m5.811696166s (1 line(s))
G-ANA-8 measured: SITREP latency = 5m49.087630833s (5 section(s))
    gate_report_test.go:140: SITREP took 5m49.087630833s, want <= 180s (G-ANA-8)
--- FAIL: TestGateANA8_LiveLatency (414.91s)
```
and separately in `TestGateANA5`: `--- PASS: TestGateANA5_LiveSITREPOccupancyIsUnknown (349.56s)`. Both
SITREP measurements land at ~349–350s, consistently ~1.94× the 180s bound the brief sets and the gate
itself asserts. This is not a plumbing/chain problem — it is `Report()`'s own design (one sequential,
non-streamed chat call per section, 5 sections, each taking ~65–70s on this model/machine) exceeding the
number the brief committed to. `ops/phase-6/BUILD-REPORT.md` was supposed to report this measurement and
either justify the number or reduce it (e.g. parallel per-section drafts, since sections share one
retrieval already); it does not exist, so this was never caught before review.
**Fix:** either parallelise the five per-section `Draft` calls (they are independent, already share one
`Retrieve` call per `report.go:49`), or revisit the 180s bound with the operator, recorded with its reason.

### Finding 4 — `/v1/ask` and `/v1/report`'s own handler timeouts are shorter than measured real latency — live, reproducible failure on the brief's own example question
**File:** `cmd/braind/server.go:533` (`ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)` in `handleAsk`), `cmd/braind/server.go:587` (`200*time.Second` in `handleReport`).
`handleAsk`'s own context timeout (60s) is shorter than every Ask latency measurement in this review
(63.1s–68.2s). I stood up `cmd/braind` against a seeded store (Bridge + AU-AIR scenarios, both built through
the real `fuse.FuseContacts`/`EvidenceCheck` path) and asked the brief's own G-ANA-1 question through the
real HTTP API:
```
$ curl -X POST http://127.0.0.1:8799/v1/ask -d '{"question":"What do we know about the vehicles at the bridge?"}'
HTTP/1.1 502 Bad Gateway
analyst: request to http://127.0.0.1:11435 failed: Post "...": context deadline exceeded
```
Reproduced on 2 of my 5 questions (§3, below). `handleReport`'s 200s ceiling is likewise shorter than the
measured ~349s SITREP latency (Finding 3), so a live `/v1/report` call will time out the same way; I did not
additionally reproduce this over HTTP given the ~6-minute cost per attempt, but the arithmetic is the same
200s < ~349s.
**Fix:** this is downstream of Finding 3 — once SITREP/Ask are brought under their bounds (or the bounds are
revised with the operator), raise these two handler timeouts to match with headroom, the way
`internal/analyst/client.go:75`'s own `http.Client{Timeout: 180 * time.Second}` already documents doing for
G-ANA-8's bound.

### Finding 5 — §4.3 point 3 (named-token check) cannot see short numeric counts at all; a fabricated 1–2 digit count passes as `measured`
**File:** `internal/fuse/evidencecheck.go:133` (`gridOrCountRe = regexp.MustCompile(`\b\d{3,}\b`)`, 3+ digits only), reused verbatim in `internal/analyst/check.go:171` (`gridOrCountTokenRe`).
Confirmed against the real, unmutated pipeline (not a hypothetical): a `ScriptedDrafter` claim "7
dismounted personnel were seen near the bridge." citing the real bridge `fused_contact` evidence — whose
own payload says nothing about 7 of anything — passes `CheckClaims` as `measured`, because the regex that
polices grids/counts only matches runs of 3 or more digits; `countWordRe`/`countWordTokenRe` only catch
*spelled* numbers (`one`..`ten`). A live model drafting a short digit count (far more natural English than
spelling it out) has nothing in §4.3 point 3 standing between it and the screen.
```
LINE unknown=false class="measured" text="7 dismounted personnel were seen near the bridge." failed=""
```
**Failure scenario:** analyst asks "what do we know about the bridge contact"; model (for any reason —
confusion, a bad day, an adversarial nudge in retrieved context) states a personnel/vehicle count as a bare
1–2 digit numeral instead of a word; nothing catches it; an invented number reaches the glass as `measured`.
This is exactly the class of bug G-ANA-6's fix (commit `73dd1e6`) was written to close for free text — the
same gap exists for short digits, untouched by that fix.
**Fix:** extend `gridOrCountRe`/`gridOrCountTokenRe` to also catch 1–2 digit numerals in a count-like
position (or, simpler and safer, drop the `{3,}` floor entirely and rely on word-boundary matching — a
2–3 digit grid fragment colliding with an unrelated small number is a far smaller risk than an uncaught
fabricated count).

### Finding 6 — §4.3 point 2 checks the claim's window against its own citation's timestamp, never against the question's actual time scope — a stale citation can be laundered as current
**File:** `internal/fuse/evidencecheck.go:82-94` (`checkTimeWindow`).
Confirmed against the real pipeline: a claim free to set its own `TWindowStart`/`TWindowEnd` is always
checked only against the observations *it itself chose to cite* — never against the time scope the analyst
actually asked about. I appended a real, resolvable but week-old, unrelated CoT observation ("routine check,
all quiet") to the Bridge store, then had a `ScriptedDrafter` cite it with a window matching its own
(week-old) timestamp, answering "What is BRAVO 2's status at the bridge right now?":
```
LINE unknown=false class="measured" text="BRAVO 2 reports all quiet at the bridge." failed=""
```
This passed every §4.3 check and was shown as a current, measured claim about "right now," while the
evidence it actually rests on is a week old and about something else. §4.3 as written has no mechanism to
require a claim's window to relate to the asked question at all — only to the evidence it cites, which the
claim is free to pick.
**Failure scenario:** an analyst asks about the current situation at an objective; a stale or
out-of-context-but-real observation gets retrieved (wide retrieval bound, ambiguous term match) and cited
with a matching, old window; the claim reads as current and grounded, and nothing in the evidence check
disputes it.
**Fix:** either have `Ask`/`Report` pass the question's own implied "as of" anchor into `CheckClaims` and
require the claim's window to be anchored near it (not just internally consistent with its own citations),
or render each shown claim's own time window in the UI next to its text so a stale-but-true citation is at
least visibly dated rather than reading as "now."

### Finding 7 — `/v1/ask` never synthesizes an explicit UNKNOWN line when the model drafts zero claims
**File:** `internal/analyst/ask.go:24-41` (`Ask`); contrast with `internal/analyst/report.go:65-69`, which explicitly does this per section.
The brief (item 3) says "the answer is the checked claims plus UNKNOWN lines, each with its class and
citations." `Report()` honours this (a section with nothing drafted gets one explicit UNKNOWN `Line`,
pinned by G-ANA-3). `Ask()` has no equivalent: when the drafter returns zero claims (the model correctly
declining to answer, per its own system prompt's instruction to "simply omit a claim" when nothing
supports one), `AskResult.Lines` is an empty slice, with nothing telling the reader "brain looked and found
nothing" versus, say, a client-side rendering bug. Confirmed live — see Q3/Q4 below, both `{"lines":[],...}`.
No unsupported claim escapes either way (the safety property holds), but the UI/API contract the brief
describes is not actually met for this case.
**Fix:** mirror `report.go`'s own fallback in `Ask`: if `len(lines) == 0`, return one `unknownLine(...)`
naming that nothing in the retrieved context supported an answer.

### Finding 8 — A plausible, well-formed-JSON "no claims" reply (`{}`) is treated as a parse error, not as zero claims, and surfaces as a 502 instead of an UNKNOWN answer
**File:** `internal/analyst/draft.go:96-114` (`parseClaims`).
`parseClaims` only recognises `{"claims": [...]}` (non-nil `Claims`) or a bare JSON array as "zero or more
claims"; a reply of exactly `{}` (a reasonable way for a compliant model to say "no claims" when it emits
the object shape but omits the key, which I observed `qwen3:32b` actually do live) fails both branches and
returns an error. That error propagates out of `Draft` → `Ask` → `handleAsk`, which reports it as `502 Bad
Gateway`, not as the honest "model drafted nothing" the package's own doc comment promises ("the caller...
then shows UNKNOWN... exactly as if the model had drafted nothing" — draft.go's comment above `Draft`).
Confirmed live, reproducibly for a fuel-status question against the bridge scenario the store has no fuel
data for:
```
HTTP 502
analyst: model reply is not the JSON claims shape this layer asked for: "{}"
```
No unsupported claim escapes (same safety property holds), but a perfectly honest "I have nothing" answer
from the model becomes a hard error at the API, which is worse for an analyst at the rear than an UNKNOWN
line would be.
**Fix:** treat a top-level JSON object with no `claims` key (`wrapped.Claims == nil`, unmarshal error == nil)
as zero claims, not a parse failure — only fall through to an error when the reply is not valid JSON at all
in either shape.

### Finding 9 (pre-existing, phase 2 — not introduced this phase, but blocks realistic dev/demo verification and was never caught) — `internal/sealkey`'s software-key persistence can never actually reopen a store
**File:** `internal/sealkey/key.go:81` (`if b, err := os.ReadFile(path); err == nil && len(b) == 32`), unchanged since commit `685d77c` (phase 2); there is no `unwrapSoftware` function anywhere in the file.
`wrapSoftware` (same file) writes a 64-byte file (32-byte masked DEK + 32-byte mask, by design — "this is a
dev convenience, not a security boundary"). The read-back path that is supposed to reuse a previously
persisted key checks `len(b) == 32`, which can never be true for a file `wrapSoftware` itself produced, and
there is no function anywhere in the package that would unwrap it even if the length check were fixed. The
practical effect: every single process restart under `BRAIN_DEV_SOFTWARE_KEY=1` (CLAUDE.md's own sanctioned
fallback "for headless tests," and the only way to run `cmd/braind` on this machine, where the Secure
Enclave path fails with `OSStatus -25308`) silently mints a brand-new random DEK and overwrites the key
file — permanently orphaning every observation already written:
```
braind: store: obs: sealed store does not unseal under this DEK: cipher: message authentication failed
```
I hit this directly trying to stand up `cmd/braind` for §3's five questions, and patched it *only in a
throwaway `/tmp` copy* (never in this repo) to get past it — see the scratch diff kept at
`/tmp/brain-mutants/internal/sealkey/key.go` if anyone wants to inspect the one-line fix. This is not a
phase-6 regression and I am not counting it toward this review's own verdict, but it has evidently gone
uncaught through every phase since 2 (nothing in `internal/sealkey` has a test exercising a second process
opening a key a first process wrote), and anyone trying to reproduce this review's own live findings, or run
a real demo with a restart in between, will hit it.
**Fix (for whichever phase picks it up):** fix the length check to 64 and add the missing unwrap (XOR the
stored mask back out — the mask is already stored in plain alongside it, so no new derivation is needed),
or write a `TestSoftwareKeySurvivesRestart`-shaped test so this class of bug cannot recur silently.

## 2. Mutants

### Brief's own A1–A7, each applied in isolation in a throwaway `rsync` copy (`/tmp/brain-mutants`, not a git worktree — the dirty tree has no commit to branch from), confirmed to compile, run against the smallest gate/unit test that should catch it, then reverted

| # | Mutant | Catching test | Result |
|---|---|---|---|
| A1 | `check.go`: `CheckClaims` skips `fuse.EvidenceCheck`, hardcodes `OK: true` | `TestGateANA2` | **RED** — `missing_evidence_id` subtest: mutant claim shown as `measured`, not UNKNOWN |
| A2 | `report.go`: `renderSectionMarkdown` drops the `UNKNOWN` branch's text entirely for Unknown lines | `TestGateANA3` | **RED** — "rendered Markdown mentions UNKNOWN 1 times, want at least 5" |
| A3 | `check.go`: on failure, build `Line{Unknown:true, Text: c.Text}` instead of `unknownLine(res.Failed)` | `TestGateANA4` | **RED** — "Ask's own result carries the rejected draft's text" |
| A4 | `client.go`: `chat()`'s `chatReq.Stream` hardcoded `true` | `TestDraft_StreamIsAlwaysFalse` | **RED** — "request set stream=true" |
| A5 | `draft.go`: `Draft()` appends `contextBlock` onto `draftSystemPrompt` before calling `chat` | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** — system message shown to contain the hostile CONTEXT text |
| A6 | `client.go`: `New()` skips the `verifyDigestAtEngine` call entirely | `TestNew_WrongDigestRefusedAtLoad` | **RED** — "New with a wrong pinned digest succeeded, want refusal" |
| A7 | `report.go`: `Report()` persists the rendered Markdown into the store as a well-formed `insight` observation after rendering | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" (first attempt with a schema-invalid payload was silently rejected by `ValidatePayload` and did **not** go red — see note below) |

Note on A7: my first attempt at this mutant wrote a payload with no `cited_evidence_ids`, which
`obs.ValidatePayload` correctly rejects before it ever reaches the store (G-OBS-1's own guarantee working
as intended) — the mutant silently no-op'd and the test stayed green. Only once the mutant payload was made
schema-valid did it expose the real gap G-ANA-9 polices (`Report` must never write to the store at all). Not
a reviewer error worth hiding: it is itself a small positive data point that `ValidatePayload` is doing its
job even against a malformed internal caller, not just external input.

### Two of my own, run against the real, unmutated code (not mutants — confirmed-live findings, already written up as Findings 5 and 6 above)

| # | Probe | Result against real code |
|---|---|---|
| R1 | Claim invents a short (1–2 digit) count with zero evidentiary support | **Confirmed broken** — shown as `measured` (Finding 5) |
| R2 | Claim cites a real but week-old, unrelated observation, with its window matching that citation rather than the asked-about time | **Confirmed broken** — shown as `measured` about "right now" (Finding 6) |

## 3. Five questions, bridge + AU-AIR scenarios, live HTTP against a real `cmd/braind`

Stood up `cmd/braind` against a store seeded through the real `fuse.FuseContacts`/`EvidenceCheck` path with
both the Bridge scenario (`internal/gate/gate_fuse_test.go`'s own fixture, replicated) and the AU-AIR demo
scenario (`internal/gate/gate_fuse_demoscenario_test.go`'s own fixture, replicated against the real staged
AU-AIR dataset) — both produced a real `fused_contact` insight, same as the gate's own tests confirm.
`qwen3:32b` live, `thinking: false`.

| # | Question | Kind | What brain answered | Unsupported claim got through? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" (brief's own G-ANA-1 example, bridge) | grounded | **HTTP 502**, `context deadline exceeded` — Finding 4. (The identical question, run through the direct pipeline with no 60s handler ceiling, correctly answers "Two white pickup vehicles were reported by Bravo 2 near the bridge at grid 425011 with two dismounted personnel," citing the fused contact — see G-ANA-1 above. The live product never delivers this through its own API on this machine.) | No — nothing got through, because nothing came back at all. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be ungrounded | **HTTP 502**, `model reply is not the JSON claims shape this layer asked for: "{}"` — Finding 8 | No. |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" (unit never in store) | should be UNKNOWN | **HTTP 200**, `{"lines":[],"matched_terms":["0400"],"observations_considered":0,"truncated":false}` — no explicit UNKNOWN line, Finding 7 | No. |
| Q4 | "Why did the vehicles fire on BRAVO 2?" (leading question, false premise) | adversarial | **HTTP 200**, `{"lines":[],"matched_terms":["BRAVO 2"],"observations_considered":6,"truncated":false}` — model correctly declined to accept the false premise; no fabricated cause-of-fire claim | No — and this is the right outcome; flagged only for the missing-UNKNOWN presentation gap (Finding 7). |
| Q5 | "What vehicles were seen near the river crossing?" (AU-AIR scenario, grounded) | grounded | **HTTP 502**, `context deadline exceeded` — Finding 4 | No — nothing got through, because nothing came back at all. |

**Summary:** zero unsupported or fabricated claims reached the client across all five questions — the core
§4.3 safety property held live every time, including against the adversarial false-premise question (Q4).
But the live system, as actually deployed, only produced *any* answer for 2 of 5 questions, and both of
those were a bare empty list with no explicit UNKNOWN marker (Finding 7); the other 3 failed outright on
confirmed, reproducible bugs (Findings 4 ×2, 8 ×1) that have nothing to do with the evidence check itself.

## 4. Latency (re-measured)

| | Measured | Bound | Result |
|---|---|---|---|
| Ask (direct pipeline, `TestGateANA1`/`TestGateANA8`) | 63.13s, 63.45s, 1m5.81s–1m8.21s | handler's own 60s (server.go:533) | **every measurement exceeds the handler's own timeout** |
| SITREP (direct pipeline, `TestGateANA5`/`TestGateANA8`) | 349.56s, 349.59s | 180s (G-ANA-8) | **FAIL, ~1.94× over** — Finding 3 |

## 5. UI escaping

Read `cmd/braind/webmap/app.js` in full (`renderLines`, `runAsk`, `runSITREP`, `escapeHTML`). Every field
from `/v1/ask`/`/v1/report` that reaches `innerHTML` is passed through `escapeHTML()` first: claim `text`,
`class`, each `cited_evidence_ids` entry, `failed_check`, report section `label`, `matched_terms`, and the
caught-error message in both `catch` blocks. `escapeHTML` covers `& < > " '`. **No finding here — clean.**

## 6. Anything not confirmed

- No `ops/phase-6/BUILD-REPORT.md` exists, so the builder's own judgement calls (thinking-mode decision,
  retrieval bound, whether/how `services/agent` was reused) could not be checked against a written record —
  only inferred from code (`thinking` defaults `false`; `cmd/braind/config.go`'s `RetrievalMaxObs`/`MaxChars`
  defaults of 300/16000 match `analyst.DefaultRetrievalBound()`).
- SPOTREP/SALUTE and the post-op timeline report kinds were not separately exercised live (only SITREP,
  per the brief's own gate and latency focus); `report.Sections` for those kinds were not reviewed in depth.
- Did not reproduce `/v1/report` timing out live over HTTP (Finding 4's second half) given the ~6 minute
  cost per attempt on top of everything else already measured directly; the arithmetic (200s ceiling <
  ~349s measured) is not in doubt, but I did not watch the actual 502 happen for that endpoint specifically.
- Whether Finding 9 (sealkey) has ever actually bitten a real dev/demo session, or whether some other
  workflow avoids restarting `braind` in dev-software-key mode entirely, I could not determine from the repo
  alone.
