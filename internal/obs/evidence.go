package obs

import (
	"fmt"
	"time"
)

// VoiceKey is the stable identity a "voice" observation's evidence ID and every "span" evidence
// ID derived from it share as a prefix (design doc §4.1: "<voice obs evidence key>#<t0_ms>-
// <t1_ms>" — this type IS that key). It is derived from facts the wire gives (net, channel,
// speaker, t_source), never from anything brain infers, so the same talk spurt replayed through
// the same door always derives the identical key.
type VoiceKey struct {
	Net        string
	Channel    string
	MumbleUser string
	TSource    time.Time
}

func (k VoiceKey) String() string {
	return fmt.Sprintf("%s/%s/%s@%s", k.Net, k.Channel, k.MumbleUser, k.TSource.UTC().Format("2006-01-02T15:04:05.000Z"))
}

// EvidenceIDForVoice derives the "voice" evidence ID: ev:voice:<net>/<channel>/<mumbleUser>@<t_source>.
func EvidenceIDForVoice(k VoiceKey) string {
	return "ev:voice:" + k.String()
}

// EvidenceIDForSpan derives the §4.1 "span" evidence ID: ev:span:<voice obs evidence
// key>#<t0_ms>-<t1_ms>. t0Ms/t1Ms are milliseconds from the START of the voice segment (the
// same origin the transcript's word timings use), not wall-clock.
func EvidenceIDForSpan(k VoiceKey, t0Ms, t1Ms int64) string {
	return fmt.Sprintf("ev:span:%s#%d-%d", k.String(), t0Ms, t1Ms)
}

// VoicePayload is the §3 "voice" lane payload.
type VoicePayload struct {
	Net     string       `json:"net"`
	Speaker VoiceSpeaker `json:"speaker"`
	Start   time.Time    `json:"start"`
	End     time.Time    `json:"end"`
	Media   VoiceMedia   `json:"media"`
}

type VoiceSpeaker struct {
	MumbleUser string `json:"mumble_user"`
	Session    uint32 `json:"session"`
}

type VoiceMedia struct {
	URL   string `json:"url"`
	Codec string `json:"codec"`
}

// Word is one §3 "transcript" word: w (the word text), t0/t1 (milliseconds from the voice
// segment's start — the same origin EvidenceIDForSpan uses), p (ASR confidence, 0-1).
type Word struct {
	W  string  `json:"w"`
	T0 int64   `json:"t0"`
	T1 int64   `json:"t1"`
	P  float64 `json:"p"`
}

// EntityKind is the closed set §6 (phase-3 brief item 6) extracts, deterministically, from a
// transcript — never a model guess.
type EntityKind string

const (
	EntityGrid      EntityKind = "grid"
	EntityCallsign  EntityKind = "callsign"
	EntityCount     EntityKind = "count"
	EntityEquipment EntityKind = "equipment"
)

// Entity is one extracted entity with its character span into TranscriptPayload.Text, so it can
// be cited precisely (ev:span's #t0-t1 is a TIME window; CharSpan is where in the TEXT it is).
type Entity struct {
	Kind     EntityKind `json:"kind"`
	Text     string     `json:"text"`
	CharSpan [2]int     `json:"char_span"` // [start, end) byte offsets into Text
}

// TranscriptPayload is the §3 "transcript" lane payload.
type TranscriptPayload struct {
	VoiceObs string   `json:"voice_obs"` // the evidence_id of the "voice" observation this cites
	Text     string   `json:"text"`
	Words    []Word   `json:"words"`
	Language string   `json:"language"`
	Entities []Entity `json:"entities"`
}
