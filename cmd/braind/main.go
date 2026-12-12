// braind is brain's daemon (phase-2 brief item 1): opens the sealed observation store under
// brain's own Secure-Enclave key (never superConductor's), runs the TAK and Kafka doors, and
// serves a loopback-only HTTP API and map.
package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"brain/internal/analyst"
	"brain/internal/door/kafka"
	"brain/internal/door/mumble"
	"brain/internal/door/tak"
	"brain/internal/door/video"
	"brain/internal/fuse"
	"brain/internal/obs"
	"brain/internal/sealkey"
	"brain/internal/voice"
	"brain/services/detect"
	"brain/services/inference"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatalf("braind: config: %v", err)
	}

	host, _, err := net.SplitHostPort(cfg.ListenAddr)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		log.Fatalf("braind: listen_addr must be loopback, got %q (brain publishes nothing over any wire — CLAUDE.md rule 3)", cfg.ListenAddr)
	}

	allowSoftware := cfg.DevSoftwareKey || os.Getenv("BRAIN_DEV_SOFTWARE_KEY") == "1"
	runDir := filepath.Dir(cfg.StorePath)
	keySrc, err := sealkey.Open(runDir, cfg.MissionID, allowSoftware)
	if err != nil {
		log.Fatalf("braind: key: %v", err)
	}
	defer keySrc.Close()
	custodyMode := keySrc.Mode()
	log.Printf("braind: DEK custody mode: %s", custodyMode)

	dek, err := keySrc.DEK()
	if err != nil {
		log.Fatalf("braind: DEK: %v", err)
	}
	store, err := obs.Open(cfg.StorePath, dek)
	if err != nil {
		log.Fatalf("braind: store: %v", err)
	}
	defer store.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var takDoor *tak.Door
	if cfg.TAK.ServerAddr != "" || cfg.TAK.MulticastGroup != "" {
		takDoor = tak.New(tak.Config{
			ServerAddr:            cfg.TAK.ServerAddr,
			CertFile:              cfg.TAK.CertFile,
			KeyFile:               cfg.TAK.KeyFile,
			InsecureSkipTLSVerify: cfg.TAK.InsecureSkipTLSVerify,
			MulticastGroup:        cfg.TAK.MulticastGroup,
			MulticastPort:         cfg.TAK.MulticastPort,
		})
		go takDoor.Run(ctx)
		go pumpTAK(ctx, takDoor, store)
	}

	var kafkaDoor *kafka.Door
	if len(cfg.Kafka.Brokers) > 0 && cfg.Kafka.Topic != "" {
		kafkaDoor = kafka.New(kafka.Config{
			Brokers:     cfg.Kafka.Brokers,
			Topic:       cfg.Kafka.Topic,
			GroupID:     cfg.Kafka.GroupID,
			StartOffset: cfg.Kafka.StartOffset,
		})
		go func() {
			if err := kafkaDoor.Run(ctx); err != nil && ctx.Err() == nil {
				log.Printf("braind: kafka door: %v", err)
			}
		}()
		go pumpKafka(ctx, kafkaDoor, store)
	}

	var mumbleDoor *mumble.Door
	var roster *voice.Roster
	if cfg.Mumble.ServerAddr != "" && len(cfg.Mumble.Channels) > 0 {
		var err error
		roster, err = voice.LoadRoster(cfg.Mumble.RosterPath)
		if err != nil {
			log.Fatalf("braind: voice roster: %v", err)
		}
		for _, in := range roster.ToObservations(time.Now()) {
			if _, err := store.Append(ctx, in); err != nil {
				log.Printf("braind: voice: recording speaker binding: %v", err)
			}
		}

		asrModelPath, asrModelSHA256 := cfg.Mumble.ASRModelPath, cfg.Mumble.ASRModelSHA256
		if loadoutPath := inference.ResolveLoadoutPath(); loadoutPath != "" {
			if a, err := inference.LoadASRArtifact(loadoutPath); err != nil {
				log.Fatalf("braind: voice: loadout %q: %v", loadoutPath, err)
			} else if a != nil {
				asrModelPath, asrModelSHA256 = a.Model.Path, a.Model.SHA256
				log.Printf("braind: voice: ASR model pinned via loadout %q", loadoutPath)
			}
		}
		model, err := voice.LoadPinnedModel(asrModelPath, asrModelSHA256)
		if err != nil {
			log.Fatalf("braind: voice: ASR model: %v", err)
		}
		tr, err := voice.NewTranscriber(model, "en")
		if err != nil {
			log.Fatalf("braind: voice: %v", err)
		}
		if err := os.MkdirAll(cfg.Mumble.MediaDir, 0o700); err != nil {
			log.Fatalf("braind: voice: media dir: %v", err)
		}

		mumbleDoor = mumble.New(mumble.Config{
			ServerAddr:            cfg.Mumble.ServerAddr,
			InsecureSkipTLSVerify: cfg.Mumble.InsecureSkipTLSVerify,
			Username:              cfg.Mumble.Username,
			Channels:              cfg.Mumble.Channels,
			Net:                   cfg.Mumble.Net,
		})
		go mumbleDoor.Run(ctx)
		go pumpMumble(ctx, mumbleDoor, store, tr, roster, cfg.Mumble.MediaDir)
	}

	videoDoors := map[string]*video.Door{}
	var detectClient *detect.Client
	if len(cfg.Video.Streams) > 0 {
		detectORTLibPath, detectORTLibSHA256 := cfg.Video.DetectorORTLibPath, cfg.Video.DetectorORTLibSHA256
		detectModelPath, detectModelSHA256 := cfg.Video.DetectorModelPath, cfg.Video.DetectorModelSHA256
		detectLabelsPath := cfg.Video.DetectorLabelsPath
		if loadoutPath := inference.ResolveLoadoutPath(); loadoutPath != "" {
			if a, err := inference.LoadDetectArtifacts(loadoutPath); err != nil {
				log.Fatalf("braind: video: loadout %q: %v", loadoutPath, err)
			} else if a != nil {
				detectORTLibPath, detectORTLibSHA256 = a.ORTLib.Path, a.ORTLib.SHA256
				detectModelPath, detectModelSHA256 = a.Model.Path, a.Model.SHA256
				detectLabelsPath = a.LabelsPath
				log.Printf("braind: video: detector model pinned via loadout %q", loadoutPath)
			}
		}
		if cfg.Video.RFDETRBinPath == "" {
			log.Fatalf("braind: video: rfdetr_bin_path is required when video streams are configured")
		}
		var err error
		detectClient, err = detect.NewClient(cfg.Video.RFDETRBinPath,
			detect.Pinned{Path: detectORTLibPath, SHA256: detectORTLibSHA256},
			detect.Pinned{Path: detectModelPath, SHA256: detectModelSHA256},
			"rfdetr-nano", detectLabelsPath)
		if err != nil {
			log.Fatalf("braind: video: detector: %v", err)
		}
		defer detectClient.Close()

		for _, sc := range cfg.Video.Streams {
			d := video.New(video.Config{
				StreamID: sc.Name, RTSPURL: sc.RTSPURL, Width: sc.Width, Height: sc.Height,
				FPS: sc.FPS, DetectRate: sc.DetectRate, KLVListenAddr: sc.KLVListenAddr,
				MaxTrackAgeFrames: sc.MaxTrackAgeFrames, IoUThreshold: sc.IoUThreshold, MaxCentroidDist: sc.MaxCentroidDist,
				Detector: detectClient, ModelName: detectClient.ModelName(), WeightsDigest: detectClient.WeightsDigest(),
				GroundElevM: sc.GroundElevM,
			})
			videoDoors[sc.Name] = d
			go d.Run(ctx, store)
			go pumpVideo(ctx, d, store)
		}
	}

	if cfg.Fuse.ScanIntervalSeconds > 0 {
		engine := buildFuseEngine(cfg, roster)
		go runFuseEngine(ctx, engine, store, time.Duration(cfg.Fuse.ScanIntervalSeconds*float64(time.Second)))
	}

	analystClient, closeEntailer := buildAnalystClient(cfg)
	if closeEntailer != nil {
		defer closeEntailer()
	}
	var areaNames []string
	for _, a := range cfg.Fuse.Areas {
		areaNames = append(areaNames, a.Name)
	}
	var rosterCallsigns []string
	if roster != nil {
		rosterCallsigns = roster.Callsigns()
	}

	var areas []AreaConfig
	for _, a := range cfg.Fuse.Areas {
		areas = append(areas, AreaConfig{Name: a.Name, CenterLat: a.CenterLat, CenterLon: a.CenterLon, RadiusM: a.RadiusM})
	}

	srv := newServer(store, takDoor, kafkaDoor, mumbleDoor, roster, videoDoors, analystServerConfig{
		Client:         analystClient,
		MissionID:      cfg.Analyst.MissionID,
		Roster:         rosterCallsigns,
		Areas:          areaNames,
		RetrievalBound: analyst.RetrievalBound{MaxObservations: cfg.Analyst.RetrievalMaxObs, MaxChars: cfg.Analyst.RetrievalMaxChars},
		AskTimeout:     time.Duration(cfg.Analyst.AskTimeoutSeconds * float64(time.Second)),
		ReportTimeout:  time.Duration(cfg.Analyst.ReportTimeoutSeconds * float64(time.Second)),
	}, systemServerConfig{
		LoadoutPath:     inference.ResolveLoadoutPath(),
		CustodyMode:     custodyMode,
		MissionID:       cfg.MissionID,
		Areas:           areas,
		VideoStreams:    cfg.Video.Streams,
		OllamaEndpoints: []string{cfg.Analyst.Endpoint, cfg.Fuse.VLMEndpoint},
	})
	httpSrv := &http.Server{Addr: cfg.ListenAddr, Handler: srv}
	go func() {
		log.Printf("braind: listening on http://%s (loopback only)", cfg.ListenAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("braind: http: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Printf("braind: shutting down")
	cancel()
	httpSrv.Close()
}

// pumpTAK parses raw CoT from the TAK door and appends valid events to the store, counting
// malformed-XML rejections on the door's own stats (ParseCoT already applies the lane schema;
// store.Append would reject again defensively, but the first line of rejection for the TAK door
// is "this was not parseable CoT at all", which ParseCoT alone can see).
func pumpTAK(ctx context.Context, d *tak.Door, store *obs.Store) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-d.Events:
			in, err := tak.ParseCoT(ev.Raw, ev.SourceKind, ev.SourceName)
			if err != nil {
				d.Stats.Rejected.Add(1)
				msg := err.Error()
				d.Stats.LastRejection.Store(&msg)
				continue
			}
			if _, err := store.Append(ctx, in); err != nil {
				d.Stats.Rejected.Add(1)
				msg := err.Error()
				d.Stats.LastRejection.Store(&msg)
			}
		}
	}
}

// pumpMumble turns each completed voice segment into the voice and transcript observations
// (internal/voice.ProcessSegment: writes the segment's media, runs ASR, extracts entities) and
// appends both to the store — voice first, so the transcript's citation resolves the moment it
// is appended next (mirroring pumpTAK/pumpKafka's shape).
func pumpMumble(ctx context.Context, d *mumble.Door, store *obs.Store, tr *voice.Transcriber, roster *voice.Roster, mediaDir string) {
	for {
		select {
		case <-ctx.Done():
			return
		case seg := <-d.Segments:
			voiceObs, transcriptObs, _, err := voice.ProcessSegment(seg, mediaDir, tr, roster.Callsigns(), nil)
			if err != nil {
				log.Printf("braind: voice: processing segment from %s: %v", seg.MumbleUser, err)
				continue
			}
			if _, err := store.Append(ctx, voiceObs); err != nil {
				log.Printf("braind: voice: append voice obs: %v", err)
				continue
			}
			if _, err := store.Append(ctx, transcriptObs); err != nil {
				log.Printf("braind: voice: append transcript obs: %v", err)
			}
		}
	}
}

// pumpVideo appends every "klv" and "detection" observation Door emits. Both lanes are built
// entirely from this package's own data (never raw wire bytes handed straight to the store the
// way a CoT XML blob is), so a schema rejection here would mean a bug in internal/door/video
// itself, not an untrusted feed — logged plainly rather than folded into a per-lane counter.
func pumpVideo(ctx context.Context, d *video.Door, store *obs.Store) {
	for {
		select {
		case <-ctx.Done():
			return
		case in := <-d.Items:
			if _, err := store.Append(ctx, in); err != nil {
				log.Printf("braind: video: append %s observation: %v", in.Lane, err)
			}
		}
	}
}

// buildFuseEngine assembles internal/fuse.Engine from config, with the loadout's pinned (tag,
// digest) overriding the config's VLM fields exactly the way LoadASRArtifact/LoadDetectArtifacts
// already override their own config fields (brief, Part B item 3: "model from the magazine/
// loadout path, digest pinned"). A VLM that fails to construct (bad endpoint, no model) logs and
// leaves Engine.VLM nil — keyframe description simply does not run, never a fatal boot error,
// since fusion and rules are useful on their own.
func buildFuseEngine(cfg Config, roster *voice.Roster) *fuse.Engine {
	fcfg := fuse.Config{
		MaxJoinDistanceM: cfg.Fuse.MaxJoinDistanceM, MaxJoinTimeGapS: cfg.Fuse.MaxJoinTimeGapS,
		NetSilentMinutes: cfg.Fuse.NetSilentMinutes, FeedStaleSeconds: cfg.Fuse.FeedStaleSeconds,
	}
	for _, a := range cfg.Fuse.Areas {
		fcfg.Areas = append(fcfg.Areas, fuse.Area{Name: a.Name, CenterLat: a.CenterLat, CenterLon: a.CenterLon, RadiusM: a.RadiusM})
	}

	vlmModel, vlmDigest := cfg.Fuse.VLMModel, cfg.Fuse.VLMDigest
	if loadoutPath := inference.ResolveLoadoutPath(); loadoutPath != "" {
		if a, err := inference.LoadVLMArtifact(loadoutPath); err != nil {
			log.Fatalf("braind: fuse: loadout %q: %v", loadoutPath, err)
		} else if a != nil {
			vlmModel, vlmDigest = a.OllamaTag, a.Digest
			log.Printf("braind: fuse: VLM model pinned via loadout %q", loadoutPath)
		}
	}

	e := &fuse.Engine{Config: fcfg, Roster: roster}
	if vlmModel != "" {
		vlm, err := fuse.NewVLMClient(cfg.Fuse.VLMEndpoint, vlmModel, vlmDigest)
		if err != nil {
			log.Printf("braind: fuse: VLM client: %v (keyframe description disabled)", err)
		} else {
			e.VLM = vlm
		}
	}
	return e
}

// buildAnalystClient assembles internal/analyst.Client from config, with the loadout's pinned
// (tag, digest) overriding the config's Analyst fields exactly the way buildFuseEngine's VLM
// wiring already does (brief item 1: "model from the magazine/loadout path, digest pinned, fails
// closed on mismatch"). An empty model disables /v1/ask and /v1/report entirely (handleAsk/
// handleReport answer 503, never a fatal boot error — the rest of brain is useful without an
// analyst). A wrong-digest pin refuses construction (G-ANA-7) and is logged, not fatal to boot,
// the same posture a bad VLM endpoint already takes.
//
// Round-7 Fix 2 (ops/phase-6/BRIEF-R7.md): also activates the claim-support veto's NLI
// entailer from the SAME loadout, before the analyst client is handed back — fails CLOSED
// (brief: "pin it through the loadout path (fails closed)"): without a verified entailer,
// checkEntailment refuses every claim (analyst.go's own doc comment), so serving /v1/ask or
// /v1/report in that state would silently degrade to "every question comes back UNKNOWN" rather
// than loudly refusing to serve at all — the SAME "log and disable the feature, never a fatal
// boot error" posture this function already takes for a bad analyst-model digest, applied here to
// the entailer instead of to the analyst model. closeEntailer is returned so main can release the
// out-of-process specialist on shutdown; it is a no-op (nil) when the entailer never activated.
func buildAnalystClient(cfg Config) (*analyst.Client, func() error) {
	model, digest := cfg.Analyst.Model, cfg.Analyst.Digest
	loadoutPath := inference.ResolveLoadoutPath()
	if loadoutPath != "" {
		if a, err := inference.LoadAnalystArtifact(loadoutPath); err != nil {
			log.Fatalf("braind: analyst: loadout %q: %v", loadoutPath, err)
		} else if a != nil {
			model, digest = a.OllamaTag, a.Digest
			log.Printf("braind: analyst: model pinned via loadout %q", loadoutPath)
		}
	}
	if model == "" {
		return nil, nil
	}
	c, err := analyst.New(cfg.Analyst.Endpoint, model, digest)
	if err != nil {
		log.Printf("braind: analyst: client: %v (/v1/ask and /v1/report disabled)", err)
		return nil, nil
	}

	closeEntailer, ok, err := analyst.ActivateEntailer(loadoutPath)
	if err != nil {
		log.Printf("braind: analyst: entailer: %v (/v1/ask and /v1/report disabled — fails closed, round-7 Fix 2)", err)
		return nil, nil
	}
	if !ok {
		log.Printf("braind: analyst: loadout %q has no entail block — /v1/ask and /v1/report disabled "+
			"(the claim-support veto requires the NLI entailer, round-7 Fix 2; it is not provisioned)", loadoutPath)
		return nil, nil
	}
	log.Printf("braind: analyst: NLI entailer activated via loadout %q", loadoutPath)
	return c, closeEntailer
}

// runFuseEngine re-scans the store on a fixed interval until ctx is cancelled — the fusion
// engine's own clock, independent of any door's event rate, so a quiet store still eventually
// fires net_silent/feed_stale.
func runFuseEngine(ctx context.Context, e *fuse.Engine, store *obs.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stats, err := e.Scan(ctx, store, time.Now())
			if err != nil {
				log.Printf("braind: fuse: scan: %v", err)
				continue
			}
			if stats.Appended > 0 {
				log.Printf("braind: fuse: scan appended=%d skipped=%d rejected=%d", stats.Appended, stats.Skipped, stats.Rejected)
			}
		}
	}
}

func pumpKafka(ctx context.Context, d *kafka.Door, store *obs.Store) {
	for {
		select {
		case <-ctx.Done():
			return
		case in := <-d.Items:
			if _, err := store.Append(ctx, in); err != nil {
				d.Stats.Rejected.Add(1)
				msg := err.Error()
				d.Stats.LastRejection.Store(&msg)
			}
		}
	}
}
