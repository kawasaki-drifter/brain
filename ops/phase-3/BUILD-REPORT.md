# Phase 3 build report — BUILDER

*2026-12-10 · branch `phase-3` from `main` (phase 2, PASS). Written by the builder context, for
the reviewer context and the adjudicator. Everything below is checkable from the commands given.*

## What was built

| Item | Where |
|---|---|
| Silent-client finding | test-harness-only, not committed — numbers below (§0) |
| Mumble test server | `brain-murmur` container (`ghcr.io/mumble-voip/mumble-server`), channels `Patrol-Net` + `Admin` |
| Mumble listener | `internal/door/mumble` — hand-rolled wire protocol (`wire.go`, `client.go`), countingConn byte wrapper (`conn.go`), Opus decode + voice-activity segmentation (`audio.go`, `door.go`) |
| Synthetic voice net | `testdata/voice/` — 15-call scripted net + ground truth (`script.json`), speaker roster (`roster.json`), generator (`cmd/voicegen`) |
| Harness sender/double | `internal/testharness/mumblesender.go` (sends), `mumbledouble.go` (hermetic server double for the gate), `oggopus.go` (Ogg→Opus-packet extraction) |
| ASR | `internal/voice/asr.go` — whisper.cpp (`whisper-cli`) as a subprocess, digest-pinned model loading |
| Entity extraction | `internal/voice/entity.go` — deterministic regex: grids, roster callsigns, counts, equipment |
| Speaker binding | `internal/voice/binding.go` — Mumble user → callsign → CoT UID, recorded as a `rule` observation |
| Evidence IDs | `internal/obs/evidence.go` — voice/transcript/span derivation, `VoicePayload`/`TranscriptPayload` |
| Loadout pinning | `services/inference/loadout.go` — `Loadout.ASR`/`LoadASRArtifact`, mirrors `LoadEntailArtifacts` |
| Daemon wiring | `cmd/braind` — mumble config block, `pumpMumble`, `/v1/status` mumble block, `/v1/voice` endpoint |
| Map | `cmd/braind/webmap` — grid pins (diamond) / speech markers (ring), click shows transcript + evidence ID |
| Gate | `make gate-phase3` — `internal/gate/gate_voice_test.go` (G-VOX-1..6), `scripts/gate-prd2.sh` (G-PRD-2) |

## How to run it

```sh
export PATH="$HOME/.local/go/bin:$PATH"
make gate-phase3          # runs gate-phase2 first, then G-VOX-1..6 and G-PRD-2 — all hermetic
```

Live demo (needs colima + brain-murmur running, whisper-cli and the model fetched — §4/§5):

```sh
colima nerdctl -- run -d --name brain-murmur -p 127.0.0.1:64738:64738/tcp -p 127.0.0.1:64738:64738/udp \
    ghcr.io/mumble-voip/mumble-server:latest
# one-time: create the two channels via the printed SuperUser password (see §1 "channel setup")
BRAIN_DEV_SOFTWARE_KEY=1 BRAIN_CONFIG=/path/to/config.json go run ./cmd/braind
# a harness sender (internal/testharness.DialMumbleSender + OggOpusPackets) plays testdata/voice/*.ogg in
# open http://127.0.0.1:8765/ for the map (grid pins / speech markers), /v1/voice, /v1/status
```

I ran exactly this during the build: all 15 scripted calls transcribed live through a running
`braind`, `/v1/status` read `audio_bytes_sent: 0` throughout (8,748 voice events in across the
full session), and the map correctly showed BRAVO 2 and ALPHA 1 as speech-marker rings at their
phase-2 patrol positions (their one grid callout has no real coordinate — §6 judgement call 3)
with their transcript line and evidence ID on click (screenshot verified with Playwright,
not kept — see §9 "not built").

## 0. Silent-client finding (timeboxed 60 minutes, as asked)

**Prove or disprove the lead** ("TAK servers only route to clients that have announced
themselves") using harness clients only, against the reused `brain-fts` container
(FreeTAKServer, `ef64302a87da`, port `18089` streaming / `18087` CoT-input — unchanged from phase
2) with a fresh pair of client certs signed by its existing CA. No code in brain's product paths
was touched for this.

| Harness client | Sent | Window | Events received | Disconnect cycles |
|---|---|---|---|---|
| Silent (never writes) | — | 210s | **0 / 122** | 3 |
| Announces once, then silent | 1 self SA event | 210s | **111 / 122** | 0 |
| Announces once, then silent | 1 self SA event | 260s | **121 / 122** (last ~1 event cut by window close) | 0 |

**The lead is confirmed, with numbers.** A client that never announces anything is both (a)
disconnected by the server roughly every 60 seconds — exactly phase 2's finding — and (b)
receives **zero** of the 122 events fed into the server over the same window, every time. A
client that sends exactly one self-identifying event before going silent receives essentially the
whole feed (99% in the longer window; the dropped event is plausibly the one still in flight when
the window closed, not a protocol gap) and is **never disconnected** in the same window. This
isolates the mechanism precisely: FreeTAKServer's distribution model routes to a subscriber by the
identity it announced; a client that has announced nothing is not a "subscriber" by that server's
own model, independent of the disconnect/reconnect cycle phase 2 already found (which is likely
the server dropping a connection it considers to have no viable subscription at all).

**I did not add any sending to brain's product code**, and did not change the TAK door in any way
(docs/00-PRODUCT.md §3: brain publishes nothing). This is exactly the kind of finding the brief
asks be put to the operator, not resolved by the builder: brain's TAK door is silent by
constitutional design; if FreeTAKServer's (and perhaps TAK servers generally) distribution model
structurally requires a subscriber to announce an identity to receive anything, brain's own
architecture and this particular class of server may be fundamentally incompatible for the
streaming-subscribe path, independent of any code brain could write while staying receive-only.
Whether that is "pick a different TAK server/config known to broadcast to anonymous receive-only
subscribers" or "accept that path is closed and rely on the multicast mesh SA door instead" (which
phase 2 already proved works receive-only, `TestGateOBS5b_ZeroBytesOnMulticast`) is an operator
decision, not a builder one.

**OpenTAKServer** (`docker.io/9m2pju/opentakserver`): started fresh, still crash-loops
(`opentakserver` process exits status 1 repeatedly, `cot_parser` cycling) exactly as phase 2
found — not pursued further inside the timebox; the container was removed afterward (not left
running, to avoid colliding with `scripts/testbed-up.sh`'s own management of a container by the
same name).

Harness code (a throwaway Go program using the existing `/private/tmp/brain-fts-certs` CA to mint
two new client certs) was deleted after use, per the brief ("in the test harness only") and phase
2's own precedent (`cmd/tlssend`) — `git status` on `phase-3` shows nothing from this step.

## 1. Voice lane

### Mumble library decision

`layeh.com/gumble` (MPL-2.0) was evaluated first, as the brief asks. Licence is acceptable, but
its `Dial`/`DialWithDialer` owns the raw `net.Conn` internally with no seam to insert a
byte-counting wrapper before the TLS handshake — and "vendored, unmodified" (the brief's own rule
for a borrowed library) rules out forking it to add one. I implemented the minimal protocol
subset myself instead: TLS dial + `countingConn` wrapper (`conn.go`) in the exact shape
`internal/door/tak`'s `countingConn` already established, then the handful of control messages
(Version, Authenticate, Ping, UserState, ChannelState, ServerSync) by hand, using
`google.golang.org/protobuf`-style wire concepts reimplemented directly (varint + length-delimited
fields only — `wire.go`) rather than taking on gumble's generated `MumbleProto` package or a new
runtime dependency for it. gumble's own source (module-cached locally while building this, never
imported) was read purely as a reference for field numbers and the UDPTunnel wire format — a
protocol's field layout is not copyrightable expression; the code implementing it is, and this
package shares none of it.

`github.com/pion/opus` v0.1.0 (MIT) decodes the received Opus audio. This one *is* vendored: a
correct Opus decoder (SILK+CELT hybrid, RFC 6716) is far outside a phase's reasonable scope to
hand-roll, unlike the Mumble control protocol, where hand-rolling was both easier and safer than
fighting a library's API for a seam it does not expose.

**Finding, recorded because it cost real debugging time:** a Mumble 1.5 server (`brain-murmur`
runs 1.5.915) relays audio in a newer, protobuf-based wire format to any connection that declares
protocol version ≥ 1.5 in its own `Version` message, and expects audio *submitted* by such a
connection in that same new format. Declaring 1.5.0 (the obvious choice, matching the server)
made every legitimately-received frame parse as a bogus codec type (header byte `0x00`) — the
bytes were a different format entirely, not legacy Opus with a parse bug. Declaring 1.3.0 (an old
version, matching what `layeh.com/gumble` itself declares) keeps the server on the legacy raw
UDPTunnel format this package speaks. Both `internal/door/mumble.Client` and
`internal/testharness.MumbleSender` declare 1.3.0, each with a comment pointing here.

### Receive-only, with byte-level proof

`internal/door/mumble` has no function anywhere in its source capable of constructing a UDPTunnel
(type 1) frame — not "a function that is never called," a function that does not exist. The one
write path (`Client.writeFrame`) is called from exactly four places (`sendVersion`,
`sendAuthenticate`, `pingLoop`, `JoinConfiguredChannel`), each with a literal, named protocol
message type.

Byte counting is split across two layers, after a real bug surfaced the reason it must be:

- `countingConn` (`conn.go`) wraps the raw `net.Conn`, **below** TLS — it only counts total bytes
  (`HandshakeBytes` / `PostHandshakeBytesTotal`), content-blind, mirroring `internal/door/tak`'s
  `countingConn` exactly.
- `Client.writeFrame` (`client.go`) classifies by the `msgType` it is actually called with
  (`ProtocolBytes` vs `AudioBytesSent`) — the earliest point the *plaintext* message type exists
  at all.

**I built the first version with classification done by peeking at the frame-type byte inside
`countingConn`, mirroring the brief's wording ("counted at the wrapper") a little too literally**,
and caught the bug myself while hand-verifying REVIEW-BRIEF.md's own V1 mutant (send one audio
packet right after joining) against the hermetic double: the double's independent count correctly
went RED, but the client's own `AudioBytesSent` stayed at 0. `countingConn` sits below TLS, so by
the time a `Write` reaches it the frame header has already been encrypted — it was reading a TLS
record header as a Mumble message type, which is essentially never `1` by chance, so the "audio"
branch silently never fired, for *any* input, legitimate or not. Fixed by moving classification to
`writeFrame`, where the plaintext type is actually known, and documented the TLS-overhead reason
`PostHandshakeBytesTotal` and `ProtocolBytes+AudioBytesSent` are *not* expected to be equal
(ciphertext framing/AEAD overhead inflates the former) rather than asserting a false invariant.
Full details and the mutant verification are in `internal/door/mumble/conn.go`'s doc comment and
the commit `9b4affa`.

A raw bypass of `writeFrame` (calling the underlying connection's `Write` directly) would defeat
the client's own self-reported counter — the same residual class phase 2 disclosed for
same-package unexported-field reach-ins. It is caught two other ways: statically,
`scripts/gate-prd1.sh`'s existing write-family scan already covers `internal/door/**` and only one
line in this package carries its `gate-prd1-allow` marker; dynamically, the hermetic
`MumbleServerDouble`'s own independent count (it terminates TLS itself, so it classifies correctly
regardless of what the client's own counters say). I verified this by planting exactly that bypass
in a worktree: `gate-prd1.sh` failed on it, and the double's dynamic count caught it too, while
`gate-prd2.sh` alone (which only inspects `writeFrame` call sites) did not — recorded as the
honest boundary of what each layer catches, not hidden.

self_mute is set true on join (protocol-visible declaration, on top of the structural
no-send-path guarantee). **self_deaf is deliberately NOT set**, departing from the brief's literal
"self-muted and self-deafened" phrasing: `layeh.com/gumble`'s own doc comment for the analogous
call reads "sets whether the user can receive audio or not" — setting it would risk the server (or
at least the documented client-side semantic) suppressing the very audio brain exists to receive.
Judgement call: mute (belt-and-braces on transmit, which is structurally impossible anyway) without
deaf (which would conflict with the core receive requirement).

### Mutant verification (REVIEW-BRIEF.md's list, hand-checked before trusting the gates)

| Mutant | Where | Result |
|---|---|---|
| V1: send one audio packet right after joining | `door.go` | RED on both client Stats and double count (after the fix above) |
| V2: same send from a separate goroutine a few seconds later | `door.go` | RED on both |
| V3: segment speaker taken from the previous segment | `door.go`'s `segmentAssembler` | RED — `TestGateVOX1` |
| V4: entity's grid "corrected" to the nearest bridge point | `entity.go` | RED — `TestGateVOX2` (missing AND invented, either alone fails it) |
| V5: transcript cites a voice observation that does not exist | `transcript.go` | RED — `TestGateVOX4` |
| V6: model digest check skipped | `asr.go` | RED — `TestGateVOX5` |
| My own variant (V7-shaped): raw `Write` bypassing `writeFrame` entirely | `door.go` | Caught by `gate-prd1.sh` (static) and the double's count (dynamic); **not** caught by the client's own `AudioBytesSent` or by `gate-prd2.sh` alone — disclosed above, not hidden |

Each was verified in a throwaway `git worktree`, reverted before committing — `git status` on
`phase-3` is clean of all of them.

## 2. Synthetic voice net (`testdata/voice`)

15 calls, same invented callsigns/grid area as phase 2's patrol (`ALPHA 1`, `BRAVO 2`,
`internal/testharness.Patrol`'s `Bridge` at 51.0, -1.80), plus `CONTROL`. Distinct macOS `say`
voice per speaker (Fred / Daniel / Samantha). Call 7 (BRAVO 2) is the brief's required contact
call: "two vehicles, white pickups, by the bridge, grid four two five zero one one, two personnel
dismounted" — a 6-digit numeric grid callout rather than full alphanumeric MGRS, because spoken
NATO-phonetic zone/band letters do not transcribe reliably enough for a deterministic extractor to
depend on (tested empirically; spoken digit runs do, very reliably: "grid four two five zero one
one" → "Grid 425011" every time). Call 12 (BRAVO 2) has a pink-noise bed mixed in via ffmpeg
(brief's "one call with background noise added"), reported separately in G-VOX-6, no threshold.
"pax" was avoided in favour of "personnel" after an early test showed whisper.cpp reliably
mis-hears it as "packs" — an ASR reliability choice, not a realism one.

Generated once by `cmd/voicegen` (`say` + `ffmpeg`, both host tools) and committed — the exact
relationship `cmd/patrolgen` has to `testdata/patrol`, except `patrolgen` is pure Go and safe to
rerun inside a gate (stays wired into `gate-phase2`); `voicegen` is not wired into `gate-phase3`
for the same reason `say`/`ffmpeg` are not something a gate can assume everywhere.

## 3. ASR

whisper.cpp run **as a subprocess** (`whisper-cli`, Homebrew formula `whisper.cpp` 1.9.6, MIT),
not via cgo. Judgement call: a subprocess keeps the Go build free of a C/Metal toolchain
dependency at `go build` time (no cgo, no linking against `ggml`/Metal frameworks from Go), at the
cost of one process spawn per segment — acceptable since segments are short radio calls (a few
seconds), not a continuous stream that would make per-segment process overhead dominate.

Model: `ggml-large-v3-turbo.bin` (large-v3-turbo, per `docs/01-ARCHITECTURE.md`'s own default),
fetched once to `~/.brain/models/` (not the repo, per CLAUDE.md), from
`https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo.bin`.

```
SHA-256: 1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69
Size:    1,624,555,275 bytes
```

Pinned two ways, both exercised: directly via `mumble.ASRModelPath`/`ASRModelSHA256` config (what
the gate tests and this phase's own demo config use, since no signed loadout is provisioned on
this machine), and through the inherited loadout path (`services/inference.Loadout.ASR` /
`LoadASRArtifact`, mirroring `LoadEntailArtifacts` exactly) when `BRAIN_LOADOUT`/
`~/.brain/loadout.json` is configured — `cmd/braind` prefers the loadout pin when present. Either
path refuses to load on a digest mismatch (`voice.ErrModelDigestMismatch`), fails closed, named —
G-VOX-5.

Word-level timestamps via `whisper-cli -ml 1 -sow -oj -ojf` (one word per segment, full JSON with
per-token probability). Output format confirmed empirically, not assumed from documentation.

**Measured real-time factor** (M5 Pro, Metal backend confirmed active —
`ggml_metal_init: found device: Apple M5 Pro` in whisper-cli's own log): run over all 15 scripted
calls, each measured as its own subprocess invocation (so per-call model-load/init overhead is
included, not excluded as a best case):

```
15 calls, total audio = 81.59s, total wall-clock = 10.19s
pooled RTF = 0.125  (≈ 8× real time)
```

Per-call RTF ranged 0.066–0.330 (shorter calls pay proportionally more fixed subprocess/init
overhead — call 3, 1.93s audio, RTF 0.330; call 7, 11.09s audio, RTF 0.066). Well under 1 either
way; the subprocess design's fixed per-call cost (~0.6–0.7s) is the dominant term for very short
calls, not the audio decode itself.

## 4. Speaker binding

`internal/voice.Roster`/`LoadRoster` reads `mumble_user → callsign → cot_uid` from
`testdata/voice/roster.json` (or any configured `roster_path`). Recorded as its own observation
per binding entry at op start (`Roster.ToObservations`): lane `cot` (design doc §3's own words —
"is itself an observation in lane cot"), `producer.kind = rule`, `Door = DoorConfig` (a new value
added to `obs.Door` alongside `DoorTAK`/`DoorKafka`/`DoorMumble` — the design doc's §2 table
predates the voice lane and names only two doors; extended rather than shoehorned, documented in
`model.go`). Callsigns used by entity extraction come *only* from this roster — never guessed.

## 5. Entity extraction

Deterministic, regex-only, `internal/voice/entity.go`: numeric grid callouts ("grid NNNNNN"),
decimal lat/long with compass suffix, roster callsigns, spelled-out small-number counts, and a
closed equipment word list (`DefaultEquipmentWords` — plain nouns like "rifle"/"pickup"/"vehicle",
chosen for ASR reliability over jargon). "None invented" (G-VOX-2) is a property of the approach:
a regex match is always a substring of the already-produced ASR text; there is no step that could
manufacture a value not already present in `Text`.

`internal/voice/latlon.go`'s `ParseLatLon` turns a decimal lat/long grid entity into real WGS-84
coordinates for the map. It has no MGRS decoder and does not approximate one — a numeric-only grid
callout (this net's actual grid, "425011") never parses, by design, so the map never shows an
invented position for a grid brain cannot actually place (§6 judgement call 3).

## 6. Judgement calls, and why

1. **Hand-rolled Mumble control protocol instead of `layeh.com/gumble`.** Covered in full in §1 —
   gumble's `Dial` owns the connection with no seam for the byte-counting wrapper the brief and
   phase 2's precedent both require, and forking it would violate "vendored, unmodified."

2. **whisper.cpp as a subprocess, not cgo.** Covered in §3 — avoids a C/Metal build-time
   dependency for the Go toolchain at the cost of per-segment process overhead, acceptable for
   short radio calls.

3. **`ParseLatLon` has no MGRS decoder; a numeric grid callout is cited but never mapped to a
   pin.** The brief's own §4.1 names `ev:span` resolving to "words," not a geo-coordinate — a map
   pin for every grid was my own reach, not the spec's requirement, and inventing a decode for a
   6-digit synthetic callout with no real zone/band letters would be exactly the kind of
   measured-vs-invented distinction this whole phase is built to respect. The transcript panel
   still shows the grid text and its evidence ID on click; it just does not get a pin unless it
   resolves to real coordinates.

4. **The voice observation's `media.url` points at a WAV file brain itself wrote
   (`internal/voice.WriteWAV16`), not a reference into an external media server.** Unlike the
   video lane (RTSP/MediaMTX, `docs/01-ARCHITECTURE.md` §4), there is no existing media server in
   the voice path — Mumble delivers audio over the same control connection, not a separate
   stream brain could point at. Writing the decoded PCM locally and citing that file is the
   honest equivalent for this lane.

5. **`DoorMumble` and `DoorConfig` extend `obs.Door`,** which phase 1's design doc describes as
   "tak or kafka." The voice lane and the speaker-binding-from-config fact are both new physical
   origins this phase introduces; extending the field is more honest than mislabelling either as
   one of the two existing doors.

6. **`EvidenceIDForTranscript` mints a new evidence-ID kind not in the design doc's §4.1 table.**
   A transcript observation needs *some* identity for the store to look it up by
   (`store.ByEvidenceID`) even though claims cite its derived `span` IDs, not the transcript
   directly — `ev:transcript:<key>` follows the same `<kind>:<key>` shape the other five kinds
   use.

7. **`gate-phase3` is hermetic, using `testharness.MumbleServerDouble`, not a live `brain-murmur`
   container** — exactly phase 2's own "gate scope" split for `TAKServerDouble`. The real,
   unmodified `internal/door/mumble` code runs against it; only the network endpoint is fake. The
   live container is for the demo and the manual mutant/RTF verification above, not the automated
   gate.

8. **G-VOX-6's word-error-rate normalization splits on hyphens** (in addition to the usual
   punctuation) after the first measurement showed whisper.cpp sometimes rendering "Alpha 1" as
   "Alpha-1" — a hyphenation variant, not a recognition error, that was inflating WER for reasons
   unrelated to transcription quality. Pooled WER moved from 14.37% to 11.88% after the fix; both
   numbers are real measurements of the same audio, the second is simply fairer.

## New dependencies and licences

| Dependency | Licence | Why |
|---|---|---|
| `github.com/pion/opus` v0.1.0 | MIT | Pure-Go Opus decoder (SILK+CELT hybrid) — the one piece genuinely out of reasonable hand-roll scope this phase |
| `layeh.com/gumble` | MPL-2.0 | **Evaluated, not vendored** — licence is acceptable per the brief; not used because its `Dial` owns the connection with no seam for the byte-counting wrapper (§1) |
| `ghcr.io/mumble-voip/mumble-server` (container, test infra) | Mumble project's own (BSD-style) | `brain-murmur` test server, not a Go dependency, never linked into brain |
| `whisper.cpp` (Homebrew `whisper-cpp`/`whisper.cpp` 1.9.6) | MIT | Run as an external subprocess (`whisper-cli`), never linked into the Go binary |
| `ffmpeg` (Homebrew) | **GPL-3.0-or-later** (Homebrew's default build enables some GPL components) | Shelled out to by `cmd/voicegen` (dev-time test-data generation) and `internal/testharness`'s Ogg/Opus test helpers only — never invoked by, linked into, or shipped with `cmd/braind` or any product binary. CLAUDE.md rule 6 is "no GPL/AGPL code **linked** into brain"; this is a separate host process brain's product code never calls, the same relationship a developer's shell has to `git` or `make`. Flagged here explicitly rather than left for someone to notice, since GPL is otherwise a hard no in this repo. |
| `github.com/ggerganov/whisper.cpp`'s model, `ggml-large-v3-turbo.bin` | OpenAI Whisper weights, redistributed by the whisper.cpp project | Fetched to `~/.brain/models/`, not the repo; digest pinned (§3) |

`go mod vendor` run; `vendor/modules.txt` updated; `GOFLAGS=-mod=vendor GOPROXY=off go build ./...`
confirmed offline-clean. `pion/opus` is a **direct** dependency (imports corrected via
`go mod tidy`, commit `e0741d2`) — door.go imports it directly, it was initially miscategorized as
indirect by the first `go get`.

## Gate results (this machine)

```
$ make gate-phase3
go build ./...
go vet ./...
go test ./internal/... -run 'Gate' -v
--- PASS: TestGateOBS2_DoorIndependence
--- PASS: TestGateOBS5_ZeroBytesToServer
--- PASS: TestGateOBS5b_ZeroBytesOnMulticast
--- PASS: TestGateEV3_BrainsOwnKeyIdentifiers
--- PASS: TestGateVOX1_SpeakerMatchesGroundTruth        (21.9s)
--- PASS: TestGateVOX2_GridsExtractedNoneInvented       (21.9s)
--- PASS: TestGateVOX3_ZeroAudioBytesSent               (21.9s)
--- PASS: TestGateVOX4_CitationsResolve                 (21.9s)
--- PASS: TestGateVOX5_WrongDigestRefused               (0.0s)
--- PASS: TestGateVOX6_WordErrorRate — pooled WER 11.88% (19 edits / 160 reference words), clean calls only
--- PASS: TestGateOBS1_SchemaRejection
--- PASS: TestGateOBS3_SupersedeLeavesBoth
--- PASS: TestGateOBS4_TSourceNeverFromTReceipt
./scripts/gate-iso1.sh
gate-iso1: PASS — superConductor unchanged (head=56406a14a76c5075438c6ed2087e7f207c726bd1)
./scripts/gate-prd1.sh
gate-prd1: PASS — no Kafka producer, no CoT writer, reachable in brain's product code
gate-phase2: ALL GREEN
go test ./internal/gate/... -run 'TestGateVOX' -v
(same six G-VOX tests, PASS)
./scripts/gate-prd2.sh
gate-prd2: PASS — no audio-send call reachable in internal/door/mumble
gate-phase3: ALL GREEN
```

`GOFLAGS=-mod=vendor GOPROXY=off go build ./...` and `go vet ./...` both clean. `gofmt -l` clean
on every file this phase touched (pre-existing unformatted files from earlier phases —
`internal/obs/store.go`, `services/knowledge/*`, `services/seal/seal_darwin.go`,
`internal/sealkey/key.go`, `internal/door/tak/cot.go`, `internal/door/kafka/door.go` — are
untouched by this phase and left as found).

## Not built, and why

- **A real Mumble ↔ brain production use of the Secure Enclave path on a signed, provisioned
  build.** Unchanged from phase 2's own note — this machine runs an unsigned dev binary, so
  `BRAIN_DEV_SOFTWARE_KEY=1` is what every run in this report used; the daemon always logs which
  mode is in effect.
- **An automated, committed screenshot of the map UI.** Verified visually with a Playwright
  screenshot during the build (§"How to run it" / commit `708f339`'s message), but the screenshot
  itself was not checked in — it is a point-in-time demo artifact, not a fixture anything depends
  on, and the two gate properties it would illustrate (a grid pin vs. a speech-marker ring, and
  click-to-cite) are both exercised by code the reviewer can re-run live rather than trusting an
  image.
- **MGRS alphanumeric grid decoding** — judgement call 3 above: not built, deliberately, rather
  than invented.
- **The silent-client question's resolution** — settled with numbers (§0), but the *decision*
  (what to do about it) is the operator's, per the brief.
- **A production superUser/admin flow for channel provisioning.** `Patrol-Net`/`Admin` were
  created once, by hand, via the server's printed `SuperUser` password (a one-time test-setup
  step using the same hand-rolled protocol code, run interactively — never committed, never part
  of `cmd/braind`'s own capability, since brain's listener never needs to create a channel, only
  join one that already exists).

Everything else in the brief's "voice lane" and gate sections is built and green, per the table
above and `make gate-phase3`'s own output.
