package testharness

import (
	"context"
	"fmt"

	"brain/internal/obs"
)

// DetectorDouble reads a VideoScenario's own ground-truth boxes instead of running a model —
// phase-4 brief item 4: "gate the geometry and tracking with a detector double that reads the
// clip's ground-truth boxes" because the synthetic vehicles do not look like COCO cars to a real
// detector. It implements the SAME Detect signature services/detect.Client does (so
// internal/door/video's Door runs identically against either), keyed only by frame index — w, h
// and rgb are accepted and ignored, never consulted, which is the point: this double's answers
// come from the scenario's own recorded truth, never from the image.
type DetectorDouble struct {
	scenario VideoScenario
}

// NewDetectorDouble wraps a VideoScenario for Detect to read from.
func NewDetectorDouble(sc VideoScenario) *DetectorDouble { return &DetectorDouble{scenario: sc} }

// Detect returns the ground-truth boxes for frameID's frame, skipping any vehicle the scenario
// marks Occluded or not Visible — a real detector would see nothing for either case, and this
// double's whole purpose is to stand in for what a real detector would see, not for omniscience.
func (d *DetectorDouble) Detect(_ context.Context, frameID, _, _ int, _ []byte) ([]obs.Detection, error) {
	if frameID < 0 || frameID >= len(d.scenario.Frames) {
		return nil, fmt.Errorf("testharness: detector double: frame %d out of range [0,%d)", frameID, len(d.scenario.Frames))
	}
	fg := d.scenario.Frames[frameID]
	var out []obs.Detection
	for _, v := range fg.Vehicles {
		if v.Occluded || !v.Visible {
			continue
		}
		out = append(out, obs.Detection{
			Label:      v.Label,
			Confidence: 1.0,
			Box:        obs.Box{CX: v.CX, CY: v.CY, W: v.W, H: v.H},
		})
	}
	return out, nil
}
