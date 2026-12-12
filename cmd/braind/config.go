package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config is read from ~/.brain/config.json or $BRAIN_CONFIG (phase-2 brief item 1). Every field
// has a safe zero value so a minimal or missing config still boots a store-only daemon with both
// doors disabled.
type Config struct {
	MissionID      string `json:"mission_id"`
	ListenAddr     string `json:"listen_addr"`      // default 127.0.0.1:8765
	StorePath      string `json:"store_path"`       // default ~/.brain/store/<mission_id>.sealed
	DevSoftwareKey bool   `json:"dev_software_key"` // explicit opt-in only (internal/sealkey)

	TAK struct {
		ServerAddr            string `json:"server_addr"`
		CertFile              string `json:"cert_file"`
		KeyFile               string `json:"key_file"`
		InsecureSkipTLSVerify bool   `json:"insecure_skip_tls_verify"`
		MulticastGroup        string `json:"multicast_group"`
		MulticastPort         int    `json:"multicast_port"`
	} `json:"tak"`

	Kafka struct {
		Brokers     []string `json:"brokers"`
		Topic       string   `json:"topic"`
		GroupID     string   `json:"group_id"`
		StartOffset string   `json:"start_offset"`
	} `json:"kafka"`

	Mumble struct {
		ServerAddr            string   `json:"server_addr"` // "" disables the voice door
		InsecureSkipTLSVerify bool     `json:"insecure_skip_tls_verify"`
		Username              string   `json:"username"`
		Channels              []string `json:"channels"`
		Net                   string   `json:"net"`
		RosterPath            string   `json:"roster_path"`
		ASRModelPath          string   `json:"asr_model_path"`
		ASRModelSHA256        string   `json:"asr_model_sha256"`
		MediaDir              string   `json:"media_dir"` // default <store dir>/voice-media
	} `json:"mumble"`

	Video struct {
		Streams []VideoStreamConfig `json:"streams"` // empty disables the video door entirely
		// RFDETRBinPath points at a prebuilt cmd/rfdetr binary; "" means build it is the
		// operator's job (`go build -o <path> ./cmd/rfdetr`) and this field must be set, since
		// braind does not build its own sibling binaries at startup.
		RFDETRBinPath        string `json:"rfdetr_bin_path"`
		DetectorModelPath    string `json:"detector_model_path"`
		DetectorModelSHA256  string `json:"detector_model_sha256"`
		DetectorORTLibPath   string `json:"detector_ort_lib_path"`
		DetectorORTLibSHA256 string `json:"detector_ort_lib_sha256"`
		// DetectorLabelsPath names a JSON class-index-to-name sidecar for a detector model whose
		// classes are not cmd/rfdetr's own baseline COCO table (phase-7 brief item 4). "" keeps
		// the baseline table. The loadout's own detect.labels_path overrides this, exactly as
		// the loadout already overrides DetectorModelPath/SHA256 above.
		DetectorLabelsPath string `json:"detector_labels_path,omitempty"`
	} `json:"video"`

	Fuse struct {
		// ScanIntervalSeconds is how often internal/fuse.Engine re-scans the store; 0 disables the
		// fusion engine entirely (an honest absence, not a silently-slow default).
		ScanIntervalSeconds float64 `json:"scan_interval_seconds"`
		MaxJoinDistanceM    float64 `json:"max_join_distance_m"`
		MaxJoinTimeGapS     float64 `json:"max_join_time_gap_s"`
		Areas               []struct {
			Name      string  `json:"name"`
			CenterLat float64 `json:"center_lat"`
			CenterLon float64 `json:"center_lon"`
			RadiusM   float64 `json:"radius_m"`
		} `json:"areas"`
		NetSilentMinutes float64 `json:"net_silent_minutes"`
		FeedStaleSeconds float64 `json:"feed_stale_seconds"`

		// VLM is "" to disable keyframe description. The endpoint must be loopback — enforced by
		// internal/fuse.NewVLMClient, not just by this default (CLAUDE.md rule 2, G-NET-1).
		VLMEndpoint string `json:"vlm_endpoint"` // default "http://127.0.0.1:11435"
		VLMModel    string `json:"vlm_model"`    // e.g. "qwen2.5vl:7b"; "" disables the VLM
		VLMDigest   string `json:"vlm_digest"`   // informational unless the loadout overrides it
	} `json:"fuse"`

	// Analyst configures /v1/ask and /v1/report (phase-6 brief item 1). The endpoint must be
	// loopback — enforced by internal/analyst.New, not just by this default (CLAUDE.md rule 2,
	// G-NET-1), and the loadout's own (tag, digest) pin (inference.LoadAnalystArtifact)
	// overrides AnalystModel/AnalystDigest below exactly the way it already overrides the VLM's.
	Analyst struct {
		Endpoint          string `json:"endpoint"` // default "http://127.0.0.1:11435"
		Model             string `json:"model"`    // e.g. "qwen3:30b-a3b-instruct-2507-q4_K_M"; "" disables /v1/ask and /v1/report
		Digest            string `json:"digest"`   // informational unless the loadout overrides it
		RetrievalMaxObs   int    `json:"retrieval_max_observations"`
		RetrievalMaxChars int    `json:"retrieval_max_chars"`
		MissionID         string `json:"mission_id"` // stamped on rendered reports; defaults to Config.MissionID
		// AskTimeoutSeconds/ReportTimeoutSeconds bound handleAsk/handleReport's own ctx deadline
		// (phase-6 round-2 fix: REVIEW.md Finding 4 — the old hardcoded 60s/200s were SHORTER
		// than measured real latency on this M5). Set from BUILD-REPORT.md's own measured
		// numbers with headroom ABOVE the design target (Ask<=60s, SITREP<=180s), not below it:
		// a call that finishes within the target must never be cut off early, and a run that
		// legitimately overshoots the target is a timing finding worth seeing, not something the
		// handler should mask by preempting it first. A deadline that DOES fire returns one
		// explicit UNKNOWN line ("not answered in time"), never a bare 502.
		AskTimeoutSeconds    float64 `json:"ask_timeout_seconds"`
		ReportTimeoutSeconds float64 `json:"report_timeout_seconds"`
	} `json:"analyst"`
}

// VideoStreamConfig is one subscribed RTSP stream's full configuration (phase-4 brief item 2).
type VideoStreamConfig struct {
	Name              string  `json:"name"`     // the stream_id every observation/evidence ID carries
	RTSPURL           string  `json:"rtsp_url"` // always ffmpeg's "-i" argument; never an output
	KLVListenAddr     string  `json:"klv_listen_addr"`
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	FPS               float64 `json:"fps"`
	DetectRate        float64 `json:"detect_rate"` // default 5 (brief item 4)
	MaxTrackAgeFrames int     `json:"max_track_age_frames"`
	IoUThreshold      float64 `json:"iou_threshold"`
	MaxCentroidDist   float64 `json:"max_centroid_dist"`
	GroundElevM       float64 `json:"ground_elev_m"`
}

func brainHome() string {
	if h := os.Getenv("BRAIN_HOME"); h != "" {
		return h
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".brain")
}

// LoadConfig reads BRAIN_CONFIG, or ~/.brain/config.json if that path exists, or returns
// defaults (mission "default") if neither exists — braind must still boot for a first run.
func LoadConfig() (Config, error) {
	cfg := Config{MissionID: "default", ListenAddr: "127.0.0.1:8765"}

	path := os.Getenv("BRAIN_CONFIG")
	if path == "" {
		path = filepath.Join(brainHome(), "config.json")
	}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, err
		}
	} else if !os.IsNotExist(err) {
		return cfg, err
	}

	if cfg.MissionID == "" {
		cfg.MissionID = "default"
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8765"
	}
	if cfg.StorePath == "" {
		cfg.StorePath = filepath.Join(brainHome(), "store", cfg.MissionID+".sealed")
	}
	if cfg.Mumble.ServerAddr != "" {
		if cfg.Mumble.Username == "" {
			cfg.Mumble.Username = "brain-listener"
		}
		if cfg.Mumble.Net == "" {
			cfg.Mumble.Net = cfg.MissionID
		}
		if cfg.Mumble.MediaDir == "" {
			cfg.Mumble.MediaDir = filepath.Join(filepath.Dir(cfg.StorePath), "voice-media")
		}
	}
	if cfg.Fuse.MaxJoinDistanceM == 0 {
		cfg.Fuse.MaxJoinDistanceM = 150
	}
	if cfg.Fuse.MaxJoinTimeGapS == 0 {
		cfg.Fuse.MaxJoinTimeGapS = 120
	}
	if cfg.Fuse.NetSilentMinutes == 0 {
		cfg.Fuse.NetSilentMinutes = 10
	}
	if cfg.Fuse.FeedStaleSeconds == 0 {
		cfg.Fuse.FeedStaleSeconds = 30
	}
	if cfg.Fuse.VLMEndpoint == "" {
		cfg.Fuse.VLMEndpoint = "http://127.0.0.1:11435"
	}
	if cfg.Analyst.Endpoint == "" {
		cfg.Analyst.Endpoint = "http://127.0.0.1:11435"
	}
	if cfg.Analyst.RetrievalMaxObs == 0 {
		cfg.Analyst.RetrievalMaxObs = 300 // analyst.DefaultRetrievalBound's own figure
	}
	if cfg.Analyst.RetrievalMaxChars == 0 {
		cfg.Analyst.RetrievalMaxChars = 16000
	}
	if cfg.Analyst.MissionID == "" {
		cfg.Analyst.MissionID = cfg.MissionID
	}
	if cfg.Analyst.AskTimeoutSeconds == 0 {
		cfg.Analyst.AskTimeoutSeconds = 90 // measured Ask latency + headroom — BUILD-REPORT.md "latency"
	}
	if cfg.Analyst.ReportTimeoutSeconds == 0 {
		cfg.Analyst.ReportTimeoutSeconds = 240 // measured SITREP latency + headroom — BUILD-REPORT.md "latency"
	}
	for i := range cfg.Video.Streams {
		s := &cfg.Video.Streams[i]
		if s.DetectRate == 0 {
			s.DetectRate = 5 // phase-4 brief item 4's default
		}
		if s.MaxTrackAgeFrames == 0 {
			s.MaxTrackAgeFrames = 15
		}
		if s.IoUThreshold == 0 {
			s.IoUThreshold = 0.2
		}
		if s.MaxCentroidDist == 0 {
			s.MaxCentroidDist = 40
		}
	}
	return cfg, nil
}
