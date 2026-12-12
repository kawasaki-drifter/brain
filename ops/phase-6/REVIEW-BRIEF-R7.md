# Phase 6 brief — REVIEWER, round 7

*Fresh reviewer. Read `ops/phase-6/REVIEW.md` (rounds 1–6) and `ops/phase-6/BRIEF-R7.md`. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6-stable`.
3. Confirm the NLI model came from its public source (not superConductor), its licence is permissive and recorded,
   and its digest is pinned and fails closed.
4. Run the committed question set and the builder's held-out file; report both.
5. Write **12 new questions of your own** the builder never saw: 4 false-premise (including premises built from
   words that do appear in the store, and a "why" and a "how" form), 3 unanswerable, 3 answerable in unusual
   phrasing, 2 numeric. Run over live HTTP; report verbatim.
   **Pass bar across steps 4–5 combined: 0 wrongly answered; wrongly refused ≤ 10 % of should-answer cases.**
6. Mutants from BRIEF-R7 plus one of your own aimed at the premise check (a presupposition hidden in a subordinate
   clause, e.g. "What did BRAVO 2 do after the vehicles fired?") → must not be answered as if true.
7. Q1–Q5 over live HTTP, verbatim; Ask and SITREP latency.

Replace `ops/phase-6/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.

**Note (adjudicator, 16:10):** the first round-7 review attempt was lost: it put the gate run in the background and scheduled a wake-up, and the session ended with no review written. Run every command in the foreground with an explicit timeout, never schedule wake-ups, and write and commit REVIEW.md before you finish, even if some step could not be completed (say which).
