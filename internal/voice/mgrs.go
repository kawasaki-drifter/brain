package voice

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// mgrsRe matches a compact alphanumeric MGRS/USNG grid reference: a 1-2 digit UTM zone number, a
// latitude band letter (C-X, excluding I and O), a two-letter 100,000-metre square identifier
// (excluding I and O), and an even run of 2-10 digits (easting+northing at 10km down to 1m
// precision) — e.g. "31UDQ4825111932". Whitespace between the groups is tolerated (a transcript
// rendering "31 U D Q 48251 11932" matches identically), since whisper.cpp's own spacing of
// spelled-out alphanumeric strings varies (observed empirically building the voice lane, same
// lesson as entity.go's callsignRegexp).
var mgrsRe = regexp.MustCompile(`(?i)\b(\d{1,2})\s*([C-HJ-NP-X])\s*([A-HJ-NP-Z])\s*([A-HJ-NP-V])\s*(\d{2,10})(?:\s+(\d{1,5}))?\b`)

// gzdColumnLetters/gzdRowLetters are the 24/20-letter MGRS alphabets: the full Latin alphabet
// with I and O removed (they are excluded everywhere in MGRS so they are never mistaken for 1/0).
const gzdColumnLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ" // 24 letters, columns repeat every 3 zones
const gzdRowLetters = "ABCDEFGHJKLMNPQRSTUV"        // 20 letters, rows repeat every 2,000,000m

// latBandNorthing maps each latitude band letter to its southern-edge approximate northing
// (metres, northern hemisphere) — the standard MGRS band table (each band is 8 degrees tall,
// except X which is 12). Used to resolve the 2,000,000m northing ambiguity the row letter alone
// leaves (the row letter cycle repeats every 2,000,000m; the band narrows it to the right cycle).
var latBandLetters = "CDEFGHJKLMNPQRSTUVWX"

// ParseMGRS parses a compact or spaced alphanumeric MGRS grid reference out of text and decodes
// it to WGS-84 lat/lon. ok is false for anything this package cannot confidently decode — UPS
// polar zones (bands A/B/Y/Z) are out of scope (phase-4 brief's own test area is nowhere near
// them) and are refused rather than approximated.
func ParseMGRS(text string) (lat, lon float64, ok bool) {
	m := mgrsRe.FindStringSubmatch(text)
	if m == nil {
		return 0, 0, false
	}
	zone, err := strconv.Atoi(m[1])
	if err != nil || zone < 1 || zone > 60 {
		return 0, 0, false
	}
	band := strings.ToUpper(m[2])[0]
	colLetter := strings.ToUpper(m[3])[0]
	rowLetter := strings.ToUpper(m[4])[0]

	var eastDigits, northDigits string
	if m[6] != "" {
		// Spaced form ("48251 11932"): the two halves are already split by whitespace and must
		// be equal length (the whole point of MGRS precision is symmetric easting/northing).
		if len(m[5]) != len(m[6]) {
			return 0, 0, false
		}
		eastDigits, northDigits = m[5], m[6]
	} else {
		// Compact form ("4825111932"): split the single run evenly in half.
		if len(m[5])%2 != 0 {
			return 0, 0, false
		}
		half := len(m[5]) / 2
		eastDigits, northDigits = m[5][:half], m[5][half:]
	}
	eastVal, err1 := strconv.Atoi(eastDigits)
	northVal, err2 := strconv.Atoi(northDigits)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	scale := math.Pow(10, float64(5-len(eastDigits)))
	eastingInSquare := float64(eastVal) * scale
	northingInSquare := float64(northVal) * scale

	colIdx := strings.IndexByte(gzdColumnLetters, colLetter)
	rowIdx := strings.IndexByte(gzdRowLetters, rowLetter)
	if colIdx < 0 || rowIdx < 0 || !strings.Contains(latBandLetters, string(band)) {
		return 0, 0, false
	}

	// 100km column false easting: the column letter alphabet restarts every 3 zones, 8 letters
	// per zone's usable span (100km squares 1-8 within the zone, false easting 100,000-800,000m
	// around the zone's central meridian at false easting 500,000m).
	zoneSet := (zone - 1) % 3
	colStart := [3]int{0, 8, 16}[zoneSet] // 'A'/'J'/'S' sets, 0-indexed into gzdColumnLetters
	colInZone := colIdx - colStart
	if colInZone < 0 {
		colInZone += 24
	}
	easting := float64(colInZone+1)*100000 + eastingInSquare

	// Row letter false northing: the row alphabet (20 letters) repeats every 2,000,000m, with an
	// offset that alternates by zone parity (odd zones start the cycle at 'A', even zones at 'F'
	// — the standard MGRS row-letter staggering so adjacent zones' squares do not align).
	rowStart := 0
	if zone%2 == 0 {
		rowStart = 5 // 'F'
	}
	rowInCycle := rowIdx - rowStart
	if rowInCycle < 0 {
		rowInCycle += 20
	}
	northingInCycle := float64(rowInCycle)*100000 + northingInSquare

	// Resolve the 2,000,000m row-letter cycle ambiguity: try each plausible multiple of
	// 2,000,000m added to northingInCycle, INVERT it to a latitude with the real UTM transform,
	// and keep the candidate whose resulting latitude actually falls inside this band's known
	// 8-degree span (12 for X) — robust against the band table being only approximately linear
	// in northing, unlike a direct northing estimate would be.
	bandLo, bandHi := mgrsBandRange(band)
	northern := band >= 'N'
	var latVal, lonVal float64
	found := false
	for k := range 6 {
		candidate := northingInCycle + float64(k)*2000000
		lat, lon, ok := utmToLatLon(zone, easting, candidate, northern)
		if !ok {
			continue
		}
		if lat >= bandLo-0.5 && lat <= bandHi+0.5 {
			latVal, lonVal, found = lat, lon, true
			break
		}
	}
	if !found {
		return 0, 0, false
	}
	return latVal, lonVal, true
}

// mgrsBandRange returns band's approximate latitude span in degrees — the standard MGRS table:
// bands C-W are each 8 degrees starting at -80, and the final band X is 12 degrees (72-84) so
// the whole UTM-valid range (-80 to 84) is covered without a narrow sliver band at the pole.
func mgrsBandRange(band byte) (lo, hi float64) {
	idx := strings.IndexByte(latBandLetters, band)
	lo = -80 + float64(idx)*8
	if band == 'X' {
		return lo, 84
	}
	return lo, lo + 8
}

// utmToLatLon is the standard WGS-84 ellipsoidal inverse transverse Mercator (Snyder's series
// formulas, the same ones proj4/GeographicLib implementations use) — northern is false for the
// southern hemisphere, which adds the 10,000,000m false northing back out.
func utmToLatLon(zone int, easting, northing float64, northern bool) (lat, lon float64, ok bool) {
	const a = 6378137.0         // WGS-84 semi-major axis, metres
	const f = 1 / 298.257223563 // WGS-84 flattening
	const k0 = 0.9996           // UTM scale factor
	e2 := f * (2 - f)           // first eccentricity squared
	ePrime2 := e2 / (1 - e2)    // second eccentricity squared
	e1 := (1 - math.Sqrt(1-e2)) / (1 + math.Sqrt(1-e2))

	if !northern {
		northing -= 10000000
	}
	x := easting - 500000
	y := northing

	m := y / k0
	mu := m / (a * (1 - e2/4 - 3*e2*e2/64 - 5*e2*e2*e2/256))

	phi1 := mu + (3*e1/2-27*e1*e1*e1/32)*math.Sin(2*mu) +
		(21*e1*e1/16-55*e1*e1*e1*e1/32)*math.Sin(4*mu) +
		(151*e1*e1*e1/96)*math.Sin(6*mu) +
		(1097*e1*e1*e1*e1/512)*math.Sin(8*mu)

	sinPhi1, cosPhi1 := math.Sin(phi1), math.Cos(phi1)
	tanPhi1 := sinPhi1 / cosPhi1

	n1 := a / math.Sqrt(1-e2*sinPhi1*sinPhi1)
	t1 := tanPhi1 * tanPhi1
	c1 := ePrime2 * cosPhi1 * cosPhi1
	r1 := a * (1 - e2) / math.Pow(1-e2*sinPhi1*sinPhi1, 1.5)
	d := x / (n1 * k0)

	latRad := phi1 - (n1*tanPhi1/r1)*(d*d/2-
		(5+3*t1+10*c1-4*c1*c1-9*ePrime2)*d*d*d*d/24+
		(61+90*t1+298*c1+45*t1*t1-252*ePrime2-3*c1*c1)*d*d*d*d*d*d/720)

	lonOriginRad := deg2radMGRS(float64(zone)*6 - 183)
	lonRad := lonOriginRad + (d-
		(1+2*t1+c1)*d*d*d/6+
		(5-2*c1+28*t1-3*c1*c1+8*ePrime2+24*t1*t1)*d*d*d*d*d/120)/cosPhi1

	return rad2degMGRS(latRad), rad2degMGRS(lonRad), true
}

func deg2radMGRS(d float64) float64 { return d * math.Pi / 180 }
func rad2degMGRS(r float64) float64 { return r * 180 / math.Pi }
