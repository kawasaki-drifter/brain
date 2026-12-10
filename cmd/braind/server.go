package main

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"time"

	"brain/internal/door/kafka"
	"brain/internal/door/mumble"
	"brain/internal/door/tak"
	"brain/internal/obs"
	"brain/internal/voice"
)

//go:embed webmap/*
var webmapFS embed.FS

type server struct {
	mux        *http.ServeMux
	store      *obs.Store
	takDoor    *tak.Door
	kafkaDoor  *kafka.Door
	mumbleDoor *mumble.Door
	roster     *voice.Roster
}

func newServer(store *obs.Store, takDoor *tak.Door, kafkaDoor *kafka.Door, mumbleDoor *mumble.Door, roster *voice.Roster) http.Handler {
	s := &server{mux: http.NewServeMux(), store: store, takDoor: takDoor, kafkaDoor: kafkaDoor, mumbleDoor: mumbleDoor, roster: roster}
	s.mux.HandleFunc("/v1/status", s.handleStatus)
	s.mux.HandleFunc("/v1/tracks", s.handleTracks)
	s.mux.HandleFunc("/v1/voice", s.handleVoice)
	s.mux.Handle("/", http.FileServer(http.FS(mustSub(webmapFS, "webmap"))))
	return s.mux
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// statusDoor is the §8 counter block: connected/stale, events in, rejected (with last
// rejection), and — TAK only — bytes sent to the server (G-OBS-5's measured zero).
type statusDoor struct {
	Connected         bool   `json:"connected"`
	Stale             bool   `json:"stale,omitempty"`
	EventsIn          int64  `json:"events_in"`
	Rejected          int64  `json:"rejected"`
	LastRejection     string `json:"last_rejection,omitempty"`
	BytesSentToServer *int64 `json:"bytes_sent_to_server,omitempty"`
	LagSeconds        *int64 `json:"lag_seconds,omitempty"`
}

type statusResponse struct {
	TAKStream      *statusDoor                  `json:"tak_stream,omitempty"`
	TAKMulticast   *statusDoor                  `json:"tak_multicast,omitempty"`
	Kafka          *statusDoor                  `json:"kafka,omitempty"`
	Mumble         map[string]*statusMumble     `json:"mumble,omitempty"`
	RejectedByLane map[string]obs.RejectedStats `json:"rejected_by_lane"`
}

// statusMumble is the per-channel voice-door counter block. AudioBytesSent is the one that
// must read 0 for the life of the process (G-VOX-3) — shown here, not just asserted by the gate,
// so the live demo can be watched making the same claim the gate checks.
type statusMumble struct {
	Connected      bool   `json:"connected"`
	EventsIn       int64  `json:"events_in"`
	Rejected       int64  `json:"rejected"`
	LastRejection  string `json:"last_rejection,omitempty"`
	HandshakeBytes int64  `json:"handshake_bytes"`
	ProtocolBytes  int64  `json:"protocol_bytes"`
	AudioBytesSent int64  `json:"audio_bytes_sent"`
}

func (s *server) handleStatus(w http.ResponseWriter, r *http.Request) {
	resp := statusResponse{RejectedByLane: map[string]obs.RejectedStats{}}
	for lane, st := range s.store.Rejected() {
		resp.RejectedByLane[string(lane)] = st
	}
	if s.takDoor != nil {
		st := s.takDoor.Stats
		sent := st.BytesSent.Load()
		var lastRej string
		if p := st.LastRejection.Load(); p != nil {
			lastRej = *p
		}
		resp.TAKStream = &statusDoor{
			Connected:         st.StreamConnected.Load(),
			Stale:             st.StreamStale(time.Now(), 60*time.Second),
			EventsIn:          st.EventsIn.Load(),
			Rejected:          st.Rejected.Load(),
			LastRejection:     lastRej,
			BytesSentToServer: &sent,
		}
		resp.TAKMulticast = &statusDoor{
			Connected: st.MulticastListening.Load(),
		}
	}
	if s.kafkaDoor != nil {
		st := s.kafkaDoor.Stats
		var lastRej string
		if p := st.LastRejection.Load(); p != nil {
			lastRej = *p
		}
		lag := st.LagSeconds.Load()
		resp.Kafka = &statusDoor{
			Connected:     st.Connected.Load(),
			EventsIn:      st.EventsIn.Load(),
			Rejected:      st.Rejected.Load(),
			LastRejection: lastRej,
			LagSeconds:    &lag,
		}
	}
	if s.mumbleDoor != nil {
		resp.Mumble = map[string]*statusMumble{}
		for channel, st := range s.mumbleDoor.PerChannelStats {
			var lastRej string
			if p := st.LastRejection.Load(); p != nil {
				lastRej = *p
			}
			resp.Mumble[channel] = &statusMumble{
				Connected:      st.Connected.Load(),
				EventsIn:       st.EventsIn.Load(),
				Rejected:       st.Rejected.Load(),
				LastRejection:  lastRej,
				HandshakeBytes: st.HandshakeBytes.Load(),
				ProtocolBytes:  st.ProtocolBytes.Load(),
				AudioBytesSent: st.AudioBytesSent.Load(),
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// track is the newest-position-per-UID shape the map page polls.
type track struct {
	UID      string       `json:"uid"`
	Callsign string       `json:"callsign,omitempty"`
	Door     string       `json:"door"`
	Lat      float64      `json:"lat"`
	Lon      float64      `json:"lon"`
	Time     string       `json:"time"`
	Trail    [][2]float64 `json:"trail"`
}

func (s *server) handleTracks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	byUID := map[string]*track{}
	var order []string
	for _, o := range all {
		if o.Lane != obs.LaneCoT || o.Position == nil {
			continue
		}
		var payload obs.CoTPayload
		json.Unmarshal(o.Payload, &payload)
		t := byUID[payload.UID]
		if t == nil {
			t = &track{UID: payload.UID, Callsign: payload.Callsign, Door: string(o.Door)}
			byUID[payload.UID] = t
			order = append(order, payload.UID)
		}
		t.Door = string(o.Door)
		t.Callsign = payload.Callsign
		t.Lat, t.Lon = o.Position.Lat, o.Position.Lon
		if o.TSource != nil {
			t.Time = o.TSource.Format(time.RFC3339)
		}
		t.Trail = append(t.Trail, [2]float64{o.Position.Lat, o.Position.Lon})
	}

	out := make([]*track, 0, len(order))
	for _, uid := range order {
		out = append(out, byUID[uid])
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

// voiceEntry is one transcript, shaped for the map page (brief item 7): a pin position when a
// cited grid resolves to real coordinates, or a speech marker at the speaker's last known CoT
// position when it does not — never an invented position for a grid brain cannot place (see
// internal/voice.ParseLatLon's doc comment).
type voiceEntry struct {
	EvidenceID     string       `json:"evidence_id"`
	Channel        string       `json:"channel"`
	MumbleUser     string       `json:"mumble_user"`
	Callsign       string       `json:"callsign,omitempty"`
	Start          string       `json:"start"`
	Text           string       `json:"text"`
	Entities       []obs.Entity `json:"entities"`
	Lat            *float64     `json:"lat,omitempty"`
	Lon            *float64     `json:"lon,omitempty"`
	PositionSource string       `json:"position_source,omitempty"` // "grid" | "last_cot" | ""
}

func (s *server) handleVoice(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	voiceByID := map[string]obs.VoicePayload{}
	lastCoTPos := map[string]obs.Position{} // by CoT UID
	var entries []voiceEntry

	for _, o := range all {
		if o.Lane == obs.LaneVoice {
			var p obs.VoicePayload
			if json.Unmarshal(o.Payload, &p) == nil {
				voiceByID[o.EvidenceID] = p
			}
		}
		if o.Lane == obs.LaneCoT && o.Position != nil {
			var p obs.CoTPayload
			if json.Unmarshal(o.Payload, &p) == nil && p.UID != "" {
				lastCoTPos[p.UID] = *o.Position
			}
		}
	}

	for _, o := range all {
		if o.Lane != obs.LaneTranscript {
			continue
		}
		var p obs.TranscriptPayload
		if json.Unmarshal(o.Payload, &p) != nil {
			continue
		}
		vp, ok := voiceByID[p.VoiceObs]
		if !ok {
			continue
		}
		entry := voiceEntry{
			EvidenceID: o.EvidenceID,
			Channel:    vp.Net,
			MumbleUser: vp.Speaker.MumbleUser,
			Start:      vp.Start.Format(time.RFC3339),
			Text:       p.Text,
			Entities:   p.Entities,
		}
		if s.roster != nil {
			entry.Callsign = s.roster.CallsignFor(vp.Speaker.MumbleUser)
		}

		for _, e := range p.Entities {
			if e.Kind != obs.EntityGrid {
				continue
			}
			if lat, lon, ok := voice.ParseLatLon(e.Text); ok {
				entry.Lat, entry.Lon = &lat, &lon
				entry.PositionSource = "grid"
				break
			}
		}
		if entry.Lat == nil && s.roster != nil {
			if uid := s.roster.CoTUIDFor(vp.Speaker.MumbleUser); uid != "" {
				if pos, ok := lastCoTPos[uid]; ok {
					lat, lon := pos.Lat, pos.Lon
					entry.Lat, entry.Lon = &lat, &lon
					entry.PositionSource = "last_cot"
				}
			}
		}
		entries = append(entries, entry)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}
