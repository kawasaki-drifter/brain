# Phase 6 brief — BUILDER, round 3 (analyst model swap)

*Written 2026-12-11 by the adjudicator after round-2 review (`ops/phase-6/REVIEW.md`, commit 4b38011, VERDICT:
FAIL). Operator ruling, 2026-12-11 17:23: "run round 3 with the no-thinking Instruct version of the same model".
Work on `phase-6`. Foreground only, no background agents or tasks; append to BUILD-REPORT.md and commit after
each step.*

## The problem

`qwen3:30b-a3b` spends its whole `num_predict` budget inside its thinking chain on the bridge question and returns
empty content (4/4 on an idle engine). Every line becomes UNKNOWN; latency is met only because nothing is produced.

## The fix

1. Make **`qwen3:30b-a3b-instruct-2507-q4_K_M`** (already pulled into brain's Ollama on 11435; a non-thinking
   variant of the same model) the analyst default through the loadout path, digest pinned, fails closed.
2. Remove any thinking-specific workarounds that no longer apply (e.g. `/no_think` prefixes, `<think>` stripping
   used as a crutch); keep `num_ctx` explicit; set `num_predict` from measured output lengths with headroom.
3. Treat an empty model reply as a failure to be visible in tests, not just an UNKNOWN: G-ANA-1 must assert that
   real content came back and cites the fused contact.
4. **Bake-off, short:** instruct-2507 vs `qwen3:30b-a3b`, on the bridge and AU-AIR scenarios. Record Ask and SITREP
   latency, empty-reply rate over 5 runs each, cited claims, claims refused by the check, correct UNKNOWNs. Default
   = the model that actually answers and meets Ask ≤ 60 s, SITREP ≤ 180 s.
5. Add a gate assertion that G-ANA-5/8 are **not vacuous**: the live SITREP must contain at least one cited
   (non-UNKNOWN) line in the contacts section, and the latency is measured on that run.

## Done means

`make gate-phase6` (chaining 2–5) green at HEAD in a clean worktree, three consecutive times; BUILD-REPORT.md
"Round 3" section with the bake-off table, the chosen default, latencies, and a sample SITREP from both scenarios.
Commit. Stop.
