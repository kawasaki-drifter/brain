package video

import (
	"testing"

	"brain/internal/obs"
)

// TestTracker_PersistsThroughOcclusion: one object tracked, missing for several frames (the 2s
// occlusion case, scaled to a tracker test as "missing frames"), then reappearing near its
// predicted position must keep the SAME track ID — not spawn a new one.
func TestTracker_PersistsThroughOcclusion(t *testing.T) {
	tr := NewTracker(15, 0.3) // maxAge=15 frames > occlusion length used below
	box := obs.Box{CX: 100, CY: 100, W: 20, H: 20}

	out := tr.Update(0, []obs.Detection{{Label: "car", Confidence: 0.9, Box: box}})
	id := out[0].TrackID

	// Occluded for 10 frames: no detections at all.
	for f := 1; f <= 10; f++ {
		tr.Update(f, nil)
	}

	// Reappears at roughly the same place.
	out2 := tr.Update(11, []obs.Detection{{Label: "car", Confidence: 0.9, Box: box}})
	if len(out2) != 1 {
		t.Fatalf("got %d tracked detections, want 1", len(out2))
	}
	if out2[0].TrackID != id {
		t.Errorf("track ID changed across occlusion: got %s, want %s", out2[0].TrackID, id)
	}
}

func TestTracker_DropsAfterMaxAge(t *testing.T) {
	tr := NewTracker(5, 0.3)
	box := obs.Box{CX: 100, CY: 100, W: 20, H: 20}
	out := tr.Update(0, []obs.Detection{{Label: "car", Confidence: 0.9, Box: box}})
	id := out[0].TrackID

	for f := 1; f <= 6; f++ { // exceeds maxAge of 5
		tr.Update(f, nil)
	}
	out2 := tr.Update(7, []obs.Detection{{Label: "car", Confidence: 0.9, Box: box}})
	if out2[0].TrackID == id {
		t.Errorf("track survived past MaxAge, expected a new ID")
	}
}

func TestTracker_TwoObjectsNoCrossContamination(t *testing.T) {
	tr := NewTracker(10, 0.3)
	boxA := obs.Box{CX: 50, CY: 50, W: 20, H: 20}
	boxB := obs.Box{CX: 500, CY: 500, W: 20, H: 20}

	out := tr.Update(0, []obs.Detection{{Label: "car", Box: boxA}, {Label: "car", Box: boxB}})
	idA, idB := out[0].TrackID, out[1].TrackID
	if idA == idB {
		t.Fatal("two distinct objects got the same track ID")
	}

	for f := 1; f <= 5; f++ {
		out = tr.Update(f, []obs.Detection{{Label: "car", Box: boxA}, {Label: "car", Box: boxB}})
		if out[0].TrackID != idA || out[1].TrackID != idB {
			t.Fatalf("frame %d: track IDs drifted: got %s,%s want %s,%s", f, out[0].TrackID, out[1].TrackID, idA, idB)
		}
	}
}

func TestGeocoded_UsesHeading(t *testing.T) {
	base := obs.KLVPayload{
		PlatformHeading: 0,
		PlatformPitch:   0,
		SensorLat:       51.0, SensorLon: -1.8, SensorAlt: 1000,
		SensorHFOV: 40, SensorVFOV: 30,
		SensorRelElevation: -70,
	}
	box := obs.Box{CX: 960, CY: 540, W: 20, H: 20}

	g1, err := Geocoded(base, box, 1920, 1080, 90)
	if err != nil {
		t.Fatal(err)
	}

	rotated := base
	rotated.PlatformHeading = 180
	g2, err := Geocoded(rotated, box, 1920, 1080, 90)
	if err != nil {
		t.Fatal(err)
	}

	if g1.Lat == g2.Lat && g1.Lon == g2.Lon {
		t.Error("changing platform heading by 180 degrees did not change the geocoded position — heading is being ignored")
	}
}
