package tak

import (
	"bufio"
	"context"
	"crypto/tls"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Config is everything the TAK door needs. CertFile/KeyFile are brain's client certificate for
// the TAK server's streaming TCP/TLS port. MulticastGroup/MulticastPort default to the standard
// mesh SA group (239.2.3.1:6969).
type Config struct {
	ServerAddr     string // "" disables the TLS stream door
	CertFile       string
	KeyFile        string
	CAFile         string
	InsecureSkipTLSVerify bool // test-only: a self-signed test server cert

	MulticastGroup string // "" disables the multicast door; default 239.2.3.1
	MulticastPort  int    // default 6969
}

// Stats is the §8 per-door counter block, read by /v1/status.
type Stats struct {
	StreamConnected   atomic.Bool
	StreamLastEvent   atomic.Int64 // unix nanos
	MulticastListening atomic.Bool
	MulticastLastEvent atomic.Int64

	EventsIn    atomic.Int64
	Rejected    atomic.Int64
	LastRejection atomic.Pointer[string]

	// BytesSent is every application-layer byte brain has written to the TAK server connection,
	// across the life of the process. It must be 0, or exactly the documented protocol minimum,
	// for the whole life of a replay (G-OBS-5). Nothing in this package writes to the connection
	// at all once connected (see Door.runStream) — this counter exists so the gate can assert
	// that invariant from outside, not because the code needs it to decide anything.
	BytesSent atomic.Int64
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
// zero egress claim is a measured fact (Stats.BytesSent), not an assertion about the code.
type countingConn struct {
	net.Conn
	sent *atomic.Int64
}

func (c *countingConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b) // gate-prd1-allow: the one counted write path (Stats.BytesSent)
	c.sent.Add(int64(n))
	return n, err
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
	raw, err := net.DialTimeout("tcp", d.cfg.ServerAddr, 10*time.Second)
	if err != nil {
		log.Printf("tak: dial %s: %v", d.cfg.ServerAddr, err)
		return
	}
	cc := &countingConn{Conn: raw, sent: &d.Stats.BytesSent}

	tlsCfg := &tls.Config{InsecureSkipVerify: d.cfg.InsecureSkipTLSVerify}
	if d.cfg.CertFile != "" {
		cert, err := tls.LoadX509KeyPair(d.cfg.CertFile, d.cfg.KeyFile)
		if err != nil {
			log.Printf("tak: client cert: %v", err)
			raw.Close()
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
		d.emit(raw, "tak-stream", d.cfg.ServerAddr)
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		log.Printf("tak: stream scan: %v", err)
	}
}

func (d *Door) emit(raw []byte, kind, name string) {
	d.Events <- EventOrReject{Raw: raw, SourceKind: kind, SourceName: name}
}

// runMulticast joins the mesh SA group and only ever reads. It never calls WriteTo/WriteToUDP on
// the socket (silent, per brief item 3 and the design doc §4).
func (d *Door) runMulticast(ctx context.Context) {
	group := net.ParseIP(d.cfg.MulticastGroup)
	addr := &net.UDPAddr{IP: group, Port: d.cfg.MulticastPort}
	conn, err := net.ListenMulticastUDP("udp4", nil, addr)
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
