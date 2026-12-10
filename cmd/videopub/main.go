// videopub plays the committed synthetic clip, on a loop, into a running brain-mediamtx RTSP
// server, and sends the scenario's KLV as a paced sidecar UDP stream — phase-4 brief item 1's
// "brain-mediamtx container publishing the clip as a live stream ... on a loop". It never talks
// to brain directly; it plays the part of the media server's own publisher, which is the only
// reason this binary is allowed to construct an RTSP ANNOUNCE/RECORD (see internal/testharness's
// package doc and G-PRD-1's exclusion of cmd/replay — this is that same exclusion, extended).
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"time"

	"brain/internal/testharness"
)

func main() {
	rtspURL := flag.String("rtsp-url", "rtsp://127.0.0.1:8554/patrol-1", "where to PUBLISH the clip (mediamtx's own ingest path)")
	klvAddr := flag.String("klv-addr", "127.0.0.1:9999", "UDP address to send the KLV sidecar to (brain's door.Config.KLVListenAddr)")
	clipFile := flag.String("clip", "testdata/video/clip.ts", "the rendered clip to publish")
	flag.Parse()

	errCh := make(chan error, 2)
	go func() { errCh <- publishLoop(*clipFile, *rtspURL) }()
	go func() { errCh <- klvLoop(*klvAddr) }()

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

// klvLoop sends the scenario's own KLV, one packet per frame, paced to the clip's own frame rate
// and looping forever in step with publishLoop's "-stream_loop -1".
func klvLoop(addr string) error {
	conn, err := net.Dial("udp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	sc := testharness.GenerateVideoScenario()
	frameDur := time.Second / time.Duration(sc.FPS)
	for {
		for _, fg := range sc.Frames {
			pkt := testharness.EncodeKLV(fg.Pose)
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
