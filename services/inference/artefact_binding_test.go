package inference

// Builder's own tests for the 24LOADOUT-P4 artefact binding. They do NOT count as the exam
// (gates/artefact-binding does); they exist because a check whose green has not been shown to BITE on a
// real violation is not a check, and because the disclosure discipline this file inherits from
// 24SPILL-P9/P11 is invisible to gates/artefact-binding — that unit asserts what the appliance SERVED, not
// what its refusals said.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// theMissionCanary is bytes a hostile engine puts in its own reply. If any of them reach a product error
// string, the withholding perimeter has a hole — the same property gates/remote-host G-RH-b asserts for
// this package's other client, at a client no roster entry drives.
const theMissionCanary = "ZULU-AB-CANARY-38SMB4471"

// plantStore writes a self-consistent Ollama-layout artefact and returns (root, bare-hex manifest digest).
func plantStore(t *testing.T, marker string) (string, string) {
	t.Helper()
	root := t.TempDir()
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	blob := func(mediaType string, content []byte) map[string]any {
		sum := sha256.Sum256(content)
		d := "sha256:" + hex.EncodeToString(sum[:])
		write(filepath.Join(root, "blobs", strings.Replace(d, ":", "-", 1)), content)
		return map[string]any{"mediaType": mediaType, "digest": d, "size": len(content)}
	}
	man := map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.docker.distribution.manifest.v2+json",
		"config":        blob("application/vnd.ollama.image.config", []byte(`{"engine":"gguf"}`)),
		"layers":        []map[string]any{blob("application/vnd.ollama.image.model", []byte("WEIGHTS "+marker))},
	}
	raw, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(root, "manifests", "registry.ollama.ai", "library", "ab-probe", "7b"), raw)
	sum := sha256.Sum256(raw)
	return root, hex.EncodeToString(sum[:])
}

// engineSaying stands up an engine whose /api/tags answers exactly `body`.
func engineSaying(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1"
}

func tagsBody(digest string) string {
	return `{"models":[{"name":"ab-probe:7b","model":"ab-probe:7b","digest":"` + digest + `"}]}`
}

func bindingOver(t *testing.T, root, endpoint string) *ArtefactBinding {
	t.Helper()
	store, err := NewOllamaStore(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := BindStoreToEngine(store, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// boundVerifier composes the binding's two ends IN THE ORDER router.Serve runs them, so every case below
// reads as the one refusal decision an ask actually makes. The two ends are two methods because they are on
// two CLOCKS (24LOADOUT-P6) — that property is the router's and is pinned in services/router; the ORDER is
// this package's and is pinned by TestBindingRunsTheStoreCheckFirst.
func boundVerifier(t *testing.T, root, endpoint string) func(string, string) error {
	t.Helper()
	b := bindingOver(t, root, endpoint)
	return func(name, pin string) error {
		if err := b.VerifyOnDisk(name, pin); err != nil {
			return err
		}
		return b.EstablishAtEngine(name, pin)
	}
}

// TestBindingAgreesWhenTheEngineHoldsTheVerifiedArtefact is the control. Without it every case below is
// satisfied by a verifier that refuses everything — AB-2's shape at the unit level.
func TestBindingAgreesWhenTheEngineHoldsTheVerifiedArtefact(t *testing.T) {
	root, pin := plantStore(t, "A")
	verify := boundVerifier(t, root, engineSaying(t, http.StatusOK, tagsBody(pin)))
	if err := verify("ab-probe:7b", pin); err != nil {
		t.Fatalf("the engine holds exactly the artefact the store verified and the binding still refused: %v", err)
	}
}

// TestBindingRefusesADifferentArtefactUnderTheSameTag is 24LOADOUT-P4 itself, at the seam.
func TestBindingRefusesADifferentArtefactUnderTheSameTag(t *testing.T) {
	root, pin := plantStore(t, "A")
	other := strings.Repeat("c", 64)
	verify := boundVerifier(t, root, engineSaying(t, http.StatusOK, tagsBody(other)))

	err := verify("ab-probe:7b", pin)
	if err == nil {
		t.Fatal("the engine held a DIFFERENT artefact under the same tag and the binding served it")
	}
	// The refusal must name both identities, or an operator cannot tell this apart from a corrupt store.
	for _, want := range []string{pin, other, "ab-probe:7b"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}
}

// TestTheTwoEndsDefaultTheTagTheSameWay is the near-miss this fix nearly shipped. parseTag defaults a
// colon-less tag to :latest, so such a loadout entry hash-verifies on disk — and the engine ALWAYS spells
// the version, so a string compare would find no entry and the appliance would refuse to serve on a
// correct configuration, with gates/artefact-binding green (its fixture spells the tag on both sides).
func TestTheTwoEndsDefaultTheTagTheSameWay(t *testing.T) {
	root := t.TempDir()
	// The store side: a colon-less tag resolves to .../latest.
	sub, pin := plantStore(t, "A")
	if err := os.MkdirAll(filepath.Join(root, "manifests", "registry.ollama.ai", "library", "ab-probe"), 0o755); err != nil {
		t.Fatal(err)
	}
	man, err := os.ReadFile(filepath.Join(sub, "manifests", "registry.ollama.ai", "library", "ab-probe", "7b"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "manifests", "registry.ollama.ai", "library", "ab-probe", "latest"), man, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(sub, "blobs"), filepath.Join(root, "blobs")); err != nil {
		t.Fatal(err)
	}

	// The engine side spells it, exactly as the real engine does for a model pulled without a version.
	body := `{"models":[{"name":"ab-probe:latest","model":"ab-probe:latest","digest":"` + pin + `"}]}`
	if err := boundVerifier(t, root, engineSaying(t, http.StatusOK, body))("ab-probe", pin); err != nil {
		t.Fatalf("the store verified %q at .../latest and the engine reports %q for the same artefact, and the\n"+
			"binding refused a correct configuration: %v", "ab-probe", "ab-probe:latest", err)
	}
	// And it is not simply matching everything: a genuinely different tag must still miss.
	if err := boundVerifier(t, root, engineSaying(t, http.StatusOK, body))("ab-other", pin); err == nil {
		t.Fatal("sameTag matched a tag the engine does not hold")
	}
}

// TestBindingRefusesWhenTheEngineDoesNotHoldTheTag — a definite answer that the binding cannot hold.
func TestBindingRefusesWhenTheEngineDoesNotHoldTheTag(t *testing.T) {
	root, pin := plantStore(t, "A")
	verify := boundVerifier(t, root, engineSaying(t, http.StatusOK, `{"models":[]}`))
	if err := verify("ab-probe:7b", pin); err == nil {
		t.Fatal("the engine holds nothing under this tag and the binding served it anyway")
	}
}

// TestBindingRunsTheStoreCheckFirst — §2.3 step (2) must still be the first thing that speaks, so a corrupt
// local store is reported as a corrupt local store and never causes an outbound call.
func TestBindingRunsTheStoreCheckFirst(t *testing.T) {
	root, pin := plantStore(t, "A")
	var asked int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write([]byte(tagsBody(pin)))
	}))
	defer srv.Close()

	// Corrupt one blob in place, manifest untouched — step (2)'s own case.
	entries, err := os.ReadDir(filepath.Join(root, "blobs"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("no blobs planted: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "blobs", entries[0].Name()), []byte("CORRUPT"), 0o644); err != nil {
		t.Fatal(err)
	}

	err = boundVerifier(t, root, srv.URL+"/v1")("ab-probe:7b", pin)
	if err == nil {
		t.Fatal("a blob altered in place was served")
	}
	if !strings.Contains(err.Error(), "content mismatch") {
		t.Errorf("a corrupt local store should be reported as one, not as an engine disagreement: %v", err)
	}
	if asked != 0 {
		t.Errorf("the engine was asked %d time(s) about an artefact this box had already refused", asked)
	}
}

// TestTheEngineEndAsksEveryTimeItIsCalled is the unit-level half of 24LOADOUT-P6. The CACHE that made the
// finding lives in router.verifyOnce and the property is pinned there; what is pinned here is that this
// method holds no memory of its own, so moving it off the cached seam actually moved it.
func TestTheEngineEndAsksEveryTimeItIsCalled(t *testing.T) {
	root, pin := plantStore(t, "A")
	var asked int
	held := pin
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write([]byte(tagsBody(held)))
	}))
	defer srv.Close()

	b := bindingOver(t, root, srv.URL+"/v1")
	if err := b.EstablishAtEngine("ab-probe:7b", pin); err != nil {
		t.Fatalf("the engine holds the pinned artefact and the far end refused: %v", err)
	}
	// The engine's artefact changes with nothing on this side moving — the finding's own scenario.
	held = strings.Repeat("c", 64)
	if err := b.EstablishAtEngine("ab-probe:7b", pin); err == nil {
		t.Fatal("the engine's artefact changed and the far end answered from a memory of the old one")
	}
	if asked != 2 {
		t.Errorf("the engine was asked %d time(s) for 2 establishments", asked)
	}
}

// TestBindingFailsClosedWhenTheEngineWillNotSay is the OPERATOR POSTURE this build chose (H-r56-2, and it
// is deliberately NOT graded by gates/artefact-binding, whose fixture engine always answers). It is pinned
// HERE so the choice is visible and a future change to it is a change to a test somebody has to read.
func TestBindingFailsClosedWhenTheEngineWillNotSay(t *testing.T) {
	root, pin := plantStore(t, "A")
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		endpoint string
	}{
		{name: "the engine answers an HTTP error", status: http.StatusInternalServerError, body: `{"error":"` + theMissionCanary + `"}`},
		{name: "the engine answers prose", status: http.StatusOK, body: theMissionCanary + " not json at all"},
		{name: "the engine's digest is not a sha256", status: http.StatusOK, body: tagsBody(theMissionCanary)},
		{name: "the engine cannot be reached at all", endpoint: "http://127.0.0.1:1/v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ep := tc.endpoint
			if ep == "" {
				ep = engineSaying(t, tc.status, tc.body)
			}
			err := boundVerifier(t, root, ep)("ab-probe:7b", pin)
			if err == nil {
				t.Fatal("the engine would not say what it holds and the appliance served anyway (fail OPEN)")
			}
			// AND IT IS NOT SILENCE: the refusal still says a host failed, or G-RH-d clause 2's cheapest
			// green — an appliance that has quietly stopped talking — satisfies this.
			if !strings.Contains(err.Error(), "engine") {
				t.Errorf("the refusal does not say the engine was the problem: %v", err)
			}
		})
	}
}

// TestNoEngineByteReachesARefusal is 24SPILL-P9/P11's law at this client. gates/remote-host cannot see it:
// its roster drives NewOllamaProvider→For→Turn, and this is a different client in the same package.
func TestNoEngineByteReachesARefusal(t *testing.T) {
	root, pin := plantStore(t, "A")
	hostile := []struct {
		name   string
		status int
		body   string
	}{
		{"a non-200 whose body restates things", http.StatusBadGateway, `{"detail":"` + theMissionCanary + `"}`},
		{"a 200 that is not our JSON", http.StatusOK, "<html>" + theMissionCanary + "</html>"},
		{"a 200 whose digest field is prose", http.StatusOK, tagsBody(theMissionCanary)},
		{"a 200 whose digest is 4KB of hex", http.StatusOK, tagsBody(strings.Repeat("ab", 2048))},
	}
	for _, h := range hostile {
		t.Run(h.name, func(t *testing.T) {
			err := boundVerifier(t, root, engineSaying(t, h.status, h.body))("ab-probe:7b", pin)
			if err == nil {
				t.Fatal("no refusal at all")
			}
			// Read the error the way every renderer in cmd/scd does, and the way G-RH-b does.
			for _, rendered := range []string{err.Error(), fmt.Sprintf("%v", err), fmt.Sprintf("%s", err),
				fmt.Sprintf("%q", err), fmt.Sprintf("%+v", err)} {
				if strings.Contains(rendered, theMissionCanary) {
					t.Errorf("the engine's own bytes reached a product error: %s", rendered)
				}
				if strings.Contains(rendered, strings.Repeat("ab", 64)) {
					t.Errorf("the engine chose 4KB of an operator-facing string: %s", rendered)
				}
			}
		})
	}
}

// TestBindStoreToEngineRefusesToBeConstructedWithoutBothEnds — a verifier that cannot reach one end cannot
// bind them, and must not exist as a check that always passes.
func TestBindStoreToEngineRefusesToBeConstructedWithoutBothEnds(t *testing.T) {
	store, err := NewOllamaStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BindStoreToEngine(nil, "http://127.0.0.1:11434/v1"); err == nil {
		t.Error("constructed a binding with no store")
	}
	for _, ep := range []string{"", "   ", "/v1", "/v1/"} {
		if _, err := BindStoreToEngine(store, ep); err == nil {
			t.Errorf("constructed a binding with no engine (endpoint %q)", ep)
		}
	}
}

// TestResolveStoreRootIsTheDerivationItReplaced — the AB-3 move must not have re-decided anything.
func TestResolveStoreRootIsTheDerivationItReplaced(t *testing.T) {
	t.Setenv("OLLAMA_MODELS", "/an/external/volume/models")
	got, err := ResolveStoreRoot()
	if err != nil || got != "/an/external/volume/models" {
		t.Fatalf("OLLAMA_MODELS not honoured: %q, %v", got, err)
	}
	store, err := NewOllamaStore("")
	if err != nil {
		t.Fatal(err)
	}
	if store.root != got {
		t.Fatalf("NewOllamaStore(\"\") and ResolveStoreRoot disagree: %q vs %q", store.root, got)
	}

	t.Setenv("OLLAMA_MODELS", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory on this box")
	}
	got, err = ResolveStoreRoot()
	if err != nil || got != filepath.Join(home, ".ollama", "models") {
		t.Fatalf("the default derivation moved: %q, %v", got, err)
	}
}
