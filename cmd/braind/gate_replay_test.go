package main

// Phase 7 gate G-REP-1: "Replay of the demo scenario shows the same insights at the same times
// as the live run." Replay never re-runs any model (replay.go's own doc comment): this test
// proves it empirically, not just by reading the source — it builds a store, asks the LIVE
// /v1/insights endpoint for everything, then asks /v1/replay/snapshot for the state AS OF the
// last observation's own time, and requires the two to be identical. Since no analyst client or
// fuse engine is wired into the test server at all (systemServerConfig{} / analystServerConfig{}
// are both zero-valued), any code path that tried to "re-run a model" would have nothing to run
// against and would surface as a difference or an error here, not silently pass.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"brain/internal/obs"
)

func TestGateREP1_ReplayMatchesLiveInsights(t *testing.T) {
	store := openTestStore(t)
	base := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)

	var lastT time.Time
	for i := 0; i < 5; i++ {
		ts := base.Add(time.Duration(i) * 5 * time.Minute)
		lastT = ts
		cotPayload, _ := json.Marshal(obs.CoTPayload{UID: "ALPHA-1", Type: "a-f-G", How: "m-g", Callsign: "ALPHA 1"})
		mustAppend(t, store, obs.Input{
			Lane: obs.LaneCoT, Door: obs.DoorTAK, Source: obs.Source{Kind: "tak-stream"},
			TSource: &ts, Position: &obs.Position{Lat: 51.0 + float64(i)*0.001, Lon: -1.8},
			Producer: obs.Producer{Kind: "wire"}, EvidenceID: "ev:cot:ALPHA-1@" + ts.Format(time.RFC3339), Payload: cotPayload,
		})
		insightPayload, _ := json.Marshal(obs.InsightPayload{
			Kind: obs.InsightNewContact, Class: obs.ClassMeasured, Text: "ALPHA 1 new position",
			CitedEvidenceIDs: []string{"ev:cot:ALPHA-1@" + ts.Format(time.RFC3339)}, TWindowStart: ts, TWindowEnd: ts,
		})
		mustAppend(t, store, obs.Input{
			Lane: obs.LaneInsight, Door: obs.DoorFuse, Source: obs.Source{Kind: "fuse"},
			TSource: &ts, Producer: obs.Producer{Kind: "rule", RuleID: "new_contact"}, EvidenceID: "ev:insight:" + ts.Format(time.RFC3339), Payload: insightPayload,
		})
	}

	srv := newServer(store, nil, nil, nil, nil, nil, analystServerConfig{}, systemServerConfig{})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	liveInsights := getJSON[[]insightEntry](t, ts.URL+"/v1/insights")
	liveTracks := getJSON[[]*track](t, ts.URL+"/v1/tracks")
	if len(liveInsights) != 5 {
		t.Fatalf("expected 5 live insights, got %d", len(liveInsights))
	}

	snap := getJSON[replaySnapshotResponse](t, ts.URL+"/v1/replay/snapshot?t="+lastT.Format(time.RFC3339))

	if !reflect.DeepEqual(liveInsights, snap.Insights) {
		t.Fatalf("G-REP-1 FAIL: replay snapshot at the last observation's own time does not match the live insights feed\nlive:   %+v\nreplay: %+v", liveInsights, snap.Insights)
	}
	if !reflect.DeepEqual(liveTracks, snap.Tracks) {
		t.Fatalf("G-REP-1 FAIL: replay snapshot tracks do not match the live tracks feed\nlive:   %+v\nreplay: %+v", liveTracks, snap.Tracks)
	}

	// An EARLIER cutoff must show strictly fewer insights, at the SAME times those insights
	// carry live — proving replay is a real time-bounded view, not just "always show everything".
	midT := base.Add(2*5*time.Minute + 1*time.Second)
	midSnap := getJSON[replaySnapshotResponse](t, ts.URL+"/v1/replay/snapshot?t="+midT.Format(time.RFC3339))
	if len(midSnap.Insights) != 3 {
		t.Fatalf("expected 3 insights at the midpoint cutoff, got %d", len(midSnap.Insights))
	}
	for _, ins := range midSnap.Insights {
		var found bool
		for _, live := range liveInsights {
			if live.EvidenceID == ins.EvidenceID {
				found = true
				if live.TSource != ins.TSource {
					t.Errorf("insight %s: replay t_source %q != live t_source %q", ins.EvidenceID, ins.TSource, live.TSource)
				}
			}
		}
		if !found {
			t.Errorf("replay insight %s has no live counterpart at all", ins.EvidenceID)
		}
	}
}

func getJSON[T any](t *testing.T, url string) T {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("GET %s: decode: %v", url, err)
	}
	return v
}
