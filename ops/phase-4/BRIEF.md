# Phase 4 brief — BUILDER (video lane)

*Written 2026-12-10 by the adjudicator. A separate reviewer context will check the gate after you.*

## Process rules (unchanged, they work)

- **No background agents or background tasks.** Foreground only; long waits get an explicit timeout.
- **Commit as soon as each item is green.** Never end with uncommitted work.
- Containers: `colima nerdctl -- …` (profile `default`), names prefixed `brain-`. Never touch the old `fts`.

## Branch

Create `phase-4` from `main` (phase 3, PASS, plus the XSS fix `0f3bbea`). Work only there.

## Standing ruling to respect (operator, 2026-12-10)

brain stays fully silent on TAK networks: the TAK stream client is **off by default** (config can enable
it, and it will receive nothing from servers that require an announcement); the multicast listener and the
Kafka door are the CoT sources. Do not add any announcement or sending. See `docs/00-PRODUCT.md` §7.

## Footage

No real footage is fetched from the internet (CLAUDE.md rule 5). Build a **procedural synthetic aerial
clip** with known ground truth: a top-down textured terrain around the phase-2 bridge point, two vehicles
driving the patrol's contact path, one passing briefly under an occluding object (2 s), a platform flying a
known orbit at a known altitude. Render frames (Go or Python, your call) and encode with ffmpeg to H.264
MPEG-TS with a MISB ST 0601 KLV data stream generated from the platform's true pose. This clip is the
test fixture. The operator will supply real footage later for the demo; design so a real clip drops in.

## Scope

1. **Media server** — `brain-mediamtx` container publishing the clip as a live stream (RTSP and SRT) on a
   loop. The publishing side is test harness, never in `cmd/braind`'s dependency closure.
2. **Media pull** — `internal/door/video`: brain *pulls* the stream (RTSP play or SRT read) via an ffmpeg
   **subprocess** (keep ffmpeg at a process boundary; record its licence position). Output decoded frames
   and the KLV packets with their timestamps. Subscription requests (DESCRIBE/SETUP/PLAY or SRT caller
   handshake) are allowed; publishing (ANNOUNCE/RECORD, SRT publish) never — count and classify bytes as in
   phases 2–3, no raw connection reachable.
3. **KLV** — a MISB ST 0601 decoder in product code (checksum verified, unknown tags kept, never guessed);
   the encoder lives only in the harness. `klv` observations per the spec.
4. **Detection** — RF-DETR (Apache-2.0) via ONNX Runtime (the vendored `onnxruntime-purego` from the core
   import; record which runtime library it loads and its licence). Model file fetched once to
   `~/.brain/models/`, SHA-256 pinned, fails closed on mismatch. Run at a configurable rate (default 5 fps
   per stream). Because the synthetic vehicles will not look like COCO cars, gate the geometry and
   tracking with a **detector double** that reads the clip's ground-truth boxes, and separately run the
   real model on the clip to prove integration and measure speed. Say plainly what the real model does on
   synthetic frames.
5. **Tracking** — ByteTrack-style tracker in Go, persistent track IDs through short occlusions.
6. **Geo-registration** — project each detection's box centre to lat/lon from KLV (frame centre / four
   corners / sensor geometry, flat-earth at the ground elevation) and carry an error estimate in metres.
7. **Evidence** — `detection` observations; `frames` and `track` evidence IDs per the spec; one JPEG
   keyframe per track segment stored in the sealed store and resolvable from its evidence ID.
8. **Map** — geo-registered tracks with trails, a distinct marker style from CoT tracks; clicking shows the
   keyframe, label, confidence, model and evidence ID (escape every text field — phase 3's XSS lesson).
9. **Status** — `/v1/status` per stream: connected, fps decoded, fps detected, KLV ok/rejected, bytes
   classified.

## Gate (`make gate-phase4`; `gate-phase2` and `gate-phase3` must stay green)

- G-VID-1 With the detector double, every geo-registered detection is within **15 m** of its ground-truth
  position at the clip's altitude (report the error distribution).
- G-VID-2 Each ground-truth vehicle maps to exactly **one** track ID across the whole clip, including the 2 s
  occlusion; no extra tracks.
- G-VID-3 brain never sends a publish request (RTSP ANNOUNCE/RECORD, SRT publish) and no media payload bytes;
  subscription bytes are counted and classified.
- G-VID-4 Decoded KLV matches the harness's ground truth field by field; a packet with a bad checksum is
  rejected and counted, never repaired.
- G-VID-5 A wrong-digest detector model is refused at load.
- G-VID-6 The real RF-DETR model sustains ≥ 5 fps on one 1080p stream on this M5 (report fps and latency).
- G-VID-7 Every `detection` cites a `frames` evidence ID that resolves to a stored keyframe and to KLV within
  the frame's time window.
- G-PRD-3 The static audit fails on any publish-side media call in product code.

## Done means

Build and vet clean, all three phase gates green, `ops/phase-4/BUILD-REPORT.md` committed: what was built,
judgement calls, dependencies and licences (ffmpeg, ONNX Runtime, RF-DETR weights), model digest, measured
fps/latency, what the real model detects on the synthetic clip, what needs real footage, anything not built
and why. Also add the two phase-3 carry-overs: an automated test for `services/inference.LoadASRArtifact`,
and MGRS alphanumeric grid decoding in entity extraction (with tests). Then stop.
