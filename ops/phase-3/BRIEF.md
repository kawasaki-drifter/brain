# Phase 3 brief — BUILDER (voice lane)

*Written 2026-12-10 by the adjudicator. A separate reviewer context will check the gate after you.*

## Process rules (learned in phase 2)

- **No background agents or background tasks.** Everything in the foreground; long waits get an explicit
  timeout. A session that hits the background-task ceiling is killed and loses uncommitted work.
- **Commit as soon as each item is green.** Never end the session with uncommitted work.
- Containers: `colima nerdctl -- …` (profile `default`). Never touch the old `fts` container. `brain-fts`
  from phase 2 may be reused or replaced.

## Branch

Create `phase-3` from `main` (which is phase 2, PASS). Work only there.

## 0. Settle the silent-client question first (timebox: 60 minutes of effort)

Phase 2 found brain's TAK stream door received **0 of 122** events from FreeTAKServer while silent, and was
disconnected about every 60 s. The lead: TAK servers only route to clients that have announced themselves.

1. Prove or disprove the lead **in the test harness only**: a harness client (not brain) connects, stays
   silent, and counts events; then a harness client sends one SA/presence event first, and counts again.
2. Repeat against OpenTAKServer if you can stand up its proper stack (OpenTAKServer + RabbitMQ, separate
   `brain-` prefixed containers) within the timebox; otherwise FreeTAKServer alone.
3. **Do not add any sending to brain's product code**, whatever the answer. brain publishes nothing
   (`docs/00-PRODUCT.md` §3). Record the finding with numbers in `ops/phase-3/BUILD-REPORT.md` as an
   operator decision to be made; the adjudicator will put it to the operator.

## 1. Voice lane

1. **Mumble test server** — a `brain-murmur` container (official Mumble server image) with two channels.
2. **Listener** — `internal/door/mumble`: a receive-only Mumble client that joins the configured channels
   self-muted and self-deafened-to-send, receives each user's Opus stream separately, and emits `voice`
   observations (`docs/design/observation-and-evidence.md` §3) with per-speaker segments (start/end by
   voice-activity, speaker = Mumble user and session). Use a pure-Go Mumble library if one has an
   acceptable licence (check and record; MPL-2.0 is acceptable as a vendored, unmodified dependency,
   GPL/AGPL is not); otherwise implement the minimal protocol subset yourself. It must never send an
   audio packet. Wrap the connection so every byte sent is counted, separating protocol bytes (auth,
   ping, required control) from audio bytes, with no raw connection left reachable (phase 2's lesson).
3. **Synthetic voice script** — `testdata/voice/`: a scripted net of 10–15 radio calls between ALPHA 1,
   BRAVO 2 and a CONTROL station, consistent with the phase-2 patrol (same invented callsigns, times and
   grid area), including: Bravo 2's "Contact, two vehicles, white pickups, by the bridge" with an MGRS grid,
   counts, an equipment word, and one call with background noise added. Generate audio with macOS `say`
   (distinct voices per speaker) and `ffmpeg` if present; a harness *sender* client (test-only, never in
   `cmd/braind`'s dependency closure) plays it into `brain-murmur`. Keep the ground-truth transcript as data.
4. **Speech-to-text** — whisper.cpp on Metal, model `large-v3-turbo` (ggml). Fetch the model once into
   `~/.brain/models/` (not into the repo), record its SHA-256, and pin it through the inherited loadout /
   magazine path so a mismatched file fails closed. Run whisper.cpp as a library via cgo or as a local
   subprocess — your call, recorded. Output `transcript` observations with word timings, citing their
   `voice` observation.
5. **Speaker binding** — the operator's mapping (Mumble user → callsign → CoT UID) is read from config at
   op start and recorded as an observation (`producer.kind = rule`), so every transcript speaker is cited,
   not assumed.
6. **Entity extraction** — deterministic, no model: MGRS and lat/long grids, callsigns from the bound roster,
   counts, and an equipment word list. Each entity carries its character span and becomes part of a
   `span` evidence ID (`ev:span:…#t0-t1`) per the spec.
7. **Map** — pins for spoken grids, and a speech marker at the speaker's last CoT position when no grid
   was said; clicking shows the transcript line and its evidence ID.

## Gate (`make gate-phase3`; phase 2's gate must stay green too)

- G-VOX-1 On the scripted net, every transcript segment's speaker matches ground truth.
- G-VOX-2 Every grid in the script is extracted, and none is invented.
- G-VOX-3 brain's Mumble connection sends **zero audio bytes** across a full net replay (counted at the
  wrapper; protocol bytes reported separately and explained).
- G-VOX-4 Every `transcript` observation cites an existing `voice` observation, and every `span` evidence ID
  resolves to words inside its time window.
- G-VOX-5 A wrong-digest ASR model file is refused at load (fails closed, named error).
- G-VOX-6 Word error rate on the clean calls ≤ 15 % against ground truth (report the noisy call separately,
  no threshold).
- G-PRD-2 The static audit also fails on any audio-send call in `internal/door/mumble`.

## Done means

Build and vet clean, both gates green, `ops/phase-3/BUILD-REPORT.md` committed: what was built, judgement
calls and reasons, new dependencies with licences, model digest, measured ASR speed (real-time factor) on
this M5, the silent-client finding with numbers, anything not built and why. Then stop.
