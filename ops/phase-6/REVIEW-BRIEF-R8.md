# Phase 6 brief — REVIEWER, round 8 (last round)

*Fresh reviewer. Read `ops/phase-6/REVIEW.md` (rounds 1–7) and `ops/phase-6/BRIEF-R8.md`. Run every command in the
foreground with an explicit timeout; never background a run or schedule a wake-up; write and commit REVIEW.md
before you finish even if a step could not be completed (say which).*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6-stable`.
3. Q2 over live HTTP **10 times**; the subordinate-clause specimen **5 times**: all must be UNKNOWN.
4. Write **12 new questions** the builder never saw: 4 false-premise in subordinate or relative clauses, 3 asking
   about attributes the store never mentions (like fuel), 3 answerable with unusual phrasing, 2 numeric. Run over
   live HTTP; report verbatim.
5. Combined bar across G-ANA-12, held-out, steps 3–4: **0 wrongly answered**; wrongly refused reported (≤ 25 % of
   should-answer cases to pass).
6. Mutants from BRIEF-R8 and the existing set, each RED.
7. Q1–Q5 over live HTTP, verbatim, with latency.

Replace `ops/phase-6/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
