package main

// Phase 7 gate: G-UI-1 (hostile strings render inert on every surface) and G-UI-2 (zero
// non-loopback requests). Lives in package main (not internal/gate) because both checks need
// this package's own unexported newServer, and no cmd/braind-shaped seam is importable from
// internal/gate today — the same reason G-REP-1/G-PDF-1 (gate_replay_test.go, gate_pdf_test.go)
// live here too.
//
// github.com/chromedp/chromedp (MIT) drives a real headless Chrome — the one already installed
// on this Mac — over the Chrome DevTools Protocol; recorded in docs/DATA-SOURCES.md.

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"brain/internal/obs"
	"brain/internal/voice"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// hostileStrings is REVIEW-BRIEF.md item 3's own fixture shape: script tags, attribute
// breakers, unicode tricks — placed in every network- and model-origin field this test seeds.
var hostileStrings = []string{
	`<script>window.__xss=(window.__xss||0)+1;</script>`,
	`"><img src=x onerror="window.__xss=(window.__xss||0)+1">`,
	`'><svg onload="window.__xss=(window.__xss||0)+1">`,
	"‮<script>window.__xss=1</script>‬", // RTL-override unicode trick
}

// seedHostileStore appends one observation per REVIEW-BRIEF category (a CoT callsign, a Mumble
// username via the roster binding, a transcript, a detection label, a model-attributed insight
// standing in for "a model reply" — VLM keyframe description text is a model's own words,
// rendered through the exact same insights-panel path an Ask/Report line would be) — each
// carrying a DIFFERENT hostile string, so a renderer that escapes three fields and misses a
// fourth still fails this test.
func seedHostileStore(t *testing.T, store *obs.Store) *voice.Roster {
	t.Helper()
	now := time.Now().UTC()

	cotPayload, _ := json.Marshal(obs.CoTPayload{UID: "HOSTILE-1", Type: "a-f-G", How: "m-g", Callsign: hostileStrings[0]})
	mustAppend(t, store, obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK, Source: obs.Source{Kind: "tak-stream"},
		TSource: &now, Position: &obs.Position{Lat: 51.0, Lon: -1.8},
		Producer: obs.Producer{Kind: "wire"}, EvidenceID: "ev:cot:HOSTILE-1@0", Payload: cotPayload,
	})

	voicePayload, _ := json.Marshal(obs.VoicePayload{
		Net: "demo", Start: now, Speaker: obs.VoiceSpeaker{MumbleUser: hostileStrings[1]},
	})
	mustAppend(t, store, obs.Input{
		Lane: obs.LaneVoice, Door: obs.DoorMumble, Source: obs.Source{Kind: "mumble"},
		TSource: &now, Producer: obs.Producer{Kind: "wire"}, EvidenceID: "ev:voice:hostile@0", Payload: voicePayload,
	})
	transcriptPayload, _ := json.Marshal(obs.TranscriptPayload{VoiceObs: "ev:voice:hostile@0", Text: hostileStrings[2]})
	mustAppend(t, store, obs.Input{
		Lane: obs.LaneTranscript, Door: obs.DoorMumble, Source: obs.Source{Kind: "mumble"},
		TSource: &now, Producer: obs.Producer{Kind: "model", ModelName: "whisper"}, EvidenceID: "ev:transcript:hostile@0", Payload: transcriptPayload,
	})

	detPayload, _ := json.Marshal(obs.DetectionPayload{
		StreamID: "s1", TrackID: "t1", TrackEvID: "ev:track:s1/t1#0-0", Label: hostileStrings[3],
		Confidence: 0.9, ModelName: "rfdetr-nano", WeightsDigest: "deadbeef",
	})
	mustAppend(t, store, obs.Input{
		Lane: obs.LaneDetection, Door: obs.DoorVideo, Source: obs.Source{Kind: "video"},
		TSource: &now, Producer: obs.Producer{Kind: "model", ModelName: "rfdetr-nano"}, EvidenceID: "ev:detection:hostile@0", Payload: detPayload,
	})

	insightPayload, _ := json.Marshal(obs.InsightPayload{
		Kind: obs.InsightKeyframeDescription, Class: obs.ClassInferred,
		Text:             hostileStrings[0] + hostileStrings[1], // a "model reply": VLM output, rendered the same path an Ask/Report line is
		CitedEvidenceIDs: []string{"ev:detection:hostile@0"}, TWindowStart: now, TWindowEnd: now,
		ModelName: hostileStrings[2], WeightsDigest: "deadbeef",
	})
	mustAppend(t, store, obs.Input{
		Lane: obs.LaneInsight, Door: obs.DoorFuse, Source: obs.Source{Kind: "fuse"},
		TSource: &now, Producer: obs.Producer{Kind: "model", ModelName: "qwen2.5vl"}, EvidenceID: "ev:insight:hostile@0", Payload: insightPayload,
	})

	return &voice.Roster{Bindings: []voice.Binding{
		{MumbleUser: hostileStrings[1], Callsign: hostileStrings[3], CoTUID: "HOSTILE-1"},
	}}
}

func mustAppend(t *testing.T, store *obs.Store, in obs.Input) {
	t.Helper()
	if _, err := store.Append(context.Background(), in); err != nil {
		t.Fatalf("seeding %s: %v", in.EvidenceID, err)
	}
}

// newGateTestServer builds the real newServer handler (CSP middleware included) over a fresh
// store seeded with hostile strings, and returns it wrapped in an httptest.Server.
func newGateTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store := openTestStore(t)
	roster := seedHostileStore(t, store)
	srv := newServer(store, nil, nil, nil, roster, nil, analystServerConfig{}, systemServerConfig{CustodyMode: "test"})
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts
}

func openTestStore(t *testing.T) *obs.Store {
	t.Helper()
	dir := t.TempDir()
	store, err := obs.Open(dir+"/gate.sealed", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("obs.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// chromeCtx returns a headless chromedp context, skipping the test (not failing it) when no
// Chrome/Chromium binary can be found — this gate runs on a Mac with Google Chrome.app already
// installed (ops/phase-7/BUILD-REPORT.md "Step 7"), but must not break `go test ./...` on a
// machine without one.
func chromeCtx(t *testing.T) context.Context {
	t.Helper()
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.Flag("headless", true))
	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	t.Cleanup(allocCancel)
	ctx, ctxCancel := chromedp.NewContext(allocCtx)
	t.Cleanup(ctxCancel)
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil {
		t.Skipf("no usable headless Chrome on this machine, skipping: %v", err)
	}
	return ctx
}

// surfaces mirrors webmap/index.html's rail data-surface values. "op" is the default and needs
// no click.
var surfaces = []string{"op", "replay", "feeds", "system", "provision"}

func TestGateUI1_HostileStringsRenderInert(t *testing.T) {
	ts := newGateTestServer(t)
	ctx := chromeCtx(t)

	if err := chromedp.Do(ctx, chromedp.Navigate(ts.URL), chromedp.Sleep(2500*time.Millisecond)); err != nil {
		t.Fatalf("navigate: %v", err)
	}

	for _, surface := range surfaces {
		if surface != "op" {
			sel := chromedp.CSS(`#rail .rail-row[data-surface="` + surface + `"]`)
			if err := chromedp.Do(ctx, chromedp.Click(sel), chromedp.Sleep(1500*time.Millisecond)); err != nil {
				t.Fatalf("surface %s: click: %v", surface, err)
			}
		} else {
			// The insights panel's own open/close click (phase-5) is exercised here too: open
			// every insight row so its evidence/keyframe branch (also escaped) renders. Best
			// effort — if nothing has rendered into the panel yet, that is not this test's
			// failure mode.
			_ = chromedp.Do(ctx, chromedp.Click(chromedp.CSS(`.insights-panel .insight`)))
		}

		xss, err := chromedp.Run(ctx, chromedp.Evaluate[string](`String(window.__xss || '')`))
		if err != nil {
			t.Fatalf("surface %s: evaluate window.__xss: %v", surface, err)
		}
		if xss != "" {
			t.Fatalf("surface %s: a hostile string executed (window.__xss=%s) — G-UI-1 FAIL", surface, xss)
		}

		html, err := chromedp.Run(ctx, chromedp.OuterHTML(chromedp.CSS("body")))
		if err != nil {
			t.Fatalf("surface %s: outerHTML: %v", surface, err)
		}
		// The literal, UNescaped markup must never appear verbatim in the live DOM — only its
		// escaped form (&lt;script&gt;...) may. This catches a renderer that escapes well
		// enough to not EXECUTE (e.g. CSP alone blocking a <script> tag) but still injects raw
		// markup an attacker could use for something CSP does not cover (DOM clobbering, a
		// convincing phished-looking element, etc).
		for _, h := range hostileStrings {
			if strings.Contains(html, h) {
				t.Fatalf("surface %s: unescaped hostile string %q present verbatim in the DOM — G-UI-1 FAIL", surface, h)
			}
		}
	}
}

func TestGateUI2_ZeroNonLoopbackRequests(t *testing.T) {
	ts := newGateTestServer(t)
	ctx := chromeCtx(t)

	tsURL, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}

	requests := chromedp.Events(ctx, network.RequestWillBeSent)
	var mu sync.Mutex
	var seen []string
	go func() {
		for ev, err := range requests {
			if err != nil {
				return
			}
			mu.Lock()
			seen = append(seen, ev.Request.URL)
			mu.Unlock()
		}
	}()

	if err := chromedp.Do(ctx,
		chromedp.Navigate(ts.URL),
		chromedp.Sleep(2500*time.Millisecond),
		chromedp.Click(chromedp.CSS(`#rail .rail-row[data-surface="system"]`)),
		chromedp.Sleep(1000*time.Millisecond),
	); err != nil {
		t.Fatalf("run: %v", err)
	}
	time.Sleep(200 * time.Millisecond) // drain any in-flight event delivery before reading seen

	mu.Lock()
	seenCopy := append([]string(nil), seen...)
	mu.Unlock()

	if len(seenCopy) == 0 {
		t.Fatal("no requests observed at all — the network listener did not attach (test bug, not a pass)")
	}
	for _, raw := range seenCopy {
		if strings.HasPrefix(raw, "data:") || strings.HasPrefix(raw, "about:") {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			t.Errorf("request %q: unparseable URL: %v", raw, err)
			continue
		}
		if u.Host != tsURL.Host {
			t.Errorf("non-loopback request: %q (test server is %q) — G-UI-2 FAIL", raw, tsURL.Host)
		}
	}
}
