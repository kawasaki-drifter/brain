package main

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"time"

	"brain/internal/door/kafka"
	"brain/internal/door/tak"
	"brain/internal/obs"
)

//go:embed webmap/*
var webmapFS embed.FS

type server struct {
	mux       *http.ServeMux
	store     *obs.Store
	takDoor   *tak.Door
	kafkaDoor *kafka.Door
}

func newServer(store *obs.Store, takDoor *tak.Door, kafkaDoor *kafka.Door) http.Handler {
	s := &server{mux: http.NewServeMux(), store: store, takDoor: takDoor, kafkaDoor: kafkaDoor}
	s.mux.HandleFunc("/v1/status", s.handleStatus)
	s.mux.HandleFunc("/v1/tracks", s.handleTracks)
	s.mux.Handle("/", http.FileServer(http.FS(mustSub(webmapFS, "webmap"))))
	return s.mux
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// statusDoor is the §8 counter block: connected/stale, events in, rejected (with last
// rejection), and — TAK only — bytes sent to the server (G-OBS-5's measured zero).
type statusDoor struct {
	Connected      bool    `json:"connected"`
	Stale          bool    `json:"stale,omitempty"`
	EventsIn       int64   `json:"events_in"`
	Rejected       int64   `json:"rejected"`
	LastRejection  string  `json:"last_rejection,omitempty"`
	BytesSentToServer *int64 `json:"bytes_sent_to_server,omitempty"`
	LagSeconds     *int64  `json:"lag_seconds,omitempty"`
}

type statusResponse struct {
	TAKStream     *statusDoor          `json:"tak_stream,omitempty"`
	TAKMulticast  *statusDoor          `json:"tak_multicast,omitempty"`
	Kafka         *statusDoor          `json:"kafka,omitempty"`
	RejectedByLane map[string]obs.RejectedStats `json:"rejected_by_lane"`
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// track is the newest-position-per-UID shape the map page polls.
type track struct {
	UID      string      `json:"uid"`
	Callsign string      `json:"callsign,omitempty"`
	Door     string      `json:"door"`
	Lat      float64     `json:"lat"`
	Lon      float64     `json:"lon"`
	Time     string      `json:"time"`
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
