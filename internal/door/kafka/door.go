// Package kafka is brain's Kafka door: a consumer-group-only client for the ops.cot.v1 topic
// (docs/design/hq-streams-contract.md §2), consumer group "brain". There is no producer code in
// this package, or anywhere in brain (G-PRD-1) — see ops/phase-2/BUILD-REPORT.md for where the
// one necessary Kafka *producer* in this repo lives (the test replayer, which plays the part of
// hq-streams in tests, not of brain).
package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"brain/internal/obs"
)

// Config names the broker(s) and topic. Topic is read from configuration, never hard-coded
// (hq-streams-contract.md §1: "brain reads names from configuration, never from code").
type Config struct {
	Brokers []string
	Topic   string
	GroupID string // default "brain"

	// StartOffset selects "earliest" (replay) or "latest" (live), per hq-streams-contract.md §1.
	StartOffset string
}

// cotRecord is the §2 ops.cot.v1 JSON value shape.
type cotRecord struct {
	UID        string  `json:"uid"`
	Type       string  `json:"type"`
	How        string  `json:"how"`
	Time       string  `json:"time"`
	Start      string  `json:"start"`
	Stale      string  `json:"stale"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	HAE        float64 `json:"hae"`
	CE         float64 `json:"ce"`
	LE         float64 `json:"le"`
	Callsign   string  `json:"callsign"`
	Group      string  `json:"group"`
	Remarks    string  `json:"remarks"`
	DetailXML  string  `json:"detail_xml"`
	TIngest    string  `json:"t_ingest"`
}

// Stats is the §8 per-door counter block.
type Stats struct {
	Connected     atomic.Bool
	LastEvent     atomic.Int64
	EventsIn      atomic.Int64
	Rejected      atomic.Int64
	LastRejection atomic.Pointer[string]
	LagSeconds    atomic.Int64
}

// Door consumes ops.cot.v1 and emits validated obs.Input on Items.
type Door struct {
	cfg   Config
	Items chan obs.Input
	Stats *Stats
}

func New(cfg Config) *Door {
	if cfg.GroupID == "" {
		cfg.GroupID = "brain"
	}
	if cfg.StartOffset == "" {
		cfg.StartOffset = "earliest"
	}
	return &Door{cfg: cfg, Items: make(chan obs.Input, 256), Stats: &Stats{}}
}

// Run consumes until ctx is cancelled. It never constructs a kgo.Producer or calls Produce: this
// package imports only the consumer surface of franz-go (grep-checked by make gate-phase2's
// G-PRD-1 target).
func (d *Door) Run(ctx context.Context) error {
	opts := []kgo.Opt{
		kgo.SeedBrokers(d.cfg.Brokers...),
		kgo.ConsumeTopics(d.cfg.Topic),
		kgo.ConsumerGroup(d.cfg.GroupID),
	}
	if d.cfg.StartOffset == "earliest" {
		opts = append(opts, kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	} else {
		opts = append(opts, kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()))
	}
	cl, err := kgo.NewClient(opts...)
	if err != nil {
		return fmt.Errorf("kafka: client: %w", err)
	}
	defer cl.Close()
	d.Stats.Connected.Store(true)
	defer d.Stats.Connected.Store(false)

	for ctx.Err() == nil {
		fetches := cl.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			log.Printf("kafka: fetch error topic=%s partition=%d: %v", topic, partition, err)
		})
		fetches.EachRecord(func(r *kgo.Record) {
			d.handle(r)
		})
	}
	return ctx.Err()
}

func (d *Door) handle(r *kgo.Record) {
	d.Stats.EventsIn.Add(1)
	d.Stats.LastEvent.Store(time.Now().UnixNano())
	in, err := parseCoTRecord(r.Value, int32(r.Partition), r.Offset, d.cfg.Topic)
	if err != nil {
		d.Stats.Rejected.Add(1)
		msg := err.Error()
		d.Stats.LastRejection.Store(&msg)
		return
	}
	d.Items <- in
}

// ParseRecord is the decode path handle() uses, exported so gate tests can prove G-OBS-2's
// evidence-ID property for the Kafka door without standing up a live broker: franz-go has no
// embedded test broker, so the broker-wiring half of this door is exercised instead by
// scripts/testbed-up.sh against a real Redpanda container (ops/phase-2/BUILD-REPORT.md records
// this split). This function is the real production decode logic either way — handle() above
// calls nothing else.
func ParseRecord(value []byte, partition int32, offset int64, topic string) (obs.Input, error) {
	return parseCoTRecord(value, partition, offset, topic)
}

func parseCoTRecord(value []byte, partition int32, offset int64, topic string) (obs.Input, error) {
	var rec cotRecord
	if err := json.Unmarshal(value, &rec); err != nil {
		return obs.Input{}, fmt.Errorf("%w: kafka cot: invalid JSON: %v", obs.ErrSchema, err)
	}
	if rec.UID == "" || rec.Type == "" || rec.How == "" {
		return obs.Input{}, fmt.Errorf("%w: kafka cot: missing uid/type/how", obs.ErrSchema)
	}
	tSource, err := parseTime(rec.Time)
	if err != nil {
		// t_source is never filled from t_receipt (G-OBS-4): a record with no source time is
		// rejected, not defaulted.
		return obs.Input{}, fmt.Errorf("%w: kafka cot: bad time %q: %v", obs.ErrSchema, rec.Time, err)
	}

	payload := obs.CoTPayload{
		UID:      rec.UID,
		Type:     rec.Type,
		How:      rec.How,
		Stale:    rec.Stale,
		Callsign: rec.Callsign,
		Group:    rec.Group,
		Remarks:  rec.Remarks,
		Detail:   rec.DetailXML,
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return obs.Input{}, fmt.Errorf("%w: kafka cot: %v", obs.ErrSchema, err)
	}

	var pos *obs.Position
	if rec.Lat != 0 || rec.Lon != 0 {
		pos = &obs.Position{Lat: rec.Lat, Lon: rec.Lon, HAE: rec.HAE, CE: rec.CE, LE: rec.LE}
	}

	p, o := partition, offset
	return obs.Input{
		Lane:       obs.LaneCoT,
		Door:       obs.DoorKafka,
		Source:     obs.Source{Kind: "kafka", Name: topic, Partition: &p, Offset: &o},
		TSource:    &tSource,
		Position:   pos,
		Producer:   obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForCoT(rec.UID, tSource),
		Payload:    payloadJSON,
	}, nil
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, fmt.Errorf("empty")
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02T15:04:05.000Z", s)
}
