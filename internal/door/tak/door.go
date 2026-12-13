package tak

import (
	"bufio"
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// Config is everything the TAK door needs. CertFile/KeyFile are brain's client certificate for
// the TAK server's streaming TCP/TLS port. MulticastGroup/MulticastPort default to the standard
// mesh SA group (239.2.3.1:6969).
type Config struct {
	ServerAddr            string // "" disables the TLS stream door
	CertFile              string
	KeyFile               string
	CAFile                string
	InsecureSkipTLSVerify bool // test-only: a self-signed test server cert

	MulticastGroup string // "" disables the multicast door; default 239.2.3.1
	MulticastPort  int    // default 6969
}

// Stats is the §8 per-door counter block, read by /v1/status.
type Stats struct {
	StreamConnected    atomic.Bool
	StreamLastEvent    atomic.Int64 // unix nanos
	MulticastListening atomic.Bool
	MulticastLastEvent atomic.Int64

	EventsIn atomic.Int64 // total across both paths
	// StreamEventsIn and MulticastEventsIn split EventsIn by path, so /v1/status credits each
	// event to the door that actually received it.
	StreamEventsIn    atomic.Int64
	MulticastEventsIn atomic.Int64
	Rejected          atomic.Int64
	LastRejection     atomic.Pointer[string]

	// BytesSent is every application-layer byte brain has written to the TAK server connection,
	// across the life of the process (handshake + post-handshake). Nothing in this package
	// writes to the connection at all once connected (see Door.runStream) — this counter exists
	// so the status endpoint can show the handshake-only figure, not because the code needs it
	// to decide anything.
	BytesSent atomic.Int64

	// HandshakeBytes and PostHandshakeBytes split BytesSent at the moment the TLS handshake
	// completes. The split is made by countingConn itself (see markHandshakeDone), flipped
	// synchronously in the door's own goroutine right after HandshakeContext returns — not by a
	// gate polling a connected flag on a separate clock. PostHandshakeBytes must be 0 for the
	// whole life of a replay (G-OBS-5): any byte sent after the handshake, whenever it is sent,
	// lands here, because the flag that routes it is read by the same object that writes it.
	HandshakeBytes     atomic.Int64
	PostHandshakeBytes atomic.Int64

	// MulticastBytesSent is every byte brain has written on the multicast socket. Nothing in
	// this package writes to it (see Door.runMulticast) — it must be 0 for the whole life of a
	// replay (G-OBS-5b), the multicast counterpart of PostHandshakeBytes.
	MulticastBytesSent atomic.Int64
}

func (s *Stats) StreamStale(now time.Time, staleAfter time.Duration) bool {
	last := s.StreamLastEvent.Load()
	return last != 0 && now.Sub(time.Unix(0, last)) > staleAfter
}

// Door runs the TLS stream and/or multicast listener and emits parsed CoT onto Events.
type Door struct {
	cfg    Config
	Events chan EventOrReject
	Stats  *Stats

	mu      sync.Mutex
	started bool
}

// EventOrReject carries either a successfully parsed obs.Input (via the Obs field, set by the
// caller after ParseCoT — kept generic here so this package does not import obs twice) or a
// rejection reason. Callers that want the obs.Input directly should call ParseCoT themselves from
// Raw; Run already does this and sends the result on the typed channel below via Items.
type EventOrReject struct {
	Raw        []byte
	SourceKind string
	SourceName string
	Err        error
}

func New(cfg Config) *Door {
	if cfg.MulticastGroup == "" {
		cfg.MulticastGroup = "239.2.3.1"
	}
	if cfg.MulticastPort == 0 {
		cfg.MulticastPort = 6969
	}
	return &Door{cfg: cfg, Events: make(chan EventOrReject, 256), Stats: &Stats{}}
}

// Run starts whichever sub-doors are configured and blocks until ctx is cancelled.
func (d *Door) Run(ctx context.Context) {
	var wg sync.WaitGroup
	if d.cfg.ServerAddr != "" {
		wg.Add(1)
		go func() { defer wg.Done(); d.runStream(ctx) }()
	}
	if d.cfg.MulticastGroup != "" {
		wg.Add(1)
		go func() { defer wg.Done(); d.runMulticast(ctx) }()
	}
	wg.Wait()
}

// countingConn wraps a net.Conn and counts every byte written to it, so the TAK door's zero/near
// zero egress claim is a measured fact (Stats.BytesSent), not an assertion about the code. It
// also splits that count into handshake vs. post-handshake bytes (see markHandshakeDone) so
// G-OBS-5 can assert the post-handshake half is zero without racing a separate clock.
//
// The wrapped connection is held in an unexported, non-embedded field (not "net.Conn" promoted
// by anonymous embedding) specifically so nothing outside this type's own methods — in
// particular newCountingStreamConn's caller, dialStreamOnce — ever sees a name for it
// (REVIEW.md finding 2: an embedded field is promoted and reachable as e.g. "cc.Conn", which
// defeats the whole point of wrapping it just as surely as a surviving "raw" local would).
type countingConn struct {
	conn               net.Conn
	sent               *atomic.Int64 // total, handshake + post-handshake
	handshakeDone      atomic.Bool
	handshakeBytes     *atomic.Int64
	postHandshakeBytes *atomic.Int64
}

// newCountingStreamConn dials addr and returns only the counting wrapper — the raw net.Conn it
// dials is local to this function and never escapes it, so dialStreamOnce has no identifier left
// to reach for that would bypass the counter (REVIEW.md finding 2).
func newCountingStreamConn(addr string, stats *Stats) (*countingConn, error) {
	raw, err := net.DialTimeout("tcp", addr, 10*time.Second) // netaudit-allow: the TAK door's one dial, to the receive-only CoT feed; writes on it are counted (gate-prd1-allow above)
	if err != nil {
		return nil, err
	}
	return &countingConn{
		conn:               raw,
		sent:               &stats.BytesSent,
		handshakeBytes:     &stats.HandshakeBytes,
		postHandshakeBytes: &stats.PostHandshakeBytes,
	}, nil
}

func (c *countingConn) Read(b []byte) (int, error) { return c.conn.Read(b) }

func (c *countingConn) Write(b []byte) (int, error) {
	n, err := c.conn.Write(b) // gate-prd1-allow: the one counted write path (Stats.BytesSent)
	c.sent.Add(int64(n))
	if c.handshakeDone.Load() {
		c.postHandshakeBytes.Add(int64(n))
	} else {
		c.handshakeBytes.Add(int64(n))
	}
	return n, err
}

func (c *countingConn) Close() error                       { return c.conn.Close() }
func (c *countingConn) LocalAddr() net.Addr                { return c.conn.LocalAddr() }
func (c *countingConn) RemoteAddr() net.Addr               { return c.conn.RemoteAddr() }
func (c *countingConn) SetDeadline(t time.Time) error      { return c.conn.SetDeadline(t) }
func (c *countingConn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *countingConn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }

// markHandshakeDone must be called by the door's own goroutine immediately after
// HandshakeContext returns, before anything else in that goroutine runs (dialStreamOnce does
// this). From that point on, every byte Write sees — including one written by a future
// regression placed anywhere afterwards, however soon — is counted as post-handshake. There is
// no timing window to race: the flag and the counters it routes into are read and written by
// this same object's own Write method, never compared against a flag read on a different
// goroutine's clock (that comparison was REVIEW.md finding 1's race).
func (c *countingConn) markHandshakeDone() {
	c.handshakeDone.Store(true)
}

// runStream connects to the TAK server over TLS with brain's client cert and reads the CoT XML
// event stream. It NEVER calls Write on the connection after the handshake: the TLS handshake
// itself is the only thing brain sends (documented in BUILD-REPORT.md as the exact protocol
// minimum — the gate proves the total via countingConn, which wraps the raw net.Conn BEFORE the
// tls.Client handshake so handshake bytes are counted too).
func (d *Door) runStream(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		d.dialStreamOnce(ctx)
		d.Stats.StreamConnected.Store(false)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (d *Door) dialStreamOnce(ctx context.Context) {
	cc, err := newCountingStreamConn(d.cfg.ServerAddr, d.Stats)
	if err != nil {
		log.Printf("tak: dial %s: %v", d.cfg.ServerAddr, err)
		return
	}

	tlsCfg := &tls.Config{InsecureSkipVerify: d.cfg.InsecureSkipTLSVerify}
	if d.cfg.CertFile != "" {
		cert, err := tls.LoadX509KeyPair(d.cfg.CertFile, d.cfg.KeyFile)
		if err != nil {
			log.Printf("tak: client cert: %v", err)
			cc.Close()
			return
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}
	conn := tls.Client(cc, tlsCfg)
	if err := conn.HandshakeContext(ctx); err != nil {
		log.Printf("tak: TLS handshake: %v", err)
		conn.Close()
		return
	}
	cc.markHandshakeDone() // must come before anything else this goroutine does post-handshake
	defer conn.Close()
	d.Stats.StreamConnected.Store(true)

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	sc.Split(splitCoTEvents)
	for sc.Scan() {
		if ctx.Err() != nil {
			return
		}
		raw := append([]byte(nil), sc.Bytes()...)
		d.Stats.StreamLastEvent.Store(time.Now().UnixNano())
		d.Stats.EventsIn.Add(1)
		d.Stats.StreamEventsIn.Add(1)
		d.emit(raw, "tak-stream", d.cfg.ServerAddr)
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		log.Printf("tak: stream scan: %v", err)
	}
}

func (d *Door) emit(raw []byte, kind, name string) {
	d.Events <- EventOrReject{Raw: raw, SourceKind: kind, SourceName: name}
}

// countingUDPConn wraps *net.UDPConn so any write-family call on the multicast socket — even one
// added by a future regression — is counted into Stats.MulticastBytesSent, the same way
// countingConn counts the TLS stream (REVIEW.md finding 2 / mutant M7). Nothing in runMulticast
// calls any of these methods today; they exist purely so a regression cannot add one uncounted.
//
// The wrapped *net.UDPConn is held in an unexported, non-embedded field for the same reason
// countingConn holds its net.Conn that way: anonymous embedding would promote it as
// "conn.UDPConn", a name sitting right there for a future line in runMulticast to reach for,
// exactly as reachable as the "raw" local REVIEW.md finding 2 flagged (its variant B).
type countingUDPConn struct {
	udp  *net.UDPConn
	sent *atomic.Int64
}

// newCountingMulticastConn joins the multicast group and returns only the counting wrapper — the
// raw *net.UDPConn is local to this function and never escapes it, so runMulticast has no
// identifier left to reach for that would bypass the counter (REVIEW.md finding 2).
func newCountingMulticastConn(group string, port int, sent *atomic.Int64) (*countingUDPConn, error) {
	addr := &net.UDPAddr{IP: net.ParseIP(group), Port: port}
	raw, err := net.ListenMulticastUDP("udp4", nil, addr)
	if err != nil {
		return nil, err
	}
	return &countingUDPConn{udp: raw, sent: sent}, nil
}

func (c *countingUDPConn) ReadFromUDP(b []byte) (int, *net.UDPAddr, error) {
	return c.udp.ReadFromUDP(b)
}

func (c *countingUDPConn) Close() error { return c.udp.Close() }

func (c *countingUDPConn) Write(b []byte) (int, error) {
	n, err := c.udp.Write(b) // gate-prd1-allow: counted, see Stats.MulticastBytesSent
	c.sent.Add(int64(n))
	return n, err
}

func (c *countingUDPConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	n, err := c.udp.WriteTo(b, addr) // gate-prd1-allow: counted, see Stats.MulticastBytesSent
	c.sent.Add(int64(n))
	return n, err
}

func (c *countingUDPConn) WriteToUDP(b []byte, addr *net.UDPAddr) (int, error) {
	n, err := c.udp.WriteToUDP(b, addr) // gate-prd1-allow: counted, see Stats.MulticastBytesSent
	c.sent.Add(int64(n))
	return n, err
}

func (c *countingUDPConn) WriteToUDPAddrPort(b []byte, addr netip.AddrPort) (int, error) {
	n, err := c.udp.WriteToUDPAddrPort(b, addr) // gate-prd1-allow: counted, see Stats.MulticastBytesSent
	c.sent.Add(int64(n))
	return n, err
}

func (c *countingUDPConn) WriteMsgUDP(b, oob []byte, addr *net.UDPAddr) (int, int, error) {
	n, oobn, err := c.udp.WriteMsgUDP(b, oob, addr) // gate-prd1-allow: counted, see Stats.MulticastBytesSent
	c.sent.Add(int64(n))
	return n, oobn, err
}

// runMulticast joins the mesh SA group and only ever reads. It never calls WriteTo/WriteToUDP on
// the socket (silent, per brief item 3 and the design doc §4) — the socket is wrapped in
// countingUDPConn specifically so a future regression that did add one could not reach the wire
// uncounted (G-OBS-5b is the dynamic gate that proves this).
func (d *Door) runMulticast(ctx context.Context) {
	conn, err := newCountingMulticastConn(d.cfg.MulticastGroup, d.cfg.MulticastPort, &d.Stats.MulticastBytesSent)
	if err != nil {
		log.Printf("tak: multicast listen %s:%d: %v", d.cfg.MulticastGroup, d.cfg.MulticastPort, err)
		return
	}
	defer conn.Close()
	d.Stats.MulticastListening.Store(true)
	defer d.Stats.MulticastListening.Store(false)

	buf := make([]byte, 64*1024)
	go func() { <-ctx.Done(); conn.Close() }()
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("tak: multicast read: %v", err)
			return
		}
		raw := append([]byte(nil), buf[:n]...)
		d.Stats.MulticastLastEvent.Store(time.Now().UnixNano())
		d.Stats.EventsIn.Add(1)
		d.Stats.MulticastEventsIn.Add(1)
		d.emit(raw, "tak-multicast", net.JoinHostPort(d.cfg.MulticastGroup, itoa(d.cfg.MulticastPort)))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// splitCoTEvents is a bufio.SplitFunc that yields one complete "<event ...>...</event>" document
// at a time from a streamed XML feed (TAK Server's streaming protocol concatenates events with no
// delimiter beyond the XML itself).
func splitCoTEvents(data []byte, atEOF bool) (advance int, token []byte, err error) {
	start := indexOf(data, "<event")
	if start < 0 {
		if atEOF {
			return len(data), nil, nil
		}
		return 0, nil, nil
	}
	end := indexOf(data[start:], "</event>")
	if end < 0 {
		if atEOF {
			return len(data), nil, nil
		}
		return start, nil, nil
	}
	end += start + len("</event>")
	return end, data[start:end], nil
}

func indexOf(data []byte, sub string) int {
	n := len(sub)
	for i := 0; i+n <= len(data); i++ {
		if string(data[i:i+n]) == sub {
			return i
		}
	}
	return -1
}
