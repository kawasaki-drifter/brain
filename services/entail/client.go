// Package entail is the product-side client for the meaning-aware veto's entailment specialist. It manages
// the out-of-process scd-entail helper (the only binary that links the native onnxruntime library) and
// speaks newline-JSON to it over stdin/stdout, implementing grounding.Entailer. The product owns the veto
// decision; this client only relays the model's deterministic score (docs/design/meaning-aware-veto.md).
package entail

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"sync"
	"time"

	"brain/api/grounding"
	"brain/core/opaque"
)

// Client is a grounding.Entailer backed by the out-of-process scd-entail helper. It is self-healing: a
// helper that crashes or is killed for being unresponsive is respawned on the next call. Every failure
// path fails CLOSED — Entails returns an error, and the veto refuses — so self-healing never trades safety
// for availability. Every (re)spawn, not only the first, re-verifies each artifact's content against the
// digest ORIGINALLY PINNED at construction — a respawn that would re-exec a substituted file at the same
// path refuses instead of silently serving it (docs/00-PRODUCT.md:41).
type Client struct {
	mu sync.Mutex
	// spawn parameters, kept so a dead helper can be respawned. Pinned, not bare paths: spawnLocked
	// re-verifies each one's content on every (re)spawn against the digest recorded here at construction.
	bin, ortLib, model, tokenizer Pinned

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	enc    *json.Encoder
	dec    *json.Decoder
	dead   bool          // the helper is known-dead; the next Entails respawns before sending
	stderr *cappedBuffer // this spawn's captured stderr; never wired to the parent's own fd 2 (see below)
}

var _ grounding.Entailer = (*Client)(nil)

// entailCallTimeout bounds how long one Entails call waits for the specialist's reply, independent of
// whatever deadline (if any) the caller's own ctx carries. 24GATE-P7: a slow-but-not-dead helper under
// host load previously had no bound of its own — it rode whatever the caller's ctx happened to allow,
// so a stall here was indistinguishable from the caller's context simply running out. Named and fixed so
// a timeout attributable specifically to THIS call is identifiable (ErrSpecialistTimeout, errors.Is-
// checkable) rather than folded into the same generic transport-failure bucket as every other cause.
//
// 24SUMM-P61: this is the DEFAULT bound, sized for an ordinary per-sentence/per-claim premise. A caller
// with a legitimately larger premise (a whole-window dispatch, grounding.WindowBacksParagraphWithReason)
// may attach a different, still-named, still-bounded fuse via grounding.WithEntailCallBudget — read back
// below — rather than riding this one, which 5s MEASURED is not reliably enough for a window-sized
// premise: the specialist's own EncodePair tokenizes the full pair BEFORE it can even report
// Overflowing/Truncated (cmd/scd-entail/main.go), and tokenizing a ~35KB section measured ~5.8s on this
// box — past this bound, so the old behaviour killed the helper mid-tokenization and reported a generic
// infra error indistinguishable from a genuinely hung one. This does not reopen 24GATE-P7: a ctx with no
// override still gets exactly this bound, never an unbounded ride on whatever its own deadline happens
// to be.
const entailCallTimeout = 5 * time.Second

// ErrSpecialistTimeout is the sentinel Entails returns when entailCallTimeout elapses before the helper
// replies. It is a bounded, named INFRASTRUCTURE failure — the specialist never answered — never a
// semantic verdict: a real label (even Neutral/Contradiction) only ever comes back via res.r.Label, and
// this sentinel is returned instead of one, not alongside one. Distinct from the caller's own ctx being
// done, which still surfaces as ctx.Err() unchanged.
var ErrSpecialistTimeout = errors.New("entail: specialist did not reply within the bounded per-call timeout")

type request struct {
	Premise    string `json:"premise"`
	Hypothesis string `json:"hypothesis"`
}

type reply struct {
	Label string  `json:"label"`
	Prob  float64 `json:"prob"`
	// Truncated is 24ENTAIL-P3's distinct status: the tokenizer would have had to discard part of the
	// pair to fit its configured window, so scd-entail refused to classify rather than reason over a
	// partial read — see cmd/scd-entail/main.go's own doc comment. Label/Prob are the zero value here.
	Truncated bool   `json:"truncated,omitempty"`
	Err       string `json:"err,omitempty"`
}

// NewClient spawns scd-entail with the provisioned, pinned artifacts and connects over stdin/stdout. Each
// artifact's digest is verified against its Pinned.SHA256 on this spawn AND on every later respawn
// (spawnLocked) — the attestation Activate performs is not a one-time gate, it is re-checked every time the
// helper process is (re)started.
func NewClient(bin, ortLib, model, tokenizer Pinned) (*Client, error) {
	c := &Client{bin: bin, ortLib: ortLib, model: model, tokenizer: tokenizer}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.spawnLocked(); err != nil {
		return nil, err
	}
	return c, nil
}

// spawnLocked (re)starts the helper and rebuilds the codecs. The caller holds c.mu. Re-verifies every
// artifact's content against the digest pinned at construction BEFORE exec'ing anything — a respawn that
// would re-exec a path whose content no longer matches what was pinned refuses, exactly as Activate refuses
// a mismatch at t=0, and the tampered content is never run.
func (c *Client) spawnLocked() error {
	for _, a := range []Pinned{c.bin, c.ortLib, c.model, c.tokenizer} {
		got, err := sha256NoFollow(a.Path)
		if err != nil {
			return fmt.Errorf("entail artifact %q: %w", a.Path, err)
		}
		if got != a.SHA256 {
			return fmt.Errorf("entail artifact %q: digest mismatch on (re)spawn (have %s, want %s)", a.Path, got, a.SHA256)
		}
	}
	cmd := exec.Command(c.bin.Path, "--ort-lib", c.ortLib.Path, "--model", c.model.Path, "--tokenizer", c.tokenizer.Path) // netaudit-allow: the one entail-specialist spawn, local ONNX NLI helper, digests verified just above
	// NOT os.Stderr (24SPILL-P6 residual): that would inherit straight into scd's own fd 2, which
	// cmd/superd points at runDir/target.log — plaintext, mode 0644, outside the seal. scd-entail is
	// handed premise/hypothesis text derived from the corpus, so anything it writes on a tokenizer or
	// runtime error is mission-derived by core/opaque's own definition. Captured to a bounded buffer
	// instead; a failing or hostile child cannot grow it without limit, and its content only ever leaves
	// through hostFailure below, withheld the way services/guard's guardHostError withholds the guard
	// host's bytes.
	stderr := &cappedBuffer{max: stderrCap}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.cmd = cmd
	c.stdin = stdin
	c.enc = json.NewEncoder(stdin)
	c.dec = json.NewDecoder(bufio.NewReader(stdout))
	c.dead = false
	c.stderr = stderr
	return nil
}

// markDeadLocked kills the current helper and flags it for respawn. The caller holds c.mu.
func (c *Client) markDeadLocked() {
	c.killLocked()
	c.dead = true
}

// killLocked terminates the helper process. The caller holds c.mu.
func (c *Client) killLocked() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

// Entails relays one (premise, hypothesis) to the helper and returns its label + that label's own softmax
// probability (24GROUND-P44: NOT always the entailment-class probability — the winning label's).
// It respawns a dead helper first (self-healing), enforces ctx as a deadline (an unresponsive helper is
// killed), and fails CLOSED on every transport error so the veto refuses. Requests are serialised — the
// classifier is millisecond-fast, so a single helper suffices.
func (c *Client) Entails(ctx context.Context, premise, hypothesis string) (grounding.Label, float64, error) {
	if err := ctx.Err(); err != nil {
		return grounding.LabelNeutral, 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dead {
		// 24SUMM-P61 Ask (3): a respawn pays a cold sha256-verify + ORT init + model load (spawnLocked's
		// own doc comment) — named here so a drill counts them instead of only inferring one happened
		// from the surrounding entailer-error trace lines.
		log.Printf("entail: respawn-trace")
		if err := c.spawnLocked(); err != nil {
			return grounding.LabelNeutral, 0, fmt.Errorf("scd-entail respawn: %w", err)
		}
	}

	if err := c.enc.Encode(request{Premise: premise, Hypothesis: hypothesis}); err != nil {
		c.markDeadLocked()
		return grounding.LabelNeutral, 0, err
	}

	// callCtx bounds the wait below to timeout even when ctx carries no deadline of its own, or one
	// looser than this call should ever need (24GATE-P7). It is cancelled alongside ctx (WithTimeout is
	// derived from it), so the caller's own cancellation still takes effect exactly as before. timeout is
	// entailCallTimeout unless the caller attached a different, still-named bound via
	// grounding.WithEntailCallBudget (24SUMM-P61) — a window-sized premise's own legitimately larger
	// fuse, never an unbounded ride on ctx's own deadline.
	timeout := entailCallTimeout
	if override, ok := grounding.EntailCallBudgetFromContext(ctx); ok && override > 0 {
		timeout = override
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type result struct {
		r   reply
		err error
	}
	dec := c.dec                 // capture THIS helper's decoder; a later respawn must not be read here
	done := make(chan result, 1) // buffered so the reader goroutine never leaks if we return first
	go func() {
		var r reply
		err := dec.Decode(&r)
		done <- result{r, err}
	}()
	select {
	case <-callCtx.Done():
		// The helper is unresponsive. Kill it (closing its stdout unblocks the reader with an error) and
		// flag for respawn so an orphaned reply cannot desync the next read. Fail closed.
		c.markDeadLocked()
		if ctx.Err() != nil {
			// The CALLER's own ctx is what ended this, not our bound — surface it unchanged, as before.
			return grounding.LabelNeutral, 0, ctx.Err()
		}
		// Our own bound fired while the caller's ctx was still live: name it distinctly rather than
		// folding it into whatever ctx.Err() would otherwise have said (it would say nothing, since ctx
		// itself is not done) or into a generic transport error.
		return grounding.LabelNeutral, 0, fmt.Errorf("scd-entail: no reply within %s: %w", timeout, ErrSpecialistTimeout)
	case res := <-done:
		if res.err != nil {
			// The reply channel failed — most often because the child died mid-request. Whatever it wrote to
			// stderr on the way down is diagnostic, but it is ALSO the child's own bytes, born from
			// premise/hypothesis text derived from the corpus: withheld, not lost (hostFailure). Read via
			// Bytes(), not the field directly — os/exec copies into this writer from its own goroutine.
			stderr := c.stderr.Bytes()
			c.markDeadLocked()
			return grounding.LabelNeutral, 0, hostFailure(
				fmt.Sprintf("the scd-entail process's reply channel failed: %v", res.err), stderr)
		}
		if res.r.Truncated {
			// 24ENTAIL-P3: NOT a failure — the tokenizer's own report that classifying this pair would mean
			// reasoning over a partial read, refused before the model ran. grounding.ErrWouldTruncate is a
			// SENTINEL (errors.Is), not hostFailure: there is no child-derived text to withhold here, only a
			// fact about premise/hypothesis LENGTH, which the caller already holds in full.
			return grounding.LabelNeutral, 0, grounding.ErrWouldTruncate
		}
		if res.r.Err != "" {
			// A classification failure the child reported explicitly (e.g. a tokenizer error). Its text can
			// quote the premise/hypothesis it was given, so it is withheld exactly like the stderr case above
			// rather than rendered with %s.
			return grounding.LabelNeutral, 0, hostFailure(
				"the scd-entail process reported a classification failure", []byte(res.r.Err))
		}
		return labelOf(res.r.Label), res.r.Prob, nil
	}
}

// Close stops the helper.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil {
		return c.cmd.Wait()
	}
	return nil
}

func labelOf(s string) grounding.Label {
	switch s {
	case "entailment":
		return grounding.LabelEntailment
	case "contradiction":
		return grounding.LabelContradiction
	default:
		return grounding.LabelNeutral
	}
}

// stderrCap bounds how many bytes of one spawn's stderr this client retains. A crash-looping or hostile
// child cannot grow it without limit — the bound is memory safety; opaque.Wrap below is the disclosure
// control, and the two are independent (a bound alone is not a perimeter, services/guard's own history).
const stderrCap = 16 * 1024

// cappedBuffer stores at most max bytes of a stream and discards the rest, always reporting a full
// consume so the child never blocks writing to a full pipe. It is written by a goroutine os/exec owns
// internally (the copier feeding cmd.Stderr) and read by Client's own goroutine under c.mu, so both
// sides are locked here rather than relying on the caller's mutex to cover a writer it does not own.
type cappedBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (w *cappedBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.max - len(w.buf); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		w.buf = append(w.buf, p[:room]...)
	}
	return len(p), nil
}

// Bytes returns a copy of what has been captured so far.
func (w *cappedBuffer) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]byte, len(w.buf))
	copy(out, w.buf)
	return out
}

// entailHostError is how this package reports a failure whose cause is bytes the scd-entail CHILD sent —
// its captured stderr, or the "err" field it reports over the reply channel. scd-entail is handed
// premise/hypothesis text derived from the corpus (docs/design/meaning-aware-veto.md), so a tokenizer or
// runtime error that echoes its input is mission-derived by core/opaque's own definition, and
// cmd/superd points the supervised child's fd 2 at runDir/target.log — plaintext, mode 0644, on the volume
// that carries the sealed store and outside it. This is the same finding services/guard's guardHostError
// closes (24SPILL-P6), same shape: the discrimination is carried by the value at its SOURCE, inside an
// opaque.Ref, so every renderer — this error's own Error(), a future logger, a bare %v — gets the withheld
// form instead of trusting each call site to remember not to print it raw.
type entailHostError struct {
	// op names what failed. Product-fixed prose plus, where relevant, this appliance's own local error
	// text (a pipe error, a decode error) — never a byte read off the child. Identical on a blank box.
	op string
	// raw is what the child sent. It renders as a count and a keyed handle, never as itself; opaque.Ref's
	// Reveal is the audited route for anyone who genuinely needs the bytes.
	raw opaque.Ref
}

func (e *entailHostError) Error() string { return fmt.Sprintf("scd-entail: %s: %v", e.op, e.raw) }

func hostFailure(op string, raw []byte) error {
	return &entailHostError{op: op, raw: opaque.Wrap(string(raw))}
}
