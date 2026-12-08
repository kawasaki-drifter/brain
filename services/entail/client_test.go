package entail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"brain/api/grounding"
)

// pinFile hashes path's current content and returns a Pinned that matches it — self-consistent, since these
// on-box tests exercise the RPC over a real provisioned artifact and have no independent digest to pin
// against (unlike G-ERR's gate, which pins deliberately against tampered content).
func pinFile(t *testing.T, path string) Pinned {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return Pinned{Path: path, SHA256: hex.EncodeToString(sum[:])}
}

// TestClient_Entails is an on-box integration test: it spawns the real scd-entail helper (native
// onnxruntime) and drives it through the client. Skipped unless the provisioned artifact paths are set.
func TestClient_Entails(t *testing.T) {
	bin, lib := os.Getenv("SCD_ENTAIL_BIN"), os.Getenv("SCD_ORT_LIB")
	model, tok := os.Getenv("SCD_NLI_MODEL"), os.Getenv("SCD_NLI_TOKENIZER")
	if bin == "" || lib == "" || model == "" || tok == "" {
		t.Skip("set SCD_ENTAIL_BIN/SCD_ORT_LIB/SCD_NLI_MODEL/SCD_NLI_TOKENIZER for the on-box integration test")
	}
	c, err := NewClient(pinFile(t, bin), pinFile(t, lib), pinFile(t, model), pinFile(t, tok))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx := context.Background()

	lab, prob, err := c.Entails(ctx, "Relief valve A opens at 300 psi under load.", "Under load, relief valve A opens at 300 psi.")
	if err != nil {
		t.Fatal(err)
	}
	if lab != grounding.LabelEntailment || prob < 0.9 {
		t.Fatalf("paraphrase: want entailment>=0.9, got %v %.3f", lab, prob)
	}
	lab2, _, err := c.Entails(ctx, "Relief valve A opens at 300 psi under load.", "Relief valve A does not open at 300 psi under load.")
	if err != nil {
		t.Fatal(err)
	}
	if lab2 == grounding.LabelEntailment {
		t.Fatalf("negation: must not be entailment, got %v", lab2)
	}
	t.Logf("client OK: paraphrase=%v(%.3f) negation=%v", lab, prob, lab2)
}

// TestClient_SelfHeal verifies the client respawns a dead helper on the next call and stays fail-closed
// through the gap. On-box only (same artifact gate as the integration test).
func TestClient_SelfHeal(t *testing.T) {
	bin, lib := os.Getenv("SCD_ENTAIL_BIN"), os.Getenv("SCD_ORT_LIB")
	model, tok := os.Getenv("SCD_NLI_MODEL"), os.Getenv("SCD_NLI_TOKENIZER")
	if bin == "" || lib == "" || model == "" || tok == "" {
		t.Skip("set the SCD_* artifact vars for the on-box self-heal test")
	}
	c, err := NewClient(pinFile(t, bin), pinFile(t, lib), pinFile(t, model), pinFile(t, tok))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx := context.Background()
	prem, hyp := "Relief valve A opens at 300 psi under load.", "Under load, relief valve A opens at 300 psi."

	if lab, _, err := c.Entails(ctx, prem, hyp); err != nil || lab != grounding.LabelEntailment {
		t.Fatalf("pre-crash: want entailment, got %v %v", lab, err)
	}
	// Simulate a crash: kill the helper and flag it dead.
	c.mu.Lock()
	c.markDeadLocked()
	c.mu.Unlock()
	// The next call must respawn and succeed.
	lab, prob, err := c.Entails(ctx, prem, hyp)
	if err != nil {
		t.Fatalf("self-heal: respawn failed: %v", err)
	}
	if lab != grounding.LabelEntailment || prob < 0.9 {
		t.Fatalf("self-heal: want entailment>=0.9 after respawn, got %v %.3f", lab, prob)
	}
	t.Logf("self-heal OK: recovered to entailment(%.3f) after a simulated crash", prob)
}

// writeFile writes body to a fresh file under t.TempDir() with the given permissions and returns a Pinned
// matching its true digest — used to stand in for the ortLib/model/tokenizer artifacts, whose CONTENT is
// irrelevant to the tests below (spawnLocked only ever checks their digests, never opens them).
func writeFile(t *testing.T, name, body string, perm os.FileMode) Pinned {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		t.Fatal(err)
	}
	return pinFile(t, path)
}

// fakeHelper spawns a fake scd-entail in place of the real (native-onnxruntime) one, so the timeout tests
// below need no provisioned artifacts: spawnLocked execs c.bin.Path directly and only ever inspects
// ortLib/model/tokenizer by digest, never by content, so a shell script stands in for the real binary.
func fakeHelper(t *testing.T, script string) *Client {
	t.Helper()
	bin := writeFile(t, "fake-scd-entail", script, 0o755)
	lib := writeFile(t, "ortlib", "x", 0o644)
	model := writeFile(t, "model", "x", 0o644)
	tok := writeFile(t, "tok", "x", 0o644)
	c, err := NewClient(bin, lib, model, tok)
	if err != nil {
		t.Fatalf("spawning fake helper: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// TestClient_SpecialistTimeout is 24GATE-P7's own gate for the bounded per-call timeout: a helper that
// never replies (but never exits either, so ctx itself stays live) must fail with ErrSpecialistTimeout —
// named and distinct from both a semantic verdict and the caller's own ctx being done — within
// entailCallTimeout, not hang for however long the caller's ctx happens to allow.
func TestClient_SpecialistTimeout(t *testing.T) {
	// Reads and discards its stdin forever, writes nothing: looks exactly like a helper wedged under load
	// (process alive, connection open, no reply) rather than a crashed one.
	c := fakeHelper(t, "#!/bin/sh\ncat >/dev/null\n")

	ctx := context.Background() // deliberately no deadline of its own — only our internal bound applies
	start := time.Now()
	_, _, err := c.Entails(ctx, "premise", "hypothesis")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("want an error from a helper that never replies, got nil")
	}
	if !errors.Is(err, ErrSpecialistTimeout) {
		t.Fatalf("want errors.Is(err, ErrSpecialistTimeout), got %v", err)
	}
	if elapsed < entailCallTimeout {
		t.Fatalf("returned before the bound elapsed: %s < %s", elapsed, entailCallTimeout)
	}
	if elapsed > entailCallTimeout+2*time.Second {
		t.Fatalf("returned well past the bound: %s (want ~%s)", elapsed, entailCallTimeout)
	}
}

// TestClient_SpecialistTimeout_CallerCtxWins verifies the caller's own, SHORTER ctx is what surfaces
// (unchanged, as ctx.Err()) when it ends before our internal bound would have — the bound is a backstop
// under a loose/absent caller deadline, not a replacement for a tighter one the caller already set.
func TestClient_SpecialistTimeout_CallerCtxWins(t *testing.T) {
	c := fakeHelper(t, "#!/bin/sh\ncat >/dev/null\n")

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, _, err := c.Entails(ctx, "premise", "hypothesis")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want the caller's own context.DeadlineExceeded, got %v", err)
	}
	if errors.Is(err, ErrSpecialistTimeout) {
		t.Fatal("must not report the internal bound when the caller's own ctx is what actually ended it")
	}
}

// TestClient_FastReply is the control: a helper that replies promptly must not be slowed or affected by
// the new bound at all.
func TestClient_FastReply(t *testing.T) {
	c := fakeHelper(t, `#!/bin/sh
read -r line
echo '{"label":"entailment","prob":0.99}'
`)
	start := time.Now()
	lab, prob, err := c.Entails(context.Background(), "premise", "hypothesis")
	if err != nil {
		t.Fatalf("fast reply: want no error, got %v", err)
	}
	if lab != grounding.LabelEntailment || prob != 0.99 {
		t.Fatalf("fast reply: want entailment/0.99, got %v/%.2f", lab, prob)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("fast reply took %s — the bound must not add latency on the happy path", elapsed)
	}
}
