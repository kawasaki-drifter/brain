package knowledge

// THE RECORD CHECKPOINT — the evidence that makes a seal a CHECKPOINT rather than an ENCODER.
//
// OPEN-FINDINGS 24SPILL-P25 (HIGH, tripwire-class), gated by gates/seal-checkpoint. THE DEFECT, measured by
// the prover (pass 96 §1) and reproduced to the byte by G-CHK-a with two processes and stock
// /usr/bin/sqlite3 — no Go, no mission key, no DEK, no decryption:
//
//	pre-attack:   rows=3 verifyErr=<nil>                    (a keyed mission through the real path)
//	ATTACK:       a SEPARATE OS PROCESS drops record / record_anchor / record_keyed on the live RAM
//	              scratch (/Volumes/sc-*/work.db) and recreates the schema empty
//	SEALED:       57372 bytes ciphertext; commitment present=true      (a NORMAL seal by the holder)
//	POST-BOOT:    openErr=<nil> rows=0 queryErr=<nil> verifyErr=<nil>  (a NORMAL reopen)
//
// Seal() is `WriteFile(sealed, Encrypt(key, ReadFile(work)))`. Every statement in it is individually
// correct; the defect is the ABSENCE of a check between the working DB and the ciphertext, so the attacker's
// state is AUTHENTICALLY SEALED under the real mission key and reads as authentic forever after. 24REC-P3's
// DROP-recursion was discharged onto this branch twice — "it terminates only at the seal", then the longer
// replacement "INSIDE THE STORE, the ladder does terminate at the seal … every content tamper of it
// refuses". The second clause is true and irrelevant: the attacker never touches the ciphertext, they tamper
// BEFORE IT EXISTS. ⭐ A DISCHARGE CORRECTED IS STILL A DISCHARGE.
//
// ═══ WHY THE MARK IS TAKEN FROM MEMORY AND NOT FROM THE WORKING DB. THIS IS THE WHOLE FIX. ═══
//
// The obvious reading of gates/seal-checkpoint/CONTRACT.md §3.3 — "capture it inside the same Seal that
// writes the ciphertext" — has a NAIVE FORM THAT IS A NO-OP, and writing it down is the only protection
// against re-deriving it later. Seal runs AFTER Store.Close(); the one thing it can read at that moment is
// work.db, which is THE FILE THE ATTACKER JUST REWROTE. A checkpoint computed there records 0 over a dropped
// record, agrees with the 0 the reopen finds, and greens the gate having changed nothing.
// ⭐ A CHECKPOINT DERIVED FROM THE ATTACKER'S OWN ARTEFACT IS NOT A CHECKPOINT.
//
// §3.3's load-bearing clause is its second one — "from the store's own authenticated state, so that a
// scratch-writer cannot make the two disagree" — and on this box the only state a scratch writer cannot
// reach is THIS PROCESS'S MEMORY. So the checkpoint is a high-water mark maintained by the record's own
// writer (see Store.recordMark): advanced ONLY by a committed Append, from the (count, tail) that
// updateAnchorTx signed, never re-read from a table a second connection can write. That is 24REC-P6's
// derivation rule — "the count that gets signed must be derived from the count that was CHECKED" — one
// artefact along, and for the same reason.
//
// ═══ WHY IT RIDES INSIDE THE CIPHERTEXT AND NOT IN A FILE BESIDE IT ═══
//
// CONTRACT.md §3.2 leaves the location to the builder and names both shapes. Three measurements pick this
// one, and none of them is taste:
//
//   - IT CANNOT BE DELETED. The .mission commitment's own disclosed residual (seal_commitment.go, H-r62-2)
//     is that a writer who can delete the sealed store can generally delete a companion beside it. A
//     checkpoint in a companion inherits that residual and is STRICTLY WORSE OFF THAN THE COMMITMENT IS:
//     the commitment's residual costs the attacker a second delete to reach a state that is at least
//     honestly cold, whereas here the sealed store is still PRESENT and opens fine, so one `rm` of the
//     companion would leave nothing to refuse on and bypass the whole fix. Inside the ciphertext it is under
//     the same GCM tag as the mission: altering it is a content tamper, and gates/L2.3's seven arms already
//     refuse every one of those.
//   - IT ADDS NO ARTEFACT TO THE RUN DIRECTORY, and 24SPILL-P26 — the other row of this round — is a boot
//     BRICK bought by one `create` at a name the boot path consults. A new sidecar would be a new brick
//     surface, purchased in the same commit as the fix for the last one.
//   - docs/01 §7: at rest the store is ONE FILE. A second one was a cost already paid once.
//
// ═══ WHAT A HEADERLESS PLAINTEXT MEANS, AND WHY READING IT AS "NO CHECKPOINT" IS SOUND ═══
//
// decodeSealEnvelope reads a plaintext with no magic as a bare DB image carrying no checkpoint, and that is
// not a fallback hole: PRODUCING one requires producing valid GCM ciphertext, which requires the mission
// key, which is the one thing this finding's attacker is defined not to have (they hold a path on a mounted
// volume). What a headerless ciphertext CAN be is a store sealed by a build of this product from before this
// commit — which must still open, because bricking every existing mission to close a detection gap is the
// over-correction gates/seal-absence/CONTRACT.md §2 P2 exists to refuse.
//
// ═══ THE PARAGRAPH ABOVE WAS WRONG, AND 24SPILL-P27 IS WHERE IT WAS MEASURED ═══
//
// It used to end: "NOT COVERED, NAMED HERE RATHER THAN DISCOVERED: an attacker who keeps an OLDER
// ciphertext of this same mission and puts it back (a rollback) presents a checkpoint that agrees with its
// own DB image. Nothing here sees that." That naming was honest and it was not enough — the prover put one
// `cp` aside and one `cp` back against the real cmd/scd and the box CAME UP SERVING, three authenticated
// rows short, every artefact at rest intact and valid (OPEN-FINDINGS 24SPILL-P27, gates/seal-generation).
//
// ⭐ EVIDENCE THAT TRAVELS INSIDE THE ARTEFACT IT CERTIFIES CANNOT DETECT THE REPLACEMENT OF THAT ARTEFACT.
//
// The three measurements above are all still true and none of them is about REPLACEMENT, which is the
// attack the choice creates: gen1's header agrees PERFECTLY with gen1's database image, so checkSealedRecord
// passes and then adopts gen1's mark as the value the mission continues from. Internally consistent,
// externally blind.
//
// So the checkpoint stays here — it is a statement ABOUT this ciphertext's own contents and this is where it
// belongs — and the GENERATION added below is a different kind of value with a different home. The header
// carries a LABEL saying which generation this artefact is; the EVIDENCE of which generation is the mission's
// newest lives in the commitment beside the store (seal_commitment.go), because a discriminator that travels
// inside the file whose replacement it is meant to detect agrees with every replacement.
// See sealEnvelopeHeader.Gen and the state matrix at generationRefusal.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
)

// recordCheckpoint is how far the record had got — the same pair the out-of-table anchor signs, held
// somewhere the record's own tables are not.
//
// The TAIL is carried as well as the count, and it is not decoration: a count alone is satisfied by any
// three rows, so an attacker who replaced the mission's trail with three rows of their own would match it.
// The tail is chainRow's output over the real tail row, so agreeing on it means agreeing on the whole chain
// beneath it.
type recordCheckpoint struct {
	Count int64  `json:"count"`
	Tail  string `json:"tail"`
}

// sealEnvelopeHeader is what a sealed plaintext carries ahead of the database image: the record checkpoint
// this file is named for, plus the ciphertext's own GENERATION (24SPILL-P27, gates/seal-generation).
//
// THE GENERATION IS NOT PART OF recordCheckpoint AND MUST NOT BECOME PART OF IT. checkSealedRecord compares
// the attested checkpoint against the record that arrived with `attested != extent` — a struct comparison —
// and recordExtent answers from the record's two columns and knows nothing about seals. A generation folded
// into that type would make every reopen of a store past its first generation report a record loss, which is
// this package's loudest refusal fired over nothing.
//
// `gen` is omitempty so a header written before this commit and one written after are the same bytes for a
// mission that has no generation yet, and so a v1 header (count+tail only) decodes here with Gen == 0. Zero
// IS the "no generation" value and it is never a legitimate seal's: generations start at 1.
// NoCheckpoint IS SPELLED IN THE NEGATIVE ON PURPOSE, and it is the price of the envelope now carrying two
// independent claims. Before 24SPILL-P27 a Seal with no record mark wrote NO ENVELOPE AT ALL, so "there is a
// header" and "there is a checkpoint" were the same fact. They are not any more: a seal must publish its
// generation even when a wiring fault left it no mark to attest, or the store would carry no generation
// under a commitment that carries one and the NEXT boot would refuse — a wiring fault turned into a brick.
//
// So the header has to be able to say "generation yes, checkpoint no", and it has to say it in a way a v1
// header written by 24SPILL-P25 still reads correctly. A v1 header was only ever written WITH a mark, so
// the absent field must mean "marked", and the field that is absent by default is the one that is false.
type sealEnvelopeHeader struct {
	Count        int64  `json:"count"`
	Tail         string `json:"tail"`
	NoCheckpoint bool   `json:"no_checkpoint,omitempty"`
	Gen          int64  `json:"gen,omitempty"`
}

// sealEnvelopeMagic prefixes a sealed plaintext that carries a checkpoint. It is chosen to be
// unmistakable for a sqlite database image (which begins "SQLite format 3\x00"), because the discrimination
// between the two is what lets a store sealed before this commit still open.
const sealEnvelopeMagic = "SCSEALCHKv1\x00"

// sealHeaderMax bounds the header this reader will believe. The bound is not defence against the attacker —
// only a key-holder can get a byte this far — it is the rule that a length read out of an artefact is never
// a length to allocate on (24COST-P2, gates/bounded-read): the header is a count and a hex hash, a hundred
// bytes or so, and a plausible ceiling costs nothing to state.
const sealHeaderMax = 64 << 10

// encodeSealEnvelope frames (checkpoint ‖ working-DB image) as the plaintext a Seal encrypts.
//
// The header goes FIRST so decoding never depends on knowing the DB image's length, and the DB image is
// carried VERBATIM — Seal writes what it read, and the reopen writes to the working path exactly the bytes
// sqlite handed over. Anything else would make the seal a re-encoder of the mission's database, which is a
// far larger claim than this finding needs.
func encodeSealEnvelope(cp recordCheckpoint, marked bool, gen int64, dbImage []byte) ([]byte, error) {
	head, err := json.Marshal(sealEnvelopeHeader{
		Count: cp.Count, Tail: cp.Tail, NoCheckpoint: !marked, Gen: gen,
	})
	if err != nil {
		return nil, fmt.Errorf("knowledge: seal checkpoint: encode: %w", err)
	}
	if len(head) > sealHeaderMax {
		return nil, fmt.Errorf("knowledge: seal checkpoint: header is %d bytes, over the %d-byte bound",
			len(head), sealHeaderMax)
	}
	out := make([]byte, 0, len(sealEnvelopeMagic)+4+len(head)+len(dbImage))
	out = append(out, sealEnvelopeMagic...)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(head)))
	out = append(out, n[:]...)
	out = append(out, head...)
	out = append(out, dbImage...)
	return out, nil
}

// decodeSealEnvelope splits a decrypted sealed plaintext into its checkpoint and the working-DB image.
//
// `carried` false means there is no RECORD CHECKPOINT in this store. Two shapes reach it: a plaintext with
// no magic (a store sealed by a build from before 24SPILL-P25), and an envelope whose NoCheckpoint is set
// (a seal whose served store had bound no high-water mark — a wiring fault, reported at the Seal). Neither
// is reachable by this finding's attacker; see the file comment, and sealEnvelopeHeader for why the second
// shape had to exist once the header started carrying a generation as well.
//
// A plaintext that DOES carry the magic and is then malformed is an ERROR and never a silent fall-through to
// the headerless reading. That direction is the one that matters: "I could not parse the evidence" read as
// "there is no evidence" is 24SPILL-P24's own conflation — an unreadable artefact answered as an absent one
// — and this file would be repeating it in the same package.
// `gen` is the generation this ciphertext IS, or 0 for a store sealed before 24SPILL-P27. It is returned
// separately from cp for sealEnvelopeHeader's reason: the two are compared against different things, by
// different code, against different artefacts.
func decodeSealEnvelope(pt []byte) (cp recordCheckpoint, gen int64, carried bool, dbImage []byte, err error) {
	if !bytes.HasPrefix(pt, []byte(sealEnvelopeMagic)) {
		return recordCheckpoint{}, 0, false, pt, nil
	}
	rest := pt[len(sealEnvelopeMagic):]
	if len(rest) < 4 {
		return recordCheckpoint{}, 0, false, nil, fmt.Errorf("knowledge: seal checkpoint: the sealed store " +
			"carries a checkpoint header that is truncated before its length")
	}
	n := int(binary.BigEndian.Uint32(rest[:4]))
	rest = rest[4:]
	if n > sealHeaderMax {
		return recordCheckpoint{}, 0, false, nil, fmt.Errorf("knowledge: seal checkpoint: the sealed store's "+
			"checkpoint header claims %d bytes, over the %d-byte bound", n, sealHeaderMax)
	}
	if n > len(rest) {
		return recordCheckpoint{}, 0, false, nil, fmt.Errorf("knowledge: seal checkpoint: the sealed store's "+
			"checkpoint header claims %d bytes and only %d follow it", n, len(rest))
	}
	var head sealEnvelopeHeader
	if err := json.Unmarshal(rest[:n], &head); err != nil {
		return recordCheckpoint{}, 0, false, nil, fmt.Errorf("knowledge: seal checkpoint: the sealed store's "+
			"checkpoint header does not decode: %w", err)
	}
	// A NEGATIVE GENERATION IS AN ERROR AND NOT A ZERO. Zero means "sealed before 24SPILL-P27" and opens the
	// upgrade path; letting a malformed value fall into that reading would be answering "I could not make
	// sense of the evidence" with "there is no evidence", which is 24SPILL-P24's own conflation and the
	// reason the malformed-header branch above is an error rather than a fall-through.
	if head.Gen < 0 {
		return recordCheckpoint{}, 0, false, nil, fmt.Errorf("knowledge: seal generation: the sealed store's "+
			"checkpoint header claims generation %d, and a generation is minted by counting seals from 1",
			head.Gen)
	}
	return recordCheckpoint{Count: head.Count, Tail: head.Tail}, head.Gen, !head.NoCheckpoint, rest[n:], nil
}

// recordLossRefusal is what OpenSealed returns when the record the sealed store came back with is not the
// record the seal attested. It is a function for absentStoreRefusal's reason: the one sentence an operator
// reads on the worst morning of a deployment is written once, next to the reasoning.
//
// IT NAMES THE OPERATOR ACT (gates/seal-checkpoint/CONTRACT.md §6 obligation 2, and 24SPILL-P26's whole
// content: a refusal that names a cause and no act is how a fail-closed becomes a brick, and that has now
// been measured on this product once). The act it names is the one that is HONEST here, which is not
// "recover the record" — nothing recovers it — but "start a new mission at this path", and the two artefacts
// that have to go are the pair the mission is made of.
func recordLossRefusal(sealedPath string, attested, found recordCheckpoint) error {
	return fmt.Errorf("knowledge: sealed store %q REFUSES to open: it was sealed attesting %d record row(s) "+
		"(tail %q) and the store inside it carries %d (tail %q). The mission's authenticated audit trail was "+
		"destroyed on the working scratch BEFORE the seal encrypted it, so the loss is sealed under this "+
		"mission's own key and every artefact at rest is intact and valid (OPEN-FINDINGS 24SPILL-P25).\n"+
		"docs/00 §3: \"a tampered or ABSENT sealed store refuses, never degrades to open\", and \"the only "+
		"wipe is operator-initiated zeroize behind the confirm boundary — no automatic trigger\". Opening "+
		"here would serve a mission that reports never-fired having fired, and no operator could tell \"this "+
		"box never ran\" from \"this box ran and someone destroyed the evidence\".\n"+
		"WHAT THIS MEANS: something that was not this appliance wrote to the mission's working database while "+
		"the mission was live — it needed no mission key, no DEK and no decryption, only write access to the "+
		"RAM scratch. The rows are gone and this refusal does not recover them; what it recovers is the TRUTH "+
		"that they existed.\n"+
		"RECOVERY: this is the state docs/02 L5.6's recovery shell exists for (Repair / Restart / Zeroize, "+
		"always alive, no terminal). L5.6 is Track B and not built, so today the route is an operator action "+
		"at the box: to start a NEW mission at this path, remove %q and remove %q — the two artefacts are the "+
		"mission, and the box will provision cleanly once neither is there.",
		sealedPath, attested.Count, short(attested.Tail), found.Count, short(found.Tail),
		sealedPath, commitmentPathFor(sealedPath))
}
