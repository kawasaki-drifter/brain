package mumble

import "fmt"

// mumbleVarintDecode reads Mumble's OWN variable-length integer encoding — distinct from
// protobuf's LEB128 (wire.go's putUvarint/decodeFields) — used only inside a UDPTunnel audio
// packet's header (session, sequence, length-with-terminator-bit). The bit layout below is the
// public Mumble protocol's wire format (confirmed against gumble's varint package purely as a
// reference while writing this, never imported — see wire.go's package doc for why this package
// does not depend on gumble).
//
// DECODE ONLY: this package reads audio, never sends it, so there is no encoder here. The
// harness sender that plays synthetic audio INTO a test Mumble server (internal/testharness) has
// its own, separate encoder — duplicated rather than shared, so that this package's own source
// contains no function capable of producing a UDPTunnel payload at all (phase-2's lesson:
// internal/door/tak's write-family audit works best when the thing it must never do is not just
// unused but structurally absent).
func mumbleVarintDecode(b []byte) (value int64, n int) {
	if len(b) == 0 {
		return 0, 0
	}
	switch {
	case b[0]&0x80 == 0:
		return int64(b[0]), 1
	case b[0]&0xC0 == 0x80 && len(b) >= 2:
		return int64(b[0]&0x3F)<<8 | int64(b[1]), 2
	case b[0]&0xE0 == 0xC0 && len(b) >= 3:
		return int64(b[0]&0x1F)<<16 | int64(b[1])<<8 | int64(b[2]), 3
	case b[0]&0xF0 == 0xE0 && len(b) >= 4:
		return int64(b[0]&0xF)<<24 | int64(b[1])<<16 | int64(b[2])<<8 | int64(b[3]), 4
	case b[0]&0xFC == 0xF0 && len(b) >= 5:
		return int64(uint32(b[1])<<24 | uint32(b[2])<<16 | uint32(b[3])<<8 | uint32(b[4])), 5
	case b[0]&0xFC == 0xF4 && len(b) >= 9:
		v := uint64(0)
		for i := 1; i <= 8; i++ {
			v = v<<8 | uint64(b[i])
		}
		return int64(v), 9
	case b[0]&0xFC == 0xF8:
		v, n := mumbleVarintDecode(b[1:])
		if n == 0 {
			return 0, 0
		}
		return -v, n + 1
	case b[0]&0xFC == 0xFC:
		return ^int64(b[0] & 0x03), 1
	default:
		return 0, 0
	}
}

// audioCodecOpus is the UDPTunnel header's top-3-bit codec-type value for Opus (the only codec
// this package decodes — brief item 2: Opus only, no CELT/Speex fallback).
const audioCodecOpus = 4

// handleUDPTunnel parses one server->client voice packet (Mumble wire format: 1 header byte,
// varint session, varint sequence, varint length-with-bit-13-terminator-flag, then that many
// raw Opus bytes) and forwards it to OnAudio. Anything not shaped this way, or not Opus, is
// dropped and counted as rejected rather than guessed at.
func (c *Client) handleUDPTunnel(payload []byte) {
	if len(payload) < 1 {
		c.reject("mumble: empty UDPTunnel payload")
		return
	}
	codecType := (payload[0] >> 5) & 0x7
	if codecType != audioCodecOpus {
		c.reject(fmt.Sprintf("mumble: non-opus audio codec type (header=0x%02x len=%d)", payload[0], len(payload)))
		return
	}
	rest := payload[1:]

	session, n := mumbleVarintDecode(rest)
	if n <= 0 {
		c.reject("mumble: truncated UDPTunnel session field")
		return
	}
	rest = rest[n:]

	seq, n := mumbleVarintDecode(rest)
	if n <= 0 {
		c.reject("mumble: truncated UDPTunnel sequence field")
		return
	}
	rest = rest[n:]

	length, n := mumbleVarintDecode(rest)
	if n <= 0 {
		c.reject("mumble: truncated UDPTunnel length field")
		return
	}
	rest = rest[n:]

	final := length&0x2000 != 0
	audioLen := int(length &^ 0x2000)
	if audioLen < 0 || audioLen > len(rest) {
		c.reject("mumble: UDPTunnel length field exceeds payload")
		return
	}
	opusFrame := append([]byte(nil), rest[:audioLen]...)

	c.Stats.EventsIn.Add(1)
	if c.OnAudio != nil {
		c.OnAudio(uint32(session), c.UserName(uint32(session)), uint64(seq), opusFrame, final)
	}
}

func (c *Client) reject(reason string) {
	c.Stats.Rejected.Add(1)
	c.Stats.LastRejection.Store(&reason)
}
