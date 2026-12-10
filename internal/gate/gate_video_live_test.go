// G-VID-3's live, automated half (phase-4 round 2, fix 3.1). The hermetic checks — gate-prd3.sh's
// grep and TestGateVID3_FFmpegArgsNeverPublish's argv assertion, both in gate_video_test.go — only
// prove no publish-shaped ARGV is ever CONSTRUCTED; REVIEW.md's mutant D7 (a goroutine that
// net.Dial's the RTSP host directly and hand-assembles an ANNOUNCE-shaped request one byte at a
// time, never touching exec.Command/BuildFFmpegArgs or any forbidden literal token) sailed through
// both unchanged. This file closes that gap from the other side: point the REAL
// internal/door/video.Door (REAL ffmpeg subprocess) at a recording TCP proxy sitting in front of
// the real brain-mediamtx testbed container, and inspect what RTSP methods the real session
// actually put on the wire — a check no amount of source-text review of this package can be
// dodged by, because it does not read internal/door/video's source at all.
//
// Needs, as an explicit environment precondition (scripts/gate-video-live.sh brings this up):
//   - a real brain-mediamtx container reachable at 127.0.0.1:8554 (`make video-testbed-up`)
//   - a real ffmpeg publisher looping testdata/video/clip.ts into rtsp://127.0.0.1:8554/gate-vid3-live
//     (`go run ./cmd/videopub -rtsp-url rtsp://127.0.0.1:8554/gate-vid3-live`)
//
// Per the phase-4 round-2 brief: "If the testbed is not up, the gate fails, it does not skip." This
// test therefore treats an empty or incomplete capture as a hard failure, never a t.Skip.
package gate

import (
	"bytes"
	"context"
	"regexp"
	"testing"
	"time"

	"brain/internal/door/video"
	"brain/internal/testharness"
)

var rtspClientRequestLineRE = regexp.MustCompile(`(?m)^([A-Z_]+) [^\r\n]* RTSP/\d\.\d\r\n`)

// parseRTSPClientMethods returns every RTSP method the client side sent (in order), plus whether
// any byte AFTER the first PLAY request looks like an RTSP interleaved binary frame (the '$'
// marker, RFC 2326 §10.12) — the shape RTP payload data takes when it shares a TCP connection with
// RTSP control traffic. A pulling client must never originate one: it only ever receives them.
func parseRTSPClientMethods(data []byte) (methods []string, binaryFrameAfterPlay bool) {
	locs := rtspClientRequestLineRE.FindAllSubmatchIndex(data, -1)
	playLineEnd := -1
	for _, loc := range locs {
		method := string(data[loc[2]:loc[3]])
		methods = append(methods, method)
		if method == "PLAY" && loc[1] > playLineEnd {
			playLineEnd = loc[1]
		}
	}
	if playLineEnd >= 0 && bytes.Contains(data[playLineEnd:], []byte{0x24}) { // '$'
		return methods, true
	}
	return methods, false
}

func TestLiveVID3_RealFFmpegNeverSendsPublishMethods(t *testing.T) {
	const upstream = "127.0.0.1:8554"
	const streamPath = "gate-vid3-live"

	proxy, err := testharness.StartRTSPRecordingProxy(upstream)
	if err != nil {
		t.Fatalf("start recording proxy in front of %s: %v", upstream, err)
	}
	defer proxy.Close()

	store := newMemBlobStore()
	d := video.New(video.Config{
		StreamID:          streamPath,
		RTSPURL:           "rtsp://" + proxy.Addr() + "/" + streamPath,
		Width:             1920,
		Height:            1080,
		FPS:               5,
		DetectRate:        5,
		MaxTrackAgeFrames: 15,
		IoUThreshold:      0.2,
		// Detector left nil: this test is only about what crosses the RTSP wire, not detection.
	})

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	d.Run(ctx, store) // blocks until ctx times out (or ffmpeg exits on its own)

	clientBytes := proxy.ClientBytes()
	if len(clientBytes) == 0 {
		t.Fatal("no bytes captured in the client->server direction at all — this gate FAILS, it " +
			"does not skip: is brain-mediamtx up at 127.0.0.1:8554 with 'gate-vid3-live' being " +
			"published? (`make video-testbed-up` + `go run ./cmd/videopub " +
			"-rtsp-url rtsp://127.0.0.1:8554/gate-vid3-live`, or run `./scripts/gate-video-live.sh` " +
			"which does both)")
	}

	methods, binaryFrameAfterPlay := parseRTSPClientMethods(clientBytes)
	if len(methods) == 0 {
		t.Fatalf("bytes were captured (%d) but none parsed as an RTSP request line — capture: %q", len(clientBytes), clientBytes)
	}

	allowed := map[string]bool{
		"OPTIONS": true, "DESCRIBE": true, "SETUP": true,
		"PLAY": true, "GET_PARAMETER": true, "TEARDOWN": true,
	}
	seen := map[string]bool{}
	for _, m := range methods {
		seen[m] = true
		if !allowed[m] {
			t.Errorf("RTSP method %q sent by brain's real ffmpeg pull is not on the subscribe-only allow-list %v: all methods seen %v", m, allowed, methods)
		}
	}
	if !seen["SETUP"] || !seen["PLAY"] {
		t.Errorf("expected at least SETUP and PLAY among the captured methods, got %v — capture may be incomplete (testbed not actually serving 'gate-vid3-live'?)", methods)
	}
	if binaryFrameAfterPlay {
		t.Error("client->server stream contains an RTSP interleaved binary frame marker ('$') after PLAY — " +
			"brain's pull side must never send payload bytes on this connection, only RTSP control requests")
	}
}
