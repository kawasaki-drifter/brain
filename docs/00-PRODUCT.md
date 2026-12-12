# brain — Product Definition

**Status: IMMUTABLE once ratified.** Same standing as `superConductor/docs/00-PRODUCT.md`: this document
outranks every directive, prompt and conversation. A change lands here, deliberately, with its reason in §7.

*v0.2 · 2026-12-08 · amended from the operator's words of 2026-12-08 (§7). v0.1 · 2026-10-14 · drafted from the operator's words of 2026-10-14 (recorded in §7) and the TAK-ML review
of 2026-10-12/14 (`reviews/2026-10-14-tak-ml-review.md`). Not yet ratified by the operator.*

---

## 1. What it is

> **brain is a rear-node tactical AI client for a TAK network: a single Mac that joins an ATAK network as a
> receive-only client, takes the operators' feeds — CoT, mission packages, video, voice — runs TAK-ML models
> over them, and uses language models to write cited reports and surface what is worth a look while the op is
> in flight. It tells the truth about which model produced each line and what evidence it rests on.**

**Two doors, one picture (2026-12-08).** brain takes the op either as a receive-only TAK client or as a consumer of the same telemetry published as JSON on Kafka topics by hq-streams (the operator's HQ streaming platform), and in both cases patches into media servers (MediaMTX) to view and analyse the video. Both doors feed one internal observation record, so every verb below is built once. brain is also hq-streams' acceptance test: the AI-running consumer that proves its sink topics.

One machine, on the op's network, listening. It does not publish. It does not alert. It is read by one
analyst at the rear while the operators forward never know it is there.

**The relationship to superConductor, in one sentence:** superConductor is the cold evidentiary plane (an
air-gapped, lineage-strict appliance that answers from a sealed static corpus); brain is the hot tactical
plane (a networked, operationally-tiered client that answers from a live op). They share the core
(`01-ARCHITECTURE.md` §1) and are two products, not one product with a mode — the July 2026 review's
conclusion, now concrete (§7, 2026-10-14).

## 2. What it does — the verbs

| | |
|---|---|
| **WATCH** | Join the network receive-only and keep the live op store current: CoT events, mission-package documents, video detections, voice transcripts, each stamped with its source, time and the model that produced it. *(New verb; no equivalent in superConductor.)* |
| **ANSWER** | Ask about the op in natural language — "what has callsign 2-1 reported since 0400", "what is near OBJ BLUE" — and get an answer grounded in the live store and the op's documents, cited to the event, transcript line or passage, or marked ungrounded. |
| **REPORT** | Draft in-flight products — SITREPs, net logs, timelines, a summary for the next shift — with every factual span cited or `UNKNOWN`. A half-filled SITREP is honest; an invented contact is the worst failure this product can have. |
| **LOOK** | The quiet ranked list: what has changed, what clustered, what a detector saw, each entry carrying *why* it surfaced. Pulled, never pushed. *(superConductor's Tier-2 "worth a look", promoted to a verb because here it is the point.)* |
| **COMPUTE** | Ask for an analysis nobody built a tool for over the op's data; the system writes and runs code in the sandbox and returns the answer, classed `computed`. |

## 3. What makes it trustworthy — the invariants it KEEPS

These are inherited from superConductor and are not loosened. Operational use loosens *which models may
run* (§4); it does not loosen *what their output may become*.

- **Provenance classes never launder.** `measured` (from an event, transcript or document in the store),
  `inferred` (model reasoning), `computed` (sandbox code), `ungrounded`. An observation that came from a
  detector is `measured` to that detection event, which itself names the model and its confidence; the
  class carries the chain, it does not hide it.
- **Refusal is a system property, never a generator utterance.** The trust path — retrieval, candidate
  scoring, entailment, citation attach, class assignment — stays deterministic. Prose may vary between
  runs; class and citation may not.
- **The tier is bound to the weights, not the name.** Every model in the magazine is hash-pinned; the
  loadout fails closed on mismatch; every model is in the MBOM with its origin and licence recorded as
  stated, whatever the policy admits.
- **Every line names its producer.** A report line can be traced to the model that drafted it, the model
  that verified it, and the evidence it rests on. This is what makes a loosened admission policy safe to
  read: the reader can see which selected model drafted a line and which evidence checks it passed.
- **A selected model is trusted (ruled 2026-12-08).** Whatever the analyst selects in the magazine,
  Qwen included, is trusted for every role it fills. There is no second model verifying the first;
  what stands between a draft and the glass is the deterministic evidence check (every cited ID
  resolves, every grid, callsign and number appears in its evidence), which runs no model.
- **Injection defence is always on.** The feeds are untrusted input: a hostile CoT remark, a poisoned
  mission package, an adversary on the voice net. superConductor's wording already names "network-origin
  observation content" as the untrusted surface; here it is the primary one.
- **Nothing leaves over a wire.** Receive-only is a constitutional property, not a configuration. brain
  never publishes CoT, never answers a KServe call from the network, never pushes a report. Export is to
  local media behind the confirm boundary, as superConductor's L3.6 defines it.
- **No model-initiated interrupt.** Determinism decides *whether* to surface (a rule the analyst or loadout
  set); the model decides *what to say*. LOOK is a list the analyst opens. Tier 3 is not built.
- **Crypto-shred zeroize, passive capture response, no terminal, ever.** Unchanged.

## 4. What is DIFFERENT from superConductor — the rulings that make it a second product

Each of these is a §4 refusal or §3 invariant in `superConductor/docs/00` that brain reverses. They are
listed here so the reversal is deliberate and read as such.

| superConductor says | brain says | Why (operator word, 2026-10-14) |
|---|---|---|
| No network, loopback only | **Receive-only network client.** Joins the TAK network; subscribes (TAK Server streaming CoT, RTSP video, Mumble) but never publishes. | "a passive client receiving feeds from the operators" |
| Full-lineage rule: no PRC-origin model anywhere | **Lineage is a tier, not a bar.** T1 open-verified · T2 domestic/allied · T3 foreign-reviewed. A Qwen model is admissible as T3. Origin is recorded for every model; policy per op profile decides what each tier may touch. | "loosen the lineage constraints … using a Qwen model should be an option" |
| Roster is provisioning-time, no field override | **The magazine.** Many models in the signed loadout; the analyst selects the resident set per op profile. Still hash-pinned, still MBOM-recorded. | "I want to have a magazine of models" |
| Allied-only lineage default (2026-09-19) | **Best-performing local model is the default.** The magazine defaults each slot to the strongest local model whatever its lineage; origin and grade are always shown; grade D stays unselectable. | "default to the best possible local models rather than allied" (2026-12-08) |
| Loopback-only inputs | **A second input door: Kafka.** brain consumes hq-streams' normalised CoT, voice, video-reference, KLV and sensor topics as JSON, schema-checked against the registry. | "receive that same streaming telemetry from a kafka topic in JSON and patch into media servers" (2026-12-08) |
| Perception out of scope | **Video in scope.** TAK-ML detection wrappers run at the rear over subscribed streams; VLM scene description on sampled frames. | "It will need the ability to scan video" |
| `asr` is an input modality only | **Voice is an evidence source.** A receive-only Mumble client; transcripts with speaker and time enter the live store. Mumble is the test example; radio bridges later. | "additional voice using Mumble as the test example" |
| Static corpus, whole-store REPLACE at provisioning | **A live store.** Ingest while running; time-ordered, append-only, never REPLACEd during an op. The op's documents (orders, mission packages) are a second, superConductor-shaped store. | Follows from WATCH |
| Single trusted operator; the query is trusted | **One trusted analyst, many untrusted feeders.** The analyst's query is trusted; everything arriving on the wire is not. | Follows from the network |

**Trust "loosened for operational use" means exactly the first three rows.** It does not mean a fabricated
contact may be cited, a detection may be reported without its model and confidence, or an unverified T3
draft may be classed `measured`. Those are §3.

## 5. What it is NOT

| Not | Because |
|---|---|
| **An ATAK plugin, or anything on the operator's device** | The operators' devices are theirs. brain reads what they send; it never changes what they see. |
| **A publisher** | It never emits CoT, never answers inference calls from the network, never pushes. The analyst exports to local media. |
| **An alerting system** | A false alarm in a live op costs trust that does not refill. LOOK is pulled. |
| **A replacement for superConductor** | superConductor's constitution is right for a SCIF analyst over a classified corpus. brain's is right for a rear node on an op network. Each would be wrong in the other's seat. |
| **A fleet or a federation** | One box, one op, one analyst. |
| **A TAK-ML fork** | TAK-ML runs as a separate process behind its KServe API (GPL-3.0 stays at the process boundary). brain speaks TAK-ML's wrapper format and APIs; it carries none of its code. |

## 6. Who it is for

**One analyst at the rear, during the op.** Not the operators forward, not the commander's staff after the
fact. The question the product answers is "what is happening, what has changed, and what should I read next"
— asked by someone who cannot watch every feed and must not be interrupted by a machine that guesses.

The anchor user is not yet named (as with superConductor). The product is built first; the first dogfood
is a recorded exercise net with the operator as analyst.

## 7. Change log

| Date | Change | Reason |
|---|---|---|
| 2026-10-14 | **Created.** Second product on the superConductor core, in its own repository. | Operator word, 2026-10-14 morning: "the ATAK app should be a separate product from superConductor. I want to build an app that sits on an ATAK network as a passive client receiving feeds from the operators, running TAK-ML and using AI to generate reports and gain insights while the op is in-flight." The review of the same morning found the shape about two-thirds shared with superConductor and different in exactly the constitutional places (§4); a mode bit would make both products lie. |
| 2026-10-14 | **Lineage tiered not barred; magazine of models; trust loosened for operational use; video in scope; voice via Mumble.** | Operator word, 2026-10-14 08:46: "I also want to loosen the lineage constraints and have the ability to choose models — using a Qwen model should be an option and I want to have a magazine of models. Trust can also be loosened because this is about operational usage. It will need the ability to scan video and … additional voice using Mumble as the test example." Recorded in §4 as reversals of named superConductor rows. The §3 line that *output* classes are not loosened is the drafter's recommendation, not yet ruled — see Open. |
| 2026-10-14 | **Repository `takBrain` created; documents started.** | Operator word, 08:46. |
| 2026-12-08 | **Renamed takBrain → brain; superConductor paused; brain is the AI test consumer for hq-streams.** | Operator word, 2026-12-08 18:20: "pause work on superConductor and start work on takBrain. Rename takBrain to brain." Purpose: "I need a test consumer that can run AI" for the stream platform; demo = an ATAK session plus drone footage through hq-streams to the MacBook, with AI/ML analysis and reports. |
| 2026-12-08 | **Kafka door and media-server video added (§1, §4).** | Operator word, 18:20 (quoted in §4). |
| 2026-12-08 | **Built on the superConductor core, including seal and Secure Enclave custody; magazine defaults to the best local models, not allied.** | Operator word, 19:40: "If seal and secure enclave are built I want them included along with the model magazine but default to the best possible local models rather than allied." Both are built (`CORE-IMPORT.md`). |
| 2026-12-08 | **Open 1 ruled: a selected model is trusted; no verifier tier.** | Operator word, 21:07: "If Qwen is selected it's trusted, doubling up models will make the app too slow." §3 gains the line; `01` §2.4 rewritten. |
| 2026-12-08 | **Open 5 struck: no Kafka write-back.** | Operator word, 21:07: "brain is not designed to publish over the wire." |
| 2026-12-08 | **Open 3 confirmed: receive-only, not silent.** Standing calls recorded: build phases 2+ run unattended on the M5 with the builder/reviewer split; classification markings off for synthetic demo data; speaker↔callsign binding set at op start in Provision and recorded as evidence; demo TAK server is OpenTAKServer on the M2 as a separate process; no demo date yet, build proceeds in phase order. | Operator word, 21:21: "agreed" (Open 3 and the calls); "No demo date yet - build of stream is ongoing". GitHub repository renamed to kawasaki-drifter/brain. |
| 2026-12-11 | **Analyst model: the non-thinking Qwen3-30B-A3B Instruct (2507) replaces Qwen3-32B as the magazine default.** Qwen3-32B could not meet the Ask/SITREP time targets; the thinking variant of 30B-A3B returned empty answers. | Phase 6 rounds 1–2 measurements; operator word, 2026-12-11 17:23: "run round 3 with the no-thinking Instruct version of the same model". |
| 2026-12-10 | **Data rule: synthetic, or openly licensed real data that is credited and kept outside the repo.** AU-AIR (CC-BY) becomes the demo footage; public KLV samples with no licence are local test use only. | Operator word, 2026-12-10 19:58: "I don't have any drone footage, find some online"; 20:38 "make it so" on the AU-AIR proposal. |
| 2026-12-10 | **Silent TAK client: stay fully silent.** The TAK stream client is off by default; the mesh multicast listener and the Kafka door (hq-streams) are brain's CoT sources. No announcement or presence event is ever sent. | Phase 3 finding (FreeTAKServer): a never-sending client received 0/122 events and was cycled every ~60 s; one self-identifying event at connect gave 113–121/122. Recommended option 2 put to the operator; operator word, 2026-12-10 14:42: "make it so." §3 "Nothing leaves over a wire" unchanged. |
| 2026-12-08 | **Phase 1 started on the M5 Pro; core imported at superConductor 56406a14a.** | Operator word, 20:33: "Start phase 1 on this machine." Open 4 resolved below. |
| 2026-12-12 | **A deterministic question-premise check runs before the analyst drafts anything; the imported NLI entailment specialist (services/entail, api/grounding's Entailer seam) replaces the round-6 lexical-support guard as the claim-support veto, run alongside it.** The round-6 content guards (question relevance/lexical support/absence/contentless) were measured, live, to admit a claim that abandons a false-premise question's own topic and restates an unrelated grounded fact instead (REVIEW.md round 6 Finding 1, Q4, 11/11) — closed at the question stage (Fix 1) and, independently, by requiring a drafted claim to be ENTAILED by its cited evidence, not merely lexically overlapping with it (Fix 2). The NLI model only scores a (premise, hypothesis) pair; `internal/analyst` owns the veto decision and the pinned threshold, exactly the posture `services/entail`'s own doc comment states. | Operator ruling, 2026-12-12 13:35 (round-6 REVIEW.md's own FAIL, `ops/phase-6/BRIEF-R7.md`): "Go ahead" on both fixes. `01-ARCHITECTURE.md` §2.4 amended. |

## Open — needs the operator's word before §3/§4 freeze

1. ~~**The output boundary.**~~ *Ruled 2026-12-08: "If Qwen is selected it's trusted, doubling up models will make the app too slow." No T1 verifier tier; the selected model is trusted; the deterministic evidence check (no model) stays (§3).* Original text: §3 keeps the provenance classes strict and admits a T3 draft as `measured` only
   after the deterministic verifier passes. This is the drafter's recommendation ("loosen admission, not
   output"). Ratify or amend.
2. ~~**The feed shape.**~~ *Resolved 2026-12-08 by the design: both. Raw video arrives (TAK video links, MediaMTX, or hq-streams references) and brain runs detection; detections already published as CoT are ingested as observations of their own source.* Original text: Do detections arrive as CoT markers from TAK-ML running on the operators' devices, or
   does raw video arrive and brain runs detection? The §2 verbs assume **both**; the hardware budget
   (`01-ARCHITECTURE.md` §4) depends on the answer.
3. ~~**Passive vs subscribe.**~~ *Confirmed 2026-12-08: receive-only means brain never publishes; it is not invisible — it authenticates to the TAK server, media server and Mumble to receive.* Original text: A TAK Server streaming connection, RTSP and Mumble are all subscriptions: the
   box authenticates and requests. "Receive-only" (never publish) is the property this document commits to;
   "silent on the wire" is not achievable with those sources and is not claimed. Confirm that reading.
4. ~~**Name of the shared core module**~~ *Resolved 2026-12-08: vendored now as a pinned copy (`CORE-IMPORT.md`) because superConductor is paused and must not be touched; extracted into one shared module both products import when superConductor resumes.* Original text: and whether it is extracted from superConductor's tree or vendored.
5. ~~**Writing back to Kafka.**~~ *Ruled 2026-12-08: "brain is not designed to publish over the wire." Struck. brain publishes nothing to Kafka or TAK in any setting; §3 "Nothing leaves over a wire" stands unamended. Insights stay on the glass and in local export.* Original text: The 2026-12-08 design has brain publish its cited claims as a `brain.insights.v1` topic so hq-streams can show a downstream sink consuming AI output. That touches §3 "Nothing leaves over a wire". Built behind a setting that is **off by default**; it never reaches the TAK network in any setting. Ratify (amend §3 to "never publishes to the op's TAK network; may publish to the HQ platform it consumes from") or strike.
