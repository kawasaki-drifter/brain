// Phase-6 round-7 Fix 2 (ops/phase-6/BRIEF-R7.md, operator ruling 2026-12-12 13:35): the NLI
// entailment specialist replaces guardLexicalSupport as the claim-support VETO. This file is the
// seam — the SAME one api/grounding.UseEntailer already defines, reused rather than re-invented,
// so services/entail.Client (already imported, already implements grounding.Entailer) plugs in
// directly. The NLI model only SCORES a (premise, hypothesis) pair; check.go's checkEntailment is
// what turns that score into a veto decision, exactly the posture docs/design/meaning-aware-
// veto.md states for the Entailer seam generally ("The product owns the veto decision; this
// client only relays the model's deterministic score").
package analyst

import (
	"fmt"

	"brain/api/grounding"
	"brain/services/entail"
	"brain/services/inference"
)

// EntailThreshold is the claim-support veto's pinned entailment threshold (brief: "threshold
// configured; record the value and why"). Reused, not re-tuned: api/grounding.CalibratedThreshold
// is the SAME 0.5 superConductor's own meaning-aware-veto.md calibrated against a 33-case
// acceptance+coupling set (32/33, 0 Wall-A/false-admission leaks across the whole 0.3-0.8 range —
// the deterministic guards either side of the Entailer carry the hard cases, so the threshold
// itself is a robust plateau, not a knife-edge one phase's own ~39-case G-ANA-12 set could
// meaningfully re-tune). Re-measured directly against G-ANA-12 plus the round-6 reviewer's R7-R10/
// Q4 specimens this round (BUILD-REPORT.md "Round 7"): every live score observed is either >=0.92
// (true, grounded claims) or <=0.03 entailment-class probability (false-premise/off-topic
// restatements, which argmax Contradiction/Neutral instead) — wide margin either side of 0.5, so
// kept rather than fit to this phase's own small sample.
const EntailThreshold = grounding.CalibratedThreshold

// entailer is the package-level NLI backend checkEntailment (check.go) and the premise check
// (premise.go) both call through — nil until ActivateEntailer or SetEntailer installs one.
// Package-level, not threaded through every CheckClaims/Ask call site: the SAME seam
// api/grounding itself uses for every one of ITS OWN call sites (defaultVeto), so there is one
// place to swap the backend (production boot, or a test's own stub), not one per caller.
var entailer grounding.Entailer

// SetEntailer installs e as the claim-support veto's and the premise check's backend. Exported so
// a test can inject a real (loadout-pinned) or a deterministic stub Entailer explicitly — the same
// seam ActivateEntailer itself uses in production, never a second, divergent one.
func SetEntailer(e grounding.Entailer) { entailer = e }

// ActivateEntailer resolves the round-7 entail artifacts from the loadout at loadoutPath and, only
// if every one of the four is present and its content verifies against the pinned sha256,
// installs the real NLI client as the claim-support veto's backend. FAILS CLOSED (brief Fix 2
// point 1: "pin it through the loadout path (fails closed)"): any resolution/verification/spawn
// error, or an absent entail block, returns ok=false and leaves entailer unset — checkEntailment's
// own nil-entailer branch then refuses every claim rather than silently reducing to a weaker
// check. The caller (cmd/braind) decides what an ok=false result means for the process — the same
// "log and disable the dependent feature, never a fatal boot error" posture buildAnalystClient
// already takes for a bad analyst-model digest.
//
// (nil, false, nil) distinguishes "not provisioned at all" (no entail block in the loadout — a
// deliberate provisioning choice, matching LoadEntailArtifacts' own doc comment) from a real error
// resolving/verifying/spawning a block that IS present; both leave entailer unset, but only the
// latter is itself an error worth logging loudly.
func ActivateEntailer(loadoutPath string) (closeFn func() error, ok bool, err error) {
	artifacts, err := inference.LoadEntailArtifacts(loadoutPath)
	if err != nil {
		return nil, false, err
	}
	if artifacts == nil {
		return nil, false, nil
	}
	client, err := entail.NewClient(
		entail.Pinned{Path: artifacts.Bin.Path, SHA256: artifacts.Bin.SHA256},
		entail.Pinned{Path: artifacts.ORTLib.Path, SHA256: artifacts.ORTLib.SHA256},
		entail.Pinned{Path: artifacts.Model.Path, SHA256: artifacts.Model.SHA256},
		entail.Pinned{Path: artifacts.Tokenizer.Path, SHA256: artifacts.Tokenizer.SHA256},
	)
	if err != nil {
		return nil, false, fmt.Errorf("analyst: activating entailer from loadout %q: %w", loadoutPath, err)
	}
	SetEntailer(client)
	return client.Close, true, nil
}
