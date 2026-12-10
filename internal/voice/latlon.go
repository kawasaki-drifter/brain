package voice

import (
	"regexp"
	"strconv"
	"strings"
)

var latLonParseRe = regexp.MustCompile(`(?i)(\d{1,3}\.\d+)\s*(?:degrees\s+)?(North|South)\b[^0-9]{0,24}(\d{1,3}\.\d+)\s*(?:degrees\s+)?(East|West)\b`)

// ParseLatLon extracts numeric WGS-84 coordinates from a "grid" entity's text, when and only
// when that text is the decimal-degrees-plus-compass form entity.go's gridLatLonRe matched
// ("51.005 North, 1.812 West" -> 51.005, -1.812). A bare numeric callout ("425011", gridNumericRe's
// own match, which is NOT standard MGRS — it is missing the zone/band/100km-square letters —
// never matches here: this function still has no decoder for that short-form local callout and
// does not approximate one, so a grid brain cannot actually geolocate is reported (cited in the
// transcript) but never plotted with an invented position (brief item 7: pins are for grids brain
// can place; an unplaceable one still shows in the transcript panel, honestly, rather than
// snapping to a guessed point). A full alphanumeric MGRS reference ("31U DQ 48251 11932") DOES
// decode — see ParseMGRS (mgrs.go), the phase-4 carryover this package was missing.
func ParseLatLon(text string) (lat, lon float64, ok bool) {
	m := latLonParseRe.FindStringSubmatch(text)
	if m == nil {
		return 0, 0, false
	}
	latVal, err1 := strconv.ParseFloat(m[1], 64)
	lonVal, err2 := strconv.ParseFloat(m[3], 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	if strings.EqualFold(m[2], "South") {
		latVal = -latVal
	}
	if strings.EqualFold(m[4], "West") {
		lonVal = -lonVal
	}
	return latVal, lonVal, true
}
