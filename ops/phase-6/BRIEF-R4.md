# Phase 6 brief — BUILDER, round 4 (evidence check over-refusal)

*Written 2026-12-11 by the adjudicator after round-3 review (`ops/phase-6/REVIEW.md`, commit 91f57ef, VERDICT:
FAIL). Operator: "Go ahead". Work on `phase-6`. Foreground only, no background agents or tasks.*

**The driver now refuses to start the reviewer if you leave anything uncommitted.** Commit after every step and
append to BUILD-REPORT.md as you go. If you run out of time, commit what you have with an honest report.

## Step 0 — the round-3 leftovers

The working tree holds uncommitted round-3 work: `Makefile`, `internal/analyst/client.go` (`DefaultNumPredict`
1500→700) and an untracked `internal/gate/zzbakeoff_test.go`. Decide on each, commit or discard it, and write the
missing "Round 3 bake-off" table into BUILD-REPORT.md from the measurements (re-run once if needed). The bake-off
harness, if kept, goes behind a build tag or an explicit `-run` so it never runs in a gate.

## Fix 1 — numbers are compared as numbers

The named-token check splits `51.00054` into `00054` and refuses the claim. Replace text-fragment matching with a
tokenizer that recognises whole numbers, decimals, signed coordinates, MGRS/grid strings, times and number words,
and compares each claim number to evidence numbers **numerically** (exact for integers and counts; coordinates
within a configured tolerance, default 1e-5 degrees; grids by normalised string). A number that matches nothing in
the cited evidence is still refused — the fabricated small-count mutant (R1) must stay RED.

## Fix 2 — the system sets the claim's time window, not the model

Stop asking the model for a time window. Compute each claim's window from its cited evidence (min/max of their
source times) and check it against the **question's** time scope (round-2 fix 2b). Remove model-declared windows
from the prompt and the parser. The stale-citation mutant (R2) must stay RED.

## Fix 3 — make the gates stable and meaningful

- Set `temperature: 0` and a fixed `seed` in every analyst call; record whether outputs are then identical run to run.
- `make gate-phase6` must pass **3 consecutive times** in a clean worktree at HEAD; script this as
  `make gate-phase6-stable`.
- Tighten G-ANA-8 to **Ask ≤ 20 s, SITREP ≤ 60 s** (measured now: ~3 s and ~8–12 s), so the "serialise SITREP"
  mutant is caught again; confirm it goes RED.
- Add a gate over the reviewer's false-refusal specimens (`"00054"`, the 10-second window miss): both claims must
  now be accepted as cited.

## Done means

`make gate-phase6-stable` green at HEAD in a clean worktree; BUILD-REPORT.md "Round 3 bake-off" and "Round 4"
sections; sample SITREPs from both scenarios with cited contact lines. Commit. Stop.
