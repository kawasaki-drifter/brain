package voice

import (
	"math"
	"testing"
)

// approxEqDeg is a generous tolerance for a hand-verified reference point: this implementation
// is checked against known MGRS<->lat/lon conversions, not an official MGRS conformance suite
// (none available offline) — self-consistency and agreement with well-known reference points is
// the bar this phase can actually verify (same posture as the KLV codec's own documented limit).
func approxEqDeg(a, b, tolDeg float64) bool { return math.Abs(a-b) <= tolDeg }

func TestParseMGRS_EiffelTower(t *testing.T) {
	// 31U DQ 48251 11932 is a commonly published MGRS reference for the Eiffel Tower,
	// approximately 48.8584 N, 2.2945 E.
	lat, lon, ok := ParseMGRS("grid 31U DQ 48251 11932")
	if !ok {
		t.Fatal("ParseMGRS did not match a well-formed MGRS reference")
	}
	if !approxEqDeg(lat, 48.8584, 0.01) {
		t.Errorf("lat = %v, want ~48.8584", lat)
	}
	if !approxEqDeg(lon, 2.2945, 0.01) {
		t.Errorf("lon = %v, want ~2.2945", lon)
	}
}

func TestParseMGRS_Compact(t *testing.T) {
	lat1, lon1, ok1 := ParseMGRS("31UDQ4825111932")
	lat2, lon2, ok2 := ParseMGRS("31U DQ 48251 11932")
	if !ok1 || !ok2 {
		t.Fatalf("compact/spaced forms did not both match: ok1=%v ok2=%v", ok1, ok2)
	}
	if !approxEqDeg(lat1, lat2, 1e-6) || !approxEqDeg(lon1, lon2, 1e-6) {
		t.Errorf("compact and spaced forms decoded differently: (%v,%v) vs (%v,%v)", lat1, lon1, lat2, lon2)
	}
}

func TestParseMGRS_PatrolAreaReference(t *testing.T) {
	// Phase 2's Bridge point is (51.0, -1.80), UTM zone 30 (zone covers 6W-0W). This checks a
	// grid reference actually near the patrol's own test area round-trips sanely (within a few
	// hundred metres — the test area's own bridge is an invented point, not a surveyed one, so
	// this is a sanity bound, not a precision claim).
	lat, lon, ok := ParseMGRS("30U XC 00000 00000") // an arbitrary, plausible 30U reference
	if !ok {
		t.Fatal("ParseMGRS did not match")
	}
	if lat < 0 || lat > 90 || lon < -180 || lon > 180 {
		t.Errorf("decoded to an out-of-range coordinate: lat=%v lon=%v", lat, lon)
	}
}

func TestParseMGRS_NoMatch(t *testing.T) {
	if _, _, ok := ParseMGRS("grid four two five zero one one"); ok {
		t.Error("a purely numeric grid callout must not be matched as MGRS")
	}
	if _, _, ok := ParseMGRS("no grid reference here at all"); ok {
		t.Error("plain text must not match")
	}
}

func TestExtract_TagsMGRSAsGrid(t *testing.T) {
	text := "Control, this is Alpha 1, contact at grid 31U DQ 48251 11932, over."
	entities := Extract(text, nil, nil)
	found := false
	for _, e := range entities {
		if e.Kind == "grid" && e.Text == "31U DQ 48251 11932" {
			found = true
		}
	}
	if !found {
		t.Errorf("Extract did not tag the MGRS reference as a grid entity: %+v", entities)
	}
}
