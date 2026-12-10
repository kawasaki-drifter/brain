package voice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"brain/internal/obs"
)

// ErrModelDigestMismatch is returned, named, when the ASR model file on disk does not hash to
// the pinned digest — the magazine/loadout fail-closed property (phase-3 brief item 4, G-VOX-5),
// mirroring services/inference's pinned-artifact pattern (LoadEntailArtifacts et al.): a digest
// mismatch refuses to load, it does not fall back to "use whatever is there."
var ErrModelDigestMismatch = errors.New("voice: ASR model file does not match its pinned SHA-256 digest")

// Model is one content-verified whisper.cpp ggml model file, ready to pass to whisper-cli.
type Model struct {
	Path          string
	WeightsDigest string // the VERIFIED sha256, lowercase hex — always equal to the pin that was checked
}

// LoadPinnedModel verifies path's whole-file SHA-256 against pinnedSHA256 before returning a
// usable Model. The hash is streamed (io.Copy into the hasher) rather than reading the ~1.6 GB
// model into memory first — the same "don't buffer what you don't have to" discipline
// core/artefact.ReadWhole documents for control files, scaled to a weights file instead of
// capped away from one.
func LoadPinnedModel(path, pinnedSHA256 string) (*Model, error) {
	if pinnedSHA256 == "" {
		return nil, fmt.Errorf("voice: no pinned digest configured for ASR model %q — a pin with no digest attests nothing", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("voice: opening ASR model %q: %w", path, err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, fmt.Errorf("voice: hashing ASR model %q: %w", path, err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	want := strings.ToLower(pinnedSHA256)
	if got != want {
		return nil, fmt.Errorf("%w: %q has sha256 %s, pin requires %s", ErrModelDigestMismatch, path, got, want)
	}
	return &Model{Path: path, WeightsDigest: got}, nil
}

// Transcriber runs whisper.cpp as a local subprocess (judgement call, recorded in
// BUILD-REPORT.md: a subprocess over a cgo binding keeps the Go build free of C toolchain
// coupling to whisper.cpp/ggml, at the cost of a process-per-segment — acceptable since segments
// are short radio calls, not a continuous stream).
type Transcriber struct {
	Model    *Model
	BinPath  string // whisper-cli; defaults to PATH lookup
	Language string // "" = auto-detect; the net script always sets "en"
}

func NewTranscriber(model *Model, language string) (*Transcriber, error) {
	bin, err := exec.LookPath("whisper-cli")
	if err != nil {
		return nil, fmt.Errorf("voice: whisper-cli not found on PATH: %w", err)
	}
	return &Transcriber{Model: model, BinPath: bin, Language: language}, nil
}

// Result is one segment's ASR output.
type Result struct {
	Text           string
	Words          []obs.Word
	Language       string
	ElapsedSeconds float64 // wall-clock time whisper-cli took
	AudioSeconds   float64 // the input's own duration, for the caller's real-time-factor math
}

// TranscribeWAV runs whisper-cli over a 16-bit PCM WAV file (any sample rate — whisper.cpp
// resamples internally; confirmed empirically against 48kHz input while building this package)
// and returns word-level timings in milliseconds from the start of the clip.
func (t *Transcriber) TranscribeWAV(wavPath string, audioSeconds float64) (*Result, error) {
	outBase := wavPath + ".whisperout"
	defer os.Remove(outBase + ".json")

	args := []string{
		"-m", t.Model.Path,
		"-f", wavPath,
		"-ml", "1", "-sow", // one word per segment, split on word not token
		"-oj", "-ojf", // JSON output, full detail (per-token probability)
		"-of", outBase,
		"-np", // no progress spam
	}
	if t.Language != "" {
		args = append(args, "-l", t.Language)
	} else {
		args = append(args, "-l", "auto")
	}

	start := time.Now()
	cmd := exec.Command(t.BinPath, args...) // netaudit-allow: the one whisper-cli spawn, local ASR subprocess, no network args
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("voice: whisper-cli: %w (stderr: %s)", err, stderr.String())
	}
	elapsed := time.Since(start).Seconds()

	raw, err := os.ReadFile(outBase + ".json")
	if err != nil {
		return nil, fmt.Errorf("voice: reading whisper-cli JSON output: %w", err)
	}
	var doc whisperJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("voice: parsing whisper-cli JSON output: %w", err)
	}

	var words []obs.Word
	var textParts []string
	for _, seg := range doc.Transcription {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			continue
		}
		textParts = append(textParts, text)
		var p float64
		if len(seg.Tokens) > 0 {
			p = seg.Tokens[0].P
		}
		words = append(words, obs.Word{W: text, T0: seg.Offsets.From, T1: seg.Offsets.To, P: p})
	}

	return &Result{
		Text:           strings.Join(textParts, " "),
		Words:          words,
		Language:       doc.Result.Language,
		ElapsedSeconds: elapsed,
		AudioSeconds:   audioSeconds,
	}, nil
}

// whisperJSON is the shape of whisper-cli -oj -ojf's output file — only the fields this
// package reads.
type whisperJSON struct {
	Result struct {
		Language string `json:"language"`
	} `json:"result"`
	Transcription []struct {
		Offsets struct {
			From int64 `json:"from"`
			To   int64 `json:"to"`
		} `json:"offsets"`
		Text   string `json:"text"`
		Tokens []struct {
			Text string  `json:"text"`
			P    float64 `json:"p"`
		} `json:"tokens"`
	} `json:"transcription"`
}

// WriteWAV16 writes mono 16-bit PCM samples as a WAV file — the one format whisper.cpp's
// miniaudio reader always accepts regardless of sample rate (confirmed empirically: a 48kHz
// file transcribes correctly without brain resampling it itself first).
func WriteWAV16(path string, pcm []int16, sampleRate int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dataLen := len(pcm) * 2
	hdr := make([]byte, 44)
	copy(hdr[0:4], "RIFF")
	putLE32(hdr[4:8], uint32(36+dataLen))
	copy(hdr[8:12], "WAVE")
	copy(hdr[12:16], "fmt ")
	putLE32(hdr[16:20], 16)
	putLE16(hdr[20:22], 1) // PCM
	putLE16(hdr[22:24], 1) // mono
	putLE32(hdr[24:28], uint32(sampleRate))
	putLE32(hdr[28:32], uint32(sampleRate*2))
	putLE16(hdr[32:34], 2)
	putLE16(hdr[34:36], 16)
	copy(hdr[36:40], "data")
	putLE32(hdr[40:44], uint32(dataLen))
	if _, err := f.Write(hdr); err != nil {
		return err
	}
	buf := make([]byte, dataLen)
	for i, s := range pcm {
		putLE16(buf[i*2:], uint16(s))
	}
	_, err = f.Write(buf)
	return err
}

func putLE32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}
func putLE16(b []byte, v uint16) {
	b[0], b[1] = byte(v), byte(v>>8)
}

// ModelsDir is where whisper.cpp model files are fetched to, once, outside the repo —
// ~/.brain/models (CLAUDE.md "model digest, record its SHA-256... into ~/.brain/models/, not
// into the repo").
func ModelsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".brain", "models"), nil
}
