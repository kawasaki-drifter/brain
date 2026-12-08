// replay feeds the synthetic patrol (testdata/patrol, from internal/testharness) to a running TAK
// server's CoT input port, to the mesh multicast group, and/or to a Kafka topic — phase-2 brief
// item 5's replay harness. It never talks to brain directly: it plays the part of the TAK server
// / ATAK devices / hq-streams, which is the only reason this binary is allowed to contain a CoT
// writer and a Kafka producer (see internal/testharness's package doc and G-PRD-1).
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"brain/internal/testharness"
)

func main() {
	takAddr := flag.String("tak-addr", "", "host:port of a TAK server's CoT input port (plain TCP); empty disables")
	multicastGroup := flag.String("multicast-group", "", "mesh SA multicast group, e.g. 239.2.3.1; empty disables")
	multicastPort := flag.Int("multicast-port", 6969, "mesh SA multicast port")
	kafkaBrokers := flag.String("kafka-brokers", "", "comma-separated broker list; empty disables")
	kafkaTopic := flag.String("kafka-topic", "ops.cot.v1", "Kafka topic to produce to")
	speed := flag.Float64("speed", 60, "replay speed multiplier (60 = 15 real minutes in 15 seconds)")
	flag.Parse()

	fixedStart := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	events := testharness.GenerateEvents(fixedStart)
	fmt.Printf("replay: %d events, speed=%gx\n", len(events), *speed)

	ctx := context.Background()
	did := false

	if *takAddr != "" {
		did = true
		if err := replayTCP(*takAddr, events, *speed); err != nil {
			fmt.Fprintln(os.Stderr, "replay: tak-addr:", err)
			os.Exit(1)
		}
	}
	if *multicastGroup != "" {
		did = true
		if err := testharness.ReplayToMulticast(ctx, *multicastGroup, *multicastPort, events, *speed); err != nil {
			fmt.Fprintln(os.Stderr, "replay: multicast:", err)
			os.Exit(1)
		}
	}
	if *kafkaBrokers != "" {
		did = true
		brokers := strings.Split(*kafkaBrokers, ",")
		if err := testharness.ReplayToKafka(ctx, brokers, *kafkaTopic, events, *speed); err != nil {
			fmt.Fprintln(os.Stderr, "replay: kafka:", err)
			os.Exit(1)
		}
	}
	if !did {
		fmt.Fprintln(os.Stderr, "replay: nothing to do — pass -tak-addr, -multicast-group and/or -kafka-brokers")
		os.Exit(2)
	}
	fmt.Println("replay: done")
}

// replayTCP writes the CoT XML stream to a plain TCP connection — a TAK server's CoT INPUT port
// (e.g. OpenTAKServer/FreeTAKServer's 8087), which is a SEPARATE port from the TLS streaming OUT
// port brain's TAK door subscribes to. This models an ATAK device submitting SA, not brain.
func replayTCP(addr string, events []testharness.Event, speed float64) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	var last time.Time
	for i, e := range events {
		if i > 0 && speed > 0 {
			time.Sleep(time.Duration(float64(e.Time.Sub(last)) / speed))
		}
		last = e.Time
		if _, err := conn.Write([]byte(e.ToCoTXML())); err != nil {
			return err
		}
	}
	return nil
}
