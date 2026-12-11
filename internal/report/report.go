// Package report shapes brain's in-flight products — SITREP, SPOTREP/SALUTE and a post-op
// timeline — from templates in internal/report/templates (phase-6 brief item 4). A template
// SHAPES a report; it never SOURCES one (CLAUDE.md superConductor lesson 3): every section's
// filled text comes from internal/analyst's claim → check → cited-or-UNKNOWN pipeline, and this
// package's own boilerplate (headers, the generated-at line) is applied strictly AFTER that, so
// there is no path by which the template's own words could be mistaken for cited evidence
// (G-ANA-9).
package report

import (
	"embed"
	"fmt"
	"maps"
	"strings"
	"text/template"
	"time"
)

//go:embed templates/*.md
var templatesFS embed.FS

// Kind is the closed set of report products this phase builds.
type Kind string

const (
	SITREP   Kind = "sitrep"
	SPOTREP  Kind = "spotrep" // SALUTE shape
	Timeline Kind = "timeline"
)

// SectionSpec is one named slot a template defines: Field is the template placeholder name,
// Label is what a human reads as the section heading (used in logs/BUILD-REPORT.md, not baked
// into the template text a second time), and Question is the sub-question internal/analyst
// drafts claims against to fill it — never evidence itself, just a prompt.
type SectionSpec struct {
	Field    string
	Label    string
	Question string
}

// Sections returns the closed, ordered section list for kind. A section with no supported claim
// is rendered as UNKNOWN by the caller (internal/analyst/report.go) — the template has no
// "optional" sections, every one of these names a slot the rendered document will show, filled
// or honestly UNKNOWN (brief item 4: "a section with no supported claim says UNKNOWN").
func Sections(kind Kind) ([]SectionSpec, error) {
	switch kind {
	case SITREP:
		return []SectionSpec{
			{"Situation", "Situation", "Summarise the current tactical situation: where is the operation and what is happening."},
			{"FriendlyForces", "Friendly Forces", "What friendly callsigns have reported their position or status, and where/when."},
			{"Contacts", "Enemy / Contacts", "What contacts, vehicles or persons of interest have been reported or detected, and where. Do not state a clock time or date — the system records each claim's own time automatically; describe only what and where in words."},
			{"VehiclesOccupancy", "Vehicles & Occupancy", "For every reported or detected vehicle, how many personnel are currently ABOARD or INSIDE it right now — not nearby, not dismounted, not escorting it on foot. Only answer if a cited observation states a count of personnel actually inside the vehicle at the time reported; otherwise there is nothing to say. A report that personnel DISMOUNTED a vehicle is NOT itself a statement of how many (including zero) are now aboard or inside it — do not conclude 'no personnel aboard' or any other occupancy count from a dismount report alone; that is an inference, not something the evidence states. If nothing explicitly states an in-vehicle personnel count, say nothing."},
			{"Comms", "Communications / Net Status", "What is the status of the voice net and any video/sensor feeds — silent, stale, or active."},
		}, nil
	case SPOTREP:
		return []SectionSpec{
			{"Size", "Size", "What size (number of personnel, vehicles or units) has been reported or detected."},
			{"Activity", "Activity", "What activity has been reported or detected."},
			{"Location", "Location", "What location (grid, coordinates or named place) has been reported or detected."},
			{"Unit", "Unit", "What unit or callsign is associated with the report."},
			{"Time", "Time", "When was the activity observed or reported."},
			{"Equipment", "Equipment", "What equipment has been reported or detected."},
		}, nil
	case Timeline:
		return []SectionSpec{
			{"Events", "Timeline", "List every reported event, contact, or significant change during this operation, each with its own time."},
		}, nil
	}
	return nil, fmt.Errorf("report: unknown kind %q", kind)
}

func templateFile(kind Kind) (string, error) {
	switch kind {
	case SITREP:
		return "templates/sitrep.md", nil
	case SPOTREP:
		return "templates/spotrep.md", nil
	case Timeline:
		return "templates/timeline.md", nil
	}
	return "", fmt.Errorf("report: unknown kind %q", kind)
}

// Render fills kind's template with one already-rendered block of text per section (filled,
// keyed by SectionSpec.Field — internal/analyst/report.go builds these strings from checked
// Lines/UNKNOWN markers BEFORE calling Render, so by the time this function runs every byte of
// section content has already passed internal/fuse.EvidenceCheck or been named UNKNOWN). missionID
// and now are the only other values substituted; neither is evidence, both are plain metadata.
func Render(kind Kind, missionID string, now time.Time, filled map[string]string) (string, error) {
	path, err := templateFile(kind)
	if err != nil {
		return "", err
	}
	raw, err := templatesFS.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("report: reading template %q: %w", path, err)
	}
	tmpl, err := template.New(path).Parse(string(raw))
	if err != nil {
		return "", fmt.Errorf("report: parsing template %q: %w", path, err)
	}

	data := make(map[string]string, len(filled)+2)
	maps.Copy(data, filled)
	data["MissionID"] = missionID
	data["Now"] = now.UTC().Format(time.RFC3339)

	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("report: executing template %q: %w", path, err)
	}
	return b.String(), nil
}
