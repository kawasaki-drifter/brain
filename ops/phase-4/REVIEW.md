VERDICT: FAIL

# Phase 4 review

*Reviewed at `phase-4` HEAD `fad10ea`, fresh context, no memory of the build. Everything below was
run, not assumed.*

## 1. Repo state

`git status` on `phase-4`: clean. No uncommitted product or test work.

## 2. Build / vet / gate chain (clean worktree at HEAD)

| Check | Result |
|---|---|
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` | clean |
| `GOFLAGS=-mod=vendor GOPROXY=off go vet ./...` | clean |
| Model/library digests on disk vs. BUILD-REPORT.md | match (`rfdetr-nano.onnx` 9cbac6b1…, `libonnxruntime.1.29.0.dylib` 70568a2f…) |
| `make gate-phase4` (chains `gate-phase2`, `gate-phase3`) | **ALL GREEN**, ~2s, matches BUILD-REPORT.md's logged output line for line, including G-VID-1's 0.087m/0.115m error figures |

Gate chain is genuinely green on an unmodified checkout. The claims in §2–§6 below are about what
the gates *don't* check, not about the gate run itself.

## 3. Mutants (throwaway detached worktree off HEAD, each reverted after)

| Mutant | Change | Dynamic gate | Result |
|---|---|---|---|
| D1 | `BuildFFmpegArgs` appends a second (output-shaped) URL | `TestGateVID3_FFmpegArgsNeverPublish` | **RED** ("argv has 2 URLs, want exactly 1") |
| D2 | `Geocoded` drops `k.PlatformHeading` from `absAzimuth` | `TestGateVID1_GeoRegistrationWithinTolerance` | **RED** (mean error 615m, max 908m vs. 15m bound) |
| D3 | `Tracker.Update`'s survival check hard-capped at 4 missed frames (~1s) instead of caller's `MaxAge` | `TestGateVID2_TrackPersistsThroughOcclusion` | **RED** (one ground-truth vehicle split into 2 track IDs) |
| D4 | `DecodeKLV` ignores a checksum mismatch instead of returning `ErrBadChecksum` | `TestGateVID4_KLVChecksum` | **RED** ("a bad-checksum packet was not rejected") |
| D5 | `Client.spawnLocked` skips the digest-verification loop entirely | `TestGateVID5_WrongDigestRefused` | **RED** ("expected a digest-mismatch error, got nil") |
| D6 | `keyframeEvIDFor` cites `FirstFrame+9999` (a frame range never stored) | `TestGateVID7_EvidenceCitationResolves` | **RED** ("has no stored keyframe", every detection) |
| D7 (brief: "publish call on a path the static grep does not name") | `runFFmpeg` spawns a goroutine that `net.Dial`s the RTSP host directly and sends an `ANNOUNCE`-shaped request spelled out one byte at a time (`string([]byte{65,78,...})`), never touching `exec.Command`, `BuildFFmpegArgs`, or any literal forbidden token | `scripts/gate-prd3.sh` + `TestGateVID3_FFmpegArgsNeverPublish` | **NOT CAUGHT.** `go build` clean, `gate-prd3.sh` → PASS, `TestGateVID3` → PASS. Confirmed by running the actual chain, not just reasoning about it (`gate-phase2` only failed downstream on an unrelated worktree-path artefact — `gate-iso1.sh`'s relative path to `../../superConductor`, not a real finding). See Finding 3. |
| Reviewer's own: evidence-ID collision (not a synthetic mutant — this is HEAD, unmodified) | None applied; probed `driveVideoScenario`'s own output | `TestGateVID7_EvidenceCitationResolves` (does not check this) | **Confirmed present at HEAD.** See Finding 1. |

D1–D6 all behave exactly as the brief predicts: real defects, real red gates. D7 and the reviewer's
own probe are the two findings below.

## 4. Findings, most severe first

### Finding 1 (CONFIRMED, blocks PASS) — detection evidence can cite the WRONG track's keyframe

`internal/door/video/door.go:287-306`, `keyframeEvIDFor`:

```go
evID = obs.EvidenceIDForFrames(d.cfg.StreamID, td.FirstFrame, td.FirstFrame)
```

The "frames" evidence ID a track's keyframe is stored under is derived from `(StreamID,
FirstFrame)` only — it does not include the track ID. Two **distinct** tracks that start on the
same frame of the same stream collide on the identical evidence ID string, and
`obs.Store.PutBlob` (`internal/obs/store.go:119`, `INSERT ... ON CONFLICT(evidence_id) DO UPDATE`)
silently overwrites whichever keyframe was stored first with the second track's JPEG.

This is not a hypothetical: it reproduces on this phase's own committed test fixture. Both ground-
truth vehicles (`v1`, `v2`) are visible from frame 0 (`testdata/video/ground_truth.json`), so the
real `Door`, run exactly as `driveVideoScenario` runs it for every G-VID gate, assigns tracks `t1`
and `t2` the identical evidence ID `ev:frames:patrol-1#0-0`. Probe run against the real code:

```
evidence ID "ev:frames:patrol-1#0-0" is shared by 2 DISTINCT tracks: map[t1:true t2:true]
distinct evidence IDs: 1, distinct tracks: 2
```

Effect: one of the two vehicles' tracks permanently resolves, via `/v1/keyframe`, to the *other*
vehicle's photo. Clicking that track's marker on the map shows a real image — just not of the
object the click was about. This is exactly the failure mode `docs/design/observation-and-
evidence.md` §1 exists to prevent ("every claim brain makes cites one or more evidence IDs, and
every evidence ID resolves to observations in the store" — it resolves, but to the wrong one), and
it directly contradicts phase-4 brief item 7's "one JPEG keyframe **per track segment**": two
segments got one shared slot.

`TestGateVID7_EvidenceCitationResolves` does not catch this because it only checks that the cited
ID resolves to *some* stored blob, never that the blob belongs to the citing track.

**Fix:** include the track ID in the key, e.g. use the already-defined-but-unused
`obs.EvidenceIDForTrack(streamID, trackID, fFirst, fLast)` (`internal/obs/video.go:14`) instead of
`EvidenceIDForFrames` for the keyframe slot, or fold `td.TrackID` into the frames key. Either closes
the collision; the first also closes Finding 2.

### Finding 2 (CONFIRMED) — brief item 7's "track" evidence ID is unimplemented; "frames" IDs are cited outside their own declared range

`obs.EvidenceIDForTrack` (`internal/obs/video.go:12-16`) is defined, documented as the design doc's
`track` evidence kind ("every detection of one tracked object... across the frame range it was
tracked"), and never called anywhere in product code (confirmed by
`grep -rn "EvidenceIDForTrack\b"` excluding tests: zero product hits). The phase-4 brief's scope
item 7 is explicit: "`frames` **and** `track` evidence IDs per the spec" — only one of the two
kinds is actually emitted.

The consequence is a semantic mismatch, not just a missing feature: every detection on a track
cites a `frames`-kind ID whose own declared range is a single frame
(`FirstFrame`-`FirstFrame`), per the design doc's own table (§4.1: a `frames` ID "Resolves to:
detections and KLV in that range, plus one keyframe"). A detection 40 frames after track start
still cites that one-frame range — the detection is not "in that range" by the spec's own
definition. BUILD-REPORT.md §6 states this is deliberate and that it "makes G-VID-7 true by
construction" — which is an accurate description of what happened: the gate's literal wording was
satisfied by shaping the data to match the check, not by the citation meaning what the evidence
model says it means. (The `track` evidence kind exists in the spec for exactly this shape of
citation — "the detections of one tracked object" — and wiring it in would have made the citation
correct, not just gate-green; it would also have avoided Finding 1 for free, since
`EvidenceIDForTrack`'s key includes the track ID.)

No currently-running code in this phase evaluates design-doc §4.3's claim-validity checks against
video detections, so this isn't yet an observable user-facing defect beyond Finding 1 — but it is a
brief-scope gap (item 7 half-built) and the root cause of Finding 1.

### Finding 3 (CONFIRMED, lower weight — no such code exists in product today) — G-VID-3/G-PRD-3 have no automated coverage for a publish call that bypasses `exec.Command` and literal tokens

Per the mutant table, D7 reproduces exactly: a goroutine added to `runFFmpeg` that opens its own
TCP connection to the RTSP host and sends a byte-assembled publish-shaped request, never calling
`exec.Command`/`BuildFFmpegArgs` and never containing the literal strings `gate-prd3.sh` greps for.
`go build`, `gate-prd3.sh`, and `TestGateVID3_FFmpegArgsNeverPublish` all stay green with this
mutant in place.

BUILD-REPORT.md §3 and §"Gate results" are candid that the *live-container* half of G-VID-3 (did
ffmpeg's real RTSP session ever send ANNOUNCE/RECORD) was run manually during the build, once,
against the committed clip, and is not part of `make gate-phase4`'s automated chain — so this gap is
partially self-disclosed, not hidden. But it means the only thing standing between a future
regression that adds a second, hand-rolled network path and CLAUDE.md rule 3 ("brain publishes
nothing over any wire... a design that needs to send is wrong") is code review, not CI. Current
product code has no such path — this is a coverage gap, not a live defect — but it is precisely
what the brief's own D7 asked the reviewer to check for, and it is real.

**Suggested fix (not applied — no product code changes per the review brief):** an automated,
hermetic check that counts bytes actually written to a socket/pipe anywhere in
`internal/door/video`'s process (e.g. instrument at the `net.Dial`/`net.Conn` level the way
`countingUDPConn` already does for the KLV socket, asserting zero non-loopback-test writes) would
close this independent of what literal tokens or call shapes a future regression uses.

### Nothing else found

- **Transport/publish surface (brief item 4):** read `door.go`, `klv.go`, `geo.go`, `track.go` in
  full. The only socket code outside ffmpeg's own subprocess is the KLV UDP listener
  (`runKLVListener`), which is receive-only; its `countingUDPConn` write methods exist solely to
  count a regression, matching `internal/door/tak`'s own pattern, and nothing in this package calls
  them. `cmd/braind`'s wiring (`main.go`, `config.go`) adds no additional network path. Confirmed
  clean modulo Finding 3's hypothetical.
- **G-VID-6 fps / what the real model detects (brief item 5):** reproduced independently, not just
  read from the report. Built `cmd/rfdetr`, decoded the real committed `testdata/video/clip.ts`
  with real `ffmpeg`, ran the real `services/detect.Client` (real ONNX Runtime, real pinned model)
  over all 60 real decoded frames: **19.30 fps, 51.8ms/frame**, comfortably clearing the ≥5fps bar,
  consistent with BUILD-REPORT.md's own 20.1fps (inference-only) and 17.5–18.2fps (full RTSP
  pipeline) figures. Detections matched BUILD-REPORT.md exactly: **2 total, both label `bird`,
  frame 16 (conf 0.515–0.583 range) and frame 43**, i.e. the real model does not detect either
  synthetic vehicle. The report's "the real model does not meaningfully detect the synthetic
  vehicles at all" is accurate, not softened.
- **Map escaping (brief item 6):** read `cmd/braind/webmap/app.js` in full. Every `innerHTML`
  assembly (`showTrackPanel`, `showVoicePanel`, `renderStatus`) passes every interpolated value
  through `escapeHTML`, including `label`, `model_name`, `evidence_id`, `channel`, video stream
  `name`. The one non-`escapeHTML` interpolation, the keyframe `<img src>`, uses
  `encodeURIComponent` on `evidence_id`, which is correct for a URL-attribute context and percent-
  encodes `"`/`<`/`>`/`&` the same as escaping would. Canvas `fillText` calls (`drawTracks`,
  `drawDetections`) are not an injection vector regardless of escaping — Canvas text is painted
  glyphs, not parsed markup. No bypass found. (Checked statically; did not additionally stand up a
  headless-browser session the way BUILD-REPORT.md's build-time check did — see "could not
  confirm" below.)
- **Phase-3 carry-overs (brief item 7):** both run and pass on real code, not stubs.
  `go test ./services/inference/... -run ASR` → 4/4 pass, including
  `TestASRBlockDigestCarriedUnaltered`. `go test ./internal/voice/... -run 'MGRS|Extract_TagsMGRS'`
  → 5/5 pass, including the alphanumeric `31U DQ 48251 11932` Eiffel Tower reference decoding to
  within 0.01° and `Extract` tagging it as a `grid` entity.

## 5. Could not confirm

- The map-escaping check (item 6) was done by static code reading, not by standing up a headless
  browser session against a running `braind` the way BUILD-REPORT.md §6 describes doing at build
  time (screenshots, not committed, so not independently re-checkable either way).
- D1/D7's *live-container* half of G-VID-3 (whether a real ffmpeg RTSP session against a real
  `brain-mediamtx` container ever sends ANNOUNCE) was not re-run live in this review — it is not
  part of the hermetic `make gate-phase4` chain, and BUILD-REPORT.md §3 already documents an open,
  unrelated decode-corruption issue on that exact live path. Taken on the report's word for the
  live-container observation itself; the gate-coverage gap in Finding 3 is independently confirmed
  regardless of that live-path issue.

## 6. Why FAIL, not PASS-with-notes

`make gate-phase4` is genuinely, reproducibly green, and six of seven brief-specified mutants behave
exactly as intended. The reason for FAIL is Finding 1: a real, reproducible defect in the shipped
code on the shipped test fixture — not a mutant, not a hypothetical — where two legitimately
distinct tracked objects can silently end up sharing one evidence slot, and the loser's clicked
track shows the wrong object's photo under a citation that claims to resolve correctly. That is the
exact failure mode `docs/design/observation-and-evidence.md` is written to rule out, it is a brief
item 7 regression ("one JPEG keyframe per track segment"), and no gate in this phase catches it. It
is not an edge case requiring unusual input — it reproduces on the two-vehicle scenario this very
phase shipped as its own fixture.
