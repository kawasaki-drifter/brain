package agent

// The model boundary seam (docs/08-MODEL-BOUNDARY.md §1, the H-verbs-a resolution). It is the ONE
// place a resolved, artefact-verified router.Session becomes a driveable agent.Model — the verb
// handlers depend on THIS interface, never on a concrete engine (Ollama in production, docs/08 §2; a
// deterministic scripted model under //go:build gate, docs/08 §3). That is what lets the SAME verb
// pipeline run against real weights in the field and a fixture under gate, with only the model's
// proposed claims scripted (grounding, streaming, provenance are the real wiring in both).

import (
	"context"

	"brain/services/router"
)

// ModelProvider binds a resolved, artefact-verified model to a callable one. It is the only place an
// Entry becomes an agent.Model; the verb handlers depend on this interface, never on a concrete engine
// (docs/08 §1).
type ModelProvider interface {
	// For binds the router's verified Session to a driveable Model. It NEVER re-verifies the blob —
	// router.Serve already did, and refused otherwise (§2.3) — it constructs the client for that Entry.
	For(ctx context.Context, s router.Session) (Model, error)
}
