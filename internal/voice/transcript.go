package voice

import (
	"encoding/json"
	"fmt"

	"brain/internal/door/mumble"
	"brain/internal/obs"
)

// BuildVoiceObservation turns one completed talk spurt into the §3 "voice" lane obs.Input.
// mediaURL/mediaCodec describe where the decoded PCM was written (asr.go's WriteWAV16 output;
// brain has no media server for Mumble, unlike the RTSP/MediaMTX video lane, so the WAV file
// brain itself wrote IS the media reference — recorded as a judgement call in BUILD-REPORT.md).
func BuildVoiceObservation(seg mumble.VoiceSegment, mediaURL string) obs.Input {
	key := obs.VoiceKey{Net: seg.Net, Channel: seg.Channel, MumbleUser: seg.MumbleUser, TSource: seg.StartWall}
	payload := obs.VoicePayload{
		Net:     seg.Net,
		Speaker: obs.VoiceSpeaker{MumbleUser: seg.MumbleUser, Session: seg.Session},
		Start:   seg.StartWall,
		End:     seg.EndWall,
		Media:   obs.VoiceMedia{URL: mediaURL, Codec: "pcm_s16le@48000"},
	}
	raw, _ := json.Marshal(payload)
	tSource := seg.StartWall
	return obs.Input{
		Lane:       obs.LaneVoice,
		Door:       obs.DoorMumble,
		Source:     obs.Source{Kind: "mumble", Name: seg.Net + "/" + seg.Channel},
		TSource:    &tSource,
		Producer:   obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForVoice(key),
		Payload:    raw,
	}
}

// EvidenceIDForTranscript mints the transcript observation's own evidence ID. Not one of
// design-doc §4.1's four listed kinds (cot/span/frames/track/sensor/rule) — those are what a
// CLAIM may cite; a transcript observation is cited only indirectly, through the "span" IDs
// SpanEvidenceIDForEntity derives from it. It still needs an identity of its own so the store
// can look it up (ByEvidenceID) and G-VOX-4 can assert "the transcript observation cites an
// EXISTING voice observation" by resolving VoiceObs independently of this ID.
func EvidenceIDForTranscript(k obs.VoiceKey) string {
	return "ev:transcript:" + k.String()
}

// BuildTranscriptObservation turns one ASR result into the §3 "transcript" lane obs.Input,
// citing the voice observation it came from (payload.voice_obs) and carrying every
// deterministically extracted entity (entity.go).
func BuildTranscriptObservation(seg mumble.VoiceSegment, voiceEvidenceID string, result *Result, model *Model, roster []string, equipmentWords []string) obs.Input {
	entities := Extract(result.Text, roster, equipmentWords)
	payload := obs.TranscriptPayload{
		VoiceObs: voiceEvidenceID,
		Text:     result.Text,
		Words:    result.Words,
		Language: result.Language,
		Entities: entities,
	}
	raw, _ := json.Marshal(payload)
	key := obs.VoiceKey{Net: seg.Net, Channel: seg.Channel, MumbleUser: seg.MumbleUser, TSource: seg.StartWall}
	tSource := seg.StartWall
	return obs.Input{
		Lane:    obs.LaneTranscript,
		Door:    obs.DoorMumble,
		Source:  obs.Source{Kind: "mumble", Name: seg.Net + "/" + seg.Channel},
		TSource: &tSource,
		Producer: obs.Producer{
			Kind:          "model",
			Capability:    "asr",
			ModelName:     "whisper-large-v3-turbo",
			WeightsDigest: model.WeightsDigest,
		},
		EvidenceID: EvidenceIDForTranscript(key),
		Payload:    raw,
	}
}

// wordCharSpans returns each word's [start,end) byte offset in strings.Join(words, " ") —
// recomputed rather than carried on obs.Word (whose shape is the design doc's §3 spec exactly:
// w/t0/t1/p, nothing more) so a stored transcript's words[] stays exactly that shape and this
// mapping is derived, on demand, the same way every other evidence ID in this codebase is.
func wordCharSpans(words []obs.Word) [][2]int {
	spans := make([][2]int, len(words))
	pos := 0
	for i, w := range words {
		start := pos
		end := start + len(w.W)
		spans[i] = [2]int{start, end}
		pos = end + 1 // " " separator, matching strings.Join(parts, " ") in asr.go
	}
	return spans
}

// SpanEvidenceIDForEntity derives the §4.1 "span" evidence ID for one extracted entity: the
// voice observation's key, plus the time window (min t0, max t1 in milliseconds from segment
// start) of every word the entity's character span overlaps. ok is false if the entity's
// char_span does not overlap any word — which would mean entity.go matched text outside the
// words that produced it, a bug this function surfaces rather than silently mis-citing.
func SpanEvidenceIDForEntity(key obs.VoiceKey, words []obs.Word, e obs.Entity) (id string, ok bool) {
	spans := wordCharSpans(words)
	var t0, t1 int64
	found := false
	for i, s := range spans {
		if s[1] <= e.CharSpan[0] || s[0] >= e.CharSpan[1] {
			continue // no overlap
		}
		if !found {
			t0, t1 = words[i].T0, words[i].T1
			found = true
			continue
		}
		if words[i].T0 < t0 {
			t0 = words[i].T0
		}
		if words[i].T1 > t1 {
			t1 = words[i].T1
		}
	}
	if !found {
		return "", false
	}
	return obs.EvidenceIDForSpan(key, t0, t1), true
}

// VoiceKeyForSegment is a small convenience so callers (cmd/braind's pump, gate tests) don't
// re-type the four-field struct literal at every call site.
func VoiceKeyForSegment(seg mumble.VoiceSegment) obs.VoiceKey {
	return obs.VoiceKey{Net: seg.Net, Channel: seg.Channel, MumbleUser: seg.MumbleUser, TSource: seg.StartWall}
}

// ProcessSegment is the full phase-3 voice pipeline for one completed talk spurt: write the
// captured PCM as the voice observation's media, transcribe it, extract entities, and return
// both observations ready for store.Append (in order: voice first, so the transcript's citation
// resolves the moment it is appended next).
func ProcessSegment(seg mumble.VoiceSegment, mediaDir string, t *Transcriber, roster []string, equipmentWords []string) (voiceObs, transcriptObs obs.Input, result *Result, err error) {
	key := VoiceKeyForSegment(seg)
	wavPath := mediaDir + "/" + safeFileName(key.String()) + ".wav"
	if err := WriteWAV16(wavPath, seg.PCM, seg.SampleRate); err != nil {
		return obs.Input{}, obs.Input{}, nil, fmt.Errorf("voice: writing segment media: %w", err)
	}
	audioSeconds := float64(len(seg.PCM)) / float64(seg.SampleRate)
	result, err = t.TranscribeWAV(wavPath, audioSeconds)
	if err != nil {
		return obs.Input{}, obs.Input{}, nil, fmt.Errorf("voice: transcribing segment: %w", err)
	}
	voiceObs = BuildVoiceObservation(seg, "file://"+wavPath)
	transcriptObs = BuildTranscriptObservation(seg, voiceObs.EvidenceID, result, t.Model, roster, equipmentWords)
	return voiceObs, transcriptObs, result, nil
}

func safeFileName(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			b[i] = '_'
		}
	}
	return string(b)
}
