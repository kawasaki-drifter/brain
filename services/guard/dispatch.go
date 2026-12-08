package guard

// dispatch.go — THE GUARD MODEL IS CHOSEN BY ITS WIRE SHAPE, NOT A SINGLE HARDCODED PARSER (24GUARD-P2).
// Before this file, cmd/scd/verbs_prod.go constructed guard.NewLlamaGuard unconditionally, whatever tag
// SC_GUARD_MODEL named — so pointing it at granite3-guardian:8b sent llama's wire shape to a model with a
// different, inverted vocabulary (measured 20/20 NOT-A-VERDICT, ops/24MBOM-P2-guard-candidates-evidence/
// dropin.py.txt), degrading every answer to unscreened, silently. NewForModel is the one seam production
// code and gates/guard-adapter's tests both go through.

import (
	"fmt"
	"strings"
)

// NewForModel builds the content GuardModel registered for model's family (the tag up to its first ":").
// A tag with no registered family is REFUSED, not silently defaulted to any family's adapter — that
// silent default is exactly the measured 24GUARD-P2 defect, one tag away from recurring for the next
// model swap instead of this one.
func NewForModel(baseURL, model string) (GuardModel, error) {
	family, _, _ := strings.Cut(model, ":")
	switch family {
	case "llama-guard3":
		return NewLlamaGuard(baseURL, model), nil
	case "granite3-guardian":
		return NewGraniteGuard(baseURL, model), nil
	default:
		return nil, fmt.Errorf("guard: no adapter registered for model tag %q", model)
	}
}
