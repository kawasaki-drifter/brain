package testharness

import "testing"

func TestGenerateVideoScenario_Shape(t *testing.T) {
	sc := GenerateVideoScenario()
	if len(sc.Frames) != VideoDurationFrame {
		t.Fatalf("got %d frames, want %d", len(sc.Frames), VideoDurationFrame)
	}
	visibleV1, visibleV2, occludedV2 := 0, 0, 0
	for _, fg := range sc.Frames {
		if len(fg.Vehicles) != 2 {
			t.Fatalf("frame %d: got %d vehicles, want 2", fg.Frame, len(fg.Vehicles))
		}
		for _, v := range fg.Vehicles {
			switch v.ID {
			case "v1":
				if v.Visible {
					visibleV1++
				}
			case "v2":
				if v.Occluded {
					occludedV2++
				} else if v.Visible {
					visibleV2++
				}
			}
		}
	}
	if occludedV2 != videoOcclusionEndFrame-videoOcclusionStartFrame+1 {
		t.Errorf("v2 occluded on %d frames, want %d", occludedV2, videoOcclusionEndFrame-videoOcclusionStartFrame+1)
	}
	if visibleV1 == 0 || visibleV2 == 0 {
		t.Errorf("expected both vehicles visible on at least some frames: v1=%d v2=%d", visibleV1, visibleV2)
	}
	t.Logf("v1 visible on %d/%d frames, v2 visible on %d/%d frames (occluded %d)", visibleV1, len(sc.Frames), visibleV2, len(sc.Frames), occludedV2)
}

func TestGenerateVideoScenario_Deterministic(t *testing.T) {
	a := GenerateVideoScenario()
	b := GenerateVideoScenario()
	if len(a.Frames) != len(b.Frames) {
		t.Fatal("two calls produced different frame counts")
	}
	for i := range a.Frames {
		if a.Frames[i].Pose != b.Frames[i].Pose {
			t.Fatalf("frame %d: pose differs between two calls — scenario is not deterministic", i)
		}
	}
}
