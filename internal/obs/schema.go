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

// ValidatePayload dispatches on lane. "voice", "sensor" and "transcript" are phase-2 schema
// stubs still (§3 of the design doc lists their shape; this phase gives "video"/"klv"/
// "detection" a real producer) — those three validate only that the payload is well-formed JSON.
func ValidatePayload(lane Lane, raw json.RawMessage) error {
	switch lane {
	case LaneCoT:
		_, err := ValidateCoTPayload(raw)
		return err
	case LaneVideo:
		return validateVideoPayload(raw)
	case LaneKLV:
		return validateKLVPayload(raw)
	case LaneDetection:
		return validateDetectionPayload(raw)
	case LaneVoice, LaneSensor, LaneTranscript:
		if !json.Valid(raw) {
			return fmt.Errorf("%w: %s: invalid JSON", ErrSchema, lane)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown lane %q", ErrSchema, lane)
	}
}

func validateVideoPayload(raw json.RawMessage) error {
	var p VideoPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("%w: video: invalid JSON: %v", ErrSchema, err)
	}
	if p.StreamID == "" {
		return fmt.Errorf("%w: video: missing stream_id", ErrSchema)
	}
	return nil
}

func validateKLVPayload(raw json.RawMessage) error {
	var p KLVPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("%w: klv: invalid JSON: %v", ErrSchema, err)
	}
	if p.StreamID == "" {
		return fmt.Errorf("%w: klv: missing stream_id", ErrSchema)
	}
	return nil
}

func validateDetectionPayload(raw json.RawMessage) error {
	var p DetectionPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("%w: detection: invalid JSON: %v", ErrSchema, err)
	}
	if p.StreamID == "" {
		return fmt.Errorf("%w: detection: missing stream_id", ErrSchema)
	}
	if p.Label == "" {
		return fmt.Errorf("%w: detection: missing label", ErrSchema)
	}
	if p.TrackID == "" {
		return fmt.Errorf("%w: detection: missing track_id", ErrSchema)
	}
	if p.FramesEvID == "" {
		return fmt.Errorf("%w: detection: missing frames_evidence_id", ErrSchema)
	}
	return nil
}
