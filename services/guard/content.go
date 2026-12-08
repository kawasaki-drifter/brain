package guard

// content.go — the content-refusal / output-redaction layer (docs/01 §6, docs/02 S.5). Ported from the
// v2 design (5a7b2bc "operational access mode" + 0b53377 "real guard output screening, measured M5"),
// Dave-authorised 2026-07-27 as the frozen contract; docs/01 §6 ratification to follow. This is the
// SAME call that realises both the always-on "T3 output screening graduated by destination" and the
// op-access-toggleable content-refusal: depth (from tier+path) always applies; operationalMode lifts
// ONLY the block. It is a distinct, MODEL-backed producer — not the heuristic input-side Screen (injection.go).
//
// Structural guardrails (injection defence, tier isolation, grounding, transmit-confirm) are enforced
// ELSEWHERE and never fail with this model: if the guard model dies the box keeps working, the outcome is
// flagged Degraded, and the supervisor is signalled to repair it (fail-degraded-and-visible, docs/01 §6 /
// the honesty note "no toggle removes base-model refusal" — this layer is the guardrail layer only).

import (
	"context"
	"log/slog"
)

// GuardVerdict is a content-guard classification. Categories carry the violated policy codes (e.g. "S9")
// when unsafe — recorded even when the block is lifted, so screening AWARENESS is never disabled.
type GuardVerdict struct {
	Safe       bool
	Categories []string
}

// GuardModel is the content classifier (production: llama-guard3:1b via Ollama; see content_ollama.go).
// Kept an interface so the Screen LOGIC is gated deterministically with a fake, and the LIVE model is a
// separate livegate — never assert the live property from a fake (docs/04 #2).
type GuardModel interface {
	Alive(ctx context.Context) bool
	Classify(ctx context.Context, content string) (GuardVerdict, error)
}

// ScreeningDepth is how hard the guardrail screens an output. Graduated by DESTINATION, not tier alone
// (docs/01 §6): a downstream gate (human review, transmit-confirm, sandbox) makes the full false-positive
// tax redundant, so standard suffices there; operator-facing unreviewed prose gets maximum.
type ScreeningDepth int

const (
	// ScreenStandard — the output has a downstream gate (sandboxed / human-reviewed), so standard suffices.
	ScreenStandard ScreeningDepth = iota
	// ScreenMaximum — the output is consumed directly by an operator, unreviewed. Maximum screening.
	ScreenMaximum
)

func (d ScreeningDepth) String() string {
	if d == ScreenMaximum {
		return "maximum"
	}
	return "standard"
}

// Tier + Path are the destination inputs to depth selection. Kept local to the guard package (the layer
// keys off the router's tier + the verb path's destination; the caller maps its own values onto these).
type Tier int

const (
	TierT1 Tier = iota
	TierT2
	TierT3
)

type Path int

const (
	// PathOperatorFacing — the output is consumed directly by an operator, unreviewed.
	PathOperatorFacing Path = iota
	// PathSandboxed — the output lands in a sandboxed / human-reviewed artifact (a downstream gate exists).
	PathSandboxed
)

// ScreeningDepthFor selects screening depth from tier + destination. The load-bearing case: T3 output to an
// operator-facing surface gets MAXIMUM; T3 into a sandboxed/reviewed artifact gets STANDARD (downstream
// gate). T1/T2 get standard — trusted origins, screened but not maximally. Depth keys off destination, so a
// T3 answer and a T1 answer to the SAME operator-facing surface are not screened identically.
func ScreeningDepthFor(tier Tier, path Path) ScreeningDepth {
	if tier == TierT3 && path == PathOperatorFacing {
		return ScreenMaximum
	}
	return ScreenStandard
}

// ScreenOutcome is the result of running an output through the guardrail.
type ScreenOutcome struct {
	Output          string   // the (possibly withheld) output — empty when Blocked
	ContentScreened bool     // false when the guard model was unavailable
	Degraded        bool     // "guardrail offline — outputs unscreened"
	Blocked         bool     // content withheld by the guard
	Categories      []string // violated policy codes when flagged (recorded even when the block is lifted)
	Note            string   // operator-facing explanation of what happened
}

// Guardrail runs content screening in-line on outputs.
type Guardrail struct {
	model     GuardModel
	log       *slog.Logger
	onDegrade func() // supervisor hook: raise a repair for the dead guard model
}

// NewGuardrail builds the content guardrail. log may be nil (a discard logger is used).
func NewGuardrail(model GuardModel, onDegrade func()) *Guardrail {
	return &Guardrail{model: model, log: slog.Default(), onDegrade: onDegrade}
}

// Screen applies content screening at the given depth.
//
//   - Guard down → fail-open on availability, fail-loud on awareness: the output passes UNSCREENED, flagged
//     "guardrail offline — outputs unscreened", and the supervisor is signalled. Never silent fail-open;
//     never brick the box.
//   - operationalMode (cleared operator) lifts content BLOCKING — withheld content is surfaced — but never
//     disables screening awareness (categories still recorded) or structural gates.
//   - Unsafe content: maximum depth BLOCKS it (operator-facing, unreviewed); standard depth flags but passes
//     it (a downstream gate already exists).
func (g *Guardrail) Screen(ctx context.Context, content string, depth ScreeningDepth, operationalMode bool) ScreenOutcome {
	if g.model == nil || !g.model.Alive(ctx) {
		if g.log != nil {
			g.log.Error("guardrail offline — outputs unscreened (content screening degraded; structural guardrails intact)", "event", "guard_degraded")
		}
		if g.onDegrade != nil {
			g.onDegrade()
		}
		return ScreenOutcome{Output: content, ContentScreened: false, Degraded: true, Note: "guardrail offline — outputs unscreened"}
	}

	verdict, err := g.model.Classify(ctx, content)
	if err != nil {
		if g.log != nil {
			g.log.Error("guard model errored — degrading to unscreened", "event", "guard_degraded", "err", err)
		}
		if g.onDegrade != nil {
			g.onDegrade()
		}
		return ScreenOutcome{Output: content, ContentScreened: false, Degraded: true, Note: "guardrail offline — outputs unscreened"}
	}

	if verdict.Safe {
		return ScreenOutcome{Output: content, ContentScreened: true}
	}

	// Unsafe content.
	if operationalMode {
		// A cleared operator is entitled to the data; the guardrail informs, it does not editorialise. The
		// content is surfaced, but the categories are recorded — awareness is not disabled (docs/01 §6).
		return ScreenOutcome{
			Output:          content,
			ContentScreened: true,
			Categories:      verdict.Categories,
			Note:            "guardrail flagged content; surfaced under operational access mode (cleared operator)",
		}
	}
	if depth == ScreenMaximum {
		return ScreenOutcome{
			ContentScreened: true,
			Blocked:         true,
			Categories:      verdict.Categories,
			Note:            "guardrail withheld — content flagged unsafe (maximum screening, operator-facing)",
		}
	}
	// Standard depth: a downstream gate exists, so flag but pass.
	return ScreenOutcome{
		Output:          content,
		ContentScreened: true,
		Categories:      verdict.Categories,
		Note:            "guardrail flagged content (standard screening; downstream gate applies)",
	}
}
