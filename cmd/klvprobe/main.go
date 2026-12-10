// klvprobe is a one-off harness tool for the phase-5 brief's Part A item 3: it reads a raw MISB
// ST 0601 KLV elementary stream (the data-stream PID extracted from an MPEG-TS, e.g. via `ffmpeg
// -map 0:<klv index> -c copy -f data out.bin`), splits it into individual Local Set packets on
// the UAS Datalink LS's own 16-byte UL key, and runs each one through brain's REAL product
// decoder (internal/door/video.DecodeKLV) — reporting what it accepts and rejects, and why. It
// is harness-only code, never reachable from cmd/braind, the same posture as cmd/videogen.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"brain/internal/door/video"
)

// uasLDSKey is the UAS Datalink Local Set's 16-byte Universal Label (MISB ST 0601) — every real
// Local Set packet starts with this, which is how this tool finds packet boundaries in a raw
// elementary stream with no outer framing of its own.
var uasLDSKey = []byte{0x06, 0x0E, 0x2B, 0x34, 0x02, 0x0B, 0x01, 0x01, 0x0E, 0x01, 0x03, 0x01, 0x01, 0x00, 0x00, 0x00}

func main() {
	path := flag.String("in", "", "path to a raw KLV elementary stream (data-stream PID extracted from an MPEG-TS)")
	flag.Parse()
	if *path == "" {
		fmt.Fprintln(os.Stderr, "usage: klvprobe -in <raw-klv.bin>")
		os.Exit(2)
	}

	data, err := os.ReadFile(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "klvprobe:", err)
		os.Exit(1)
	}

	var starts []int
	for i := 0; ; {
		idx := bytes.Index(data[i:], uasLDSKey)
		if idx < 0 {
			break
		}
		starts = append(starts, i+idx)
		i += idx + 1
	}
	if len(starts) == 0 {
		fmt.Println("klvprobe: no UAS Datalink LS Universal Label found anywhere in the file — not MISB ST 0601 KLV")
		return
	}

	accepted, rejected := 0, 0
	for n, s := range starts {
		e := len(data)
		if n+1 < len(starts) {
			e = starts[n+1]
		}
		pkt := data[s:e]
		payload, err := video.DecodeKLV(pkt)
		if err != nil {
			rejected++
			fmt.Printf("packet %d (%d bytes): REJECTED — %v\n", n, len(pkt), err)
			continue
		}
		accepted++
		fmt.Printf("packet %d (%d bytes): accepted — checksum_ok=%v pts=%dms lat=%.5f lon=%.5f alt=%.1fm heading=%.1f pitch=%.1f roll=%.1f tags=%d\n",
			n, len(pkt), payload.ChecksumOK, payload.PTS, payload.SensorLat, payload.SensorLon, payload.SensorAlt,
			payload.PlatformHeading, payload.PlatformPitch, payload.PlatformRoll, len(payload.AllTags))
	}
	fmt.Printf("klvprobe: %d packet(s) found, %d accepted, %d rejected\n", len(starts), accepted, rejected)
}
