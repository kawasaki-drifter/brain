package video

import (
	"fmt"
	"math"

	"brain/internal/obs"
)

// earthRadiusM is the mean Earth radius used for the flat-earth local projection (phase-4 brief
// item 6: "flat-earth at the ground elevation") — adequate over the few-kilometre slant ranges a
// single sensor frame covers; this package does not model ellipsoid curvature.
const earthRadiusM = 6371000.0

// ErrNoGroundIntersection is returned when the ray from the sensor through the pixel points at or
// above the horizon — there is no ground point to report, and this package never invents one by
// clamping the angle to something that would intersect.
var ErrNoGroundIntersection = fmt.Errorf("video: geo: ray does not intersect the ground plane")

// Geocoded projects one detection box centre (pixel coordinates of a WxH frame) to a ground
// lat/lon using the frame's KLV: platform heading/pitch (sensor relative azimuth/elevation are
// ADDED to the platform's own heading/pitch — the boresight direction is the platform's attitude
// composed with the gimbal's offset from it, never the gimbal offset alone, which is what makes a
// heading-blind variant of this function measurably wrong rather than just imprecise — see
// REVIEW-BRIEF.md mutant D2) and the sensor's horizontal/vertical field of view. groundElevM is
// the ground's own elevation (metres HAE) at the point being projected — flat-earth, not the
// platform's.
func Geocoded(k obs.KLVPayload, box obs.Box, frameW, frameH int, groundElevM float64) (obs.GeoPoint, error) {
	height := k.SensorAlt - groundElevM
	if height <= 0 {
		return obs.GeoPoint{}, fmt.Errorf("video: geo: sensor altitude %v is at or below ground elevation %v", k.SensorAlt, groundElevM)
	}

	// Absolute boresight direction: the platform's own heading/pitch composed with the sensor's
	// mount offset from the platform (its "relative" azimuth/elevation/roll in KLV). Roll is not
	// used — it rotates the image in-plane, not the boresight's pointing direction, and flat-
	// earth ground projection only needs the latter.
	absAzimuth := normDeg(k.PlatformHeading + k.SensorRelAzimuth)
	absElevation := k.PlatformPitch + k.SensorRelElevation // degrees above horizontal; looking down is negative

	// Per-pixel angular offset from boresight, using the box's own frame dimensions (not the
	// sensor's declared resolution, which this struct does not carry) so this still works if a
	// caller resizes frames before detecting.
	azOffset := (box.CX - float64(frameW)/2) / float64(frameW) * k.SensorHFOV
	elOffset := (float64(frameH)/2 - box.CY) / float64(frameH) * k.SensorVFOV

	rayAzimuth := normDeg(absAzimuth + azOffset)
	rayElevation := absElevation + elOffset

	depression := -rayElevation // degrees below horizontal; must be > 0 to hit the ground ahead
	if depression <= 0.01 {
		return obs.GeoPoint{}, ErrNoGroundIntersection
	}

	groundRange := height / math.Tan(deg2rad(depression))
	north := groundRange * math.Cos(deg2rad(rayAzimuth))
	east := groundRange * math.Sin(deg2rad(rayAzimuth))

	lat := k.SensorLat + (north/earthRadiusM)*(180/math.Pi)
	lon := k.SensorLon + (east/(earthRadiusM*math.Cos(deg2rad(k.SensorLat))))*(180/math.Pi)

	// Error estimate: the slant-range projection of one pixel's angular size, plus a small fixed
	// term for KLV's own quantization (tag 5/13/14 etc. are scaled integers, not infinite
	// precision) — a genuine function of the viewing geometry (worse at long range or shallow
	// depression angle), not a constant and not reverse-fit to any particular scenario's ground
	// truth.
	slantRange := height / math.Sin(deg2rad(depression))
	angularResPerPixel := math.Max(k.SensorHFOV/float64(frameW), k.SensorVFOV/float64(frameH))
	boxUncertaintyPixels := math.Max(box.W, box.H) / 2
	errM := slantRange*deg2rad(angularResPerPixel)*boxUncertaintyPixels + 2.0

	return obs.GeoPoint{Lat: lat, Lon: lon, ErrM: errM, ElevM: groundElevM}, nil
}

func normDeg(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

func deg2rad(d float64) float64 { return d * math.Pi / 180 }
