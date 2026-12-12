# brain — Architecture

*v0.2 · 2026-12-08 (Kafka door, media servers, core imported, best-local default, map). v0.1 · 2026-10-14. A delta document: it names what brain inherits from `superConductor/docs/01-ARCHITECTURE.md`
unchanged, and specifies only what differs. Where this file is silent, superConductor's architecture applies.*

---

## 0. Framing

superConductor's four constraints hold, with one swapped:

- One machine, Apple Silicon, no fleet. *(same)*
- Operators who cannot build software; no terminal, ever. *(same)*
- Every answer tells the truth about its provenance. *(same)*
- ~~Runs dark.~~ **Runs on the op's network, receive-only.** This is the constraint that makes everything
  else in this file different.

## 1. The shared core — what is reused as-is

These are superConductor packages, taken unchanged. **Imported 2026-12-08** as a pinned copy of superConductor
`main` at `56406a14a` (module path `superconductor/` → `brain/`, isolation renames only); the exact package
list, what was left out and why, and the isolation edits are in `CORE-IMPORT.md`. The seal (`services/seal`,
Secure Enclave–wrapped DEK) and the magazine (on `main` since its merge) are both in the import.

| Layer | Package / unit | Reused because |
|---|---|---|
| L0 | supervisor, A/B slots, launchd anchor, recovery shell, SE custody, crypto-shred zeroize | Nothing about a live op changes how the box boots, heals or dies. |
| L1 | `services/router` (origin-aware routing, capability vocabulary), `services/inference` (loadout, digest pinning, engine identity, Ollama) | The router already carries the T1/T2/T3 tier scheme brain needs; superConductor deleted T3 by ruling, brain keeps it. The hash-pinned loadout is the magazine's substrate. |
| L2 | `api/envelope` (kinds and classes), the append-only record and its chain/custody, `api/grounding` (veto, entailer), `services/entail` | Provenance classes and the deterministic trust path are the whole reason the second product is worth building on this core. |
| L3 | `services/agent` (report assembly, cited-or-UNKNOWN, explainer composition, salience), `services/sandbox` (Seatbelt jail), `services/guard` | REPORT and COMPUTE are the same verbs over a different store. |
| Spine | `core/capability` (never-fired / exercised), MBOM, lineage census script (as a *census*, not a *bar*), gates method | The system reports its own truth identically. |
| L5 | The "Instrument" shell pattern: rail + status strip, grounding-class badge, three-colour language, SSE stage stream | Re-presented over different surfaces (§6). |

**The rule that governs the seam** is superConductor's own: *if a core package needs a domain fact, the fact
is generic and was misclassified.* brain's domain facts (CoT, callsigns, positions, detections, speakers)
live in brain's packages and map onto generic core shapes (event, document, claim, citation). The core
never learns a CoT tag. This was proven and then broken once in superConductor v1 (stringly-typed JSON tags);
the gate that catches it is inherited.

## 2. Model portfolio — tiers, the magazine, and what each tier may touch

### 2.1 Tiers *(superConductor §2.1 restored in full)*
- **T1 — open-verified.** Open weights, open lineage, permissive licence, locally evaluated.
- **T2 — domestic/allied.** Trusted vendor, reviewed.
- **T3 — foreign-reviewed.** Strongest available for a task; **structurally constrained** (§2.3).

The full-lineage bar (superConductor `00` §3, 2026-09-19/20) is **not** adopted. Lineage is still *recorded*
— origin, licence, and distillation teachers where known — because a report reader is entitled to see it; it
is not a bar to rostering. `scripts/lineage.sh` runs as a census that populates the MBOM, with `--check`
reporting rather than failing.

**Default selection (2026-12-08):** each capability slot defaults to the best-performing local model whatever its lineage. Starting defaults, confirmed by a bake-off on the demo scenario before the demo freezes: `reason` Qwen3-32B (MBOM row signed 2026-11-29, grade C); `vision` Qwen-VL family 7–8B; `asr` Whisper large-v3-turbo (whisper.cpp); `detect` RF-DETR (Apache-2.0 — Ultralytics YOLO is AGPL-3.0 and is not admitted); tracker ByteTrack. Alternatives kept resident-capable: gemma4:26b, gpt-oss:20b. Whatever is selected is trusted (§2.4).

### 2.2 The magazine
The signed loadout carries **many** entries, more than fit in memory. An **op profile** names which subset is
resident for this op and which capability each serves. The analyst picks a profile (and may swap a slot) from
the System surface — the "no field override" ruling of superConductor is reversed here (`00` §4). What is
*not* reversed: every entry is digest-pinned and verified on load; a swap is a recorded event; the MBOM lists
every entry whether resident or not.

Measured constraint from superConductor's own numbers (2026-08-25 and the `surface/code` model record): a
20B reasoning model at Q4 is ~13 GB, a 26–31B is ~17–18 GB, a VLM 4–8 GB, Whisper large ~3 GB, a YOLO-class
detector <100 MB. **On 64 GB, two large LLMs plus a VLM plus ASR do not all sit resident at once.** Profiles
exist because of that, and swap time (tens of seconds for a large model) means a profile is chosen at op
start, not per question.

### 2.3 Capabilities — the vocabulary gains two
`reason` · `code` · `embed` · `rerank` · `guard` · `asr` · **`vision`** · **`detect`**

superConductor removed `vision` and `track` as pack concerns. brain restores `vision` (VLM over frames)
and adds `detect` (TAK-ML / ONNX detectors, structured output). `track` is *not* added: tracking across
frames is a product of `detect` events in the live store, computed, not a model capability.

### 2.4 Trust — the selected model is trusted (ruled 2026-12-08)
The October draft split roles by tier and required a T1 verifier to admit any T3 draft. Ruled out on
2026-12-08 (`00` Open 1): "If Qwen is selected it's trusted, doubling up models will make the app too slow."

| Role | Who fills it | Constraint |
|---|---|---|
| Draft, describe, transcribe, detect | The model the analyst selected for that capability | Trusted. Its name, digest and grade are on every line it produced. |
| Evidence check | **No model** | Deterministic: cited IDs resolve, time windows hold, grids/callsigns/numbers appear in the evidence (`design/observation-and-evidence.md` §4.3). |
| Question-premise check | **No model, first; the NLI entailer second, confirmatory only** | Deterministic: a WH-question's own presupposed clause ("why did X fire on Y" presupposes "X fired on Y") must be lexically supported somewhere in what was retrieved for the question, or the question is refused before the analyst drafts anything. The NLI entailer may additionally confirm the store's text actually ENTAILS the premise, not merely shares its words — but its absence or a transport error never itself refuses a question the deterministic check already cleared (`internal/analyst/premise.go`). |
| Claim-support veto | **The deterministic lexical-support guard AND the NLI entailer, both** | A drafted claim must pass round 6's own lexical-support guard (every content word grounded, or a configured synonym) AND be ENTAILED by its cited evidence at or above the pinned threshold (0.5) — this is the inherited meaning-aware veto (below), now wired to brain's own claim-checking path, FAILING CLOSED on any entailer error (`internal/analyst/check.go`'s `checkEntailment`). |
| Class assignment | No model | Deterministic, as in superConductor. |

**Ruled 2026-12-12** (round-6 REVIEW.md's own FAIL; `ops/phase-6/BRIEF-R7.md`; operator word 13:35,
"Go ahead"): the inherited NLI entailer (`services/entail`, `api/grounding`'s `Entailer` seam) is now ON
the default `/v1/ask`/`/v1/report` path, replacing round-6's lexical-only claim-support guard as a second,
AND-ed veto (not a strict replacement — see `internal/analyst/check.go`'s own doc comment for the measured
reason: the small cross-encoder NLI model alone is fooled by a fabricated-location-name substitution that
keeps every other word and number identical, a documented class of cross-encoder weakness — the
deterministic lexical guard still catches that shape, while the NLI model catches the shape the lexical
guard could not: a claim that is fully grounded but answers a different, unrelated question). The specialist
is `cmd/brain-entail` (ported in spirit from superConductor's `cmd/scd-entail`, read-only reference) — the
only binary that links the native onnxruntime library (via `onnxruntime-purego`, no cgo), run
out-of-process exactly as `services/entail.Client` already expects. Model, licence, digest and threshold are
recorded in `docs/DATA-SOURCES.md` and pinned through `~/.brain/loadout.json`'s `entail` block
(`services/inference.LoadEntailArtifacts`) — a digest mismatch or an absent pin disables `/v1/ask` and
`/v1/report` entirely (fails closed) rather than silently falling back to a weaker check.

### 2.5 Proactivity *(superConductor §2.4 unchanged, and load-bearing)*
Tier 1 deterministic interrupt (analyst-set rules only) · Tier 2 the quiet ranked list (LOOK) · Tier 3
model-initiated interrupt, **not built**. In a live op this is the rule most tempting to break and the one
that costs the most when broken.

## 3. The stores — three, not two

superConductor has the sealed static corpus and the append-only record, plus the appliance self-knowledge
store. brain has:

| Store | Shape | Ingest | Grounding mechanism |
|---|---|---|---|
| **Live op store** *(new)* | Time-ordered, append-only events: CoT (position, remarks, marker type), detections (model, label, confidence, box, frame ref), transcript lines (speaker, time, text, model), document arrivals. | **While running**, continuously. Never REPLACEd during an op. Sealed under the same DEK. | **By query.** A claim about events is grounded by a deterministic query whose result is the citation ("3 contacts within 2 km of OBJ BLUE 0400–0430" cites the event ids). Free-text fields (remarks, transcripts) are also indexed for the text path. |
| **Op documents** | superConductor-shaped corpus: orders, mission-package PDFs, reference material. | Provisioned at op start; mission packages arriving mid-op are *appended* as documents, which superConductor's ingest cannot do today (`24INGEST-P7`). | Text retrieval + NLI entailment, inherited. |
| **Record** | Every envelope the product produced. | Append-only, inherited. | Inherited (thread memory: questions and cited ids re-ground, never answer prose). |

The live store is the genuinely new L2 unit. Its gate properties, to be authored by the reviewer: ingest
while serving; ordering by source time with receipt time kept; every event names its source and producing
model; no event ever mutated; a query citation is reproducible (same query, same ids) against a sealed
checkpoint; zeroize reaches it.

## 4. Inputs — the receive-only wire

| Feed | Transport | Receive-only? | Notes |
|---|---|---|---|
| CoT | TAK Server streaming (TLS, client cert) or mesh multicast SA (UDP) | Streaming: subscribes, never sends CoT. Multicast: silent. | Position, markers, chat, remarks. The richest text source is remarks and GeoChat. |
| Mission / data packages | TAK Server Enterprise Sync (HTTPS pull) | Pull. | Documents into the op-documents store; TAK-ML wrappers into the magazine (see §5). |
| Video | RTSP from the TAK video manager or directly from the source | Subscribe (RTSP is pull). | Frames sampled, never stored whole by default; detections and sampled frames are what persist. |
| Voice | Mumble: a receive-only bot client on the Murmur server | Connects and authenticates; never transmits audio. | Opus decode → ASR. **Per-user streams mean speaker attribution is a protocol fact, not a model guess.** Radio bridges (e.g. a Mumble channel fed by a radio gateway) arrive as one speaker and need diarization later. |

**The Kafka door (2026-12-08).** The same four lanes arrive from hq-streams as JSON on Kafka topics (CoT, voice segments with media references, video stream references, decoded MISB ST 0601 KLV, sensor readings), each schema-checked against the registry; a failed record is rejected, counted and shown, never repaired. Media never travels in Kafka: brain pulls frames and audio from the media server (MediaMTX, RTSP/SRT/WebRTC) the record points at. Both doors produce the same observation record (source, source time, receipt time, optional position, payload, evidence id), so the live store and every verb are door-agnostic. The topic contract is owned jointly with hq-streams (`docs/design/hq-streams-contract.md`).

**"Receive-only" is enforced at the OS layer** (the Seatbelt approach superConductor uses for the sandbox,
applied to the whole process's egress: only the subscription endpoints, only the subscription protocols, no
outbound CoT). The gate is a mutant that attempts a CoT publish and must be refused by the profile, not by
code.

## 5. TAK-ML's place

From `reviews/2026-10-14-tak-ml-review.md`:

- **Wrapper format, not code.** brain reads `takml_config.yaml` + model file + labels + processing
  config and runs the model itself (`detect` capability, ONNX Runtime / CoreML). The operators' own models
  run at the rear unchanged and the labels match what their ATAK shows.
- **TAK-ML Server, optionally, as a separate process.** Where a unit already runs TAK-ML Server, brain
  can pull wrappers from its repository and call its KServe `/v2/models/{m}/versions/{v}/infer` on
  loopback. GPL-3.0 stays at the process boundary; brain carries none of its Java or generated client.
- **Not adopted:** TAK-ML's feedback and metrics tables. They are TAK-ML Server's concern; brain may
  *read* them as documents for a model-performance report, never write them.
- **The provenance gap is brain's to fill.** TAK-ML wrappers carry no origin, licence, signature or eval
  status. At import, a wrapper gets an MBOM row with those fields as recorded or empty — never guessed.

## 6. Presentation

Same shell pattern as superConductor's "Instrument" (rail, status strip, grounding badge, three colours),
different surfaces:

| Surface | Replaces | Content |
|---|---|---|
| **Op** (default) | Ask | The LOOK list on the left, ANSWER/REPORT through one door on the right. The status strip shows feeds (each: connected / stale / silent, last event time), resident profile, record custody. |
| **Feeds** | Library | What is arriving: per-feed event rates, last items, the op-documents list, the video sources with last sampled frame. |
| **Magazine** | System's roster | Loadout entries, resident set, tier and origin per entry, swap behind confirm. |
| **System** | System | Health, storage, engines (GPU/ANE/CPU load — see §7), transparency log, recovery. |
| **Provision** | Provision | Join the network (certs, server, Mumble), load the op documents, pick the profile, **start the op**. The go-dark button becomes **leave the network**. |

**A map (amended 2026-12-08).** brain now has a map surface: fused tracks, geo-registered detections (KLV footprint projection) and pins for things said on the net, each coloured by the evidence that supports it. The reason the October text gave for no map still holds for the operators' devices; it does not hold at the HQ end, where brain is also the hq-streams demonstrator. Original text, kept for the record: **No map.** The operators have the map. brain answers in text, cites event ids and times, and can name a
position; drawing it is the ATAK's job. (This is superConductor's "there is no map" kept on purpose; it is
the one surface decision most likely to be revisited, so it is recorded here rather than assumed.)

## 7. The hardware budget — the spike that goes first

superConductor's architecture budgets three engines (GPU / ANE / CPU) for *one load at a time*. brain
runs three continuous loads:

| Load | Engine | Expected |
|---|---|---|
| `detect` on N video streams | ANE (CoreML) | YOLO-class at ~10–30 fps per stream on the ANE; VLM scene description on sampled frames at seconds per frame on the GPU. |
| `asr` on M voice streams | CPU/GPU (whisper.cpp / mlx) | Real-time factor well under 1 for a medium model; large competes with the LLM for the GPU. |
| `reason` / `vision` | GPU | superConductor's champion measures 20 s mean, 62 s p95 per answer. In-flight reports tolerate this; anything an analyst waits on does not. |

**L1.2-equivalent spike, before any deliverable is frozen:** one M5 Pro, one recorded exercise net (two CoT
streams, one RTSP stream, one Mumble channel), measure sustained engine load, thermal state, and answer
latency with a detector, ASR and the reasoning model all live. The deliverables document is written from
the numbers, not before them.

## 8. Threat model — what changes

- **Untrusted surface = everything on the wire.** CoT remarks, GeoChat, mission-package documents, audio.
  superConductor's injection defence (screen at ingest, tag, never let retrieved text instruct) applies to
  every feed. A hostile voice on the net is an input, not an operator.
- **The analyst's query stays trusted** (one principal at the glass), *but* the revisit trigger superConductor
  recorded — "an operator relaying attacker text" — is now the normal case for anything pasted from a feed.
  Query screening is therefore **in scope**, graduated: the query is trusted, quoted feed text inside it is
  not.
- **Capture.** Same passive response: sealed, not readable; zeroize behind the confirm boundary. Leaving the
  network is not a destruct and does not need one.
- **The network itself** is the facility's: brain holds a client cert like any ATAK device and is subject
  to the same TAK Server policy. It does not try to be stealthier than an ATAK device.

## 9. Change log

| Date | Change | Reason |
|---|---|---|
| 2026-12-12 | §2.4 amended: a deterministic question-premise check runs before drafting; the inherited NLI entailer is now on the default `/v1/ask`/`/v1/report` path, AND-ed with (not replacing) the round-6 lexical-support guard. | `00` §7, 2026-12-12; `ops/phase-6/BRIEF-R7.md`; operator ruling 13:35 "Go ahead". |
| 2026-12-08 | §2.4 rewritten: selected model trusted, no verifier tier (`00` Open 1); no Kafka write-back (`00` Open 5). | Operator word, 21:07. |
| 2026-12-08 | v0.2: Kafka door and media servers (§4), core imported at 56406a14a (§1), best-local magazine default (§2), map surface (§6). | `00` §7, 2026-12-08. |
| 2026-10-14 | Created as a delta on superConductor's architecture. | `00` §7, 2026-10-14. Two products on one core: this file names the shared core exactly so the split is an extraction, not a rewrite. |
