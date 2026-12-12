// videopub plays the committed synthetic clip, on a loop, into a running brain-mediamtx RTSP
// server, and sends the scenario's KLV as a paced sidecar UDP stream — phase-4 brief item 1's
// "brain-mediamtx container publishing the clip as a live stream ... on a loop". It never talks
// to brain directly; it plays the part of the media server's own publisher, which is the only
// reason this binary is allowed to construct an RTSP ANNOUNCE/RECORD (see internal/testharness's
// package doc and G-PRD-1's exclusion of cmd/replay — this is that same exclusion, extended).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"time"

	"brain/internal/testharness"
)

// posesFile mirrors cmd/auairgen's own posesFile shape exactly (phase-5 addition, Part A item 4):
// an ordered KLVPose list and the frame rate to pace sends at, for a real (not synthetic) clip's
// own telemetry.
type posesFile struct {
	FPS   float64               `json:"fps"`
	Poses []testharness.KLVPose `json:"poses"`
}

func loadPoses(path string) ([]testharness.KLVPose, float64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	var pf posesFile
	if err := json.Unmarshal(raw, &pf); err != nil {
		return nil, 0, err
	}
	return pf.Poses, pf.FPS, nil
}

func main() {
	rtspURL := flag.String("rtsp-url", "rtsp://127.0.0.1:8554/patrol-1", "where to PUBLISH the clip (mediamtx's own ingest path)")
	klvAddr := flag.String("klv-addr", "127.0.0.1:9999", "UDP address to send the KLV sidecar to (brain's door.Config.KLVListenAddr)")
	clipFile := flag.String("clip", "testdata/video/clip.ts", "the rendered clip to publish")
	posesJSON := flag.String("poses-json", "", "optional: a posesFile JSON (cmd/auairgen's own output) to send as KLV instead of the synthetic scenario's own poses")
	klvRate := flag.Float64("klv-rate", 0, "cap KLV sends to this many packets/sec, looping the same pose list more slowly (0 = the clip's own native pose rate); phase-7 brief item 5's demo uses this to keep an indefinitely-looping clip's telemetry from, over several minutes, outnumbering and aging the analyst's sparse text evidence out of internal/analyst/retrieve.go's most-recent-N window — a harness-side pacing choice, not a retrieval change")
	flag.Parse()

	var poses []testharness.KLVPose
	fps := 0.0
	if *posesJSON != "" {
		var err error
		poses, fps, err = loadPoses(*posesJSON)
		if err != nil {
			fmt.Fprintln(os.Stderr, "videopub: loading -poses-json:", err)
			os.Exit(1)
		}
	}
	if *klvRate > 0 {
		fps = *klvRate
	}

	errCh := make(chan error, 2)
	go func() { errCh <- publishLoop(*clipFile, *rtspURL) }()
	go func() { errCh <- klvLoop(*klvAddr, poses, fps) }()

	fmt.Printf("videopub: publishing %s to %s, KLV sidecar to %s (ctrl-C to stop)\n", *clipFile, *rtspURL, *klvAddr)
	if err := <-errCh; err != nil {
		fmt.Fprintln(os.Stderr, "videopub:", err)
		os.Exit(1)
	}
}

// publishLoop runs ffmpeg as the clip's RTSP publisher, looping forever. This is the one place in
// the whole repo allowed to construct an RTSP ANNOUNCE/RECORD: it stands in for the media server's
// own ingest publisher, exactly as cmd/replay stands in for the TAK server / hq-streams.
func publishLoop(clipFile, rtspURL string) error {
	cmd := exec.Command("ffmpeg", "-nostdin", "-loglevel", "warning", "-re",
		"-stream_loop", "-1", "-i", clipFile,
		"-c", "copy", "-f", "rtsp", "-rtsp_transport", "tcp", rtspURL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// klvLoop sends poses (the synthetic scenario's own, or -poses-json's real AU-AIR telemetry when
// given) one packet per frame, paced to the clip's own frame rate, looping forever in step with
// publishLoop's "-stream_loop -1".
func klvLoop(addr string, poses []testharness.KLVPose, fps float64) error {
	conn, err := net.Dial("udp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	if poses == nil {
		sc := testharness.GenerateVideoScenario()
		fps = float64(sc.FPS)
		for _, fg := range sc.Frames {
			poses = append(poses, fg.Pose)
		}
	}
	if fps <= 0 {
		fps = 5.0
	}
	frameDur := time.Duration(float64(time.Second) / fps)
	for {
		for _, pose := range poses {
			pkt := testharness.EncodeKLV(pose)
			// Best-effort: a connected UDP socket with no listener yet (brain's door starting up
			// after this publisher, or restarting) reports a send error here, but that must not
			// take the whole publisher down — the video stream keeps looping regardless of
			// whether anything is currently listening for KLV.
			if _, err := conn.Write(pkt); err != nil {
				fmt.Fprintln(os.Stderr, "videopub: klv send:", err)
			}
			time.Sleep(frameDur)
		}
	}
}
