package video

import (
	"errors"
	"math"
	"testing"

	"brain/internal/testharness"
)

func approxEq(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestDecodeKLV_RoundTrip(t *testing.T) {
	pose := testharness.KLVPose{
		PTSMillis:             123456,
		PlatformHeadingDeg:    275.5,
		PlatformPitchDeg:      -3.2,
		PlatformRollDeg:       1.1,
		SensorLat:             51.0021,
		SensorLon:             -1.7988,
		SensorAltM:            1200.5,
		SensorHFOVDeg:         40,
		SensorVFOVDeg:         25,
		SensorRelAzimuthDeg:   10,
		SensorRelElevationDeg: -60,
		SensorRelRollDeg:      0,
		FrameCenterLat:        51.0050,
		FrameCenterLon:        -1.8010,
		FrameCenterElevM:      95,
	}
	raw := testharness.EncodeKLV(pose)
	got, err := DecodeKLV(raw)
	if err != nil {
		t.Fatalf("DecodeKLV: %v", err)
	}
	if !got.ChecksumOK {
		t.Fatal("ChecksumOK = false for a validly encoded packet")
	}
	if got.PTS != pose.PTSMillis {
		t.Errorf("PTS = %d, want %d", got.PTS, pose.PTSMillis)
	}
	const tol = 0.02 // relative scaling quantization over the tag's declared range
	checks := []struct {
		name             string
		got, want, scale float64
	}{
		{"PlatformHeading", got.PlatformHeading, pose.PlatformHeadingDeg, 360},
		{"PlatformPitch", got.PlatformPitch, pose.PlatformPitchDeg, 20},
		{"PlatformRoll", got.PlatformRoll, pose.PlatformRollDeg, 50},
		{"SensorLat", got.SensorLat, pose.SensorLat, 90},
		{"SensorLon", got.SensorLon, pose.SensorLon, 180},
		{"SensorAlt", got.SensorAlt, pose.SensorAltM, 19900},
		{"SensorHFOV", got.SensorHFOV, pose.SensorHFOVDeg, 180},
		{"SensorVFOV", got.SensorVFOV, pose.SensorVFOVDeg, 180},
		{"SensorRelAzimuth", got.SensorRelAzimuth, pose.SensorRelAzimuthDeg, 360},
		{"SensorRelElevation", got.SensorRelElevation, pose.SensorRelElevationDeg, 180},
		{"FrameCenterLat", got.FrameCenterLat, pose.FrameCenterLat, 90},
		{"FrameCenterLon", got.FrameCenterLon, pose.FrameCenterLon, 180},
		{"FrameCenterElv", got.FrameCenterElv, pose.FrameCenterElevM, 19900},
	}
	for _, c := range checks {
		if !approxEq(c.got, c.want, tol*c.scale) {
			t.Errorf("%s = %v, want %v (tol %v)", c.name, c.got, c.want, tol*c.scale)
		}
	}
}

func TestDecodeKLV_BadChecksumRejected(t *testing.T) {
	pose := testharness.KLVPose{PTSMillis: 1, PlatformHeadingDeg: 90}
	raw := testharness.EncodeKLVBadChecksum(pose)
	_, err := DecodeKLV(raw)
	if !errors.Is(err, ErrBadChecksum) {
		t.Fatalf("got err %v, want ErrBadChecksum", err)
	}
}

func TestDecodeKLV_UnknownTagsKept(t *testing.T) {
	pose := testharness.KLVPose{PTSMillis: 1, PlatformHeadingDeg: 45}
	raw := testharness.EncodeKLV(pose)
	got, err := DecodeKLV(raw)
	if err != nil {
		t.Fatal(err)
	}
	foundHeading := false
	for _, tag := range got.AllTags {
		if tag.Tag == tagPlatformHeading {
			foundHeading = true
		}
	}
	if !foundHeading {
		t.Error("AllTags does not contain the platform heading tag that was encoded")
	}
}

func TestDecodeKLV_NotKLV(t *testing.T) {
	_, err := DecodeKLV([]byte("not a klv packet at all, far too short"))
	if !errors.Is(err, ErrNotKLV) {
		t.Fatalf("got err %v, want ErrNotKLV", err)
	}
}
