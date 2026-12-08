package knowledge

// THE CORPUS ATTESTATION — the evidence that the corpus a box CITES is the corpus it INGESTED.
//
// OPEN-FINDINGS 24SPILL-P28 (MED), gated by gates/seal-corpus. THE DEFECT, measured by the prover (pass 97
// §2) and reproduced by G-COR-a/G-COR-b with two processes and stock /usr/bin/sqlite3 — no Go, no mission
// key, no DEK, no decryption, one UPDATE:
//
//	BASELINE corpus text: THE ORIGINAL GROUND TRUTH: the valve rating is 300 psi.
//	ATTACK:               one UPDATE on the live RAM scratch, from another process
//	POST-BOOT:            openErr=<nil>  rows=3  verifyErr=<nil>      (a NORMAL seal, a NORMAL reopen)
//	POST-BOOT corpus:     TAMPERED GROUND TRUTH: the valve rating is 3000 psi.
//
// ⭐ AN ATTESTATION OF THE RECORD IS NOT AN ATTESTATION OF THE GROUND TRUTH THE RECORD POINTS AT.
// 24SPILL-P25's checkpoint agrees perfectly throughout and 24SPILL-P27's generation agrees perfectly, because
// neither of them is about corpus_chunk. The box cites a document for a figure that document never contained
// and every integrity mechanism at rest reports clean — docs/00 §2's grounding claim failing with no symptom.
//
// ═══ WHERE THE ATTESTED VALUE COMES FROM, WHICH IS THE WHOLE UNIT ═══
//
// gates/seal-corpus/CONTRACT.md §3.1 freezes ONE thing about the fix's shape: THE ATTESTED VALUE MUST NOT BE
// READ OUT OF THE WORKING DATABASE AT THE MOMENT OF SEALING. At that moment the attacker's UPDATE is already
// on the scratch, so a digest taken there attests the tamper, agrees at every reopen, and the fix is a
// comment. That is seal_checkpoint.go's own law one table over:
// ⭐ A CHECKPOINT DERIVED FROM THE ATTACKER'S OWN ARTEFACT IS NOT A CHECKPOINT.
//
// The contract's §1 states the obstacle this unit exists for: "the record's high-water mark is maintained by
// an in-process writer (Append) and the corpus's is maintained by nobody", because ingestion is a SEPARATE
// PROGRAM by design (docs/02 L2.4, G2.2b — the serving process never gains an in-process corpus write path).
//
// THAT IS TRUE OF THE CORPUS'S CONTENT AND FALSE OF ITS CUSTODY, and the distinction is the fix.
// SealedStore.ReopenCorpus is the product's own and only corpus-promotion route — measured, its one
// production caller is cmd/scd/main.go:420 — and it runs IN THIS PROCESS. The corpus does have an in-process
// writer; it writes the whole table at once rather than a row at a time. So the mark is maintained exactly
// the way Store.mark is:
//
//   - ADVANCED at the PROMOTION, from the rows ReopenCorpus has just installed, before the mission serves
//     them and long before any Seal;
//   - ADOPTED at the OPEN, from the value the seal attested, and only once that value has been compared
//     against the corpus that actually arrived — never believed straight off the working DB;
//   - ATTESTED at Seal FROM MEMORY, which is the one state on this box a writer holding a path on the
//     mission's RAM scratch cannot reach.
//
// ⚠️ WHAT THAT DOES NOT CLOSE, STATED HERE BECAUSE CONTRACT.md §5's last bullet ASKS FOR IT IN WRITING.
// ReopenCorpus writes the staged image onto the scratch and reads the rows back from it to compute the mark,
// so a writer who can reach the scratch INSIDE THE PROMOTION WINDOW gets their content attested. It is not
// closable by moving the read: the only value comparable at a later reopen is a row-level digest, and rows
// come from a file. What the fix converts is a leisurely write at any time before the seal into a race in a
// millisecond-wide window during a promotion. Recorded as H-b68-1 rather than left to be discovered.
//
// ═══ WHY IT RIDES IN ITS OWN FRAME INSIDE THE SEALED PLAINTEXT ═══
//
// Same place as the record checkpoint, for seal_checkpoint.go's three measured reasons (it cannot be deleted;
// it adds no artefact to the run directory; docs/01 §7 — at rest the store is ONE FILE), and in a frame of its
// own rather than as two more fields on sealEnvelopeHeader:
//
//	SCSEALCHKv1 ‖ len ‖ record header ‖ [ SCCORPUSv1 ‖ len ‖ corpus header ‖ database image ]
//
// NESTED INSIDE THE RECORD'S FRAME, NEVER OUTSIDE IT. Outside, decodeSealEnvelope's magic check fails, the
// whole thing is read as a bare database image and the RECORD checkpoint is silently lost — a fix for one
// half of the seal's evidence that destroys the other half.
//
// A plaintext whose database image does not begin with this magic carries NO corpus attestation, and that is
// the upgrade path (CONTRACT.md §6 obligation 2): a store sealed by a build from before this commit must
// still open. Producing that state requires producing valid GCM ciphertext, which requires the mission key,
// which is the one thing this finding's attacker is defined not to have. AND "NO ATTESTATION" IS NEVER READ
// AS "ATTESTED EMPTY" — that conflation is the one 24SPILL-P24 already paid for. What is adopted then is the
// corpus's own extent, the honest starting claim and the same one a genuine first provision makes.
//
// A frame that DOES carry the magic and is then malformed is an ERROR and never a silent fall-through to the
// unframed reading, for decodeSealEnvelope's own recorded reason: "I could not parse the evidence" read as
// "there is no evidence" is 24SPILL-P24's conflation, and this file would be repeating it in the same package.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
)

// corpusCheckpoint is what a seal attests about the ground truth it is encrypting: how many chunks the
// corpus had, and a digest over what was in them.
//
// BOTH, AND NEITHER IS DECORATION. CONTRACT.md §2 P2 is explicit that they catch different attacks: an
// attestation of the row COUNT catches G-COR-b's DELETE and not G-COR-a's edit, and an attestation of a
// chunk's TEXT catches G-COR-a's edit and not G-COR-b's DELETE. A digest over every row catches both — the
// count is carried beside it because it is the half an OPERATOR can act on ("it was sealed with three and
// carries two" is a sentence about their box; a hex string is not), and because a refusal that can only say
// "something changed" is a refusal that cannot be triaged.
//
// It is compared as a STRUCT, exactly as checkSealedRecord compares `attested != extent`, so a fix that
// silently stopped maintaining one of the two halves would not be papered over by the other agreeing.
type corpusCheckpoint struct {
	Count  int64  `json:"count"`
	Digest string `json:"digest"`
}

// corpusEnvelopeHeader is what the corpus frame carries ahead of the database image.
//
// MARKED IS SPELLED IN THE POSITIVE, WHICH IS THE OPPOSITE OF sealEnvelopeHeader.NoCheckpoint, AND THE
// REASON IS THE SAME REASON. That field is negative because a v1 record header was only ever written WITH a
// mark, so for it the absent value must mean "marked". No header of any version has ever carried a corpus
// attestation, so here the absent value must mean "NOT attested" — and a decoder that read a v1 or v2
// plaintext as "attested, count 0, digest empty" would be manufacturing a disagreement with every existing
// mission's corpus and bricking it. The field that is absent by default is, in both cases, the one that is
// false; the two spellings are the same rule applied to two different histories.
type corpusEnvelopeHeader struct {
	Marked bool   `json:"marked"`
	Count  int64  `json:"count,omitempty"`
	Digest string `json:"digest,omitempty"`
}

// corpusEnvelopeMagic prefixes a database image that carries a corpus attestation. Chosen to be
// unmistakable for a sqlite database image (which begins "SQLite format 3\x00") for sealEnvelopeMagic's
// reason: the discrimination between the two is what lets a store sealed before this commit still open.
const corpusEnvelopeMagic = "SCCORPUSv1\x00"

// corpusHeaderMax bounds the header this reader will believe. Not defence against the attacker — only a
// key-holder can get a byte this far — but the rule that a length read out of an artefact is never a length
// to allocate on (24COST-P2, gates/bounded-read). The header is a count and a hex digest.
const corpusHeaderMax = 64 << 10

// encodeCorpusEnvelope frames (corpus attestation ‖ database image) as the image the record's own envelope
// then carries. The header goes FIRST so decoding never depends on knowing the image's length, and the image
// is carried VERBATIM — Seal writes what it read.
func encodeCorpusEnvelope(cm corpusCheckpoint, marked bool, dbImage []byte) ([]byte, error) {
	head, err := json.Marshal(corpusEnvelopeHeader{Marked: marked, Count: cm.Count, Digest: cm.Digest})
	if err != nil {
		return nil, fmt.Errorf("knowledge: corpus attestation: encode: %w", err)
	}
	if len(head) > corpusHeaderMax {
		return nil, fmt.Errorf("knowledge: corpus attestation: header is %d bytes, over the %d-byte bound",
			len(head), corpusHeaderMax)
	}
	out := make([]byte, 0, len(corpusEnvelopeMagic)+4+len(head)+len(dbImage))
	out = append(out, corpusEnvelopeMagic...)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(head)))
	out = append(out, n[:]...)
	out = append(out, head...)
	out = append(out, dbImage...)
	return out, nil
}

// decodeCorpusEnvelope splits the record envelope's database image into its corpus attestation and the
// database image sqlite will open.
//
// `carried` false means there is no corpus attestation in this store: an image with no magic (sealed by a
// build from before this commit), or a frame whose Marked is false (a seal whose served store had bound no
// corpus mark — a wiring fault, reported at the Seal). See the file comment for why neither is reachable by
// this finding's attacker and why bricking the first would be the over-correction
// gates/seal-absence/CONTRACT.md §2 P2 exists to refuse.
func decodeCorpusEnvelope(pt []byte) (cm corpusCheckpoint, carried bool, dbImage []byte, err error) {
	if !bytes.HasPrefix(pt, []byte(corpusEnvelopeMagic)) {
		return corpusCheckpoint{}, false, pt, nil
	}
	rest := pt[len(corpusEnvelopeMagic):]
	if len(rest) < 4 {
		return corpusCheckpoint{}, false, nil, fmt.Errorf("knowledge: corpus attestation: the sealed store " +
			"carries a corpus header that is truncated before its length")
	}
	n := int(binary.BigEndian.Uint32(rest[:4]))
	rest = rest[4:]
	if n > corpusHeaderMax {
		return corpusCheckpoint{}, false, nil, fmt.Errorf("knowledge: corpus attestation: the sealed store's "+
			"corpus header claims %d bytes, over the %d-byte bound", n, corpusHeaderMax)
	}
	if n > len(rest) {
		return corpusCheckpoint{}, false, nil, fmt.Errorf("knowledge: corpus attestation: the sealed store's "+
			"corpus header claims %d bytes and only %d follow it", n, len(rest))
	}
	var head corpusEnvelopeHeader
	if uerr := json.Unmarshal(rest[:n], &head); uerr != nil {
		return corpusCheckpoint{}, false, nil, fmt.Errorf("knowledge: corpus attestation: the sealed store's "+
			"corpus header does not decode: %w", uerr)
	}
	// A NEGATIVE COUNT IS AN ERROR AND NOT A ZERO, for decodeSealEnvelope's reason about a negative
	// generation: letting a malformed value fall into a legitimate reading answers "I could not make sense of
	// the evidence" with "there is no evidence".
	if head.Count < 0 {
		return corpusCheckpoint{}, false, nil, fmt.Errorf("knowledge: corpus attestation: the sealed store's "+
			"corpus header claims %d chunks, and a corpus has a non-negative number of them", head.Count)
	}
	return corpusCheckpoint{Count: head.Count, Digest: head.Digest}, head.Marked, rest[n:], nil
}

// bindCorpusMark registers the served store's corpus mark reader, which is what Seal attests (24SPILL-P28).
// Separate from bindRecordMark for that function's own reason: the two are different claims about different
// tables maintained by different writers, and folding them into one call would make forgetting the second
// invisible at the call site.
func (s *SealedDB) bindCorpusMark(mark func() (corpusCheckpoint, bool)) { s.corpusMark = mark }

// sealedCorpusCheckpoint reports what the store this SealedDB was opened from attested about its corpus, and
// whether it attested anything at all.
func (s *SealedDB) sealedCorpusCheckpoint() (corpusCheckpoint, bool) {
	return s.corpusCheckpoint, s.corpusCarried
}

// corpusMark returns the attestation this PROCESS holds for the corpus, and whether it holds one at all. It
// is what Seal attests, and it is never re-derived from the working DB at that moment (§3.1).
func (s *Store) corpusMark() (corpusCheckpoint, bool) {
	s.corpusMu.Lock()
	defer s.corpusMu.Unlock()
	return s.corpusCP, s.corpusKnown
}

// adoptCorpusMark installs the attestation this store continues from. Two callers, and both of them install
// a value that has been ESTABLISHED rather than merely found:
//
//   - checkSealedCorpus, AFTER the sealed attestation has been compared against the corpus that actually
//     arrived — so what is adopted is a value that has been CHECKED;
//   - ReopenCorpus, from the rows the PROMOTION has just installed — the corpus's one in-process writer,
//     which is the analogue of Append advancing Store.mark.
func (s *Store) adoptCorpusMark(cm corpusCheckpoint) {
	s.corpusMu.Lock()
	defer s.corpusMu.Unlock()
	s.corpusCP, s.corpusKnown = cm, true
}

// corpusExtent is THE CORPUS'S OWN ANSWER to the question the mark answers from memory: how many chunks are
// in this store right now, and what is in them. It is the UNTRUSTED half of the comparison — the half a
// writer on the mission's scratch controls — and it exists so that the two can be put side by side.
//
// IT COVERS corpus_chunk_source AS WELL AS corpus_chunk, and that is deliberately more than the arms ask
// for. CONTRACT.md §5 names the locator table as a residual it does not gate: "a fix that covers the chunk
// table and not its locator table would pass here and mis-cite". The per-source spans ARE the other half of
// a citation (docs/02 L2.4 invariant (h)) and the same attack reaches them, so a fix that attested the text
// and not the place it is claimed to sit would leave the box citing the right sentence at the wrong offset
// in the right document. One query closes it.
//
// THE ROWID IS PART OF THE DIGEST because Retrieve's lexical arm joins corpus_fts to corpus_chunk ON
// c.rowid = f.rowid: a writer who left every column alone and permuted the rowids would have re-pointed the
// index at different chunks without changing one byte of any chunk's content.
//
// ⚠️ EVERY CELL LANDS IN A `string`, AND THAT IS THE CLASS RULE AND NOT A CONVENIENCE. A scan destination
// that receives a stored cell must be of a type the exam has MEASURED clean against this driver
// (gates/scan-destination, 24SPILL-P8 as corrected by REVIEW r58); the locator columns are declared INTEGER,
// SQLite's declared types are affinities and not constraints, so the cell that arrives is whatever ingestion
// wrote, and an integer destination composes it verbatim into a Scan error that cmd/scd logs whole onto
// durable storage outside the seal. `string` is on the side G-CELL-b measures clean every run.
//
// ⚠️ AND THE DESTINATIONS ARE SPELLED OUT ONE PER COLUMN RATHER THAN BUILT AS A []any. That is not style:
// this function was first written with a shared `rows.Scan(dest...)` helper over both tables, and G-CELL-b
// reported it **INCONCLUSIVE — "the census can find no SQL literal before it in this function, so it cannot
// tell which of these destinations receive stored cells"**, which that gate hard-stops on rather than
// clearing. It was right to. ⭐ A CENSUS CANNOT CLEAR WHAT IT CANNOT RESOLVE, and a helper that is generic
// over its columns is a helper that takes every one of its destinations out of the exam's sight — the
// cheapest possible way to make this whole class of finding invisible again. The duplication is the price of
// remaining measurable.
//
// A NULL CELL IS AN ERROR HERE AND THE ERROR IS A REFUSAL. Every column read below is NOT NULL in the
// schema, so a NULL is a store somebody rebuilt; `*string` refuses it, corpusExtent returns the failure and
// checkSealedCorpus turns it into "the corpus could not be measured", which is the fail-closed direction —
// "I could not establish it" is never "nothing was changed".
// ⭐ AND ITS FAILURES DO NOT SPEAK FOR THE DATABASE ENGINE (24SPILL-P38 (P-f), gates/seal-readback §2 P4).
// This is the SECOND SEAM the finding names and it was found by measurement, not by inspection: over two
// bytes on a corpus_chunk leaf the boot refuses HERE — the working store opened perfectly, so
// unopenableSealedMission is never reached — and checkSealedCorpus's %w carried "database disk image is
// malformed (11)" verbatim into the sentence an operator reads on the worst morning of a deployment.
// Withheld at this return and not at the two composers above it, because both of them wrap this one.
func (s *Store) corpusExtent(ctx context.Context) (corpusCheckpoint, error) {
	h := sha256.New()
	count, err := s.digestChunkTable(ctx, h)
	if err != nil {
		return corpusCheckpoint{}, withheldEngineWords(roleCorpus, err)
	}
	if serr := s.digestSourceTable(ctx, h); serr != nil {
		return corpusCheckpoint{}, withheldEngineWords(roleCorpus, serr)
	}
	// corpus_parent (parent-child chunking arc, Step 2): the veto now entails against THIS text, not only
	// against corpus_chunk.text, so an attested corpus's digest has to cover it or a tampered/corrupted
	// parent section could change what a citation backs without moving the digest at all. digestChunkTable
	// covers parent_id (WHICH section a chunk references); this covers what that section's bytes ARE.
	if serr := s.digestParentTable(ctx, h); serr != nil {
		return corpusCheckpoint{}, withheldEngineWords(roleCorpus, serr)
	}
	return corpusCheckpoint{Count: count, Digest: hex.EncodeToString(h.Sum(nil))}, nil
}

// digestChunkTable folds corpus_chunk into the running digest and returns how many chunks there were.
//
// THE COUNT IS THE ROWS THIS LOOP WALKED, NOT A `SELECT COUNT(*)`. Two reasons and neither is economy: a
// separate count is a second question about a table that could answer the two differently, and — measured —
// the int64 that count landed in was a destination on the CORPUS READ PATH that G-CELL-a failed on. Counting
// what was actually digested removes the destination instead of arguing that sqlite computed it.
//
// The ordering is BY THE PRIMARY KEY, so the digest is a property of the corpus's contents and not of the
// order sqlite happened to return them in. An unordered scan would make an honest corpus disagree with
// itself between two boots, which is G-COR-c's failure and a brick.
func (s *Store) digestChunkTable(ctx context.Context, h hash.Hash) (int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT rowid, id, doc_id, text, provenance, injection_tag,
		        loc_start, loc_end, loc_page, parent_id, ingest_id, ingest_time
		   FROM corpus_chunk ORDER BY id`)
	if err != nil {
		return 0, fmt.Errorf("corpus extent: reading the corpus: %w", err)
	}
	defer func() { _ = rows.Close() }()

	digestField(h, 'T', "corpus_chunk")
	var count int64
	for rows.Next() {
		var rowID, id, docID, text, provenance, injectionTag string
		var locStart, locEnd, locPage, parentID, ingestID, ingestTime string
		if serr := rows.Scan(&rowID, &id, &docID, &text, &provenance, &injectionTag,
			&locStart, &locEnd, &locPage, &parentID, &ingestID, &ingestTime); serr != nil {
			// THE CELL IS NOT COMPOSED IN HERE. Every destination above is a string, so database/sql has
			// nothing to render; what this adds is the operation, which is product-fixed text.
			return 0, fmt.Errorf("corpus extent: reading a corpus chunk: %w", serr)
		}
		digestField(h, 'R', "")
		digestField(h, 'S', rowID)
		digestField(h, 'S', id)
		digestField(h, 'S', docID)
		digestField(h, 'S', text)
		digestField(h, 'S', provenance)
		digestField(h, 'S', injectionTag)
		digestField(h, 'S', locStart)
		digestField(h, 'S', locEnd)
		digestField(h, 'S', locPage)
		// WHICH enclosing section this chunk references (parent-child chunking arc, Step 2) — digestParentTable
		// (called separately, corpusExtent) covers what that section's bytes ARE; this covers which one a
		// tampered corpus_chunk row could be repointed at.
		digestField(h, 'S', parentID)
		digestField(h, 'S', ingestID)
		digestField(h, 'S', ingestTime)
		count++
	}
	if rerr := rows.Err(); rerr != nil {
		return 0, fmt.Errorf("corpus extent: reading the corpus: %w", rerr)
	}
	digestField(h, 'E', "corpus_chunk")
	return count, nil
}

// digestParentTable folds corpus_parent — the enclosing sections the veto entails against (parent-child
// chunking arc, Step 2) — into the running digest, same shape as digestChunkTable: ordered by primary key,
// every destination a string (gates/scan-destination), one field boundary per column so the census can
// resolve each one to the SQL literal that produced it.
func (s *Store) digestParentTable(ctx context.Context, h hash.Hash) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT rowid, id, text, loc_start, loc_end FROM corpus_parent ORDER BY id`)
	if err != nil {
		return fmt.Errorf("corpus extent: reading the parent sections: %w", err)
	}
	defer func() { _ = rows.Close() }()

	digestField(h, 'T', "corpus_parent")
	for rows.Next() {
		var rowID, id, text, locStart, locEnd string
		if serr := rows.Scan(&rowID, &id, &text, &locStart, &locEnd); serr != nil {
			return fmt.Errorf("corpus extent: reading a parent section: %w", serr)
		}
		digestField(h, 'R', "")
		digestField(h, 'S', rowID)
		digestField(h, 'S', id)
		digestField(h, 'S', text)
		digestField(h, 'S', locStart)
		digestField(h, 'S', locEnd)
	}
	if rerr := rows.Err(); rerr != nil {
		return fmt.Errorf("corpus extent: reading the parent sections: %w", rerr)
	}
	digestField(h, 'E', "corpus_parent")
	return nil
}

// digestSourceTable folds corpus_chunk_source — the per-source locators, docs/02 L2.4 invariant (h) — into
// the running digest. See corpusExtent for why this table is covered at all and why its destinations are
// written out one per column.
func (s *Store) digestSourceTable(ctx context.Context, h hash.Hash) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT chunk_id, seq, doc_id, loc_start, loc_end, loc_page
		   FROM corpus_chunk_source ORDER BY chunk_id, seq`)
	if err != nil {
		return fmt.Errorf("corpus extent: reading the per-source locators: %w", err)
	}
	defer func() { _ = rows.Close() }()

	digestField(h, 'T', "corpus_chunk_source")
	for rows.Next() {
		var chunkID, seq, docID, locStart, locEnd, locPage string
		if serr := rows.Scan(&chunkID, &seq, &docID, &locStart, &locEnd, &locPage); serr != nil {
			return fmt.Errorf("corpus extent: reading a per-source locator: %w", serr)
		}
		digestField(h, 'R', "")
		digestField(h, 'S', chunkID)
		digestField(h, 'S', seq)
		digestField(h, 'S', docID)
		digestField(h, 'S', locStart)
		digestField(h, 'S', locEnd)
		digestField(h, 'S', locPage)
	}
	if rerr := rows.Err(); rerr != nil {
		return fmt.Errorf("corpus extent: reading the per-source locators: %w", rerr)
	}
	digestField(h, 'E', "corpus_chunk_source")
	return nil
}

// digestField folds one tagged, LENGTH-PREFIXED field into the digest.
//
// The length prefix is what makes the digest a statement about the corpus rather than about its
// concatenation: without it "ab"+"c" and "a"+"bc" hash identically, and the fields are chosen by whoever
// wrote the corpus. The row and table delimiters are there for the same reason one level up — a chunk moved
// between two documents must not be able to produce the bytes of the corpus it came from.
func digestField(h hash.Hash, tag byte, s string) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(s)))
	_, _ = h.Write([]byte{tag})
	_, _ = h.Write(n[:])
	_, _ = h.Write([]byte(s))
}

// checkSealedMission is the one call OpenSealed makes to put everything the seal ATTESTED beside what the
// store it decrypted into actually CARRIES.
//
// IT EXISTS SO THAT THE CORPUS CHECK ADDS NO EXIT TO OpenSealed. gates/bounded-read's g-br-c and g-br-g each
// self-check an EXACT COUNT of that function's teardown idiom (three `derr := detachOnFailure()`, two once
// g-br-g removes one), so a refusal spelled as a sixth exit would ROT TWO FROZEN MUTANTS — the collision
// 24SPILL-P25's fifth exit already had to be written around, and whose two ROTTED reports sealed_open.go's
// own comment records. The corpus check rides the exit the record check already has, which is also the
// honest shape: both are the same question about two halves of one mission.
//
// THE RECORD IS ASKED FIRST, and the order is not arbitrary. A store whose record was destroyed under the
// seal is a mission whose audit trail is gone; a store whose corpus was rewritten is a mission whose ground
// truth is wrong. Both refuse, and when both are true the operator should be told about the irrecoverable
// one.
// THE INDEX IS ASKED LAST, AND THE ORDER IS THE WHOLE REASON IT MAY REPAIR RATHER THAN REFUSE (24SPILL-P30,
// gates/corpus-index/CONTRACT.md §3.1). takeCorpusIndexCustody rebuilds the citing path's search index FROM
// corpus_chunk, so it may not run until checkSealedCorpus has put corpus_chunk beside the seal's own
// attestation of it and refused on any disagreement. Rebuilding an index from an UNCHECKED content table
// would launder a tamper into the one structure a grounded answer resolves through — the attacker's corpus,
// re-indexed by the appliance, and now findable.
func checkSealedMission(ctx context.Context, sealedPath string, sdb *SealedDB, st *Store) error {
	// ⭐ THE INVENTORY IS ASKED FIRST, AND THE ORDER IS THE WHOLE OF 24SPILL-P32 (gates/corpus-inventory).
	// Everything below this line reads THROUGH the objects this store declares — the record walk, the corpus
	// digest, and every question the index custody asks — and a covering index somebody else added over
	// corpus_chunk is available to any query whose columns it covers, INCLUDING the digest that is supposed
	// to notice. A check answered out of an object this appliance never defined is a check the attacker
	// answered. It costs one scan of sqlite_schema against a constant, so it is O(schema) and adds no exit.
	if err := st.takeCorpusInventoryCustody(ctx, corpusIndexSeamOpen); err != nil {
		return fmt.Errorf("knowledge: sealed store %q: %w", sealedPath, err)
	}
	if err := checkSealedRecord(ctx, sealedPath, sdb, st); err != nil {
		return err
	}
	if err := checkSealedCorpus(ctx, sealedPath, sdb, st); err != nil {
		return err
	}
	if err := st.takeCorpusIndexCustody(ctx, corpusIndexSeamOpen); err != nil {
		return fmt.Errorf("knowledge: sealed store %q: %w", sealedPath, err)
	}
	return nil
}

// checkSealedCorpus compares what the sealed store ATTESTED about its corpus against the corpus it decrypted
// into, and REFUSES on any disagreement (OPEN-FINDINGS 24SPILL-P28, gates/seal-corpus/CONTRACT.md §2 P1/P2).
//
// WHICH OF P1'S TWO OUTCOMES THIS IS, AND WHY (CONTRACT.md §6 obligation 3). P1 admits either a refusal or a
// served corpus that reports the loss. This REFUSES, for checkSealedRecord's own two recorded reasons and
// they hold here unchanged. First, docs/00 §3: "a tampered or ABSENT sealed store refuses, never degrades to
// open" — a corpus rewritten under the seal is the tampered case, one table in. Second, the DELIVERY:
// ⭐ A VERDICT COMPUTED IS NOT A VERDICT PUBLISHED. A refusal from here stops the boot serving and
// gates/seal-absence G-ABS-d already drives exactly that end to end against the shipped binary; "the served
// corpus reports the loss" would have to reach the surface that CITES (§3.5) through recordFault, the audit
// surfaces and the three verbs, and REVIEW-r63 H-r63-1 records that no arm in this exam covers that
// publication. Choosing the branch whose delivery is already gated is choosing the one this exam can hold —
// and 24REC-P4 and 24OPLOG-P1 are both a verdict computed and never delivered, in this same family.
//
// A STORE CARRYING NO ATTESTATION IS NOT A DISAGREEMENT (CONTRACT.md §6 obligation 2). It is a store sealed
// by a build from before this commit; what is adopted is the corpus's own extent, the honest starting claim
// and the same one a genuine first provision makes. "No attestation" is never read as "attested empty" —
// that conflation is 24SPILL-P24's, already paid for once in this package.
func checkSealedCorpus(ctx context.Context, sealedPath string, sdb *SealedDB, st *Store) error {
	found, err := st.corpusExtent(ctx)
	if err != nil {
		return fmt.Errorf("knowledge: sealed store %q: the corpus it carries could not be measured, so the "+
			"attestation the seal made about it cannot be checked against it, and \"I could not establish it\" "+
			"is never \"nothing was changed\" (24SPILL-P28): %w", sealedPath, err)
	}
	attested, carried := sdb.sealedCorpusCheckpoint()
	if carried && attested != found {
		return corpusLossRefusal(sealedPath, attested, found)
	}
	// The attestation this mission continues from is the CHECKED value: what the seal attested when there is
	// one, and the corpus's own extent when there is not. A promotion advances it from here and the next Seal
	// attests it, so the chain of custody across a mission's seal cycles is unbroken and every link was
	// compared.
	if carried {
		st.adoptCorpusMark(attested)
	} else {
		st.adoptCorpusMark(found)
	}
	return nil
}

// corpusLossRefusal is what OpenSealed returns when the corpus the sealed store came back with is not the
// corpus the seal attested. A function for recordLossRefusal's reason: the one sentence an operator reads on
// the worst morning of a deployment is written once, next to the reasoning.
//
// IT NAMES THE OPERATOR ACT (24SPILL-P26's whole content: a refusal that names a cause and no act is how a
// fail-closed becomes a brick, and that has been measured on this product once).
//
// ⚠️ THE ACT IT NAMES IS THE HONEST ONE AVAILABLE TODAY AND IT IS NOT THE RIGHT ONE, AND SAYING SO IS THE
// POINT. A corpus is REPLACEABLE by design — ingestion is a separate program and a re-provision is a routine
// act — while the record inside this same ciphertext is not. The act below throws the intact record away to
// repair the replaceable half. The right act is "re-provision the corpus and keep the record", which is
// gates/seal-repair's shape one table over and does not exist at HEAD (docs/02 L5.6's recovery shell is
// Track B). Handed back as H-b68-2 rather than papered over with a route the product has not got.
func corpusLossRefusal(sealedPath string, attested, found corpusCheckpoint) error {
	return fmt.Errorf("knowledge: sealed store %q REFUSES to open: it was sealed attesting %d corpus chunk(s) "+
		"(digest %s) and the store inside it carries %d (digest %s). The mission's ground truth was changed on "+
		"the working scratch BEFORE the seal encrypted it, so the change is sealed under this mission's own key "+
		"and every artefact at rest is intact and valid (OPEN-FINDINGS 24SPILL-P28).\n"+
		"docs/00 §2 is \"grounded in the onboard corpus, cited to the source\", and docs/00 §3: \"a tampered or "+
		"ABSENT sealed store refuses, never degrades to open\". Opening here would let this box cite a document "+
		"for a sentence that document never contained, with provenance, while the record checkpoint "+
		"(24SPILL-P25) and the mission generation (24SPILL-P27) both agree perfectly — because neither of them "+
		"is about the corpus.\n"+
		"WHAT THIS MEANS: something that was not this appliance wrote to the mission's working database while "+
		"the mission was live — it needed no mission key, no DEK and no decryption, only write access to the "+
		"RAM scratch. This refusal does not recover the corpus that was ingested; what it recovers is the fact "+
		"that what is in there now is not it.\n"+
		"RECOVERY: this is the state docs/02 L5.6's recovery shell exists for (Repair / Restart / Zeroize, "+
		"always alive, no terminal). L5.6 is Track B and not built, so today the route is an operator action at "+
		"the box: to start a NEW mission at this path and provision its corpus again, remove %q and remove %q — "+
		"the two artefacts are the mission, and the box will provision cleanly once neither is there. That act "+
		"also discards this mission's RECORD, which was not what was damaged; a route that re-provisions the "+
		"corpus and keeps the record is what this appliance owes an operator here and does not yet have.",
		sealedPath, attested.Count, short(attested.Digest), found.Count, short(found.Digest),
		sealedPath, commitmentPathFor(sealedPath))
}
