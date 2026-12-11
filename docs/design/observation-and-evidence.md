# Observation record and evidence IDs

*2026-12-08 · phase 1 spec · status: draft for the operator's approval (phase 1 gate). Governs the live op store
(`01-ARCHITECTURE.md` §3) and every citation brain emits.*

## 1. The rule

Every input, from either door, becomes exactly one **observation** before anything else sees it. Every claim
brain makes cites one or more **evidence IDs**, and every evidence ID resolves to observations in the store.
Nothing else is citable.

## 2. Observation

```json
{
  "obs_id": "01JF3K8ZQ6X2M4V9R7T5N0B1C2",
  "lane": "cot",
  "door": "kafka",
  "source": {
    "kind": "kafka",
    "name": "ops.cot.v1",
    "partition": 3,
    "offset": 118204,
    "schema_id": 42
  },
  "t_source": "2026-12-08T14:02:11.250Z",
  "t_receipt": "2026-12-08T14:02:11.913Z",
  "position": { "lat": 51.4321, "lon": -0.9876, "hae": 54.0, "ce": 9.0, "le": 15.0 },
  "producer": { "kind": "wire" },
  "evidence_id": "ev:cot:ANDROID-6a1f9c@2026-12-08T14:02:11.250Z",
  "payload": { "...": "lane-specific, §3" }
}
```

| Field | Rule |
|---|---|
| `obs_id` | ULID, minted at receipt. Unique per observation, never reused. |
| `lane` | Closed set: `cot`, `voice`, `video`, `klv`, `sensor`, `detection`, `transcript`. |
| `door` | `tak` or `kafka`. Recorded, never used in the evidence ID (§4.2). |
| `source` | Where it physically came from. TAK: server host and port, or mesh group. Mumble: server and channel. MediaMTX: path. Kafka: topic, partition, offset, schema ID. |
| `t_source` | The source's own time stamp (CoT `time`, KLV precision time stamp, Mumble packet time mapped to wall clock). `null` when the source has none. Never invented. |
| `t_receipt` | brain's clock at receipt. Always present. |
| `position` | WGS-84 with circular and linear error where the source gives them. Absent, not zero, when unknown. |
| `producer` | `wire` for anything received; `model` with `capability`, `model_name`, `weights_digest` and `confidence` for anything brain derived; `rule` with `rule_id` for rule firings. |
| `evidence_id` | §4. Derived deterministically from the content, so the same fact gets the same ID. |
| `payload` | §3. Validated against the lane's schema; a record that fails is rejected and counted, never repaired. |

Observations are append-only. A correction is a new observation that names the one it supersedes
(`supersedes: obs_id`); the old one stays.

## 3. Payload by lane

| Lane | Payload carries | Produced by |
|---|---|---|
| `cot` | `uid`, `type`, `how`, `stale`, `callsign`, `group`, `remarks`, `links[]`, `video{url,uid}` when the event advertises a stream, raw `detail` kept as text | wire |
| `voice` | `net`, `speaker{mumble_user, session}`, `start`, `end`, `media{url, codec}` | wire |
| `transcript` | `voice_obs` (the `voice` observation it came from), `text`, `words[]{w, t0, t1, p}`, `language`, extracted `entities[]{kind: grid|callsign|count|equipment, text, char_span}` | model (`asr`) |
| `video` | `stream_id`, `url`, `codec`, `platform_id`, `has_klv`, `start` | wire |
| `klv` | `stream_id`, `pts`, MISB ST 0601 decoded fields: platform lat/lon/alt/heading/pitch/roll, sensor angles, frame centre, four corners | wire |
| `detection` | `stream_id`, `frame`, `pts`, `label`, `box[x,y,w,h]`, `track_id`, `geo{lat,lon,err_m}` when KLV allowed projection | model (`detect`) |
| `sensor` | `sensor_id`, `reading`, `units`, `quality` | wire |
| `insight` | `kind`, `class`, `text`, `cited_evidence_ids[]`, `t_window_start/end`, `join{distance_m,time_gap_s}` when cross-lane, `rule_id` when a rule, `model_name`/`weights_digest`/`keyframe_evidence_id` when a VLM description (phase 5, §4.1.2) | `rule` or `model` (`internal/fuse`) |

A speaker-to-callsign binding (Mumble user → ATAK callsign → CoT UID) is itself an observation in lane `cot`
with `producer.kind = rule` and the operator's mapping as its source, so a transcript's speaker is cited, not
assumed.

## 4. Evidence IDs

### 4.1 Format

`ev:<kind>:<key>` — plain ASCII, URL-safe, stable across runs.

| Kind | Key | Example | Resolves to |
|---|---|---|---|
| `cot` | `<uid>@<t_source>` | `ev:cot:ANDROID-6a1f9c@2026-12-08T14:02:11.250Z` | the CoT observation |
| `span` | `<voice obs evidence key>#<t0_ms>-<t1_ms>` | `ev:span:murmur/patrol/bravo2@2026-12-08T14:02:09Z#1840-4120` | the words in that window of the transcript |
| `frames` | `<stream_id>#<f_first>-<f_last>` | `ev:frames:uav1#2210-2390` | detections and KLV in that range, plus one keyframe |
| `track` | `<stream_id>/<track_id>#<f_first>-<f_last>` | `ev:track:uav1/17#2210-2390` | the detections of one tracked object |
| `sensor` | `<sensor_id>@<t_source>` | `ev:sensor:seismic-03@2026-12-08T14:01:58Z` | the reading |
| `rule` | `<rule_id>@<t_receipt>` | `ev:rule:area-entry/BRIDGE@2026-12-08T14:04:31Z` | the firing and its inputs |
| `fused` | `<join key>@<t_receipt>` | `ev:fused:bravo2-contact@2026-12-10T06:04:30.000Z` | a cross-lane join (internal/fuse): the fused claim and every observation it cites |
| `vlm` | `<keyframe evidence id>/<model name>@<t_receipt>` | `ev:vlm:ev:track:au-air-1/7#0-0/qwen2.5vl:7b@2026-12-10T06:04:31Z` | a VLM keyframe description |

### 4.1.2 Lane `insight` (phase 5)

Part B of the phase-5 brief adds a fifth lane, `insight`, to §2's table: a claim `internal/fuse`
derives from observations already in the store, never a door's own wire input (`producer.kind` is
always `rule` or `model`, `door` is always `fuse`). Its payload (`obs.InsightPayload`) carries
`kind` (`fused_contact`, `new_contact`, `area_entry`, `casevac`, `net_silent`, `feed_stale`,
`keyframe_description`), `class` (`measured`/`inferred`/`computed`/`ungrounded` — a fused claim is
always `computed`, a VLM description always `inferred`, never promoted), `text`, every evidence ID
it cites, its own declared time window, and — only when it crosses lanes — a `join` naming the
computed distance (metres) and time gap (seconds). §4.3 governs every insight exactly as it
governs any other claim; `internal/fuse.EvidenceCheck` is this phase's first real implementation
of that section (G-EV-1/G-EV-2, named in §5 since phase 2 but unimplemented until now).

### 4.1.1 Track evidence ID stability (phase-4 round 2)

The `track` kind's key embeds a frame range (`#<f_first>-<f_last>`) but, unlike `frames`, that
range is not a closed interval every citing detection's own frame must fall inside — `frames`'
whole point is "detections and KLV IN that range"; `track`'s is "the detections OF one tracked
object," identified by trackID, not by frame-window membership. A track's frame range only grows
while it is being tracked, and the same ID string has to serve two jobs that would otherwise
conflict: it is the storage key for the track's one keyframe blob, AND it is the one citation every
detection on that track shares. Both uses need the string to be stable, so brain mints it exactly
ONCE, at the track's first detection, with `f_first == f_last ==` that first frame, and never
recomputes it as the track continues.

This is also what fixes phase-4 round 1's finding 1 (a real evidence-ID collision — see
`ops/phase-4/BUILD-REPORT.md` "Round 2"): the collision happened because the OLD code minted a
`frames`-kind ID from `(stream_id, first_frame)` alone, with no trackID in the key, so two
DISTINCT tracks starting on the same frame of the same stream collided on one slot — the second
track's keyframe silently overwrote the first's. Folding the trackID into the key (what
`EvidenceIDForTrack` was always meant for) makes that collision structurally impossible: two
different trackIDs can never produce the same string, whatever frame either started on.

Occlusion and re-acquisition fall out of this rule for free, with no extra bookkeeping: a track
this phase's tracker survives through a short gap (`internal/door/video.Tracker`'s `MaxAge`) keeps
the SAME trackID for the whole gap, so the SAME evidence ID covers the detections before and
after it — one segment, which is G-VID-2's own guarantee. A track NOT recovered within `MaxAge` is
dropped, and the tracker assigns a brand-new trackID on reappearance (a new object, as far as the
tracker can tell) — which naturally mints a brand-new track evidence ID with a fresh first frame.
That is this scheme's "new segment ID on re-acquisition after occlusion," with no separate
re-acquisition code path to get wrong.

### 4.2 Door independence

The evidence ID never contains the door or the Kafka offset. The same CoT event received from the TAK server
and from `ops.cot.v1` resolves to one evidence ID with two observations behind it. That is how brain proves
both doors give the same picture (demo step 2) and how it de-duplicates when both are open.

### 4.3 What a claim must satisfy before it is shown

1. Every cited evidence ID resolves in the store.
2. The claim's time window contains every cited observation's `t_source` (or `t_receipt` when null).
3. Every grid, callsign, count and number in the claim appears in a cited observation's payload —
   including a short, 1–2 digit numeral stated as a bare digit rather than spelled out (phase-6
   round-2: a model drafting a short count, e.g. "7 dismounted personnel", is far more natural
   English than spelling it out, and had nothing standing between it and the screen before this
   addition). This extension applies only to a model-drafted claim (`ask_claim`/`report_claim`,
   `internal/analyst.CheckClaims`'s own layer on top of `internal/fuse.EvidenceCheck`) — never to
   `internal/fuse`'s own deterministically-computed insight kinds (`fused_contact`,
   `net_silent`, `feed_stale`, ...), which legitimately state a small number the package itself
   computed (a corroboration count, a duration) with no reason to appear verbatim in any cited
   observation; point 4 already polices a fused claim's own computed numbers by value comparison,
   not by lexical lookup.
4. A claim that joins two lanes names the join: distance in metres and time gap in seconds, computed, not
   generated.
5. (phase-6 round-2, `internal/analyst.CheckClaims` only) Every observation a claim cites must also fall
   within the QUESTION's own time scope — explicit times stated in the question (an inherited
   "since `<RFC3339 timestamp>`" clause), or, absent one, "now" = the call's own `now` anchor minus a
   configured look-back (`internal/analyst.DefaultLookback`). This is checked against what the claim
   actually CITES, never against the claim's own self-declared time window from point 2 — a claim is
   free to set that window to match whatever it cites, however stale, which is exactly how a real,
   resolvable, but out-of-scope citation (e.g. a week-old, unrelated observation) could otherwise be
   laundered as a current, grounded answer to "what is the status right now". A claim that fails this
   is shown as UNKNOWN, named as a stale citation.

A claim that fails any of these is shown as UNKNOWN with the failed check named. This runs on the inherited
`api/envelope` claim and class shapes; class `measured` requires checks 1–3, a fused claim is `computed`.
Point 5 is additional to measured's own requirement, not a substitute for it.

## 5. Gate properties for phase 2

- G-OBS-1 A record that fails its lane schema is rejected and counted; the store is unchanged.
- G-OBS-2 Replaying one recorded CoT session through both doors yields identical evidence-ID sets.
- G-OBS-3 No observation is ever mutated; a supersede leaves both.
- G-OBS-4 `t_source` is never filled from `t_receipt`.
- G-OBS-5 brain sends zero CoT bytes to the TAK server across a full replay (packet capture).
- G-OBS-6 (phase 4 round 2) `PutBlob` never silently overwrites an evidence ID's stored blob with
  different content; a conflicting second write is refused and counted, the original is
  unchanged.
- G-EV-1 A mutant claim citing a non-existent evidence ID is refused.
- G-EV-2 A mutant claim whose grid is not in its evidence is refused.
- G-EV-3 The seal key tag and access group in use are brain's, never superConductor's.
