// voicepub plays testdata/voice/script.json's scripted net into a real Mumble server, one
// sender connection per speaker (mumble_user), each paced against the script's own
// nominal_time field (phase-7 brief item 5: "the voice net" as part of `make demo`'s live
// scenario). Test/demo harness only — it uses internal/testharness.MumbleSender, which that
// package's own doc comment already names as "test/demo only — never imported by cmd/braind or
// any package under internal/door" (the voice door itself can never transmit).
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"brain/internal/testharness"
)

type call struct {
	Index      int    `json:"index"`
	MumbleUser string `json:"mumble_user"`
	Callsign   string `json:"callsign"`
	Text       string `json:"text"`
	NominalT   string `json:"nominal_time"`
	AudioFile  string `json:"audio_file"`
}

type script struct {
	Net   string `json:"net"`
	Start string `json:"start"`
	Calls []call `json:"calls"`
}

func main() {
	addr := flag.String("addr", "127.0.0.1:64738", "Mumble server address (host:port)")
	insecure := flag.Bool("insecure", true, "skip TLS verification (self-signed server cert)")
	channel := flag.String("channel", "Root", "channel every speaker joins (must already exist on the server -- Murmur's \"Root\" always does; a demo config.json's mumble.channels must name the SAME channel)")
	scriptPath := flag.String("script", "testdata/voice/script.json", "path to voicegen's script.json")
	audioDir := flag.String("audio-dir", "testdata/voice", "directory holding the .ogg files script.json names")
	speed := flag.Float64("speed", 1.0, "playback speed multiplier (1 = real time, matches cmd/replay's convention)")
	flag.Parse()

	raw, err := os.ReadFile(*scriptPath)
	if err != nil {
		log.Fatalf("voicepub: reading %q: %v", *scriptPath, err)
	}
	var s script
	if err := json.Unmarshal(raw, &s); err != nil {
		log.Fatalf("voicepub: %q is not JSON: %v", *scriptPath, err)
	}
	start, err := time.Parse(time.RFC3339, s.Start)
	if err != nil {
		log.Fatalf("voicepub: script start %q: %v", s.Start, err)
	}

	byUser := map[string][]call{}
	for _, c := range s.Calls {
		byUser[c.MumbleUser] = append(byUser[c.MumbleUser], c)
	}

	var wg sync.WaitGroup
	t0 := time.Now()
	for user, calls := range byUser {
		wg.Add(1)
		go func(user string, calls []call) {
			defer wg.Done()
			playUser(*addr, *insecure, *channel, *audioDir, user, calls, start, t0, *speed)
		}(user, calls)
	}
	wg.Wait()
	log.Printf("voicepub: net %q complete (%d calls across %d speakers)", s.Net, len(s.Calls), len(byUser))
}

func playUser(addr string, insecure bool, channel, audioDir, user string, calls []call, scriptStart, t0 time.Time, speed float64) {
	sender, err := testharness.DialMumbleSender(addr, insecure, user, "")
	if err != nil {
		log.Printf("voicepub: %s: dial: %v", user, err)
		return
	}
	defer sender.Close()
	if err := sender.JoinChannel(channel); err != nil {
		log.Printf("voicepub: %s: join %q: %v", user, channel, err)
		return
	}

	for _, c := range calls {
		nominal, err := time.Parse(time.RFC3339, c.NominalT)
		if err != nil {
			log.Printf("voicepub: %s: call %d: bad nominal_time %q: %v", user, c.Index, c.NominalT, err)
			continue
		}
		wait := time.Duration(float64(nominal.Sub(scriptStart)) / speed)
		if sleepUntil := t0.Add(wait); time.Now().Before(sleepUntil) {
			time.Sleep(time.Until(sleepUntil))
		}

		path := filepath.Join(audioDir, c.AudioFile)
		oggBytes, err := os.ReadFile(path)
		if err != nil {
			log.Printf("voicepub: %s: call %d: reading %q: %v", user, c.Index, path, err)
			continue
		}
		packets, err := testharness.OggOpusPackets(oggBytes)
		if err != nil {
			log.Printf("voicepub: %s: call %d: decoding %q: %v", user, c.Index, path, err)
			continue
		}
		log.Printf("voicepub: %s (%s) call %d: %q", c.Callsign, user, c.Index, c.Text)
		if err := sender.SendTalkSpurt(packets, 20*time.Millisecond); err != nil {
			log.Printf("voicepub: %s: call %d: send: %v", user, c.Index, err)
		}
	}
}
