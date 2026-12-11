# Phase 6 brief — REVIEWER, round 2

*Fresh reviewer, no memory of earlier rounds. Read `ops/phase-6/REVIEW.md` (round 1) and
`ops/phase-6/BRIEF-R2.md`; the builder's report is claims to check. Foreground only, no background agents or
tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree **at HEAD**: build, vet, offline vendored build, `make gate-phase6` (chaining 2–5), testbed and
   brain's Ollama up.
3. Mutants A1–A7, R1, R2, and "serialise SITREP sections" — each must go RED. Add one of your own aimed at the
   new time-scope check.
4. Re-run the bake-off numbers for the chosen default yourself (Ask and SITREP latency, bridge scenario), and
   confirm the default is pinned through the loadout path.
5. Ask the same five questions as round 1 over live HTTP against a real `cmd/braind` (Q1–Q5 from round 1's
   review §3) and report the answers verbatim; no 502s allowed, an over-time answer must be an explicit
   not-answered result.
6. Confirm a store created with the dev software key reopens after a restart.

Replace `ops/phase-6/REVIEW.md` (round 1 as an appendix), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
