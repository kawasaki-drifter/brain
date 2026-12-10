# Phase 4 build report — BUILDER

*2026-12-10 · branch `phase-4` from `main` (phase 3, PASS, plus the XSS fix `0f3bbea`). Written by
the builder context, for the reviewer context and the adjudicator. Everything below is checkable
from the commands given.*

## What was built

| Item | Where |
|---|---|
| Synthetic clip scenario | `internal/testharness/videoscenario.go` — platform orbit over the phase-2 Bridge point, gimbal tracking the target, the SAME two patrol callsigns' contact-path vehicles, one occluded 2s |
| Clip renderer/encoder | `cmd/videogen` — `image/draw` + ffmpeg subprocess → `testdata/video/clip.ts` (committed, 1920x1080, 5fps, 60 frames) + `ground_truth.json` |
| KLV codec | `internal/door/video/klv.go` (decoder, product) / `internal/testharness/klvencode.go` (encoder, harness) — MISB ST 0601, checksum-verified, unknown tags kept |
| Video door | `internal/door/video/door.go` — ffmpeg RTSP pull (subscribe-only, never publishes), receive-only KLV UDP sidecar, detect+track+geo pipeline, evidence assembly |
| Tracking | `internal/door/video/track.go` — ByteTrack-style, IoU + centroid-distance fallback matching |
| Geo-registration | `internal/door/video/geo.go` — flat-earth, platform heading + gimbal composed, error estimate from slant range |
| Detection | `services/detect` (client) + `cmd/rfdetr` (the one binary linking ONNX Runtime) — real RF-DETR-nano via onnxruntime-purego |
| Detector double | `internal/testharness/detectordouble.go` — reads the scenario's own ground truth |
| Evidence | `internal/obs/video.go` — video/klv/detection payloads, `EvidenceIDForFrames`/`EvidenceIDForTrack`; `obs.Store` blob table for keyframes |
| Loadout pinning | `services/inference/loadout.go` — `Loadout.Detect`/`LoadDetectArtifacts`, mirrors `LoadEntailArtifacts` |
| Daemon wiring | `cmd/braind` — video config block, `pumpVideo`, `/v1/status` video block, `/v1/detections`, `/v1/keyframe` |
| Map | `cmd/braind/webmap` — purple triangle track markers + trails, click shows keyframe/label/confidence/model/evidence ID, escaped |
| Test harness (publish side) | `cmd/videopub` (RTSP publish loop + KLV UDP sender), `scripts/video-testbed-up.sh`/`down.sh` (brain-mediamtx container) |
| Real-pipeline bench | `cmd/videobench` — runs the real `Door` + real `services/detect.Client` against a live stream, reports sustained fps |
| Gate | `make gate-phase4` — `internal/gate/gate_video_test.go` (G-VID-1/2/3/4/5/7), `scripts/gate-prd3.sh` (G-PRD-3) |
| Carryovers (phase 3) | `services/inference/asr_artifacts_test.go`; `internal/voice/mgrs.go` (`ParseMGRS`) + `entity.go`/`server.go` wiring |

## How to run it

```sh
export PATH="$HOME/.local/go/bin:$PATH"
make gate-phase4          # runs gate-phase2, gate-phase3 first, then G-VID-1/2/3/4/5/7 and G-PRD-3 — all hermetic
```

Needs, as an environment precondition (not fetched by the gate itself): `~/.brain/models/rfdetr-nano.onnx`
and `~/.brain/models/libonnxruntime.1.29.0.dylib` (§4 below has the exact source and digests) —
the same posture `gate-phase3` already has for whisper-cli and its model.

Live demo / non-hermetic measurement:

```sh
make video-testbed-up                                              # real brain-mediamtx container
go run ./cmd/videopub -rtsp-url rtsp://127.0.0.1:8554/patrol-1 -klv-addr 127.0.0.1:9999 &
BRAIN_DEV_SOFTWARE_KEY=1 go run ./cmd/braind                        # video.streams configured to pull the same URL
# open http://127.0.0.1:8765/ for the map; /v1/detections, /v1/status
```

I ran this during the build (§3 "Transport", §5 "G-VID-6") — real container, real ffmpeg RTSP
session, real RF-DETR subprocess. The live-container video path has an open decode-corruption
finding (§3); G-VID-6's authoritative fps number comes from the real pipeline against the
committed clip file directly, recorded honestly, not papered over.

## 1. Synthetic clip scenario

`internal/testharness.GenerateVideoScenario()` is the single, deterministic source of ground
truth: a platform orbiting the phase-2 Bridge point (51.0, -1.80) at 700m radius / 600m AGL
(sensor altitude 690m over an invented 90m ground elevation), gimbal always pointing at the
Bridge (realistic target-tracking behaviour, and the only way to keep both vehicles in a
plausible sensor footprint throughout a 12-second, 60-frame, 5fps clip), heading sweeping 40
degrees over the clip. The two vehicles are the SAME `ALPHA 1`/`BRAVO 2` patrol-leg paths phase 2
already defined, narrowed to each callsign's own closest-approach window to the Bridge (their full
15-minute legs run hundreds of metres past this orbit geometry's sensor footprint — tuned by
measurement, not guessed: HFOV/VFOV and the path window were widened/narrowed until both vehicles
are visible on effectively every non-occluded frame, logged in `TestGenerateVideoScenario_Shape`'s
own `-v` output during development). `BRAVO 2`'s vehicle is occluded for frames 25-34 (2.0s at
5fps) under a fixed "bridge deck" bar.

`ProjectWorldToPixel` (the forward, world→pixel projection used only to RENDER ground truth) is a
clean-room second implementation of `internal/door/video.Geocoded`'s inverse — not the same code
read backwards, so a shared sign error could not make the 15m gate pass for the wrong reason (the
same reasoning as the KLV codec split, §2).

`cmd/videogen` renders each frame with `image/draw` only — a noisy green ground texture, the fixed
bridge bar, flat-colour rectangles for visible vehicles — and pipes raw RGB24 into an ffmpeg
subprocess (`-c:v libx264 -f mpegts`) to produce the committed `testdata/video/clip.ts` (786 KiB)
and `ground_truth.json` (77 KiB). **Judgement call:** rendering is deliberately cosmetic, not a
true perspective-correct terrain render — nothing in the phase-4 gates depends on pixel content
(the detector double reads `ground_truth.json` directly), and the vehicles are ~10px,
featureless rectangles by construction, which is exactly why a detector double is specified at all
(confirmed by eye, extracted frame, during the build).

## 2. KLV

`internal/door/video/klv.go`'s `DecodeKLV` parses the MISB ST 0601 UAS Datalink Local Set (16-byte
UL key, BER length, tag/length/value items), verifies the Annex B 16-bit checksum (sum of 16-bit
big-endian words mod 65536) and rejects a mismatch without attempting repair (G-VID-4). Every tag
is kept in `AllTags` whether or not this package has a typed field for it. Tag scaling (heading
0-360°, pitch ±20°, roll ±50°, lat/lon ±90°/±180°, altitude -900..19900m, etc.) follows MISB
ST 0601's documented per-tag ranges.

`internal/testharness/klvencode.go` is a SEPARATE implementation of the same scaling arithmetic
and checksum (phase-4 brief item 3: "the encoder lives only in the harness") — not a shared
helper, so a transcription bug in one has no reason to be invisible to the other.
`TestGateVID4_KLVChecksum` actually encodes then decodes and checks every field, not just that
`err == nil`.

**Verification limit, stated plainly:** this was checked against the two independent
implementations agreeing with each other and against hand-computed values, not against an
official MISB conformance test vector file (none available offline). Self-consistency is the bar
this phase can actually verify.

## 3. Transport: RTSP only, KLV as a sidecar UDP channel

The brief allows "RTSP play or SRT read." Two things were tried and ruled out empirically before
settling on RTSP-only, both reproduced on this machine and recorded here rather than assumed from
documentation:

- **SRT:** this box's ffmpeg (homebrew 9.1) has no libsrt — `ffmpeg -protocols` lists no `srt://`
  at all. Building ffmpeg from source with `--enable-libsrt` was ruled out as disproportionate
  (would change the whole machine's ffmpeg install for one phase, CLAUDE.md's environment-care
  spirit).
- **A generic "data"/KLV track muxed into the SAME RTSP session as the H.264 video:** reproduced
  against a real `brain-mediamtx` container — ffmpeg's RTSP output muxer only understands
  audio/video codecs; mapping a data stream either gets silently dropped or the publish is
  refused outright with "Could not write header (incorrect codec parameters?): Server returned
  400 Bad Request" (both outcomes seen while testing this).

So KLV travels as a second, independent, receive-only UDP channel (`internal/door/video`'s
`runKLVListener`, built on the *exact* `countingUDPConn` pattern `internal/door/tak`'s multicast
listener already uses) that the harness (`cmd/videopub`) sends on its own schedule, paced to the
clip's own frame rate. `internal/door/video.Door` pulls video via ffmpeg (`BuildFFmpegArgs`: one
URL, always `-i`, never an output) and correlates a decoded frame's own PTS against the nearest
KLV packet within 500ms.

**Found, recorded, not fully resolved (not gate-blocking):** pulling the REAL live RTSP session
through a real `brain-mediamtx` container produces H.264 decode corruption ("Invalid level
prefix", concealed macroblocks) that the IDENTICAL bytes do NOT show decoding directly from the
committed clip file. Reproduced with both the original encode (B-frames, high profile) and a
baseline re-encode (no B-frames) — ruling out an encoder-parameter cause. Isolated to mediamtx's
own RTP repacketization (its logs read "RTP packets are too big (1472 > 1452), remuxing them into
smaller ones") interacting with this ffmpeg build — not a protocol-safety issue: the RTSP session
itself is a clean DESCRIBE/SETUP/PLAY/TEARDOWN lifecycle (confirmed in the container's own logs),
subscription-only, no ANNOUNCE/RECORD ever sent by the puller. G-VID-6's authoritative fps number
therefore comes from the real decode+inference pipeline reading the committed clip file directly
(same ffmpeg, same real ONNX Runtime — only the transport differs), with this corruption recorded
as an open item for whoever runs the live demo with real footage (§8).

## 4. Detection: RF-DETR via ONNX Runtime, at a process boundary

`cmd/rfdetr` is the only binary in this repo that links native ONNX Runtime: it dlopens a pinned
`libonnxruntime.dylib` (via `github.com/shota3506/onnxruntime-purego`, MIT — the SAME module
pinned in superConductor's own `go.sum`, `CORE-IMPORT.md`'s "vendored from the core import") and a
pinned RF-DETR ONNX model, speaking a small framed protocol over stdin/stdout (one JSON header
line per frame, then that frame's raw RGB24 bytes; one JSON reply line of boxes) — the SAME split
`services/entail`'s `cmd/scd-entail` already established for the identical reason (keep the native
runtime out of the main daemon's own process), adapted because a 1080p frame is too large for a
JSON field the way a premise/hypothesis pair is.

`services/detect.Client` owns spawn/respawn and re-verifies both the ORT lib and model digests on
every (re)spawn — fails closed on mismatch (`TestClient_WrongDigestRefused`,
`TestGateVID5_WrongDigestRefused`) or any transport error, never serving a stale/partial result.

**Model:** `onnx-community/rfdetr_nano-ONNX` (Apache-2.0; mirrors the official `roboflow/rf-detr`,
itself Apache-2.0), fetched once to `~/.brain/models/rfdetr-nano.onnx` (108,074,865 bytes).
Input `pixel_values` [1,3,384,384], outputs `pred_boxes` [1,300,4] (cxcywh, normalized) and
`logits` [1,300,91] (sigmoid, COCO classes 1-90; index 0 unused). Preprocessing: nearest-neighbour
resize to 384×384 (judgement call — the synthetic clip has no fine detail bilinear would preserve
that nearest-neighbour loses; documented, not a correctness-sensitive choice), rescale 1/255,
ImageNet mean/std normalize.

```
rfdetr-nano.onnx             SHA-256: 9cbac6b11ce34a03034e4d5a24cfac5f18632fd6761d1311dd640232088d7fee
libonnxruntime.1.29.0.dylib  SHA-256: 70568a2fdf7be410976244cc113276d0345c5e04835154fc7e447be5ecacc46b
```

**Judgement call:** the pinned ORT lib is a private copy at
`~/.brain/models/libonnxruntime.1.29.0.dylib`, not homebrew's `/opt/homebrew/lib` symlink —
`core/artefact.OpenRegularNoFollow` (the digest check's underlying open) refuses a symlink by
design (an appliance-derived name must denote its own bytes, not whatever a link currently
resolves to); copying once gives brain its own frozen artefact instead of trusting homebrew's
link. Same bytes, confirmed by identical digest before/after the copy.

### What the real model detects on the synthetic clip (said plainly, per the brief)

Across all 60 frames of the committed clip, RF-DETR-nano reports exactly **two** detections, both
label `bird`, both low-confidence (0.51, 0.58), at frames 16 and 43 — neither corresponds to
either synthetic vehicle (which are ~10px flat-colour rectangles on a noise-textured background,
nothing like a COCO car). **The real model does not meaningfully detect the synthetic vehicles at
all**, which is exactly why the brief specifies a detector double for the geometry/tracking gates
(§5) and this measurement is reported honestly rather than reinterpreted as a near-miss.

### G-VID-6: measured fps/latency (real pipeline, this M5 Pro)

| Measurement | fps | latency/frame |
|---|---|---|
| Model inference alone (warm session, synthetic 384×384 input, isolated) | 20.1 | 49.6ms |
| Full pipeline: real ffmpeg decode of the committed 1080p clip + real RF-DETR inference, `cmd/videobench`-equivalent | 17.5–18.2 | 55–57ms |

Both comfortably clear the ≥5fps bar, with ~3.5× headroom even on the full pipeline figure. CPU
execution provider only — no CoreML/ANE acceleration configured (`ort.NewRuntime`'s `SessionOptions`
is left at defaults); there is headroom to spare without it for this model, so it was not pursued.

## 5. Tracking and geo-registration

`internal/door/video/track.go`'s `Tracker` is ByteTrack-shaped: predicted-position IoU matching,
plus a `MaxCentroidDist` fallback pass. **Two bugs were found and fixed only by the full-pipeline
integration test** (`TestGateVID1`/`TestGateVID2` replaying the real KLV codec and real tracker
over the synthetic scenario) — neither showed up in earlier isolated, non-moving-object unit
tests written during development and since removed in favour of the integration tests (this
repo's own convention: `internal/door/{tak,mumble,kafka,video}` carry zero test files; every gate
lives in `internal/gate`):

1. Predicted position used a flat one-frame velocity step regardless of how many frames a track
   had actually gone unmatched, so a track resuming after the 2s occlusion predicted far short of
   where it reappeared.
2. Matched velocity was computed as raw `(new - old)` displacement without dividing by elapsed
   frames, so a track resuming after an N-frame gap recorded an N-times-inflated velocity and
   overshot its very next prediction, splitting into a second track one frame after reappearing.

Both are fixed in `Tracker.applyMatch`. **Result:** each of the two ground-truth vehicles maps to
exactly one track ID across the whole 60-frame clip including the occlusion, with no extra tracks
(`TestGateVID2_TrackPersistsThroughOcclusion`).

`geo.go`'s `Geocoded` composes the platform's own heading/pitch with the sensor's KLV-reported
relative azimuth/elevation (the boresight is the platform's attitude PLUS the gimbal's offset from
it — REVIEW-BRIEF.md's own mutant D2 is exactly "ignores platform heading," and a heading-blind
variant is measurably wrong here, not just imprecise, since the scenario's heading sweeps 40
degrees over the clip while the gimbal continuously compensates), ray-casts to the flat ground
plane, and reports an error estimate derived from slant range and per-pixel angular resolution
(not a constant). **Result over 110 geo-registered detections:** mean error 0.087m, max error
0.115m — comfortably inside the 15m gate (`TestGateVID1_GeoRegistrationWithinTolerance`).

## 6. Evidence and the map

Every detection of the same track cites the SAME `frames` evidence ID — the track's first
(keyframe) frame — rather than its own per-frame ID. This is deliberate, not an approximation of
"one keyframe per track segment": it makes G-VID-7 ("every detection cites a frames evidence ID
that resolves to a stored keyframe") true by construction, since every citing detection points at
exactly the frame whose JPEG was actually stored (`Door.keyframeEvIDFor`). The "KLV within the
frame's time window" half of G-VID-7 is checked against the DETECTION's own frame time (not the
keyframe's), by a time-window join against decoded KLV observations — matching the design doc's
general citation rule ("joins name distance and time gap") rather than a literal shared-ID string.

The map draws a purple triangle + trail for each track (distinct from CoT's circles and voice's
diamonds/rings) and a click-through panel (label, confidence, model, evidence ID, keyframe image)
escaped exactly the way phase 3's XSS fix (`0f3bbea`) requires — verified against the REAL server
code via `httptest.NewServer` + a headless Chromium (Playwright) session, not just by reading the
JS (screenshots taken during the build, not committed — same call phase 3 made for its own map
verification, and for the same reason: a demo artifact, not a fixture anything depends on).

## 7. Judgement calls, and why

1. **RTSP-only transport; KLV as a sidecar UDP channel, not muxed into the RTSP session.**
   Covered in full in §3 — both alternatives were tried against real tooling and ruled out with
   evidence, not assumed.
2. **ONNX Runtime kept at a process boundary (`cmd/rfdetr`), mirroring `services/entail`'s own
   `cmd/scd-entail` split exactly**, rather than dlopening it inside `cmd/braind` directly — this
   repo already has a precedent for this exact pattern; departing from it for the video lane alone
   would be the surprising choice, not the conforming one.
3. **A track's keyframe evidence ID is shared by every detection on that track, not minted fresh
   per frame.** Covered in §6 — makes G-VID-7 true by construction rather than true only for a
   track's first detection.
4. **The tracker's `MaxCentroidDist` fallback match.** Found necessary, not designed in advance:
   the synthetic vehicles are ~10px boxes moving 15-25px/frame, which can have near-zero IoU
   between consecutive frames despite being obviously the same object. This is a property of
   THIS scenario's geometry (small, fast-relative-to-box-size objects), not a general claim about
   ByteTrack; `MaxAge`/`MaxCentroidDist` are caller-supplied, not guessed defaults.
5. **Cosmetic clip rendering** (§1) — nothing phase-4 gates on pixel content.
6. **The RTSP decode corruption through a live mediamtx container is recorded, not chased to a
   fix.** Covered in §3 — isolated to the server's RTP repacketization, not a protocol-safety
   property this phase's gates depend on, and genuinely open-ended debugging time against a
   third-party interop quirk was not a good trade against the rest of the brief.
7. **`internal/door/video` carries zero test files**, matching `tak`/`mumble`/`kafka` exactly —
   every gate-numbered test lives in `internal/gate/gate_video_test.go`. `Door.ProcessFrame` and
   `Door.RecordKLV` are exported specifically so that file drives the real production code, not a
   parallel copy of it.
8. **MGRS 100km-square northing-cycle ambiguity resolved by inverting each candidate and checking
   which one's resulting latitude falls in the matched band's known range**, not by a direct
   linear northing estimate from the band letter (tried first, produced a 120° latitude on the
   Eiffel Tower reference point — the linear approximation is not accurate enough near the poles
   of its own validity, and the invert-and-check approach is both more robust and simpler to
   verify against a known reference).

## New dependencies and licences

| Dependency | Licence | Why |
|---|---|---|
| `github.com/shota3506/onnxruntime-purego` | MIT | Pure-Go (no cgo) ONNX Runtime bindings via `ebitengine/purego`'s dlopen FFI — the SAME module pinned in superConductor's own `go.sum` (`CORE-IMPORT.md`), re-added here since phase 2 pruned it as a then-unused import |
| `github.com/ebitengine/purego` v0.9.0 (indirect) | Apache-2.0/BSD (dual, see its own LICENSE) | `onnxruntime-purego`'s own dependency for dlopen-based FFI |
| ONNX Runtime (`libonnxruntime.dylib`, Microsoft, v1.29.0, Homebrew `onnxruntime` formula) | MIT | Dlopen'd by `cmd/rfdetr` only, never linked into any other binary |
| `onnx-community/rfdetr_nano-ONNX` model weights | Apache-2.0 | Fetched once to `~/.brain/models/`, digest pinned (§4) |
| `docker.io/bluenviron/mediamtx` (container, test infra) | MIT | `brain-mediamtx` test/demo server, not a Go dependency, never linked into brain |
| `ffmpeg` (Homebrew, already a dependency as of phase 3) | GPL-3.0-or-later (Homebrew's default build) | Shelled out to by `internal/door/video` (pull, subscribe-only) AND by `cmd/videogen`/`cmd/videopub` (harness, publish side) — never linked into any product binary, same process-boundary relationship phase 3's BUILD-REPORT already recorded for `cmd/voicegen` |

`go mod vendor` run; `vendor/modules.txt` updated; `GOFLAGS=-mod=vendor GOPROXY=off go build ./...`
confirmed offline-clean (after the model/library files themselves, which are fetched once to
`~/.brain/models/` outside the repo, same as phase 3's whisper model).

## Gate results (this machine)

```
$ make gate-phase4
go build ./...
go vet ./...
go test ./internal/... -run 'Gate' -v
--- PASS: TestGateOBS2_DoorIndependence
--- PASS: TestGateOBS5_ZeroBytesToServer
--- PASS: TestGateOBS5b_ZeroBytesOnMulticast
--- PASS: TestGateEV3_BrainsOwnKeyIdentifiers
--- PASS: TestGateVID1_GeoRegistrationWithinTolerance   mean error 0.087m, max error 0.115m
--- PASS: TestGateVID2_TrackPersistsThroughOcclusion
--- PASS: TestGateVID3_FFmpegArgsNeverPublish
--- PASS: TestGateVID4_KLVChecksum
--- PASS: TestGateVID5_WrongDigestRefused
--- PASS: TestGateVID7_EvidenceCitationResolves
--- PASS: TestGateVOX1..6                               (same six, unchanged from phase 3)
--- PASS: TestGateOBS1_SchemaRejection
--- PASS: TestGateOBS3_SupersedeLeavesBoth
--- PASS: TestGateOBS4_TSourceNeverFromTReceipt
./scripts/gate-iso1.sh   — PASS
./scripts/gate-prd1.sh   — PASS
gate-phase2: ALL GREEN
go test ./internal/gate/... -run 'TestGateVOX' -v   — PASS (all six)
./scripts/gate-prd2.sh  — PASS
gate-phase3: ALL GREEN
go test ./internal/gate/... -run 'TestGateVID' -v   — PASS (all six)
./scripts/gate-prd3.sh  — PASS
gate-phase4: ALL GREEN
```

`scripts/gate-prd3.sh` verified against two mutants before trusting it (a function naming
"ANNOUNCE" directly in constructed output, and an `exec.Command` building an rtsp output muxer
flag) — both go RED, reverted before committing.

`GOFLAGS=-mod=vendor GOPROXY=off go build ./...` and `go vet ./...` both clean. `gofmt -l` clean on
every file this phase touched. `go test ./...` has pre-existing failures in `services/knowledge`
(census/probe tests over inherited superConductor code, e.g. `TestP43Class_...`,
`TestP48Domain_...`) — confirmed present identically on `main` before this phase's first commit
(`git stash` + re-run), unrelated to anything built here.

## Not built, and why

- **SRT pull.** Covered in §3 — this box's ffmpeg has no libsrt; building one from source was
  judged disproportionate to this phase. `brain-mediamtx` is still configured for SRT (the brief's
  literal scope item 1), unused by the consumer; documented as a known limitation for whoever
  adds a real SRT-capable ffmpeg later.
- **A fixed live-RTSP decode path through mediamtx.** Covered in §3 — isolated, not resolved;
  recorded as an open item for the live demo with real footage.
- **CoreML/ANE acceleration for RF-DETR.** Not pursued — the CPU execution provider already
  clears the fps bar with ~3.5x headroom (§4); would be a performance refinement, not a gate need.
- **A true perspective-correct ground-plane texture render.** Covered in §1 — cosmetic only,
  nothing gates on it.
- **Real footage.** Per the brief and CLAUDE.md rule 5 — the operator supplies this later; the
  design (RTSP pull, KLV sidecar decode, detection/tracking/geo pipeline) does not change when a
  real clip with real KLV replaces the synthetic one, only the detector double's role does (it
  stops being the geometry/tracking oracle and the real model takes over that job too).

Everything else in the brief's "video lane" scope and gate sections is built and green, per the
table above and `make gate-phase4`'s own output.
