// Package tak is brain's TAK door: a receive-only TLS streaming client and a receive-only mesh
// multicast listener, both decoding Cursor-on-Target XML into obs.Input{Lane: obs.LaneCoT}
// (docs/01-ARCHITECTURE.md §4, phase-2 brief item 3).
package tak

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"

	"brain/internal/obs"
)

// cotEvent is the wire shape of a CoT <event>. detail is kept as raw inner XML text (§3: "raw
// detail kept as text") rather than modelled field by field — brain does not try to be an ATAK.
type cotEvent struct {
	XMLName xml.Name  `xml:"event"`
	UID     string    `xml:"uid,attr"`
	Type    string    `xml:"type,attr"`
	How     string    `xml:"how,attr"`
	Time    string    `xml:"time,attr"`
	Start   string    `xml:"start,attr"`
	Stale   string    `xml:"stale,attr"`
	Point   cotPoint  `xml:"point"`
	Detail  cotDetail `xml:"detail"`
}

type cotPoint struct {
	Lat float64 `xml:"lat,attr"`
	Lon float64 `xml:"lon,attr"`
	HAE float64 `xml:"hae,attr"`
	CE  float64 `xml:"ce,attr"`
	LE  float64 `xml:"le,attr"`
}

type cotDetail struct {
	Inner    string       `xml:",innerxml"`
	Contact  *cotContact  `xml:"contact"`
	Group    *cotGroup    `xml:"__group"`
	Remarks  string       `xml:"remarks"`
	Link     []cotLink    `xml:"link"`
}

type cotContact struct {
	Callsign string `xml:"callsign,attr"`
}
type cotGroup struct {
	Name string `xml:"name,attr"`
}
type cotLink struct {
	UID string `xml:"uid,attr"`
}

// ErrMalformed wraps every CoT parse/shape failure; callers count it as a rejection (brief item
// 3: "malformed events rejected and counted"), never repair it.
type ErrMalformed struct{ Reason string }

func (e *ErrMalformed) Error() string { return "tak: malformed CoT event: " + e.Reason }

// ParseCoT decodes one CoT <event>...</event> document into a store Input. door identifies which
// receive-only path it arrived on (tls stream vs multicast) for Source.Kind; sourceName is the
// server host:port or multicast group.
func ParseCoT(raw []byte, sourceKind, sourceName string) (obs.Input, error) {
	var ev cotEvent
	if err := xml.Unmarshal(raw, &ev); err != nil {
		return obs.Input{}, &ErrMalformed{Reason: err.Error()}
	}
	if ev.UID == "" || ev.Type == "" || ev.How == "" {
		return obs.Input{}, &ErrMalformed{Reason: "missing uid/type/how"}
	}
	tSource, err := parseCoTTime(ev.Time)
	if err != nil {
		return obs.Input{}, &ErrMalformed{Reason: fmt.Sprintf("bad time %q: %v", ev.Time, err)}
	}

	payload := obs.CoTPayload{
		UID:   ev.UID,
		Type:  ev.Type,
		How:   ev.How,
		Stale: ev.Stale,
	}
	if ev.Detail.Contact != nil {
		payload.Callsign = ev.Detail.Contact.Callsign
	}
	if ev.Detail.Group != nil {
		payload.Group = ev.Detail.Group.Name
	}
	payload.Remarks = ev.Detail.Remarks
	for _, l := range ev.Detail.Link {
		if l.UID != "" {
			payload.Links = append(payload.Links, l.UID)
		}
	}
	payload.Detail = strings.TrimSpace(ev.Detail.Inner)

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return obs.Input{}, &ErrMalformed{Reason: err.Error()}
	}

	var pos *obs.Position
	if ev.Point.Lat != 0 || ev.Point.Lon != 0 {
		pos = &obs.Position{Lat: ev.Point.Lat, Lon: ev.Point.Lon, HAE: ev.Point.HAE, CE: ev.Point.CE, LE: ev.Point.LE}
	}

	return obs.Input{
		Lane:       obs.LaneCoT,
		Door:       obs.DoorTAK,
		Source:     obs.Source{Kind: sourceKind, Name: sourceName},
		TSource:    &tSource,
		Position:   pos,
		Producer:   obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForCoT(ev.UID, tSource),
		Payload:    payloadJSON,
	}, nil
}

// parseCoTTime parses CoT's W3C-DTF timestamp. t_source is NEVER filled from t_receipt (G-OBS-4):
// an event with no parseable time attribute is rejected (ErrMalformed), not defaulted to now().
func parseCoTTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, fmt.Errorf("empty")
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02T15:04:05.000Z", s); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02T15:04:05Z", s); err == nil {
		return t, nil
	}
	// Last resort: a bare epoch-seconds string, which some mesh SA emitters use.
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(n, 0).UTC(), nil
	}
	return time.Time{}, fmt.Errorf("unrecognized format")
}
