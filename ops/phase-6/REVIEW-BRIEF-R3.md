# Phase 6 brief — REVIEWER, round 3

*Fresh reviewer. Read `ops/phase-6/REVIEW.md` (rounds 1–2) and `ops/phase-6/BRIEF-R3.md`. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6` (chaining 2–5), **twice**, on an
   idle engine. Confirm the default analyst is `qwen3:30b-a3b-instruct-2507-q4_K_M`, digest pinned.
3. Run G-ANA-1 alone 5 times: report the empty-reply count (must be 0) and latencies.
4. Confirm G-ANA-5/8 are no longer vacuous: the live SITREP has cited content, and latency was measured on that
   run. A mutant that makes the model reply empty must turn G-ANA-1 and G-ANA-5 RED.
5. Mutants A1–A7, R1, R2, "serialise SITREP sections" — each RED.
6. Ask round 1's five questions (Q1–Q5) over live HTTP against a real `cmd/braind`; report answers verbatim. No
   502s; an over-time answer must be an explicit not-answered result; no unsupported claim may get through.

Replace `ops/phase-6/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
