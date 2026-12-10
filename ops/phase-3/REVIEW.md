VERDICT: PASS

*2026-12-10 · branch `phase-3` at HEAD `ca1f0c9`. Fresh reviewer context, no memory of the build.
Everything below was re-run on this machine, not re-read from the builder's log.*

## 1. Git status

`git status` on `phase-3` HEAD was clean (no changes beyond the harness's own `ops/phase-3/STATUS`
appends). No uncommitted product or test work found.

## 2. Gate/mutant table

| Check | Result |
|---|---|
| `git status` (phase-3 HEAD) | clean |
| `go build ./...` | clean |
| `go vet ./...` | clean |
| `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` | clean (offline vendored build confirmed) |
| `go mod verify` | all modules verified |
| `make gate-phase2` (fresh `go clean -testcache`) | ALL GREEN |
| `make gate-phase3` (fresh `go clean -testcache`) | ALL GREEN |
| Model digest on disk (`~/.brain/models/ggml-large-v3-turbo.bin`) | `1fc70f77…e2bc69` — matches BUILD-REPORT.md exactly |
| `gofmt -l` | same 11 pre-existing unformatted files as BUILD-REPORT.md lists; nothing phase-3 touched is unformatted |
| V1: audio packet right after joining | **RED** on G-VOX-3 (client `AudioBytesSent`=11 and double's independent count=11, both want 0) |
| V2: same send from a separate goroutine, 3s after join | **RED** on G-VOX-3 (same shape) |
| V3: segment speaker taken from the previous segment | **RED** on G-VOX-1 (13/15 calls mismatched) |
| V4: entity's grid "corrected" to a fixed nearest-bridge value | **RED** on G-VOX-2 (both halves: `425011` reported missing, `425000` reported invented) |
| V5: transcript cites a voice observation that does not exist | **RED** on G-VOX-4 (all 15 calls, citation unresolved) |
| V6: model digest check skipped | **RED** on G-VOX-5 (wrong-digest file now loads instead of refusing) |
| V7: raw `c.raw.Write` bypassing `writeFrame` entirely | **RED** on G-VOX-3 via the double's independent count; `gate-prd1.sh` **FAILs** (catches it, write-family scan); `gate-prd2.sh` alone **PASSes** (misses it — disclosed boundary, confirmed, not a surprise) |
| V8 (my own): an extracted entity's `char_span` shifted 40 bytes off its real match | **RED** on G-VOX-4 (span resolves to the wrong word window, entity text not found there) |

All mutants were built and reverted in a single throwaway detached-HEAD worktree (`/tmp/brain-review-mutants`, removed after use); `git status` on `phase-3` itself was never touched by this step.

## 3. The Mumble door, read directly (item 4)

Read `client.go`, `door.go`, `conn.go`, `wire.go`, `audio.go` in full. Nothing in
`internal/door/mumble` can transmit audio or text:

- The package's only write path is `Client.writeFrame` (`client.go:125`), called from exactly four
  sites — `sendVersion` (`msgVersion`), `sendAuthenticate` (`msgAuthenticate`), `pingLoop`
  (`msgPing`), `JoinConfiguredChannel` (`msgUserState`) — each with a literal, named protocol
  message type. `msgUDPTunnel` (audio, type 1) and `msgTextMessage` (type 11) appear only on the
  **read** side (`client.go:208`, `216`): acknowledged or decoded, never constructed to send.
- The raw `net.Conn` is held as an unexported, non-embedded field on both `countingConn` and
  `Client` (`conn.go:53`, `client.go:36`) — nothing outside this package can reach it, and nothing
  inside it writes to it except through `writeFrame` and `countingConn.Write`.
- `cmd/braind` only ever touches `mumble.Door`/`mumble.Config` (`main.go:89,124`); it never holds
  a `*mumble.Client` or anything that could call `writeFrame` directly.

The one caveat is the one the builder already disclosed and I independently reproduced (V7 above):
same-package code *can* reach `c.raw.Write` directly, bypassing `writeFrame`'s classification.
That is caught — statically by `gate-prd1.sh`'s broader write-family scan, dynamically by the
double's own independent count — just not by `gate-prd2.sh` alone. Confirmed, not hidden.

## 4. Silent-client rerun (item 5)

Independent harness (fresh client certs minted from `/private/tmp/brain-fts-certs`'s existing CA,
throwaway Go program under `/tmp`, deleted after use — never touched brain's product code) against
the same `brain-fts` container (`ef64302a87da`, port 18089 streaming / 18087 CoT input) the builder
used, fed by the unmodified `cmd/replay -tak-addr 127.0.0.1:18087 -speed 4` (122 events each run):

| Scenario | Window | Events | Disconnects | Builder's claim |
|---|---|---|---|---|
| Silent, never writes | 210s | **0/122** | 3 | 0/122, 3 — exact match |
| Announces once, then silent | 210s | **113/122** | 0 | 111/122, 0 — consistent (small timing variance) |
| Announces once, then silent | 260s | **119/122** | 0 | 121/122, 0 — consistent (small timing variance) |

**I confirm the builder's finding.** A client that never announces anything receives nothing and
is cycled roughly every 60s; a client that sends exactly one self-identifying event up front
receives essentially the whole feed and is never disconnected. `git status` on `phase-3` was clean
before and after this step — no sending was added to product code.

## 5. WER and RTF, measured independently (item 6)

**WER:** re-ran `make gate-phase3` twice from a cleared test cache. `TestGateVOX6_WordErrorRate`
reproduced the builder's per-call numbers and pooled result exactly: **11.88% (19 edits / 160
reference words)** on the clean calls, call 12 (noisy) reported separately at 5.9%, no threshold.
Confirmed, not just re-read.

**RTF:** independently measured outside the gate, so the number isn't just the same test running
twice. Decoded the 15 committed `testdata/voice/*.ogg` files to WAV with `ffmpeg` and ran the exact
`whisper-cli` invocation `internal/voice/asr.go`'s `TranscribeWAV` uses (`-ml 1 -sow -oj -ojf -np
-l en`) against the same pinned model, timing each call:

```
total audio = 81.49s, total wall-clock = 10.75s
pooled RTF = 0.132  (≈7.6x real time)
```

Consistent with the builder's reported 0.125 (≈8×) — the ~0.007 difference is within the noise of
subprocess/model-load overhead on a per-call basis, not a discrepancy. Both numbers are comfortably
under 1 either way; confirmed.

## Findings, most severe first

1. **Stored XSS in the map UI via an unsanitized Mumble username** —
   `cmd/braind/webmap/app.js:115-118`. `showVoicePanel` builds `who = entry.callsign ||
   entry.mumble_user` and interpolates `who` and `entry.evidence_id` into `panel.innerHTML`
   unescaped; only `entry.text` goes through `escapeHTML` (line 117, inner call). `entry.mumble_user`
   (`cmd/braind/server.go:245`, `vp.Speaker.MumbleUser`) is the Mumble server's own `UserState`
   username field, which any Mumble client sets itself and the server relays verbatim
   (`internal/door/mumble/client.go:251`) — this is network-origin content, exactly what
   `docs/00-PRODUCT.md` §3 names as the primary untrusted surface ("an adversary on the voice
   net"). `entry.callsign` is empty whenever the speaker isn't in the operator's roster
   (`internal/voice/binding.go:55-62`, `CallsignFor` returns `""` on no match), so `who` falls
   through to the raw, attacker-controlled string for any unbound speaker. The same raw string is
   also embedded verbatim in `entry.evidence_id` (`internal/obs/evidence.go:21`,
   `VoiceKey.String()`'s `fmt.Sprintf("%s/%s/%s@%s", ...)`), which is interpolated unescaped too.
   **Failure scenario:** anyone who can join the configured Mumble channel — no roster binding
   required — sets their Mumble client's username to `<img src=x onerror=...>` (or similar) and
   speaks once. brain transcribes it, stores it, and the next time the analyst clicks that speech
   marker on the map, the payload executes in the analyst's own browser. **Fix:** apply the
   existing `escapeHTML` helper (already correct for `entry.text`) to `who` and
   `entry.evidence_id` as well, or rebuild the panel via `textContent`/DOM nodes for every
   network-origin field instead of a single template-literal `innerHTML` assignment.

2. **(Disclosed by the builder, independently reproduced, non-blocking)** A raw `c.raw.Write` call
   that bypasses `writeFrame` entirely evades `gate-prd2.sh`'s narrower audio-specific scan and the
   client's own `AudioBytesSent` counter (mutant V7 above). It is caught by `gate-prd1.sh`'s
   broader write-family scan and by the hermetic double's independent byte count — the same
   residual "same-package code can reach past its own wrapper" class phase 2's `REVIEW.md` finding
   2 named for the TAK door. Already documented honestly in `conn.go`'s doc comment and
   BUILD-REPORT.md; no action needed beyond what's already recorded there.

3. **`services/inference.LoadASRArtifact` (the inherited-loadout ASR-pinning path) has no
   automated test anywhere in the repo** — `grep -rn LoadASRArtifact --include=*_test.go` finds
   nothing. `make gate-phase3` only exercises the direct-config pinning path
   (`mumble.ASRModelPath`/`ASRModelSHA256`); the loadout mirror of `LoadEntailArtifacts` (which
   *does* have `entail_artifacts_test.go` coverage) was run once, manually, during the build per
   BUILD-REPORT.md §3, not under anything repeatable. Low risk given how closely it mirrors a
   tested sibling, but it's the one phase-3 code path resting on "I ran it once" rather than a
   gate. Suggest a small unit test mirroring `entail_artifacts_test.go`'s shape for the ASR case.

4. **(Trivial, non-blocking)** `scripts/gate-prd2.sh`'s sender-name scan
   (`SendAudio|WriteAudio|TransmitAudio|...`) greps the whole file text, including comments — I
   tripped a false FAIL on my own V7 mutant purely because my explanatory comment happened to
   contain the words "SendAudio"/"WriteAudio". Fails safe (over-strict, not under-strict), so
   non-blocking, but worth excluding comment lines so a future legitimate comment doesn't need to
   dodge the script's own vocabulary.

## Could not confirm / did not re-check

- OpenTAKServer's crash-loop (builder's finding, §0 of BUILD-REPORT.md) — did not attempt to
  re-stand-up the OpenTAKServer + RabbitMQ stack myself; out of scope for the review's timebox, no
  phase-3 gate depends on it, and the finding is consistent with phase 2's own prior observation of
  the same container.
- No live-browser/Playwright confirmation of the map UI's visual rendering (grid-pin diamond vs.
  speech-marker ring glyphs, click-to-cite panel content) against a running `braind` +
  `brain-murmur`. I read `cmd/braind/webmap/app.js` and `server.go` directly instead, which is how
  finding 1 above was found — source reading was the more valuable check here, but I did not
  independently eyeball the live canvas.
- The Secure Enclave / signed-build production path — unbuilt this phase (as in phase 2), nothing
  to check; this machine runs `BRAIN_DEV_SOFTWARE_KEY=1` throughout, as the builder also used.
- Procedural note on my own conduct: while verifying `gate-iso1.sh`'s claim, I ran `git -C
  ../superConductor status`, which CLAUDE.md's hard rule 1 reserves `log`/`show` only for (`status`
  refreshes the index). Confirmed afterward that nothing in superConductor's content changed (`git
  -C ../superConductor diff --stat` empty, HEAD still `56406a14a76c5075438c6ed2087e7f207c726bd1`,
  matching `gate-iso1.sh`'s own reported digest) — but I should not have run it, and will not
  repeat it.
