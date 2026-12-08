# brain ↔ hq-streams topic contract

*2026-12-08 · phase 1 spec · status: draft for the operator's approval and for the hq-streams build context to
adopt. Topic names are placeholders until hq-streams (soon "stream") confirms its naming; brain reads names
from configuration, never from code.*

## 1. Conventions

- Values are JSON; schemas live in the hq-streams Apicurio registry and brain reads them from there.
- Topics are versioned by suffix (`.v1`). A breaking change is a new topic, never an edit.
- Every record keeps the source's own time stamp (`t_source`) and adds `t_ingest`, the hq-streams receipt time.
- **Media is referenced, not carried.** Video and audio stay on the media server (MediaMTX); records carry the
  URL and the time range.
- brain is a consumer group (`brain`) with `auto.offset.reset=earliest` for replays and `latest` for live.

## 2. Topics brain consumes

| Topic | Key | Value (minimum) | Wraps |
|---|---|---|---|
| `ops.cot.v1` | CoT `uid` | `uid`, `type`, `how`, `time`, `start`, `stale`, `lat`, `lon`, `hae`, `ce`, `le`, `callsign`, `group`, `remarks`, `detail_xml`, `t_ingest` | Cursor on Target |
| `ops.voice.segments.v1` | net ID | `net`, `speaker`, `start`, `end`, `media_url`, `codec`, `t_ingest` | Mumble / RoIP metadata |
| `ops.video.streams.v1` | stream ID | `stream_id`, `media_url`, `platform_id`, `codec`, `has_klv`, `start`, `t_ingest` | STANAG 4609 |
| `ops.video.klv.v1` | stream ID | `stream_id`, `pts`, `precision_time_stamp`, MISB ST 0601 fields (platform position and attitude, sensor angles, frame centre, four corners), `t_ingest` | MISB ST 0601 |
| `ops.sensor.v1` | sensor ID | `sensor_id`, `time`, `reading`, `units`, `lat`, `lon`, `quality`, `t_ingest` | SAPIENT where it applies |

Example `ops.cot.v1` value:

```json
{
  "uid": "ANDROID-6a1f9c",
  "type": "a-f-G-U-C",
  "how": "m-g",
  "time": "2026-12-08T14:02:11.250Z",
  "start": "2026-12-08T14:02:11.250Z",
  "stale": "2026-12-08T14:04:11.250Z",
  "lat": 51.4321, "lon": -0.9876, "hae": 54.0, "ce": 9.0, "le": 15.0,
  "callsign": "BRAVO 2",
  "group": "Cyan",
  "remarks": "",
  "detail_xml": "<detail>…</detail>",
  "t_ingest": "2026-12-08T14:02:11.604Z"
}
```

## 3. The topic brain may produce

| Topic | Key | Value | Default |
|---|---|---|---|
| `brain.insights.v1` | insight ID | `claim`, `class`, `evidence_ids[]`, `t_window`, `producer` (models and digests), `t_emit` | **Off.** Enabled only once `00-PRODUCT.md` Open 5 is ratified. Never mirrored to the TAK network. |

## 4. Failure behaviour (what makes brain the acceptance test)

| Event | brain does |
|---|---|
| Value fails its schema | Rejects it, counts it per topic, shows the count and the last failing record in System. |
| `t_source` missing | Accepts it, marks it, never fills it from `t_ingest`. |
| `media_url` unreachable | Records the gap as an observation; the video lane shows "no media" for that stream. |
| Consumer lag above 5 s | Shows lag per topic on the status strip. |

## 5. Asks of the hq-streams build

1. Publish the five topics above (any names; brain is configured).
2. Register their schemas in Apicurio.
3. Keep media in MediaMTX and put its URL in the record.
4. Decode KLV upstream into `ops.video.klv.v1` (brain can also decode from the stream, but the platform doing it
   proves the contract).
