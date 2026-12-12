# Phase 6 brief — BUILDER, round 5 (structured output)

*Written 2026-12-12 by the adjudicator after round-4 review (`ops/phase-6/REVIEW.md`, VERDICT: FAIL). Operator:
"GO AHEAD". Work on `phase-6`. Foreground only, no background agents or tasks. The driver refuses to start the
reviewer on a dirty tree: commit after every step, append to BUILD-REPORT.md as you go.*

## Fix 1 — constrain the analyst's output to the claims schema (review finding 1)

The live analyst returns the same reply truncated one character before its final `}` in ~8/10 runs; retries do not
help. brain never asks the engine to enforce the format.

1. Send the claims JSON Schema in every analyst `/api/chat` request using Ollama's structured-output `format`
   field (schema-constrained decoding), for both Ask and every report section.
2. Remove the retry-and-delay workaround from `Draft` if it is no longer needed; keep one retry only if measured
   to help, and record why.
3. Keep `parseClaims` strict: a reply that still fails the schema is an error shown as UNKNOWN — never repaired by
   adding characters.
4. Check `num_predict` is not what truncates the reply: record the token counts of real replies and set the cap with
   clear headroom.
5. Every claim still goes through the evidence check unchanged.

## Fix 2 — the warm-up step never runs (finding 2)

`Makefile`: escape `$` as `$$` in the warm-up `-run` pattern; remove the leading `-` so a broken warm-up fails
loudly; confirm the warm-up runs by its output.

## Proof (Done means)

- 10 consecutive isolated live runs of `TestGateANA1`: ≥ 9 return a cited answer about the fused contact; record
  all 10 replies' outcome and latency.
- 10 consecutive isolated live runs of `TestGateANA8`: record outcomes and latencies.
- `make gate-phase6-stable` green at HEAD in a clean worktree (three consecutive runs).
- BUILD-REPORT.md "Round 5" section with these tables. Commit. Stop.
