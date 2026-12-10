package mumble

import (
	"encoding/binary"
	"net"
	"sync/atomic"
	"time"
)

// Stats is the per-connection counter block read by /v1/status and by G-VOX-3's gate test. It
// mirrors internal/door/tak's countingConn split (handshake vs post-handshake) with one addition:
// post-handshake bytes are further split into protocol (everything this package legitimately
// sends: Version, Authenticate, Ping, the one UserState that joins a channel and sets self-mute)
// and audio (a type-1 UDPTunnel frame) — classified from the WIRE BYTES THEMSELVES at the one
// Write call every frame goes through (writeFrame, below), not from which function happened to
// call it. That is deliberate: internal/door/tak's REVIEW.md finding 2 showed a counter keyed to
// "which code path called me" can be bypassed by a new call site the static grep does not know
// the name of (the review brief's V7 names exactly this for this package); a counter keyed to
// "what does this frame's own type byte say" has no such blind spot, because classification does
// not care how the bytes reached Write — only what they are shaped as.
type Stats struct {
	Connected    atomic.Bool
	LastEvent    atomic.Int64 // unix nanos, voice packet or control message received
	EventsIn     atomic.Int64 // voice observations emitted
	Rejected     atomic.Int64
	LastRejection atomic.Pointer[string]

	HandshakeBytes   atomic.Int64 // TLS handshake only, before the Mumble control protocol starts
	ProtocolBytes    atomic.Int64 // every post-handshake frame whose type is NOT UDPTunnel (1)
	AudioBytesSent    atomic.Int64 // every post-handshake frame whose type IS UDPTunnel (1) — must stay 0 for the life of the process (G-VOX-3)
}

// countingConn wraps a net.Conn so every byte brain writes is counted and classified, with the
// wrapped connection held in an unexported, non-embedded field — internal/door/tak's lesson
// (REVIEW.md finding 2): an embedded net.Conn is promoted and reachable under its own name by
// anything in this package, which defeats the wrapping as surely as a surviving unwrapped local.
type countingConn struct {
	conn          net.Conn
	stats         *Stats
	handshakeDone atomic.Bool

	// pending tracks a frame whose header has already been classified, when a single logical
	// frame is split across more than one Write call. writeFrame (client.go) always issues ONE
	// Write per frame with the 6-byte header and payload concatenated, so in brain's own code
	// this never triggers — it exists so a frame arriving split some other way (a future call
	// site, exactly what V7 asks about) is still classified correctly rather than silently
	// mis-bucketed as a fresh header.
	pendingAudio     bool
	pendingRemaining int
}

func newCountingConn(raw net.Conn, stats *Stats) *countingConn {
	return &countingConn{conn: raw, stats: stats}
}

func (c *countingConn) Read(b []byte) (int, error) { return c.conn.Read(b) }

func (c *countingConn) Write(b []byte) (int, error) {
	n, err := c.conn.Write(b) // gate-prd1-allow: the one write path on this connection; classified below
	c.account(b[:n])
	return n, err
}

// account classifies written bytes into HandshakeBytes (pre-handshake) or ProtocolBytes/
// AudioBytesSent (post-handshake, by the frame type byte). It is content-driven, not
// caller-driven: it reads the Mumble frame header (2-byte big-endian type) out of the bytes
// actually being written, so it classifies correctly regardless of which function in this
// package produced them.
func (c *countingConn) account(b []byte) {
	if !c.handshakeDone.Load() {
		c.stats.HandshakeBytes.Add(int64(len(b)))
		return
	}
	for len(b) > 0 {
		if c.pendingRemaining > 0 {
			take := c.pendingRemaining
			if take > len(b) {
				take = len(b)
			}
			if c.pendingAudio {
				c.stats.AudioBytesSent.Add(int64(take))
			} else {
				c.stats.ProtocolBytes.Add(int64(take))
			}
			c.pendingRemaining -= take
			b = b[take:]
			continue
		}
		if len(b) < 6 {
			// Not enough bytes left in this call to read a header. Brain's own writeFrame never
			// does this (one Write per whole frame); treat the remainder conservatively as
			// protocol so a short, non-frame-shaped write can never be hidden as audio.
			c.stats.ProtocolBytes.Add(int64(len(b)))
			return
		}
		msgType := binary.BigEndian.Uint16(b[0:2])
		length := binary.BigEndian.Uint32(b[2:6])
		audio := msgType == msgUDPTunnel
		header := int64(6)
		if audio {
			c.stats.AudioBytesSent.Add(header)
		} else {
			c.stats.ProtocolBytes.Add(header)
		}
		b = b[6:]
		remaining := int(length)
		take := remaining
		if take > len(b) {
			take = len(b)
		}
		if audio {
			c.stats.AudioBytesSent.Add(int64(take))
		} else {
			c.stats.ProtocolBytes.Add(int64(take))
		}
		b = b[take:]
		if remaining > take {
			c.pendingAudio = audio
			c.pendingRemaining = remaining - take
		}
	}
}

func (c *countingConn) markHandshakeDone() { c.handshakeDone.Store(true) }

func (c *countingConn) Close() error                       { return c.conn.Close() }
func (c *countingConn) LocalAddr() net.Addr                { return c.conn.LocalAddr() }
func (c *countingConn) RemoteAddr() net.Addr               { return c.conn.RemoteAddr() }
func (c *countingConn) SetDeadline(t time.Time) error      { return c.conn.SetDeadline(t) }
func (c *countingConn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *countingConn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }
