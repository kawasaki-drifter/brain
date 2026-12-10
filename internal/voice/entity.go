// Package voice turns a received internal/door/mumble.VoiceSegment into cited brain
// observations: the ASR transcript (asr.go), the speaker binding rule (binding.go), and the
// deterministic entity extraction and evidence-ID assembly in this file and transcript.go.
//
// Entity extraction is deterministic and model-free (phase-3 brief item 6): regular expressions
// over the ASR's own text, never a second model's guess. "None invented" (gate G-VOX-2) is a
// property of this approach by construction — a regex either matches literal substring bytes
// that are already in Text, or it does not match at all; there is no step that could produce an
// entity whose text does not appear verbatim in the transcript.
package voice

import (
	"regexp"
	"sort"
	"strings"

	"brain/internal/obs"
)

// gridNumericRe matches a spoken numeric grid callout: the word "grid" followed by a run of
// 4-10 digits (brain's own synthetic net uses 6-digit callouts; the range is generous because
// real MGRS easting/northing precision varies 4-10 digits). Only the digit run is captured as
// the entity text — "grid" itself is cue, not content.
var gridNumericRe = regexp.MustCompile(`(?i)\bgrid\s+(\d{4,10})\b`)

// gridLatLonRe matches a spoken decimal lat/long pair with compass suffixes, e.g.
// "51.005 North, 1.812 West" (whisper.cpp reliably renders spoken decimal degrees this way —
// confirmed empirically while building this package, see BUILD-REPORT.md).
var gridLatLonRe = regexp.MustCompile(`(?i)\d{1,3}\.\d+\s*(?:degrees\s+)?(?:North|South)\b[^0-9]{0,24}\d{1,3}\.\d+\s*(?:degrees\s+)?(?:East|West)\b`)

// countWordRe matches spelled-out small numbers standing alone as a quantity word. Brain's
// synthetic net always spells counts out ("two vehicles") and spells callsign numbers as digits
// ("Alpha 1"), so this and the roster-callsign match (below) never compete for the same span.
var countWordRe = regexp.MustCompile(`(?i)\b(one|two|three|four|five|six|seven|eight|nine|ten)\b`)

// DefaultEquipmentWords is the closed word list (brief item 6) deterministic extraction checks
// against. Deliberately plain, common nouns rather than jargon/abbreviations (e.g. "personnel"
// not "pax") — chosen because whisper.cpp renders them reliably, and a word the ASR itself
// garbles can never be "extracted, not invented" no matter how the extractor is written.
var DefaultEquipmentWords = []string{
	"rifle", "rifles", "pickup", "pickups", "truck", "trucks", "vehicle", "vehicles",
	"radio", "radios", "weapon", "weapons", "technical", "technicals",
}

// Extract runs every deterministic extractor over text and returns every entity found, sorted
// by character position. roster is the bound speaker callsigns (binding.go) — callsigns are
// extracted ONLY from that roster, never guessed, so a transcript cannot cite a callsign that
// was not part of the operator's own binding.
func Extract(text string, roster []string, equipmentWords []string) []obs.Entity {
	var entities []obs.Entity

	for _, m := range gridNumericRe.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[2], m[3] // capture group 1: the digit run
		entities = append(entities, obs.Entity{Kind: obs.EntityGrid, Text: text[start:end], CharSpan: [2]int{start, end}})
	}
	for _, m := range gridLatLonRe.FindAllStringIndex(text, -1) {
		entities = append(entities, obs.Entity{Kind: obs.EntityGrid, Text: text[m[0]:m[1]], CharSpan: [2]int{m[0], m[1]}})
	}
	for _, m := range mgrsRe.FindAllStringIndex(text, -1) {
		entities = append(entities, obs.Entity{Kind: obs.EntityGrid, Text: text[m[0]:m[1]], CharSpan: [2]int{m[0], m[1]}})
	}
	for _, m := range countWordRe.FindAllStringIndex(text, -1) {
		entities = append(entities, obs.Entity{Kind: obs.EntityCount, Text: text[m[0]:m[1]], CharSpan: [2]int{m[0], m[1]}})
	}
	for _, cs := range roster {
		re := callsignRegexp(cs)
		for _, m := range re.FindAllStringIndex(text, -1) {
			entities = append(entities, obs.Entity{Kind: obs.EntityCallsign, Text: text[m[0]:m[1]], CharSpan: [2]int{m[0], m[1]}})
		}
	}
	words := equipmentWords
	if words == nil {
		words = DefaultEquipmentWords
	}
	for _, w := range words {
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w) + `\b`)
		for _, m := range re.FindAllStringIndex(text, -1) {
			entities = append(entities, obs.Entity{Kind: obs.EntityEquipment, Text: text[m[0]:m[1]], CharSpan: [2]int{m[0], m[1]}})
		}
	}

	sort.Slice(entities, func(i, j int) bool { return entities[i].CharSpan[0] < entities[j].CharSpan[0] })
	return entities
}

// callsignRegexp builds a whole-word, whitespace-flexible matcher for a roster callsign like
// "Alpha 1" — case-insensitive (ASR capitalization varies) and tolerant of single/no space
// between the word and number (whisper.cpp has rendered both "Alpha 1" and "Alpha1" across
// takes while building this package).
func callsignRegexp(callsign string) *regexp.Regexp {
	parts := strings.Fields(callsign)
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = regexp.QuoteMeta(p)
	}
	pattern := `(?i)\b` + strings.Join(quoted, `\s*`) + `\b`
	return regexp.MustCompile(pattern)
}
