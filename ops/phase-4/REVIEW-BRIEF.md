# Phase 4 brief — REVIEWER

*Fresh reviewer, no memory of the build. Read `CLAUDE.md`, `docs/00-PRODUCT.md`,
`docs/design/observation-and-evidence.md`, `ops/phase-4/BRIEF.md`, then `ops/phase-4/BUILD-REPORT.md` as
claims to check. No background agents or tasks; commit your review before you finish.*

1. `git status` on `phase-4` clean apart from `ops/phase-4/STATUS`; uncommitted product or test work is an
   automatic FAIL.
2. From a clean worktree at HEAD: build, vet, offline vendored build, `make gate-phase2`, `gate-phase3`,
   `gate-phase4`.
3. Mutants in a throwaway worktree, each must go RED on a dynamic gate where one exists:
   - D1 the video door sends an RTSP ANNOUNCE after PLAY → G-VID-3.
   - D2 geo-registration ignores platform heading → G-VID-1.
   - D3 the tracker drops a track after 1 s unmatched (shorter than the occlusion) → G-VID-2.
   - D4 a bad-checksum KLV packet is accepted → G-VID-4.
   - D5 the detector digest check is skipped → G-VID-5.
   - D6 a detection cites a frame range with no stored keyframe → G-VID-7.
   - D7 a publish call added on a path the static grep does not name → G-PRD-3 or G-VID-3.
   Add at least one variant of your own.
4. Read the video door yourself: could anything publish media or send more than a subscription needs?
5. Measure G-VID-6 fps yourself; say what the real RF-DETR detects on the synthetic clip.
6. Check the map panel escapes every network-origin field (KLV strings, labels, stream names).
7. Confirm the phase-3 carry-overs landed with tests (ASR loadout pin test; MGRS alphanumeric decoding).

Write `ops/phase-4/REVIEW.md`, first line exactly `VERDICT: PASS` or `VERDICT: FAIL`, then the gate/mutant
table, findings most severe first with file:line and fix, anything you could not confirm. No product code
changes. Commit. Stop.
