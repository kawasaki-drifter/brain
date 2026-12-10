package testharness

import (
	"fmt"
)

// OggOpusPackets extracts the raw Opus packets from an Ogg Opus file (RFC 3533 pages, RFC 7845
// mapping: the first two packets are OpusHead/OpusTags headers, every packet after that is one
// Opus audio packet). This exists so the test/demo sender (above) can feed the audio
// `say`+`ffmpeg` produce (testdata/voice) into brain-murmur as individual UDPTunnel frames,
// exactly as a real Mumble client's own Opus packets would arrive.
func OggOpusPackets(data []byte) ([][]byte, error) {
	var packets [][]byte
	var current []byte
	pending := false

	for len(data) > 0 {
		if len(data) < 27 || string(data[0:4]) != "OggS" {
			return nil, fmt.Errorf("testharness: not an Ogg page (or trailing garbage) at offset")
		}
		headerType := data[5]
		numSegments := int(data[26])
		if len(data) < 27+numSegments {
			return nil, fmt.Errorf("testharness: truncated Ogg segment table")
		}
		segTable := data[27 : 27+numSegments]
		payloadStart := 27 + numSegments
		pos := payloadStart

		continued := headerType&0x01 != 0
		if continued && pending {
			// First segment of this page continues the packet started on the previous page —
			// current already holds its bytes so far; just keep appending.
		} else {
			current = nil
		}

		for i, segLen := range segTable {
			seg := data[pos : pos+int(segLen)]
			pos += int(segLen)
			current = append(current, seg...)
			if segLen < 255 {
				packets = append(packets, current)
				current = nil
				pending = false
			} else {
				pending = true
			}
			_ = i
		}
		if pos > len(data) {
			return nil, fmt.Errorf("testharness: Ogg page overruns buffer")
		}
		data = data[pos:]
	}

	if len(packets) < 2 {
		return nil, fmt.Errorf("testharness: expected at least OpusHead+OpusTags, got %d packets", len(packets))
	}
	return packets[2:], nil // drop OpusHead, OpusTags — the rest are audio packets
}
