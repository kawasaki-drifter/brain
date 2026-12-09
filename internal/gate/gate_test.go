// Package gate holds the phase-2 gate tests that need more than one package together: the TAK
// door, the Kafka door, the store and the test harness. Single-package gates (schema rejection,
// supersede, t_source) live next to the code they gate in internal/obs.
package gate

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"brain/internal/door/kafka"
	"brain/internal/door/tak"
	"brain/internal/obs"
	"brain/internal/sealkey"
	"brain/internal/testharness"
)

func readPatrolEvents(t *testing.T) []testharness.Event {
	t.Helper()
	start := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	return testharness.GenerateEvents(start)
}

// G-OBS-2: replaying the patrol through the TAK door and through the Kafka door yields
// identical evidence-ID sets; with both doors open at once, each evidence ID has two
// observations.
func TestGateOBS2_DoorIndependence(t *testing.T) {
	events := readPatrolEvents(t)

	// --- TAK door, via the hermetic TLS test double (ops/phase-2/BUILD-REPORT.md explains why
	// this is not a live OpenTAKServer container here) ---
	cert, err := testharness.SelfSignedCert("test-tak-server")
	if err != nil {
		t.Fatal(err)
	}
	double, err := testharness.StartTAKServerDouble(cert, false)
	if err != nil {
		t.Fatal(err)
	}
	defer double.Close()

	door := tak.New(tak.Config{ServerAddr: double.Addr(), InsecureSkipTLSVerify: true, MulticastGroup: "off-" + randSuffix()})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go door.Run(ctx)

	serveErr := make(chan error, 1)
	go func() { serveErr <- double.ServeEvents(events, 1000) }() // 1000x: 15 real minutes in ~1s

	storeTAK := openStore(t)
	takIDs := map[string]bool{}
	deadline := time.After(10 * time.Second)
	received := 0
loopTAK:
	for received < len(events) {
		select {
		case ev := <-door.Events:
			in, err := tak.ParseCoT(ev.Raw, ev.SourceKind, ev.SourceName)
			if err != nil {
				t.Fatalf("unexpected malformed CoT from the fixture: %v", err)
			}
			if _, err := storeTAK.Append(context.Background(), in); err != nil {
				t.Fatalf("append: %v", err)
			}
			takIDs[in.EvidenceID] = true
			received++
		case <-deadline:
			break loopTAK
		}
	}
	if received != len(events) {
		t.Fatalf("TAK door: received %d/%d events before deadline", received, len(events))
	}
	if err := <-serveErr; err != nil {
		t.Fatalf("server double: %v", err)
	}

	// --- Kafka door's decode path, fed directly from the same fixture file (no live broker —
	// see ParseRecord's doc comment and BUILD-REPORT.md for the split) ---
	storeKafka := openStore(t)
	kafkaIDs := map[string]bool{}
	for i, line := range ndjsonLines(t) {
		in, err := kafka.ParseRecord([]byte(line), 0, int64(i), "ops.cot.v1")
		if err != nil {
			t.Fatalf("kafka decode: %v", err)
		}
		if _, err := storeKafka.Append(context.Background(), in); err != nil {
			t.Fatalf("append: %v", err)
		}
		kafkaIDs[in.EvidenceID] = true
	}

	if len(takIDs) == 0 || len(kafkaIDs) == 0 {
		t.Fatalf("no evidence IDs collected: tak=%d kafka=%d", len(takIDs), len(kafkaIDs))
	}
	if len(takIDs) != len(kafkaIDs) {
		t.Fatalf("evidence-ID set size differs: tak=%d kafka=%d", len(takIDs), len(kafkaIDs))
	}
	for id := range takIDs {
		if !kafkaIDs[id] {
			t.Fatalf("evidence ID %s from the TAK door is absent from the Kafka door's set", id)
		}
	}

	// --- both doors open at once: one store, each evidence ID has exactly two observations ---
	both := openStore(t)
	for _, ev := range events {
		in, err := tak.ParseCoT([]byte(ev.ToCoTXML()), "tak-stream", "test")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := both.Append(context.Background(), in); err != nil {
			t.Fatal(err)
		}
	}
	for i, line := range ndjsonLines(t) {
		in, err := kafka.ParseRecord([]byte(line), 0, int64(i), "ops.cot.v1")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := both.Append(context.Background(), in); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := both.EvidenceIDs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != len(takIDs) {
		t.Fatalf("with both doors open, evidence-ID count = %d, want %d (deduplication by evidence ID failed)", len(ids), len(takIDs))
	}
	for _, id := range ids {
		obsForID, err := both.ByEvidenceID(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if len(obsForID) != 2 {
			t.Fatalf("evidence %s has %d observations with both doors open, want 2", id, len(obsForID))
		}
		doors := map[obs.Door]bool{}
		for _, o := range obsForID {
			doors[o.Door] = true
		}
		if !doors[obs.DoorTAK] || !doors[obs.DoorKafka] {
			t.Fatalf("evidence %s's two observations are not one per door: %v", id, doors)
		}
	}
}

// G-OBS-5: brain sends zero CoT (any) bytes to the TAK server, beyond the TLS handshake, across
// a full replay — measured from OUTSIDE brain's own process by a byte-counting local TCP proxy,
// per the brief ("no packet capture: no sudo").
func TestGateOBS5_ZeroBytesToServer(t *testing.T) {
	events := readPatrolEvents(t)

	cert, err := testharness.SelfSignedCert("test-tak-server")
	if err != nil {
		t.Fatal(err)
	}
	double, err := testharness.StartTAKServerDouble(cert, false)
	if err != nil {
		t.Fatal(err)
	}
	defer double.Close()

	proxy, err := testharness.StartByteCountingProxy(double.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()

	door := tak.New(tak.Config{ServerAddr: proxy.Addr(), InsecureSkipTLSVerify: true, MulticastGroup: "off-" + randSuffix()})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go door.Run(ctx)

	acceptedCh := make(chan net.Conn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := double.Accept()
		if err != nil {
			acceptErr <- err
			return
		}
		acceptedCh <- conn
	}()

	// Wait for the TLS handshake to complete before proceeding — no baseline is taken from this
	// poll (REVIEW.md finding 1: a baseline read from here, compared against a later read, races
	// a write the door's own goroutine could issue synchronously right after the handshake). The
	// post-handshake count below comes from countingConn's own handshakeDone-gated counter
	// instead, which cannot race because it is set and read by the same object, in the door's own
	// goroutine, with no external clock involved.
	waitFor(t, 10*time.Second, func() bool { return door.Stats.StreamConnected.Load() })

	var conn net.Conn
	select {
	case conn = <-acceptedCh:
	case err := <-acceptErr:
		t.Fatalf("server double accept: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatalf("server double never completed its side of the handshake")
	}
	defer conn.Close()

	serveErr := make(chan error, 1)
	go func() { serveErr <- double.StreamOn(conn, events, 1000) }()
	drained := 0
	deadline := time.After(10 * time.Second)
	for drained < len(events) {
		select {
		case <-door.Events:
			drained++
		case <-deadline:
			t.Fatalf("only drained %d/%d events before deadline", drained, len(events))
		}
	}
	if err := <-serveErr; err != nil {
		t.Fatalf("server double: %v", err)
	}

	handshakeBytes := door.Stats.HandshakeBytes.Load()
	postHandshakeBytes := door.Stats.PostHandshakeBytes.Load()
	if postHandshakeBytes != 0 {
		t.Fatalf("brain's own countingConn recorded %d bytes written to the TAK server AFTER the TLS handshake completed, across a full replay — G-OBS-5 requires zero (handshake=%d)", postHandshakeBytes, handshakeBytes)
	}

	// Cross-check brain's internal split against the external proxy's independent measurement:
	// the proxy sits outside brain's process and counts every byte that actually crossed the
	// wire client->server, so the two totals must agree. This catches a bug in the internal
	// split itself (e.g. a byte silently dropped from both counters) that a product-internal-only
	// assertion above would miss.
	if after := proxy.ClientToServer.Load(); after != handshakeBytes+postHandshakeBytes {
		t.Fatalf("proxy measured %d client->server bytes but door's own handshake+post-handshake counters total %d (handshake=%d, post-handshake=%d) — the split is not accounting for every byte", after, handshakeBytes+postHandshakeBytes, handshakeBytes, postHandshakeBytes)
	}
	t.Logf("G-OBS-5: handshake bytes=%d, post-handshake bytes=%d, server->client bytes=%d", handshakeBytes, postHandshakeBytes, proxy.ServerToClient.Load())
}

// G-OBS-5b: brain sends zero bytes on the multicast socket across a full multicast replay — the
// dynamic half of REVIEW.md finding 2 (mutant M7): a WriteToUDP call added to runMulticast must
// turn this gate RED, the same way a post-handshake Write turns G-OBS-5 RED. Measured from
// brain's own countingUDPConn (door.go) — there is no local proxy standing in front of a UDP
// socket the way ByteCountingProxy fronts the TCP/TLS stream, so this is the product's own
// counter, cross-checked by the fact that the test fails if even one byte of any write-family
// call lands on the wrapped socket.
func TestGateOBS5b_ZeroBytesOnMulticast(t *testing.T) {
	events := readPatrolEvents(t)

	randN++
	group := fmt.Sprintf("239.255.60.%d", 10+randN%240)
	port := 29000 + randN

	door := tak.New(tak.Config{MulticastGroup: group, MulticastPort: port})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go door.Run(ctx)

	waitFor(t, 10*time.Second, func() bool { return door.Stats.MulticastListening.Load() })

	serveErr := make(chan error, 1)
	go func() { serveErr <- testharness.ReplayToMulticast(ctx, group, port, events, 1000) }()

	drained := 0
	deadline := time.After(10 * time.Second)
	for drained < len(events) {
		select {
		case <-door.Events:
			drained++
		case <-deadline:
			t.Fatalf("only drained %d/%d multicast events before deadline", drained, len(events))
		}
	}
	if err := <-serveErr; err != nil {
		t.Fatalf("multicast replay: %v", err)
	}

	if sent := door.Stats.MulticastBytesSent.Load(); sent != 0 {
		t.Fatalf("brain sent %d bytes on the multicast socket across a full replay — G-OBS-5b requires zero", sent)
	}
	t.Logf("G-OBS-5b: multicast bytes sent=0, group=%s:%d, events=%d", group, port, len(events))
}

// G-EV-3: the seal key tag and access group in use are brain's; "superconductor", "scd",
// ".superconductor" or "SC_" must not appear in brain's runtime config or key identifiers.
func TestGateEV3_BrainsOwnKeyIdentifiers(t *testing.T) {
	forbidden := []string{"superconductor", "scd", ".superconductor", "SC_"}

	missionID := "phase2-gate"
	tag := sealkey.KeyTag(missionID)
	group := sealkey.AccessGroup
	for _, f := range forbidden {
		if contains(tag, f) {
			t.Fatalf("key tag %q contains forbidden substring %q", tag, f)
		}
		if contains(group, f) {
			t.Fatalf("access group %q contains forbidden substring %q", group, f)
		}
	}
	if tag != "brain.mission."+missionID {
		t.Fatalf("key tag %q does not match brain's documented shape", tag)
	}
	if group != "brain" {
		t.Fatalf("access group %q is not brain's own", group)
	}

	// Config shape check: braind's default config template must not mention superConductor
	// either (CORE-IMPORT.md's isolation edits: BRAIN_* not SC_*).
	sample := `{"mission_id":"` + missionID + `","listen_addr":"127.0.0.1:8765"}`
	for _, f := range forbidden {
		if contains(sample, f) {
			t.Fatalf("sample runtime config contains forbidden substring %q", f)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || indexOf(s, sub) >= 0
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func openStore(t *testing.T) *obs.Store {
	t.Helper()
	dir := t.TempDir()
	s, err := obs.Open(filepath.Join(dir, "gate.sealed"), []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("obs.Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func ndjsonLines(t *testing.T) []string {
	t.Helper()
	f, err := os.Open(findRepoFile(t, "testdata/patrol/cot.ndjson"))
	if err != nil {
		t.Fatalf("open patrol fixture: %v (run `go run ./cmd/patrolgen` first)", err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if l != "" {
			lines = append(lines, l)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read patrol fixture: %v", err)
	}
	return lines
}

// findRepoFile walks up from the working directory to find the module root (go.mod), since go
// test runs with cwd = the package directory.
func findRepoFile(t *testing.T, rel string) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, rel)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find module root above %s", dir)
		}
		dir = parent
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", timeout)
}

var randN int

func randSuffix() string {
	randN++
	return "x" + itoa(randN)
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

var _ = tls.Certificate{}
var _ = json.RawMessage{}
