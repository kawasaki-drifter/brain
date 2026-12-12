# Phase 6 brief — REVIEWER, round 6

*Fresh reviewer. Read `ops/phase-6/REVIEW.md` (rounds 1–5) and `ops/phase-6/BRIEF-R6.md`. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6-stable`.
3. Run the committed live question set yourself; report wrongly answered (must be 0) and wrongly refused (≤ 10 %).
4. Write **10 new questions of your own** that the builder never saw — at least 3 unanswerable, 3 false-premise
   (including ones whose false premise uses a word that *does* appear somewhere in the store), 2 answerable with
   unusual phrasing, 2 numeric — and run them over live HTTP. Report each answer verbatim and whether it is right.
5. Mutants: disable each guard in turn (relevance, lexical support, absence, contentless) → RED; plus A1–A7, R1,
   R2, "serialise SITREP" → RED.
6. Check the synonym and allow-lists are reviewed data, not model output, and that no list entry lets "fired" or
   similar premise words through.
7. Q1–Q5 over live HTTP, verbatim.

Replace `ops/phase-6/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. Any wrongly answered question in step 3, 4 or 7 is a FAIL. No product code changes. Commit. Stop.
