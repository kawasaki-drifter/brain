# Phase 3 brief — REVIEWER

*Fresh reviewer, no memory of the build. Read `CLAUDE.md`, `docs/00-PRODUCT.md`,
`docs/design/observation-and-evidence.md`, `ops/phase-3/BRIEF.md`, then `ops/phase-3/BUILD-REPORT.md` as
claims to check. No background agents or tasks; commit your review before you finish.*

1. `git status` on `phase-3` must be clean apart from `ops/phase-3/STATUS`; uncommitted product or test
   work is an automatic FAIL.
2. From a clean worktree at `phase-3` HEAD: build, vet, offline vendored build, `make gate-phase2` and
   `make gate-phase3`.
3. Mutants, each in a throwaway worktree, each must go RED on a dynamic gate where one exists:
   - V1 the listener sends one audio packet after joining → G-VOX-3.
   - V2 the same send issued from a separate goroutine a few seconds later → G-VOX-3.
   - V3 the speaker of one segment is taken from the previous segment → G-VOX-1.
   - V4 an entity's grid is "corrected" to the nearest bridge point → G-VOX-2.
   - V5 a transcript cites a voice observation that does not exist → G-VOX-4.
   - V6 the model digest check is skipped → G-VOX-5.
   - V7 an audio send added via a path the static grep does not name → G-PRD-2 or G-VOX-3.
   Add at least one variant of your own.
4. Read the Mumble door yourself and say whether anything could transmit audio or text.
5. Rerun the silent-client harness test and confirm or refute the builder's numbers; check no sending was
   added to product code.
6. Measure WER and real-time factor yourself on the scripted net.

Write `ops/phase-3/REVIEW.md`, first line exactly `VERDICT: PASS` or `VERDICT: FAIL`, then the gate/mutant
table, findings most severe first with file:line and fix, and anything you could not confirm. You change no
product code. Commit. Stop.
