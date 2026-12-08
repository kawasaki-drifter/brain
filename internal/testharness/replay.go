package testharness

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// TAKServerDouble is a minimal TLS listener standing in for a TAK server's CoT streaming port, so
// the TAK-door gate tests are hermetic (no live OpenTAKServer needed to prove brain's receive-only
// property or its CoT decode path — ops/phase-2/BUILD-REPORT.md records this choice). It accepts
// brain's client connection, requires a client certificate exactly like a real TAK server would,
// and streams whatever events it is given. It never reads application data from the connection
// for any purpose other than counting bytes (so a test can assert the double itself saw nothing
// beyond the documented minimum from brain's side, independent of brain's own counters).
type TAKServerDouble struct {
	ln        net.Listener
	BytesRead chan int // one value per accepted connection, sent when that connection closes
}

func StartTAKServerDouble(cert tls.Certificate, requireClientCert bool) (*TAKServerDouble, error) {
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	if requireClientCert {
		cfg.ClientAuth = tls.RequireAnyClientCert
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		return nil, err
	}
	return &TAKServerDouble{ln: ln, BytesRead: make(chan int, 16)}, nil
}

func (s *TAKServerDouble) Addr() string { return s.ln.Addr().String() }
func (s *TAKServerDouble) Close() error { return s.ln.Close() }

// ServeEvents accepts one connection and streams events at the given speed multiplier (1.0 =
// real time by Event.Time spacing; higher = accelerated), then blocks reading (and discarding,
// counting) anything the client sends, until the connection closes.
func (s *TAKServerDouble) ServeEvents(events []Event, speed float64) error {
	conn, err := s.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	return s.StreamOn(conn, events, speed)
}

// Accept performs the TLS accept AND handshake for one client, without sending any events yet —
// split out from ServeEvents so a caller can observe "handshake done" before any application
// data flows (G-OBS-5's baseline). crypto/tls otherwise defers the server handshake to the first
// Read/Write, which would race the client's own "connected" signal.
func (s *TAKServerDouble) Accept() (net.Conn, error) {
	conn, err := s.ln.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*tls.Conn); ok {
		if err := tc.Handshake(); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

// StreamOn sends events over an already-accepted connection, same semantics as ServeEvents.
func (s *TAKServerDouble) StreamOn(conn net.Conn, events []Event, speed float64) error {
	go func() {
		buf := make([]byte, 4096)
		total := 0
		for {
			n, err := conn.Read(buf)
			total += n
			if err != nil {
				s.BytesRead <- total
				return
			}
		}
	}()

	var last time.Time
	for i, e := range events {
		if i > 0 && speed > 0 {
			gap := e.Time.Sub(last)
			time.Sleep(time.Duration(float64(gap) / speed))
		}
		last = e.Time
		if _, err := conn.Write([]byte(e.ToCoTXML())); err != nil {
			return err
		}
	}
	return nil
}

// ReplayToMulticast sends each event as one UDP datagram to the mesh SA group, standing in for
// ATAK devices broadcasting SA (brief item 5: "feed (a) to ... the multicast group").
func ReplayToMulticast(ctx context.Context, group string, port int, events []Event, speed float64) error {
	addr := net.JoinHostPort(group, fmt.Sprintf("%d", port))
	conn, err := net.Dial("udp4", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	var last time.Time
	for i, e := range events {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i > 0 && speed > 0 {
			gap := e.Time.Sub(last)
			time.Sleep(time.Duration(float64(gap) / speed))
		}
		last = e.Time
		if _, err := conn.Write([]byte(e.ToCoTXML())); err != nil {
			return err
		}
	}
	return nil
}

// ReplayToKafka produces the ops.cot.v1 JSON form of each event to brokers/topic, standing in for
// hq-streams (brief item 5: "feed ... (b) to a Kafka topic"). This is the one Kafka PRODUCER in
// brain's repo; it exists only in this test-harness package, never in a door or in cmd/braind
// (G-PRD-1 — see package doc).
func ReplayToKafka(ctx context.Context, brokers []string, topic string, events []Event, speed float64) error {
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return err
	}
	defer cl.Close()

	var last time.Time
	for i, e := range events {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i > 0 && speed > 0 {
			gap := e.Time.Sub(last)
			time.Sleep(time.Duration(float64(gap) / speed))
		}
		last = e.Time
		val, err := json.Marshal(e.ToOpsCoTV1(time.Now()))
		if err != nil {
			return err
		}
		rec := &kgo.Record{Topic: topic, Key: []byte(e.UID), Value: val}
		if err := cl.ProduceSync(ctx, rec).FirstErr(); err != nil {
			return err
		}
	}
	return nil
}
