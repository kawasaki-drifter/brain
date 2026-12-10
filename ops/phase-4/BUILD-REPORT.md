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

## Round 2 (2026-12-10, fix brief after REVIEW.md, commit 062e9aa, VERDICT: FAIL)

Three findings, three fixes. All verified RED-before/GREEN-after on the actual code, not reasoned
about — commands given below are exactly what was run.

### Fix 1+2 — keyframe evidence collision (finding 1) + unimplemented `track` evidence kind (finding 2)

**Root cause, restated:** `Door.keyframeEvIDFor` minted a keyframe's evidence ID with
`obs.EvidenceIDForFrames(streamID, firstFrame, firstFrame)` — a key with no trackID in it. Two
distinct tracks starting on the same frame of the same stream (exactly this phase's own fixture:
both `v1`/`v2` visible from frame 0) produced the identical string, and the second track's write
silently clobbered the first's keyframe.

**Fix:** every detection now cites the design doc's `track` evidence kind
(`obs.EvidenceIDForTrack(streamID, trackID, fFirst, fLast)`, already defined in phase 1, never
called from product code until now), not `frames`. `DetectionPayload.FramesEvID` is renamed to
`TrackEvID` (`track_evidence_id`); `Door.keyframeEvIDFor` mints it once per TrackID, at that
track's first detection, with `fFirst == fLast ==` that first frame, and never recomputes it as
the track continues. Full rationale for why the ID is minted once and never updated (it is BOTH
the keyframe blob's storage key AND the one citation every detection on the track shares; both
need stability) is in `obs.EvidenceIDForTrack`'s doc comment and
`docs/design/observation-and-evidence.md` §4.1.1.

**Segment-ID rule** (brief's explicit ask — "decide how the stored ID stays stable"): one evidence
ID per TrackID, for the TrackID's whole life. This tracker's occlusion survival
(`Tracker.Update`'s `missedFrames <= MaxAge` check, unchanged this round) already keeps a track's
TrackID constant across a short gap — G-VID-2's own guarantee — so the SAME evidence ID covers the
detections before and after the occlusion with zero extra code. A track NOT recovered within
`MaxAge` is dropped, and the tracker assigns a brand-new TrackID on reappearance (a new object, as
far as it can tell); that new TrackID naturally mints a brand-new, non-colliding evidence ID with
a fresh first frame. That is "a new segment ID on re-acquisition after occlusion," and it falls
straight out of the existing tracker behavior rather than needing a second code path.

**G-VID-7 strengthened** (brief's explicit ask): it now additionally (a) independently re-derives
each detection's expected evidence ID from that track's OWN first-seen frame (observed from the
emitted detections themselves, not trusted from the field under test) and fails if the cited ID
doesn't match exactly, and (b) explicitly checks no evidence ID is cited by two distinct TrackIDs
(the reviewer's own collision probe, now run on every gate invocation).

**Collision probe, before/after** (ground truth: `internal/testharness.GenerateVideoScenario`,
both vehicles visible from frame 0):

```
BEFORE (REVIEW.md, HEAD 062e9aa — real code, unmodified):
  evidence ID "ev:frames:patrol-1#0-0" is shared by 2 DISTINCT tracks: map[t1:true t2:true]
  distinct evidence IDs: 1, distinct tracks: 2

AFTER (this fix, same scenario, same real Door code):
  distinct evidence IDs: 2, distinct tracks: 2   (no collision)
```

**Mutant, RED**: reverting `keyframeEvIDFor` to the old key
(`obs.EvidenceIDForFrames(streamID, firstFrame, firstFrame)`, no trackID) was applied to a scratch
copy and run against `TestGateVID7_EvidenceCitationResolves`:

```
--- FAIL: TestGateVID7_EvidenceCitationResolves
    frame 0 track t1: cited evidence ID "ev:frames:patrol-1#0-0", want "ev:track:patrol-1/t1#0-0" ...
    frame 0 track t2: cited evidence ID "ev:frames:patrol-1#0-0", want "ev:track:patrol-1/t2#0-0" ...
    [... every subsequent frame of both tracks ...]
    evidence ID "ev:frames:patrol-1#0-0" is shared by 2 DISTINCT tracks (collision): map[t1:true t2:true]
FAIL
```

Both the independent-recomputation check and the explicit collision check fail on the mutant, as
designed; reverted before committing.

### `PutBlob` no longer silently overwrites (brief's explicit ask, closing finding 1's blast radius at the store layer too)

`internal/obs/store.go`'s `PutBlob` used an unconditional `INSERT ... ON CONFLICT DO UPDATE`. It
now reads the existing blob (if any) first: identical bytes under an existing ID is accepted as
idempotent (a caller retrying after a transient error should not be penalized), but DIFFERENT
content under an existing ID is refused (`ErrBlobConflict`) and counted (`Store.BlobConflicts()`),
leaving the original blob untouched. New gate: `TestGateOBS6_BlobConflictNeverOverwrites`
(`internal/obs/gate_test.go`) — writes once, re-writes the SAME bytes (accepted, conflict count
stays 0), then writes DIFFERENT bytes under the same ID (refused, conflict count becomes 1, and
`GetBlob` still returns the ORIGINAL bytes). Added to `docs/design/observation-and-evidence.md`
§5 as G-OBS-6.

### Fix 3 — publish path that bypasses ffmpeg and the grep (finding 3, mutant D7)

Closed on both sides the brief asked for, neither keyed off literal tokens:

**1. Live, automated half of G-VID-3.** New: `internal/testharness/rtspproxy.go`
(`RTSPRecordingProxy`, `ByteCountingProxy`'s sibling — a transparent TCP relay that RECORDS the
client→server byte stream instead of only counting it) and
`internal/gate/gate_video_live_test.go` (`TestLiveVID3_RealFFmpegNeverSendsPublishMethods` — real
`internal/door/video.Door`, real ffmpeg subprocess, pointed at the recording proxy in front of a
real `brain-mediamtx` container). It parses every RTSP request line the client side actually sent
and asserts the method set is `{OPTIONS, DESCRIBE, SETUP, PLAY, GET_PARAMETER, TEARDOWN}` and
that no byte after the first `PLAY` request looks like an RTSP interleaved binary frame (`$`,
RFC 2326 §10.12 — the shape RTP payload takes when sharing the TCP connection; a pulling client
must never originate one). New orchestration script `scripts/gate-video-live.sh` brings the
testbed and a real publisher (`cmd/videopub`) up, runs exactly this test, and always tears both
down (`trap ... EXIT`) — propagating failure, never swallowing it. Per the brief: an empty or
incomplete capture is `t.Fatal`/`t.Error`, never `t.Skip` — verified by hand both ways: with the
container running, `TestLiveVID3_...` passes against real ffmpeg (methods seen:
`[OPTIONS DESCRIBE SETUP PLAY ...]`); with the container removed, it fails loudly
("no bytes captured ... this gate FAILS, it does not skip") rather than reporting a false green.
Named so it does NOT match `gate_video_test.go`'s own `-run 'TestGateVID'` invocation (which runs
hermetically, before the live script brings the container up) — `Makefile`'s `gate-phase4` target
runs the hermetic `TestGateVID*` tests first, then `scripts/gate-video-live.sh` separately.

**2. Structural, type-resolved audit.** New: `scripts/netaudit` (`go/packages` + `go/types`,
new dependency `golang.org/x/tools` — BSD-3-Clause, same licence family as the stdlib's own
sibling repos, vendored, dev-tool-only, never linked into any product binary). It loads
`internal/door/video` and whatever it imports from `brain/...` (just `internal/obs`) WITH type
information, and for every call expression in non-test source resolves — by `go/types`, never by
source text — whether it is: a direct call to a known network-dial function/method (`net.Dial*`,
`(*net.Dialer).Dial*`, `crypto/tls.Dial*`, `net/http`'s `Get`/`Post`/`Head`/`PostForm`/
`(*Client).Do` etc.), an `os/exec.Command`/`CommandContext` call (always required to carry an
explicit allow marker, never inferred safe from its argument text), or a call to a `Write*`-named
method whose receiver's STATIC type implements `net.Conn` or `net.PacketConn` (checked via
`types.Implements` against the real interface types loaded from package `net`, not by the
receiver's declared name — this is what makes it immune to a renamed import alias or a locally
wrapped type). Anything flagged fails UNLESS its source line carries a `-allow:` marker comment;
the tool recognizes the existing `gate-prd1-allow:` marker on `internal/door/video`'s
`countingUDPConn` write methods (already present, reused rather than inventing a second
convention) plus a new `netaudit-allow:` marker added to the one legitimate
`exec.CommandContext(ctx, "ffmpeg", BuildFFmpegArgs(...)...)` call in `door.go`.

Verified against the review's own mutant shape before trusting it: a goroutine added to
`runFFmpeg` that `net.Dial`s the RTSP host directly and `.Write()`s a hand-assembled
`ANNOUNCE`-shaped request, never touching `exec.Command`/`BuildFFmpegArgs` or any forbidden
literal token (REVIEW.md's exact D7) —

```
netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:
  .../door.go:176:16: net.Dial — opens an outbound network connection
  .../door.go:182:3: *.Write(...) — writes to a net.Conn/net.PacketConn-implementing value
  .../door.go:184:9: os/exec.CommandContext — spawns a subprocess ...
```

— goes RED exactly where D7 sailed through `go build`, `gate-prd3.sh`, and
`TestGateVID3_FFmpegArgsNeverPublish` clean (REVIEW.md's own finding). Reverted before committing.
Also verified it does NOT false-positive on ordinary package-level calls shaped like a method
(`os.WriteFile`, which matched the naive version of the `Write*`-regex check before the audit was
taught to recognize a package-qualifier selector and skip it) and that removing the
`gate-prd1-allow:` marker from `countingUDPConn`'s own `c.udp.Write(b)` line makes the tool flag
that exact line, confirming the allow-list path is load-bearing, not merely present.

`Makefile`'s `gate-phase4` target now runs, in order: the hermetic `TestGateVID*` suite,
`gate-prd3.sh` (unchanged), `go run ./scripts/netaudit ./internal/door/video/...`, then
`scripts/gate-video-live.sh` (brings the testbed up, runs the live check, tears it down). Full
chain verified green end to end on this machine, including clean container teardown afterward
(`colima nerdctl -- ps -a` shows no `brain-mediamtx` left over).

### New dependency and licence (round 2)

| Dependency | Licence | Why |
|---|---|---|
| `golang.org/x/tools` (`go/packages`, `go/types` use only) | BSD-3-Clause | `scripts/netaudit`'s structural audit — a dev-time tool under `scripts/`, never imported by any product binary |
| `golang.org/x/mod`, `golang.org/x/sync` (indirect, pulled in by `golang.org/x/tools`) | BSD-3-Clause | transitive, same dev-tool-only boundary |

`go mod vendor` run; `vendor/modules.txt` updated; `GOFLAGS=-mod=vendor GOPROXY=off go build ./...`
and `go vet ./...` both confirmed clean offline after vendoring (same posture as every prior
phase's new dependency).

### Gate results (round 2, this machine)

```
$ export PATH="$HOME/.local/go/bin:$PATH" GOFLAGS=-mod=vendor GOPROXY=off
$ make gate-phase4
... (gate-phase2, gate-phase3 unchanged, ALL GREEN) ...
go test ./internal/gate/... -run 'TestGateVID' -v
--- PASS: TestGateVID1_GeoRegistrationWithinTolerance   mean error 0.087m, max error 0.115m
--- PASS: TestGateVID2_TrackPersistsThroughOcclusion
--- PASS: TestGateVID3_FFmpegArgsNeverPublish
--- PASS: TestGateVID4_KLVChecksum
--- PASS: TestGateVID5_WrongDigestRefused
--- PASS: TestGateVID7_EvidenceCitationResolves
./scripts/gate-prd3.sh
gate-prd3: PASS — no publish-side media call reachable in brain's product video code
go run ./scripts/netaudit ./internal/door/video/...
netaudit: PASS — no un-allow-listed outbound-network-capable call in scope
./scripts/gate-video-live.sh
video-testbed-up: ...
--- PASS: TestLiveVID3_RealFFmpegNeverSendsPublishMethods
gate-phase4: ALL GREEN
```

Also re-ran `go test ./internal/... -run 'Gate' -v` (the full phase2+3+4 hermetic sweep) and
`internal/obs`'s own `TestGateOBS6_BlobConflictNeverOverwrites` — all green. `gofmt -l` clean on
every file this round touched. `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` and `go vet ./...`
both clean.

`go test ./...` (no `-run` filter, no live testbed) still has the SAME pre-existing,
unrelated-to-this-phase failures `go build`/`git stash` already showed present on `main` before
phase 4's first commit (`services/knowledge`'s inherited census/probe tests, and — not previously
enumerated in this report, but confirmed identically present on an unmodified `phase-4` HEAD via
`git stash` — `api/grounding`'s own fixture-dependent tests, e.g. ones that read a shipped
grounding corpus not present on this machine). It also now fails
`TestLiveVID3_RealFFmpegNeverSendsPublishMethods` when run bare, because that test's whole point
(per the brief) is to fail, not skip, when its live testbed precondition isn't met — this is by
design, the same way the pre-existing failures are pre-existing: `go test ./...` without
preconditions was never a green command on this repo, and `make gate-phase4` (which brings the
testbed up itself) is the command this phase's "done" is measured against.

### Judgement calls (round 2)

1. **The track evidence ID is minted once, at mint time, with `fFirst == fLast ==` the track's
   first frame, and never recomputed as the track's frame range grows.** Covered above in full —
   the ID is a stable key for two different jobs (blob storage key, shared citation), both of
   which break if it changes mid-track. `docs/design/observation-and-evidence.md` §4.1.1 records
   this as the kind's intended reading: `track`'s resolution is by trackID identity, not by
   frame-range containment the way `frames` works.
2. **`PutBlob`'s identical-bytes re-write is accepted, not just "any second write is an error."**
   A caller retrying after a transient I/O error (timeout, disk full, etc.) re-sending the exact
   same keyframe must not be treated as a collision; only a DIFFERENT payload under an existing ID
   is evidence of an actual key collision.
3. **The live RTSP check's allow-list is {OPTIONS, DESCRIBE, SETUP, PLAY, GET_PARAMETER,
   TEARDOWN}, not a narrower set.** `GET_PARAMETER` is mediamtx's / ffmpeg's own keep-alive
   mechanism during a long pull and is not publish-shaped; excluding it would make the gate flaky
   on a real long-running session without closing any actual gap CLAUDE.md rule 3 cares about.
4. **`scripts/netaudit`'s scope is `internal/door/video/...` only (which pulls in
   `internal/obs` transitively), not the whole repo.** The brief's own wording scopes fix 3's
   structural audit to "every call in `internal/door/video/**` (and anything they import from
   brain)" — widening it repo-wide would require building an allow-list for every other door's
   already-reviewed, already-gated write paths (TAK's `countingConn`, Mumble's receive-only
   listener) with no round-2 finding motivating that scope increase; narrow and precise beats
   broad and newly-noisy for a tool whose failure mode is a hard gate stop.
5. **`os/exec.Command`/`CommandContext` is ALWAYS flagged by `scripts/netaudit` unless
   allow-listed, never cleared by inspecting its arguments.** A "network-looking argument"
   heuristic would have to special-case brain's OWN legitimate ffmpeg call (whose arguments
   legitimately include an `rtsp://` URL) while still catching a disguised one — an explicit,
   human-reviewed allow marker on the one legitimate call site is simpler and cannot be fooled by
   argument obfuscation the way a content heuristic could.

## Round 3 (2026-12-10, fix brief after REVIEW.md round 2, commit c11e3b5, VERDICT: FAIL)

Round 2's judgement call 4 above is exactly what round 2's own review (REVIEW.md Finding 1)
proved wrong: narrowing `scripts/netaudit`'s scope to `internal/door/video/...` left a
one-import-hop gap big enough to hide `services/detect` — the real, already-wired-in `Detector`
backend `cmd/braind/main.go:169` injects into every video `Door` — from the one check built
specifically to catch a dial that doesn't use a literal token. The reviewer's own mutant (a bare
`net.Dial` inside `services/detect.Client.spawnLocked`) sailed through `go build`, `gate-prd3.sh`,
and the round-2-scoped `netaudit` alike. The brief for this round is one fix: stop scoping the
structural audit by door, and audit brain's whole product closure instead — so the next backend
swapped behind any interface, anywhere in that closure, cannot repeat this.

### The fix — whole-closure scope, asserted, not just trusted

New: `scripts/netaudit-scope.sh`. It computes the audited package set as `go list -deps
./cmd/braind/...` filtered to `brain/*` packages — every door (`tak`, `kafka`, `mumble`, `video`)
and every service any of them import, transitively, however many hops away — **union**
`brain/cmd/rfdetr`. The union is necessary: `cmd/rfdetr` is real, shipped product code (exactly
as `scripts/gate-prd3.sh`'s own `PRODUCT_DIRS` already treats it — that script scoped itself to
`internal/door/video services/detect cmd/rfdetr cmd/braind` since round 1), but it is reached by
`exec.Command` at runtime, never by Go import, so `go list -deps` cannot find it on its own; a
pattern scoped to it alone has no `net` package loaded into the graph at all (see the
`scripts/netaudit` change below). `go list -deps ./cmd/braind/...` resolves to:

```
brain/api/envelope brain/api/grounding brain/api/prompts brain/cmd/braind brain/core/artefact
brain/core/opaque brain/core/wallablate brain/internal/door/kafka brain/internal/door/mumble
brain/internal/door/tak brain/internal/door/video brain/internal/obs brain/internal/sealkey
brain/internal/voice brain/services/agent brain/services/detect brain/services/inference
brain/services/router brain/services/seal
```

Before trusting the brief's named exclusions (`internal/testharness`, `cmd/replay`,
`cmd/videogen`, and "any other publisher/sender harness" — which, read against this repo, also
means `cmd/patrolgen`, `cmd/voicegen`, `cmd/videopub`, `cmd/videobench`: none of them are imported
by anything in `cmd/braind`'s own source, all of them exist specifically to stand in for an
external party — TAK server, ATAK device, Mumble/whisper fixture generator, or the RTSP media
server's own publisher — so brain itself can be built, gated and demoed without ever touching a
real one), the script **asserts** the exclusion rather than assuming it: it greps the computed
dependency list for each excluded package's import path and fails loudly, by name, if any of
them has become reachable from `cmd/braind`. Confirmed by hand — temporarily adding
`"brain/internal/testharness"` to `cmd/braind/main.go`'s own imports makes
`scripts/netaudit-scope.sh` fail with "IS reachable from cmd/braind's own import graph now" before
it ever runs `netaudit` itself; reverted before committing. This is what the brief's "which must
be asserted to be outside braind's closure, so the exclusion cannot hide a product path" asks for
literally, not just a comment claiming it.

`scripts/netaudit` itself got one robustness fix, not a scope change: `findNetInterfaces` used to
`os.Exit(1)` if package `net` wasn't loaded into the graph at all, which is correct for the
round-2 invocation (video always pulls in `net`) but wrong in general — a pattern set with no
`net` import anywhere (e.g. `cmd/rfdetr` audited alone) isn't a tool failure, it just means the
`Write`-on-`net.Conn` heuristic has nothing to check, which `implementsEither`'s existing nil-
interface skip already handles correctly once the fatal exit is removed. `Makefile`'s three gate
targets (`gate-phase2`, `gate-phase3`, `gate-phase4`) all now call `scripts/netaudit-scope.sh`
directly in place of the old door-scoped `go run ./scripts/netaudit ./internal/door/video/...`
line — per the brief's item 3, so a bare `make gate-phase2` or `make gate-phase3` gets the same
whole-closure coverage, not only the full chain through `gate-phase4`.

### The allow-list, every entry, with its reason

Widening the scope to the whole closure surfaced every outbound-network-capable call site in it,
not just the one `internal/door/video` already allow-listed. Each got a `netaudit-allow:` (or, for
the pre-existing door write-paths, the already-recognized `gate-prd1-allow:`) comment on its own
call-site line — `scripts/netaudit`'s `lineAllowListed` already accepts both markers,
deliberately, rather than inventing a second convention:

| Call site | Marker reason |
|---|---|
| `internal/door/tak/door.go` `net.DialTimeout` | The TAK door's one dial, to the receive-only CoT feed; every write on the resulting conn was already `gate-prd1-allow`-marked (round 1). |
| `internal/door/mumble/client.go` `net.DialTimeout` | The Mumble door's one dial, to the receive-only voice feed; same existing write-path markers apply. |
| `internal/door/video/door.go` `exec.CommandContext("ffmpeg", ...)` | Unchanged from round 2 — the one ffmpeg pull, argv built only by `BuildFFmpegArgs` (never an output URL). |
| `internal/voice/asr.go` `exec.Command(t.BinPath, ...)` | The one `whisper-cli` spawn — local ASR subprocess, no network-shaped arguments. |
| `services/detect/client.go` `exec.Command(rfdetrBin, ...)` | The one `rfdetr` spawn — local ONNX detector subprocess, both artifacts' digests re-verified immediately above this line on every (re)spawn. **This is the exact call site REVIEW.md Finding 1 asked for** — `services/detect` is now in scope, and this is the one legitimate network-shaped (subprocess) call in it; the reviewer's own mutant (a bare `net.Dial` a few lines below it) has no marker and goes RED (proof below). |
| `services/inference/{artefact_binding,complete,embed,engine_identity,ollama,ollama_code,ollama_summarise}.go`, seven `*.client.Do(req)` call sites | `services/inference` is a core-inherited package (`docs/CORE-IMPORT.md` L1: brain imports it unchanged from superConductor's pinned core) whose `ollamaProvider`/`Do` call sites back brain's dormant chat/completion verbs — **`cmd/braind` never calls any of them.** The only `services/inference` functions `cmd/braind/main.go` calls are `ResolveLoadoutPath`, `LoadASRArtifact` and `LoadDetectArtifacts` (lines 106, 107, 142, 143) — all three are pure config/filesystem reads, no network. Judgement call, recorded here rather than asked as a question (CLAUDE.md rule 9): these seven calls are real, but they are to a loopback engine endpoint CLAUDE.md rule 2 explicitly permits ("brain's... own Ollama port when one is needed"), not to brain's publish surface rule 3 is about, and are unreachable from any code path `cmd/braind` actually runs today. Allow-listing them (rather than excluding `services/inference` from scope, which the brief does not authorize) keeps the gate meaningful — a NEW network call added anywhere else in this package still reds — while not failing the whole product closure on dead-for-brain code inherited wholesale from the core. |

Kafka's door (`internal/door/kafka`) needed no new marker: its one network-facing call,
`kgo.NewClient`, is a third-party library call (`github.com/twmb/franz-go`, vendored, not a
`brain/*` package `netaudit` visits), and the brief's own expected-entries list names it as a
"Kafka consumer" precisely because `Door.Run` only ever uses `Consume*` options and
`PollFetches`/`EachRecord` — never `kgo.Record{}`/`Produce*` — which `scripts/gate-prd1.sh`
already asserts by name. `cmd/braind`'s loopback HTTP API server (`http.Server.ListenAndServe`,
`cmd/braind/server.go`) needed no marker either: it is a listener, not a dial, and its one
`http.ResponseWriter.Write` call (`server.go:420`) does not satisfy `net.Conn` (the interfaces
share no method set), so `netaudit`'s type-resolved check correctly never flags it — both are
true by construction, not because anything was hidden.

### Proof — both required mutants, applied and reverted

**1. The reviewer's round-2 variant, reproduced exactly:** a bare, goroutine-wrapped
`net.Dial("tcp", "127.0.0.1:8554")` added inside `services/detect.Client.spawnLocked`, no literal
forbidden token anywhere.

```
$ go build ./...                                          # clean
$ ./scripts/gate-prd3.sh                                  # gate-prd3: PASS (misses it, as REVIEW.md found)
$ go run ./scripts/netaudit ./internal/door/video/...     # netaudit: PASS (round-2 scope misses it, as REVIEW.md found)
$ ./scripts/netaudit-scope.sh                              # netaudit: FAIL
netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:
  services/detect/client.go:68:25: net.Dial — opens an outbound network connection
```

Reverted before committing.

**2. A dial in a brain package imported only transitively**, per the brief's own example: a
goroutine added to `internal/obs.(*Store).Close` (reached from `cmd/braind` only via
`internal/door/video` → `internal/obs`, never directly) doing `net.Dial("tcp", "127.0.0.1:9")`.

```
$ go build ./...                                          # clean
$ ./scripts/netaudit-scope.sh                              # netaudit: FAIL
netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:
  internal/obs/store.go:378:25: net.Dial — opens an outbound network connection
```

(This one was already visible under the round-2, video-only scope too, since
`internal/door/video` already imports `internal/obs` directly — included here because it is the
brief's own named example, not because it demonstrates the scope widening by itself; mutant 1 is
the one that demonstrates the widening.) Reverted before committing.

### Gate results (round 3, this machine)

```
$ export PATH="$HOME/.local/go/bin:$PATH" GOFLAGS=-mod=vendor GOPROXY=off
$ make gate-phase2   # ... ./scripts/netaudit-scope.sh → netaudit: PASS ...         gate-phase2: ALL GREEN
$ make gate-phase3   # ... ./scripts/netaudit-scope.sh → netaudit: PASS ...         gate-phase3: ALL GREEN
$ make gate-phase4   # ... ./scripts/netaudit-scope.sh → netaudit: PASS ...
                     # ... TestLiveVID3_RealFFmpegNeverSendsPublishMethods PASS ...   gate-phase4: ALL GREEN
```

All three chained (`make gate-phase4` runs `gate-phase2` and `gate-phase3` first) — full output
matches line for line with round 2's, plus the new `netaudit-scope.sh` lines reporting PASS in
each of the three targets. `go build ./...` and `go vet ./...` clean; `gofmt -l` clean on every
file this round touched. Container teardown after `gate-phase4` confirmed clean
(`colima nerdctl -- ps -a` shows no `brain-mediamtx`). `go test ./...` (no live testbed) has the
same pre-existing, unrelated-to-this-phase failures as round 2 (`services/knowledge`,
`api/grounding`) plus the same by-design `TestLiveVID3...` failure when run without its live
precondition — nothing new.

### Audited package set (final)

`brain/api/envelope`, `brain/api/grounding`, `brain/api/prompts`, `brain/cmd/braind`,
`brain/core/artefact`, `brain/core/opaque`, `brain/core/wallablate`, `brain/internal/door/kafka`,
`brain/internal/door/mumble`, `brain/internal/door/tak`, `brain/internal/door/video`,
`brain/internal/obs`, `brain/internal/sealkey`, `brain/internal/voice`, `brain/services/agent`,
`brain/services/detect`, `brain/services/inference`, `brain/services/router`,
`brain/services/seal`, `brain/cmd/rfdetr` — the first nineteen from `go list -deps
./cmd/braind/...`, the twentieth added explicitly for the reason above. Asserted outside this set,
every run: `brain/internal/testharness`, `brain/cmd/replay`, `brain/cmd/videogen`,
`brain/cmd/patrolgen`, `brain/cmd/voicegen`, `brain/cmd/videopub`, `brain/cmd/videobench`.

### Judgement calls (round 3)

1. **`services/inference`'s seven Ollama HTTP client call sites are allow-listed, not excluded
   from scope.** Covered in the allow-list table above in full — they are real but unreachable
   from anything `cmd/braind` calls today, and CLAUDE.md rule 2 permits brain's own local Ollama
   use; allow-listing (rather than narrowing the audited package set to dodge them) keeps the gate
   able to catch a NEW call added to that package later.
2. **`cmd/rfdetr` is added to the audited set by name, not discovered.** `go list -deps` cannot
   find a subprocess target reached by `exec.Command` with a runtime-configured path; the brief
   treats it as product code (so does `scripts/gate-prd3.sh`, since round 1), so
   `scripts/netaudit-scope.sh` adds it explicitly rather than silently leaving it unaudited the
   way the round-2 scope left `services/detect` unaudited.
3. **The harness exclusion is asserted by import-reachability from `cmd/braind`, not by a
   hand-maintained "these are fine" list.** A package either shows up in `go list -deps
   ./cmd/braind/...` or it doesn't; `scripts/netaudit-scope.sh` trusts that fact, not a comment
   asserting it, which is what makes the assertion meaningful rather than decorative.
