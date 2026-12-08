package obs

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrSchema is wrapped by every lane-schema rejection (G-OBS-1): the record is rejected and
// counted, the store is never touched.
var ErrSchema = errors.New("obs: record failed lane schema")

// ValidateCoTPayload enforces the §3 "cot" lane minimum shape. uid, type and how are the fields a
// CoT event cannot lack and still be a CoT event; everything else is optional free text.
func ValidateCoTPayload(raw json.RawMessage) (CoTPayload, error) {
	var p CoTPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("%w: cot: invalid JSON: %v", ErrSchema, err)
	}
	if p.UID == "" {
		return p, fmt.Errorf("%w: cot: missing uid", ErrSchema)
	}
	if p.Type == "" {
		return p, fmt.Errorf("%w: cot: missing type", ErrSchema)
	}
	if p.How == "" {
		return p, fmt.Errorf("%w: cot: missing how", ErrSchema)
	}
	return p, nil
}

// ValidatePayload dispatches on lane. Lanes other than "cot" are phase-2 schema stubs per the
// brief (§3 of the design doc lists their shape; only "cot" has a producer in this phase) — they
// validate only that the payload is well-formed JSON, so a later phase can tighten them without
// changing this function's signature.
func ValidatePayload(lane Lane, raw json.RawMessage) error {
	switch lane {
	case LaneCoT:
		_, err := ValidateCoTPayload(raw)
		return err
	case LaneVoice, LaneVideo, LaneKLV, LaneSensor, LaneDetection, LaneTranscript:
		if !json.Valid(raw) {
			return fmt.Errorf("%w: %s: invalid JSON", ErrSchema, lane)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown lane %q", ErrSchema, lane)
	}
}
