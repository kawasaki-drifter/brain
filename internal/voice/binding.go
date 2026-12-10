package voice

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"brain/internal/obs"
)

// Binding is one entry of the operator's Mumble-user -> callsign -> CoT-UID mapping (phase-3
// brief item 5), read from config at op start.
type Binding struct {
	MumbleUser string `json:"mumble_user"`
	Callsign   string `json:"callsign"`
	CoTUID     string `json:"cot_uid"`
}

// Roster is the whole speaker binding, as configured.
type Roster struct {
	Bindings []Binding `json:"bindings"`
}

// LoadRoster reads the roster from a JSON config file. A missing file is not an error — an
// unconfigured roster means every transcript speaker is recorded by its raw Mumble username
// only, honestly unbound rather than guessed.
func LoadRoster(path string) (*Roster, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &Roster{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("voice: reading roster %q: %w", path, err)
	}
	var r Roster
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("voice: roster %q is not JSON: %w", path, err)
	}
	return &r, nil
}

// Callsigns returns every bound callsign, for entity.go's roster-only extraction.
func (r *Roster) Callsigns() []string {
	out := make([]string, 0, len(r.Bindings))
	for _, b := range r.Bindings {
		if b.Callsign != "" {
			out = append(out, b.Callsign)
		}
	}
	return out
}

// CallsignFor returns the bound callsign for a Mumble username, "" if unbound.
func (r *Roster) CallsignFor(mumbleUser string) string {
	for _, b := range r.Bindings {
		if b.MumbleUser == mumbleUser {
			return b.Callsign
		}
	}
	return ""
}

// CoTUIDFor returns the bound CoT UID for a Mumble username, "" if unbound — used to place a
// speech marker at that callsign's last known CoT position (map UI, brief item 7).
func (r *Roster) CoTUIDFor(mumbleUser string) string {
	for _, b := range r.Bindings {
		if b.MumbleUser == mumbleUser {
			return b.CoTUID
		}
	}
	return ""
}

// ToObservations records the binding itself as an observation (design doc §3: "A
// speaker-to-callsign binding ... is itself an observation in lane cot with producer.kind =
// rule and the operator's mapping as its source, so a transcript's speaker is cited, not
// assumed"). One observation per binding entry, each shaped as an ordinary cot-lane payload
// (uid/type/how satisfy ValidateCoTPayload) whose remarks text IS the mapping — Door is
// DoorConfig, not DoorMumble or DoorTAK, because the source is the operator's config file, not
// either wire (recorded as a deliberate Door-value extension in obs/model.go).
func (r *Roster) ToObservations(opStart time.Time) []obs.Input {
	out := make([]obs.Input, 0, len(r.Bindings))
	for _, b := range r.Bindings {
		payload := obs.CoTPayload{
			UID:      b.CoTUID,
			Type:     "b-m-r", // bits: rule-derived binding marker — invented, never routed to any TAK display
			How:      "rule",
			Callsign: b.Callsign,
			Remarks:  fmt.Sprintf("speaker binding: mumble_user=%s -> callsign=%s -> cot_uid=%s", b.MumbleUser, b.Callsign, b.CoTUID),
		}
		raw, _ := json.Marshal(payload)
		tSource := opStart
		out = append(out, obs.Input{
			Lane:       obs.LaneCoT,
			Door:       obs.DoorConfig,
			Source:     obs.Source{Kind: "config", Name: "speaker-binding"},
			TSource:    &tSource,
			Producer:   obs.Producer{Kind: "rule", RuleID: "speaker-binding"},
			EvidenceID: obs.EvidenceIDForCoT(b.CoTUID, opStart),
			Payload:    raw,
		})
	}
	return out
}
