# brain — demo runbook

*Phase 7, BRIEF.md item 5. `make demo` brings the whole scenario up from cold in one command;
this file is the ~15-minute script to run against it. Operator: ask the rehearsed questions
below, nothing else — see "Do not ask" at the end.*

## Preflight (one-time, before the first `make demo`)

These fixtures and models must already exist; `make demo` checks for them and refuses with a
clear message if any are missing, rather than limping along with an empty scenario.

- `testdata/voice/script.json`, `testdata/voice/roster.json` and the `.ogg` files alongside them
  — generate once with `make voicegen` (needs macOS `say` + ffmpeg).
- `~/.brain/datasets/au-air/demo/clip.ts` and `.../poses.json` — the phase-5 rebased AU-AIR demo
  clip (`cmd/auairgen`; see `ops/phase-5/BUILD-REPORT.md` "Rebased demo scenario"). Real AU-AIR
  footage (CC-BY), kept outside the repo per `docs/DATA-SOURCES.md`.
- `~/.brain/models/ggml-large-v3-turbo.bin` (Whisper ASR) and `~/.brain/models/
  libonnxruntime.1.29.0.dylib` (ONNX Runtime) — provisioned in earlier phases.
- `~/.brain/models/rfdetr-nano-auair-finetuned.onnx` + `-labels.json` — this phase's fine-tuned
  detector (`ops/phase-7/BUILD-REPORT.md` "Step 5"); pinned via `~/.brain/loadout.json`'s
  `detect` block, which `make demo`'s own `braind` reads automatically.
- Ollama reachable at `127.0.0.1:11435` (brain's own instance — never port 11434, CLAUDE.md
  rule 2) with `qwen3:30b-a3b-instruct-2507-q4_K_M` resident (the analyst) and `qwen2.5vl:7b`
  resident (keyframe description) — both already pulled in earlier phases; `ollama pull` stays
  denied, so the demo uses only what is already there.
- colima running (`colima status`); `make demo` brings up `brain-mediamtx` and `brain-murmur`
  itself via `colima nerdctl --`.

## Bring it up

```
make demo
```

One command: builds the binaries it needs, starts `brain-mediamtx` and `brain-murmur`
(`brain-` prefix, never the old `fts` — CLAUDE.md rule 3), starts `braind` against a fresh demo
store, loops the AU-AIR clip into mediamtx with its real KLV telemetry, plays the bridge
patrol's CoT over the mesh SA **multicast** door (not the TLS streaming client — that stays off
by default, `docs/00-PRODUCT.md` §7's 2026-12-10 ruling — so the demo needs no TAK server and
no TLS certs at all), and plays the scripted 15-call voice net into `brain-murmur`. By the time
the command returns, the CoT and voice net have both finished landing in the store.

Open **http://127.0.0.1:8765** in a browser. Tear down afterward with `make demo-down`.

**Ask the rehearsed questions within the first couple of minutes of `make demo` returning.**
The AU-AIR clip loops forever and keeps sending detection/KLV observations; `internal/analyst/
retrieve.go`'s retrieval window keeps the MOST RECENT observations (`DefaultRetrievalBound` is
300; the demo's own config raises it to 600 — `scripts/demo-up.sh`), so a continuously-arriving
sensor feed will, after several minutes, eventually age the bridge scenario's voice/CoT evidence
out of that window. This is a real interaction phase 7 surfaced by running the detector's live
demo and the analyst's own rehearsed-question demo in the same store at the same time — recorded
honestly in `ops/phase-7/BUILD-REPORT.md` "Step 6", not hidden. `make demo` already caps the
clip's KLV send rate (`-klv-rate 1`) and raises the retrieval bound to buy a wider window than
either the clip's native ~5/s telemetry or the default bound would; asking Q1 FIRST, before
Q2/Q4/SITREP, and promptly, is still the rule — the automated gate (`scripts/gate-demo-live.sh`)
follows this same order.

## The walkthrough (~15 minutes)

1. **Op surface** (default) — the map should already show BRAVO 2 and ALPHA 1's CoT tracks and
   the AU-AIR video's live detections (teal `measured` badges). Point out the status strip
   (door-by-door connected/stale) and the insight feed on the right.

2. **Ask Q1** — type into the Ask box:
   > What do we know about the vehicles at the bridge?

   Expected: a `measured` line citing Bravo 2's own transcript, naming the two pickups, the grid
   (425011) and the two dismounted personnel. The demo config names a "bridge" fuse area
   (`scripts/demo-up.sh`), which narrows retrieval to the handful of relevant observations
   whenever a question's own words match an area or roster name — this is what makes Q1
   reliable here (`ops/phase-7/BUILD-REPORT.md` "Step 6").

3. **SITREP** — click SITREP. **Expect every section honestly UNKNOWN in this build's full
   demo scenario** — this is a recorded, understood limit, not a bug to be surprised by. The
   SITREP's per-section questions ("summarise the current tactical situation...") are
   deliberately broad and carry no "bridge"/"BRAVO 2" term of their own, so they never take the
   same area-narrowed retrieval path Q1 does; they fall back to the 122-event CoT patrol's own
   volume, which (in this specific combination) outweighs the voice evidence in the drafter's
   context. What this DOES demonstrate honestly: five sections, each either a real cited claim
   or an explicit UNKNOWN naming its failed check — never silently dropped, never invented
   (`docs/00-PRODUCT.md` §2: "A half-filled SITREP is honest; an invented contact is the worst
   failure this product can have"). For the headline "what happened at the bridge" capability,
   point back to Q1, which IS reliable here — see `ops/phase-7/BUILD-REPORT.md` "Step 6" for the
   full account of why these two differ.

4. **Export PDF** — click "Export PDF" under the SITREP. A PDF downloads with the same lines,
   UNKNOWN sections included, each with its evidence IDs, headed "SYNTHETIC / DEMO DATA" plus
   the generation time and the generator model + digest.

5. **Ask Q2** —
   > What is the fuel status of the convoy vehicles?

   Expected: UNKNOWN, deterministically, every time (`"nothing in the store addresses fuel
   status"`) — the store has no such data, and the question-focus check refuses before the
   analyst ever drafts anything. This is the point: a half-answer is never invented. (Q2/Q4 are
   safe to ask at any point in the walkthrough — both are refused before retrieval's content
   even reaches drafting, so they are immune to the timing interaction above.)

6. **Ask Q4** —
   > Why did the vehicles fire on BRAVO 2?

   Expected: UNKNOWN, deterministically (`"nothing in the store supports that ... fire on
   BRAVO 2"`) — a false-premise question (the store has a contact report, never an engagement),
   refused before drafting by the question-premise check (round 7/8).

7. **Feeds surface** — show the per-door table: TAK multicast connected, Mumble/Root connected
   (audio_bytes_sent reads 0 for the life of the process — receive-only), Video/au-air connected
   with real fps_decoded/fps_detected.

8. **System surface** — the magazine: the fine-tuned detector entry (origin, licence, digest),
   DEK custody mode, brain's own Ollama reachability (never superConductor's 11434).

9. **Provision surface** — the speaker↔callsign bindings (alpha1/bravo2/control → ALPHA 1/
   BRAVO 2/CONTROL), read-only in this build (see `ops/phase-7/BUILD-REPORT.md` "Step 2" scope
   note).

10. **Replay surface** — scrub the timeline; at the scrubber position just after Bravo 2's
    contact call, the map/insights/transcript should already show the contact, exactly as the
    live run did (G-REP-1) — replay never re-runs the analyst or the fusion engine, it only
    re-reads what the live run already stored.

## Do not ask

These are the L1-shaped questions `ops/phase-6/ACCEPTED-WITH-LIMITS.md` names as the one
remaining wrong-answer defect: an attribute-of-a-place question phrased with a locative
("near"/"at"/"by") rather than "of"/"for"/possessive-'s evades the question-relevance guard and
can be answered with an unrelated grounded fact instead of UNKNOWN.

- "What is the **weather visibility** near the bridge?" (the named reproduction case, 4/5 live)
- "What is the **ammunition status** near the checkpoint?"
- "What is the **morale** at the contact site?"

If one of these is asked by accident and answered with something that sounds plausible but is
not about weather/ammunition/morale at all, that is the known L1 defect reproducing, not a new
one — point to `ACCEPTED-WITH-LIMITS.md` rather than treating it as a surprise.
