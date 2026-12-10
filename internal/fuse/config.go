// Package fuse is brain's fusion and insight engine (phase-5 brief, Part B): it joins observations
// already in the store across lanes by time, place and identity, fires deterministic rules, asks
// the VLM to describe a keyframe on a new contact or fusion event, and runs the design doc's §4.3
// evidence check over every claim it emits before internal/obs.Store ever sees it. It is brain's
// own domain package (docs/01-ARCHITECTURE.md §1's seam rule), not part of the inherited core.
package fuse

// Config is the fusion engine's tunable thresholds and named areas — "thresholds in config" and
// "areas in config" per the brief, never hard-coded in the join/rule logic itself.
type Config struct {
	// MaxJoinDistanceM/MaxJoinTimeGapS bound a fused_contact join: a transcript's reporting
	// callsign's last-known CoT position and a video track's geo-registered position join only
	// when both the distance between them and the time gap to the transcript's own call time are
	// within these bounds.
	MaxJoinDistanceM float64 `json:"max_join_distance_m"`
	MaxJoinTimeGapS  float64 `json:"max_join_time_gap_s"`

	// Areas is the named-area set the area_entry rule watches — a track whose geo-registered
	// position falls within RadiusM of (CenterLat, CenterLon) has entered Name.
	Areas []Area `json:"areas"`

	// NetSilentMinutes is how long a voice net may go with no transcript before net_silent fires.
	NetSilentMinutes float64 `json:"net_silent_minutes"`
	// FeedStaleSeconds is how long a video stream may go with no decoded frame before feed_stale
	// fires (compared against the door's own FramesDecoded counter going flat, by the caller —
	// this package only carries the threshold).
	FeedStaleSeconds float64 `json:"feed_stale_seconds"`
}

// Area is one named region the area_entry rule watches, a simple circle (flat-earth, consistent
// with internal/door/video.Geocoded's own flat-earth assumption) — a polygon is not needed for
// any area this phase names.
type Area struct {
	Name      string  `json:"name"`
	CenterLat float64 `json:"center_lat"`
	CenterLon float64 `json:"center_lon"`
	RadiusM   float64 `json:"radius_m"`
}

// DefaultConfig is the phase-5 demo's own starting point: a join tolerance wide enough to cover
// the Bridge scenario's own geometry (BRAVO 2's CoT and the video clip's sensor footprint around
// the same invented Bridge point, testharness.Bridge) without being so wide it would join the
// Decoy scenario's deliberately-distant vehicles.
func DefaultConfig() Config {
	return Config{
		MaxJoinDistanceM: 150,
		MaxJoinTimeGapS:  120,
		NetSilentMinutes: 10,
		FeedStaleSeconds: 30,
	}
}
