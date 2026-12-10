package fuse

import "math"

// distanceM is a standalone great-circle distance — deliberately not shared with
// internal/door/video's flat-earth geo-registration arithmetic or gate_video_test.go's own
// haversineM, the same "a measurement must not share a formula with the code it checks" reasoning
// gate_video_test.go states for itself, applied one layer up: this package's own join distance
// must not be provably correct by construction against whatever produced the positions it joins.
func distanceM(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	p1, p2 := toRad(lat1), toRad(lat2)
	dp := toRad(lat2 - lat1)
	dl := toRad(lon2 - lon1)
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
