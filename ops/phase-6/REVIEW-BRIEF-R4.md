# Phase 6 brief — REVIEWER, round 4

*Fresh reviewer. Read `ops/phase-6/REVIEW.md` (rounds 1–3) and `ops/phase-6/BRIEF-R4.md`. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6-stable` (three consecutive green
   runs of the 2→6 chain), idle engine.
3. Over-refusal: confirm the round-3 specimens (`"00054"` fragment, 10-second window miss) are now accepted, and add
   three new correct claims of your own using decimals, negative coordinates and number words — all accepted.
4. Under-refusal: mutants A1–A7, R1 (fabricated small count), R2 (stale citation), "serialise SITREP sections"
   (must fail the tightened G-ANA-8), plus two of your own aimed at the new numeric tolerance (a coordinate just
   outside tolerance; a count off by one) — each RED.
5. Ask round 1's five questions (Q1–Q5) over live HTTP against a real `cmd/braind`; report answers verbatim. No
   502s; no unsupported claim; Q1 and Q5 should now return cited answers.
6. Confirm the model no longer supplies claim time windows anywhere (prompt, parser, check).

Replace `ops/phase-6/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
