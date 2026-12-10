# Phase 4 brief — REVIEWER, round 3

*Fresh reviewer. Read `ops/phase-4/REVIEW.md` (rounds 1–2) and `ops/phase-4/BRIEF-R3.md`. Foreground only,
no background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-4/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase4` (chains 2 and 3) with the
   testbed up.
3. Rerun round 2's mutant table (D1–D11, the live ANNOUNCE mutant, and the `services/detect` dial).
4. Attack the new scope: try at least three placements a scope rule could miss — a transitively imported
   brain package; a package reached only via an interface set in `cmd/braind`; a new brain package added
   under a path the exclusion list might match by prefix. Each must go RED.
5. Check every allow-list entry is genuinely receive-only, local subprocess or loopback server, and that no
   excluded package is in `braind`'s closure.

Replace `ops/phase-4/REVIEW.md` (earlier rounds as appendices), first line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
