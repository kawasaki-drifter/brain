package agent

import "brain/api/envelope"

// FROM WHICH ARTEFACT — the provenance fact `AssembleAnswer`/`AssembleReport` did not carry, and now do.
//
// OPEN-FINDINGS 24LOADOUT-P7 (MED, prover pass 90), gates/artefact-attestation AA-4. `docs/00` §3: *the
// tier is bound to the weights, not the name.* Both assemblers stamp `Producer{Model, Tier,
// PromptVersion}` — a NAME and a TIER CLAIM — so two DIFFERENT artefacts served under one tag, each
// honestly verified at both ends, produced a byte-identical producer on the answer AND on the append-only
// record. There was no artefact identity in the record to audit against, which is why the two findings
// beside this one were undetectable after the fact.
//
// IT ARRIVES AS A TRAILING VARIADIC AND THAT IS NOT A STYLE CHOICE. `gates/L3/CONTRACT.md` freezes both
// assemblers' POSITIONAL signature and `gates/L3/l33`+`l34` call them with exactly those arguments; an
// eighth required parameter would make a frozen, accepted, mutant-certified unit fail to COMPILE, which is
// a red gate and not a fix. A trailing variadic leaves every frozen call site compiling and passing, and
// the omitted argument means what it says — nothing was established, so nothing is claimed. **The
// contract row this owes is the reviewer's to land (docs/06 §3); it is argued in REPORT §HOLES.**
//
// THE VARIADIC IS NOW A CLOSED OPTION LIST (backing.go's `assembleInput`) rather than `...Artefact`, because
// 24GROUND-P12 needed a SECOND optional input — the cited chunk's text — for exactly the same reason and
// under exactly the same constraint. Nothing about this type or its rule changed: an `Artefact` is still
// passed the same way at the same position, still last-wins, still meaningless by omission.
type Artefact struct {
	// Digest is the manifest sha256 the appliance hash-verified for the artefact that produced this —
	// `router.Session.Model.Digest`, the value §2.3 step (1) reproduced and step (2) verified blob-deep.
	Digest string
	// Attestation is what was established about that artefact and to what depth, in one sentence —
	// `router.Session.Attestation`. It is the basis of the tier claim, written down.
	Attestation string
}

func (Artefact) isAssembleInput() {}

// stamp applies the artefact provenance to a producer. It takes the LAST value given, by the ordinary
// option-list rule, and does nothing at all when none was: an assembler told nothing about the artefact
// writes no artefact identity, rather than an empty one that reads as a field somebody filled in.
func stamp(p envelope.Producer, from []Artefact) envelope.Producer {
	if len(from) == 0 {
		return p
	}
	a := from[len(from)-1]
	p.Artefact, p.Attestation = a.Digest, a.Attestation
	return p
}
