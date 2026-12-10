# Phase 4 brief — REVIEWER, round 2

*Fresh reviewer, no memory of earlier rounds. Read `ops/phase-4/REVIEW.md` (round 1) and
`ops/phase-4/BRIEF-R2.md`; the builder's "Round 2" report section is claims to check. Foreground only, no
background agents or tasks; commit your review before you finish.*

1. `git status` clean apart from `ops/phase-4/STATUS`, or automatic FAIL.
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase4` (chains 2 and 3), with the
   `brain-mediamtx` testbed up.
3. Re-run all of `REVIEW-BRIEF.md`'s mutants D1–D7, plus: D8 keyframe keyed without the track ID (the
   round-1 bug) → G-VID-7 RED; D9 a detection cites a range that does not contain its frame → G-VID-7 RED;
   D10 a second `PutBlob` with different bytes to an existing ID succeeds → RED; D11 a publish over
   `tls.Dial` or an `http.Client` from inside `internal/door/video` → structural audit RED. Add one variant of
   your own aimed at the structural audit (e.g. the dial hidden behind an interface or a helper in another
   brain package).
4. Rerun the reviewer's round-1 collision probe on HEAD: distinct tracks must have distinct evidence IDs.
5. Confirm the live RTSP method check would fail on an ANNOUNCE (use a mutant that makes ffmpeg publish).

Replace `ops/phase-4/REVIEW.md` (round 1 kept as an appendix). First line exactly `VERDICT: PASS` or
`VERDICT: FAIL`. No product code changes. Commit. Stop.
