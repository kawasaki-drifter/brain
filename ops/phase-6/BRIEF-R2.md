# Phase 6 brief — BUILDER, round 2 (fix)

*Written 2026-12-11 by the adjudicator after `ops/phase-6/REVIEW.md` (commit f377bbb, VERDICT: FAIL). Read it in
full first. Work on `phase-6`.*

## Process rules — tightened (round 1 ended waiting on a live model run with work uncommitted)

- Foreground only, no background agents or tasks.
- **First action: commit the uncommitted round-1 work** (`Makefile`, `internal/report/report.go`,
  `internal/gate/gate_ask_test.go`, `internal/gate/gate_report_test.go`) and start `ops/phase-6/BUILD-REPORT.md`.
  Append to the report and commit after every fix, so a cut-off session still leaves a report.
- Live model runs are slow (60–350 s). Run each live test once, with an explicit timeout, and record the number.
- brain's Ollama on 11435 now runs with `OLLAMA_NUM_PARALLEL=4`, `OLLAMA_MAX_LOADED_MODELS=2`, and has a third
  model: **`qwen3:30b-a3b`** (MoE, ~3B active parameters) alongside `qwen3:32b` and `qwen2.5vl:7b`.

## Fix 1 — latency (findings 3, 4)

Target, unchanged: **Ask ≤ 60 s, SITREP ≤ 180 s** on this M5, bridge scenario.

1. Run the five SITREP section drafts **concurrently** (they are independent and share one retrieval).
2. Measure thinking mode off vs on for both analyst models.
3. **Bake-off** `qwen3:32b` vs `qwen3:30b-a3b` on the bridge and AU-AIR scenarios: latency for Ask and SITREP,
   and quality (the G-ANA-1/5/6 gates plus the reviewer's five questions, counted: correct cited claims, claims
   refused by the check, correct UNKNOWNs). **Choose the default:** the best quality that meets both latency
   targets; if neither meets them, the faster one, with the gap recorded. Set it as the magazine default through
   the loadout path (digest pinned) and record the comparison table in the report. This is a ruled choice
   (operator: best local model by default; the build's job is to measure, then pick).
4. Set `/v1/ask` and `/v1/report` handler timeouts from the measured numbers with headroom, in config; a timeout
   must return an explicit UNKNOWN-style "not answered in time" result, never a bare 502.

## Fix 2 — the evidence check (findings 5, 6)

- Short numeric counts: catch 1–2 digit numerals and number words ("two", "three") in count position, and require
  them to appear in cited evidence (as numeral or word). A fabricated small count must be UNKNOWN.
- Question time scope: `Ask` and `Report` pass the question's time scope (explicit times, or "now" = the op's
  latest observation time, with a configured look-back) into the check; a claim citing evidence outside that
  scope is UNKNOWN as stale, naming the check. Update `docs/design/observation-and-evidence.md` §4.3.

## Fix 3 — UNKNOWN fallbacks (findings 7, 8)

- `/v1/ask` with zero supported claims returns one explicit UNKNOWN line ("nothing in the store supports an
  answer"), mirroring reports.
- A well-formed "no claims" reply (`{}` or `{"claims":[]}`) is zero claims, not a parse error.

## Fix 4 — gate chain (finding 2) and seal key (finding 9)

- Anchor each phase gate's `-run` pattern to its own tests, so `gate-phase2` no longer runs later phases' live
  gates; give `gate-phase6`'s live tests an adequate `-timeout`.
- `internal/sealkey`: fix the software-key length check (64) and add the missing unwrap, with a test that a store
  created with the dev software key reopens after restart.

## Mutants that must go RED after this round

R1 (invented 1–2 digit count) and R2 (stale citation answering a "now" question) from the review; A1–A7 still RED;
a mutant that serialises the SITREP sections again must fail G-ANA-8.

## Done means

`make gate-phase6` (chaining 2–5) green **at HEAD in a clean worktree**; `ops/phase-6/BUILD-REPORT.md` complete:
bake-off table and chosen default, latencies, a sample SITREP from the bridge and AU-AIR scenarios, the five
questions answered over live HTTP. Commit. Stop.
