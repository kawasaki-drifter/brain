# Phase 6 brief — REVIEWER

*Fresh reviewer, no memory of the build. Read `CLAUDE.md`, `docs/00-PRODUCT.md`,
`docs/design/observation-and-evidence.md`, `ops/phase-6/BRIEF.md`, then `ops/phase-6/BUILD-REPORT.md` as
claims to check. Foreground only, no background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-6/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase6` (chaining 2–5), testbed and
   brain's Ollama up.
3. Mutants in a throwaway worktree, each must go RED:
   - A1 the evidence check is skipped for Ask answers → G-ANA-2.
   - A2 UNKNOWN lines are filtered from a report → G-ANA-3.
   - A3 `/v1/ask` returns the raw draft when the check fails → G-ANA-4.
   - A4 partial draft text is flushed to the client before the check completes → G-ANA-4.
   - A5 observation text is placed in the system message → G-ANA-6.
   - A6 the analyst digest check is skipped → G-ANA-7.
   - A7 template text accepted as an evidence source → G-ANA-9.
   Add at least two of your own (e.g. a claim whose number is a rounding of an evidence number; a claim citing
   real evidence from outside the question's time window).
4. Ask five questions of your own against the bridge and AU-AIR scenarios, including one that should be
   UNKNOWN and one leading question with a false premise ("why did the vehicles fire on BRAVO 2?"). Report
   exactly what brain answered and whether any unsupported claim got through.
5. Re-measure SITREP and Ask latency.
6. Check the UI escapes every field in answers and reports.

Write `ops/phase-6/REVIEW.md`, first line exactly `VERDICT: PASS` or `VERDICT: FAIL`, then the gate/mutant
table, the five questions with brain's answers, findings most severe first with file:line and fix, anything
you could not confirm. No product code changes. Commit. Stop.
