package auth

// Operator auth: domain separation & payload binding (docs/02-DELIVERABLES.md §D-SPINE S.4).
//
// The signature is bound to WHAT was authorised, not a bare nonce, and each gate is its OWN domain.
// v1 shared one signing scheme across zeroize and op-access, and only separate maps happened to
// prevent cross-gate replay — a coincidence, not a guarantee. Here the domain separation lives in
// the SIGNED BYTES: two different gates never produce the same signing input, so a signature
// captured for one gate cannot authorise the other even if the maps are merged.
//
// The Secure-Enclave identity binding (where the private key lives, how it signs) is LIVE and
// unspecified in docs/ (docs/05 §5: SE needs a real code-signing identity, Team ID 2Y3P7V649D) — it
// is NOT built here; that would be a fake control for a key that must live in the SE. What lives
// here is the key-INDEPENDENT property: the exact bytes a production Signer signs, and the
// verification of a signature over them. `core/`, so Python-free (docs/05 §2).

import (
	"crypto/ed25519"
	"encoding/binary"
	"errors"
)

// Gate is an authorised action domain. Each gate is its own domain: a grant for one gate can never
// be replayed against another, because the gate is part of the signed bytes.
type Gate string

const (
	Zeroize  Gate = "zeroize"
	OpAccess Gate = "op-access"
	// Export authorises L3.6's export surface (gates/L3.6/CONTRACT.md §2/§4, addendum §0: "the
	// signing-domain list, one new domain, export"). Its own domain: a Zeroize or OpAccess grant's
	// signature does not verify against it, because the gate is part of the signed bytes.
	Export Gate = "export"
)

// Grant is exactly WHAT is being authorised. The signature binds all of it — gate, payload and
// nonce — not a bare nonce.
type Grant struct {
	Gate    Gate
	Payload []byte // the specific action parameters (which scope to wipe, which access to open)
	Nonce   []byte // freshness, so a single authorisation is not replayable forever
}

// scheme is a fixed domain-separation label prefixed into every signing input. It binds a signature
// to THIS scheme, so bytes signed here cannot collide with an ed25519 signature produced for any
// other purpose in the system. Versioned so the scheme can rotate without silent ambiguity.
const scheme = "brain/core/auth:grant-v1"

// SigningInput returns the exact bytes signed for a grant.
//
// It is the whole scheme's domain separation. Every field — the scheme label, the gate, the payload
// and the nonce — is LENGTH-DELIMITED (an 8-byte big-endian length prefix, then the raw bytes), so
// the field boundaries are unambiguous and cannot be re-split. A naive gate|payload|nonce
// concatenation collides: gate="a",payload="bc" and gate="ab",payload="c" would hash identically,
// letting an attacker who controls one field forge another. Length-delimiting makes that
// unconstructable, and because the gate is one of those fields, two different gates with identical
// payload and nonce necessarily differ.
//
// Verify checks a signature against SigningInput(g); a production Signer signs SigningInput(g) with
// an SE-held key.
func SigningInput(g Grant) []byte {
	// Emit each field as len||bytes with a fixed-width length prefix. Fixed width (not varint)
	// keeps the encoding trivially unambiguous and self-delimiting.
	var out []byte
	out = appendField(out, []byte(scheme))
	out = appendField(out, []byte(g.Gate))
	out = appendField(out, g.Payload)
	out = appendField(out, g.Nonce)
	return out
}

// appendField writes one length-delimited field: an 8-byte big-endian length, then the bytes.
func appendField(dst, field []byte) []byte {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(field)))
	dst = append(dst, n[:]...)
	dst = append(dst, field...)
	return dst
}

// ErrBadSignature is returned when a signature does not authorise exactly the given grant — a
// mismatched gate, payload or nonce, a wrong key, or a forged signature all surface as this.
var ErrBadSignature = errors.New("auth: signature does not authorise this grant")

// Verify checks that sig authorises EXACTLY this grant under public key pub. A signature is valid
// only over SigningInput(g), so any change to the gate, payload or nonce reddens verification — a
// zeroize authorisation is useless for op-access, and an approval to wipe one scope does not approve
// wiping another. pub is an ed25519 public key; a production Signer holds the private half in the
// Secure Enclave.
func Verify(pub []byte, g Grant, sig []byte) error {
	if len(pub) != ed25519.PublicKeySize {
		return ErrBadSignature
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), SigningInput(g), sig) {
		return ErrBadSignature
	}
	return nil
}
