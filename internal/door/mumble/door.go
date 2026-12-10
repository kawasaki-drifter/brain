// Package mumble's Door never transmits audio — this is a design property, not a runtime check:
//
//  1. Client (client.go) has exactly one write path, writeFrame, used only by sendVersion,
//     sendAuthenticate, pingLoop and JoinConfiguredChannel — none of which construct a type-1
//     (UDPTunnel) frame. There is no function anywhere in this package that builds one.
//  2. Even if one existed, countingConn (conn.go) classifies every byte written by its own
//     content (the frame's type field), not by which function called Write, so a future call
//     site the static audit does not yet know the name of (REVIEW-BRIEF.md's "V7") is still
//     caught at the byte level.
//  3. The underlying net.Conn is never reachable outside countingConn: Client holds it as an
//     unexported field typed net.Conn, never embedded (the exact shape internal/door/tak's
//     REVIEW.md finding 2 asked for after a promoted embedded field there turned out reachable).
//
// Door runs one Client per configured channel (Murmur only routes a user's audio to users
// sharing their channel) and turns each user's Opus stream into voice-activity segments: Mumble
// only sends audio while a user is actually talking, so a talk spurt — bounded by the
// terminator bit the server already sets on the last frame — IS the voice-activity boundary;
// this package does not run its own energy-based VAD on top.
package mumble

import (
	"context"
	"log"
	"time"

	opus "github.com/pion/opus"
)

// Config is the door's full configuration: one server, several channels. Username is shared
// across every per-channel connection (one Mumble session per channel, same identity).
type Config struct {
	ServerAddr            string
	InsecureSkipTLSVerify bool
	Username              string
	Channels              []string
	Net                   string // short name for this deployment, used in evidence IDs (e.g. "patrol")
}

// VoiceSegment is one completed talk spurt: a user started talking, the decoded PCM accumulated
// while they did, and they stopped (or the terminator bit arrived). SampleRate is always 48000
// mono (Mumble/Opus's fixed format — AudioSampleRate in the public protocol); whisper.cpp
// resamples internally, so this package does not.
type VoiceSegment struct {
	Net        string
	Channel    string
	MumbleUser string
	Session    uint32
	StartWall  time.Time
	EndWall    time.Time
	PCM        []int16
	SampleRate int
}

// Door runs every configured channel's connection and emits completed segments on Segments.
type Door struct {
	cfg      Config
	Segments chan VoiceSegment
	// PerChannelStats lets /v1/status show each channel connection's counters (including the
	// audio-bytes-sent figure that must read zero for the life of the process).
	PerChannelStats map[string]*Stats
}

func New(cfg Config) *Door {
	stats := make(map[string]*Stats, len(cfg.Channels))
	for _, ch := range cfg.Channels {
		stats[ch] = &Stats{}
	}
	return &Door{cfg: cfg, Segments: make(chan VoiceSegment, 64), PerChannelStats: stats}
}

// Run connects to every configured channel and blocks until ctx is cancelled. Each channel
// reconnects on its own 3-second backoff if the connection drops — the same shape
// internal/door/tak.Door.runStream uses for the TAK streaming door.
func (d *Door) Run(ctx context.Context) {
	done := make(chan struct{})
	for _, ch := range d.cfg.Channels {
		go func(channel string) {
			d.runChannel(ctx, channel)
			done <- struct{}{}
		}(ch)
	}
	for range d.cfg.Channels {
		<-done
	}
}

func (d *Door) runChannel(ctx context.Context, channel string) {
	stats := d.PerChannelStats[channel]
	for {
		if ctx.Err() != nil {
			return
		}
		d.connectAndServe(ctx, channel, stats)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (d *Door) connectAndServe(ctx context.Context, channel string, stats *Stats) {
	c, err := Dial(clientConfig(d.cfg, channel), 15*time.Second, stats)
	if err != nil {
		log.Printf("mumble: %s: dial: %v", channel, err)
		return
	}
	defer c.Close()

	if err := c.JoinConfiguredChannel(); err != nil {
		log.Printf("mumble: %s: join: %v", channel, err)
		return
	}

	assembler := newSegmentAssembler(d.cfg.Net, channel, d.Segments)
	c.OnAudio = assembler.onAudio

	<-ctx.Done()
}

func clientConfig(cfg Config, channel string) connConfig {
	return connConfig{
		ServerAddr:            cfg.ServerAddr,
		InsecureSkipTLSVerify: cfg.InsecureSkipTLSVerify,
		Username:              cfg.Username,
		Channel:               channel,
	}
}

// segmentAssembler turns one channel connection's per-session Opus frames into VoiceSegments.
// It is owned by exactly one Client's readLoop goroutine (OnAudio is only ever called there, in
// order), so its map needs no lock.
type segmentAssembler struct {
	net, channel string
	out          chan<- VoiceSegment
	active       map[uint32]*activeSegment
}

type activeSegment struct {
	decoder    opus.Decoder
	userName   string
	pcm        []int16
	startWall  time.Time
	lastSeq    uint64
}

func newSegmentAssembler(net, channel string, out chan<- VoiceSegment) *segmentAssembler {
	return &segmentAssembler{net: net, channel: channel, out: out, active: map[uint32]*activeSegment{}}
}

// opusMaxFrameSamples bounds one decoded Opus frame: 120ms at 48kHz mono, the protocol's own
// maximum frame duration (AudioMaximumFrameSize in the public spec).
const opusMaxFrameSamples = 48000 / 1000 * 120

func (a *segmentAssembler) onAudio(session uint32, userName string, seq uint64, opusFrame []byte, final bool) {
	seg, ok := a.active[session]
	if !ok {
		dec, err := opus.NewDecoderWithOutput(48000, 1)
		if err != nil {
			log.Printf("mumble: opus decoder init: %v", err)
			return
		}
		seg = &activeSegment{decoder: dec, userName: userName, startWall: time.Now()}
		a.active[session] = seg
	}

	pcmBuf := make([]int16, opusMaxFrameSamples)
	n, err := seg.decoder.DecodeToInt16(opusFrame, pcmBuf)
	if err != nil {
		log.Printf("mumble: opus decode (session %d): %v", session, err)
		delete(a.active, session)
		return
	}
	seg.pcm = append(seg.pcm, pcmBuf[:n]...)
	seg.lastSeq = seq

	if final {
		delete(a.active, session)
		a.out <- VoiceSegment{
			Net:        a.net,
			Channel:    a.channel,
			MumbleUser: seg.userName,
			Session:    session,
			StartWall:  seg.startWall,
			EndWall:    time.Now(),
			PCM:        seg.pcm,
			SampleRate: 48000,
		}
	}
}
