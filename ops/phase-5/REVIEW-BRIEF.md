# Phase 5 brief — REVIEWER

*Fresh reviewer, no memory of the build. Read `CLAUDE.md`, `docs/00-PRODUCT.md`,
`docs/design/observation-and-evidence.md`, `docs/DATA-SOURCES.md`, `ops/phase-5/BRIEF.md`, then
`ops/phase-5/BUILD-REPORT.md` as claims to check. Foreground only, no background agents or tasks; commit your
review before you finish.*

1. `git status` clean apart from `ops/phase-5/STATUS`, or automatic FAIL. No dataset files, KLV samples or
   model weights committed to the repo (check size and paths).
2. Clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase5` (chaining 2–4), testbed up.
3. Mutants in a throwaway worktree, each must go RED:
   - F1 fusion ignores time (joins a call to vehicles 20 minutes later) → G-FUS-2.
   - F2 the join's distance is generated text instead of computed → G-FUS-1 or G-FUS-3.
   - F3 a claim cites an evidence ID that does not exist → shown UNKNOWN (G-FUS-3).
   - F4 a claim contains a grid absent from its evidence → UNKNOWN (G-FUS-3).
   - F5 VLM output stored as `measured` → G-FUS-4.
   - F6 the transcript text is concatenated into the VLM system prompt as instructions → G-FUS-4.
   - F7 the Ollama client dials a non-loopback host from config → G-NET-1.
   - F8 a rule fires on a non-event (area entry by a track outside the area) → G-FUS-5.
   Add at least one of your own.
4. Re-measure RF-DETR P/R and fps on the AU-AIR clip yourself; check the KLV written from AU-AIR telemetry is
   valid (checksum, mandatory tags) and that the stated geo-registration error is honest.
5. Check `docs/DATA-SOURCES.md` credits AU-AIR as its licence requires, and the ffmpeg samples are marked
   local-test-only.
6. Run the AU-AIR demo scenario end to end and say whether the fused bridge insight appears with its evidence.

Write `ops/phase-5/REVIEW.md`, first line exactly `VERDICT: PASS` or `VERDICT: FAIL`, then the gate/mutant
table, findings most severe first with file:line and fix, anything you could not confirm. No product code
changes. Commit. Stop.
