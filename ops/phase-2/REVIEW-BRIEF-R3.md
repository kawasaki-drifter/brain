# Phase 2 brief — REVIEWER, round 3

*Fresh reviewer, no memory of earlier rounds. Read `ops/phase-2/REVIEW.md` (rounds 1 and 2) and
`ops/phase-2/BRIEF-R3.md`. The builder's "Rounds 2–3" report section is claims to check.*

**Do not start background agents or background tasks; work in the foreground and commit your review
before you finish.**

1. Confirm the working tree is clean and every fix is committed on `phase-2` (`git status` empty apart from
   `ops/phase-2/STATUS`). Uncommitted product or test changes are an automatic FAIL.
2. From a clean worktree at `phase-2` HEAD: build, vet, offline vendored build, `make gate-phase2`.
3. Mutants M1–M7 (`REVIEW-BRIEF.md`, M7 as in round 2) plus round 2's variants A and B, plus the TLS-side
   raw write. Each must go RED on a **dynamic** gate where one exists, not only the static grep.
4. Rerun the silent-client test against `brain-fts` (do not touch the old `fts` container) and confirm or
   refute the builder's numbers.

Replace `ops/phase-2/REVIEW.md` (rounds 1–2 kept as appendices). First line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. A silent-client result that is honestly partial does not by itself fail the phase if it
is recorded with evidence; a gate blind spot does. Commit. Stop.
