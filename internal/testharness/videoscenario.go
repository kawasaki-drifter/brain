package testharness

import (
	"fmt"
	"math"
)

// Video scenario constants (phase-4 brief: "a procedural synthetic aerial clip with known ground
// truth"). The clip is deliberately short and encoded at the detector's own default rate (5 fps)
// rather than a higher native rate resampled down — frame-rate conversion is orthogonal to what
// this phase's gates need to prove (detection/tracking/geo-registration correctness), and a 1:1
// frame/detection-tick mapping keeps the ground truth's frame indices unambiguous.
const (
	VideoStreamID      = "patrol-1"
	VideoFPS           = 5
	VideoDurationFrame = 60 // 12 seconds at 5 fps
	VideoWidth         = 1920
	VideoHeight        = 1080
	VideoGroundElevM   = 90.0 // invented terrain elevation around the Bridge point, metres HAE

	videoOrbitRadiusM  = 700.0
	videoOrbitAltitude = 600.0 // metres AGL — sensor true altitude is this + VideoGroundElevM
	videoOrbitArcDeg   = 40.0  // total heading sweep over the clip — "a known orbit", not a full circle
	videoOrbitTheta0   = 200.0

	videoHFOVDeg = 58.0
	videoVFOVDeg = 32.6 // matches the 1920x1080 aspect ratio

	// videoPathWindow is how much of each callsign's full patrol-leg path-fraction the clip
	// renders, centred on that callsign's own closest approach to the Bridge — the sensor's
	// footprint at this orbit geometry covers a few hundred metres, nowhere near the whole
	// 15-minute leg.
	videoPathWindow = 0.32

	// Occlusion: BRAVO 2 passes under the invented bridge deck for exactly 2 seconds (10 frames
	// at 5 fps), centred on the clip — the brief's "one passing briefly under an occluding
	// object (2 s)".
	videoOcclusionStartFrame = 25
	videoOcclusionEndFrame   = 34 // inclusive; 10 frames = 2.0s at 5 fps

	// Vehicle physical size (metres), a generic pickup-sized box — matches the "pickups" called
	// out in phase 3's synthetic contact call (testdata/voice/script.json).
	vehicleLengthM = 5.0
	vehicleWidthM  = 2.2
)

// VehicleGroundTruth is one vehicle's true state on one frame.
type VehicleGroundTruth struct {
	ID       string
	Label    string
	Lat, Lon float64 // true ground position (centre), independent of whether it is visible
	CX, CY   float64 // true pixel box centre, UNDEFINED (zero) when Occluded
	W, H     float64 // true pixel box size, UNDEFINED (zero) when Occluded
	Occluded bool
	Visible  bool // false if projected outside the frame or behind the ground intersection limit
}

// FrameGroundTruth is one frame's complete ground truth: the platform/sensor pose (as a KLVPose,
// so the harness's own KLV encoder can build a packet straight from it) and every vehicle's true
// state.
type FrameGroundTruth struct {
	Frame     int
	PTSMillis int64
	Pose      KLVPose
	Vehicles  []VehicleGroundTruth
}

// VideoScenario is the complete, deterministic synthetic clip: every frame's ground truth. It
// never changes between calls (no time.Now, no randomness) so the gate, cmd/videogen, and a
// human re-running it all see the identical clip.
type VideoScenario struct {
	StreamID    string
	FPS         int
	Width       int
	Height      int
	GroundElevM float64
	Frames      []FrameGroundTruth
}

// GenerateVideoScenario builds the phase-4 synthetic clip's ground truth: a platform orbiting the
// Bridge point (patrol.go's invented rally point) at a known altitude with its gimbal tracking
// that point, and the two patrol callsigns' own contact-path vehicles crossing near it, one
// passing under an occluding object for 2 seconds.
func GenerateVideoScenario() VideoScenario {
	sc := VideoScenario{
		StreamID: VideoStreamID, FPS: VideoFPS, Width: VideoWidth, Height: VideoHeight,
		GroundElevM: VideoGroundElevM,
	}
	sensorAlt := VideoGroundElevM + videoOrbitAltitude

	for f := 0; f < VideoDurationFrame; f++ {
		frac := float64(f) / float64(VideoDurationFrame-1)
		theta := videoOrbitTheta0 + videoOrbitArcDeg*frac // platform's bearing from the Bridge, degrees

		platLat, platLon := destinationPoint(Bridge.Lat, Bridge.Lon, videoOrbitRadiusM, theta)
		heading := normDeg360(theta + 90) // tangent direction for increasing theta (clockwise orbit)

		// Gimbal points at the Bridge: the vector from platform to target is the reverse bearing.
		targetAzimuth := normDeg360(theta + 180)
		depression := radToDeg(math.Atan2(videoOrbitAltitude, videoOrbitRadiusM))

		pose := KLVPose{
			PTSMillis:             int64(f) * 1000 / VideoFPS,
			PlatformHeadingDeg:    heading,
			PlatformPitchDeg:      0,
			PlatformRollDeg:       0,
			SensorLat:             platLat,
			SensorLon:             platLon,
			SensorAltM:            sensorAlt,
			SensorHFOVDeg:         videoHFOVDeg,
			SensorVFOVDeg:         videoVFOVDeg,
			SensorRelAzimuthDeg:   normPM180(targetAzimuth - heading),
			SensorRelElevationDeg: -depression,
			SensorRelRollDeg:      0,
			FrameCenterLat:        Bridge.Lat,
			FrameCenterLon:        Bridge.Lon,
			FrameCenterElevM:      VideoGroundElevM,
		}

		fg := FrameGroundTruth{Frame: f, PTSMillis: pose.PTSMillis, Pose: pose}
		for i, c := range Patrol {
			// Render only the portion of each callsign's full 15-minute patrol leg nearest its
			// own closest approach to the Bridge (videoPathWindow wide, in path-fraction units) —
			// the orbiting platform's narrow sensor footprint cannot see the whole leg, and the
			// brief's own scene ("two vehicles driving the patrol's contact path... near the
			// bridge") is specifically the close-approach part of it.
			closest := closestApproachFrac(c)
			pathFrac := clamp01(closest + (frac-0.5)*videoPathWindow)
			lat := c.StartLat + (c.EndLat-c.StartLat)*pathFrac
			lon := c.StartLon + (c.EndLon-c.StartLon)*pathFrac
			id := fmt.Sprintf("v%d", i+1)
			occluded := id == "v2" && f >= videoOcclusionStartFrame && f <= videoOcclusionEndFrame
			vg := VehicleGroundTruth{ID: id, Label: "car", Lat: lat, Lon: lon, Occluded: occluded}
			if !occluded {
				u, v, ok := ProjectWorldToPixel(pose, lat, lon, VideoGroundElevM, VideoWidth, VideoHeight)
				if ok {
					pxW, pxH := physicalSizeToPixels(pose, lat, lon, VideoGroundElevM, VideoWidth, VideoHeight, vehicleLengthM, vehicleWidthM)
					vg.CX, vg.CY, vg.W, vg.H = u, v, pxW, pxH
					vg.Visible = true
				}
			}
			fg.Vehicles = append(fg.Vehicles, vg)
		}
		sc.Frames = append(sc.Frames, fg)
	}
	return sc
}

// ProjectWorldToPixel is the harness's OWN forward projection — world lat/lon to pixel —
// written independently of internal/door/video.Geocoded's inverse, so the two are not the same
// code read backwards: if they agreed by construction (e.g. one called the other), a shared
// sign error would cancel out and this phase's 15 m gate would pass for the wrong reason.
func ProjectWorldToPixel(pose KLVPose, lat, lon, groundElevM float64, frameW, frameH int) (u, v float64, ok bool) {
	height := pose.SensorAltM - groundElevM
	if height <= 0 {
		return 0, 0, false
	}
	north := (lat - pose.SensorLat) * earthRadiusM * (math.Pi / 180)
	east := (lon - pose.SensorLon) * earthRadiusM * math.Cos(degToRad(pose.SensorLat)) * (math.Pi / 180)
	groundRange := math.Hypot(north, east)
	rayAzimuth := radToDeg(math.Atan2(east, north))
	depression := radToDeg(math.Atan2(height, groundRange))
	rayElevation := -depression

	absAzimuth := normDeg360(pose.PlatformHeadingDeg + pose.SensorRelAzimuthDeg)
	absElevation := pose.PlatformPitchDeg + pose.SensorRelElevationDeg

	azOffset := normPM180(rayAzimuth - absAzimuth)
	elOffset := rayElevation - absElevation

	u = float64(frameW)/2 + azOffset/pose.SensorHFOVDeg*float64(frameW)
	v = float64(frameH)/2 - elOffset/pose.SensorVFOVDeg*float64(frameH)
	if u < 0 || u >= float64(frameW) || v < 0 || v >= float64(frameH) {
		return u, v, false
	}
	return u, v, true
}

// physicalSizeToPixels converts a lengthM x widthM ground footprint at (lat, lon) to an
// approximate pixel box size, using the same slant-range-and-angular-resolution relationship
// internal/door/video.Geocoded uses for its error estimate, independently re-derived here.
func physicalSizeToPixels(pose KLVPose, lat, lon, groundElevM float64, frameW, frameH int, lengthM, widthM float64) (pxW, pxH float64) {
	height := pose.SensorAltM - groundElevM
	north := (lat - pose.SensorLat) * earthRadiusM * (math.Pi / 180)
	east := (lon - pose.SensorLon) * earthRadiusM * math.Cos(degToRad(pose.SensorLat)) * (math.Pi / 180)
	groundRange := math.Hypot(north, east)
	slantRange := math.Hypot(height, groundRange)

	gsdH := slantRange * degToRad(pose.SensorHFOVDeg/float64(frameW))
	gsdV := slantRange * degToRad(pose.SensorVFOVDeg/float64(frameH))
	avgGSD := (gsdH + gsdV) / 2
	size := math.Max(lengthM, widthM) / avgGSD
	// Keep the box roughly square-ish on screen (a top-down/oblique view of a vehicle this small
	// does not need a rotated rectangle for this fixture's purposes) and never smaller than a
	// couple of pixels, which would make tracking/IoU degenerate.
	if size < 4 {
		size = 4
	}
	return size, size * (widthM / lengthM) * 2.2
}

const earthRadiusM = 6371000.0

// closestApproachFrac returns the path-fraction (0=start, 1=end, clamped) at which c's
// straight-line leg passes closest to the Bridge point, in a local flat-metres approximation
// centred on the Bridge — exact for the short distances involved here.
func closestApproachFrac(c Callsign) float64 {
	toXY := func(lat, lon float64) (x, y float64) {
		x = (lon - Bridge.Lon) * earthRadiusM * degToRad(1) * math.Cos(degToRad(Bridge.Lat))
		y = (lat - Bridge.Lat) * earthRadiusM * degToRad(1)
		return
	}
	xs, ys := toXY(c.StartLat, c.StartLon)
	xe, ye := toXY(c.EndLat, c.EndLon)
	dx, dy := xe-xs, ye-ys
	denom := dx*dx + dy*dy
	if denom == 0 {
		return 0
	}
	t := -(xs*dx + ys*dy) / denom
	return clamp01(t)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// destinationPoint returns the point rangeM metres from (lat, lon) along bearingDeg (flat-earth,
// same approximation internal/door/video.Geocoded uses).
func destinationPoint(lat, lon, rangeM, bearingDeg float64) (destLat, destLon float64) {
	north := rangeM * math.Cos(degToRad(bearingDeg))
	east := rangeM * math.Sin(degToRad(bearingDeg))
	destLat = lat + (north/earthRadiusM)*(180/math.Pi)
	destLon = lon + (east/(earthRadiusM*math.Cos(degToRad(lat))))*(180/math.Pi)
	return destLat, destLon
}

func normDeg360(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

func normPM180(d float64) float64 {
	d = normDeg360(d)
	if d > 180 {
		d -= 360
	}
	return d
}

func degToRad(d float64) float64 { return d * math.Pi / 180 }
func radToDeg(r float64) float64 { return r * 180 / math.Pi }
