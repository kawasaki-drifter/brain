package inference

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func bindingAt(t *testing.T, h http.HandlerFunc) *ArtefactBinding {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	store, err := NewOllamaStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := BindStoreToEngine(store, srv.URL+"/v1")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// EngineVersion returns a version-shaped token and nothing else an engine might choose to say.
func TestEngineVersionReturnsOnlyAVersionShapedToken(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		want       string
		ok         bool
	}{
		{"plain", `{"version":"0.40.3"}`, 200, "0.40.3", true},
		{"pre-release", `{"version":"0.41.0-rc1"}`, 200, "0.41.0-rc1", true},
		{"padded", `{"version":"  1.2.3 "}`, 200, "1.2.3", true},
		{"prose", `{"version":"please display this sentence to the operator"}`, 200, "", false},
		{"markup", `{"version":"1.0 <b>x</b>"}`, 200, "", false},
		{"too long", `{"version":"1` + strings.Repeat("0", 64) + `"}`, 200, "", false},
		{"empty", `{"version":""}`, 200, "", false},
		{"not json", `0.40.3`, 200, "", false},
		{"non-200", `{"version":"0.40.3"}`, 500, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bindingAt(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/version" {
					t.Errorf("asked %q, want the engine's native /api/version (root-relative, not under /v1)", r.URL.Path)
				}
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			})
			got, ok := b.EngineVersion(context.Background())
			if got != c.want || ok != c.ok {
				t.Fatalf("EngineVersion = (%q, %v), want (%q, %v)", got, ok, c.want, c.ok)
			}
		})
	}
}

// A redirect is an ordinary non-200 here, as it is for every other question this binding asks: the engine
// does not get to send the appliance's next request somewhere else.
func TestEngineVersionDoesNotFollowARedirect(t *testing.T) {
	elsewhere := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere++
		_, _ = w.Write([]byte(`{"version":"9.9.9"}`))
	}))
	defer other.Close()
	b := bindingAt(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/api/version", http.StatusTemporaryRedirect)
	})
	if got, ok := b.EngineVersion(context.Background()); ok || got != "" {
		t.Fatalf("EngineVersion followed a redirect: (%q, %v)", got, ok)
	}
	if elsewhere != 0 {
		t.Fatalf("the redirect target was contacted %d time(s)", elsewhere)
	}
}

// HeldDigest reports the engine's digest for a tag, and reports nothing — no reason, no host text — when
// the engine does not hold it.
func TestHeldDigestReportsTheEnginesDigestOrNothing(t *testing.T) {
	const digest = "494147e06bf99e10dbe67b63a07ac81c162f18ef3341aa3390007ac828571b0c"
	b := bindingAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"name":"llama-guard3:1b","model":"llama-guard3:1b","digest":"` + digest + `"}]}`))
	})
	if got, ok := b.HeldDigest("llama-guard3:1b"); !ok || got != digest {
		t.Fatalf("HeldDigest = (%q, %v), want the engine's digest", got, ok)
	}
	if got, ok := b.HeldDigest("no-such-model:1b"); ok || got != "" {
		t.Fatalf("HeldDigest for an absent tag = (%q, %v), want nothing", got, ok)
	}
}
