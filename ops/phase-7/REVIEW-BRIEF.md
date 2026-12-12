# Phase 7 brief — REVIEWER

*Fresh reviewer. Read `CLAUDE.md`, `docs/00-PRODUCT.md`, `ops/phase-6/ACCEPTED-WITH-LIMITS.md`,
`ops/phase-7/BRIEF.md`, then `ops/phase-7/BUILD-REPORT.md` as claims to check. Run every command in the foreground
with an explicit timeout; never background a run or schedule a wake-up; write and commit REVIEW.md before you finish
even if a step could not be completed.*

1. `git status` clean apart from `ops/phase-7/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase7` (chaining 2–6).
3. Open every surface in a headless browser and screenshot it. Inject your own hostile strings into a CoT callsign,
   a Mumble username, a transcript, a detection label and a model reply; confirm all render inert. Confirm zero
   non-loopback requests.
4. Mutants, each RED: a UI field rendered via innerHTML without escaping (G-UI-1); an external font URL
   (G-UI-2); PDF drops UNKNOWN lines (G-PDF-1); replay re-runs the analyst instead of reading stored insights
   (G-REP-1); detector digest check skipped (G-DET-1); one test-flight frame added to the training list (G-DET-1).
5. Re-measure the fine-tuned detector's P/R on the held-out flights yourself and confirm the flight-level split.
6. Run `make demo` from cold and walk the runbook; ask the rehearsed questions and confirm the verified answers.
7. Check the PDF yourself: every line, class, evidence IDs, keyframes, the synthetic-data header.

Write `ops/phase-7/REVIEW.md`, first line exactly `VERDICT: PASS` or `VERDICT: FAIL`, then the gate/mutant table,
findings most severe first with file:line and fix, anything you could not confirm. No product code changes. Commit.
Stop.
