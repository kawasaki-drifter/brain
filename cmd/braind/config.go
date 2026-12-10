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
	} `json:"video"`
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
