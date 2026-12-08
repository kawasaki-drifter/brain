package knowledge

// BUILDER'S OWN TESTS for the corpus attestation (OPEN-FINDINGS 24SPILL-P28). They do not count — gates/
// decides done and gates/seal-corpus's four arms are what say this round is finished. They exist for the
// things those arms cannot reach, each of which would brick a real box if it were wrong:
//
//   - THE UPGRADE PATH. CONTRACT.md §6 obligation 2 asks in writing what happens to a mission sealed BEFORE
//     this fix. A pre-24SPILL-P28 ciphertext can be BUILT at this layer and can no longer be produced by the
//     product at all, so it is DRIVEN here rather than argued in a REPORT. seal_generation_test.go's own
//     reason, one artefact along.
//   - THE FRAME'S FAILURE MODES. A corpus frame that is present and malformed must be an ERROR and never a
//     silent fall-through to "there is no attestation" — 24SPILL-P24's conflation, which this package has
//     already paid for once. No arm can produce that state without the mission key.
//   - THE DIGEST'S REACH. G-COR-a and G-COR-b attack corpus_chunk. The digest also covers
//     corpus_chunk_source, which CONTRACT.md §5 names as an ungated residual, and the rowid the FTS index
//     joins on. A claim about coverage nothing drives is a comment.
//
// They work at the OpenSealedDB / Store layer, for seal_checkpoint_test.go's reason: that is where the
// sealed artefact is composed, so a legacy store can be built by hand.

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// corpusFixture opens a store at `path` and writes `n` chunks into it THE WAY INGESTION DOES — through a
// second connection to the file, never through a Store method, because there is no such method and G2.2b is
// the gate that keeps it that way.
func corpusFixture(t *testing.T, path string, n int, text func(i int) string) {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatalf("fixture: open the corpus store: %v", err)
	}
	if cerr := st.Close(); cerr != nil {
		t.Fatalf("fixture: close after schema: %v", cerr)
	}
	db, oerr := sql.Open("sqlite", "file:"+path)
	if oerr != nil {
		t.Fatalf("fixture: raw open: %v", oerr)
	}
	defer func() { _ = db.Close() }()
	for i := 0; i < n; i++ {
		if _, ierr := db.Exec(
			`INSERT INTO corpus_chunk (id, doc_id, text, retrieval_text, provenance, loc_start, loc_end, ingest_id, ingest_time)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"c"+string(rune('a'+i)), "d.pdf", text(i), text(i), "d.pdf#p1", 0, len(text(i)), "ing", "2026-08-09T00:00:00Z",
		); ierr != nil {
			t.Fatalf("fixture: insert chunk %d: %v", i, ierr)
		}
	}
}

// extentOf is corpusExtent over a freshly-opened store at `path`.
func extentOf(t *testing.T, path string) corpusCheckpoint {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatalf("fixture: open %s: %v", path, err)
	}
	defer func() { _ = st.Close() }()
	return corpusExtentOf(t, st)
}

// TestAMissionSealedBeforeThisFixStillOpens — CONTRACT.md §6 obligation 2, DRIVEN.
//
// A store carrying no corpus attestation must open, and what it adopts must be the corpus's OWN extent — not
// an empty one. The distinction is the whole of it: "no attestation" read as "attested empty" would make
// every existing mission disagree with itself on its first boot under this build and refuse, which is the
// over-correction gates/seal-absence/CONTRACT.md §2 P2 exists to name. It is also 24SPILL-P24's conflation,
// which this package has paid for once already.
//
// AND THE FIRST SEAL AFTER THE UPGRADE MUST ATTEST, so the box is protected from the next boot on rather
// than after some later event nobody schedules.
func TestAMissionSealedBeforeThisFixStillOpens(t *testing.T) {
	dir := t.TempDir()
	key := testKey(t, 40)
	sealed := filepath.Join(dir, "store.db")

	// A LEGACY CIPHERTEXT: a record envelope wrapped straight round a database image, with no corpus frame
	// between them. That is exactly what encodeSealEnvelope produced before this commit, and the product can
	// no longer make one.
	work := filepath.Join(t.TempDir(), "legacy.db")
	corpusFixture(t, work, 3, func(i int) string { return "the valve rating is " + string(rune('0'+i)) + "00 psi" })
	img, rerr := os.ReadFile(work)
	if rerr != nil {
		t.Fatalf("fixture: read the legacy image: %v", rerr)
	}
	pt, eerr := encodeSealEnvelope(recordCheckpoint{}, false, 1, img)
	if eerr != nil {
		t.Fatalf("fixture: encode the legacy envelope: %v", eerr)
	}
	ct, cerr := Encrypt(key, pt)
	if cerr != nil {
		t.Fatalf("fixture: encrypt: %v", cerr)
	}
	mustWrite(t, sealed, ct)
	if perr := publishSealCommitment(sealed, key, 1); perr != nil {
		t.Fatalf("fixture: publish the commitment: %v", perr)
	}

	sdb, oerr := openAt(t, dir, sealed, key)
	if oerr != nil {
		t.Fatalf("a mission sealed before 24SPILL-P28 does not open: %v\n"+
			"Bricking every existing mission to close a detection gap is the over-correction, not the fix.", oerr)
	}
	if _, carried := sdb.sealedCorpusCheckpoint(); carried {
		t.Fatalf("a legacy ciphertext was read as CARRYING an attestation — an image with no corpus magic " +
			"must decode as no attestation at all, not as an attestation of nothing")
	}

	// THE UPGRADE: the check adopts what is really there, and the next seal attests it.
	st, serr := Open(sdb.WorkPath())
	if serr != nil {
		t.Fatalf("open the working store: %v", serr)
	}
	// checkSealedMission and not checkSealedCorpus: this is the call OpenSealed actually makes, and driving
	// the real one is what makes the upgrade path below a measurement of the product rather than of a helper.
	// It adopts BOTH marks, which is also what a legacy store needs — its record is empty and unattested too.
	if err := checkSealedMission(context.Background(), sealed, sdb, st); err != nil {
		t.Fatalf("the first boot of a legacy mission under this build REFUSED: %v\n"+
			"\"No attestation\" was read as \"attested empty\" — 24SPILL-P24's conflation, in a new table.", err)
	}
	adopted, known := st.corpusMark()
	if !known {
		t.Fatalf("the upgrade adopted nothing, so the next seal would attest nothing and the box would still " +
			"be unprotected after a boot that reported success")
	}
	if adopted.Count != 3 {
		t.Fatalf("the upgrade adopted a corpus of %d chunks over a store carrying 3", adopted.Count)
	}
	sdb.bindRecordMark(st.recordMark)
	sdb.bindCorpusMark(st.corpusMark)
	sdb.bindImageFoldIn(st.imageFoldIn)
	if ccerr := st.Close(); ccerr != nil {
		t.Fatalf("close the working store: %v", ccerr)
	}
	if sealErr := sdb.Seal(); sealErr != nil {
		t.Fatalf("the first seal after the upgrade: %v", sealErr)
	}
	reopened, rrerr := openAt(t, dir, sealed, key)
	if rrerr != nil {
		t.Fatalf("the mission does not reopen after its first post-upgrade seal: %v", rrerr)
	}
	cm, carried := reopened.sealedCorpusCheckpoint()
	if !carried || cm.Count != 3 || cm.Digest != adopted.Digest {
		t.Fatalf("the first seal after the upgrade attested carried=%v count=%d digest=%s; want the corpus it "+
			"adopted (3, %s)", carried, cm.Count, short(cm.Digest), short(adopted.Digest))
	}
}

// TestAMalformedCorpusFrameIsAnErrorAndNotAnAbsence — the direction that matters.
//
// ⭐ "I COULD NOT PARSE THE EVIDENCE" IS NEVER "THERE IS NO EVIDENCE". decodeSealEnvelope was written around
// this rule (24SPILL-P24, missionWasSealedHere's own), and a second frame is a second place to get it wrong.
// Unreachable by this finding's attacker — producing any of these states takes the mission key — but the
// reading is what makes the upgrade path safe, so it is DRIVEN rather than asserted.
func TestAMalformedCorpusFrameIsAnErrorAndNotAnAbsence(t *testing.T) {
	good, err := encodeCorpusEnvelope(corpusCheckpoint{Count: 2, Digest: "beef"}, true, []byte("SQLite format 3\x00rest"))
	if err != nil {
		t.Fatalf("fixture: encode: %v", err)
	}

	for _, tc := range []struct {
		name string
		pt   []byte
	}{
		{"truncated before its length", []byte(corpusEnvelopeMagic + "ab")},
		{"a length longer than what follows", append([]byte(corpusEnvelopeMagic), 0x00, 0x00, 0x10, 0x00, '{')},
		{"a length over the bound", append([]byte(corpusEnvelopeMagic), 0xff, 0xff, 0xff, 0xff)},
		{"a header that is not JSON", append([]byte(corpusEnvelopeMagic), 0x00, 0x00, 0x00, 0x03, 'n', 'o', 't')},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, carried, image, derr := decodeCorpusEnvelope(tc.pt)
			if derr == nil {
				t.Fatalf("a malformed corpus frame decoded cleanly as carried=%v over %d bytes — an artefact "+
					"that demonstrably exists and cannot be read was answered as an absence", carried, len(image))
			}
			if image != nil {
				t.Fatalf("a refusing decode still handed back a %d-byte database image to open", len(image))
			}
		})
	}

	// A NEGATIVE COUNT is the same rule one field in: it must not fall into a legitimate reading.
	neg, merr := encodeCorpusEnvelope(corpusCheckpoint{Count: -1}, true, nil)
	if merr != nil {
		t.Fatalf("fixture: encode a negative count: %v", merr)
	}
	if _, _, _, derr := decodeCorpusEnvelope(neg); derr == nil {
		t.Fatalf("a corpus header claiming a negative number of chunks decoded cleanly")
	}

	// AND THE HONEST ONES BOTH ROUND-TRIP, which is the anti-vacuity: a decoder that refused everything
	// would pass every case above.
	cm, carried, image, derr := decodeCorpusEnvelope(good)
	if derr != nil || !carried || cm.Count != 2 || cm.Digest != "beef" {
		t.Fatalf("a well-formed frame did not round-trip: cm=%+v carried=%v err=%v", cm, carried, derr)
	}
	if string(image) != "SQLite format 3\x00rest" {
		t.Fatalf("the database image did not survive the frame verbatim: %q", image)
	}
	if _, c2, i2, e2 := decodeCorpusEnvelope([]byte("SQLite format 3\x00bare")); e2 != nil || c2 ||
		string(i2) != "SQLite format 3\x00bare" {
		t.Fatalf("an unframed image was not read as a legacy store: carried=%v err=%v", c2, e2)
	}
}

// TestTheDigestReachesTheLocatorsAndTheIndexJoin — the coverage claim, DRIVEN.
//
// CONTRACT.md §5 names corpus_chunk_source as a residual it does not gate: "a fix that covers the chunk
// table and not its locator table would pass here and mis-cite". The digest covers it, and the rowid the
// FTS index joins on, and a claim about coverage that nothing drives is a comment (docs/04 #5).
func TestTheDigestReachesTheLocatorsAndTheIndexJoin(t *testing.T) {
	text := func(i int) string { return "the valve rating is " + string(rune('0'+i)) + "00 psi" }

	base := filepath.Join(t.TempDir(), "base.db")
	corpusFixture(t, base, 3, text)
	want := extentOf(t, base)

	// SAME CONTENT, BUILT AGAIN: the digest is a property of the corpus and not of the moment it was read.
	// Without this the three cases below would be satisfied by a digest that is simply never twice the same,
	// which is G-COR-c's brick wearing a detector's clothes.
	same := filepath.Join(t.TempDir(), "same.db")
	corpusFixture(t, same, 3, text)
	if got := extentOf(t, same); got != want {
		t.Fatalf("two identical corpora attest differently (%+v vs %+v) — an honest mission would refuse to "+
			"open on its second boot", got, want)
	}

	for _, tc := range []struct {
		name string
		act  string
	}{
		{
			"one per-source locator moves",
			`INSERT INTO corpus_chunk_source (chunk_id, seq, doc_id, loc_start, loc_end) VALUES ('ca', 0, 'd.pdf', 900, 999)`,
		},
		{
			"the rowids the FTS index joins on are permuted",
			`UPDATE corpus_chunk SET rowid = rowid + 100 WHERE id = 'ca'`,
		},
		{
			"a chunk's provenance is rewritten and its text is not",
			`UPDATE corpus_chunk SET provenance = 'somewhere-else.pdf#p9' WHERE id = 'ca'`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "victim.db")
			corpusFixture(t, path, 3, text)
			if got := extentOf(t, path); got != want {
				t.Fatalf("SETUP: the untouched copy does not attest as the baseline does")
			}
			db, oerr := sql.Open("sqlite", "file:"+path)
			if oerr != nil {
				t.Fatalf("SETUP: raw open: %v", oerr)
			}
			if _, eerr := db.Exec(tc.act); eerr != nil {
				_ = db.Close()
				t.Fatalf("SETUP: the act did not land: %v", eerr)
			}
			if cerr := db.Close(); cerr != nil {
				t.Fatalf("SETUP: close: %v", cerr)
			}
			if got := extentOf(t, path); got == want {
				t.Fatalf("the attestation did not move: %s leaves the digest at %s.\n"+
					"A citation is a sentence AND the place it is claimed to sit; a fix that attests the text "+
					"and not the locator cites the right sentence at the wrong offset (CONTRACT.md §5).",
					tc.name, short(want.Digest))
			}
		})
	}
}

// TestTheRefusalNamesAnActAndSaysWhatItCosts — 24SPILL-P26's rule, and G-ABS-e's grading of it.
//
// A refusal that names a cause and no act is how a fail-closed becomes a brick; that has been measured on
// this product once. The act here is honest AND insufficient — it discards a record that was not what was
// damaged — so the refusal has to say so, or an operator carries it out believing they lost nothing.
func TestTheRefusalNamesAnActAndSaysWhatItCosts(t *testing.T) {
	sealed := "/var/db/sc/store.db"
	msg := corpusLossRefusal(sealed, corpusCheckpoint{Count: 3, Digest: "aaaa"},
		corpusCheckpoint{Count: 2, Digest: "bbbb"}).Error()

	for _, want := range []string{
		"REFUSES to open",
		sealed,                                // the artefact, by name
		commitmentPathFor(sealed),             // ...and the companion, because the two are the mission
		"remove",                              // a VERB an operator can carry out
		"24SPILL-P28",                         // the finding, so the next reader can get here
		"also discards this mission's RECORD", // ...and what the act costs
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("the corpus-loss refusal does not contain %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "aaaa") || strings.Contains(msg, "bbbb") {
		return // full digests would be fine here; short() is what is used, and either is honest
	}
}
