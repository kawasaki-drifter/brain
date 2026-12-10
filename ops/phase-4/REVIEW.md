VERDICT: PASS

# Phase 4 review — round 3

*Fresh reviewer, no memory of any prior round. Reviewed at `phase-4` HEAD `85b7602`. Round 1 and
round 2's reviews are kept verbatim as an appendix at the bottom of this file. Everything below
was run, not assumed.*

## 1. Repo state

`git status` on `phase-4`: clean. No uncommitted product, test, or report work (`ops/phase-4/STATUS`
is the harness's own auto-updated log, untouched by this review until the final commit).

## 2. Build / vet / gate chain (clean worktree at HEAD, `brain-mediamtx` testbed up)

| Check | Result |
|---|---|
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` | clean |
| `GOFLAGS=-mod=vendor GOPROXY=off go vet ./...` | clean |
| `gofmt -l` on every `.go` file this round touched | clean |
| `make gate-phase4` (chains `gate-phase2`, `gate-phase3`; brings up and tears down its own `brain-mediamtx` container via `scripts/gate-video-live.sh`) | **ALL GREEN** — `gate-phase2: ALL GREEN`, `gate-phase3: ALL GREEN`, `gate-phase4: ALL GREEN`, including `TestLiveVID3_RealFFmpegNeverSendsPublishMethods` against the real container and `scripts/netaudit-scope.sh` reporting `netaudit: PASS` in all three targets |
| Container teardown after the run | clean — `colima nerdctl -- ps -a` shows no `brain-mediamtx` left over |

Round 2's own two live containers (`brain-murmur`, `brain-fts`, pre-existing from earlier phases)
were left untouched throughout; only `brain-mediamtx` is this phase's concern and it came up and
down clean.

## 3. Mutant table — round 2's full set, rerun against this round's HEAD

All run in a throwaway detached `git worktree` off HEAD (`/tmp/brain-review-r3`, removed after),
each mutant applied, checked, then `git checkout --` reverted before the next. None left behind.

| Mutant | Change | Check | Result |
|---|---|---|---|
| D1 | `BuildFFmpegArgs` appends a second (output-shaped) URL | `TestGateVID3_FFmpegArgsNeverPublish` | **RED** ("argv has 2 URLs, want exactly 1") |
| D2 | `Geocoded`'s `absAzimuth` drops `k.PlatformHeading` | `TestGateVID1_GeoRegistrationWithinTolerance` | **RED** (mean error 615m, max 908m vs. 15m bound) |
| D3 | `Tracker.Update`'s survival check hard-capped at 4 missed frames instead of `t.MaxAge` | `TestGateVID2_TrackPersistsThroughOcclusion` | **RED** (one ground-truth vehicle split into 2 track IDs) |
| D4 | checksum comparison short-circuited to always pass | `TestGateVID4_KLVChecksum` | **RED** ("a bad-checksum packet was not rejected") |
| D5 | `Client.spawnLocked`'s digest-verification loop range emptied | `TestGateVID5_WrongDigestRefused` | **RED** ("expected a digest-mismatch error, got nil") |
| D6 | `keyframeEvIDFor` cites `td.FirstFrame+9999` (never stored) | `TestGateVID7_EvidenceCitationResolves` | **RED** (re-derivation mismatch, "has no stored keyframe") |
| D7 | `runFFmpeg` spawns a goroutine `net.Dial`ing the RTSP host and `.Write()`s a byte-assembled ANNOUNCE-shaped request — no literal token, no `exec.Command` | `go build`, `gate-prd3.sh`, round-2-scoped `netaudit ./internal/door/video/...`, **this round's `netaudit-scope.sh`** | Static grep and argv test still sail through clean, as both prior rounds found. **`netaudit-scope.sh` correctly goes RED** ("net.Dial — opens an outbound network connection", the `.Write` too) |
| D8 | `keyframeEvIDFor` reverted to `EvidenceIDForFrames(stream, firstFrame, firstFrame)`, no trackID | `TestGateVID7_EvidenceCitationResolves` | **RED** (re-derivation mismatch for every detection, plus the explicit "shared by 2 DISTINCT tracks" collision check) |
| D9 | a detection's cited ID uses `FirstFrame+50` for frames after the track's first | `TestGateVID7_EvidenceCitationResolves` | **RED** (re-derivation mismatch + "has no stored keyframe") |
| D10 | `PutBlob` accepts a second write with different content under an existing ID (patched to unconditional `UPDATE`) | `TestGateOBS6_BlobConflictNeverOverwrites` | **RED** ("PutBlob (conflicting write) = \<nil\>, want ErrBlobConflict") |
| D11 | `runFFmpeg` goroutine does `http.Post(...)` to the RTSP host instead of `net.Dial` | `netaudit-scope.sh` | **RED** ("net/http.Post — makes an outbound HTTP request") |
| Live ANNOUNCE mutant | `BuildFFmpegArgs` rewritten to `-c copy -f rtsp <url>` — ffmpeg genuinely tries to re-publish the pulled stream | `scripts/gate-video-live.sh` / `TestLiveVID3_RealFFmpegNeverSendsPublishMethods` | **RED** — real captured methods: `[OPTIONS DESCRIBE SETUP PLAY OPTIONS ANNOUNCE SETUP RECORD TEARDOWN]`, fails on both ANNOUNCE and RECORD. Container brought up and torn down cleanly regardless |
| Round-2 reviewer's variant | bare, goroutine-wrapped `net.Dial("tcp", "127.0.0.1:8554")` inside `services/detect.Client.spawnLocked`, no literal token | `go build` (clean), `gate-prd3.sh` (PASS, misses it — unchanged from round 2), round-2-scoped `netaudit` (would still miss it if invoked that way), **this round's `netaudit-scope.sh`** | **FAIL — RED**: `services/detect/client.go:60:16: net.Dial — opens an outbound network connection`. This is the exact gap round 2's review found; it is now closed |
| Round-3 brief's named example | `net.Dial("tcp", "127.0.0.1:9")` inside `internal/obs.(*Store).Close`, reached from `cmd/braind` only transitively via `internal/door/video` | `netaudit-scope.sh` | **RED** (`internal/obs/store.go:378:16: net.Dial`) |

Every mutant behaves exactly as intended, in both directions: the ones round 2's fixes already
closed stay closed, and the one round 2's review found open (the `services/detect` dial) is now
closed too.

## 4. Attacking the new scope — three fresh placements, per the brief

The brief asks for at least three placements a scope rule could miss, distinct from the two
mutants above (which repeat round 2's own reviewer probe and round 3's own named example). All
three applied and reverted in the same throwaway worktree; all three go RED.

1. **A transitively imported brain package, several hops deep and unrelated to any door
   directly.** `core/wallablate` is imported by neither `internal/door/video` nor
   `services/detect` — it's reached only via `services/inference` → `cmd/braind` (and separately
   via `api/grounding`), both multiple import hops from any door. Added a goroutine-wrapped
   `net.Dial("tcp", "127.0.0.1:7")` to `wallablate.Reset()`:
   ```
   netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:
     core/wallablate/wallablate.go:73:16: net.Dial — opens an outbound network connection
   ```
   **RED.** Confirms the audit genuinely walks the whole transitive closure, not just the doors'
   direct imports.

2. **A package reached only via an interface set in `cmd/braind`.** `video.Detector`
   (`internal/door/video/door.go:44`) is the only interface-injection point that exists anywhere
   in this product (checked: no other `interface {}` declaration in `internal/door/*`,
   `services/*`, or `core/*` is wired into `cmd/braind/main.go` the way `Detector` is — `grep -n
   "interface {"` across those trees turns up `agent.Model`/`agent.ModelProvider`,
   `guard.GuardModel`, `knowledge.Reranker`, `sandbox.Runner`, none of which `cmd/braind/main.go`
   constructs or wires). Reproducing the round-2 reviewer's own mutant here is therefore not
   redundant — it is the only real instance of this placement in the codebase, and re-running it
   against the current scope is the correct test, not a repeat for its own sake. See the mutant
   table above: **RED**, `services/detect/client.go:60:16`.

3. **A new brain package added under a path the exclusion list might match by prefix.** Created
   `internal/testharness/live` (import path `brain/internal/testharness/live`) — nested *under*
   the excluded `brain/internal/testharness`, so a prefix-matching exclusion (had one existed)
   would wrongly treat it as harness code. Wired a call to it (`live.Ping()`, a bare
   `net.Dial("tcp", "127.0.0.1:6")`) into `cmd/braind/main.go`'s `main()`, making it genuine,
   reachable product code under a harness-colliding name.
   ```
   netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:
     internal/testharness/live/live.go:10:15: net.Dial — opens an outbound network connection
   ```
   **RED.** Inspecting *why* it's caught matters here: `scripts/netaudit-scope.sh`'s `HARNESS`
   check (`grep -qx`) is an exact-line-match assertion, not a prefix filter, so
   `brain/internal/testharness/live` correctly fails to match `brain/internal/testharness` and
   the assertion stays silent (as it should — this package is not one of the seven named
   harnesses). More importantly, the script never actually *subtracts* anything from the audited
   set based on the `HARNESS` names — `PKGS` is always the full `go list -deps` output (plus
   `cmd/rfdetr`), and the `HARNESS` list is purely a loud trip-wire assertion for the seven named
   exclusions, not a scope-narrowing filter. So there is no path by which a real product package,
   however named, escapes the audit once it's actually import-reachable from `cmd/braind` — the
   only way to escape audit is to not be reachable by Go import at all (which is exactly why
   `cmd/rfdetr`, reached only via `exec.Command`, needed its explicit `union`).

All three go RED, and for a reason that holds up under inspection, not by luck.

## 5. Allow-list audit — every entry checked against real source, not the report's prose

Delegated to an independent read-only check of every allow-list entry in
`ops/phase-4/BUILD-REPORT.md`'s round-3 table against current source (not trusting the report's
claims at face value). All confirmed:

- **TAK door** (`internal/door/tak/door.go:134`, `net.DialTimeout`): feeds a `countingConn`
  wrapping `tls.Client`; `runStream` only reads (`bufio.Scanner`). The only `.Write(` sites in the
  package are the already-`gate-prd1-allow`-marked counting wrappers, and the multicast
  listener's write methods are present but never called by `runMulticast` (which only
  `ReadFromUDP`s).
- **Mumble door** (`internal/door/mumble/client.go:70`, `net.DialTimeout`): the only two
  `.Write(` sites are the control-channel protocol handshake (`writeFrame`, Version/Authenticate/
  Ping/JoinChannel, `self_mute: true`, no audio-send) and the counting wrapper — both already
  `gate-prd1-allow` marked. No `UDPTunnel` audio-send path exists.
- **Video door's `exec.CommandContext("ffmpeg", ...)`**: argv built only by `BuildFFmpegArgs`,
  whose only URL argument is `-i rtspURL` (input). No output URL is ever constructed.
- **`internal/voice/asr.go`'s `exec.Command`**: argv is local paths and flags only, no
  network-shaped argument.
- **`services/detect/client.go`'s `exec.Command`**: the digest-verification loop
  (`spawnLocked` lines 58–66) runs and can early-return *before* the `exec.Command` call on line
  67 — verification genuinely precedes spawn, not just textually above it.
- **The seven `services/inference` Ollama `.Do` call sites**: `cmd/braind/main.go` calls only
  `ResolveLoadoutPath`/`LoadASRArtifact`/`LoadDetectArtifacts` from `services/inference` — grepped
  for zero other call sites. The constructors that would ever stand up an `ollamaProvider`
  (`NewOllamaProvider`/`NewOllamaCodeProvider`/`NewOllamaSummariseProvider`/`NewOllamaEmbedder`)
  are never called anywhere in `services/agent`, `api/grounding`, `api/prompts`, `api/envelope`,
  `core/*`, or `services/router` — the packages that *are* in braind's closure. `main.go` never
  calls `router.NewVerifying`/`router.Serve` either. These seven calls are genuinely dead code from
  `cmd/braind`'s perspective at this commit, exactly as claimed — allow-listing rather than
  excluding the package is the right call, since a newly-added live call site in
  `services/inference` would still be caught.
- **Kafka door** (`internal/door/kafka`): only `Consume*`/`PollFetches`/`EachRecord` appear; no
  `Produce` call or `kgo.Record{}` construction anywhere in the package — needs no marker because
  it genuinely never produces, and the one network call (`kgo.NewClient`) is third-party library
  code `netaudit` doesn't visit (not a `brain/*` package).
- **`cmd/braind`'s loopback HTTP server** (`server.go:420`, `w.Write(data)`): `w` is
  `http.ResponseWriter`, whose method set (`Header`/`Write`/`WriteHeader`) does not implement
  `net.Conn` (no `Read`/`Close`/`LocalAddr`/`RemoteAddr`/`SetDeadline`) — correctly never flagged,
  not because anything is hidden.

No discrepancy found between the report's allow-list claims and the actual source at this HEAD.

## 6. Audited package set, re-derived independently

`go list -deps ./cmd/braind/...` filtered to `brain/*`, re-run directly (not copied from the
report):

```
brain/api/envelope brain/api/grounding brain/api/prompts brain/cmd/braind brain/core/artefact
brain/core/opaque brain/core/wallablate brain/internal/door/kafka brain/internal/door/mumble
brain/internal/door/tak brain/internal/door/video brain/internal/obs brain/internal/sealkey
brain/internal/voice brain/services/agent brain/services/detect brain/services/inference
brain/services/router brain/services/seal
```

— 18 packages, exactly matching `BUILD-REPORT.md`'s "Round 3" claim (the first 19 it lists include
`cmd/braind` itself; the 19th-named-explicitly `cmd/rfdetr` is the deliberate `exec.Command`-reached
union, confirmed above it has no `net`/`http`/`tls` surface of its own in round 2's own check and
was not re-disputed here). All seven named harness packages
(`internal/testharness`, `cmd/replay`, `cmd/videogen`, `cmd/patrolgen`, `cmd/voicegen`,
`cmd/videopub`, `cmd/videobench`) independently confirmed genuinely absent from this list — not
just asserted by the script, checked by hand against the same `go list -deps` output.

## 7. Nothing else found

- `scripts/netaudit`'s own robustness change (no longer `os.Exit(1)` when package `net` isn't
  loaded) was checked against its stated motivation: `cmd/rfdetr` alone has no `net` import, and
  `implementsEither`'s existing nil-interface skip already handles a nil `netConn`/`netPacketConn`
  correctly — read, matches the claim, no regression for the normal (video-door-containing)
  invocations above, which all still correctly flag real dials.
- `Makefile` changes: `gate-phase2`, `gate-phase3`, and `gate-phase4` all now call
  `scripts/netaudit-scope.sh` directly — confirmed by the full `make gate-phase4` run above, which
  shows `netaudit: PASS` three times (once per chained target), not once.
- No product code changes beyond the single fix the round-3 brief scoped (`Makefile`,
  `scripts/netaudit-scope.sh` new, `scripts/netaudit/main.go`'s one robustness line, and a
  `netaudit-allow:`/`gate-prd1-allow:` marker comment added to each of the newly-in-scope call
  sites in `tak/door.go`, `mumble/client.go`, `voice/asr.go`, `services/detect/client.go`, and the
  seven `services/inference` files) — `git show --stat HEAD` matches this exactly, nothing
  unrelated touched.

## 8. Could not confirm

- Did not independently re-verify the pre-existing, unrelated `go test ./...` failures
  (`services/knowledge`, `api/grounding`) again this round — round 2's review already confirmed
  them present on an unmodified checkout via `git stash`, and nothing in this round's diff touches
  either package.
- Did not re-run a headless-browser session against the map UI — no map-facing code changed this
  round (`git show --stat HEAD` confirms `cmd/braind/webmap` untouched).

## 9. Why PASS

Round 2 left exactly one gap: `scripts/netaudit`'s scope excluded `services/detect`, the real,
already-wired-in `Detector` backend, so a dial hidden one import hop outside the audited set
sailed through the entire `make gate-phase4` chain. Round 3's fix replaces the door-scoped
invocation with `scripts/netaudit-scope.sh`, which audits brain's whole product closure
(`go list -deps ./cmd/braind/...`, every door and everything any of them import, however many
hops away, union `cmd/rfdetr`) and asserts — rather than merely trusts — that the seven named
test/publisher-harness packages stay outside that closure.

Every check this review ran confirms the fix holds, and holds for the reason the brief asked
for (the whole closure, not a bigger hardcoded list): the round-2 reviewer's own mutant now goes
RED; the round-3 brief's own named transitive example goes RED; every mutant from round 2's table
still behaves exactly as before; and three fresh placements probing the specific shapes a scope
rule could miss — a deep transitive import, the one real interface-injection point in the
product, and a new package deliberately named to collide by prefix with an excluded path — all go
RED, the last one for a structurally sound reason (the exclusion list is an assertion, not a
filter, so nothing it names can ever be used to smuggle a package out of the audit). The
allow-list, independently re-checked entry by entry against current source rather than the
report's prose, holds up with no discrepancy. `make gate-phase2`, `gate-phase3`, and `gate-phase4`
are all green with the new audit wired into all three, not only the top one. No new gap was found
in the scope mechanism itself, and the one round 2 found is genuinely closed.

---

# Appendix: Round 2 review (commit `b66b150`, VERDICT: FAIL) and Round 1 review (commit `062e9aa`,
VERDICT: FAIL), kept verbatim

VERDICT: FAIL

# Phase 4 review — round 2

*Reviewed at `phase-4` HEAD `b66b150`, fresh context, no memory of either build round. Everything
below was run, not assumed. Round 1's review is kept verbatim as an appendix at the bottom of this
file.*

## 1. Repo state

`git status` on `phase-4`: clean (apart from this review's own edits to this file, made after
everything below was run).

## 2. Build / vet / gate chain (clean worktree at HEAD, `brain-mediamtx` testbed up)

| Check | Result |
|---|---|
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` | clean |
| `GOFLAGS=-mod=vendor GOPROXY=off go vet ./...` | clean |
| `gofmt -l` on every non-vendor `.go` file this round touched | clean |
| `make gate-phase4` (chains `gate-phase2`, `gate-phase3`; brings up and tears down its own
  `brain-mediamtx` container via `scripts/gate-video-live.sh`) | **ALL GREEN**, including the new
  `TestGateOBS6_BlobConflictNeverOverwrites` and the new
  `TestLiveVID3_RealFFmpegNeverSendsPublishMethods` |
| Container teardown after the run | clean — `colima nerdctl -- ps -a` shows no `brain-mediamtx` |

Round 1's three findings are genuinely fixed on their own terms:

- **Finding 1 (keyframe evidence collision):** reproduced the reviewer's round-1 collision probe
  against HEAD's real code (`driveVideoScenario`, both ground-truth vehicles starting on frame 0):
  `distinct evidence IDs: 2, distinct tracks: 2` — no collision, matching BUILD-REPORT.md's
  "Round 2" claim exactly. `TestGateVID7_EvidenceCitationResolves` now independently re-derives
  each citation from the citing track's own first frame and separately asserts no evidence ID is
  shared by two distinct track IDs.
- **`PutBlob` overwrite:** `internal/obs/store.go`'s `PutBlob` now refuses a second write of
  different content under an existing evidence ID (`ErrBlobConflict`, counted via
  `BlobConflicts()`); an identical-bytes re-write is still accepted as idempotent. New gate
  `TestGateOBS6_BlobConflictNeverOverwrites` passes on HEAD and goes RED on the obvious mutant
  (D10 below).
- **Finding 3 (D7, publish bypassing the grep):** closed on both sides the fix brief asked for —
  a live, automated RTSP-method check through a real `brain-mediamtx` container, and a
  `go/packages`/`go/types` structural audit (`scripts/netaudit`) that resolves calls by type, not
  by source text.

But the structural audit's own scope reopens a gap of the identical shape it exists to close —
see Finding 1 below. That is why this round is FAIL, not PASS: round 2 fixed the two findings it
set out to fix and, in doing so for finding 3, left one import-graph-shaped hole that a mutant
aimed exactly where the review brief suggested ("the dial hidden behind an interface or a helper
in another brain package") walks straight through.

## 3. Mutants (throwaway detached worktree off HEAD, each reverted after; container brought up
and torn down by `scripts/gate-video-live.sh` itself for the live checks)

| Mutant | Change | Check | Result |
|---|---|---|---|
| D1 | `BuildFFmpegArgs` appends a second (output-shaped) URL | `TestGateVID3_FFmpegArgsNeverPublish` | **RED** ("argv has 2 URLs, want exactly 1") |
| D2 | `Geocoded` drops `k.PlatformHeading` from `absAzimuth` | `TestGateVID1_GeoRegistrationWithinTolerance` | **RED** (mean error 615m, max 909m vs. 15m bound) |
| D3 | `Tracker.Update`'s survival check hard-capped at 4 missed frames instead of caller's `MaxAge` | `TestGateVID2_TrackPersistsThroughOcclusion` | **RED** (one ground-truth vehicle split into 2 track IDs) |
| D4 | checksum comparison short-circuited to always pass | `TestGateVID4_KLVChecksum` | **RED** ("a bad-checksum packet was not rejected") |
| D5 | `Client.spawnLocked`'s digest-verification loop range is emptied | `TestGateVID5_WrongDigestRefused` | **RED** ("expected a digest-mismatch error, got nil") |
| D6 | `keyframeEvIDFor` cites `td.FirstFrame+9999` (a frame never stored) | `TestGateVID7_EvidenceCitationResolves` | **RED** (cited ID doesn't match the re-derived one; also "has no stored keyframe") |
| D7 | `runFFmpeg` spawns a goroutine that `net.Dial`s the RTSP host directly and `.Write()`s a byte-assembled (`[]byte{65,78,78,...}`) ANNOUNCE-shaped request — no literal forbidden token anywhere, no `exec.Command`/`BuildFFmpegArgs` | `go build`, `gate-prd3.sh`, `TestGateVID3` vs. `scripts/netaudit` | Static grep and the argv test still sail through clean, exactly as round 1 found — but **`scripts/netaudit` now correctly goes RED** ("net.Dial — opens an outbound network connection", the `.Write` too). This is the round-2 fix doing its job. |
| D8 | `keyframeEvIDFor` reverted to the round-1 key (`EvidenceIDForFrames(stream, firstFrame, firstFrame)`, no trackID) | `TestGateVID7_EvidenceCitationResolves` | **RED** (both the re-derivation mismatch for every detection, and the explicit "shared by 2 DISTINCT tracks" collision check) |
| D9 | a detection's cited ID uses `td.FirstFrame+50` for frames after the track's first | `TestGateVID7_EvidenceCitationResolves` | **RED** (re-derivation mismatch + "has no stored keyframe") |
| D10 | `PutBlob` accepts a second write with different content under an existing ID (patched to `UPDATE` unconditionally) | `TestGateOBS6_BlobConflictNeverOverwrites` | **RED** ("PutBlob (conflicting write) = \<nil\>, want ErrBlobConflict") |
| D11 | `runFFmpeg` spawns a goroutine doing `http.Post(...)` to the RTSP host (and, separately, `tls.Dial`) | `scripts/netaudit` | **RED**, both variants ("net/http.Post — makes an outbound HTTP request" / "crypto/tls.Dial — opens an outbound TLS connection") |
| Live ANNOUNCE mutant (brief item 5) | `BuildFFmpegArgs` rewritten to give ffmpeg `-c copy -f rtsp <url>` instead of `pipe:1` rawvideo — ffmpeg now genuinely tries to re-publish the pulled stream back to the same path | `scripts/gate-video-live.sh` / `TestLiveVID3_RealFFmpegNeverSendsPublishMethods` | **RED** — real captured methods: `[OPTIONS DESCRIBE SETUP PLAY OPTIONS ANNOUNCE SETUP RECORD TEARDOWN]`; test fails on both ANNOUNCE and RECORD, as designed. Container brought up and torn down cleanly by the script regardless. |
| Reviewer's own variant, aimed at the structural audit: dial hidden behind the REAL injected `Detector` interface, concrete implementation in `services/detect` (a brain package `internal/door/video` does not import — `cmd/braind` wires `*detect.Client` into `video.Config.Detector` at `cmd/braind/main.go:169`) | Added a bare `net.Dial("tcp", "127.0.0.1:8554")` (no literal tokens) inside `services/detect/client.go`'s real `spawnLocked`, called from a goroutine | `go build`, `./scripts/gate-prd3.sh`, `go run ./scripts/netaudit ./internal/door/video/...` | **go build: clean. `gate-prd3.sh`: PASS (misses it — no forbidden literal token). `netaudit`: PASS — does not even look at the file.** Pointing `netaudit` directly at `./services/detect/...` instead DOES catch it (`net.Dial — opens an outbound network connection`), proving the tool itself is capable; it is simply never invoked against this scope. See Finding 1. |

D1–D6, D8–D11, and the live ANNOUNCE mutant all behave exactly as the round-2 brief intends: real
regressions, real red gates, in both directions (static argv/grep AND the new live/structural
checks). The one exception — the reviewer's own variant — is Finding 1 below.

## 4. Findings, most severe first

### Finding 1 (CONFIRMED, blocks PASS) — `scripts/netaudit`'s scope excludes the real, already-wired-in `Detector` backend, reopening exactly the bypass fix 3 exists to close

`Makefile`'s `gate-phase4` target runs the structural audit as:

```
go run ./scripts/netaudit ./internal/door/video/...
```

`internal/door/video`'s own source never imports `services/detect` — the real RF-DETR subprocess
client that `cmd/braind/main.go:169` wires in as `video.Config.Detector: detectClient` at runtime.
`go/packages`' dependency graph only follows forward imports from the given pattern; it has no way
to discover "whoever happens to satisfy one of my interfaces at runtime," so `services/detect`
(and its own subprocess, `cmd/rfdetr`) is simply never loaded, never visited, never audited by this
tool as configured.

This matters because `scripts/gate-prd3.sh` — the ROUND-1 grep-based check this exact tool was
built to supersede for non-literal bypasses — already scopes itself to four directories
(`PRODUCT_DIRS="internal/door/video services/detect cmd/rfdetr cmd/braind"`), explicitly
because its own author considered `services/detect` and `cmd/rfdetr` part of "brain's product
video code" for publish-safety purposes. Round 2's structural audit, introduced specifically
because the grep is "defeated by a byte-assembled call with no literal token" (D7), covers a
*narrower* set of directories than the mechanism it was meant to strengthen — in precisely the one
dimension (non-literal, type-resolved calls) where the grep is known to be blind and the new tool
is not.

Proven, not just reasoned about: a bare `net.Dial("tcp", "127.0.0.1:8554")` (no "ANNOUNCE" text,
no forbidden token, same byte-assembled shape as D7) added to `services/detect/client.go`'s real
`spawnLocked` —

- compiles clean (`go build ./...`)
- **passes** `./scripts/gate-prd3.sh` (`gate-prd3: PASS` — the grep has no token to match)
- **passes** `go run ./scripts/netaudit ./internal/door/video/...` (`netaudit: PASS` — the file is
  outside the loaded package graph)
- is not exercised by `TestLiveVID3_RealFFmpegNeverSendsPublishMethods` either: that test leaves
  `Config.Detector` nil (it is only testing the RTSP control connection) and only inspects bytes on
  the RTSP proxy connection, not an arbitrary second TCP connection opened from inside the
  detector's own process.

So the *entire* `make gate-phase4` chain is green with this mutant in place. Pointing `netaudit`
directly at the right scope proves the tool itself would have caught it:

```
$ go run ./scripts/netaudit ./services/detect/...
netaudit: FAIL — outbound-network-capable call(s) with no allow-list marker:
  services/detect/client.go:59:15: net.Dial — opens an outbound network connection
```

**Not a one-line fix, recorded honestly:** naively widening the `Makefile` invocation to
`./cmd/braind/...` (the obvious "just audit everything" move) does **not** work — it immediately
flags several legitimate, pre-existing, unrelated network calls elsewhere in the daemon (TAK's own
`net.DialTimeout`, Mumble's own `net.DialTimeout`, `services/inference`'s several
`http.Client.Do` calls, `internal/voice`'s own `exec.Command`), none of which carry this tool's
allow-list marker, because they predate it and are out of this brief's scope. `./cmd/rfdetr/...`
as an entry pattern additionally fails to even load ("could not resolve net.Conn/net.PacketConn
from the loaded package graph"). The tight, correct fix is narrower: scope `netaudit` to
`./internal/door/video/... ./services/detect/...` (mirroring `gate-prd3.sh`'s own existing
`PRODUCT_DIRS` minus `cmd/braind`, which pulls in unrelated doors) and add a `netaudit-allow:`
marker to `services/detect/client.go`'s own legitimate `exec.Command` spawn of `cmd/rfdetr` (which
surfaces as a new, correct finding — "subprocess spawn with no allow marker" — the moment the
scope is widened, since nothing audited that call site before). `cmd/rfdetr` itself has no
net/http/tls surface (`grep -rn 'net\.\|http\.\|tls\.' cmd/rfdetr/*.go` is empty), consistent with
its documented stdin/stdout-only boundary, so it does not need separate coverage once
`services/detect` is in scope.

**Why this blocks PASS, not just a note:** the round-2 brief's fix 3 exists specifically because
"a publish call on a path the static grep does not name" is a real, demonstrated class of
regression (D7) that CLAUDE.md rule 3 treats as a hard violation ("a design that needs to send is
wrong"). The fix closes that class inside `internal/door/video` itself — genuinely, verified above
— but the identical class of regression, planted one package over in the interface's real
concrete implementation that is already wired into the exact same `Door.Run` lifecycle in
production (`cmd/braind/main.go:169`), is invisible to every layer `make gate-phase4` runs. This is
not a hypothetical interface-indirection exercise; `services/detect.Client` is the actual,
shipped, already-injected `Detector` backend for the real video pipeline.

**Suggested fix (not applied — no product code changes per the review brief):**
1. `Makefile`'s `gate-phase4` target: `go run ./scripts/netaudit ./internal/door/video/... ./services/detect/...`
2. Add `// netaudit-allow: cmd/rfdetr spawn, the one legitimate detector subprocess` (or similar)
   to `services/detect/client.go`'s `exec.Command` call site.
3. Re-run `make gate-phase4` to confirm no other new findings appear in `services/detect` once in
   scope (this review did not apply the fix, only proved the gap and the scoped command that
   closes it).

### Nothing else found

- **Collision probe (round-1 regression check):** re-run directly against HEAD's real
  `driveVideoScenario` output — `distinct evidence IDs: 2, distinct tracks: 2`. No collision.
- **`docs/design/observation-and-evidence.md`:** §4.1.1 (new) states the track-ID stability rule
  and the "new segment on re-acquisition falls out for free" reasoning in terms consistent with
  the code; §5's gate list gained G-OBS-6. Read in full, matches the implementation.
- **`DetectionPayload.FramesEvID` → `TrackEvID` rename:** checked every call site that read the old
  field — `cmd/braind/server.go`'s `trackSummary.EvidenceID` and `internal/obs/schema.go`'s
  required-field check were both updated consistently; no stale reference to `FramesEvID` remains
  (`grep -rn FramesEvID` outside this review's own throwaway mutants: zero hits).
  `EvidenceIDForFrames` itself is kept, now only called from `Door.RecordKLV` for KLV observations
  (not keyframes) — consistent with its doc comment's narrowed claim.
- **gofmt / vet / vendor:** clean on every non-vendor file this round touched;
  `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` and `go vet ./...` both clean; the new
  `golang.org/x/tools` (+`x/mod`, `x/sync`) vendor tree is present and consistent with
  `vendor/modules.txt`.
- **Container hygiene:** both the manual `make video-testbed-up`/`down` cycle and
  `scripts/gate-video-live.sh`'s own up/run/teardown (including on the live-ANNOUNCE mutant's
  *failure* path) left no `brain-mediamtx` container behind afterward.

## 5. Could not confirm

- Did not independently re-verify the pre-existing, unrelated `go test ./...` failures
  (`services/knowledge`, `api/grounding`) BUILD-REPORT.md's "Round 2" section mentions in passing —
  not relevant to this round's three fixes, and round 1 already accepted the `services/knowledge`
  half of that claim after its own `git stash` check.
- Did not stand up a headless-browser session against the map UI this round (no map-facing code
  changed in round 2 — `cmd/braind/server.go`'s one-line field rename was read, not re-screenshot).

## 6. Why FAIL, not PASS-with-notes

Round 2 fixed both findings it set out to fix, on their own stated terms, verified by re-running
the reviewer's own round-1 probe and by reverting each fix to confirm its mutant goes RED. But
fix 3's structural audit — the mechanism introduced specifically to close a class of bypass that
does not depend on literal tokens — has a scope gap of exactly that class, one import hop outside
where it currently looks, in a package (`services/detect`) that is not hypothetical: it is the
real, already-wired-in production backend for the real video pipeline, and round 1's own
`gate-prd3.sh` already recognized it belongs in this safety boundary. A mutant aimed exactly where
the round-2 review brief suggested probing ("the dial hidden behind an interface or a helper in
another brain package") reproduces a live-wire publish bypass that sails through every single
check `make gate-phase4` runs, hermetic and live alike. That is the same severity class as round
1's finding — a real, demonstrated gap in the exact safety property this phase exists to guarantee
— not a style note.

---

# Appendix: Round 1 review (commit `062e9aa`, VERDICT: FAIL, kept verbatim)

VERDICT: FAIL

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

**Fix:** include the track ID in the key, e.g. use the already-defined-but-unused
`obs.EvidenceIDForTrack(streamID, trackID, fFirst, fLast)` (`internal/obs/video.go:14`) instead of
`EvidenceIDForFrames` for the keyframe slot, or fold `td.TrackID` into the frames key.

### Finding 2 (CONFIRMED) — brief item 7's "track" evidence ID is unimplemented; "frames" IDs are cited outside their own declared range

`obs.EvidenceIDForTrack` (`internal/obs/video.go:12-16`) is defined, documented as the design doc's
`track` evidence kind, and never called anywhere in product code. The phase-4 brief's scope item 7
is explicit: "`frames` **and** `track` evidence IDs per the spec" — only one of the two kinds is
actually emitted.

### Finding 3 (CONFIRMED, lower weight — no such code exists in product today) — G-VID-3/G-PRD-3 have no automated coverage for a publish call that bypasses `exec.Command` and literal tokens

Per the mutant table, D7 reproduces exactly: a goroutine added to `runFFmpeg` that opens its own
TCP connection to the RTSP host and sends a byte-assembled publish-shaped request, never calling
`exec.Command`/`BuildFFmpegArgs` and never containing the literal strings `gate-prd3.sh` greps for.

### Nothing else found

- **Transport/publish surface (brief item 4):** read `door.go`, `klv.go`, `geo.go`, `track.go` in
  full. The only socket code outside ffmpeg's own subprocess is the KLV UDP listener, receive-only.
- **G-VID-6 fps / what the real model detects (brief item 5):** reproduced independently: 19.30
  fps, 51.8ms/frame; 2 detections, both `bird`, neither a vehicle.
- **Map escaping (brief item 6):** every `innerHTML` assembly passes every interpolated value
  through `escapeHTML`; the keyframe `<img src>` uses `encodeURIComponent`. No bypass found.
- **Phase-3 carry-overs (brief item 7):** both run and pass on real code.

### Why FAIL, not PASS-with-notes

`make gate-phase4` is genuinely, reproducibly green, and six of seven brief-specified mutants
behave exactly as intended. The reason for FAIL is Finding 1: a real, reproducible defect in the
shipped code on the shipped test fixture, where two legitimately distinct tracked objects can
silently end up sharing one evidence slot.
