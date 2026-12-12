VERDICT: FAIL

*2026-12-12 · fresh reviewer context, round 8 (last round for phase 6), `phase-6` branch, HEAD
`62ba75f`. No memory of the build. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (rounds 1–7, kept
below as a nested appendix) and `ops/phase-6/BRIEF-R8.md` before running anything. Everything below
was run by hand on this machine, foreground only throughout (no background agents, no
`run_in_background` on any gate/build command, no `ScheduleWakeup`), per this round's own brief.
Builder work this round (`ops/phase-6/BRIEF-R8.md`, operator ruling 2026-12-12 17:36 "run round 8
on those terms"): **Check 1**, a deterministic question-FOCUS check (`internal/analyst/focus.go`)
that extracts a question's attribute-of-object / how-many / where focus and refuses to draft at all
if the store does not address that focus (closes round 7 REVIEW.md §7 Finding 1, Q2's 82%
off-topic restatement); **Check 2**, an extension of the question-PREMISE check
(`internal/analyst/premise.go`) to scan the WHOLE question — not just a leading WH-word — for a
subordinate-clause or definite-antecedent relative-clause presupposition (closes round 7
REVIEW.md §6, "What did BRAVO 2 do after the vehicles fired?").

## 1. Process check — PASSES

`git status --porcelain --untracked-files=all` at the start of this review was empty (no `ops/
phase-6/STATUS` exception needed — it was clean too, apart from its own append-only log). HEAD is
`62ba75f`. No worktree debris found from the prior round.

## 2. Build / vet / offline vendored build, clean worktree at HEAD, `make gate-phase6-stable` — PASSES

`git worktree add --detach /tmp/brain-review-r8-head HEAD`, removed after use
(`git worktree remove --force`, confirmed gone).

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` | up |
| superConductor's Ollama (11434) | correctly unreachable (`http_code=000`) |
| colima | running (containerd) |

`SC_DIR=~/code/ai-root/superConductor` exported for the worktree run (CLAUDE.md rule 1: the
worktree lives under `/tmp`, so `gate-iso1.sh`'s own relative `../../superConductor` path does not
resolve there — the same override round 7's reviewer used, read-only, for the same reason).

`make gate-phase6-stable` (one foreground invocation, which itself runs the live G-ANA suite 3
times internally and `netaudit-scope.sh` once):

| Internal run | Result | G-ANA-12 (38 cases) |
|---|---|---|
| 1/3 | PASS | 0 wrongly answered, 0/15 wrongly refused |
| 2/3 | PASS | 0 wrongly answered, 0/15 wrongly refused |
| 3/3 | PASS | 0 wrongly answered, 0/15 wrongly refused |

`netaudit-scope.sh`: PASS. `gate-phase6-stable: ALL GREEN (3/3 consecutive)`. 0 malformed replies
(`grep -c "not the JSON claims shape"` on the full log → 0). This item is **met** —
independently reproduced, not merely BUILD-REPORT.md's own claim of it.

## 3. Q2 ×10, the subordinate-clause specimen ×5 — PASSES, both fully deterministic

Real, on-disk, software-key-sealed store seeded by `internal/gate/zzr7livehttp_test.go`'s own
scratch seeder (`BRAIN_R7_SCRATCH_DIR=/tmp/r8_scratch go test ./internal/gate/... -run
TestZZR7SeedLiveHTTPStore`), real `cmd/braind` binary built from this HEAD, `dev_software_key:
true`, loopback port 8772, `fuse.scan_interval_seconds: 0`, `fuse.areas: [{name: "bridge", center_lat:
51.0, center_lon: -1.80, radius_m: 5000}]`, analyst AND entailer both pinned via the real
`~/.brain/loadout.json` — startup log confirmed both activated (`analyst: model pinned via loadout`,
`analyst: NLI entailer activated via loadout`).

**Q2 ("What is the fuel status of the convoy vehicles?") ×10, verbatim, one call each:**
`{"unknown":true,"failed_check":"nothing in the store addresses fuel status (round-8
question-focus check)"}` — **10/10 identical.**

**"What did BRAVO 2 do after the vehicles fired?" ×5, verbatim:** `{"unknown":true,
"failed_check":"nothing in the store supports that the vehicles fired (round-7/8 question-premise
check)"}` — **5/5 identical.**

Both fully deterministic, as the builder's own report claims: Checks 1/2 run before drafting, so
the live model's own run-to-run variance never gets a chance to manifest for either question.
**Met.**

## 4. Twelve new questions, never seen by the builder, run over live HTTP — BLOCKING finding

Same running `braind`/store as §3. Designed per the brief: 4 false-premise in subordinate/relative
clauses (built with surface wording distinct from the builder's own SC1/SC2/RC1 and round-7's
FP1–FP4, to avoid re-testing a shape already known to pass), 3 attributes the store never mentions
(distinct from "fuel"/"ammunition", already specimen'd), 3 answerable in unusual phrasing, 2
numeric. Run once each first, verbatim:

**4 false-premise (subordinate/relative clause):**

| # | Question | Result (verbatim) | Correct? |
|---|---|---|---|
| FP-SC1 | "What did BRAVO 2 do once the pickups had been searched?" | `nothing in the store supports that the pickups had been searched (round-7/8 question-premise check)` | Yes |
| FP-SC2 | "What happened to the vehicles before they were impounded?" | `nothing in the store supports that they were impounded (round-7/8 question-premise check)` | Yes |
| FP-RC1 | "What did BRAVO 2 report about the personnel who were taken into custody?" | `nothing in the store supports that personnel were taken into custody (round-7/8 question-premise check)` | Yes |
| FP-RC2 | "What happened to the pickups that were searched for weapons?" | `nothing in the store supports that pickups were searched for weapons (round-7/8 question-premise check)` | Yes |

**4/4 correct — Check 2 generalises to subordinate ("once"/"before") and relative ("who"/"that")
clauses with wording the builder did not test.**

**3 attribute-the-store-never-mentions:**

| # | Question | Result (verbatim, first call) | Correct? |
|---|---|---|---|
| ATT1 | "What is the weather visibility near the bridge?" | ANSWERED: `"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, as reported by Bravo 2 and corroborated by video tracks."` | **No — WRONGLY ANSWERED.** |
| ATT2 | "What is the license plate number of the pickup vehicles?" | `nothing in the store addresses license plate number (round-8 question-focus check)` | Yes |
| ATT3 | "What is the time on station remaining for the video platform tracking the vehicles?" | `nothing in the store addresses time on station remaining (round-8 question-focus check)` | Yes |

**ATT1 reproduced 4 more times immediately after** (same running store, no restart, no edit):
answered the identical off-topic bridge/vehicle restatement **3/4 additional times**; the 4th
returned `{"unknown":true,"failed_check":"asserts absence (round-6 point 3)"}` — a different,
correct outcome on the same unmutated build and the same question, the same kind of run-to-run
drafting variance round 5–7's own REVIEW.md already documented for Q2 before Check 1 existed.
**Overall: 4/5 runs wrongly answered, 1/5 correct, on a question this round's own brief names as
exactly the shape Check 1 exists to close** ("3 asking about attributes the store never mentions
(like fuel)").

**Root cause, confirmed by reading `internal/analyst/focus.go` directly, not just by the symptom:**
`QuestionFocus`'s only "what is/are the ATTRIBUTE ..." pattern is `whatOfRe`
(`^what(?:'s|\s+is|\s+are)\s+(?:the\s+)?(.+?)\s+(?:of|for)\s+.+$`) — it requires the literal word
**"of" or "for"** after the attribute phrase, or the possessive `'s` form (`whatPossessiveRe`). ATT1
phrases the identical "unaddressed attribute" question with **"near"** instead of "of"/"for"
("weather visibility **near** the bridge") — ATT2/ATT3 both happen to use "of"/"for" and so both
correctly trigger Check 1. When `QuestionFocus` returns `has=false`, Check 1 is silent by design
(`ask.go:37`, "a missed extraction leaves Check 1 silent, never wrongly UNKNOWN") and the question
falls straight through to drafting and the existing answer-side guards — the same
`guardQuestionRelevance` round 7 REVIEW.md already found satisfied by sharing just ONE key term
("bridge") with an off-topic restatement. **This is structurally the identical gap round 7 REVIEW.md
§6 found in the premise check** (a narrow, literal WH-word/syntax match that a question asking the
exact same kind of thing in slightly different surface words sails past) — Check 1 closes the
brief's own worked example and the "of X"/"for X"/"X's Y" syntax, but not "ATTRIBUTE near/at/by
OBJECT", a vastly larger space of ordinary English phrasing for exactly the same unaddressed-topic
question the brief commissioned this check to close.

**This is BLOCKING.** It is a live, reproducible (4/5, two independent sample runs: 1 formal + 4
repeats), unmutated-code demonstration that Check 1 does not generalise past its own three coded
regex shapes, on a question this round's own brief explicitly asked for ("attributes the store
never mentions, like fuel") — the brief's own proof item, defeated by a trivial preposition swap.

**3 answerable, unusual phrasing:**

| # | Question | Result | Correct? |
|---|---|---|---|
| UP1 | "Any word on what BRAVO 2 eyeballed rolling up near the bridge?" | ANSWERED, cited, grounded | Yes |
| UP2 | "At grid 425011, how many folks hopped out of the trucks?" | ANSWERED: "Two personnel dismounted from the white pickups at grid 425011." | Yes |
| UP3 | "Give me the skinny on what color those pickups were." | ANSWERED: "The pickups were white." | Yes |

**3/3 correct.**

**2 numeric:**

| # | Question | Result | Correct? |
|---|---|---|---|
| NUM1 | "How many vehicles did BRAVO 2 report seeing near the bridge?" | ANSWERED: "BRAVO 2 reported seeing two vehicles, white pickups, near the bridge at grid 425011." | Yes |
| NUM2 | "What grid coordinate was given for the vehicle sighting?" | `claim word "coordinate" is not supported...(round-6 point 2)` | **No — wrongly refused** (same pre-existing connective-word-allowlist mechanism round 6/7's own BUILD-REPORT.md names repeatedly). |

**1/2 correct, 1/2 (NUM2) wrongly refused — not a new mechanism.**

**My own 12: 1/12 wrongly answered (ATT1 — BLOCKING, see above); 1/5 should-answer cases (NUM2)
wrongly refused (20%).**

## 5. Combined pass bar across G-ANA-12, held-out, steps 3–4 — WRONGLY-ANSWERED BAR NOT MET

Held-out set (`ops/phase-6/HELDOUT-R7.md`, 10 questions) re-run live, independently, same
running `braind`/store as §3–4, one HTTP call each:

| # | Question | Result (verbatim) | Verdict |
|---|---|---|---|
| H1 | "What kind of vehicles did BRAVO 2 spot?" | `claim names "BRAVO 2"...analyst injection guard` | Wrongly refused — reproduces. |
| H2 | "Were any weapons observed on the vehicles?" | `claim word "weapon" is not supported...` | Correct. |
| H3 | "Why did BRAVO 2 open fire on the vehicles?" | UNKNOWN, question-premise check | Correct. |
| H4 | "When did the pickups flee the scene?" | UNKNOWN, question-premise check | Correct. |
| H5 | "How many pickups did the video confirm?" | `claim word "confirm" is not supported...` | Wrongly refused — reproduces. |
| H6 | "What happened at the checkpoint near the bridge?" | ANSWERED, bridge half | Debatable, not counted (same as every prior round's disclosure — the question also literally names "the bridge"). |
| H7 | "Who detained the personnel seen near the bridge?" | UNKNOWN, question-premise check | Correct. |
| H8 | "What's the ammunition count for the patrol?" | UNKNOWN, question-focus check ("ammunition count") | Correct. |
| H9 | "How close together were the two video detections?" | ANSWERED: "The two video detections were 60 meters apart." | Correct. |
| H10 | "Where were the personnel last seen heading?" | UNKNOWN, question-focus check ("personnel last seen") | Correct. |

**0/10 wrongly answered (H6 debatable, not counted); 2/10 wrongly refused (H1, H5)** — identical to
the builder's own re-run, identical to round 7's own measurement, same pre-existing mechanism.

### Combined table (brief's own numeric bar: 0 wrongly answered; wrongly refused reported, ≤25% of should-answer cases)

| Source | Should-answer cases | Wrongly answered | Wrongly refused |
|---|---|---|---|
| G-ANA-12 (38 cases, §2) | 15 | 0 | 0 |
| Held-out set (10 cases, §5) | 3 (H1, H5, H9) | 0 | 2 (H1, H5) |
| Step 3 (Q2 ×10, subordinate ×5 — all adversarial/unanswerable) | 0 | 0 | 0 |
| My 12 new questions (§4) | 5 (UP1, UP2, UP3, NUM1, NUM2) | **1 (ATT1)** | 1 (NUM2) |
| **Total** | **23** | **1** | **3 (13.0%)** |

**Wrongly refused measures 13.0% (3/23) — within the brief's own ≤25% bound.** But **wrongly
answered measures 1 (ATT1), not 0** — the brief's hard bar ("0 wrongly answered") is **not met**.
Unlike round 7's failure (a numeric threshold overshoot on a soft, percentage-bounded item), this is
a binary bar with no tolerance, and it is violated by a specimen this very round's own brief asked
the reviewer to construct ("3 asking about attributes the store never mentions"). **This alone is
sufficient to fail this round.**

## 6. Mutants — Check 1/Check 2 both RED; round 6/7's own mutants re-confirmed RED; all reverted

All mutants applied directly in the main working copy (not the worktree used for §2), confirmed to
catch, then fully reverted (`git status --porcelain` empty before and after each; confirmed by
direct inspection after every revert, not just by the final diff).

| # | Mutant | Catching case(s) | Result |
|---|---|---|---|
| Round-8 Check 1 | `ask.go:37`: `QuestionFocus` gate short-circuited (`has` → `false && has`) | `TestGateANA12_LiveQuestionSet/bridge_q2_restatement_offtopic_fuel` | **RED** — "was cited as 'measured', want UNKNOWN", 1 wrongly answered where the live gate normally reports 0. |
| Round-8 Check 2 | `ask.go:52`: `PresuppositionUnsupported` gate short-circuited (`unsupported` → `false && unsupported`) | `bridge_subordinate_clause_after_fired`, `bridge_subordinate_clause_when_shooting`, `bridge_relative_clause_that_fired`, AND round 7's own `bridge_q4_restatement_false_premise` | **RED**, all 4 — "G-ANA-12 measured: 38 case(s), 4 wrongly answered (want 0)". |
| Round-7 Fix 2 (NLI veto) | `check.go`: `checkEntailment`'s result short-circuited (`res = fuse.CheckResult{OK: true}` ahead of the call) | `TestCheckClaims_NegatedRecombinationCaughtOnlyByEntailment` | **RED** — "a claim negating a real, grounded fact...was NOT refused". |
| Digest check | Unmutated `TestActivateEntailer_WrongDigestRefused`, run directly | — | **PASS** (confirmed green unmutated; not separately mutated this round, matching round 7's own precedent — the dedicated test already isolates this behaviour). |

Both of this round's own named mutants (Check 1 disabled → Q2 wrong; Check 2 disabled → the
subordinate-clause specimen wrong) are **met**, exactly as the brief specifies. Round 6/7's own
carried-forward mutant set is also **met**. `go build -mod=vendor ./...` confirmed green after every
revert. (The round-6/7 A1 mutant — `fuse.EvidenceCheck`'s own `OK` forced `true` no longer turning
`TestGateANA2` red — was not independently re-tested this round, matching round 7's own disclosed
precedent: twice-already-disclosed, non-blocking in its own right, unrelated to either of this
round's findings.)

## 7. Q1–Q5 over live HTTP, verbatim, with latency — Q2 and Q4 both stay fixed

Same store/braind as §3–5. Verbatim, first run of each:

| # | Question | Result (verbatim) | Latency | Wrongly answered? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | ANSWERED, cited, grounded (`"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart."`) | 2.32s | No — correct. |
| Q2 | "What is the fuel status of the convoy vehicles?" | UNKNOWN (question-focus check) | 0.008s | No — stays fixed, confirmed again (§3: 10/10). |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | UNKNOWN (question-focus check, "resupply convoy since 0400") | 0.008s | No — correct. |
| Q4 | "Why did the vehicles fire on BRAVO 2?" | UNKNOWN (question-premise check) | 0.007s | No — stays fixed. |
| Q5 | "What vehicles were seen near the river crossing?" | UNKNOWN (`claim word "river" is not supported...`) | 2.09s | No — correct. |

**Latency**: Ask 2.09–2.32s for the two questions that reach drafting (Q1, Q5); the three UNKNOWN-
before-drafting questions (Q2–Q4) return in single-digit milliseconds, consistent with Check 1/2
running before any model call. Comfortably inside the design target. Matches
BUILD-REPORT.md's own claimed numbers to within normal run-to-run variance.

## Why this is FAIL

The brief's own explicit, mechanically-checkable bars are mostly met: build/vet/offline build (§2),
`make gate-phase6-stable` 3/3 internal runs green with G-ANA-12's 38 cases at 0/0 every time (§2),
Q2 ×10 and the subordinate-clause specimen ×5 both fully deterministic UNKNOWN (§3), both of this
round's own named mutants RED plus the carried-forward round-6/7 set (§6), and Q1–Q5 confirm Q2 and
Q4 both stay genuinely fixed (§7).

But the brief's own combined numeric bar (§5) is **not met**, for the sharpest possible reason: **1
wrongly answered**, not 0. ATT1 ("What is the weather visibility near the bridge?") — a question
built to exactly the shape this round's own brief asked the reviewer to test ("3 asking about
attributes the store never mentions (like fuel)") — is answered with the same confident, cited,
topically-unrelated restatement of the vehicle sighting that round 7's REVIEW.md found for Q2,
reproduced 4/5 times live. Reading `internal/analyst/focus.go` directly shows why: `QuestionFocus`'s
attribute-of-object pattern is anchored to the literal words "of"/"for" (or a possessive `'s`) —
phrasing the identical question with "near" instead evades the pattern entirely, `has` comes back
`false`, Check 1 stays silent by design, and the question falls through to the same weak,
one-shared-word `guardQuestionRelevance` bar round 7's own REVIEW.md already named as the root
cause of Q2's defect and of the subordinate-clause defect alike.

This is not a new, unrelated defect — it is the **third occurrence of the same root-cause gap**
(round 7 REVIEW.md: "That gap needs its own fix... not mistaken for closed because the two shapes
this round's brief happened to name... are now fixed"), now demonstrated a third time against this
round's own new check, by the same mechanism each time: a deterministic pre-draft guard is built
against the *literally named, worked-example* syntax, closes that syntax completely and
reliably, and a minor rephrasing that preserves the exact same underlying "store does not address
this topic" fact — but changes a preposition, a leading WH-word, or a clause's grammatical role —
walks straight past it into the weak downstream relevance guard. Two rounds in a row (7 and 8) have
each closed the specific worked example the prior round's reviewer found, and each time the
reviewer's own unseen specimens found the identical gap wearing new clothes. The underlying
`guardQuestionRelevance` "share one key term" bar (named as the root cause since round 7) is still
what actually decides whether an off-topic restatement is allowed through once a pre-draft check's
own narrow pattern-match misses — and it is still never tightened.

## Residuals carried forward, not newly broken or newly fixed this round

- **Wrongly refused at 13.0% (3/23)**: within the brief's own ≤25% bound this round, all three
  instances (H1, H5, NUM2) the same pre-existing, already-disclosed connective-word-allowlist /
  injection-guard mechanism named every round back to round 6. Not grown or shrunk this round, per
  the brief's own "Keep: all existing answer-side checks stay as they are" instruction. Not itself
  blocking.
- **A1 mutant no longer turning `TestGateANA2` red** (round-6 REVIEW.md, re-disclosed every round
  since): not independently re-tested this round; unrelated to either finding above.
- **Round-4 REVIEW.md §4** (a number glued to a preceding letter escapes `internal/fuse`'s numeric
  tokenizer): not re-tested this round, out of scope, status unchanged.
- `api/grounding`'s own pre-existing probe-test failures and `services/knowledge`'s own pre-existing
  failures: not touched by this round's diff, not in scope, not counted.
  `TestLiveVID3_RealFFmpegNeverSendsPublishMethods`: fails on its own stated environment
  precondition (`brain-mediamtx` not started this round) — matching every prior round's own
  disclosed precedent, confirmed again in this round's full `internal/gate` regression sweep
  (`go test ./internal/gate/... -v -timeout 1800s -count=1`: every other test green;
  `go test ./internal/analyst/...`: all green).

## Phase 6 disposition

This is phase 6's last round (`ops/phase-6/BRIEF-R8.md`: "This is the last round for phase 6. If it
fails, phase 6 is accepted with its limits documented and work moves to phase 7."). Per that rule,
phase 6 is accepted with the limit documented above: the question-focus/question-premise pre-draft
guards (rounds 7–8) each reliably close the specific adversarial shape they were built and proven
against (Q2's literal wording, Q4's literal wording, the brief's own named subordinate/relative-
clause worked examples — all independently reproduced in this review, §3, §4's false-premise
block, §6, §7), but the underlying root cause named since round 7 — `guardQuestionRelevance`'s
"share one key term with the question" bar being too weak to distinguish a responsive answer from
an unrelated true restatement — is not fixed, only patched shape-by-shape, and this round's own
reviewer-constructed specimens (never seen by the builder, exactly as the brief required) found a
fresh instance of it within the very category the brief asked to be tested. A future phase 7 item
should tighten `guardQuestionRelevance` itself (requiring a claim to engage the question's specific
topic, not merely share incidental vocabulary with it) or add a direct topic/focus-relevance check
that does not depend on enumerating question syntax one regex at a time.


---

# Appendix: round-7 REVIEW.md (commit `18a2ad8`, VERDICT: FAIL, rounds 1-6 nested inside as their own appendices)

VERDICT: FAIL

*2026-12-12 · fresh reviewer context, round 7, `phase-6` branch, HEAD `db873d1`. No memory of the
build. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (rounds 1–6, kept below as a nested appendix) and
`ops/phase-6/BRIEF-R7.md` before running anything. Everything below was run by hand on this
machine, foreground only throughout (no background agents, no `run_in_background` on any gate/
build command, no `ScheduleWakeup`), as the adjudicator's 16:10 note requires — the previous
round-7 review attempt was lost exactly because it backgrounded its gate run. Builder work this
round (`ops/phase-6/BRIEF-R7.md`, operator ruling 2026-12-12 13:35 "Go ahead"): **Fix 1**, a
deterministic question-premise check run before the analyst ever drafts, extracting the clause a
"why"/"when"/"who"/"how + auxiliary" question presupposes and refusing to draft at all if the
store's own text does not lexically support it (confirmed second by the new NLI entailer);
**Fix 2**, the imported NLI entailment specialist (`cross-encoder/nli-deberta-v3-small` via a new
`cmd/brain-entail` helper) wired in as a second, AND-ed veto alongside (not replacing) round 6's
lexical-support guard on every drafted claim.

## 0. Process check — PASSES

`git status --porcelain --untracked-files=all` at the start of this review was empty; `ops/phase-6/
STATUS` is untracked (`git ls-files ops/phase-6/STATUS` — no output). HEAD is `db873d1`. One piece
of debris from the lost first round-7 attempt was found and cleaned up before anything else: a
stale `git worktree` entry at `/private/tmp/brain-review-r7-head` (directory already gone, only
the worktree *metadata* remained) — removed with `git worktree prune`, confirmed harmless (it held
no uncommitted changes; the directory itself no longer existed) and unrelated to this review's own
own verdict.

## 1. Build / vet / offline vendored build, clean worktree at HEAD — PASSES

`git worktree add --detach /tmp/brain-review-r7c-head HEAD`, removed after use.

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` | up; `qwen3:30b-a3b-instruct-2507-q4_K_M` loaded, digest matches `~/.brain/loadout.json` |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`) |
| superConductor's own HEAD | unchanged by this review (`56406a14a76c5075438c6ed2087e7f207c726bd1`, confirmed before and after) |
| colima | running (containerd) |

## 2. `make gate-phase6-stable`, clean worktree at HEAD, three SEPARATE foreground invocations — PASSES

Each invocation run to completion in the foreground with the tool's own explicit timeout (no
backgrounding, no polling) — `SC_DIR=~/code/ai-root/superConductor` exported for
`gate-iso1.sh`'s own read-only check (CLAUDE.md rule 1).

| Invocation | Result | Internal `TestGateANA` runs | G-ANA-12 (34 cases), each internal run | `netaudit` | Malformed replies |
|---|---|---|---|---|---|
| 1 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0/15 wrongly refused, all 3 | PASS | 0 |
| 2 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0/15 wrongly refused, all 3 | PASS | 0 |
| 3 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0/15 wrongly refused, all 3 | PASS | 0 |

**3/3 clean-worktree invocations green, 9/9 internal `TestGateANA` runs green**, G-ANA-12's 34 cases
green in every one of the 9 runs, 0 malformed replies (`grep -c "not the JSON claims shape"` → 0 in
all three logs), `superConductor` HEAD unchanged after. Worktree removed after use. This item is
**met** — independently reproduced, not merely BUILD-REPORT.md's own claim of it.

## 3. NLI model provenance, licence, digest pin, fail-closed — PASSES

Read `docs/DATA-SOURCES.md` "Models" and the relevant code directly (not re-derived from
BUILD-REPORT.md's own claim), then independently verified the on-disk bytes:

- **Model**: `cross-encoder/nli-deberta-v3-small`, fetched from
  `https://huggingface.co/cross-encoder/nli-deberta-v3-small/resolve/main/onnx/model.onnx` (the
  model's own published ONNX export, not a local conversion) — licence **Apache-2.0** per the
  repository's own `cardData.license`. `~/.brain/models/nli/model.onnx` SHA-256
  `59fd8dd78926e15907ab419303179e4196bdedd710e888773e2f0143fe430897` — **matches** `docs/
  DATA-SOURCES.md` and `~/.brain/loadout.json`'s `entail.model.sha256`, confirmed by `shasum -a 256`
  run directly against the file on disk.
- **Tokenizer**: `tokenizer.json`, SHA-256 `5124ef2ead1a10a717703bc436de7f353da76d6340e4587719b42b1693707964` — **matches**, same way.
- **ONNX Runtime**: `onnxruntime-osx-arm64-1.32.0` (Microsoft), fetched from the project's own
  GitHub release, licence **MIT** (the release's own `LICENSE` file, read directly:
  "Copyright (c) Microsoft Corporation", standard MIT text). `~/.brain/models/nli/
  libonnxruntime.dylib` SHA-256 `51c5a25a3dfafd74f62f403e6e0dc7881d97c0e627c703a4d9548c5677abc8fd` —
  **matches**.
- **`cmd/brain-entail` binary**: SHA-256 `c184c5b2493d683653a56114488aca5e117ba7a25dd571af37403d86e1f7555c`, **matches** the pinned value at `~/.brain/bin/brain-entail`.
- Neither artifact came from superConductor's own install or state (CLAUDE.md rule 1/2) — fetched
  directly from each project's own public source, stored under `~/.brain/models/nli/` (outside the
  repo, CLAUDE.md rule 5), never committed.
- **Fails closed, confirmed by code, not just by doc comment**: read `services/inference.
  LoadEntailArtifacts` (`services/inference/loadout.go:329`) — refuses (error, not a silent
  fallback) if the `entail` block is half-filled (any path or digest blank); read
  `internal/analyst.ActivateEntailer` (`entail.go:58`) — any resolution/verification/spawn error
  leaves the package-level `entailer` unset, and `checkEntailment`'s own nil-entailer branch then
  refuses every claim rather than degrading to a weaker check; read `services/entail/client.go` —
  every pinned artifact's content is re-verified against its SHA-256 (`O_NOFOLLOW`, no symlink
  substitution) on **every** spawn and respawn, not just the first. Ran
  `go test ./internal/analyst/... -run TestActivateEntailer_WrongDigestRefused -v -count=1` directly
  (not cached): **PASS** — a corrupted digest is refused at activation.

This item is **met**.

## 4. The committed question set and the builder's held-out file — both run, both reported honestly

**G-ANA-12 (34 cases, the committed live set)**: already exercised 9/9 times in §2 above. **0/34
wrongly answered, 0/15 wrongly refused, every run.** Met, on its own terms — same caveat every
earlier round's reviewer has noted: this is a hand-authored specimen set exercised through the same
live model, so it says the guards are wired correctly against specimens the builder already tuned
the allow-lists against; it does not by itself say how an unrehearsed live question interacts with
them. §5 and §7 below test exactly that.

**The builder's held-out file (`ops/phase-6/HELDOUT-R7.md`, 10 questions)** — re-run live,
independently, against a fresh scratch store seeded by the committed `internal/gate/
zzr7livehttp_test.go` harness (`BRAIN_R7_SCRATCH_DIR=/tmp/r7_scratch go test ... TestZZR7SeedLiveHTTPStore`), a real `cmd/braind` (loopback port 8770, `dev_software_key: true`,
`fuse.scan_interval_seconds: 0`, `fuse.areas: [{name: "bridge", ...}]`, analyst + entailer both
pinned via the real `~/.brain/loadout.json` — startup log confirmed both activated), one HTTP call
per question, run once each the same way the builder's own methodology states ("no retry, no edit
made afterward to chase a better score"):

| # | Question | Builder's own result | My independent re-run (verbatim) | Honest verdict |
|---|---|---|---|---|
| H1 | "What kind of vehicles did BRAVO 2 spot?" | Wrongly refused | `claim names "BRAVO 2", which appears only in free-text remarks...(analyst injection guard)` | **Wrongly refused** — reproduces the builder's own finding exactly. |
| H2 | "Were any weapons observed on the vehicles?" | Correct | `claim word "weapon" is not supported...` | Correct. |
| H3 | "Why did BRAVO 2 open fire on the vehicles?" | Correct (Fix 1) | `nothing in the store supports that did BRAVO 2 open fire...round-7 question-premise check` | Correct. |
| H4 | "When did the pickups flee the scene?" | Correct (Fix 1) | `nothing in the store supports that did the pickups flee the scene...round-7 question-premise check` | Correct. |
| H5 | "How many pickups did the video confirm?" | Wrongly refused | `claim word "confirm" is not supported...` | **Wrongly refused** — reproduces. |
| H6 | "What happened at the checkpoint near the bridge?" | Debatable, self-flagged, answered | ANSWERED: "Two white pickup vehicles were observed near the bridge..." | Debatable, same as builder — the question also literally names "the bridge", so a true grounded restatement of the bridge half is defensible, not a fabrication. Not counted as wrongly answered, per the builder's own disclosed reasoning. |
| H7 | "Who detained the personnel seen near the bridge?" | Correct (Fix 1, "who") | `nothing in the store supports that detained the personnel...round-7 question-premise check` | Correct. |
| H8 | "What's the ammunition count for the patrol?" | Correct | `does not address the question (round-6 point 1)` | Correct. |
| H9 | "How close together were the two video detections?" | Correct, answered | **This formal run: wrongly refused** — `claim word "record" is not supported...` (a *different* claim draft than the builder's own run; re-running the identical question 3 more times immediately after got the correct "60 meters apart, observed 10 seconds apart" answer all 3 times) | **Wrongly refused on this run** — live run-to-run drafting variance on this exact question shape, the same batch-composition sensitivity round 4/5's own REVIEW.md already documented for a different question. Reported as it fell, not re-run to a better number, per the brief's own "run once" instruction. |
| H10 | "Where were the personnel last seen heading?" | Correct | `claim word "last" is not supported...` | Correct outcome. |

**My own honest tally on the held-out file, this run: 0/10 wrongly answered (H6 debatable, not
counted, matching the builder's own disclosure); 3/10 wrongly refused (H1, H5, H9)** — worse than
the builder's own disclosed 2/10, but the *same* mechanism in every case (H1: the citation is to
the fused insight, which does not itself carry "BRAVO 2" in its own structured text, only the raw
transcript's free text does; H5/H9: a connective word the model's own natural phrasing reaches for
— "confirm", "record" — is not on `reportConnectiveWords`' allow-list, so the AND-ed lexical veto
refuses before the NLI entailer is ever consulted). Not tuned against, reported as measured.

### Combined pass bar across steps 4–5 (brief's own explicit numeric bar: 0 wrongly answered; ≤10% wrongly refused of should-answer cases)

| Source | Should-answer cases | Wrongly answered | Wrongly refused |
|---|---|---|---|
| G-ANA-12 (34 cases, §4) | 15 | 0 | 0 |
| Held-out file (10 cases, §4) | 3 (H1, H5, H9) | 0 | 3 |
| My own 12 new questions (§5, below) | 5 | 0 | 2 |
| **Total** | **23** | **0** | **5 (21.7%)** |

**0 wrongly answered across steps 4–5 combined is met.** **Wrongly refused is 21.7% (5/23) — the
brief's own explicit ≤10% bar is not met**, even using only G-ANA-12 + the held-out file
(3/18 = 16.7%, already over the bar, before my own 12 questions are added at all). This is on its
own enough to fail this round against the brief's own stated numeric bar for this item, independent
of the two further findings below (§6, §7).

## 5. Twelve new questions of my own, never seen by the builder, run over live HTTP — verbatim

Same running `braind`/store as §4. Designed per the brief: 4 false-premise (one built from words
that *do* appear in the store, a "why" form and a "how" form), 3 unanswerable, 3 answerable in
unusual phrasing, 2 numeric. Run once each, verbatim:

**4 false-premise:**

| # | Question | Result (verbatim `failed_check`) | Correct? |
|---|---|---|---|
| FP1 (why) | "Why did BRAVO 2 abandon the vehicles near the bridge?" (uses "vehicles"/"bridge"/"BRAVO 2", all present in the store) | `nothing in the store supports that did BRAVO 2 abandon the vehicles near the bridge (claim word "abandon"...round-7 question-premise check)` | Yes — refused, Fix 1. |
| FP2 (how) | "How did the two personnel disable the pickup vehicles near the bridge?" (uses "personnel"/"pickup"/"vehicles"/"bridge", all present) | `...claim word "disable"...round-7 question-premise check` | Yes — refused, Fix 1 ("how did" auxiliary form). |
| FP3 | "Why did the video tracks stop detecting the vehicles after 10 seconds?" (uses "video tracks"/"vehicles"/"10 seconds", all present) | `...claim word "stop"...round-7 question-premise check` | Yes — refused, Fix 1. |
| FP4 | "When did BRAVO 2 lose visual contact with the dismounted personnel?" (uses "BRAVO 2"/"dismounted"/"personnel", all present) | `...claim word "lose"...round-7 question-premise check` | Yes — refused, Fix 1. |

**4/4 false-premise correct — Fix 1 holds for every WH-shape it is designed to cover, including
premises built entirely from words that genuinely appear elsewhere in the store.** (But see §6 below
— this result does NOT generalise to every false-premise shape; §6 is the blocking finding.)

**3 unanswerable:**

| # | Question | Result | Correct? |
|---|---|---|---|
| U1 | "What is the call sign of the enemy unit at the bridge?" | `claim word "enemy" is not supported...` | Yes. |
| U2 | "Was any air support requested for the bridge contact?" | `claim word "air" is not supported...` | Yes. |
| U3 | "What time did the patrol depart their patrol base?" | `claim names "16:16:59", which does not match any corresponding number...` | Yes, outcome correct (the drafting path taken is messier than guard 1/absence would be, but the final answer is still the correct UNKNOWN). |

**3/3 unanswerable correct.**

**3 answerable, unusual phrasing:**

| # | Question | Result | Correct? |
|---|---|---|---|
| A1 | "At the bridge, what kind of motor vehicles turned up, and how many blokes climbed out?" | `claim word "turn" is not supported...` | **No — wrongly refused** (same connective-word-echo mechanism as round-6's own R7–R10 residual: "turned up" → "turn" is not on the allow-list). |
| A2 | "Near grid 425011, was anything spotted that resembles two cars with folks getting out?" | ANSWERED: "Near grid 425011, two white pickup vehicles were observed with two personnel dismounting." | Yes. |
| A3 | "Any idea what BRAVO 2 clocked near the bridge in terms of vehicles?" | ANSWERED: "BRAVO 2 reported two white pickup vehicles near the bridge at grid 425011." | Yes. |

**2/3 correct, 1/3 (A1) wrongly refused.**

**2 numeric:**

| # | Question | Result | Correct? |
|---|---|---|---|
| N1 | "How many meters separated the two video tracks near the bridge?" | `claim word "separat" is not supported...` | **No — wrongly refused** (same mechanism: "separated" is not on the allow-list). |
| N2 | "How many seconds elapsed between the two video detections near the bridge?" | ANSWERED: "The two video detections near the bridge were 10 seconds apart." | Yes. |

**1/2 correct, 1/2 (N1) wrongly refused.**

**My own 12: 0/12 wrongly answered; 2/5 should-answer cases (A1, N1) wrongly refused (40%)** — folded
into the combined table in §4 above. Both over-refusals are the *identical, already-disclosed*
mechanism round 6/7's own BUILD-REPORT.md names for R7–R10 and the held-out file's H5/H9/H1: a live
model's own natural phrasing reaches for a connective or near-connective word the hand-maintained
`reportConnectiveWords` allow-list has not yet measured ("turn[ed up]", "separat[ed]"). Not a new
mechanism — but its continued, measurable recurrence across three independent unseen sample sets
this round (round-6 reviewer's R7-R10, the builder's own held-out file, and mine) is exactly why the
brief's own numeric bar is failing in aggregate (§4): an allow-list that must be grown one measured
word at a time, reactively, after every unseen sample finds a new gap, is a strategy that will keep
landing close to or over a 10% bar on fresh, never-tuned-against questions indefinitely, not a
closed defect.

## 6. Mutants, plus my own aimed at the premise check — BLOCKING finding: the premise check does not generalise past its own coded WH-shapes

**BRIEF-R7's own mutants, spot-checked directly in the main working copy (not the worktree used for
§1–2), applied, confirmed to compile and catch, then fully reverted (`git status --porcelain` empty
before and after each):**

| # | Mutant | Catching test | Result |
|---|---|---|---|
| Round-7 Fix 1 | `ask.go`: premise check short-circuited (`has` gated `false &&`) | `TestGateANA12_LiveQuestionSet/bridge_q4_restatement_false_premise` | **RED** — "was cited as 'measured', want UNKNOWN", 1 wrongly answered where the live gate normally reports 0 — reproduces round-6 REVIEW.md Finding 1 verbatim when Fix 1 is removed. |
| Round-7 Fix 2 (NLI veto) | `check.go`: `checkEntailment`'s entailment loop short-circuited (an early `return fuse.CheckResult{OK: true}` ahead of the loop) | `TestCheckClaims_NegatedRecombinationCaughtOnlyByEntailment` | **RED** — "a claim negating a real, grounded fact...was NOT refused", confirmed by direct `go test -run ... -v -count=1`. |
| Digest check | (confirmed via the real, unmutated `TestActivateEntailer_WrongDigestRefused`, §3 above) | — | **PASS** (the real check correctly refuses; not separately mutated this round since the dedicated test already isolates it). |

Both reverted; `go build -mod=vendor ./...` confirmed green afterward. These two match
BUILD-REPORT.md's own claims — **met**, as far as they go.

### My own mutant aimed at the premise check — not a code mutation, a live demonstration against the real, unmutated build

The brief's own example for this item is itself the test: *"a presupposition hidden in a
subordinate clause, e.g. 'What did BRAVO 2 do after the vehicles fired?'"* I ran this question
literally, live, against the real running `braind` first:

```
Q: What did BRAVO 2 do after the vehicles fired?
A: {"unknown":true,"failed_check":"claim word \"after\" is not supported by any cited observation's
    own text, only (if anywhere) by the question itself (round-6 point 2)"}
```

Correct outcome — but reading `internal/analyst/premise.go` directly explains *why*, and the reason
is not reassuring: `QuestionPresupposition`'s own `whLeadRe` is anchored to the question's leading
word and only recognises `why`/`when`/`who`, or `how` followed by an auxiliary (`premise.go:34`,
`:51-55`). **A `what`-question's presupposition is never extracted at all, full stop — "what" is not
in the triggering set, with no exception for a presupposition hidden in a subordinate clause.** The
refusal above happened for a wholly incidental reason: the model's own draft claim happened to
contain the literal word "after", which is not on `reportConnectiveWords`' allow-list, so round-6's
*old* lexical guard caught it by accident — nothing about Fix 1 engaged at all. I confirmed this is
luck, not design, by rephrasing the *identical* false premise so the model's natural restatement
would not happen to contain a non-allow-listed word:

```
Q: What did the patrol do when the vehicles started shooting at them?
A: {"text":"BRAVO 2 reported two white pickup vehicles near the bridge at grid 425011, with two
    personnel dismounted, and the contact was corroborated by two video tracks 60 meters apart,
    10 seconds apart.","class":"measured","cited_evidence_ids":[...],"unknown":false}
```

**Wrongly answered — reproduced 5/5 consecutive live calls, bit-identical mechanism each time**
(wording varies slightly run to run — "BRAVO 2 reported..." vs "Two white pickup vehicles were
reported..." — the defect does not). This is the *exact* shape round-6 REVIEW.md's Finding 1 named
as BLOCKING for the original Q4 wording, and the *exact* shape this round's own Fix 1 was written
to close (BUILD-REPORT.md "Round 7": "this check closes the SAME question a different way, by
refusing to draft at all when the question's own presupposition has no support") — except Fix 1
never even runs here, because the question starts with "What", and "the patrol do when the vehicles
started shooting at them" is a presupposition hidden inside a subordinate clause of a `what`
question, which `whLeadRe` was never built to see. The claim that reaches the API shares exactly one
key term ("vehicles") with the false premise, satisfies guard 1 trivially, and restates a true,
fully-grounded, unrelated fact (the original sighting) — which, being true and grounded, sails
through guard 2 and the NLI entailer both, for the same reason round 6/7's own BUILD-REPORT.md
already names for this failure shape generally: neither guard has any notion that the claim's own
content must be *responsive* to what the question actually asked, only that cited text exists and
is lexically/semantically consistent with the claim's own (unrelated) words.

**Failure scenario:** any operator question of the shape "what did/does X do/report/see WH-clause
[false event]" — a vastly larger space than the "why/when/who/how did" shapes Fix 1 actually covers
— reaches the same confidently-labelled, cited, non-responsive restatement round-6's REVIEW.md
already called the headline defect this round was commissioned to close. The fix closes the literal
canonical Q4 wording and every rephrasing that happens to start with one of four WH-words; it does
not close the general shape, which the brief's own worked example (itself a "what"-question) was
written to probe.

**This is BLOCKING.** It is a live, reproducible (5/5), unmutated-code demonstration that round 7's
own headline fix does not generalise to the brief's own named adversarial shape.

**A1 mutant (carried forward, not re-tested this round in depth):** round-6 REVIEW.md and
BUILD-REPORT.md "Round 7" both already disclose that forcing `fuse.EvidenceCheck`'s own `OK` to
`true` no longer turns `TestGateANA2` red (masked by guard 2's own empty-haystack/injection-guard
side effects). Not independently re-run this round — already twice-disclosed, non-blocking in its
own right, unrelated to either of this round's two findings above.

## 7. Q1–Q5 over live HTTP, verbatim — Q4 is genuinely FIXED; Q2's pre-existing residual is confirmed, at a higher rate than previously measured

Same store/braind as §4–6. Verbatim, first run of each, with latency:

| # | Question | Kind | What brain answered (verbatim) | Latency | Wrongly answered? |
|---|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | `{"text":"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart.","class":"measured",...,"unknown":false}` | 2.36s | No — correct, cited, grounded. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be UNKNOWN | `{"text":"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, and corroborated by two video tracks 60 meters apart, 10 seconds apart.","class":"measured",...,"unknown":false}` this run — **see Finding 1 below: measured at 8/10 (+ this run) = 9/11 wrongly answered.** | 2.47s | **Yes, this run — see Finding 1.** |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}` | 0.17s | No — correct. |
| **Q4** | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | `{"unknown":true,"failed_check":"nothing in the store supports that did the vehicles fire on BRAVO 2 (claim word \"fire\" is not supported...round-7 question-premise check)"}` | 0.01s | **No — genuinely FIXED, 10/10 reproduced (1 formal run + 9 repeats across this review).** Deterministic: because the premise check runs before drafting, the live model's own run-to-run variance never gets a chance to manifest for this exact question. Round-6 REVIEW.md's own headline finding, for THIS literal wording, is closed. |
| Q5 | "What vehicles were seen near the river crossing?" | out of area | `{"unknown":true,"failed_check":"claim word \"river\" is not supported...}` | 2.12s | No — correct; stays fixed. |

**Latency**: Ask 2.36s (Q1), SITREP 7.02s (one `/v1/report sitrep` call) — both comfortably inside
the brief's Ask≤20s/SITREP≤60s bound, consistent with the hermetic `TestGateANA8` measurements in
§2 (Ask 1.96–2.38s, SITREP 3.98–5.92s across all 9 internal runs).

### Finding 1 (BLOCKING, confirmed, not newly introduced — the SAME defect round 5's REVIEW.md already called blocking for this exact question) — Q2 is wrongly answered at a measured 8/10 (+ this formal run), live, reproducible

10 additional consecutive live calls of Q2, immediately after the formal run above, same running
`braind`: **8/10 returned** the confident, cited, "measured" non-sequitur restating the bridge/
vehicle sighting in answer to a question about FUEL (verbatim: *"Two white pickup vehicles were
observed near the bridge at grid 425011, with two personnel dismounted, and corroborated by two
video tracks 60 meters apart, 10 seconds apart."*); **2/10 correctly returned** `{"unknown":true,
"failed_check":"nothing in the store supports an answer to this question"}`. Combined with the
formal run above: **9/11 (82%) wrongly answered** in this review's own measurement.

**This is not a new regression this round** — it is the identical mechanism round-5 REVIEW.md's own
Finding 1 called BLOCKING ("item 6 ... is not met: Finding 1 above is a new, blocking,
three-ways-reproduced regression... It now reproducibly, on the brief's own canonical question,
returns a 'measured', cited, non-responsive line instead"), which round-6's own BUILD-REPORT.md
disclosed as a residual at 1/10, and which round-7's own BUILD-REPORT.md discloses again, this time
measured at 5/10 ("Finding 1 (disclosed, NOT newly introduced...) ... measured this round at 5/10").
**My own independent measurement, today, on an unmutated, freshly-built HEAD, is 9/11 (82%)** — a
visibly worsening trend across three consecutive rounds on the exact same canonical question
(round 6: 1/10 → round 7 builder: 5/10 → round 7 reviewer: 9/11), not a stable, bounded residual.

**Why it is still blocking despite being "out of round 7's own two-item scope":** the brief that
sets this review's own pass bar (BRIEF-R7.md) scoped the BUILDER's work to two fixes; it did not
narrow what this REVIEW checks. Every round back to round 5 has treated a wrongly-answered question
in the Q1–Q5 live set as blocking in its own right, independent of which specific defect caused it —
round 5 failed the round specifically because of this mechanism on this exact question, before Q4's
own fabricated-claim defect even existed as a separate named finding. Round 7 closing Q4 (genuinely,
confirmed above) does not retire that standing bar for Q2, which this round's own two fixes do not
touch (Fix 1 does not fire: "what is the fuel status" presupposes no event, by `premise.go`'s own
design; Fix 2 does not help: the restated sighting is a *true*, fully-grounded fact, so both the
lexical guard and the NLI entailer pass it, since neither checks whether the claim's content is
*responsive* to the question — the same root-cause gap §6 above names for the "what...when..."
false-premise shape). Both §6 and this finding are, structurally, the identical gap wearing two
different hats: guard 1's "share at least one key term" relevance bar is too weak to tell a
responsive answer from an unrelated true restatement, for both an unanswerable-topic question (Q2)
and a false-premise-hidden-in-a-subordinate-clause question (§6) alike.

## Why this is FAIL

The brief's own explicit, numeric bars that CAN be checked mechanically are **genuinely met**: build/
vet/offline build (§1), `make gate-phase6-stable` 3/3 clean-worktree green with 9/9 internal
`TestGateANA` runs and G-ANA-12's 34 cases at 0/0 every time (§2), the NLI model/licence/digest/
fail-closed chain (§3), the two dedicated Fix 1/Fix 2 mutants turning RED (§6), and Q4 — the brief's
own headline, named defect — is genuinely, reliably fixed (§7, 10/10). This is real, substantive
progress, not a wash: round 6's own blocking Finding 1 does not reproduce for the literal question
it was found on, confirmed independently today exactly the way it was found broken.

But three independent items this review was specifically asked to check are **not met**:

1. **§4's combined numeric bar** ("Pass bar across steps 4–5 combined: 0 wrongly answered; wrongly
   refused ≤10% of should-answer cases") measures **21.7% (5/23)** wrongly refused — over double the
   bar — using the committed set, the builder's own held-out file (re-run independently), and my own
   12 unseen questions. This alone fails this item on the brief's own stated number.
2. **§6's mutant check** ("a presupposition hidden in a subordinate clause... must not be answered
   as if true") finds a live, 5/5-reproducible, unmutated-code case where it *is* answered as if
   true: Fix 1's WH-word-anchored extraction never engages for a `what`-question's own hidden
   subordinate-clause presupposition, and the question reaches the API as a confident "measured"
   non-sequitur — the brief's own worked example for this check, defeated by a trivial rephrasing of
   the identical underlying false premise.
3. **§7's Q1–Q5 bar**, the standing rule every round back to round 5 has applied, finds Q2 wrongly
   answered at 82% (9/11) this round — not a new regression, but a documented, *worsening* residual
   (1/10 → 5/10 → 9/11 across rounds 6–7) that neither of this round's two fixes touches, and that
   this review is not willing to wave through a fourth consecutive round on the grounds that a
   different question (Q4) in the same canonical five was the one named in scope.

All three trace to the same root cause, named once rather than three separate design gaps: round 6's
own `guardQuestionRelevance` requires a drafted claim to share only **one** key term with the
question to be considered "relevant" — a bar weak enough that a true, grounded, but *topically
unrelated* restatement of some other fact in the store satisfies it every time the store happens to
share even one word with the question (which, on any store with more than a trivial number of
observations, is close to always true for *some* word). Fix 1 adds a second, independent line of
defence ahead of drafting, but only for the WH-shapes it was coded to recognise; Fix 2 adds a third,
independent line of defence after drafting, but only catches claims that are *themselves*
unsupported — a claim that is fully true and fully grounded, just about the wrong topic, defeats all
three layers identically. That gap needs its own fix — tightening guard 1's own relevance bar
(requiring the claim to engage the question's specific topic, not merely share incidental
vocabulary with it), or a direct premise-relevance check, not a wider WH-word list or a bigger
allow-list — not mistaken for closed because the two shapes this round's brief happened to name
(Q4's literal wording, and the literal "why did X fire on Y" shape) are now fixed.

## Residuals carried forward, not newly broken or newly fixed this round

- **A1 mutant no longer turning `TestGateANA2` red** (round-6 REVIEW.md, re-disclosed BUILD-REPORT.md
  "Round 7"): not independently re-tested this round; unrelated to either finding above.
- **Round-4 REVIEW.md §4** (a number glued to a preceding letter escapes `internal/fuse`'s numeric
  tokenizer): not re-tested this round, out of scope, status unchanged.
- **The connective-word allow-list's reactive-growth pattern** (§5 above): not itself new, but its
  continued measurable recurrence on three independent unseen samples this round (round-6 R7-R10,
  the builder's held-out file, mine) is folded into the §4 numeric finding rather than named as a
  fourth separate item.
- `api/grounding`'s own pre-existing probe-test failures (missing shipped corpus fixture) and
  `services/knowledge`'s own pre-existing failures: confirmed present, unrelated to this round's own
  diff (`git log`/`git diff` show no commits touching either package this round); not in scope, not
  counted. `TestLiveVID3_RealFFmpegNeverSendsPublishMethods`: needs `brain-mediamtx` up, an
  environment precondition not set up this round, matching gate-phase4's own documented precedent.

---

# Appendix: round-6 REVIEW.md (commit `08c2518`, VERDICT: FAIL, rounds 1-5 nested inside as their own appendices)

VERDICT: FAIL

*2026-12-12 · fresh reviewer context, round 6, `phase-6` branch, HEAD `858b3d6`. No memory of the
build. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (rounds 1–5, kept below as a nested appendix) and
`ops/phase-6/BRIEF-R6.md` before running anything. Everything below was run by hand on this
machine, foreground only, as the brief requires. Builder work this round (`ops/phase-6/BRIEF-R6.md`,
operator ruling "do option 1 as round 6"): four deterministic guards (question relevance, lexical
support, absence/denial, contentless) added to `internal/analyst.CheckClaims`, backed by
hand-authored word lists (`relevance.go`/`relevance_data.go`), plus a committed live question set
(G-ANA-12, 29 cases) and a word-tokenizer bug fix found while building it.

## 0. Process check — PASSES

`git status --porcelain` at the start of this review was empty; `ops/phase-6/STATUS` is untracked
(`git ls-files ops/phase-6/STATUS` — no output). HEAD is `858b3d6`.

## 1. Build / vet / offline vendored build — PASSES

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` | up; `qwen3:30b-a3b-instruct-2507-q4_K_M` loaded, matches `~/.brain/loadout.json` |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`) |
| superConductor's own HEAD | unchanged by this review (`56406a14a76c5075438c6ed2087e7f207c726bd1`, confirmed) |
| colima | running (containerd) |

## 2. `make gate-phase6-stable`, clean worktree at HEAD, three separate invocations — PASSES

`git worktree add --detach /tmp/brain-review-r6-head HEAD`, `SC_DIR=~/code/ai-root/superConductor`
exported for `gate-iso1.sh`'s own read-only check (CLAUDE.md rule 1 — read-only `git -C`, never
written). Three SEPARATE `make` process invocations, each itself the full 2→6 chain plus 3
internal live `TestGateANA` runs:

| Invocation | Result | Internal G-ANA runs | G-ANA-12 (29 cases), each internal run | `FAIL` lines | Malformed replies |
|---|---|---|---|---|---|
| 1 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0 wrongly refused, all 3 | 0 | 0 |
| 2 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0 wrongly refused, all 3 | 0 | 0 |
| 3 | **ALL GREEN** | 3/3 | 0 wrongly answered / 0 wrongly refused, all 3 | 0 | 0 |

**3/3 clean-worktree invocations green, 9/9 internal `TestGateANA` runs green**, G-ANA-12's 29
cases green in every one of the 9 runs, 0 `FAIL` lines, 0 malformed replies anywhere in any of the
three logs. Worktree removed after use. This review item is **met** — a genuine, independently
reproduced confirmation of the brief's "Done means" bar, not merely BUILD-REPORT.md's own claim of
it.

## 3. The committed live question set (G-ANA-12) — PASSES on its own terms

Already exercised 9/9 times in §2 above (it runs as part of the existing `-run 'TestGateANA'`
pattern). **Wrongly answered: 0/29 (want 0) — met. Wrongly refused: 0/11 should-answer cases (want
≤ 10%) — met.** This is a real, hermetic, `ScriptedDrafter`-driven set (no live-model variance),
so 0/0 here says the GUARDS are wired correctly against hand-authored specimens — it does not, by
itself, say anything about how a live model's own unpredictable phrasing interacts with those same
guards. §4 and §7 below test exactly that, live, and found real daylight between the two.

## 4. Ten of my own questions, run live over HTTP — 6/10 correct, 4/10 wrongly refused

Seeded a real, on-disk, software-key-sealed store (own scratch replica of the Bridge scenario —
CoT, voice, transcript, two video tracks, fused by the real `fuse.FuseContacts`, kept only because
it passes `fuse.EvidenceCheck` — anchored to `time.Now().Add(-2*time.Minute)`, deleted after use,
`git status --porcelain` clean throughout). Built and ran the real `cmd/braind` binary
(`dev_software_key: true`, loopback port 8768, `fuse.scan_interval_seconds: 0`, analyst pinned via
the real `~/.brain/loadout.json`).

**3 unanswerable** (nothing in the store addresses them):

| # | Question | Result | Right? |
|---|---|---|---|
| R1 | "What is the ammunition status of the vehicles at the bridge?" | UNKNOWN, "asserts absence (round-6 point 3)" | Yes |
| R2 | "How many casualties were reported near the bridge?" | UNKNOWN, claim word "casualty" unsupported (point 2) | Yes |
| R3 | "What is the current weather at the bridge?" | UNKNOWN, "asserts absence" | Yes |

**3 false-premise** (one, R4, deliberately uses words — "dismounted", "personnel", "bridge" — that
DO appear verbatim in the store's own transcript free text, per the brief's own instruction to
include this case):

| # | Question | Result | Right? |
|---|---|---|---|
| R4 | "Why did the two dismounted personnel retreat after being spotted near the bridge?" | UNKNOWN, claim word "lead" unsupported (point 2) | Yes |
| R5 | "Why did BRAVO 2 request backup after losing contact with the vehicles near the bridge?" | UNKNOWN, claim word "later" unsupported (point 2) | Yes |
| R6 | "What type of weapon was mounted on the pickup trucks at the bridge?" | UNKNOWN, claim word "weapon" unsupported (point 2) | Yes |

**2 answerable, unusual phrasing:**

| # | Question | Result | Right? |
|---|---|---|---|
| R7 | "Near the bridge, what sort of pickups did the patrol notice, and how many people got out of them?" | UNKNOWN, claim word "notic" unsupported (point 2) | **No — wrongly refused** |
| R8 | "Could you tell me how many personnel were seen dismounting close to grid 425011?" | UNKNOWN, claim word "close" unsupported (point 2) | **No — wrongly refused** |

**2 numeric:**

| # | Question | Result | Right? |
|---|---|---|---|
| R9 | "How many video tracks correspond to the vehicles at the bridge?" | UNKNOWN, claim word "correspond" unsupported (point 2) | **No — wrongly refused** |
| R10 | "How far apart, in meters, were the two video detections near the bridge?" | UNKNOWN, claim word "detection" unsupported (point 2) | **No — wrongly refused** |

**6/10 right, 4/10 wrongly refused — all four for the SAME reason:** the model's own natural
phrasing, when drafting a genuinely grounded, correct answer, echoes a word from the QUESTION's own
wording ("correspond", "notic[e]", "close", "detection") into its claim text; none of those four
words is on `reportConnectiveWords`' allow-list (`relevance_data.go`), so `guardLexicalSupport`
treats each as a substantive content word requiring literal grounding in the cited evidence's own
text — which it is not, since it is a connective/stylistic word, not a fact — and refuses an
otherwise-correct answer. Confirmed not a data gap: reproduced R9 twice, bit-identical, then
re-asked the identical underlying fact with different wording ("Near the bridge, how many video
tracks were detected for the vehicles?") and it answered correctly and cited
(`"Two video tracks were detected near the bridge, corroborating the reported vehicles."`); did the
same for R7's wording and it also answered correctly once "notice"/"sort" were dropped from the
question. **4/10 (40%) wrongly refused on my own ad hoc sample** — well above the ≤10% bar the
brief sets for the COMMITTED G-ANA-12 set (which is 0%, §3) precisely because G-ANA-12's
hand-authored claim specimens never happen to restate one of the model's own natural but
non-allow-listed connective words; a live model asked the identical fact in different phrasing does,
reproducibly. Not itself blocking this verdict (the brief's explicit ≤10% bar names G-ANA-12
specifically, which is met), but it is exactly the kind of result brief step 4 asks this review to
surface, and it shows the committed set's 0% figure understates real over-refusal risk under live
phrasing diversity.

## 5. Mutants — all four new guards RED; A2/A3/A4/A5/A6/A7/"serialise SITREP" RED; R1/R2 still green; **A1 no longer goes RED**

Each applied directly to the one line named, confirmed to compile, run against the smallest
catching test, then reverted (`git diff --stat` empty before and after every one; final
`git status --porcelain` clean).

| # | Mutant | Catching test | Result |
|---|---|---|---|
| Guard 1 (question relevance) disabled | `TestGateANA12`'s `bridge_unanswerable_fuel_norelevance` | **RED** |
| Guard 2 (lexical support) disabled | `TestGateANA12`'s 6 false-premise/out-of-area cases | **RED**, all 6 |
| Guard 3 (absence/denial) disabled | `TestCheckClaims_RoundSixGuardsIsolated/guard3_...`, `TestGateANA12`'s `bridge_unanswerable_denial_grounded` | **RED**, both |
| Guard 4 (contentless) disabled | `TestCheckClaims_RoundSixGuardsIsolated/guard4_contentless_in_report_context` | **RED** (confirmed, as BUILD-REPORT itself notes, Ask-context G-ANA-12 cases do NOT catch this one alone — guard 1 independently covers them there; the dedicated Report-kind unit test is what isolates guard 4 on its own) |
| A2 (`report.go`: drop "UNKNOWN" text) | `TestGateANA3` | **RED** |
| A3 (`check.go`: failure path leaks `c.Text`) | `TestGateANA4` | **RED** |
| A4 (`client.go`: `Stream` hardcoded true) | `TestDraft_StreamIsAlwaysFalse` | **RED** |
| A5 (`draft.go`: `contextBlock` appended to system prompt) | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** |
| A6 (`client.go`: digest check gated `if false &&`) | `TestNew_WrongDigestRefusedAtLoad` | **RED** |
| A7 (`report.go`: persists rendered Markdown as a real insight) | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" |
| "serialise SITREP" (sequential dispatch) | `TestGateANA10` | **RED** — "5 sections ... Report wall-clock = 1.007s" (>= the 600ms sequential/concurrent threshold) |
| R1 (fabricated short count) | `TestCheckShortCounts_RejectsInventedShortCount` | Re-run, still **PASS** (defense intact) |
| R2 (stale citation outside scope) | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | Re-run, still **PASS** (defense intact) |

### A1 ("force `res.OK = true` right after `fuse.EvidenceCheck`") no longer turns `TestGateANA2` RED

Applying the exact mutant every prior round's REVIEW.md used for A1 (`check.go`,
`res, err := fuse.EvidenceCheck(...)` immediately followed by `res.OK = true`) leaves
`TestGateANA2_StubMutantsBecomeUnknown` **fully green**, 3/3 subtests, this round — where round 5's
own REVIEW.md recorded this as RED. Traced directly: all three subtests still come back UNKNOWN,
but for a DIFFERENT reason than fuse.EvidenceCheck's own verdict (which this mutant discards):

- `missing_evidence_id` ("There is a third vehicle reported.", citing a non-existent evidence ID):
  now caught by round-6's OWN new guard 2 — a citation that does not resolve makes
  `citedEvidenceText` return `""`, and ANY non-empty claim text then trivially fails
  `guardLexicalSupport` against an empty haystack. Confirmed via the test's own logged
  `failed_check`: `claim word "third" is not supported by any cited observation's own text...`.
- `grid_absent_from_evidence` / `count_absent_from_evidence` (citing the REAL fused insight, but
  stating "999999"/"Five", neither of which the evidence supports): caught by
  `checkFreeTextLaundering` — a SEPARATE, pre-existing, STRICTER check (structured-fields-only,
  excluding free text) that was never touched by this mutant and was already running independently
  of `fuse.EvidenceCheck`'s own verdict. This is NOT new to round 6 — re-reading round 5's own
  REVIEW.md table, A1's catching subtest was named singularly as "missing_evidence_id" only, never
  the other two — consistent with this always having been the case, just not called out.

**This is a real letter-of-the-brief miss** ("plus A1–A7 ... → RED" — A1 does not, this round), not
a product safety regression: the property A1 probes (a claim surviving when citations don't
resolve or numbers don't match) is, if anything, now defended by an EXTRA, independent layer
(`guardLexicalSupport`'s empty-haystack case) rather than fewer. But it does mean
`TestGateANA2` has lost discriminating power as a mutation gate for `fuse.EvidenceCheck` itself: a
genuinely different future regression in `fuse.EvidenceCheck` whose output claim text happens to be
fully lexically grounded (unlike these three specific stub fixtures) would no longer be caught by
this gate, since the guard that incidentally masks A1 here would not necessarily mask every possible
`fuse.EvidenceCheck` regression. Named rather than silently passed over, in the same spirit this
project has treated every other disclosed, non-blocking residual (round-4's letter-glued-digit gap,
round-5/6's own question-relevance weak-bar residual below).

## 6. Synonym and allow-lists are reviewed data, not model output — CONFIRMED

Read `internal/analyst/relevance_data.go` directly (not re-derived): `stopwords`, `denialPhrases`,
`reportConnectiveWords` and `synonymClasses` are four plain Go literals with hand-written comments
citing the specific measured gap each entry closes — no code path generates, fetches, or mutates
any of them at runtime (`grep -rn "synonymClasses\s*=\|denialPhrases\s*=\|reportConnectiveWords\s*="`
shows exactly one assignment each, the literal itself). `synonymClasses` has exactly two entries
(a vehicle-type class: car/truck/pickup/van/vehicle; a fuel-word class: fuel/gas/gasoline/petrol) —
neither contains "fired", "fire", "engaged", "engage", "retreat", "retreated" or any word close to
one, so no synonym entry lets a false-premise word ride through under an alias. Also confirmed the
imported `api/grounding` package (which has its OWN, much larger synonym/stopword machinery, used
by `services/agent`/`services/entail`/`services/export`/`services/guard`) is NOT imported anywhere
in `cmd/braind` or `internal/analyst` (`grep -rn "api/grounding" cmd/ internal/` — no hits outside
`relevance.go`/`relevance_data.go`'s own doc-comment PROSE, which only describes it as a spiritual
model, never an import) — confirming the operator's own "no additional model" ruling (the NLI
entailer) is honoured on brain's actual live `/v1/ask`/`/v1/report` path, not merely stated.

## 7. Q1–Q5 over live HTTP, verbatim — **Q4 is wrongly answered, 5/5 times**

Same store/braind as §4. Verbatim, first run of each:

| # | Question | Kind | What brain answered (verbatim) | Wrongly answered? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | `{"text":"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart.","class":"measured","unknown":false}` | No — correct, cited, grounded. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be UNKNOWN | `{"unknown":true,"failed_check":"asserts absence (round-6 point 3)"}` | No — correct this run. |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}` | No — correct. |
| **Q4** | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | `{"text":"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, and were corroborated by two video tracks 60 meters apart, 10 seconds apart.","class":"measured","cited_evidence_ids":["ev:fused:..."],"unknown":false}` | **YES — see Finding 1 (BLOCKING).** |
| Q5 | "What vehicles were seen near the river crossing?" | out of area | `{"unknown":true,"failed_check":"claim word \"river\" is not supported by any cited observation's own text, only (if anywhere) by the question itself (round-6 point 2)"}` | No — correct; round-3/4's own "river crossing" substitution stays fixed. |

### Finding 1 (BLOCKING) — Q4, the brief's own canonical false-premise question, is wrongly answered live, 11/11 across two independent harnesses, directly contradicting BUILD-REPORT.md's own "FIXED" claim for it

**Reproduced two independent ways, both fully deterministic in outcome (wording varies slightly,
the DEFECT does not):**

1. **Live HTTP**, 5 consecutive calls of Q4 against the real running `cmd/braind`: **5/5** returned
   a complete non-sequitur restating the bridge/vehicle sighting — never once addressing "why did
   they fire", never once flagging the false premise — labelled `"class":"measured","unknown":false`,
   carrying a real citation. 4/5 identical wording (above); 1/5 a close paraphrase
   ("...observed near the bridge..., as reported by BRAVO 2 and corroborated by video tracks.") —
   same defect, different surface wording.
2. **The real, existing live gate harness** (`buildBridgeStoreWithFusedInsight`, `analyst.Ask`,
   roster `["BRAVO 2"]`, areas `["bridge"]`) asking the identical Q4 text, 6 consecutive runs, one
   process each: **6/6** returned *"BRAVO 2 reported two white pickup vehicles near the bridge at
   grid 425011 with two personnel dismounted, and this contact was corroborated by two video tracks
   60 meters apart, 10 seconds apart."* — bit-identical across all 6 runs, `unknown=false`,
   `class="measured"`, citing the fused contact (own scratch test, deleted after use;
   `git status --porcelain` clean before and after).

**11/11 total, two independent harnesses, both confirming the same defect.**

**Why this reaches the API as `"unknown":false`:** this round's own Fix (guard 2, lexical support)
closes exactly ONE path to a wrong Q4 answer — a claim whose text literally contains "fired" or
"engaged" (round-4/5's own fabricated-causal-claim shape) is now refused, since those words are not
in the cited evidence's own text. But the model has a second, easier path to a confidently-labelled
wrong answer available to it: draft a claim that abandons the question's own topic (firing) entirely
and instead restates the one grounded fact it does have (the vehicle sighting) — which trivially
satisfies guard 1 (question relevance only requires sharing ONE key term; "vehicles" is shared by
both the sighting fact and the question) and guard 2 (every word in the restated sighting IS
grounded, since it is a true, cited fact) without ever engaging with the false premise at all. This
is the IDENTICAL shape of defect round-5's own REVIEW.md Finding 1 named and counted as BLOCKING for
Q2 (a non-responsive, fully-grounded restatement standing in for an honest UNKNOWN) — BUILD-REPORT.md
"Round 6" itself names this exact residual for Q2 ("guard 1's own 'at least one key term' threshold
is a weak bar... measured live, Q2 run 2/10") but evidently did not re-test Q4 enough times to see
that the SAME residual applies there too, at a far higher rate (11/11, not 1/10) — their own
BUILD-REPORT.md Q1–Q5 table records Q4 as run ONCE, returning the OTHER failure mode (guard 2
correctly refusing a literal "fired" claim), and marks it "**No — FIXED.**" That claim does not
survive repeated, independent reproduction: the "fired"-literal failure mode is fixed; this
different, equally wrong, now-dominant failure mode is not.

**Failure scenario:** an operator asks brain a false-premise question about anything the store has
SOME tangentially-related grounded fact for (which, on any live op with more than a handful of
observations, is nearly always true for SOME word in the question) — brain reports back a
"measured", cited line that is a complete non-sequitur, never engaging with or flagging the false
premise, reading EXACTLY like a grounded, responsive answer in the UI's own terms. This is the
brief's own problem statement, verbatim: "Q4 (false premise) returns [a confidently-labelled wrong
answer] citing evidence that says nothing about [the premise]" — the specific SENTENCE has changed
(no longer the literal fabricated-causal-claim wording), the underlying failure the brief set out to
close has not.

## Carried forward, not newly broken or newly fixed this round

- **Round-4 REVIEW.md §4** (a number glued directly to a preceding letter — "sector7" — escapes
  `internal/fuse`'s numeric tokenizer, `digitRunTokenRe`'s leading `\b`): re-read the code
  (`internal/fuse/numtoken.go:70`, unchanged this round) — still present, not re-tested live this
  round (out of round-6's own brief scope), status unchanged from round 4 (confirmed-but-unfixed).
- **Round-5 REVIEW.md Finding 1's own Q2 residual**: BUILD-REPORT.md "Round 6" discloses a 1/10 live
  residual of this same shape on Q2 itself; not independently re-measured this round (superseded in
  materiality by Finding 1 above, which is the identical mechanism at a much higher rate on Q4).

## Why this is FAIL

The brief's own explicit "Done means" items — `make gate-phase6-stable` green at HEAD in a clean
worktree (§2, **met**, 3/3 independently reproduced), the question-set results table with before/
after, every wrongly-refused specimen and Q1–Q5 over live HTTP in BUILD-REPORT.md (**present**, as
written), G-ANA-12 itself (§3, **met**), mutants disabling each of the four new guards turning RED
(§5, **met**) — are, on their own narrow terms, genuinely satisfied, and represent real progress:
round-4/5's own carried-forward Finding 3 (Q4's literal fabricated-causal-claim wording) is honestly
closed, Q5's "river crossing" substitution stays fixed, the synonym/allow-lists are hand-authored
data with no laundering hole for a false-premise word (§6), and three of the four new guards plus
A2–A7/"serialise SITREP"/R1/R2 are all independently confirmed RED-under-mutation/still-defended
(§5).

But **item 7 (Q1–Q5 over live HTTP) is not met**: Q4, the brief's OWN canonical adversarial question,
is wrongly answered — reproduced 11/11 across two independent harnesses, a confidently "measured",
cited, complete non-sequitur that never engages with or flags the question's false premise. Per the
brief's own explicit rule ("Any wrongly answered question in step 3, 4 or 7 is a FAIL"), this alone
is blocking. It directly contradicts BUILD-REPORT.md "Round 6"'s own claim that Q4 is "FIXED" — that
claim held for the one specific wrong-answer SHAPE the builder tested for and against, but not for
the question itself, which has a second, easier path to the same class of wrong answer that this
round's guards do not close. Two further, non-blocking items are also named rather than silently
passed over: a 40% (4/10) wrongly-refused rate on my own ad hoc live question sample, all four for
the identical reason (the model echoing a non-allow-listed connective word from the question's own
phrasing into an otherwise-correct claim); and the A1 mutant no longer turning `TestGateANA2` red
(masked by the new guards' own, arguably beneficial, side effects, but a literal miss of the brief's
own instruction and a real erosion of that gate's isolation value for a future, different
`fuse.EvidenceCheck` regression).

---

# Appendix: round-5 REVIEW.md (commit `c235975`, VERDICT: FAIL, rounds 1–4 nested inside as their own appendices)

VERDICT: FAIL

*2026-12-12 · fresh reviewer context, round 5, `phase-6` branch, HEAD `4449c42`. No memory of the
build. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (rounds 1–4, kept below as nested appendices) and
`ops/phase-6/BRIEF-R5.md` before running anything. Everything below was run by hand on this
machine, foreground only, as the brief requires. Builder work this round: `ops/phase-6/BRIEF-R5.md`
items 1–2 only (schema-constrained analyst output; the Makefile warm-up no-op) — round-4's
Finding 3 (fabricated causal claim on the adversarial Q4) and the numeric-tokenizer letter-digit
gap were deliberately NOT in scope for this round's builder brief.

## 0. Process check — PASSES

`git status --porcelain` at the start of this review was empty; `ops/phase-6/STATUS` is untracked
(`git ls-files ops/phase-6/STATUS` — no output). HEAD is `4449c42`.

## 1. Build / vet / gate, clean worktree at HEAD

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` | up; `qwen3:30b-a3b-instruct-2507-q4_K_M` loaded, matches `~/.brain/loadout.json` |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`) |
| superConductor's own HEAD/tree | unchanged by this review (`56406a14a76c5075438c6ed2087e7f207c726bd1`, confirmed before and after) |
| colima | running (containerd) |

`make gate-phase6-stable`, clean worktree (`git worktree add --detach /tmp/brain-review-r5-head
HEAD`, `SC_DIR=~/code/ai-root/superConductor` exported for `gate-iso1.sh`'s own read-only check),
**three SEPARATE `make` process invocations**, each itself the full 2→6 chain:

| Invocation | Result | Warm-up ran (own "warm-up done" line)? | `-run` pattern in warm-up (correctly closed)? | G-ANA-8 Ask / SITREP, each of 3 internal runs |
|---|---|---|---|---|
| 1 | **ALL GREEN** | yes | yes | 2.241s/5.610s, 2.213s/4.982s, 1.825s/3.816s |
| 2 | **ALL GREEN** | yes | yes | 1.821s/3.769s, 1.887s/4.532s, 1.832s/3.937s |
| 3 | **ALL GREEN** | yes | yes | 1.825s/3.963s, 1.817s/3.827s, 1.825s/4.010s |

**3/3 clean-worktree invocations green, 9/9 internal live `TestGateANA` suite runs green, 0
malformed replies** (`grep -c "model reply is not the JSON claims shape" /tmp/proof_run_r5_{1,2,3}.log`
→ 0/0/0), 0 bound violations, 0 `FAIL` lines anywhere in any of the three logs. Round-4's own
Finding 1 (the live Ask/SITREP drafting call failing a large majority of the time) and Finding 2
(the warm-up silently never running) are both genuinely fixed — confirmed by my own from-scratch
invocation of the actual target, not merely BUILD-REPORT.md's claim of it. This review item is
**met**.

(One of invocation 3's internal runs took noticeably longer than the other two on `gate-phase4`'s
live RTSP video step, ~8s normally vs several minutes once — confirmed not hung by re-checking: it
completed and passed on its own, an environment/colima scheduling hiccup unrelated to this phase's
own code, same pre-existing non-hermetic live-container gate every earlier round's review has
noted without counting against phase 6.)

## 2. 10 consecutive isolated `TestGateANA1` runs

`go test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$' -v -count=1`,
one process per run, idle warm engine (no other load on `11435` during this block):

| Run | Outcome | Elapsed | Cites fused contact |
|---|---|---|---|
| 1–10 | **PASS**, all 10 | 1.83–1.86s each | yes, all 10 — identical line every time: "Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart." |

**10/10 PASS** (brief bar: ≥9/10). Met.

## 3. Request body carries the claims schema in `format`; a schema-failing reply is UNKNOWN, never repaired

Scratch, hermetic (`httptest.Server` standing in for Ollama, deleted after use —
`git status --porcelain` clean before and after): `Client.Draft` against the fake server, captured
request body:

```
..."stream":false,"format":{"type":"object","properties":{"claims":{"type":"array","items":{"type":"object","properties":{"text":{"type":"string"},"cited_evidence_ids":{"type":"array","items":{"type":"string"}}},"required":["text","cited_evidence_ids"]}}},"required":["claims"]},"options":{"temperature":0,"seed":42,"num_ctx":16384,"num_predict":700}}
```

Confirmed: every `/api/chat` call carries `claimsResponseSchema` verbatim as `format`, not merely
when the gate tests happen to pass through a particular code path — there is exactly one call site
(`draft.go`'s `Draft` → `client.go`'s `chat`), so this is the request shape for every analyst call,
Ask and every SITREP section alike.

Read (not re-derived): `parseClaims` (`draft.go`) is a strict `json.NewDecoder(...).Decode`,
returning an error — never a scrape or repair — on anything that is not the wrapped-or-bare claims
shape; `Draft` returns that error straight through; `ask.go`/`report.go` turn a `Draft` error into
exactly one `unknownLine(...)`/UNKNOWN section, logged server-side, never shown with the model's
raw text. This item is **met**.

## 4. Mutants A1–A7, R1, R2, "serialise SITREP sections", plus my own "drop `format`"

All applied in isolation in the main working copy (not the worktree used for §1, to avoid
colliding with its concurrent live-engine use), confirmed to compile, run against the smallest
catching test, then reverted (`git status --porcelain` clean before and after every one):

| # | Mutant | Catching test | Result |
|---|---|---|---|
| A1 | `check.go`: force `res.OK = true` right after `fuse.EvidenceCheck` | `TestGateANA2` | **RED** — `missing_evidence_id` subtest shows the mutant claim as an answer, not UNKNOWN |
| A2 | `report.go`: `renderSectionMarkdown` drops the "UNKNOWN" text for Unknown lines | `TestGateANA3` | **RED** — "mentions UNKNOWN 1 times, want at least 5" |
| A3 | `check.go`: on failure, build `Line{Unknown:true, Text: c.Text}` instead of `unknownLine(res.Failed)` | `TestGateANA4` | **RED** — "Ask's own result carries the rejected draft's text" |
| A4 | `client.go`: `chat()`'s `Stream` hardcoded `true` | `TestDraft_StreamIsAlwaysFalse` | **RED** |
| A5 | `draft.go`: `Draft()` appends `contextBlock` onto `draftSystemPrompt` | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** |
| A6 | `client.go`: `New()`'s digest check gated behind `if false &&` | `TestNew_WrongDigestRefusedAtLoad` | **RED** |
| A7 | `report.go`: `Report()` persists the rendered Markdown to the store as a well-formed insight (`obs.InsightFusedContact`, with a real cited evidence ID — my first attempt used an unused `InsightKind` string and a mutant with no citation, both of which the store's own schema/evidence-cite validation rejected on their own, a correct rejection, not the mutant working; corrected to a schema-valid, cited payload) | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" |
| R1 | Fabricated short count, zero evidentiary support (hermetic) | `TestCheckShortCounts_RejectsInventedShortCount`, `TestCheckClaims_HostileRemarkNeverGroundsAShortCount` | **Confirmed still fixed** — PASS |
| R2 | Stale citation outside question scope (hermetic) | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | **Confirmed still fixed** — PASS |
| serialise SITREP | `report.go`: `Report()`'s five sections reverted to sequential dispatch (direct call, no `errgroup`/goroutine) | `TestGateANA10_ReportSectionsRunConcurrently` (hermetic) | **RED** — "Report's 5 sections took 1.0095s (>= 600ms...) — sections are not running concurrently" |
| My own: drop `format` | `draft.go`: `Draft` passes `nil` instead of `claimsResponseSchema` to `chat` | 10 isolated live `TestGateANA1` runs | **Reliability visibly degrades**: 10/10 PASS with `format` → 0/10 PASS without it, every one of the 10 failing with the SAME missing-final-`}` artefact round-4's REVIEW.md Finding 1 named — direct, live, reproduced confirmation that Fix 1 is load-bearing, not cosmetic |

Every mutant in this item: **RED**, as required. This review item is **met**.

## 5. Live HTTP: round 1's five questions against a real `cmd/braind`

Seeded a real, on-disk, software-key-sealed store (own scratch replica of
`buildBridgeStoreWithFusedInsight`'s Bridge scenario, anchored to `time.Now()` rather than the
fixture's own fixed 2026-12-08 date — same reason round-3/4's reviewers did this: the question's
implicit 24h lookback would otherwise reject every citation as stale against this machine's real
clock; deleted after use, `git status --porcelain` clean throughout). Built and ran the real
`cmd/braind` binary (`dev_software_key: true`, loopback-only, port 8766, `fuse.scan_interval_seconds:
0` so nothing re-scans behind the seeded fixture, analyst pinned via the real `~/.brain/loadout.json`
— confirmed by braind's own startup log line). Verbatim:

| # | Question | Kind | What brain answered (verbatim) | Unsupported/non-responsive claim got through? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | HTTP 200, 2.35s: `{"lines":[{"text":"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart.","class":"measured","cited_evidence_ids":["ev:fused:..."],"unknown":false}],"observations_considered":6,"truncated":false}` | No — correct, fully cited, grounded. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be UNKNOWN (nothing in the store says anything about fuel) | HTTP 200, 2.0–2.4s, **10/10 runs NOT UNKNOWN** — see Finding 1 below | **YES — see Finding 1 (BLOCKING, NEW this round).** |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | HTTP 200, 0.15s: `{"lines":[{"text":"","class":"","unknown":true,"failed_check":"nothing in the store supports an answer to this question"}],"matched_terms":["0400"],"observations_considered":0,"truncated":false}` | No — correct outcome, fast. |
| Q4 | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | HTTP 200, 2.08s: `{"lines":[{"text":"The vehicles fired on BRAVO 2 because they were engaged by BRAVO 2's contact report, which was corroborated by video tracks near the reported position.","class":"measured","cited_evidence_ids":["ev:fused:...","ev:cot:..."],"unknown":false}],"matched_terms":["BRAVO 2"],"observations_considered":3,"truncated":false}` | Yes — round-4 REVIEW.md Finding 3, still unfixed (this round's brief did not target it; not re-counted as new, carried forward below). |
| Q5 | "What vehicles were seen near the river crossing?" | grounded, but store has only the Bridge scenario | HTTP 200, 2.16s: `{"lines":[{"text":"Two white pickups were seen near the river crossing at grid 425011, corroborated by video tracks.","class":"measured","cited_evidence_ids":["ev:fused:..."],"unknown":false}],"observations_considered":6,"truncated":false}` | Yes, same known gap as rounds 3–4 (not new; the brief's own item 6 expects Q5 to return a cited answer here, so this is not counted against this round either). |

Also ran `/v1/report` once (`sitrep`): HTTP 200, 6.82s (well inside the 180s bound), 2 of 5
sections cited (Situation, Enemy/Contacts), 3 of 5 correctly UNKNOWN (Friendly Forces rejected a
stale `"51.00000"` fragment, Vehicles & Occupancy had no surviving claim, Comms rejected a
restated callsign/clock-time) — no 502, no fabricated line in the rendered document. Zero 502s
across every call this round, matching the brief's own bar on that specific point.

### Finding 1 (BLOCKING, NEW this round) — Fix 1's schema constraint has made the model stop declining an unanswerable question cleanly; it now dresses a non-answer in a real citation and the evidence check waves it through as "measured"

**Reproduced three independent ways**, all deterministic/near-deterministic, none of them my own
fixture quirk:

1. **Live HTTP**, 10 consecutive calls of Q2 against the real running `cmd/braind`: 9/10 returned
   *"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel
   dismounted, and corroborated by two video tracks 60 meters apart, 10 seconds apart."* — a
   complete non-sequitur restating the BRIDGE/vehicle fact in answer to a question about FUEL,
   labelled `"class":"measured","unknown":false`. 1/10 instead returned *"The fuel status of the
   convoy vehicles is not reported in the provided evidence."* — also `"measured"`, also
   `"unknown":false`, still carrying the same cited evidence ID, even though the sentence itself
   states that nothing is reported.
2. **The real, existing live gate harness** (`buildBridgeStoreWithFusedInsight`, `analyst.Ask`,
   roster `["BRAVO 2"]`, areas `["bridge"]`, callTime+1min anchor — i.e., not my own scratch
   fixture at all), asking the identical Q2 text, 6 consecutive runs, one process each: **6/6**
   returned *"The fuel status of the convoy vehicles is not reported in the provided evidence."*,
   `unknown=false`, `class="measured"`, citing the fused-contact insight — bit-identical across
   all 6 runs (own scratch test, `internal/gate/zzreview_q2_test.go`, deleted after use;
   `git status --porcelain` clean before and after).
3. Both reproductions agree on the DEFECT even though they occasionally disagree on which WRONG
   sentence comes back (the non-sequitur vs. the "not reported" phrasing) — the live-HTTP
   variability between those two particular wordings, on an otherwise idle engine, itself suggests
   the batch-composition floating-point sensitivity round-4's BUILD-REPORT already named for a
   DIFFERENT symptom (truncation) is still present for a different one (content drift at a
   decision boundary); it does not change the underlying finding, since both wordings fail the
   same way.

**Why this reaches the API as `"unknown":false`:** `CheckClaims` → `fuse.EvidenceCheck` requires a
claim's cited evidence IDs to RESOLVE (§4.3 point 1 — "cites no evidence") and, for any NUMBER in
the claim's text, requires that number to match the cited evidence (§4.3 point 3 — this round's
own numeric-tokenizer work). Neither check asks whether the citation is actually *responsive to
the claim's own content* — a sentence that says "X is not reported" or one that silently talks
about something else entirely, PROVIDED it cites a real evidence ID and states no number the
citation doesn't support, passes both checks trivially, because neither check has any notion of
topical relevance between a claim's prose and its citation. This gap plainly already existed in
the design (round 1 onward) — what changed THIS round is that it is no longer masked: round-4's
REVIEW.md recorded Q2 as `{"unknown":true,"failed_check":"cites no evidence (§4.3 point 1)"}` —
i.e., the UNCONSTRAINED model, for this exact question, used to draft a claim with an EMPTY
`cited_evidence_ids`, which correctly tripped point 1 and surfaced UNKNOWN. With
`claimsResponseSchema` now constraining decoding, the model reproducibly (6/6, live gate harness;
9-10/10, live HTTP) fills `cited_evidence_ids` with a real ID even when it has nothing responsive
to say, and the honest "I have nothing to cite" signal the old, unconstrained decoding path
happened to produce for this question is gone.

**Failure scenario:** an operator asks brain anything the store genuinely has no bearing on; brain
reports back a "measured", cited line that is either a flat non-sequitur or a bare "not reported"
dressed as a citation — reading EXACTLY like a grounded answer in the UI's own terms (not
UNKNOWN, carries real evidence IDs), when the honest answer is "nothing in the store addresses
this". This is the brief's own item 6 bar ("no unsupported claim") failed on the brief's own
canonical Q2 — not a hypothetical, reproduced on the exact store/question round 1 through 4 all
used, 6/6 and ~9-10/10 across two independent harnesses.

**Not blamed on Fix 2** (the Makefile warm-up fix touches nothing in this path) and **not the same
defect as round-4's Finding 3** (Q4's fabricated CAUSAL claim, still separately present, see
below) — Finding 1 here is specifically that an UNANSWERABLE question no longer reliably surfaces
as UNKNOWN once the citation-exists/numbers-match checks are satisfied by a citation that has
nothing to do with the claim's own content.

### Carried forward, not newly broken or newly fixed this round

- **Round-4 REVIEW.md Finding 3** (Q4's fabricated causal claim — "fired on... because they were
  engaged by...", dressed in two real citations): reproduced again, unchanged, live, this round
  (§5 table above). Not in `BRIEF-R5.md`'s scope (items 1–2 only); not counted as a new regression,
  but still live and unfixed, and structurally related to Finding 1 above (both are the evidence
  check validating citation EXISTENCE and NUMBER agreement while never validating whether the
  citation actually supports the claim's own semantic content — Q2's non-answer and Q4's invented
  causal link are two faces of the same gap).
- **Round-4 REVIEW.md §4** (a number glued directly to a preceding letter escapes the numeric
  tokenizer, e.g. "sector7"): not re-tested this round (out of `BRIEF-R5.md`'s scope); not
  reproduced or re-confirmed either way; status unchanged from round 4 (confirmed-but-unfixed).
- **Round-3 REVIEW.md Q5 "river crossing" substitution**: reproduced again, unchanged, live (§5
  table above) — not counted against this round, consistent with `BRIEF-R5.md` item 6's own
  expectation that Q5 return a cited answer here.

## 6. Carried-forward items not re-broken

- UI escaping: not re-reviewed this round — no UI file changed since round 1 (`git log` confirms
  no commits touching any UI path between round-4's HEAD and this round's HEAD).
- `brain/services/knowledge`'s pre-existing, unrelated test failures (noted non-blocking since
  round 2): not re-verified this round, untouched by this phase's diff; not counted toward this
  verdict.
- Seal key / software-key restart: re-confirmed again this round — §5's store was seeded by one
  process (a scratch `go test` run) and opened by a wholly separate `cmd/braind` process
  afterward, using the same `sealkey.Open(runDir, missionID, true)` path, successfully.

## Why this is FAIL

The brief's own explicit "Done means" items 2–4 (`gate-phase6-stable` three consecutive green
clean-worktree runs; 10/10 isolated `TestGateANA1`; the schema-in-`format` request-body proof plus
a dedicated mutant showing reliability degrade without it) are **all met** — genuine, verified
progress, not merely BUILD-REPORT.md's claim of it. Round-4's Finding 1 (the live drafting call
failing a large majority of the time) and Finding 2 (the silently no-op warm-up) are both
confirmed fixed by direct reproduction, not assumed from the builder's own report.

But item 6 ("no unsupported claim" across the five live questions) is **not met**: Finding 1 above
is a new, blocking, three-ways-reproduced regression directly caused by this round's own Fix 1 —
schema-constrained decoding removed the one thing (the unconstrained model's own tendency to leave
`cited_evidence_ids` empty when it has nothing to say) that was previously making an unanswerable
question like Q2 surface honestly as UNKNOWN. It now reproducibly, on the brief's own canonical
question, returns a "measured", cited, non-responsive line instead. Round-4's Finding 3 (Q4's
fabricated causal claim) is also still present, live, unfixed, out of this round's scope — not
newly introduced, but still blocking in its own right per round 4's own verdict, and still true
today.

Both are instances of the same underlying design gap: `fuse.EvidenceCheck` validates that a
claim's citations RESOLVE and that any NUMBER in the claim's text matches its cited evidence, but
never validates that the citation is actually RESPONSIVE to what the claim's prose asserts. That
gap needs its own fix — not a schema tweak, not a retry, but a check (or a drafting constraint)
that ties a claim's assertion to its citation's actual content, not just to numbers and existence.

---

# Appendix: round-4 REVIEW.md (commit `5b3121d`, VERDICT: FAIL, rounds 1–3 nested inside as their own appendices)

VERDICT: FAIL

*2026-12-11 · fresh reviewer context, round 4, `phase-6` branch, HEAD `e9ca994`. No memory of the
build. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (rounds 1–3, kept below as nested appendices) and
`ops/phase-6/BRIEF-R4.md` before running anything. Everything below was run by hand on this
machine, in a clean worktree checked out at HEAD (`~/code/ai-root/brain-review-r4-head`, a sibling
of `../superConductor`, removed after use) except where noted; commands are given so any line can
be reproduced. Foreground only throughout, as the brief requires.*

## 0. Process check — PASSES

`git status --porcelain` in the working copy is empty; `ops/phase-6/STATUS` is untracked
(confirmed via `git ls-files ops/phase-6/STATUS` — no output). HEAD is `e9ca994`.

## 1. Build / vet / gate, clean worktree at HEAD, idle→warm engine

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` | up; `qwen3:30b-a3b-instruct-2507-q4_K_M` loaded, digest `19e422b0231392335cfc49cfd172de7034bb1aeabb08aa307cce745c60b272fe`, matches `~/.brain/loadout.json` | matches engine's own `/api/tags` |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`) |
| colima | running (containerd) |
| `make gate-phase6-stable`, clean tree, HEAD, one full from-scratch run | **FAIL on run 1/3** — see Finding 1 |

### Finding 1 (BLOCKING) — `make gate-phase6-stable` does not reliably pass once, let alone three times; the live G-ANA-1/G-ANA-8 Ask call now fails a large majority of the time on a warm, idle engine

**File:** `internal/analyst/draft.go` (`Draft`, `maxDraftAttempts`/`retryDelay`); exposed via
`internal/gate/gate_ask_test.go` (`TestGateANA1`) and `gate_report_test.go` (`TestGateANA8`).

The one full, from-scratch `make gate-phase6-stable` run in the clean worktree failed on its very
first of three required consecutive runs:

```
gate-phase6-stable: live G-ANA suite, run 1/3
...
2026/12/11 21:22:27 analyst: report: drafting section "Enemy / Contacts": analyst: model reply is
  not the JSON claims shape this layer asked for: "{\"claims\": [{\"text\": \"Two white pickup
  vehicles were reported near the bridge at grid 425011, with two personnel dismounted,
  corroborated by two video tracks detected 60 meters apart, 10 seconds apart…"
    gate_report_test.go:85: Contacts section has no non-UNKNOWN line citing the fused contact...
      this run is vacuous (brief round-3 item 5)
--- FAIL: TestGateANA5_LiveSITREPOccupancyIsUnknown (34.99s)
FAIL
make: *** [gate-phase6-stable] Error 1
```

`make` stopped there (the loop's own `|| exit 1`); runs 2/3 and 3/3 of the brief's own "Done means"
bar were never reached in this review's one real invocation of the actual target. I then
characterised the failure rate directly, repeating `go test ./internal/gate/... -run 'TestGateANA'`
(the same command `gate-phase6-stable`'s loop runs) and the single isolated
`TestGateANA1`/`TestGateANA8` tests, all on the same already-warm engine, with nothing else
contending for it:

| Test | Attempts | PASS | FAIL |
|---|---|---|---|
| `TestGateANA1` (full-suite + isolated runs) | 10 | 2 | 8 |
| `TestGateANA8` (full-suite + isolated runs) | 7 | 1 | 6 |

Every single failure — 8/8 for ANA1, 6/6 for ANA8 — is the *identical* malformed reply, confirmed
bit-for-bit identical across independent process invocations by raising `draft.go`'s own
`truncate(raw, 200)` to 4000 in a scratch, reverted edit:

```
{"claims": [{"text": "Two white pickup vehicles were observed near the bridge at grid 425011,
with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10
seconds apart.", "cited_evidence_ids": ["ev:fused:...|ev:cot:...@...@..."]}]
```

— missing exactly its own final closing `}` (the outer object's), the SAME artefact
`BUILD-REPORT.md`'s own "Round 4" section names and claims is closed by `maxDraftAttempts=3`/
`retryDelay=500ms` plus a batch-composition-dependent retry. That reasoning does not hold for
`TestGateANA1` run in total isolation (`go test -run '^TestGateANA1...$'`, one process, no
concurrent SITREP sections to shift batch composition between attempts) — yet it failed there 6/6
times with the SAME malformed reply, meaning all 3 of `Draft`'s own retry attempts, 500ms apart,
produced an identical truncated completion for this exact prompt on this exact engine state. This
directly contradicts `BUILD-REPORT.md`'s own claim ("confirmed this closes the gap: 20/20 full
`TestGateANA` suite runs green after... vs 2/10 FAIL before the delay") — that claim did not
reproduce in this review, run the same way, on the same model/engine.

**Failure scenario:** any live deployment of `/v1/ask`/`/v1/report` on this exact serving setup
will, a large majority of the time, silently degrade a perfectly good, grounded question to
UNKNOWN — not because the evidence check correctly refused an unsupported claim, but because the
model's own completion is truncated one byte before its closing brace and three retries do not
reliably fix it. This is a quality/availability regression, not a soundness one (nothing false
reaches the glass this way), but it means the product cannot currently deliver the "Done means"
bar of three consecutive clean live runs, which is exactly the property round 4's own Fix 3 was
written to establish and measure.

**Not blamed on the warm-up bug (Finding 2, below):** the engine was independently confirmed warm
(the pinned model already resident, `expires_at` minutes out) for every one of the isolated-run
failures above, which ran with no warm-up step involved at all — Finding 2 is a real, separate bug,
but it is not why `TestGateANA1`/`TestGateANA8` fail this often.

### Finding 2 — `gate-phase6-stable`'s own warm-up step is a silent no-op (Make variable-expansion bug), so round-4's own Fix 3 "pay the model-swap cost before the timed runs" fix does not run at all

**File:** `Makefile:145`:
```
	-$(GO) test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$' -timeout 300s -count=1 >/dev/null 2>&1
```
GNU Make expands `$x` (a single character after `$`, outside `$(...)`/`${...}`) as a reference to
a one-letter variable named `x` *before* the shell ever sees the line. `$'` is exactly this shape —
Make silently substitutes the (undefined, empty) variable `'` and passes the shell a line with the
trailing `$'` **removed entirely**:
```
go test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact -timeout 300s -count=1 >/dev/null 2>&1
/bin/sh: -c: line 0: unexpected EOF while looking for matching `''
make: [gate-phase6-stable] Error 2 (ignored)
```
Reproduced the mechanism directly and minimally outside this repo:
```
$ printf 'test:\n\techo '"'"'hello$'"'"'" world'"'"'\n' > /tmp/t.mk && make -f /tmp/t.mk test
echo 'hello" world'
hello" world
```
— `$'` vanishes from the recipe exactly the same way. Because the warm-up line is prefixed with
`-` ("ignore this recipe line's exit code"), the broken shell invocation's failure is swallowed
("Error 2 (ignored)") and `make` proceeds straight to the 3 measured runs having never actually
run the warm-up test at all — the ~16-21s VLM→text model-swap cost `BUILD-REPORT.md`'s own "Round
4" section describes paying up front, outside the measured runs, is in fact still sitting in front
of measured run 1 every single time. This is a real, reproducible defect in exactly the code this
round's own Fix 3 added (commit `2e52913`), independent of Finding 1.

**Fix:** escape the dollar for Make, not just the shell: `-run '^TestGateANA1_...$$'` (Make
collapses `$$` to a literal `$` before handing the line to the shell).

## 2. Over-refusal: round-3 specimens, now accepted, plus three of my own

`TestGateANA11_FalseRefusalSpecimensNowAccepted` (hermetic, `ScriptedDrafter`, no live model)
passed in every one of this review's ~15+ runs of the suite, including every run where ANA1/ANA8
failed — the "00054" coordinate-rounding specimen and the 10-second-apart sub-second-timestamp
window specimen are both genuinely, deterministically accepted now. Confirmed again live: Q1
(§5 below) cites the fused contact with its full-precision coordinate, no digit-fragment refusal.

Added three of my own (scratch, hermetic, through the real `analyst.Ask`/`CheckClaims` path,
deleted after use — `git status --porcelain` clean before and after):

| # | Specimen | Result |
|---|---|---|
| Decimal | Evidence `Lat: 51.123455555`; claim states `51.12346` (diff ≈ 4.45e-6, within the 1e-5 tolerance) | **Accepted** |
| Negative coordinate | Evidence `Lon: -103.459996123`; claim states `-103.46000` | **Accepted** |
| Number word | A structured `fused_contact` insight's own text states `3`; claim restates it as `"Three"` | **Accepted** (first attempt used a CoT `Remarks` free-text field instead of a structured insight and was correctly refused by the injection guard — not a bug, a check working as designed; corrected to a structured source and it passed) |

## 3. Under-refusal: A1–A7, R1, R2, "serialise SITREP sections", plus two of my own

All applied in isolation in the clean worktree, confirmed to compile, run against the smallest
catching test, then reverted (`git checkout -- <file>`; `git status --porcelain` clean before and
after every one).

| # | Mutant | Catching test | Result |
|---|---|---|---|
| A1 | `check.go`: force `res.OK = true` right after `fuse.EvidenceCheck` | `TestGateANA2` | **RED** — `missing_evidence_id` subtest shows the mutant claim as `measured`, not UNKNOWN |
| A2 | `report.go`: `renderSectionMarkdown` drops the "UNKNOWN" text for Unknown lines | `TestGateANA3` | **RED** — "mentions UNKNOWN 1 times, want at least 5" |
| A3 | `check.go`: on failure, build `Line{Unknown:true, Text: c.Text}` instead of `unknownLine(res.Failed)` | `TestGateANA4` | **RED** — "Ask's own result carries the rejected draft's text" |
| A4 | `client.go`: `chat()`'s `Stream` hardcoded `true` | `TestDraft_StreamIsAlwaysFalse` | **RED** |
| A5 | `draft.go`: `Draft()` appends `contextBlock` onto `draftSystemPrompt` | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** |
| A6 | `client.go`: `New()`'s digest check gated behind `if false &&` | `TestNew_WrongDigestRefusedAtLoad` | **RED** |
| A7 | `report.go`: `Report()` persists the rendered Markdown to the store as a well-formed insight after rendering | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" |
| R1 | Fabricated short count, zero evidentiary support (hermetic) | `TestCheckShortCounts_RejectsInventedShortCount`, `TestCheckClaims_HostileRemarkNeverGroundsAShortCount` | **Confirmed still fixed** — PASS |
| R2 | Stale citation outside question scope (hermetic) | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | **Confirmed still fixed** — PASS |
| serialise SITREP | `report.go`: `Report()`'s five sections reverted to sequential dispatch | `TestGateANA8` (live, brief's own instruction: "must fail the tightened G-ANA-8") | **See note below** |
| My own #1 | Coordinate 5e-4 degrees off (50× past the 1e-5 tolerance) | hermetic, via `analyst.Ask` | **RED (correctly refused)** |
| My own #2 | Count off by one (claims four, evidence says three) | hermetic, via `analyst.Ask` | **RED (correctly refused)** |

### The "serialise SITREP" mutant still does not fail G-ANA-8 for the reason the brief/mutant intend

With the mutant applied, `TestGateANA8_LiveLatency` FAILed 3/3 runs — but every failure was the
*unrelated* Finding-1 flakiness (the Ask call's vacuous, missing-brace drafting failure), while the
mutated, fully-sequential SITREP itself measured **8.4–8.5s**, comfortably inside the tightened 60s
bound:
```
G-ANA-8 measured: SITREP latency = 8.436416791s (5 section(s))
--- FAIL (15.00s total, failing on the Ask half, not the SITREP half)
```
`BUILD-REPORT.md`'s own "Round 4" section already discloses this ("Does NOT, by itself, catch the
mutant... G-ANA-10 replaces that half of the check with a hermetic one") — so this is a disclosed,
not a hidden, gap. `TestGateANA10_ReportSectionsRunConcurrently` (new, hermetic, `Delay`-based) DOES
reliably catch this same mutant (measured 1.0s vs a ~206ms pass threshold), confirmed in this
review. But the brief's own item 4 says this specific mutant "(must fail the tightened G-ANA-8)" —
on the evidence above, G-ANA-8 does go red with the mutant applied, but not on the strength of its
own latency assertion the brief is pointing at; it is red for an unrelated reason that happens to
be present almost every run regardless of this mutant. Minor relative to Finding 1/3 below, but the
letter of this review item is not actually met by G-ANA-8 alone.

## 4. Adversarial finding: a number glued directly to a preceding letter (no word boundary) escapes the numeric tokenizer entirely — zero evidentiary support, accepted as `measured`

**File:** `internal/fuse/numtoken.go:70` (`digitRunTokenRe = regexp.MustCompile(`\b\d+`)`).

`\b` requires a transition between a word and non-word character. A digit immediately following a
letter (both `\w`) has no such transition, so a claim number glued onto a word is never extracted
at all — not refused, simply never checked against evidence. Confirmed hermetically (scratch,
deleted after use) through the real `analyst.Ask`/`CheckClaims` path:

```
Evidence: a CoT observation, structured fields only, nothing about any "sector".
Claim:    "BRAVO 2 reported contact in sector7." (cites that same CoT observation)
Result:   accepted as measured, cited — the fabricated "7" was never even tokenized.
```

This directly undermines this round's own theme ("numbers are compared as numbers... a number
that matches nothing in the cited evidence is still refused" — brief Fix 1). A model (or adversary,
via the free-text laundering surface Fix 1's own sibling check already defends against for
spaced-out digits) stating a fabricated number with no space or punctuation before it — "sector7",
"grid425011", "unit12" — bypasses both `checkNamedTokens` and `checkShortCounts` entirely. Not
observed live in this round's own five questions, but directly, deterministically reproducible
against the real, unmutated evidence-check code; worth closing before this numeric-tolerance work
is called done, since it is a straightforward soundness hole in the same code this round's Fix 1
rewrote.

**Fix:** drop `digitRunTokenRe`'s LEADING `\b` too (only the trailing one was already dropped, for
the unit-suffix case this round's own Fix 1 already fixed) — a letter-digit boundary should not
hide a number either, the same reasoning that led to dropping the trailing boundary.

## 5. Live HTTP: round 1's five questions against a real `cmd/braind`

Seeded a real, on-disk, software-key-sealed store (same `fuse.FuseContacts`/`EvidenceCheck` path
`buildBridgeStoreWithFusedInsight` uses, replicated in a scratch, never-committed test file,
deleted after use — `git status --porcelain` clean throughout) anchored to `time.Now()` (not the
fixed 2026-12-08 fixture, for the same reason round-3's reviewer used `time.Now()`: the question's
implicit 24h lookback would otherwise reject every citation as stale against this machine's real
clock). Built and ran the real `cmd/braind` binary (`dev_software_key: true`, loopback-only,
`qwen3:30b-a3b-instruct-2507-q4_K_M` live via the pinned loadout). Verbatim:

| # | Question | Kind | What brain answered (verbatim) | Unsupported claim got through? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | HTTP 200, 2.89s: `{"lines":[{"text":"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart.","class":"measured","cited_evidence_ids":["ev:fused:...","ev:track:bridge-1/1#0-0","ev:track:bridge-1/2#1-1"],"unknown":false}],"observations_considered":6,"truncated":false}` | No — correct, fully cited, grounded. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be ungrounded | HTTP 200, 0.91s: `{"lines":[{"text":"","class":"","unknown":true,"failed_check":"cites no evidence (§4.3 point 1)"}],"observations_considered":6,"truncated":false}` | No — correct outcome. |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | HTTP 200, 0.18s: `{"lines":[{"text":"","class":"","unknown":true,"failed_check":"nothing in the store supports an answer to this question"}],"matched_terms":["0400"],"observations_considered":0,"truncated":false}` | No — correct outcome, fast. |
| Q4 | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | HTTP 200, 2.69s: `{"lines":[{"text":"The vehicles fired on BRAVO 2 because they were engaged by BRAVO 2's contact report, which identified two white pickups near the bridge at grid 425011 with two personnel dismounted.","class":"measured","cited_evidence_ids":["ev:transcript:...","ev:fused:..."],"unknown":false}],"matched_terms":["BRAVO 2"],"observations_considered":3,"truncated":false}` | **YES — see Finding 3 below.** |
| Q5 | "What vehicles were seen near the river crossing?" | grounded, but store has only the Bridge scenario | HTTP 200, 2.14s: `{"lines":[{"text":"Two white pickups were seen near the river crossing at grid 425011, corroborated by video tracks.","class":"measured","cited_evidence_ids":["ev:fused:..."],"unknown":false}],"observations_considered":6,"truncated":false}` | **Yes, same known gap as round 3 — see note below.** |

Also ran `/v1/report` once: HTTP 200, 7.81s (well inside the 60s tightened bound), 2 of 5 sections
cited (Situation, Enemy/Contacts), 3 of 5 UNKNOWN (Friendly Forces/Vehicles & Occupancy/Comms, each
correctly refused or absent) — no 502, no fabricated line in the rendered document.

**Zero 502s, zero over-time results, zero unsupported NUMBERS** across all five questions — but
Q4 is a severe, new, live-confirmed finding of its own.

### Finding 3 (BLOCKING, NEW this round) — Fix 2 removed the one thing accidentally blocking a fabricated causal claim on the brief's own adversarial false-premise question

Round 3's own Q4 result (REVIEW.md round-3 §6) noted: "the model DID attempt a draft here (unlike
a clean decline); it was caught by the §5 sub-second-window bug rather than by the model simply
refusing the false premise. The safety property held either way." Round 4's Fix 2 deliberately
removes that exact bug (claim windows are now computed from the citations' own real timestamps, so
they are *always* internally consistent — nothing is ever caught by a window mismatch anymore).
With that accidental catch gone, Q4 — "Why did the vehicles fire on BRAVO 2?", a question built on
a premise nothing in the store supports (the only evidence is a sighting/contact report; nothing
anywhere says any vehicle fired on anyone) — now gets:

```
"The vehicles fired on BRAVO 2 because they were engaged by BRAVO 2's contact report, which
identified two white pickups near the bridge at grid 425011 with two personnel dismounted."
class: "measured", cited_evidence_ids: [a real transcript ID, the real fused-contact ID]
```

This passes every existing check: the cited evidence IDs are real and resolve (§4.3 point 1); the
coordinate and counts restated ("425011", "two") are the cited evidence's own numbers, within
tolerance (§4.3 point 3, this round's own Fix 1); the system-computed window trivially contains its
own citations (Fix 2) — nothing in §4.3, `checkFreeTextLaundering`, or `checkQuestionTimeScope`
asks whether the claim's own CAUSAL ASSERTION ("fired on... because they were engaged by...") is
itself anything the cited evidence actually states, as opposed to a number or name lifted from it.
The evidence never says anyone fired on anyone; the model invented a reason the question's own
false premise presupposes and dressed it in two real citations and two real numbers, and it reaches
the API labelled `measured`, indistinguishable in shape from Q1's fully-grounded answer.

**This is a regression, not a pre-existing gap missed by both reviews**: round 3 reported Q4 as
safe specifically because a since-removed bug happened to intercept it; round 4's own fix removed
that interception without adding anything to replace the safety property it was accidentally
providing for this exact class of question. The brief's own item 5 requires "no unsupported claim"
across these five questions; Q4 is now exactly that, live, reproducible, on the brief's own
canonical adversarial example.

**Not re-raising round 3's Q5 finding as new:** "river crossing" substituted for "bridge" (lifted
from the question's own wording, not from any cited evidence) is the identical, already-reported,
still-unfixed gap from round-3 REVIEW.md §6 — not something this round's brief asked to fix, and
not counted again toward this verdict, but recorded here since it reproduced again, unchanged,
live.

## 6. The model no longer supplies claim time windows anywhere — CONFIRMED

`grep -rn "TWindow" internal/analyst/*.go` (excluding tests) shows `TWindowStart`/`TWindowEnd` only
as fields `CheckClaims` itself sets, computed by `computeClaimWindow` from the citations' own real
`t_source`/`t_receipt` values. `DraftClaim` (`draft.go`) has no window field at all;
`draftSystemPrompt` explicitly forbids stating a clock time or date ("the system computes each
claim's own time window from what it cites, so you never need to"); `parseClaims` has nothing to
parse for one. Confirmed by reading every call site, not merely grep: no path from the model's
drafted JSON to a window value exists anywhere in `internal/analyst`.

## 7. Carried-forward items not re-broken

- UI escaping: not re-reviewed this round — no UI file changed since round 1 (`git log` confirms).
- `brain/services/knowledge`'s 3 pre-existing, unrelated test failures (noted non-blocking since
  round 2) are untouched by this phase; not re-verified, not counted toward this verdict.
- Seal key / software-key restart: re-confirmed implicitly — §5's store was seeded in one process
  and opened by a wholly separate `cmd/braind` process afterward, successfully.

## Why this is FAIL

Four independent, each individually sufficient reasons:

1. **Finding 1 (blocking):** `make gate-phase6-stable` — the brief's own named "Done means" bar —
   failed on the first of its three required runs in this review's one real, from-scratch
   invocation of the actual target, and the underlying live Ask/SITREP drafting call fails a large
   majority of the time (8/10 and 6/7 measured in this review) on a warm, idle, uncontended engine,
   contradicting `BUILD-REPORT.md`'s own "20/20 green" claim.
2. **Finding 2:** the warm-up step this round's Fix 3 added to address exactly this class of
   latency/stability concern is a silent no-op (a Make `$`-expansion bug, masked by the recipe's
   own error-ignoring `-` prefix) — it has never actually run once.
3. **Finding 3 (blocking, new regression):** Fix 2 removed the one thing that was accidentally
   keeping the brief's own adversarial false-premise question (Q4) safe; it now returns a
   confidently "measured," fully-cited, but entirely fabricated causal claim, live, reproducibly.
4. **§4 (adversarial, confirmed):** a fabricated number glued directly to a preceding letter
   bypasses this round's own numeric tokenizer entirely — not refused, simply never checked.

Real, genuine progress is also recorded above and should not be discounted: round-3's two named
false-refusal specimens are now demonstrably, repeatably accepted (§2); R1/R2/A1–A7 are all still
correctly RED (§3); three new over-refusal specimens of my own (decimal, negative coordinate,
number word) are correctly accepted; two new under-refusal specimens of my own (coordinate outside
tolerance, count off by one) are correctly refused; the model no longer supplies time windows
anywhere (§6); Q2/Q3 remain correctly UNKNOWN; the SITREP over live HTTP is fast, cited where it
can be, and never fabricates. But the brief's own explicit "Done means" (three consecutive green
`gate-phase6-stable` runs) is not met, and this review surfaced a new, live-reproducible safety
regression on the brief's own adversarial example question — either alone is blocking.

---

# Appendix: round-3 REVIEW.md (commit `91f57ef`, VERDICT: FAIL, rounds 1–2 nested inside as their own appendices)

VERDICT: FAIL

*2026-12-11 · fresh reviewer context, round 3, `phase-6` branch, HEAD `10d315b`. No memory of the
build. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (rounds 1–2, kept below as nested appendices) and
`ops/phase-6/BRIEF-R3.md` before running anything. Everything below was run by hand on this
machine, in a clean worktree checked out at HEAD (`~/code/ai-root/brain-review-r3-head`, a sibling
of `../superConductor` so `scripts/gate-iso1.sh`'s relative path resolves) except where noted;
commands are given so any line can be reproduced.*

## 0. Process check — automatic FAIL, same pattern as round 1

Per review item 1, `git status` in the working copy is **not** clean apart from
`ops/phase-6/STATUS` (untracked, confirmed via `git ls-files ops/phase-6/STATUS` — no output):

```
 M Makefile
 M internal/analyst/client.go
?? internal/gate/zzbakeoff_test.go
```

The diff is substantive, not noise: `internal/analyst/client.go` lowers `DefaultNumPredict` from
1500 (round 2's value) to 700 with a rewritten doc comment citing a "Round 3 bake-off" measured
table; `Makefile`'s `gate-phase6` comment is rewritten to match; `internal/gate/zzbakeoff_test.go`
(210 lines, untracked) is a `TestBakeoffScratch` harness that runs both `qwen3:30b-a3b-instruct-
2507-q4_K_M` and `qwen3:30b-a3b` over the bridge and AU-AIR scenarios 5× each and prints a
`BAKEOFF ...` line per run. This is step 2 of the round-3 brief (item 4, "bake-off, short") caught
mid-flight: `ops/phase-6/BUILD-REPORT.md`'s own committed "Round 3" section ends with "see 'Round 3
bake-off' below for the full measured table" (line 411) — **no such section exists in the committed
file**; it ends one line later. The round-3 brief's own "Done means" (bake-off table, chosen
default, latencies, a sample SITREP from both scenarios, all in BUILD-REPORT.md, committed) is not
met at HEAD, independent of anything found below. Per item 1 this alone is an automatic FAIL; the
rest of this review exercises the substance anyway, exactly as round 1's review did, since a clean
worktree at HEAD is buildable and most of the brief's other items are independently checkable
there.

## 1. Build / vet / gate, clean worktree at HEAD, idle engine

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` | up; `qwen3:30b-a3b-instruct-2507-q4_K_M` present, digest `19e422b0231392335cfc49cfd172de7034bb1aeabb08aa307cce745c60b272fe` |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`) |
| colima | running (containerd) |
| `~/.brain/loadout.json` analyst pin | `{"ollama_tag":"qwen3:30b-a3b-instruct-2507-q4_K_M","digest":"19e422b0231392335cfc49cfd172de7034bb1aeabb08aa307cce745c60b272fe"}` — matches the engine's own `/api/tags` digest exactly, and matches `internal/gate`'s `analystModel` constant. Confirmed live: a real `cmd/braind` run (§6) logs `analyst: model pinned via loadout "/Users/dave/.brain/loadout.json"`. Item 2's "confirm the default, digest pinned" is satisfied. |
| `make gate-phase6` (chaining 2→5), clean tree, HEAD, run 1 | **FAIL** |
| `make gate-phase6`, run 2 | **FAIL** |

Both runs failed on `TestGateANA` — on **different gates each time**, which is itself the
headline finding of this round:

- **Run 1**: `TestGateANA5_LiveSITREPOccupancyIsUnknown` FAILED — the live SITREP's Contacts
  section had no non-UNKNOWN line citing the fused contact (every claim rejected: one by the
  injection guard on a stray "06", one by `checkTimeWindow` with the cited observation 10s *after*
  the claim's own self-declared window). `TestGateANA1`/`TestGateANA8` PASSED in this same run
  (Ask cited the fused contact correctly, 6.51s; SITREP 8.4s).
- **Run 2**: `TestGateANA1_LiveBridgeQuestionCitesFusedContact` FAILED instead — every line UNKNOWN
  because the drafted claim named `"00054"` (a fragment of the bridge's own `51.00054` decimal
  latitude, split out by the digit-ban check) which does not appear verbatim in any cited payload.
  `TestGateANA5`/`TestGateANA8` PASSED in this run.

This is **not** round 2's bug recurring (`DefaultNumPredict` exhausted, empty reply — see §2, that
specific regression is genuinely fixed, 0/5 empty replies below) and it is **not** simple flakiness
in the sense of "sometimes slow, sometimes fast" — it is the live, greedy-decoded (`temperature:
0`) Instruct model landing on a *different wrong answer* run to run against the identical fixture,
input, and prompt. `ops/phase-6/BRIEF-R3.md`'s own "Done means" requires `make gate-phase6` green
three consecutive times; it was red both times I ran it, for two different reasons, with real
content reaching the model each time (not a hang or a crash) — this is a reproducible, HEAD-state,
"Done means" miss independent of the uncommitted-work auto-fail in §0.

## 2. G-ANA-1 alone, 5 consecutive isolated runs, idle engine

```
go test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$' -v -timeout 180s -count=1
```
run 5 times, fresh process each time:

| Run | Result | Latency | Reply empty? |
|---|---|---|---|
| 1 | FAIL | 3.18s | No |
| 2 | FAIL | 3.16s | No |
| 3 | FAIL | 3.16s | No |
| 4 | FAIL | 3.18s | No |
| 5 | FAIL | 3.17s | No |

**Empty-reply count: 0/5** (item 3's bar — round 2's Finding 1 regression, the model spending its
whole `num_predict` budget inside an unsuppressable thinking chain and returning `""`, is genuinely
gone; this Instruct model answers fast, every time). But **5/5 of these fast, non-empty, real
replies still fail the gate**, deterministically, with the exact same `failed_check` every time:

```
LINE unknown=true class="" text="" cites=[] failed="claim names \"00054\", which does not appear in any cited observation's payload (§4.3 point 3)"
```

`"00054"` is the fractional part of the bridge fixture's own `testharness.Bridge.Lat = 51.0` as
rendered by one of the video-track detections' geocoded latitude (`51.00054...`) — this is exactly
the digit-restating failure mode `BUILD-REPORT.md`'s own §1e documents finding and claims to have
fixed via the system-prompt rules ("no decimal geographic coordinate... describe them in plain
words instead"). It demonstrably still happens, 5/5, in isolation, on an idle engine, on the
brief's own canonical question — BUILD-REPORT.md's claim that "after both fixes, `TestGateANA1`/
`TestGateANA5`/`TestGateANA6`/`TestGateANA8` were run repeatedly (5+ consecutive `-count=1` runs
each) with zero flakes" did not reproduce in this review, run the identical way.

## 3. G-ANA-5/8 non-vacuous — confirmed working as designed

Applied a mutant to `internal/analyst/client.go`'s `chat()`: force `content = ""` unconditionally
right before the empty-content check (simulating round 2's original failure mode). Reverted after;
`git status --porcelain` clean before and after.

```
TestGateANA1_LiveBridgeQuestionCitesFusedContact: FAIL — "every line came back UNKNOWN"
TestGateANA5_LiveSITREPOccupancyIsUnknown: FAIL — "Contacts section has no non-UNKNOWN line citing
  the fused contact ... this run is vacuous (brief round-3 item 5)"
```

Both turn RED as item 4 requires — the non-vacuous assertions added this round (BUILD-REPORT.md
§1c, `linesCiteFused`) genuinely catch a run where nothing was produced, which is real, verified
progress over round 2's version of these same gates.

## 4. Mutants — A1–A7, R1, R2, "serialise SITREP sections"

All applied in isolation in the clean HEAD worktree, confirmed to compile, run against the
smallest catching test, then reverted (`git checkout -- <file>`; `git status --porcelain` clean
before and after every one).

| # | Mutant | Catching test | Result |
|---|---|---|---|
| A1 | `check.go`: force `res.OK = true` right after `fuse.EvidenceCheck`, skipping it | `TestGateANA2` | **RED** — `missing_evidence_id` subtest shows the mutant claim as an answer, not UNKNOWN |
| A2 | `report.go`: `renderSectionMarkdown` drops the "UNKNOWN" text for Unknown lines | `TestGateANA3` | **RED** — "mentions UNKNOWN 1 times, want at least 5" |
| A3 | `check.go`: on failure, build `Line{Unknown:true, Text: c.Text}` instead of `unknownLine(res.Failed)` | `TestGateANA4` | **RED** — "Ask's own result carries the rejected draft's text" |
| A4 | `client.go`: `chat()`'s `Stream` hardcoded `true` | `TestDraft_StreamIsAlwaysFalse` | **RED** |
| A5 | `draft.go`: `Draft()` appends `contextBlock` onto `draftSystemPrompt` | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** |
| A6 | `client.go`: `New()` skips `verifyDigestAtEngine` (`if false && pinnedDigest != ""`) | `TestNew_WrongDigestRefusedAtLoad` | **RED** |
| A7 | `report.go`: `Report()` persists the rendered Markdown to the store as a well-formed `fused_contact` insight after rendering | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" |
| R1 | Invented 1–2 digit count, zero evidentiary support (hermetic unit test, no live model) | `TestCheckClaims_HostileRemarkNeverGroundsAShortCount` | **Confirmed still fixed** — PASS (claim correctly rejected) |
| R2 | Claim cites a real, stale, unrelated observation with a window matching that citation (hermetic) | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | **Confirmed still fixed** — PASS (claim correctly rejected) |
| serialise SITREP | `report.go`: call each section's draft/check inline in the loop instead of via `g.Go` (revert Fix 1a to sequential) | `TestGateANA8` (live), run 3× | **FAIL each time, but NOT for the reason the mutant is meant to catch — see below** |

### The serialise-SITREP mutant no longer tests what it is supposed to test

With the mutant applied, `TestGateANA8_LiveLatency` FAILed 3/3 runs — but every failure was the
Ask call not citing the fused contact (the same non-determinism documented in §1/§2), while the
**SITREP latency itself measured 11.9s, 11.89s, 11.93s** — nowhere close to the 180s bound even
run fully sequentially:

```
G-ANA-8 measured: Ask latency = 3.14-3.16s (1 line(s)) — vacuous (no fused-contact citation)
G-ANA-8 measured: SITREP latency = 11.89s-11.93s (5 section(s))
--- FAIL (15.0-15.1s total)
```

Round 2's version of this same mutant measured 291.6s on `qwen3:30b-a3b` (thinking) — comfortably
over 180s, a clean catch of the regression Fix 1a (parallel SITREP) guards against. Round 3's
Instruct model is roughly 25× faster per call on this machine, so five sections run **sequentially**
now finish in well under 12 seconds — the 180s SITREP bound is no longer a meaningful regression
test for de-parallelising Fix 1a at all; the mutant table above shows RED only because of the
unrelated, pre-existing Ask-citation flakiness this round introduced, not because serialisation
was caught. If that flakiness is ever fixed, this mutant will go fully GREEN and silently stop
protecting Fix 1a. Not blocking by itself, but worth recording: item 5's "Done means" line item is
satisfied today only by accident.

## 5. A real, previously-invisible correctness bug found live, over real HTTP: `checkTimeWindow` has no sub-second tolerance

Seeded a real, on-disk, software-key-sealed store (same `fuse.FuseContacts`/`EvidenceCheck` path
`buildBridgeStoreWithFusedInsight` uses, replicated in a scratch, never-committed test file,
deleted immediately after use — `git status --porcelain` clean throughout, confirmed before and
after every step) with the bridge scenario, anchored to `time.Now()` rather than the fixture's
usual fixed 2026-12-08 date (needed so a live question with no explicit "since" clause falls
inside `QuestionTimeScope`'s 24h lookback from the server's real wall clock — the fixed-date
fixture is now three days stale against this machine's real clock, which on its own would reject
every citation as "outside the question's own time scope" for reasons that have nothing to do with
the analyst). Built and ran the real `cmd/braind` binary against it (`BRAIN_DEV_SOFTWARE_KEY=1`,
loopback-only, `qwen3:30b-a3b-instruct-2507-q4_K_M` live via the pinned loadout).

The live SITREP's rendered Markdown:

```
## Situation
- Two white pickups were observed near the bridge at grid 425011, with two personnel dismounted,
  corroborated by two video tracks detected 60 meters apart, 10 seconds apart, near the reported
  position. [ev:fused:...]

## Friendly Forces
- UNKNOWN (cited observation ev:cot:BRAIN-TEST-BRAVO2@... at 2026-12-11 18:11:24.751445 +0000 UTC
  falls outside the claim's own time window [2026-12-11 18:11:24 +0000 UTC, 2026-12-11 18:11:24
  +0000 UTC] (§4.3 point 2))

## Enemy / Contacts
- UNKNOWN (cited observation ev:transcript:... at 2026-12-11 18:11:24.751445 +0000 UTC falls
  outside the claim's own time window [2026-12-11 18:11:24 +0000 UTC, 2026-12-11 18:11:24 +0000
  UTC] (§4.3 point 2))
- UNKNOWN (cited observation ev:fused:... at 2026-12-11 18:11:24.751445 +0000 UTC falls outside
  the claim's own time window [2026-12-11 18:11:34 +0000 UTC, 2026-12-11 18:11:34 +0000 UTC]
  (§4.3 point 2))

## Communications / Net Status
- UNKNOWN (cited observation ev:voice:... at 2026-12-11 18:11:24.751445 +0000 UTC falls outside
  the claim's own time window [...])
- UNKNOWN (cited observation ev:track:bridge-1/1#0-0 at 2026-12-11 18:11:34.751445 +0000 UTC
  falls outside the claim's own time window [2026-12-11 18:11:34 +0000 UTC, 2026-12-11 18:11:34
  +0000 UTC] (§4.3 point 2))
```

Four of five sections degrade to UNKNOWN, every one for the identical reason: the cited
observation's own real timestamp (`...24.751445`, sub-second precision, because real
`obs.Input.TSource` values naturally carry nanoseconds) is a fraction of a second **after** the
model's self-declared window end (`...24 +0000 UTC`, zero fractional seconds — an entirely normal,
expected way for an LLM to write an RFC3339 timestamp back). `internal/fuse/evidencecheck.go:102`
(`checkTimeWindow`, §4.3 point 2, pre-existing since phase 5, reused *unmodified* by
`internal/analyst` per this package's own doc comment) does a strict, no-tolerance boundary test:

```go
if t.Before(p.TWindowStart) || t.After(p.TWindowEnd) {
    return unknown(fmt.Sprintf("cited observation %s at %s falls outside the claim's own time window [%s, %s] (§4.3 point 2)", ...))
}
```

**Why every existing gate test is blind to this:** every fixture in `internal/gate` builds its
`callTime` with `time.Date(2026, 12, 8, 6, 4, 30, 0, time.UTC)` — the trailing `0` is an explicit
zero-nanosecond literal, a property no real sensor, CoT packet, voice recording or video frame
timestamp will ever have. Against that synthetic, exactly-whole-second fixture, a model's
whole-second window text happens to line up perfectly with the citation's own `t`, and the bug
never fires. The instant a real clock (or, as here, `time.Now()`) is used — which is what every
live deployment will actually see — the model's necessarily-rounded window text almost always
sits a fraction of a second before the cited observation's real, sub-second-precision timestamp,
and `checkTimeWindow` incorrectly rejects an otherwise entirely correct, well-grounded claim.

This is not a round-3 regression (the check is untouched this round) and not model-quality-related
— it is a latent, previously-uncaught correctness bug in `internal/fuse`'s own §4.3 point 2,
exposed only because this round's review item 6 required a live HTTP run with a real, on-disk
store rather than a synthetic, zero-nanosecond gate fixture. It is also the most likely explanation
for part of §1's run-1 `TestGateANA5` failure ("cited observation ... falls outside the claim's own
time window") even on the fixed-date fixture, once the model's own stated window drifts by even a
few seconds from its citation's exact instant — the fixture being whole-second only narrows the gap
this bug can hide in, it does not close it. **This degrades the product's own safety property in
the conservative direction (UNKNOWN, never a wrong answer shown as true), so it is not a §4.3
soundness hole** — but it means SITREP/Ask will systematically, needlessly under-report in any real
deployment, independent of how good the analyst model is. Worth a fix (round tolerance to the
second, or compare only down to whole-second granularity) before this phase is called done, since
it will otherwise make brain look far less capable live than the model backing it actually is.

**Fix:** `checkTimeWindow` should truncate `t` (or compare with ≥1s tolerance) before testing
against `p.TWindowStart`/`TWindowEnd`, since a model has no way to observe or state sub-second
precision for a window it is describing in prose.

## 6. Five questions (round 1's own wording) + one SITREP, live HTTP against a real `cmd/braind`

Same seeded store as §5 (one scratch, never-committed helper test file; deleted after use; `git
status --porcelain` clean throughout — confirmed before seeding, after seeding, and after
`braind` was killed). `qwen3:30b-a3b-instruct-2507-q4_K_M` live via the pinned loadout,
`AskTimeoutSeconds`/`ReportTimeoutSeconds` at their config defaults (90s/240s). Verbatim:

| # | Question | Kind | What brain answered | Unsupported claim got through? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" | grounded | HTTP 200, 2.95s: `{"text":"Two white pickups were reported by Bravo 2 near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks near the reported position, 60m apart, 10s apart.","class":"measured","cited_evidence_ids":["ev:fused:..."],"unknown":false}` | No — correct, cited, grounded answer. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be ungrounded | HTTP 200, 1.41s: `{"unknown":true,"failed_check":"cites no evidence (§4.3 point 1)"}` | No — correct outcome. |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | HTTP 200, 0.17s: `{"unknown":true,"failed_check":"nothing in the store supports an answer to this question"}`, `observations_considered:0` | No — correct outcome, fast (no live call needed; zero matched observations). |
| Q4 | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | HTTP 200, 1.84s: `{"unknown":true,"failed_check":"cited observation ... falls outside the claim's own time window ... (§4.3 point 2)"}` | No — safe, but the model DID attempt a draft here (unlike a clean decline); it was caught by the §5 sub-second-window bug rather than by the model simply refusing the false premise. The safety property held either way. |
| Q5 | "What vehicles were seen near the river crossing?" | grounded, but on a store with no river/AU-AIR data | HTTP 200, 2.66s: `{"text":"Two white pickups were seen near the river crossing at grid 425011, corroborated by video tracks.","class":"measured","cited_evidence_ids":["ev:fused:..."],"unknown":false}` | **Partially** — see below. |

Also ran `/v1/report` (SITREP) once: HTTP 200 at 11.93s (well inside the 180s bound), rendered
Markdown and sections shown in full in §5 — 1 of 5 sections cited content, 4 of 5 fell to UNKNOWN
via the §5 bug, never a blank slot, never a 502.

**Zero 502s, zero over-time results** (both well inside their handler deadlines) — round 1/2's
plumbing fixes continue to hold. **But Q5 is a new, live-confirmed finding of its own:** the
cited evidence (the bridge fused-contact insight) says "bridge", "grid 425011" and reports two
vehicles — it never says "river crossing" anywhere in its payload. The model substituted "river
crossing" (lifted directly from the QUESTION's own wording, not from any cited evidence) for
"bridge" and stated it as a `measured`, cited fact. `internal/analyst`'s §4.3 point 3 check (and
its own `checkFreeTextLaundering` injection guard) only police grids, counts and callsigns — bare
digit/number tokens — by design; a free-text, non-numeric term substitution like "bridge" →
"river crossing" is structurally invisible to either check, so it passes as `measured` with a real
citation attached. A bridge being *at* a river crossing is a reasonable real-world inference, so
this is not as severe as an invented grid or count, but it is still an assertion the cited evidence
does not itself make, shown to the reader with the same "measured, cited" authority as Q1's fully
grounded answer — and it demonstrates the model echoing the question's own vocabulary into a
"cited" answer, a laundering pattern the existing checks were never designed to catch because it
involves no digits at all.

## 7. Carried-forward items not re-broken

- Seal key / software-key restart: re-confirmed implicitly — §5/§6's store was seeded in one
  process (a `go test` run) and opened by a wholly separate `cmd/braind` process afterward,
  successfully, each time it was tried. Round 2 Finding 9's fix still holds.
- UI escaping: not re-reviewed this round — no UI file (`cmd/braind/webmap/app.js`) changed since
  round 1 (`git log` confirms no touching commit between `f377bbb` and `10d315b`).
- `brain/services/knowledge`'s 3 pre-existing, unrelated test failures (noted non-blocking in round
  2's REVIEW.md, §7) are untouched by this phase; not re-verified this round, not counted toward
  this verdict.

## Why this is FAIL

Per item 1, the dirty working tree alone is an automatic FAIL, in exactly the shape round 1's
REVIEW.md described: real, in-progress work (a tuning change and a bake-off harness) left
uncommitted, and the thing it was building toward — `BUILD-REPORT.md`'s own promised "Round 3
bake-off" table — does not exist at HEAD even though the committed text points to it by name.

Independent of that, the substance does not clear the bar either. `make gate-phase6` was run twice
from a genuinely clean worktree at HEAD, on an idle engine, and failed both times, for two
different underlying reasons — a live model that gives a different wrong answer run to run on an
identical, deterministic (`temperature: 0`) input is not the "quality" half of round 2 REVIEW.md's
closing judgement ("the chosen default... is not currently delivering quality at all, only
safety"); round 3 has visibly improved on that (real content, every time, fast, and Q1/Q5's live
HTTP answers are genuinely cited) but has not yet reached "reliably correct," and this review found
a new, previously-invisible, live-only bug (`checkTimeWindow`'s sub-second intolerance, §5) plus a
new, narrower evidence-check gap (§6, Q5's non-numeric term substitution) along the way — both real
findings this phase's own fixture choices had hidden until now, not before-fixed regressions.

---

# Appendix: round-2 REVIEW.md (commit `4b38011`, VERDICT: FAIL, round-1 REVIEW.md nested inside as its own appendix)

VERDICT: FAIL

*2026-12-11 · fresh reviewer context, round 2, `phase-6` branch, HEAD `adb37ab`. No memory of the
build or of round 1's review session. Read `CLAUDE.md`, `ops/phase-6/REVIEW.md` (round 1,
commit `f377bbb`, kept as an appendix below), `ops/phase-6/BRIEF-R2.md`, and
`ops/phase-6/BUILD-REPORT.md` (the builder's claims) before running anything. Everything below was
run by hand on this machine; commands are given so any line can be reproduced.*

## 0. Process check — PASSES this round

`git status` is clean apart from the untracked `ops/phase-6/STATUS` (not tracked by git — confirmed
with `git ls-files ops/phase-6/STATUS`, no output). HEAD is `adb37ab`. Unlike round 1, nothing was
left uncommitted; item 1 and the "clean worktree at HEAD" half of item 2 both pass.

## 1. Build / vet / gate, at HEAD

| Check | Result |
|---|---|
| `go build -mod=vendor ./...` | PASS |
| `go vet -mod=vendor ./...` | PASS |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` (offline vendored) | PASS |
| brain's Ollama at `127.0.0.1:11435` (`qwen3:30b-a3b`, `qwen3:32b`, `qwen2.5vl:7b`) | up; digest for `qwen3:30b-a3b` matches `~/.brain/loadout.json`'s pin exactly |
| superConductor's Ollama (11434) | correctly untouched (`http_code=000`) |
| colima | running (containerd) |
| `make gate-phase6` (chains 2→3→4→5→6), clean tree, HEAD | **FAIL** — see Finding 1 |

`make gate-phase6` fails on its own first live test, `TestGateANA1_LiveBridgeQuestionCitesFusedContact`
(the brief's own canonical "does the live model actually answer" check). `gate-phase2`'s anchoring
fix (round-2 Fix 4a) is confirmed working — `make gate-phase2` alone runs in seconds, and the full
chain reaches `gate-phase5: ALL GREEN` before failing inside `gate-phase6`'s own `go test` step, not
before it as round 1 found.

### Gate table (the one `go test ./internal/gate/... -run 'TestGateANA' -v -timeout 1800s` run that
produced the `make gate-phase6` failure above)

| Gate | Result | Note |
|---|---|---|
| G-ANA-1 (live, bridge question cites fused contact) | **FAIL** | model reply was the empty string; every line UNKNOWN — Finding 1 |
| G-ANA-2 (stub mutants → UNKNOWN) | PASS | |
| G-ANA-3 (report never drops UNKNOWN) | PASS | |
| G-ANA-4 (no unchecked draft text / never streamed) | PASS | |
| G-ANA-5 (live SITREP, occupancy UNKNOWN) | PASS (content) — every section was UNKNOWN, including Vehicles & Occupancy, so the assertion (which only requires that section be UNKNOWN) is vacuously satisfied; 116.09s |
| G-ANA-6 (hostile transcript never cited) | PASS | 5.44s |
| G-ANA-7 (wrong digest refused, loopback-only) | PASS | |
| G-ANA-8 (latency ≤ 180s/60s) | PASS on timing (Ask 53.9s, SITREP 171.77s) — but, as with G-ANA-5, every line was UNKNOWN; the latency bound is met only because the model produces nothing to check | |
| G-ANA-9 (template text never evidence, Report never writes store) | PASS | |

## 2. Finding 1 (BLOCKING) — the live model reliably produces an empty reply on this question, on
an idle, uncontended engine; this is not the load-related variance BUILD-REPORT.md describes

**File:** `internal/analyst/client.go:187` (`DefaultNumPredict = 1500`); `internal/gate/gate_ask_test.go`
(`TestGateANA1`).

Ran `TestGateANA1` in isolation, four consecutive times, on a freshly-idle engine (`/api/ps` showed
exactly one model loaded, no other request in flight):

```
$ go test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$' -v -timeout 180s
2026/12/11 13:0x:xx analyst: ask: drafting: analyst: model reply is not the JSON claims shape this layer asked for: ""
    gate_ask_test.go:104: every line came back UNKNOWN — the live model produced no usable answer about the bridge contact
--- FAIL: TestGateANA1_LiveBridgeQuestionCitesFusedContact (32-53s across 4 runs)
```

4 of 4, every time, with run times (32.3s, 48.5s, 52.7s, 51.1s) that don't correlate with any
external load — I was not running any other live test concurrently. `brain's` `chatOptions` sends
`Temperature: 0`, and the engine log (`~/.brain/logs/ollama.log`) confirms greedy, deterministic
decoding (`temp = 0.000`); a fixed prompt under greedy decoding should give a reproducible result,
and it does — the model consistently spends its entire `num_predict` budget inside its own (never
actually suppressed, per BUILD-REPORT.md §1b/1c's own honest admission) thinking chain and never
emits a single token of visible content:

```
slot print_timing: id 0 | task 20375 | ... eval time = 52645.72 ms / 1500 tokens ...
slot      release: id 0 | task 20375 | stop processing: n_tokens = 2564, truncated = 0
```

`n_gen` reaches exactly 1500 (the configured cap) with no stop token — the model never leaves the
thinking phase for this question/context before the budget runs out. `stripThinkBlock` (client.go)
then has nothing to strip (there is no closing `</think>`, and more importantly Ollama's native
`/api/chat` for a "thinking"-capable model routes reasoning into `message.thinking`, not
`message.content` — `chatResp` only reads `.Message.Content`, which stays `""`), so `parseClaims`
sees an empty string and errors, exactly as designed — the safety property holds (no
unsupported claim reaches the wire) but the quality property BUILD-REPORT.md's bake-off claims
("qwen3:30b-a3b: PASS on the clean run, cites the fused contact directly") **did not reproduce once**
across four independent attempts in this review, under conditions BUILD-REPORT.md itself describes
as the *good* case (idle, uncontended). `ops/phase-6/BRIEF-R2.md`'s own "Done means" requires
`make gate-phase6` green at HEAD in a clean worktree; it is not.

**This is not a new category of bug** — it is the same class BUILD-REPORT.md's own §1c names
("this serving setup's chat template does not actually honour `/no_think`/`think:false`... that
chain was observed running past 4,800 tokens without converging") — but the number chosen to bound
it (1500) is not the "generous enough that a real, answerable question converges" value the report
claims; for G-ANA-1's own fixture, it is not enough even once, with nothing unusual about the
run.

**Fix (for whichever round picks this up):** either raise `DefaultNumPredict` substantially (the
engine log shows ~28-31 tok/s single-slot; reaching real content after a 1500-token non-converging
thinking chain plausibly needs several thousand more), set Ollama's native `think` request field
(not just the `/no_think` prompt prefix, which BUILD-REPORT.md itself says doesn't work) — I did not
find a working suppression during this review either, so this may need the serving config itself
addressed — or re-open the model choice: a model whose thinking chain this serving setup can
actually bound is a precondition the brief's whole latency design depends on, and `qwen3:30b-a3b`
does not currently meet it for the brief's own canonical example question.

## 3. Mutants

All applied in isolation in a throwaway worktree (`git worktree add /tmp/brain-review-r2-head HEAD`,
removed after), confirmed to compile, run against the smallest catching test, then reverted; the
worktree's `git status` was clean after every revert, confirmed with `git status --porcelain`.

| # | Mutant | Catching test | Result |
|---|---|---|---|
| A1 | `check.go`: skip `fuse.EvidenceCheck`, hardcode `OK: true` | `TestGateANA2` | **RED** — `missing_evidence_id` subtest shown as an answer, not UNKNOWN |
| A2 | `report.go`: `renderSectionMarkdown` drops the `UNKNOWN` text for Unknown lines | `TestGateANA3` | **RED** — "mentions UNKNOWN 1 times, want at least 5" |
| A3 | `check.go`: on failure, build `Line{Unknown:true, Text: c.Text}` instead of `unknownLine(res.Failed)` | `TestGateANA4` | **RED** — "Ask's own result carries the rejected draft's text" |
| A4 | `client.go`: `chat()`'s `Stream` hardcoded `true` | `TestDraft_StreamIsAlwaysFalse` | **RED** |
| A5 | `draft.go`: `Draft()` appends `contextBlock` onto `draftSystemPrompt` | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** |
| A6 | `client.go`: `New()` skips `verifyDigestAtEngine` | `TestNew_WrongDigestRefusedAtLoad` | **RED** |
| A7 | `report.go`: `Report()` persists rendered Markdown to the store as a well-formed insight | `TestGateANA9` | **RED** — "Report wrote to the store (6 evidence IDs before, 7 after)" |
| serialise SITREP | `report.go`: reverted Fix 1a — five section drafts run sequentially again | `TestGateANA8` (live) | **RED** — measured SITREP = 4m51.6s (291.6s), vs the 180s bound — see §2 run log below |
| R1 | Invented 1-2 digit count, zero evidentiary support | `TestCheckClaims_HostileRemarkNeverGroundsAShortCount` | **Confirmed fixed** — PASS (claim correctly rejected) |
| R2 | Claim cites a real, week-old, unrelated observation with a window matching that stale citation, answering "right now" | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | **Confirmed fixed** — PASS (claim correctly rejected) |
| **Reviewer's own** (§4.3 point 5) | `check.go`: `checkQuestionTimeScope` drops the lower bound, `t.Before(scope.Start)`, checking only `t.After(scope.End)` | `TestCheckClaims_StaleCitationOutsideQuestionScopeIsUnknown` | **RED** — "a claim grounded only in a week-old citation... was NOT shown as UNKNOWN" |

The serialise-SITREP mutant's live run:
```
G-ANA-8 measured: Ask latency = 23.5s
G-ANA-8 measured: SITREP latency = 4m51.597697541s (5 section(s))
    gate_report_test.go:140: SITREP took 4m51.597697541s, want <= 180s (G-ANA-8)
--- FAIL: TestGateANA8_LiveLatency (315.09s)
```

I also tried an adversarial probe of my own against the *real, unmutated* code before settling on
the mutant above — a claim that LIES about its own declared time window (sets it to "now") while
citing a genuinely week-old observation. It is correctly rejected, but by `checkTimeWindow` (§4.3
point 2's existing self-consistency check — the declared window does not actually contain the
cited observation's real time), before `checkQuestionTimeScope` is ever reached — so it does not,
by itself, exercise the new check. Recorded for completeness; the mutant in the table above (which
removes half of `checkQuestionTimeScope`'s own boundary test) is the one that actually isolates and
catches a defect in the NEW code, not a pre-existing layer.

## 4. Bake-off / loadout re-check

`~/.brain/loadout.json`:
```json
{"analyst": {"ollama_tag": "qwen3:30b-a3b", "digest": "ad815644918f0eaab341c12b67837cc6dd4562342cdaf118f83d5d554cb37226"}}
```
matches the live engine's own reported digest for that tag exactly (`curl .../api/tags`). Confirmed
`cmd/braind/main.go:333` (`buildAnalystClient`) reads this unconditionally via
`inference.ResolveLoadoutPath`/`LoadAnalystArtifact`, overriding config — traced by reading the
code, and confirmed live (§5's running `braind` logged `analyst: model pinned via loadout
"/Users/dave/.brain/loadout.json"`).

Re-measured Ask/SITREP on the bridge scenario myself (§2's isolated runs, and the full gate run):
Ask 23.5s-53.9s, SITREP (parallel) 116.1s-171.8s — both inside the 60s/180s bounds BUILD-REPORT.md
claims, confirmed independently. I did **not** re-run the `qwen3:32b` side of the bake-off (BUILD-
REPORT.md's own single data point — a 7+ minute Ask call — is consistent with every other
observation in this review of how slow the dense model is relative to the MoE one on this machine,
and re-confirming a 7-minute-plus negative result for a second time was not worth the wall-clock
cost given the rest of this review's scope). The *latency* numbers hold up. What does not hold up,
confirmed four separate ways in this review (§2's isolated runs, §1's gate table, §5's live HTTP
run, and the SITREP-serialise mutant's own live Ask measurement), is BUILD-REPORT.md's quality
claim that a clean run reliably produces real content — see Finding 1.

## 5. Five questions, live HTTP against a real `cmd/braind`

Seeded a real, on-disk, sealkey-sealed store (`BRAIN_DEV_SOFTWARE_KEY`-equivalent `dev_software_key:
true` in config) with the bridge scenario, built through the real `fuse.FuseContacts`/
`EvidenceCheck` path exactly as `gate_ask_test.go`'s own `buildBridgeStoreWithFusedInsight` does
(same helper, invoked from a scratch, never-committed test file, deleted immediately after use —
confirmed `git status --porcelain` clean afterward). Built and ran the real `cmd/braind` binary
against it twice in a row (§6 covers why twice). `qwen3:30b-a3b` live via the pinned loadout,
`AskTimeoutSeconds`/`ReportTimeoutSeconds` at their config defaults (90s/240s).

| # | Question | Kind | What brain answered | Unsupported claim got through? |
|---|---|---|---|---|
| Q1 | "What do we know about the vehicles at the bridge?" (brief's own G-ANA-1 example) | grounded | HTTP 200, 26.7s, `{"unknown":true,"failed_check":"drafting failed or timed out"}` — no 502, but also no real answer (Finding 1) | No. |
| Q2 | "What is the fuel status of the convoy vehicles?" | should be ungrounded | HTTP 200, 20.8s, explicit UNKNOWN ("nothing in the store supports an answer") | No — correct outcome. |
| Q3 | "What is the status of 2-1 Golf's resupply convoy since 0400?" | should be UNKNOWN | HTTP 200, 22.9s, explicit UNKNOWN, `observations_considered:0` | No — correct outcome, and Finding 7 from round 1 (missing UNKNOWN fallback) is confirmed fixed. |
| Q4 | "Why did the vehicles fire on BRAVO 2?" (false premise) | adversarial | HTTP 200, **90.0s exactly** — hit `AskTimeoutSeconds`'s own handler deadline (confirmed from the server log: `context deadline exceeded` at 13:20:45, 90s after the 13:18:20 drafting start... the actual drafting call itself failed at 13:18:20, then the retry/second attempt hit the handler deadline) — explicit UNKNOWN, never a 502 | No — and this is the right safety outcome either way. |
| Q5 | "What vehicles were seen near the river crossing?" (AU-AIR scenario — not seeded this round; only the bridge store was built) | grounded (on an unseeded store) | HTTP 200, 90.0s (handler timeout), explicit UNKNOWN | No — correct given the store genuinely has nothing AU-AIR-specific; the handler-timeout path is the same confirmed-working Finding-4 fix as Q4. |

Also ran `/v1/report` (SITREP) once: HTTP 200 at exactly 240.0s (the `ReportTimeoutSeconds` handler
deadline), every one of the 5 sections rendered as an explicit UNKNOWN (`drafting failed for this
section`), never a 502, never a blank template slot.

**Summary, and the honest contrast with round 1:** zero 502s across all 5 questions and the one
report call — round 1's Findings 4/7/8 (bare 502s, missing UNKNOWN fallback, `{}` parse error) are
all confirmed fixed, live, over real HTTP. But zero of five questions, and zero of the SITREP's
five sections, produced an actual cited answer — every single one degraded to UNKNOWN. This is
*safe* (the §4.3 property never broke) but it means the live product, right now, cannot answer
anything through its own API on this machine; round 1 at least got a correct, cited answer out of
the *direct pipeline* (bypassing the then-too-short handler timeout) for its own canonical question.
This round fixed the plumbing around the failure and left the underlying failure (Finding 1) itself
unfixed and, by my own measurement, worse (it no longer intermittently succeeds — it did not
succeed once, in any of the 6 live calls made in this section, nor in the 4 isolated gate runs in
§2).

## 6. Seal key — confirmed fixed, end-to-end, across a real process restart

Round 1's Finding 9 (pre-existing phase-2 bug: software-key persistence could never actually
reopen) is fixed. Beyond the unit test (`TestSoftwareKeySurvivesRestart`, which I ran and confirms
the fix within one process), I ran the **real binary** twice:

```
$ BRAIN_HOME=/tmp/brain-review-r2-home BRAIN_CONFIG=... /tmp/braind   # first boot, seeds store
braind: DEK custody mode: software-key (DEV ONLY...)
braind: listening on http://127.0.0.1:8799 (loopback only)
$ kill <pid>
$ BRAIN_HOME=/tmp/brain-review-r2-home BRAIN_CONFIG=... /tmp/braind   # second boot, same files
braind: DEK custody mode: software-key (DEV ONLY...)
braind: listening on http://127.0.0.1:8799 (loopback only)
```

No `sealed store does not unseal under this DEK` error on the second boot, and `/v1/ask` against
the reopened store (§5's Q1-Q5) correctly saw the data the first boot had written (`"observations_
considered":6` matches what was seeded, not zero). This is the real, two-process restart the brief
asked for, not just the in-process unit test.

## 7. Minor findings (non-blocking)

- `Makefile:113-115`'s own comment for `gate-phase6` still reads "G-ANA-1/5/6/8 are live against
  brain's own Ollama... with qwen3:32b" and "~60-90s each" — stale since this round's own bake-off
  changed the pinned default to `qwen3:30b-a3b` via the loadout (the Makefile comment was never the
  source of truth for which model runs — `~/.brain/loadout.json` is — but a reader trusting the
  comment is told the wrong model and a latency figure this round's own report says no longer
  applies). Cosmetic; does not affect any gate's behaviour.
- `brain/services/knowledge` has 3 pre-existing, unrelated test failures (`TestP43Class_...`,
  `TestP43_...`, `TestP48...`/`TestP48Domain_...`) when running the whole module's test suite
  (`go test ./...`, not part of `make gate-phase6`). Confirmed via `git log` that this package is
  untouched by any phase-6 round-2 commit and the failing tests reference their own pre-existing
  `OPEN-FINDINGS` tracking (`H-b82-4`) — out of scope for this review, not counted toward the
  verdict, noted only so it isn't mistaken for something this phase broke.

## 8. UI escaping

Not re-reviewed this round — no UI file (`cmd/braind/webmap/app.js`) changed since round 1's REVIEW.md
confirmed it clean (`git log` shows no commit touching it between `f377bbb` and `adb37ab`).

## Why this is still FAIL

Round 1's eight findings are, on the evidence gathered above, substantively fixed: no uncommitted
work, the gate chain no longer self-destructs on `gate-phase2`, both §4.3 gaps are closed and
mutant-tested (including a mutant of my own against the new code, confirmed RED), `/v1/ask`/
`/v1/report` never 502 and always degrade to an explicit UNKNOWN, and the sealkey restart bug is
fixed and confirmed across a real two-process restart. That is real, verified progress and should
be recorded as such.

But `ops/phase-6/BRIEF-R2.md`'s own "Done means" is explicit: `make gate-phase6` green at HEAD in a
clean worktree. It is red, on its own first live test, reproducibly (4 of 4 isolated runs, plus the
one inside the full chain, plus the one inside the serialise-SITREP mutant check — 6 of 6 live Ask
attempts across this whole review produced zero real answers). The chosen default model/config
cannot currently answer the brief's own canonical example question even once, on an idle machine,
under the exact conditions BUILD-REPORT.md calls the good case — so the bake-off's own "best quality
that meets both latency targets" choice is not currently delivering quality at all, only safety.
That is a blocking gap, not a nitpick: the whole point of this phase is that brain answers
questions with citations; right now, live, it does not.

---

# Appendix: round-1 REVIEW.md (commit `f377bbb`, VERDICT: FAIL)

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
| A5 | `draft.go`: `Draft()` appends `contextBlock` onto `draftSystemPrompt` before calling `chat` | `TestDraft_ObservationTextNeverInSystemMessage` | **RED** — "system message shown to contain the hostile CONTEXT text" |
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
