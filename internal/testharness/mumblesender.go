// Mumble sender half of package testharness: a client that AUTHENTICATES AND SENDS audio,
// standing in for a real radio operator talking into brain-murmur (phase-3 brief item 3: "a
// harness sender client ... never in cmd/braind's dependency closure"). It intentionally
// duplicates a small amount of handshake/framing logic from internal/door/mumble rather than
// importing it, so that package's own source stays free of any function capable of constructing
// a UDPTunnel (audio) frame at all — see internal/door/mumble/audio.go's package doc.
package testharness

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// MumbleSender is a minimal, SENDING-capable Mumble client. Test/demo only — never imported by
// cmd/braind or any package under internal/door.
type MumbleSender struct {
	conn           net.Conn
	session        uint32
	channelsByName map[string]uint32
	closed         chan struct{}
	writeMu        sync.Mutex
}

// DialMumbleSender connects, authenticates, and waits for the server's initial sync.
func DialMumbleSender(addr string, insecureSkipTLSVerify bool, username, password string) (*MumbleSender, error) {
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: insecureSkipTLSVerify})
	if err != nil {
		return nil, fmt.Errorf("testharness: mumble sender dial: %w", err)
	}
	s := &MumbleSender{conn: conn, channelsByName: map[string]uint32{}, closed: make(chan struct{})}

	var buf []byte
	// Protocol version 1.3.0, not 1.5.0: Mumble 1.5 servers relay audio in a newer, protobuf-
	// based format to any connection that declares protocol >= 1.5, and expect audio SUBMITTED
	// by such a connection in that same new format. This sender (like internal/door/mumble)
	// speaks only the legacy raw UDPTunnel format, so it must declare an old version too, or
	// the server silently drops every frame it submits (found while building this package —
	// recorded in ops/phase-3/BUILD-REPORT.md).
	buf = pbVarint(buf, 1, 1<<16|3<<8)
	buf = pbString(buf, 2, "brain-test-sender")
	buf = pbString(buf, 3, "brain-test-sender")
	buf = pbString(buf, 4, "")
	if err := s.writeFrame(0, buf); err != nil {
		return nil, err
	}

	buf = nil
	buf = pbString(buf, 1, username)
	buf = pbString(buf, 2, password)
	buf = pbBool(buf, 5, true)
	if err := s.writeFrame(2, buf); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		msgType, payload, err := s.readFrame()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return nil, fmt.Errorf("testharness: mumble sender handshake: %w", err)
		}
		switch msgType {
		case 7: // ChannelState
			fields, _ := pbDecode(payload)
			id, _ := pbFieldVarint(fields, 1)
			name, _ := pbFieldString(fields, 3)
			s.channelsByName[name] = uint32(id)
		case 5: // ServerSync
			fields, _ := pbDecode(payload)
			session, _ := pbFieldVarint(fields, 1)
			s.session = uint32(session)
			conn.SetReadDeadline(time.Time{})
			go s.pingLoop() // a sender that never pings gets disconnected by the server as idle
			return s, nil
		case 4: // Reject
			return nil, fmt.Errorf("testharness: mumble sender: server rejected authentication")
		}
	}
	return nil, fmt.Errorf("testharness: mumble sender: sync timed out")
}

// JoinChannel moves the sender into the named channel.
func (s *MumbleSender) JoinChannel(name string) error {
	id, ok := s.channelsByName[name]
	if !ok {
		return fmt.Errorf("testharness: mumble sender: channel %q not found", name)
	}
	var buf []byte
	buf = pbVarint(buf, 1, uint64(s.session))
	buf = pbVarint(buf, 5, uint64(id))
	return s.writeFrame(9, buf) // UserState
}

// SendTalkSpurt sends opusPackets as one talk spurt: sequential UDPTunnel frames, the
// terminator bit set on the last one, paced roughly frameDuration apart (pacing is cosmetic —
// the receiving door segments on the terminator bit, not on wall-clock gaps).
func (s *MumbleSender) SendTalkSpurt(opusPackets [][]byte, frameDuration time.Duration) error {
	for i, pkt := range opusPackets {
		final := i == len(opusPackets)-1
		if err := s.sendAudioFrame(uint64(i), pkt, final); err != nil {
			return err
		}
		if !final {
			time.Sleep(frameDuration)
		}
	}
	return nil
}

func (s *MumbleSender) sendAudioFrame(seq uint64, opusPacket []byte, final bool) error {
	header := byte(4 << 5) // codec type 4 = Opus, target 0
	var payload []byte
	payload = append(payload, header)
	payload = mumbleVarintEncode(payload, int64(seq))
	length := int64(len(opusPacket))
	if final {
		length |= 0x2000
	}
	payload = mumbleVarintEncode(payload, length)
	payload = append(payload, opusPacket...)
	return s.writeFrame(1, payload) // UDPTunnel
}

func (s *MumbleSender) pingLoop() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.closed:
			return
		case now := <-t.C:
			var buf []byte
			buf = pbVarint(buf, 1, uint64(now.UnixMilli()))
			if s.writeFrame(3, buf) != nil { // Ping
				return
			}
		}
	}
}

func (s *MumbleSender) Close() error {
	close(s.closed)
	return s.conn.Close()
}

func (s *MumbleSender) writeFrame(msgType int, payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	frame := make([]byte, 6+len(payload))
	binary.BigEndian.PutUint16(frame[0:2], uint16(msgType))
	binary.BigEndian.PutUint32(frame[2:6], uint32(len(payload)))
	copy(frame[6:], payload)
	_, err := s.conn.Write(frame)
	return err
}

func (s *MumbleSender) readFrame() (int, []byte, error) {
	var header [6]byte
	if _, err := io.ReadFull(s.conn, header[:]); err != nil {
		return 0, nil, err
	}
	msgType := int(binary.BigEndian.Uint16(header[0:2]))
	length := binary.BigEndian.Uint32(header[2:6])
	payload := make([]byte, length)
	if _, err := io.ReadFull(s.conn, payload); err != nil {
		return 0, nil, err
	}
	return msgType, payload, nil
}

// --- tiny protobuf-subset encode/decode, duplicated from internal/door/mumble/wire.go on
// purpose (package doc above explains why this package does not import that one). ---

func pbVarint(buf []byte, field int, v uint64) []byte {
	buf = appendUvarint(buf, uint64(field)<<3)
	return appendUvarint(buf, v)
}
func pbBool(buf []byte, field int, v bool) []byte {
	if v {
		return pbVarint(buf, field, 1)
	}
	return pbVarint(buf, field, 0)
}
func pbString(buf []byte, field int, str string) []byte {
	buf = appendUvarint(buf, uint64(field)<<3|2)
	buf = appendUvarint(buf, uint64(len(str)))
	return append(buf, str...)
}
func appendUvarint(buf []byte, v uint64) []byte {
	var tmp [10]byte
	n := binary.PutUvarint(tmp[:], v)
	return append(buf, tmp[:n]...)
}

type pbField struct {
	varint uint64
	bytes  []byte
}

func pbDecode(data []byte) (map[int][]pbField, error) {
	out := map[int][]pbField{}
	for len(data) > 0 {
		key, n := binary.Uvarint(data)
		if n <= 0 {
			return nil, fmt.Errorf("testharness: short varint")
		}
		data = data[n:]
		field := int(key >> 3)
		wireType := int(key & 0x7)
		switch wireType {
		case 0:
			v, n := binary.Uvarint(data)
			if n <= 0 {
				return nil, fmt.Errorf("testharness: short varint")
			}
			data = data[n:]
			out[field] = append(out[field], pbField{varint: v})
		case 2:
			l, n := binary.Uvarint(data)
			if n <= 0 {
				return nil, fmt.Errorf("testharness: short varint")
			}
			data = data[n:]
			if uint64(len(data)) < l {
				return nil, fmt.Errorf("testharness: short bytes field")
			}
			out[field] = append(out[field], pbField{bytes: data[:l]})
			data = data[l:]
		case 1:
			data = data[8:]
		case 5:
			data = data[4:]
		default:
			return nil, fmt.Errorf("testharness: unsupported wire type %d", wireType)
		}
	}
	return out, nil
}

func pbFieldVarint(fields map[int][]pbField, num int) (uint64, bool) {
	fs := fields[num]
	if len(fs) == 0 {
		return 0, false
	}
	return fs[len(fs)-1].varint, true
}
func pbFieldString(fields map[int][]pbField, num int) (string, bool) {
	fs := fields[num]
	if len(fs) == 0 {
		return "", false
	}
	return string(fs[len(fs)-1].bytes), true
}

// mumbleVarintEncode appends v using Mumble's OWN varint scheme (distinct from protobuf's),
// matching internal/door/mumble/audio.go's mumbleVarintDecode (duplicated here for the same
// reason the rest of this file is duplicated rather than imported).
func mumbleVarintEncode(buf []byte, value int64) []byte {
	switch {
	case value >= 0 && value <= 0x7F:
		return append(buf, byte(value))
	case value >= 0 && value <= 0x3FFF:
		return append(buf, byte((value>>8)&0x3F|0x80), byte(value&0xFF))
	case value >= 0 && value <= 0x1FFFFF:
		return append(buf, byte((value>>16)&0x1F|0xC0), byte((value>>8)&0xFF), byte(value&0xFF))
	case value >= 0 && value <= 0xFFFFFFF:
		return append(buf, byte((value>>24)&0xF|0xE0), byte((value>>16)&0xFF), byte((value>>8)&0xFF), byte(value&0xFF))
	case value >= 0:
		b := append(buf, 0xF0)
		var tmp [4]byte
		binary.BigEndian.PutUint32(tmp[:], uint32(value))
		return append(b, tmp[:]...)
	default:
		// Never needed for audio length/sequence (always non-negative) — included only so this
		// encoder is total over int64, matching the decoder's documented range.
		b := append(buf, 0xF8)
		return mumbleVarintEncode(b, -value)
	}
}
