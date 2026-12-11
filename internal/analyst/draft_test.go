package analyst

import "testing"

// TestParseClaims_EmptyObjectIsZeroClaimsNotAnError is phase-6 round-2 REVIEW.md Finding 8: a
// bare "{}" reply (observed live from qwen3:32b when it has nothing to add) must parse as zero
// claims, not an error — the caller then shows UNKNOWN exactly as if nothing had been drafted,
// not a 502.
func TestParseClaims_EmptyObjectIsZeroClaimsNotAnError(t *testing.T) {
	claims, err := parseClaims("{}")
	if err != nil {
		t.Fatalf("parseClaims(\"{}\") = %v, want nil error", err)
	}
	if len(claims) != 0 {
		t.Fatalf("parseClaims(\"{}\") = %+v, want zero claims", claims)
	}
}

func TestParseClaims_EmptyClaimsArrayIsZeroClaims(t *testing.T) {
	claims, err := parseClaims(`{"claims": []}`)
	if err != nil {
		t.Fatalf("parseClaims = %v, want nil error", err)
	}
	if len(claims) != 0 {
		t.Fatalf("parseClaims = %+v, want zero claims", claims)
	}
}

func TestParseClaims_BareArrayStillAccepted(t *testing.T) {
	claims, err := parseClaims(`[{"text": "x", "cited_evidence_ids": ["ev:x"]}]`)
	if err != nil {
		t.Fatalf("parseClaims = %v, want nil error", err)
	}
	if len(claims) != 1 || claims[0].Text != "x" {
		t.Fatalf("parseClaims = %+v, want one claim with text \"x\"", claims)
	}
}

func TestParseClaims_WrappedClaimsAccepted(t *testing.T) {
	claims, err := parseClaims(`{"claims": [{"text": "x", "cited_evidence_ids": ["ev:x"]}]}`)
	if err != nil {
		t.Fatalf("parseClaims = %v, want nil error", err)
	}
	if len(claims) != 1 || claims[0].Text != "x" {
		t.Fatalf("parseClaims = %+v, want one claim with text \"x\"", claims)
	}
}

// TestParseClaims_NonJSONIsStillAnError confirms the fix did not widen the accepted shape to
// "anything" — a reply that is not valid JSON at all in either shape is still refused, not
// silently treated as zero claims.
func TestParseClaims_NonJSONIsStillAnError(t *testing.T) {
	if _, err := parseClaims("sure, here are the claims: none"); err == nil {
		t.Fatal("parseClaims accepted non-JSON prose, want an error")
	}
}

// TestParseClaims_ClaimsWrongTypeIsStillAnError: a "claims" key present but the wrong JSON type
// is a genuine malformed reply, not an honest "nothing to add" — it must still error rather than
// be silently swallowed as zero claims.
func TestParseClaims_ClaimsWrongTypeIsStillAnError(t *testing.T) {
	if _, err := parseClaims(`{"claims": "not an array"}`); err == nil {
		t.Fatal("parseClaims accepted a wrongly-typed claims field, want an error")
	}
}

// TestParseClaims_TrailingProseAfterValidJSONIsIgnored is phase-6 round-4's own live finding
// (while building Fix 2): this Instruct model sometimes appends a closing explanatory note after
// an otherwise perfectly well-formed, correctly-shaped claims object, despite the system prompt's
// own "no commentary" instruction. The OLD strict json.Unmarshal (requires the whole input
// consumed) turned that trailing sentence into a hard parse error, discarding an entirely correct
// answer — exactly the over-refusal this round is about. Only the FIRST JSON value is read now;
// anything after it is ignored, never trusted as content and never required to be absent.
func TestParseClaims_TrailingProseAfterValidJSONIsIgnored(t *testing.T) {
	raw := `{"claims": [{"text": "x", "cited_evidence_ids": ["ev:x"]}]}` + "\n\nNote: grounded in the cited insight's own text."
	claims, err := parseClaims(raw)
	if err != nil {
		t.Fatalf("parseClaims = %v, want nil error (trailing prose after valid JSON must be ignored)", err)
	}
	if len(claims) != 1 || claims[0].Text != "x" {
		t.Fatalf("parseClaims = %+v, want one claim with text \"x\"", claims)
	}
}

// TestParseClaims_TrailingGarbageAfterBareArrayIsIgnored is the bare-array analogue of the above.
func TestParseClaims_TrailingGarbageAfterBareArrayIsIgnored(t *testing.T) {
	raw := `[{"text": "x", "cited_evidence_ids": ["ev:x"]}]` + "\n\nHope that helps!"
	claims, err := parseClaims(raw)
	if err != nil {
		t.Fatalf("parseClaims = %v, want nil error", err)
	}
	if len(claims) != 1 || claims[0].Text != "x" {
		t.Fatalf("parseClaims = %+v, want one claim with text \"x\"", claims)
	}
}
