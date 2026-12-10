# Phase 4 brief — BUILDER, round 2 (fix)

*Written 2026-12-10 by the adjudicator after `ops/phase-4/REVIEW.md` (commit 062e9aa, VERDICT: FAIL). Read it
in full first. Work on `phase-4`. Same process rules: foreground only, no background agents or tasks,
commit each fix as soon as it is green.*

## Fix 1+2 — keyframe evidence collides across tracks; `track` evidence kind unbuilt (findings 1, 2)

- Emit the spec's **`track` evidence ID** (`obs.EvidenceIDForTrack(stream, trackID, fFirst, fLast)`) for every
  track segment, and key each track segment's keyframe by that ID, so two tracks starting on the same frame
  can never share a slot. A detection cites its track segment's `track` ID (and, if you keep it, a `frames`
  ID whose range genuinely contains that detection's frame — never a one-frame range it falls outside).
- A track's frame range grows as the track continues; decide how the stored ID stays stable (e.g. one ID per
  fixed segment, a new segment ID on re-acquisition after occlusion) and record the rule in the report and
  in `docs/design/observation-and-evidence.md` §4.1.
- `PutBlob` must not silently overwrite an existing evidence ID with different content: a second write of
  different bytes to an existing ID is an error, counted.
- **Strengthen G-VID-7:** every detection's cited keyframe must belong to the **same track** that cites it,
  and every cited range must contain the citing detection's frame. Add a gate check that no evidence ID is
  shared by two distinct tracks. Prove with the reviewer's collision probe and a mutant that reverts to the
  old key (must go RED).

## Fix 3 — publish path that bypasses ffmpeg and the grep (finding 3, mutant D7)

Close it on two sides, neither of which depends on literal tokens:

1. **Live, automated half of G-VID-3.** In `make gate-phase4`, run the real `Door` (real ffmpeg) against the
   `brain-mediamtx` testbed through a local recording TCP proxy, and assert the RTSP methods brain's side sent
   are only from {OPTIONS, DESCRIBE, SETUP, PLAY, GET_PARAMETER, TEARDOWN}, and that the client→server byte
   count after PLAY is protocol-only (no RTP payload). If the testbed is not up, the gate fails, it does not
   skip.
2. **Structural audit, not text grep.** A Go program under `scripts/` or `internal/gate` that uses
   `go/packages` + `go/types` to list every call in `internal/door/**` (and anything they import from
   brain) that can open an outbound network connection or write to one (`net.Dial*`, `(*net.Dialer).Dial*`,
   `tls.Dial*`, `net/http` client methods, `Write*` on any type implementing `net.Conn` or
   `net.PacketConn`, `os/exec` with a network-looking argument), resolved by type, not by name. It fails on
   anything not on an explicit, commented allow-list (the existing receive-only listeners and the counted
   wrappers). Mutant D7 (byte-assembled request over a hand-rolled `net.Dial`) must make it fail.

## Done means

`make gate-phase4` (with gate-phase2/3) green, including the new live and structural checks; a "Round 2"
section in `ops/phase-4/BUILD-REPORT.md` with the collision probe before/after, the new mutants RED, and the
segment-ID rule. Commit. Stop.
