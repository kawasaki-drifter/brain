// Package obs implements the observation store and evidence-ID derivation specified in
// docs/design/observation-and-evidence.md §2-§4. It is brain's own package: the shapes here
// (CoT, callsigns, positions) are domain facts and deliberately do not live in the inherited core
// (docs/01-ARCHITECTURE.md §1's seam rule).
package obs

import (
	"encoding/json"
	"fmt"
	"time"
)

// Lane is the closed set from §2.
type Lane string

const (
	LaneCoT        Lane = "cot"
	LaneVoice      Lane = "voice"
	LaneVideo      Lane = "video"
	LaneKLV        Lane = "klv"
	LaneSensor     Lane = "sensor"
	LaneDetection  Lane = "detection"
	LaneTranscript Lane = "transcript"
	// LaneInsight is phase 5's fifth extension to the design doc's §2 lane table (after
	// DoorMumble/DoorVideo below): a claim internal/fuse derives from observations already in the
	// store — a fused cross-lane contact, a rule firing, or a VLM keyframe description. It is never
	// a door's own wire input; see DoorFuse.
	LaneInsight Lane = "insight"
)

// Door is "tak" or "kafka" (§2). Recorded, never used in the evidence ID (§4.2).
type Door string

const (
	DoorTAK   Door = "tak"
	DoorKafka Door = "kafka"
	// DoorMumble is phase 3's third source: the voice lane, Mumble receive-only client
	// (internal/door/mumble). The design doc's §2 table predates the voice lane and names only
	// "tak" and "kafka" — extended here rather than shoehorned into one of those two, so Door
	// stays an honest record of physical origin.
	DoorMumble Door = "mumble"
	// DoorConfig marks an observation whose source is the operator's own config file, not a
	// wire at all — currently only the speaker-binding rule (phase-3 brief item 5) uses it.
	DoorConfig Door = "config"
	// DoorVideo is phase 4's fourth source: internal/door/video.Door, the RTSP pull + KLV
	// sidecar. Extended the same way DoorMumble was — the design doc's §2 table predates the
	// video lane too.
	DoorVideo Door = "video"
	// DoorFuse marks an observation whose source is internal/fuse itself, not a wire — a fused
	// claim, a rule firing or a VLM keyframe description, all derived from observations already in
	// the store (phase-5 brief, Part B). Mirrors DoorConfig's "not either wire" reasoning.
	DoorFuse Door = "fuse"
)

// Source describes where an observation physically came from (§2).
type Source struct {
	Kind      string `json:"kind"` // "tak-stream" | "tak-multicast" | "kafka"
	Name      string `json:"name,omitempty"`
	Partition *int32 `json:"partition,omitempty"`
	Offset    *int64 `json:"offset,omitempty"`
	SchemaID  *int32 `json:"schema_id,omitempty"`
}

// Position is WGS-84 with circular/linear error where the source gives them (§2). Absent (nil
// fields via pointer-free zero struct guarded by HasPosition), never zero, when unknown.
type Position struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	HAE float64 `json:"hae,omitempty"`
	CE  float64 `json:"ce,omitempty"`
	LE  float64 `json:"le,omitempty"`
}

// Producer identifies what produced an observation (§2).
type Producer struct {
	Kind          string  `json:"kind"` // "wire" | "model" | "rule"
	Capability    string  `json:"capability,omitempty"`
	ModelName     string  `json:"model_name,omitempty"`
	WeightsDigest string  `json:"weights_digest,omitempty"`
	Confidence    float64 `json:"confidence,omitempty"`
	RuleID        string  `json:"rule_id,omitempty"`
}

// Observation is the §2 record as stored. Append-only: there is no update path anywhere in this
// package (G-OBS-3) — a correction is a new row naming Supersedes.
type Observation struct {
	ObsID      string          `json:"obs_id"`
	Lane       Lane            `json:"lane"`
	Door       Door            `json:"door"`
	Source     Source          `json:"source"`
	TSource    *time.Time      `json:"t_source"` // nil when the source has none (§2) — never invented (G-OBS-4)
	TReceipt   time.Time       `json:"t_receipt"`
	Position   *Position       `json:"position,omitempty"`
	Producer   Producer        `json:"producer"`
	EvidenceID string          `json:"evidence_id"`
	Payload    json.RawMessage `json:"payload"`
	Supersedes string          `json:"supersedes,omitempty"`
}

// CoTPayload is the §3 "cot" lane payload.
type CoTPayload struct {
	UID      string   `json:"uid"`
	Type     string   `json:"type"`
	How      string   `json:"how"`
	Stale    string   `json:"stale,omitempty"`
	Callsign string   `json:"callsign,omitempty"`
	Group    string   `json:"group,omitempty"`
	Remarks  string   `json:"remarks,omitempty"`
	Links    []string `json:"links,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

// EvidenceIDForCoT derives the §4.1 "cot" evidence ID: ev:cot:<uid>@<t_source>. tSource must be
// the SOURCE's own timestamp, formatted exactly as it is quoted on the wire (millisecond UTC,
// "Z" suffix) so the same CoT event from either door produces the identical string (§4.2).
func EvidenceIDForCoT(uid string, tSource time.Time) string {
	return fmt.Sprintf("ev:cot:%s@%s", uid, tSource.UTC().Format("2006-01-02T15:04:05.000Z"))
}
