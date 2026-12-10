package mumble

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Config is one Mumble connection: one server, one channel. Door (door.go) runs one Client per
// configured channel, because Murmur only routes a user's audio to users in that SAME channel
// (docs/01-ARCHITECTURE.md §4's "per-user streams" note) — there is no single connection that
// can listen to two channels at once.
type connConfig struct {
	ServerAddr            string
	InsecureSkipTLSVerify bool
	Username              string // this connection's Mumble username, e.g. "brain-listener"
	Password              string // almost always "" (brain-murmur has no server password); test/admin setup only
	Channel               string // the channel name to join after sync
}

// AudioHandler receives one decoded Opus frame for one user session, in arrival order. final
// marks the last frame of a talk spurt (Mumble's own terminator bit — §ref wire.go/audio.go).
type AudioHandler func(session uint32, userName string, seq uint64, opusFrame []byte, final bool)

// Client is one receive-only Mumble control connection. It never calls any method that writes a
// UDPTunnel (audio) frame — there is no such method on this type at all (grep internal/door/mumble
// for "msgUDPTunnel" outside wire.go/conn.go/audio.go's read paths to confirm: it is read, never
// written, anywhere in this package).
type Client struct {
	cfg   connConfig
	raw   net.Conn
	cc    *countingConn
	Stats *Stats

	writeMu sync.Mutex

	session    uint32
	synced     chan struct{}
	syncedOnce sync.Once

	channelsByName map[string]uint32
	usersByID      map[uint32]string
	mu             sync.Mutex

	OnAudio AudioHandler

	closeOnce sync.Once
	closed    chan struct{}
}

// Dial connects to a Mumble server's control port over TLS, completes the Version/Authenticate
// handshake, and blocks until the server's initial sync (ServerSync) arrives or timeout elapses.
// It does not join a channel yet — call JoinConfiguredChannel once channel state has arrived
// (Dial already waits for sync, which is always preceded by every initial ChannelState).
//
// stats may be nil (a fresh Stats is allocated) or a caller-owned *Stats that should keep
// counting across reconnects — Door.connectAndServe passes its own per-channel Stats so
// AudioBytesSent reads zero for the life of the PROCESS, not just the life of one connection
// attempt (reallocating it fresh on every reconnect would let a counter "reset" hide a prior
// connection's non-zero value, which is the opposite of what G-VOX-3 is checking).
func Dial(cfg connConfig, timeout time.Duration, stats *Stats) (*Client, error) {
	if stats == nil {
		stats = &Stats{}
	}
	rawConn, err := net.DialTimeout("tcp", cfg.ServerAddr, 10*time.Second) // netaudit-allow: the Mumble door's one dial, to the receive-only voice feed; writes on it are counted (gate-prd1-allow above)
	if err != nil {
		return nil, fmt.Errorf("mumble: dial: %w", err)
	}
	cc := newCountingConn(rawConn, stats)
	tlsConn := tls.Client(cc, &tls.Config{InsecureSkipVerify: cfg.InsecureSkipTLSVerify})
	hsCtx, hsCancel := context.WithTimeout(context.Background(), timeout)
	defer hsCancel()
	if err := tlsConn.HandshakeContext(hsCtx); err != nil {
		rawConn.Close()
		return nil, fmt.Errorf("mumble: TLS handshake: %w", err)
	}
	cc.markHandshakeDone() // before anything else this function does — internal/door/tak's exact rule

	c := &Client{
		cfg:            cfg,
		raw:            tlsConn,
		cc:             cc,
		Stats:          stats,
		synced:         make(chan struct{}),
		channelsByName: map[string]uint32{},
		usersByID:      map[uint32]string{},
		closed:         make(chan struct{}),
	}

	if err := c.sendVersion(); err != nil {
		tlsConn.Close()
		return nil, err
	}
	if err := c.sendAuthenticate(); err != nil {
		tlsConn.Close()
		return nil, err
	}

	go c.readLoop()
	go c.pingLoop()

	select {
	case <-c.synced:
	case <-time.After(timeout):
		tlsConn.Close()
		return nil, fmt.Errorf("mumble: server sync timed out after %s", timeout)
	}
	stats.Connected.Store(true)
	return c, nil
}

// writeFrame writes one complete Mumble control-channel frame (6-byte header + payload) as a
// SINGLE Write call. It is the only function in this package — in product code; the harness
// sender in internal/testharness is a different package and a different concern — that calls
// c.raw.Write, and the one place msgType is classified into Stats.ProtocolBytes vs
// Stats.AudioBytesSent: this is the earliest point the PLAINTEXT message type exists at all
// (conn.go's countingConn sits below TLS and only ever sees ciphertext post-handshake, so it
// counts totals, not content — see Stats's doc comment for why that split is deliberate, found
// while verifying this package's own mutants).
func (c *Client) writeFrame(msgType int, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	frame := make([]byte, 6+len(payload))
	binary.BigEndian.PutUint16(frame[0:2], uint16(msgType))
	binary.BigEndian.PutUint32(frame[2:6], uint32(len(payload)))
	copy(frame[6:], payload)
	if msgType == msgUDPTunnel {
		c.Stats.AudioBytesSent.Add(int64(len(frame)))
	} else {
		c.Stats.ProtocolBytes.Add(int64(len(frame)))
	}
	_, err := c.raw.Write(frame) // gate-prd1-allow: the one write path on this connection
	return err
}

func (c *Client) sendVersion() error {
	var buf []byte
	// Protocol version 1.3.0, deliberately NOT the server's own 1.5.x: a Mumble 1.5 server
	// relays audio to (and expects audio submitted by) a connection that declares protocol
	// >= 1.5 in a newer, protobuf-based wire format; declaring an older version keeps the
	// server on the legacy raw UDPTunnel format this package decodes (wire.go/audio.go).
	// Found empirically against brain-murmur (ghcr.io/mumble-voip/mumble-server, server
	// 1.5.915): declaring 1.5.0 here made every received frame parse as a bogus codec type
	// (header byte 0x00) because the bytes were silently a different format, not legacy opus
	// at all — recorded in ops/phase-3/BUILD-REPORT.md. layeh.com/gumble (evaluated, not used —
	// see wire.go) declares 1.3.0 for the same reason, which is how this was found: its clients
	// exchange audio with this server fine; a hand-rolled client declaring 1.5.0 did not.
	buf = appendVarintField(buf, 1, 1<<16|3<<8)
	buf = appendStringField(buf, 2, "brain")
	buf = appendStringField(buf, 3, "brain")
	buf = appendStringField(buf, 4, "")
	return c.writeFrame(msgVersion, buf)
}

func (c *Client) sendAuthenticate() error {
	var buf []byte
	buf = appendStringField(buf, 1, c.cfg.Username)
	buf = appendStringField(buf, 2, c.cfg.Password) // "" for the listener; brain-murmur has no server password
	buf = appendBoolField(buf, 5, true)             // opus=true; brain speaks only Opus (never sends it — §audio.go)
	return c.writeFrame(msgAuthenticate, buf)
}

// pingLoop sends the periodic Ping every 5s that keeps the control connection alive — the
// "required control" bytes the brief names alongside auth. Mumble servers (like the TAK servers
// phase 2 met) can drop a connection they have not heard from in a while; this is the Mumble
// analogue, sent unconditionally regardless of channel activity, same spirit as a TCP keepalive.
func (c *Client) pingLoop() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.closed:
			return
		case now := <-t.C:
			var buf []byte
			buf = appendVarintField(buf, 1, uint64(now.UnixMilli()))
			if err := c.writeFrame(msgPing, buf); err != nil {
				return
			}
		}
	}
}

func (c *Client) readLoop() {
	defer c.Stats.Connected.Store(false)
	for {
		msgType, payload, err := c.readFrame()
		if err != nil {
			return
		}
		c.Stats.LastEvent.Store(time.Now().UnixNano())
		switch msgType {
		case msgServerSync:
			fields, _ := decodeFields(payload)
			if session, ok := fieldVarint(fields, 1); ok {
				c.session = uint32(session)
			}
			c.syncedOnce.Do(func() { close(c.synced) })
		case msgChannelState:
			c.handleChannelState(payload)
		case msgUserState:
			c.handleUserState(payload)
		case msgUDPTunnel:
			c.handleUDPTunnel(payload)
		case msgReject:
			// Authentication rejected; nothing more will arrive. Surface it by closing — the
			// caller's Dial is either already past synced (won't see this) or will time out
			// and report a clear reason via its own timeout error.
			return
		case msgPing, msgVersion, msgCryptSetup, msgCodecVersion, msgServerConfig,
			msgPermissionQuery, msgTextMessage, msgSuggestConfig:
			// Acknowledged, no action needed.
		default:
			// Unknown/unused message type: ignored, not an error (forward compatibility).
		}
	}
}

func (c *Client) handleChannelState(payload []byte) {
	fields, err := decodeFields(payload)
	if err != nil {
		return
	}
	id, ok := fieldVarint(fields, 1)
	if !ok {
		return
	}
	name, ok := fieldString(fields, 3)
	if !ok {
		return
	}
	c.mu.Lock()
	c.channelsByName[name] = uint32(id)
	c.mu.Unlock()
}

func (c *Client) handleUserState(payload []byte) {
	fields, err := decodeFields(payload)
	if err != nil {
		return
	}
	session, ok := fieldVarint(fields, 1)
	if !ok {
		return
	}
	if name, ok := fieldString(fields, 3); ok {
		c.mu.Lock()
		c.usersByID[uint32(session)] = name
		c.mu.Unlock()
	}
}

// UserName returns the Mumble username for a session, as learned from UserState — "" if unknown
// (should not happen for a session that is actively sending audio, since the server always sends
// UserState before any UDPTunnel frame from that user).
func (c *Client) UserName(session uint32) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.usersByID[session]
}

// readFrame reads exactly one 6-byte-header-prefixed frame.
func (c *Client) readFrame() (int, []byte, error) {
	var header [6]byte
	if _, err := io.ReadFull(c.raw, header[:]); err != nil {
		return 0, nil, err
	}
	msgType := int(binary.BigEndian.Uint16(header[0:2]))
	length := binary.BigEndian.Uint32(header[2:6])
	if length > 10*1024*1024 {
		return 0, nil, fmt.Errorf("mumble: frame too large (%d bytes)", length)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(c.raw, payload); err != nil {
		return 0, nil, err
	}
	return msgType, payload, nil
}

// JoinConfiguredChannel sends the one join-channel UserState (brief item 2: "joins the
// configured channels"). It also sets self_mute true in the same call (self-deaf is deliberately
// NOT set — see package doc in door.go for why).
func (c *Client) JoinConfiguredChannel() error {
	c.mu.Lock()
	id, ok := c.channelsByName[c.cfg.Channel]
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("mumble: channel %q not found on server (known: %v)", c.cfg.Channel, c.channelNames())
	}
	var buf []byte
	buf = appendVarintField(buf, 1, uint64(c.session)) // session: self
	buf = appendVarintField(buf, 5, uint64(id))        // channel_id
	buf = appendBoolField(buf, 9, true)                // self_mute: true — never transmits (belt-and-braces; code has no send-audio path at all)
	return c.writeFrame(msgUserState, buf)
}

func (c *Client) channelNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, 0, len(c.channelsByName))
	for n := range c.channelsByName {
		names = append(names, n)
	}
	return names
}

// Close shuts down the connection. Safe to call more than once.
func (c *Client) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return c.raw.Close()
}
