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
