// voicegen is a one-time, developer-machine generator (phase-3 brief item 3): it scripts a
// 15-call synthetic net between ALPHA 1, BRAVO 2 and CONTROL — same invented callsigns, times
// and grid area as phase 2's patrol (internal/testharness.Patrol, Bridge) — renders each call
// with macOS `say` (a distinct voice per speaker) and `ffmpeg` (Opus encode, and background
// noise mixed into one call), and writes testdata/voice/script.json as the ground truth.
//
// It is NOT part of cmd/braind's dependency closure and is NOT run by make gate-phase3 — `say`
// and `ffmpeg` are host tools, not something a gate can assume everywhere. Its output
// (testdata/voice/*.ogg, script.json, roster.json) is committed, generated-once data, the exact
// relationship cmd/patrolgen has to testdata/patrol — except patrolgen is pure Go and IS safe to
// rerun inside a gate, so it stays wired into make gate-phase2; this one is run by hand and the
// result checked in (BUILD-REPORT.md records that split and why).
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Call is one radio transmission in the scripted net.
type Call struct {
	Index      int      `json:"index"`
	MumbleUser string   `json:"mumble_user"`
	Callsign   string   `json:"callsign"`
	Voice      string   `json:"-"` // macOS `say` voice, not part of the ground truth
	Text       string   `json:"text"`
	NominalT   string   `json:"nominal_time"` // flavor only — see BUILD-REPORT.md
	Grids      []string `json:"grids"`
	Counts     []string `json:"counts"`
	Equipment  []string `json:"equipment"`
	Noisy      bool     `json:"noisy"`
	AudioFile  string   `json:"audio_file"`
}

// Roster mirrors internal/voice.Roster's JSON shape exactly (kept as a plain struct here
// rather than importing internal/voice, so this generator has no dependency on product code).
type Roster struct {
	Bindings []RosterBinding `json:"bindings"`
}
type RosterBinding struct {
	MumbleUser string `json:"mumble_user"`
	Callsign   string `json:"callsign"`
	CoTUID     string `json:"cot_uid"`
}

const (
	alpha1  = "alpha1"
	bravo2  = "bravo2"
	control = "control"

	voiceAlpha1  = "Fred"     // en_US male
	voiceBravo2  = "Daniel"   // en_GB male — distinct accent from Alpha 1
	voiceControl = "Samantha" // en_US female — HQ operator
)

func script(startTime time.Time) []Call {
	t := func(offsetSec int) string {
		return startTime.Add(time.Duration(offsetSec) * time.Second).UTC().Format(time.RFC3339)
	}
	return []Call{
		{Index: 1, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(0),
			Text: "Alpha 1, Alpha 1, this is Control, radio check, over."},
		{Index: 2, MumbleUser: alpha1, Callsign: "ALPHA 1", Voice: voiceAlpha1, NominalT: t(20),
			Text: "Control, this is Alpha 1, read you five, over."},
		{Index: 3, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(40),
			Text: "Alpha 1, roger, out."},
		{Index: 4, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(70),
			Text: "Bravo 2, Bravo 2, this is Control, radio check, over."},
		{Index: 5, MumbleUser: bravo2, Callsign: "BRAVO 2", Voice: voiceBravo2, NominalT: t(90),
			Text: "Control, this is Bravo 2, read you five, over."},
		{Index: 6, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(110),
			Text: "Bravo 2, roger, out."},
		{Index: 7, MumbleUser: bravo2, Callsign: "BRAVO 2", Voice: voiceBravo2, NominalT: t(150),
			Text:      "Control, this is Bravo 2, contact, two vehicles, white pickups, by the bridge, grid four two five zero one one, two personnel dismounted, over.",
			Grids:     []string{"425011"},
			Counts:    []string{"two", "two"},
			Equipment: []string{"vehicles", "pickups"}},
		{Index: 8, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(180),
			Text:  "Bravo 2, this is Control, roger, contact grid four two five zero one one, continue to observe, out.",
			Grids: []string{"425011"}},
		{Index: 9, MumbleUser: bravo2, Callsign: "BRAVO 2", Voice: voiceBravo2, NominalT: t(210),
			Text: "Control, this is Bravo 2, wilco, continuing to observe, out."},
		{Index: 10, MumbleUser: alpha1, Callsign: "ALPHA 1", Voice: voiceAlpha1, NominalT: t(250),
			Text: "Control, this is Alpha 1, moving to support Bravo 2, over."},
		{Index: 11, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(280),
			Text: "Alpha 1, this is Control, roger, out."},
		{Index: 12, MumbleUser: bravo2, Callsign: "BRAVO 2", Voice: voiceBravo2, NominalT: t(320), Noisy: true,
			Text:      "Control, this is Bravo 2, be advised, three vehicles now, two technicals with weapons mounted, wait, out.",
			Counts:    []string{"three", "two"},
			Equipment: []string{"vehicles", "technicals", "weapons"}},
		{Index: 13, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(360),
			Text:      "All stations, this is Control, be advised, Bravo 2 reports three vehicles, two technicals, weapons mounted, acknowledge, over.",
			Counts:    []string{"three", "two"},
			Equipment: []string{"vehicles", "technicals", "weapons"}},
		{Index: 14, MumbleUser: alpha1, Callsign: "ALPHA 1", Voice: voiceAlpha1, NominalT: t(400),
			Text: "Control, this is Alpha 1, acknowledged, at the bridge now, no further contact, over."},
		{Index: 15, MumbleUser: control, Callsign: "CONTROL", Voice: voiceControl, NominalT: t(430),
			Text: "Alpha 1, Bravo 2, this is Control, stand down, net closed, out."},
	}
}

func main() {
	outDir := "testdata/voice"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatal(err)
	}

	// Phase 2's patrol starts 2026-12-08T06:00:00Z (internal/gate's readPatrolEvents) — same
	// invented day, the net opening a couple of minutes in, well inside its 15-minute window.
	start := time.Date(2026, 12, 8, 6, 2, 0, 0, time.UTC)
	calls := script(start)

	for i := range calls {
		c := &calls[i]
		audioName := fmt.Sprintf("call-%02d-%s.ogg", c.Index, c.MumbleUser)
		c.AudioFile = audioName
		if err := renderCall(outDir, audioName, c.Voice, c.Text, c.Noisy); err != nil {
			log.Fatalf("call %d: %v", c.Index, err)
		}
		log.Printf("rendered call %d/%d: %s (%s)%s", c.Index, len(calls), c.Callsign, audioName, noisyTag(c.Noisy))
	}

	scriptOut := struct {
		Net   string `json:"net"`
		Start string `json:"start"`
		Calls []Call `json:"calls"`
	}{Net: "patrol", Start: start.UTC().Format(time.RFC3339), Calls: calls}
	writeJSON(filepath.Join(outDir, "script.json"), scriptOut)

	roster := Roster{Bindings: []RosterBinding{
		{MumbleUser: alpha1, Callsign: "ALPHA 1", CoTUID: "BRAIN-TEST-ALPHA1"},
		{MumbleUser: bravo2, Callsign: "BRAVO 2", CoTUID: "BRAIN-TEST-BRAVO2"},
		{MumbleUser: control, Callsign: "CONTROL", CoTUID: "BRAIN-TEST-CONTROL"},
	}}
	writeJSON(filepath.Join(outDir, "roster.json"), roster)

	log.Printf("wrote %s/script.json and %s/roster.json", outDir, outDir)
}

func noisyTag(n bool) string {
	if n {
		return " [NOISY]"
	}
	return ""
}

// renderCall runs `say` to an AIFF, optionally mixes in background noise with ffmpeg, then
// encodes to Ogg Opus 48kHz mono — the exact format internal/testharness.OggOpusPackets reads
// and the exact format Mumble/Opus itself uses (AudioSampleRate).
func renderCall(outDir, audioName, voice, text string, noisy bool) error {
	tmpAiff, err := os.CreateTemp("", "voicegen-*.aiff")
	if err != nil {
		return err
	}
	tmpAiff.Close()
	defer os.Remove(tmpAiff.Name())

	if out, err := exec.Command("say", "-v", voice, "-o", tmpAiff.Name(), text).CombinedOutput(); err != nil {
		return fmt.Errorf("say: %w: %s", err, out)
	}

	outPath := filepath.Join(outDir, audioName)
	var ffArgs []string
	if noisy {
		// Mix in a quiet pink-noise bed (radio static stand-in) under the voice, per brief item
		// 3 ("one call with background noise added"). -20dB relative to the voice track.
		ffArgs = []string{
			"-y", "-i", tmpAiff.Name(),
			"-f", "lavfi", "-i", "anoisesrc=color=pink:amplitude=0.05",
			"-filter_complex", "[0:a]aresample=48000,aformat=channel_layouts=mono[voice];[voice][1:a]amix=inputs=2:duration=first:dropout_transition=0[out]",
			"-map", "[out]", "-ar", "48000", "-ac", "1", "-c:a", "libopus", "-b:a", "24k", outPath,
		}
	} else {
		ffArgs = []string{"-y", "-i", tmpAiff.Name(), "-ar", "48000", "-ac", "1", "-c:a", "libopus", "-b:a", "24k", outPath}
	}
	if out, err := exec.Command("ffmpeg", ffArgs...).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, out)
	}
	return nil
}

func writeJSON(path string, v any) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		log.Fatal(err)
	}
}
