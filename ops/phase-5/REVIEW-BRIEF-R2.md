# Phase 5 brief — REVIEWER, round 2

*Fresh reviewer, no memory of earlier rounds. Read `ops/phase-5/REVIEW.md` (round 1) and
`ops/phase-5/BRIEF-R2.md`; the builder's "Round 2" report section is claims to check. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-5/STATUS`, or automatic FAIL; nothing from `~/.brain/datasets/`
   committed.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase5` (chaining 2–4), testbed and
   brain's Ollama (127.0.0.1:11435) up, AU-AIR dataset present.
3. Re-run round 1's mutants F1–F9; every one must go RED now, including F6 and F9.
4. Add two injection variants of your own (e.g. hostile text in a CoT remark; hostile text placed in the
   keyframe's evidence label) and confirm the request-body assertion catches each if it leaks into the system
   message.
5. Run the new AU-AIR demo-scenario check and confirm its output; confirm it reports loudly when the dataset is
   absent (rename the folder temporarily, then restore it).
6. Report the live injection behaviour of `qwen2.5vl:7b` on the AU-AIR frame as observed, honestly.

Replace `ops/phase-5/REVIEW.md` (round 1 as an appendix), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
