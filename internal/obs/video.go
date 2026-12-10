package obs

import "fmt"

// EvidenceIDForFrames derives the design doc §4.1 "frames" evidence ID: a frame range on one
// stream. This package's only product caller (Door.RecordKLV) always passes fFirst == fLast ==
// the KLV packet's own decoded frame, so the range genuinely contains the one observation citing
// it — never used for a track's keyframe (that collided across tracks starting on the same frame;
// see EvidenceIDForTrack and ops/phase-4/BUILD-REPORT.md "Round 2").
func EvidenceIDForFrames(streamID string, fFirst, fLast int) string {
	return fmt.Sprintf("ev:frames:%s#%d-%d", streamID, fFirst, fLast)
}

// EvidenceIDForTrack derives the design doc §4.1 "track" evidence ID: every detection of one
// tracked object on one stream, across the frame range it was tracked.
//
// Stability rule (round-2 fix, recorded here and in docs/design/observation-and-evidence.md
// §4.1): this ID is a stable key — it is both a track's keyframe blob's storage key AND the one
// string every detection on that track cites, so it must not change while the track is alive.
// Callers mint it ONCE, at the track's first detection, with fFirst == fLast == that first frame,
// and never recompute it as the track continues (a track's frame range only grows, so recomputing
// per detection would mean every detection getting its own distinct ID, defeating "the detections
// of one tracked object" as one citable fact). Because the trackID is part of the key, two tracks
// that start on the same frame of the same stream can never collide (Finding 1, round 1 review).
// A short occlusion the tracker survives (internal/door/video.Tracker's MaxAge) keeps the SAME
// trackID, so the SAME evidence ID covers the whole segment including the gap (G-VID-2); a track
// dropped and re-acquired as a NEW trackID after MaxAge naturally mints a brand-new evidence ID
// with a fresh first frame — that is this scheme's "new segment ID on re-acquisition", with no
// extra bookkeeping required.
func EvidenceIDForTrack(streamID, trackID string, fFirst, fLast int) string {
	return fmt.Sprintf("ev:track:%s/%s#%d-%d", streamID, trackID, fFirst, fLast)
}

// VideoPayload is the §3 "video" lane payload: one record per subscribed stream, not per frame.
type VideoPayload struct {
	StreamID   string `json:"stream_id"`
	URL        string `json:"url"`
	Codec      string `json:"codec"`
	PlatformID string `json:"platform_id,omitempty"`
	HasKLV     bool   `json:"has_klv"`
}

// KLVTag is one decoded MISB ST 0601 tag: Raw is always populated (so an unknown tag is kept,
// never dropped, per the phase-4 brief's "unknown tags kept, never guessed"); the typed fields on
// KLVPayload below are a convenience projection of the tags this package knows how to interpret.
type KLVTag struct {
	Tag int    `json:"tag"`
	Raw []byte `json:"raw"`
}

// KLVPayload is the §3 "klv" lane payload: one MISB ST 0601 Local Set, decoded.
type KLVPayload struct {
	StreamID string `json:"stream_id"`
	PTS      int64  `json:"pts_ms"` // presentation time, ms from the stream's own start

	ChecksumOK bool `json:"checksum_ok"`

	PlatformHeading float64 `json:"platform_heading_deg"`
	PlatformPitch   float64 `json:"platform_pitch_deg"`
	PlatformRoll    float64 `json:"platform_roll_deg"`

	SensorLat  float64 `json:"sensor_lat"`
	SensorLon  float64 `json:"sensor_lon"`
	SensorAlt  float64 `json:"sensor_alt_m"` // true altitude, metres HAE
	SensorHFOV float64 `json:"sensor_hfov_deg"`
	SensorVFOV float64 `json:"sensor_vfov_deg"`

	SensorRelAzimuth   float64 `json:"sensor_rel_azimuth_deg"`
	SensorRelElevation float64 `json:"sensor_rel_elevation_deg"`
	SensorRelRoll      float64 `json:"sensor_rel_roll_deg"`

	FrameCenterLat float64 `json:"frame_center_lat"`
	FrameCenterLon float64 `json:"frame_center_lon"`
	FrameCenterElv float64 `json:"frame_center_elv_m"`

	// AllTags carries every tag this packet contained, known or not (unknown tags kept, never
	// guessed) — the typed fields above are a decode of the subset of AllTags this package
	// interprets; AllTags is the ground truth of what was actually on the wire.
	AllTags []KLVTag `json:"all_tags"`
}

// GeoPoint is a detection's box-centre projected to the ground, with an error estimate in
// metres (phase-4 brief item 6). Nil when no KLV was available to project with.
type GeoPoint struct {
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	ErrM  float64 `json:"err_m"`
	ElevM float64 `json:"elev_m"` // ground elevation the projection assumed
}

// Box is a detection's bounding box in pixel coordinates of the decoded frame, centre + size
// (not corners) because that is what the geo-registration projects.
type Box struct {
	CX float64 `json:"cx"`
	CY float64 `json:"cy"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
}

// Detection is one detector hit on one frame, before tracking has assigned it an identity. It is
// the shared return shape for every detector backend — services/detect.Client (the real RF-DETR
// subprocess) and internal/testharness.DetectorDouble (the ground-truth stand-in) both return
// []Detection, and internal/door/video's tracker consumes it — kept here, in the one package both
// sides already depend on, specifically so neither backend has to import the other's package (or
// internal/door/video) just to describe its own output.
type Detection struct {
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	Box        Box     `json:"box"`
}

// DetectionPayload is the §3 "detection" lane payload: one detector hit on one decoded frame,
// after tracking has assigned it a TrackID.
type DetectionPayload struct {
	StreamID      string    `json:"stream_id"`
	Frame         int       `json:"frame"`
	PTS           int64     `json:"pts_ms"`
	Label         string    `json:"label"`
	Confidence    float64   `json:"confidence"`
	Box           Box       `json:"box"`
	TrackID       string    `json:"track_id"`
	Geo           *GeoPoint `json:"geo,omitempty"`
	ModelName     string    `json:"model_name"`
	WeightsDigest string    `json:"weights_digest"`
	// TrackEvID is the "track" evidence ID (§4.1) this detection cites — EvidenceIDForTrack keyed
	// by this detection's OWN TrackID, so two distinct tracks can never collide on one slot
	// (round-2 fix: this field used to carry a "frames" ID keyed only by stream+first-frame,
	// which two tracks starting on the same frame of the same stream shared — see
	// ops/phase-4/BUILD-REPORT.md "Round 2" and docs/design/observation-and-evidence.md §4.1).
	TrackEvID string `json:"track_evidence_id"`
}
