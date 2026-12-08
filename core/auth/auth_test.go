package auth

import (
	"crypto/ed25519"
	"testing"
)

// My own tests. They do NOT count as gates (docs/03) — they exist to prove the encoding is genuinely
// unambiguous across adversarial field splits (beyond the single gate case) and that Verify actually
// round-trips a real signature and REJECTS any tampering, so the implementation is an honest signing
// scheme rather than something a vacuity mutant would slip past.

// The length-delimited encoding must be injective across arbitrary re-splits of adjacent fields —
// not just the one ('a','bc')/('ab','c') pair the gate names. Any two grants that differ in any
// field must produce different signing inputs.
func TestSigningInput_UnambiguousAcrossSplits(t *testing.T) {
	grants := []Grant{
		{Gate: Gate("a"), Payload: []byte("bc"), Nonce: []byte("n")},
		{Gate: Gate("ab"), Payload: []byte("c"), Nonce: []byte("n")},
		{Gate: Gate("abc"), Payload: []byte(""), Nonce: []byte("n")},
		{Gate: Gate(""), Payload: []byte("abc"), Nonce: []byte("n")},
		{Gate: Zeroize, Payload: []byte("wipe:store"), Nonce: []byte("n1")},
		{Gate: Zeroize, Payload: []byte("wipe:store"), Nonce: []byte("n1x")}, // nonce split vs above
		{Gate: Zeroize, Payload: []byte("wipe:storen1"), Nonce: []byte{}},    // payload absorbs nonce bytes
		{Gate: OpAccess, Payload: []byte("wipe:store"), Nonce: []byte("n1")}, // gate differs only
	}
	seen := map[string]int{}
	for i, g := range grants {
		k := string(SigningInput(g))
		if j, dup := seen[k]; dup {
			t.Fatalf("collision: grant %d and grant %d share a signing input — the encoding is re-splittable", j, i)
		}
		seen[k] = i
	}
}

// Prove the check bites: a genuine signature verifies, and any tamper to gate/payload/nonce fails.
func TestVerify_RoundTripsAndRejectsTamper(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	g := Grant{Gate: Zeroize, Payload: []byte("wipe:store"), Nonce: []byte("nonce-1")}
	sig := ed25519.Sign(priv, SigningInput(g))

	if err := Verify(pub, g, sig); err != nil {
		t.Fatalf("a valid signature over the grant did not verify: %v", err)
	}

	// Same signature, tampered grants — each must fail (this is the cross-gate/payload/nonce replay guard).
	tampered := []Grant{
		{Gate: OpAccess, Payload: g.Payload, Nonce: g.Nonce},               // gate swapped
		{Gate: g.Gate, Payload: []byte("wipe:everything"), Nonce: g.Nonce}, // payload swapped
		{Gate: g.Gate, Payload: g.Payload, Nonce: []byte("nonce-2")},       // nonce swapped
	}
	for _, tg := range tampered {
		if err := Verify(pub, tg, sig); err == nil {
			t.Fatalf("Verify accepted a signature for a DIFFERENT grant (%+v) — replay is possible", tg)
		}
	}

	// A wrong-sized key must be refused, not panic.
	if err := Verify([]byte("short"), g, sig); err == nil {
		t.Fatal("Verify accepted a malformed public key")
	}
}
