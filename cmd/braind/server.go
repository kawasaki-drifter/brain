package main

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"time"

	"brain/core/artefact"
	"brain/internal/analyst"
	"brain/internal/door/kafka"
	"brain/internal/door/mumble"
	"brain/internal/door/tak"
	"brain/internal/door/video"
	"brain/internal/obs"
	"brain/internal/report"
	"brain/internal/voice"
	"brain/services/inference"
)

//go:embed webmap/*
var webmapFS embed.FS

// analystServerConfig is everything handleAsk/handleReport need beyond the store (brief items
// 2/3/4): the client itself (nil disables both endpoints), the mission id stamped on a rendered
// report, the roster callsigns and named areas retrieve.go's deterministic term matching uses,
// and the retrieval bound (brief item 2: "bound the context; record the bound" —
// ops/phase-6/BUILD-REPORT.md cites this exact value).
type analystServerConfig struct {
	Client         *analyst.Client
	MissionID      string
	Roster         []string
	Areas          []string
	RetrievalBound analyst.RetrievalBound
	// AskTimeout/ReportTimeout bound handleAsk/handleReport's own ctx deadline (Config.Analyst's
	// own doc comment explains the headroom-above-target reasoning). Zero falls back to a safe
	// default (90s/240s) so a caller that forgets to set these — a gate test constructing this
	// struct directly, for instance — still gets a sane ceiling rather than an unbounded call.
	AskTimeout    time.Duration
	ReportTimeout time.Duration
}

// systemServerConfig is everything the System and Provision surfaces need beyond the store
// (phase-7 brief item 1): where to read the signed loadout from (the magazine), the DEK custody
// mode this process booted with (internal/sealkey.Source.Mode(), captured once at boot since the
// key source itself is closed well before the HTTP server would ever see a request), the op-start
// settings the operator set (mission id, fused areas, configured doors/streams) and the Ollama
// endpoint(s) actually wired up so a live reachability probe asks the right address.
type systemServerConfig struct {
	LoadoutPath     string
	CustodyMode     string
	MissionID       string
	Areas           []AreaConfig
	VideoStreams    []VideoStreamConfig
	OllamaEndpoints []string // deduplicated; "" entries skipped
}

// AreaConfig is a named area's shape for the Provision surface — the same three fields
// cfg.Fuse.Areas already carries, named so server.go does not need to import the anonymous
// struct type Config.Fuse.Areas is declared with.
type AreaConfig struct {
	Name      string  `json:"name"`
	CenterLat float64 `json:"center_lat"`
	CenterLon float64 `json:"center_lon"`
	RadiusM   float64 `json:"radius_m"`
}

type server struct {
	mux        *http.ServeMux
	store      *obs.Store
	takDoor    *tak.Door
	kafkaDoor  *kafka.Door
	mumbleDoor *mumble.Door
	roster     *voice.Roster
	videoDoors map[string]*video.Door
	startedAt  time.Time // for statusVideo's fps_decoded/fps_detected, the door itself keeps no clock
	analystCfg analystServerConfig
	systemCfg  systemServerConfig
}

func newServer(store *obs.Store, takDoor *tak.Door, kafkaDoor *kafka.Door, mumbleDoor *mumble.Door, roster *voice.Roster, videoDoors map[string]*video.Door, analystCfg analystServerConfig, systemCfg systemServerConfig) http.Handler {
	s := &server{mux: http.NewServeMux(), store: store, takDoor: takDoor, kafkaDoor: kafkaDoor, mumbleDoor: mumbleDoor, roster: roster, videoDoors: videoDoors, startedAt: time.Now(), analystCfg: analystCfg, systemCfg: systemCfg}
	s.mux.HandleFunc("/v1/status", s.handleStatus)
	s.mux.HandleFunc("/v1/tracks", s.handleTracks)
	s.mux.HandleFunc("/v1/voice", s.handleVoice)
	s.mux.HandleFunc("/v1/detections", s.handleDetections)
	s.mux.HandleFunc("/v1/keyframe", s.handleKeyframe)
	s.mux.HandleFunc("/v1/insights", s.handleInsights)
	s.mux.HandleFunc("/v1/ask", s.handleAsk)
	s.mux.HandleFunc("/v1/report", s.handleReport)
	s.mux.HandleFunc("/v1/export/pdf", s.handleExportPDF)
	s.mux.HandleFunc("/v1/magazine", s.handleMagazine)
	s.mux.HandleFunc("/v1/provision", s.handleProvision)
	s.mux.HandleFunc("/v1/replay/timeline", s.handleReplayTimeline)
	s.mux.HandleFunc("/v1/replay/snapshot", s.handleReplaySnapshot)
	s.mux.Handle("/", http.FileServer(http.FS(mustSub(webmapFS, "webmap"))))
	return cspMiddleware(s.mux)
}

// cspMiddleware (phase-7 brief item 1, gate G-UI-2) sets a strict Content-Security-Policy on
// every response this process serves: everything (script, style, font, image, connect) is
// 'self' — this process's own loopback origin — or, for images, additionally `data:` for the
// canvas map's own drawing (never a network image). There is no 'unsafe-inline' anywhere: the
// page's CSS lives in style.css and its JS in app.js, and app.js itself never builds an
// onclick="..." attribute from a string (addEventListener only) — so a strict script-src/
// style-src with no inline exception is actually enforceable, not just declared. object-src and
// frame-ancestors are 'none' because this page embeds nothing and is embedded by nothing.
func cspMiddleware(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; " +
		"img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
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
	Video          map[string]*statusVideo      `json:"video,omitempty"`
	RejectedByLane map[string]obs.RejectedStats `json:"rejected_by_lane"`
}

// statusVideo is the per-stream §9 counter block (phase-4 brief item 9): connected, fps decoded,
// fps detected, KLV ok/rejected, bytes classified. fps is computed here from the raw counters and
// the process's own uptime (handleStatus's caller), not stored on the door itself — the door only
// ever counts, it does not keep a clock.
type statusVideo struct {
	Connected      bool    `json:"connected"`
	FramesDecoded  int64   `json:"frames_decoded"`
	FramesDetected int64   `json:"frames_detected"`
	FPSDecoded     float64 `json:"fps_decoded"`
	FPSDetected    float64 `json:"fps_detected"`
	KLVOk          int64   `json:"klv_ok"`
	KLVRejected    int64   `json:"klv_rejected"`
	LastRejection  string  `json:"last_rejection,omitempty"`
	VideoBytesIn   int64   `json:"video_bytes_in"`
	KLVBytesIn     int64   `json:"klv_bytes_in"`
	// KLVBytesSent must read 0 for the life of the process (mirrors audio_bytes_sent's role in
	// statusMumble) — shown here, not just asserted by the gate, so the live demo can be watched
	// making the same claim G-VID-3 checks.
	KLVBytesSent int64 `json:"klv_bytes_sent"`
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
			EventsIn:          st.StreamEventsIn.Load(),
			Rejected:          st.Rejected.Load(),
			LastRejection:     lastRej,
			BytesSentToServer: &sent,
		}
		resp.TAKMulticast = &statusDoor{
			Connected: st.MulticastListening.Load(),
			EventsIn:  st.MulticastEventsIn.Load(),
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
	if len(s.videoDoors) > 0 {
		resp.Video = map[string]*statusVideo{}
		uptime := time.Since(s.startedAt).Seconds()
		for name, d := range s.videoDoors {
			st := d.Stats
			var lastRej string
			if p := st.LastRejection.Load(); p != nil {
				lastRej = *p
			}
			decoded, detected := st.FramesDecoded.Load(), st.FramesDetected.Load()
			fpsDecoded, fpsDetected := 0.0, 0.0
			if uptime > 0 {
				fpsDecoded, fpsDetected = float64(decoded)/uptime, float64(detected)/uptime
			}
			resp.Video[name] = &statusVideo{
				Connected:      st.Connected.Load(),
				FramesDecoded:  decoded,
				FramesDetected: detected,
				FPSDecoded:     fpsDecoded,
				FPSDetected:    fpsDetected,
				KLVOk:          st.KLVOk.Load(),
				KLVRejected:    st.KLVRejected.Load(),
				LastRejection:  lastRej,
				VideoBytesIn:   st.VideoBytesIn.Load(),
				KLVBytesIn:     st.KLVBytesIn.Load(),
				KLVBytesSent:   st.KLVBytesSent.Load(),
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(buildTracks(all))
}

// buildTracks is /v1/tracks' own shaping, pulled out so replay (handleReplaySnapshot) can build
// the identical shape from a time-bounded slice of the SAME stored observations, never from a
// re-run of any model (brief item 2: "replay reads only stored observations and insights").
func buildTracks(all []obs.Observation) []*track {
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
	return out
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
	sortTime       time.Time    // not serialized; ascending transcript order for replay
}

func (s *server) handleVoice(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(buildVoice(all, s.roster))
}

// buildVoice is /v1/voice's own shaping, pulled out for replay's own reuse (same reason as
// buildTracks above).
func buildVoice(all []obs.Observation, roster *voice.Roster) []voiceEntry {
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
		if roster != nil {
			entry.Callsign = roster.CallsignFor(vp.Speaker.MumbleUser)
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
			if lat, lon, ok := voice.ParseMGRS(e.Text); ok {
				entry.Lat, entry.Lon = &lat, &lon
				entry.PositionSource = "grid"
				break
			}
		}
		if entry.Lat == nil && roster != nil {
			if uid := roster.CoTUIDFor(vp.Speaker.MumbleUser); uid != "" {
				if pos, ok := lastCoTPos[uid]; ok {
					lat, lon := pos.Lat, pos.Lon
					entry.Lat, entry.Lon = &lat, &lon
					entry.PositionSource = "last_cot"
				}
			}
		}
		entry.sortTime = vp.Start
		entries = append(entries, entry)
	}

	return entries
}

// trackSummary is one geo-registered video track, shaped for the map page (phase-4 brief item 8):
// a trail of geo points plus whatever the last detection on it carries, so a click can show the
// keyframe, label, confidence, model and evidence ID.
type trackSummary struct {
	StreamID      string       `json:"stream_id"`
	TrackID       string       `json:"track_id"`
	Label         string       `json:"label"`
	Confidence    float64      `json:"confidence"`
	ModelName     string       `json:"model_name"`
	WeightsDigest string       `json:"weights_digest"`
	EvidenceID    string       `json:"evidence_id"` // the track evidence ID this track's keyframe is stored under
	Trail         [][2]float64 `json:"trail"`       // [lat,lon] per geo-registered detection, in frame order
	LastErrM      float64      `json:"last_err_m"`
}

func (s *server) handleDetections(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(buildDetections(all))
}

// buildDetections is /v1/detections' own shaping, pulled out for replay's own reuse (same
// reason as buildTracks above).
func buildDetections(all []obs.Observation) []*trackSummary {
	byTrack := map[string]*trackSummary{}
	var order []string
	for _, o := range all {
		if o.Lane != obs.LaneDetection {
			continue
		}
		var p obs.DetectionPayload
		if json.Unmarshal(o.Payload, &p) != nil {
			continue
		}
		key := p.StreamID + "/" + p.TrackID
		t := byTrack[key]
		if t == nil {
			t = &trackSummary{StreamID: p.StreamID, TrackID: p.TrackID, EvidenceID: p.TrackEvID}
			byTrack[key] = t
			order = append(order, key)
		}
		t.Label = p.Label
		t.Confidence = p.Confidence
		t.ModelName = p.ModelName
		t.WeightsDigest = p.WeightsDigest
		if p.Geo != nil {
			t.Trail = append(t.Trail, [2]float64{p.Geo.Lat, p.Geo.Lon})
			t.LastErrM = p.Geo.ErrM
		}
	}

	out := make([]*trackSummary, 0, len(order))
	for _, key := range order {
		out = append(out, byTrack[key])
	}
	return out
}

// handleKeyframe resolves a stored track keyframe by the evidence ID a detection cites
// (G-VID-7's "resolves to a stored keyframe"). A miss is a 404, not an invented placeholder image.
func (s *server) handleKeyframe(w http.ResponseWriter, r *http.Request) {
	evidenceID := r.URL.Query().Get("evidence_id")
	if evidenceID == "" {
		http.Error(w, "evidence_id is required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	data, contentType, ok, err := s.store.GetBlob(ctx, evidenceID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "no keyframe stored for this evidence ID", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Write(data)
}

// insightEntry is one insight, shaped for the map side panel (phase-5 brief, Part B item 5):
// every field that reaches the browser is plain data — the page's own JS escapes it before
// touching the DOM (webmap/app.js's escapeHTML, the same convention showTrackPanel/showVoicePanel
// already use), never raw HTML composed on this side.
type insightEntry struct {
	EvidenceID         string     `json:"evidence_id"`
	Kind               string     `json:"kind"`
	Class              string     `json:"class"`
	Text               string     `json:"text"`
	TSource            string     `json:"t_source,omitempty"`
	CitedEvidenceIDs   []string   `json:"cited_evidence_ids"`
	Join               *obs.Join  `json:"join,omitempty"`
	RuleID             string     `json:"rule_id,omitempty"`
	ModelName          string     `json:"model_name,omitempty"`
	WeightsDigest      string     `json:"weights_digest,omitempty"`
	KeyframeEvidenceID string     `json:"keyframe_evidence_id,omitempty"`
	sortTime           *time.Time // not serialized; handleInsights' own newest-first ordering key
}

// handleInsights serves every "insight" lane observation, newest first (brief: "one line per
// insight, newest first, each opening its evidence") — the fused claims, rule firings and VLM
// keyframe descriptions internal/fuse.Engine has appended to the store.
func (s *server) handleInsights(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	all, err := s.store.All(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(buildInsights(all))
}

// buildInsights is /v1/insights' own shaping, pulled out for replay's own reuse (same reason as
// buildTracks above) — newest-first, identical ordering to the live endpoint.
func buildInsights(all []obs.Observation) []insightEntry {
	var out []insightEntry
	for _, o := range all {
		if o.Lane != obs.LaneInsight {
			continue
		}
		var p obs.InsightPayload
		if json.Unmarshal(o.Payload, &p) != nil {
			continue
		}
		e := insightEntry{
			EvidenceID: o.EvidenceID, Kind: string(p.Kind), Class: string(p.Class), Text: p.Text,
			CitedEvidenceIDs: p.CitedEvidenceIDs, Join: p.Join, RuleID: p.RuleID,
			ModelName: p.ModelName, WeightsDigest: p.WeightsDigest, KeyframeEvidenceID: p.KeyframeEvidenceID,
		}
		t := o.TReceipt
		if o.TSource != nil {
			t = *o.TSource
		}
		e.TSource = t.UTC().Format(time.RFC3339)
		e.sortTime = &t
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].sortTime.After(*out[j].sortTime) })
	return out
}

// askRequest is /v1/ask's body: one free-text question. The question itself is the ANALYST's own
// trusted input (docs/00 §3: "the analyst's query is trusted; everything arriving on the wire is
// not") — it is not store data, so it is safe to fold into the user turn's free text the way
// draft.go already does; what must never happen is retrieved OBSERVATION text leaking into the
// system message, which draft.go's own hermetic test (client_test.go) pins independently of this
// handler.
type askRequest struct {
	Question string `json:"question"`
}

// handleAsk is /v1/ask (brief item 3): retrieve, draft, check — and serve ONLY what CheckClaims
// returned (analyst.AskResult.Lines), never the model's raw draft (G-ANA-4). A 503 when no
// analyst is configured is an honest absence, not a silent empty answer.
func (s *server) handleAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if s.analystCfg.Client == nil {
		http.Error(w, "no analyst model configured", http.StatusServiceUnavailable)
		return
	}
	var req askRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if len(req.Question) > 2000 {
		http.Error(w, "question too long", http.StatusBadRequest)
		return
	}
	timeout := s.analystCfg.AskTimeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	res, err := analyst.Ask(ctx, s.store, s.analystCfg.Client, req.Question,
		s.analystCfg.Roster, s.analystCfg.Areas, s.analystCfg.RetrievalBound, time.Now())
	if err != nil {
		if ctx.Err() != nil {
			// REVIEW.md Finding 4: a timeout must read as an explicit UNKNOWN-style result,
			// never a bare 502 — the same posture Ask/Report already take internally for a
			// single failed draft call (ask.go/report.go), extended to the handler's own ceiling.
			writeAskTimeout(w)
			return
		}
		// err is a product-side wrapped error (client.go/draft.go never return the model's raw
		// text as an error value — a malformed reply is reported as "not the JSON this layer
		// asked for", never echoed) — safe to show, same posture internal/fuse's own errors take.
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// writeAskTimeout serves /v1/ask's own "not answered in time" shape — structurally identical to
// a real AskResult (one UNKNOWN line, no model text, same JSON shape a client already renders),
// so a handler-level timeout never requires special-case handling on the client side.
func writeAskTimeout(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(analyst.AskResult{
		Lines: []analyst.Line{{Unknown: true, FailedCheck: "not answered in time"}},
	})
}

// reportRequest is /v1/report's body: which product to draft.
type reportRequest struct {
	Kind string `json:"kind"` // "sitrep" | "spotrep" | "timeline"
}

// handleReport is /v1/report (brief item 4): one retrieval, one draft+check per template
// section, rendered Markdown plus the structured sections for the UI's citation links. Same
// 503-when-unconfigured posture as handleAsk.
func (s *server) handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if s.analystCfg.Client == nil {
		http.Error(w, "no analyst model configured", http.StatusServiceUnavailable)
		return
	}
	var req reportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	var kind report.Kind
	switch req.Kind {
	case string(report.SITREP):
		kind = report.SITREP
	case string(report.SPOTREP):
		kind = report.SPOTREP
	case string(report.Timeline):
		kind = report.Timeline
	default:
		http.Error(w, `kind must be one of "sitrep", "spotrep", "timeline"`, http.StatusBadRequest)
		return
	}

	// G-ANA-8's own bound (SITREP <=180s on this M5): the handler's own ceiling is set ABOVE it
	// (headroom, from Config.Analyst.ReportTimeoutSeconds — BUILD-REPORT.md "latency") so a
	// measurement that finishes within the design target is never cut off early, and a run that
	// legitimately overshoots the target is reported honestly as a timing failure rather than
	// masked by the handler preempting it first.
	timeout := s.analystCfg.ReportTimeout
	if timeout <= 0 {
		timeout = 240 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	res, err := analyst.Report(ctx, s.store, s.analystCfg.Client, kind, s.analystCfg.MissionID,
		s.analystCfg.Roster, s.analystCfg.Areas, s.analystCfg.RetrievalBound, time.Now())
	if err != nil {
		if ctx.Err() != nil {
			// REVIEW.md Finding 4: never a bare 502 on a timeout — see writeAskTimeout's own
			// comment; this is /v1/report's analogue, one UNKNOWN line per section.
			writeReportTimeout(w, kind)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// writeReportTimeout serves /v1/report's own "not answered in time" shape: every template
// section, each carrying one UNKNOWN line — report.Sections' own shape, so the client renders it
// exactly like a real (fully-UNKNOWN) report rather than a special-cased error.
func writeReportTimeout(w http.ResponseWriter, kind report.Kind) {
	sections, err := report.Sections(kind)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		json.NewEncoder(w).Encode(analyst.ReportResult{Kind: string(kind)})
		return
	}
	resultSections := make([]analyst.ReportSection, len(sections))
	for i, sec := range sections {
		resultSections[i] = analyst.ReportSection{
			Field: sec.Field, Label: sec.Label,
			Lines: []analyst.Line{{Unknown: true, FailedCheck: "not answered in time"}},
		}
	}
	json.NewEncoder(w).Encode(analyst.ReportResult{Kind: string(kind), Sections: resultSections})
}

// magazineEntry is one loadout/magazine row, shaped for the System surface (phase-7 brief item
// 1: "every model with its source, licence, grade and pinned digest"). Fields are the loadout's
// own words verbatim — never re-derived or guessed here.
type magazineEntry struct {
	Name       string `json:"name"`
	OllamaTag  string `json:"ollama_tag"`
	Capability string `json:"capability"`
	Tier       string `json:"tier"`
	Origin     string `json:"origin"`
	License    string `json:"license"`
	Digest     string `json:"digest"`
	Grade      string `json:"grade,omitempty"`
	Resident   bool   `json:"resident"`
	Magazine   bool   `json:"magazine,omitempty"` // true = catalog alternative, not routable
}

type ollamaStatus struct {
	Endpoint  string `json:"endpoint"`
	Reachable bool   `json:"reachable"`
}

type magazineResponse struct {
	LoadoutProvisioned bool            `json:"loadout_provisioned"`
	LoadoutPath        string          `json:"loadout_path,omitempty"`
	Entries            []magazineEntry `json:"entries"`
	CustodyMode        string          `json:"custody_mode"`
	Ollama             []ollamaStatus  `json:"ollama"`
}

// handleMagazine serves the System surface (phase-7 brief item 1): every entry in the signed
// loadout with its origin/licence/grade/digest, the DEK custody mode this process booted with,
// and a live reachability probe of brain's own Ollama (never superConductor's — CLAUDE.md rule
// 2). An unprovisioned loadout is served honestly (loadout_provisioned=false, empty entries),
// never a fabricated roster.
func (s *server) handleMagazine(w http.ResponseWriter, r *http.Request) {
	resp := magazineResponse{CustodyMode: s.systemCfg.CustodyMode}

	if path := s.systemCfg.LoadoutPath; path != "" {
		if raw, err := artefact.ReadWhole(path, artefact.ControlFileMax); err == nil {
			var lo inference.Loadout
			if json.Unmarshal(raw, &lo) == nil {
				resp.LoadoutProvisioned = true
				resp.LoadoutPath = path
				for _, e := range lo.Entries {
					resp.Entries = append(resp.Entries, magazineEntry{
						Name: e.Name, OllamaTag: e.OllamaTag, Capability: e.Capability, Tier: e.Tier,
						Origin: e.Origin, License: e.License, Digest: e.Digest, Grade: e.Grade,
						Resident: e.Resident, Magazine: e.Magazine,
					})
				}
			}
		}
	}

	seen := map[string]bool{}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	for _, ep := range s.systemCfg.OllamaEndpoints {
		if ep == "" || seen[ep] {
			continue
		}
		seen[ep] = true
		resp.Ollama = append(resp.Ollama, ollamaStatus{Endpoint: ep, Reachable: probeOllama(ctx, ep)})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// probeOllama is a bare reachability check (brief item 1: "brain's Ollama status") — it asks for
// the tags document the same way internal/analyst's own artefact-binding check does, but draws no
// conclusion beyond "answered" / "did not answer"; it never substitutes for the digest pin that
// gates serving (internal/analyst.verifyDigestAtEngine), which is unaffected by anything this
// function returns.
func probeOllama(ctx context.Context, endpoint string) bool {
	// Loopback-only, enforced here the same way internal/analyst.New already enforces it for
	// the real analyst client (CLAUDE.md rule 2, G-NET-1) — this probe must refuse exactly what
	// that constructor refuses, not dial wherever a misconfigured endpoint happens to point.
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	if host := u.Hostname(); host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req) // netaudit-allow: endpoint verified loopback-only just above
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// provisionResponse is the Provision surface's whole content (phase-7 brief item 1): the
// op-start settings the operator set — never editable from this loopback page today (they are
// set once, in ~/.brain/config.json, before braind starts; this surface SHOWS them honestly
// rather than offering a control that does not yet write anywhere).
type provisionResponse struct {
	MissionID    string              `json:"mission_id"`
	Bindings     []voice.Binding     `json:"speaker_bindings"`
	Areas        []AreaConfig        `json:"areas"`
	VideoStreams []VideoStreamConfig `json:"video_streams"`
}

func (s *server) handleProvision(w http.ResponseWriter, r *http.Request) {
	resp := provisionResponse{
		MissionID: s.systemCfg.MissionID, Areas: s.systemCfg.Areas, VideoStreams: s.systemCfg.VideoStreams,
	}
	if s.roster != nil {
		resp.Bindings = s.roster.Bindings
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
