package testharness

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// MumbleServerDouble is a minimal, hermetic stand-in for a Murmur server: just enough of the
// legacy wire protocol (same shape internal/door/mumble speaks — see that package's client.go
// comment on why it declares protocol 1.3.0) for the REAL, UNMODIFIED Door/Client to connect,
// join a channel, and receive synthetic audio, with no live container needed. This is
// internal/door/tak's TAKServerDouble pattern, carried over for the voice lane: G-VOX-3 (zero
// audio bytes sent) is measured HERE, at the double's own counted read of every byte the client
// writes, independent of the client's own self-reported Stats — "counted at the wrapper" from
// the OUTSIDE, the same trust-but-verify shape TestGateOBS5_ZeroBytesToServer uses.
type MumbleServerDouble struct {
	ln   net.Listener
	conn net.Conn
	mu   sync.Mutex

	// BytesByType counts every byte the connected client has written, bucketed by the 2-byte
	// frame type field read directly off the wire — content-classified, like
	// internal/door/mumble's own countingConn, but from the receiving end instead of the
	// sending end, so a bug in that package's own counter cannot hide from this one.
	ProtocolBytes atomic.Int64
	AudioBytes    atomic.Int64
}

func StartMumbleServerDouble(cert tls.Certificate) (*MumbleServerDouble, error) {
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		return nil, err
	}
	return &MumbleServerDouble{ln: ln}, nil
}

func (d *MumbleServerDouble) Addr() string { return d.ln.Addr().String() }
func (d *MumbleServerDouble) Close() error {
	if d.conn != nil {
		d.conn.Close()
	}
	return d.ln.Close()
}

// channels this double offers — fixed, matching what internal/door/mumble's Config.Channel
// needs to resolve ("Patrol-Net" in the gate tests).
var doubleChannels = []struct {
	id   uint32
	name string
}{
	{0, "Root"},
	{1, "Patrol-Net"},
}

// Accept performs the TLS accept/handshake and the Mumble Version/Authenticate/ServerSync
// handshake, then starts a background reader that classifies and counts every byte the client
// sends (ProtocolBytes/AudioBytes) for the life of the connection. It returns once the client's
// own session is known, i.e. once JoinConfiguredChannel can safely be called by the caller.
func (d *MumbleServerDouble) Accept() error {
	conn, err := d.ln.Accept()
	if err != nil {
		return err
	}
	tlsConn := conn.(*tls.Conn)
	if err := tlsConn.Handshake(); err != nil {
		return fmt.Errorf("testharness: mumble double TLS handshake: %w", err)
	}
	d.conn = tlsConn

	// Read the client's Version + Authenticate (ignored content — this double accepts any
	// username/password) before replying, mirroring a real server's own sequencing.
	for i := range 2 {
		if _, _, err := d.readFrameUnlocked(); err != nil {
			return fmt.Errorf("testharness: mumble double reading handshake frame %d: %w", i, err)
		}
	}

	for _, ch := range doubleChannels {
		var buf []byte
		buf = pbVarint(buf, 1, uint64(ch.id))
		buf = pbString(buf, 3, ch.name)
		if err := d.writeFrameUnlocked(7, buf); err != nil { // ChannelState
			return err
		}
	}

	const clientSession = 1 // this double serves exactly one client connection, always session 1
	var sync []byte
	sync = pbVarint(sync, 1, uint64(clientSession))
	if err := d.writeFrameUnlocked(5, sync); err != nil { // ServerSync
		return err
	}

	go d.readLoop()
	return nil
}

// AnnounceUser sends the UserState a real server broadcasts when a user is present, so the
// client's UserName(session) resolves — internal/door/mumble.handleUDPTunnel looks this up for
// every audio frame, exactly as it would against a real Murmur.
func (d *MumbleServerDouble) AnnounceUser(session uint32, name string) error {
	var buf []byte
	buf = pbVarint(buf, 1, uint64(session))
	buf = pbString(buf, 3, name)
	buf = pbVarint(buf, 5, 1) // channel_id: Patrol-Net
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.writeFrameUnlocked(9, buf) // UserState
}

// SendAudioFrame writes one server->client UDPTunnel frame — the shape that DOES carry a
// session (unlike the client->server shape MumbleSender.sendAudioFrame writes), per
// internal/door/mumble/audio.go's handleUDPTunnel.
func (d *MumbleServerDouble) SendAudioFrame(session uint32, seq uint64, opusPacket []byte, final bool) error {
	header := byte(4 << 5) // Opus, target 0
	var payload []byte
	payload = append(payload, header)
	payload = mumbleVarintEncode(payload, int64(session))
	payload = mumbleVarintEncode(payload, int64(seq))
	length := int64(len(opusPacket))
	if final {
		length |= 0x2000
	}
	payload = mumbleVarintEncode(payload, length)
	payload = append(payload, opusPacket...)
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.writeFrameUnlocked(1, payload) // UDPTunnel
}

// SendTalkSpurt announces the user (if not already) and sends a full sequence of frames with
// the terminator bit on the last one, paced frameInterval apart.
func (d *MumbleServerDouble) SendTalkSpurt(session uint32, userName string, opusPackets [][]byte, frameInterval time.Duration) error {
	if err := d.AnnounceUser(session, userName); err != nil {
		return err
	}
	time.Sleep(10 * time.Millisecond)
	for i, pkt := range opusPackets {
		final := i == len(opusPackets)-1
		if err := d.SendAudioFrame(session, uint64(i), pkt, final); err != nil {
			return err
		}
		if !final && frameInterval > 0 {
			time.Sleep(frameInterval)
		}
	}
	return nil
}

// readLoop classifies and counts every byte the connected client sends, for the life of the
// connection — this is G-VOX-3's independent, external measurement.
func (d *MumbleServerDouble) readLoop() {
	for {
		msgType, payload, err := d.readFrameUnlocked()
		if err != nil {
			return
		}
		total := int64(6 + len(payload))
		if msgType == 1 {
			d.AudioBytes.Add(total)
		} else {
			d.ProtocolBytes.Add(total)
		}
	}
}

func (d *MumbleServerDouble) writeFrameUnlocked(msgType int, payload []byte) error {
	frame := make([]byte, 6+len(payload))
	binary.BigEndian.PutUint16(frame[0:2], uint16(msgType))
	binary.BigEndian.PutUint32(frame[2:6], uint32(len(payload)))
	copy(frame[6:], payload)
	_, err := d.conn.Write(frame)
	return err
}

func (d *MumbleServerDouble) readFrameUnlocked() (int, []byte, error) {
	var header [6]byte
	if _, err := io.ReadFull(d.conn, header[:]); err != nil {
		return 0, nil, err
	}
	msgType := int(binary.BigEndian.Uint16(header[0:2]))
	length := binary.BigEndian.Uint32(header[2:6])
	payload := make([]byte, length)
	if _, err := io.ReadFull(d.conn, payload); err != nil {
		return 0, nil, err
	}
	return msgType, payload, nil
}
