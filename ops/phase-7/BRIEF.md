# Phase 7 brief — BUILDER (shell, replay, PDF export, drone-trained detector, demo runbook)

*Written 2026-12-12 by the adjudicator. Operator: "Go ahead" (20:17). A separate reviewer checks the gate after you.*

## Process rules

- Foreground only: no background agents, no background tasks, no scheduled wake-ups. Long jobs (training) run in
  the foreground with an explicit timeout, in chunks, checkpointing to disk.
- Commit after every step and append to `ops/phase-7/BUILD-REPORT.md` as you go. The driver refuses to start the
  reviewer on a dirty tree.
- brain's Ollama on 11435 only; `ollama pull` stays denied. Containers via `colima nerdctl --`, `brain-` prefix;
  never the old `fts`. Never touch superConductor's state; reading its source for reference is fine.

## Branch

Create `phase-7` from `main` (phase 6 accepted with limits — read `ops/phase-6/ACCEPTED-WITH-LIMITS.md`).

## 1. The shell (Instrument visual language)

Restyle brain's loopback web UI (served by `braind`; stays a web UI, not SwiftUI — faster to build and the demo
runs in a browser) in superConductor's Instrument language: persistent left rail, status strip, IBM Plex Sans +
Mono **bundled** (OFL; copy the font files from superConductor's repo source with their licence, record it),
grounding-class badges (teal `measured`, blue `computed`, amber `inferred`, red/grey UNKNOWN with the failed
check). Surfaces:

- **Op** (default): the map (CoT tracks, geo-registered video tracks, radio pins), the insight feed, and one Ask
  box that also produces reports ("SITREP", "timeline").
- **Feeds**: each door and stream — connected/stale, rates, rejections, bytes-sent counters (all zero-publish).
- **System**: the magazine — every model with its source, licence, grade and pinned digest; seal and key custody
  status; brain's Ollama status.
- **Provision**: the op-start settings the operator sets (speaker↔callsign binding, named areas, streams).

Every text field from the network or a model is escaped; a strict Content-Security-Policy forbids any external
load.

## 2. Replay

From the sealed store, replay an operation on a timeline: a scrubber and play controls at 1×/4×/16×, with the map,
insight feed and transcript in step. Replay reads only stored observations and insights; it never re-runs models.

## 3. PDF export

Export a report (SITREP, timeline) to a local PDF: every line with its class badge and evidence IDs, **UNKNOWN lines
included**, keyframes inline for video evidence, header "SYNTHETIC / DEMO DATA" plus date, time and generator
model with digest. Pure-Go PDF library with a permissive licence (record it). Download to the operator's machine
only; nothing is sent anywhere.

## 4. Drone-trained detector

RF-DETR on AU-AIR scores precision 0.33 / recall 0.28. Fine-tune RF-DETR (Apache-2.0) on **AU-AIR (CC-BY) only**:
split by **flight**, never by frame (no frames from a test flight in training); train on Apple-silicon MPS in
checkpointed chunks within a few hours; export to ONNX; pin through the magazine. Report precision/recall per
class on the held-out flights before and after, fps, and the training time. Ultralytics/YOLO (AGPL) and VisDrone
(non-commercial research licence) stay out. If fine-tuning cannot beat the baseline inside the time box, keep the
baseline and report honestly.

## 5. Demo runbook

`ops/DEMO.md` and `make demo`: one command brings up the testbed, braind, the AU-AIR clip, the voice net and the
CoT replay; the runbook scripts the 15-minute demo with the **rehearsed questions** from
`ACCEPTED-WITH-LIMITS.md` (Q1, Q2, Q4, SITREP) and a "do not ask" list (L1-shaped questions).

## Gate (`make gate-phase7`; gates 2–6 stay green)

- G-UI-1 A hostile-string fixture (script tags, attribute breakers, unicode tricks) placed in every network- and
  model-origin field renders inert in every surface (headless browser check).
- G-UI-2 The page makes zero non-loopback requests (CSP plus a headless-browser network log).
- G-REP-1 Replay of the demo scenario shows the same insights at the same times as the live run.
- G-PDF-1 The exported SITREP contains every line from `/v1/report`, UNKNOWN lines included, with evidence IDs; a
  mutant that drops UNKNOWN lines → RED.
- G-DET-1 The fine-tuned detector is digest-pinned and fails closed; the held-out-flight P/R is reported, and a
  check proves no test-flight frame appears in the training list.
- G-DEMO-1 `make demo` brings the stack up from cold and the rehearsed questions return their verified answers.

## Done means

All gates green; BUILD-REPORT.md with screenshots of each surface (committed, small), the detector before/after
table, and the demo runbook dry-run. Commit. Stop.
