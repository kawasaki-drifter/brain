# Phase 4 brief — BUILDER, round 3 (one fix)

*Written 2026-12-10 by the adjudicator after round-2 review (`ops/phase-4/REVIEW.md`, commit c11e3b5,
VERDICT: FAIL). Same process rules: foreground only, no background agents or tasks, commit as soon as green.*

## The single fix — netaudit scope

`scripts/netaudit` is run only over `./internal/door/video/...`. The reviewer hid a bare `net.Dial` inside
`services/detect` (reached through the injected `Detector` interface wired in `cmd/braind/main.go`) and no
check saw it.

1. Run netaudit over **the whole product closure**: every brain package in
   `go list -deps ./cmd/braind/...` (and any other shipped `cmd/` that is not test harness), excluding
   vendored third-party code and the test-only packages `internal/testharness`, `cmd/replay`, `cmd/videogen`
   and any other publisher/sender harness — which must be asserted to be outside `braind`'s closure, so the
   exclusion cannot hide a product path.
2. Keep the allow-list explicit and commented. Expected entries are the receive-only listeners and counted
   wrappers in the TAK, Mumble and video doors, the Kafka consumer, the loopback HTTP API server, and the
   ONNX/whisper/ffmpeg subprocess launches. Anything else fails.
3. Wire it into `make gate-phase2/3/4` so all phases' doors are covered.
4. Prove it: the reviewer's variant (dial inside `services/detect.spawnLocked`) must go RED, and so must a dial
   placed in a brain package imported only transitively (e.g. a helper in `internal/obs`).

## Done means

All three phase gates green; a "Round 3" section in `ops/phase-4/BUILD-REPORT.md` listing the audited
package set, the allow-list with a reason per entry, and both mutants RED. Commit. Stop.
