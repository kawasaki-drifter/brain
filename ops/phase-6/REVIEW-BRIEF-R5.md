# Phase 6 brief — REVIEWER, round 5

*Fresh reviewer. Read `ops/phase-6/REVIEW.md` (rounds 1–4) and `ops/phase-6/BRIEF-R5.md`. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6-stable` (three consecutive green
   runs of the 2→6 chain). Confirm from its output that the warm-up step actually ran.
3. Run `TestGateANA1` in isolation **10 times** yourself: ≥ 9 must return a cited answer about the fused contact.
   Report each outcome and latency.
4. Confirm every analyst request carries the claims schema in `format` (capture a request body), and that a reply
   failing the schema is shown as UNKNOWN, never repaired.
5. Mutants A1–A7, R1, R2, "serialise SITREP sections" — each RED; plus one of your own: drop `format` from the
   request → G-ANA-1 reliability must visibly degrade or a dedicated request-body test must go RED.
6. Ask round 1's five questions (Q1–Q5) over live HTTP against a real `cmd/braind`; report answers verbatim. No
   502s; no unsupported claim; Q1 and Q5 should return cited answers.

Replace `ops/phase-6/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
