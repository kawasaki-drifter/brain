package mumble

import (
	"net"
	"sync/atomic"
	"time"
)

// Stats is the per-connection counter block read by /v1/status and by G-VOX-3's gate test.
//
// HandshakeBytes/PostHandshakeBytesTotal are counted at countingConn, BELOW the TLS layer —
// content-blind, exactly internal/door/tak's countingConn pattern (total ciphertext bytes sent,
// split only on "has the handshake finished yet", never on what a byte says). ProtocolBytes/
// AudioBytesSent are counted at writeFrame (client.go), ABOVE the TLS layer, classified by the
// msgType writeFrame was actually called with — which is the earliest point the PLAINTEXT
// message type exists at all. A counter at countingConn cannot classify by content the way
// internal/door/tak's can: TAK sends plaintext CoT XML before wrapping in TLS at a layer this
// package's countingConn mirrors, but by the time bytes reach a *Conn-wrapping countingConn
// here, tls.Conn has already encrypted them — there is no Mumble frame header left to read, only
// a TLS record header. (Found and fixed during this phase's own mutant verification: an earlier
// version of this file tried to peek at a frame type byte post-encryption and silently
// misclassified every frame as "not audio" — ops/phase-3/BUILD-REPORT.md.)
//
// PostHandshakeBytesTotal is NOT expected to equal ProtocolBytes+AudioBytesSent — TLS record
// framing and AEAD overhead make ciphertext larger than plaintext, so the two layers' totals
// legitimately diverge (tried asserting equality during this phase's own mutant verification
// and reverted it — ops/phase-3/BUILD-REPORT.md). A write that bypassed writeFrame's
// classification is instead caught statically: scripts/gate-prd1.sh's existing write-family
// scan covers internal/door/mumble already, and the one line that calls c.raw.Write is the only
// gate-prd1-allow-marked line in this package — any other .Write call fails that scan. The
// dynamic check for "V7" (REVIEW-BRIEF.md: "an audio send added via a path the static grep does
// not name") is the double's OWN independent count in the gate test, which is content-aware
// because it decrypts inside its own TLS session rather than guessing at ciphertext the way an
// equality check here would have to.
type Stats struct {
	Connected     atomic.Bool
	LastEvent     atomic.Int64 // unix nanos, voice packet or control message received
	EventsIn      atomic.Int64 // voice observations emitted
	Rejected      atomic.Int64
	LastRejection atomic.Pointer[string]

	HandshakeBytes          atomic.Int64 // TLS handshake only, before the Mumble control protocol starts
	PostHandshakeBytesTotal atomic.Int64 // every byte written after the handshake, content-blind (countingConn)
	ProtocolBytes           atomic.Int64 // every writeFrame call whose msgType is NOT UDPTunnel (1)
	AudioBytesSent          atomic.Int64 // every writeFrame call whose msgType IS UDPTunnel (1) — must stay 0 (G-VOX-3)
}

// countingConn wraps a net.Conn so every byte brain writes is counted, with the wrapped
// connection held in an unexported, non-embedded field — internal/door/tak's lesson (REVIEW.md
// finding 2): an embedded net.Conn is promoted and reachable under its own name by anything in
// this package, which defeats the wrapping as surely as a surviving unwrapped local.
type countingConn struct {
	conn          net.Conn
	stats         *Stats
	handshakeDone atomic.Bool
}

func newCountingConn(raw net.Conn, stats *Stats) *countingConn {
	return &countingConn{conn: raw, stats: stats}
}

func (c *countingConn) Read(b []byte) (int, error) { return c.conn.Read(b) }

func (c *countingConn) Write(b []byte) (int, error) {
	n, err := c.conn.Write(b) // gate-prd1-allow: the one write path on this connection; counted below
	if c.handshakeDone.Load() {
		c.stats.PostHandshakeBytesTotal.Add(int64(n))
	} else {
		c.stats.HandshakeBytes.Add(int64(n))
	}
	return n, err
}

func (c *countingConn) markHandshakeDone() { c.handshakeDone.Store(true) }

func (c *countingConn) Close() error                       { return c.conn.Close() }
func (c *countingConn) LocalAddr() net.Addr                { return c.conn.LocalAddr() }
func (c *countingConn) RemoteAddr() net.Addr               { return c.conn.RemoteAddr() }
func (c *countingConn) SetDeadline(t time.Time) error      { return c.conn.SetDeadline(t) }
func (c *countingConn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *countingConn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }
