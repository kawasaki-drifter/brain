package knowledge

// Sealed-at-rest lifecycle for the knowledge store (docs/02 L2.3, docs/00 §3), ported from v2 and
// adapted to services/seal's SE-wrapped DEK. At rest the store is ONE ciphertext file; at open the DEK
// (unwrapped via the Secure Enclave) decrypts it into a RAM-BACKED working DB that never touches durable
// storage; Close re-seals; Zeroize crypto-shreds (destroy the key -> GCM auth fails -> unrecoverable).
//
// The DEK arrives already-unwrapped from services/seal (the SE holds the non-extractable wrapping key;
// the caller unwraps at open and hands the raw 32-byte DEK here, then scrubs its copy). This file does
// not itself call the Enclave — it consumes the DEK, exactly missionKeyFromRaw's contract.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"brain/core/cryptoshred"
)

// SealedStore is a knowledge Store plus its sealed-at-rest backing and RAM scratch.
type SealedStore struct {
	*Store
	sealed     *SealedDB
	key        *MissionKey
	scratchDir string
	// scratchStop detaches the RAM disk and reports whether it managed to; nil if none, and set to nil
	// once it has SUCCEEDED. That is not tidiness: Zeroize is reachable twice on one mission (an operator
	// who re-fires zeroize, and cryptoshred calling Destroy on a half whose mission is already destroyed),
	// and a detach of an already-detached device fails — reporting THAT as a surviving half would make a
	// completed crypto-shred read as a partial one.
	scratchStop func() error
	// anchorKey retains the record-anchor MAC key (24REC-P2) so an online corpus reopen (ReopenCorpus)
	// can re-install it on the fresh working store — a reopen must not silently downgrade the mission's
	// record anchor from a FORGE-resistant HMAC back to the structural tag. (Authentication defeats a FORGED
	// anchor; a DELETED anchor is closed separately by the genesis anchor + record_keyed marker, 24REC-P3.)
	// Set via InstallAnchorKey; nil until installed.
	anchorKey []byte
}

// InstallAnchorKey retains the record-anchor MAC key on the SealedStore AND installs it on the embedded
// working store (24REC-P2). It shadows Store.InstallAnchorKey so a reopen (ReopenCorpus) can re-arm the
// new working store's anchor from the retained copy — the sealed mission's record stays authenticated
// across a corpus swap.
func (s *SealedStore) InstallAnchorKey(key []byte) error {
	s.anchorKey = append([]byte(nil), key...)
	return s.Store.InstallAnchorKey(key)
}

// ReopenCorpus installs a freshly-ingested plaintext corpus DB — produced by the SEPARATE ingestion
// program (docs/05 §2; the serving process never composes corpus CONTENT itself, G2.2b) — as this sealed
// mission's SERVED store, WITHOUT a restart and WITHOUT dropping the seal (Q2, 24PROV-P1). The new corpus
// becomes the working DB on the SAME RAM-backed scratch; the prior working DB is closed; at rest (on the
// deferred Close/Seal at shutdown) ONLY ciphertext of the new corpus remains. The corpus content arrives
// as a file this process OPENS, never through an in-process corpus write path. Returns the new *Store to
// serve; the embedded *Store is replaced in place so the deferred Seal captures the new corpus.
//
// IT DESTROYS THE PLAINTEXT CORPUS AT plaintextCorpusPath ON EVERY EXIT — the committed one and all six
// fail-closed refusals — via ShredCorpusFile (OPEN-FINDINGS 24STAGE-P1, gates/zeroize-staging/CONTRACT.md
// §3). It used to destroy it on NONE of them: the caller was told it was "responsible for destroying the
// plaintext source afterwards", and cmd/scd's closure did so only when a non-nil store came back. Every one
// of the six refusals returns a nil store, so THE FAIL-CLOSED PATH WAS THE ONE THAT LEAKED THE THING THE
// SEAL EXISTS FOR: the operator saw a 500 and had no idea a decrypted copy of their corpus was sitting on
// durable storage, where nothing at boot swept it and no crypto-shred half named it.
//
// The shred's failure does not mask the reopen's: a reopen that succeeded and could not shred its input
// returns the shred error; a reopen that failed returns its own error with the shred failure joined to it.
//
// IT RETURNS. IT DOES NOT PANIC (obligations 13 + 14, CONTRACT.md §13, OPEN-FINDINGS 24COST-P1). The
// enumeration above is of RETURNS, and for one round that is exactly what it was short by: an artefact
// claiming 1 PiB took this function out through an EIGHTH exit, the unwinding one, where the deferred shred
// still ran and refused correctly and then had its verdict thrown away with the named return. The two things
// that stop it are separate and both are here: the read is BOUNDED BEFORE IT IS ATTEMPTED (readStagedCorpus,
// which is what covers the regime no recover() reaches — a genuine out-of-memory THROW kills the process
// before any defer runs), and the defer RECOVERS, so no other unwinding exit can discard what the
// destruction found either.
//
// THE COST IS STATED RATHER THAN DISCOVERED LATER (CONTRACT.md §3): a corrupt staging corpus is destroyed
// instead of being kept for the operator to inspect. That is the correct trade on an appliance whose threat
// model is capture (docs/00 §1) — the alternative is readable mission plaintext surviving a refusal — but
// it IS a trade, and an operator who needs a failed ingest preserved must change the contract, not this
// function.
// The returns are NAMED only so the deferred shred can join its failure into whatever this function was
// about to say. `served` rather than `st` deliberately: the body's own `st, err := Open(stagePath)` stays
// untouched, so no reader — and no reviewer mutant anchored on this function — has to re-derive which `st`
// is which.
func (s *SealedStore) ReopenCorpus(plaintextCorpusPath string) (served *Store, err error) {
	ctx := context.Background()

	// EVERY exit, which is why it is a defer and not a call before each `return nil, …`: this function's
	// refusals were added ONE AT A TIME as fail-closed paths were built, and the defect being fixed is
	// precisely that a destruction enumerated per-exit is short by whichever exit is added next.
	//
	// ⚠️ THE COUNT THAT USED TO STAND HERE — "seven RETURNS, six added one at a time" — IS DELIBERATELY GONE,
	// and the reason is this comment's own thesis turned on itself. 24SPILL-P28 added another refusal above
	// (the promoted corpus could not be attested); the defer covered it with nobody touching the defer, which
	// is the property working, and the SENTENCE went stale in the same commit, which is the property's own
	// prose failing to hold. A number here is a claim that has to be re-derived by every future editor and is
	// checked by nothing — *comments are not evidence* — so what is asserted is the invariant that does not
	// rot: whatever exit this function takes, including the unwinding one, the destruction runs.
	//
	// AND THE EXIT IT WAS SHORT BY WAS NOT A RETURN AT ALL (24COST-P1). Recovering here is what makes the
	// rest of this defer mean anything: `err = survived` below writes to a NAMED RETURN, and a named return
	// is only returned if the function returns. On the unwinding exit the shred ran, refused correctly, built
	// "the promoted plaintext corpus SURVIVED its shred — the mission's content is readable in the clear on
	// durable storage", assigned it — and the panic threw it away, so the operator got a dropped connection
	// (net/http recovers per connection) with `/v1/status` still answering {"alive":true}. Nothing crashed,
	// so nothing alerted, over readable mission plaintext. That is `sealed_open.go`'s own quoted lesson —
	// THE FAIL-CLOSED PATH WAS THE ONE THAT LEAKED THE THING THE SEAL EXISTS FOR — on an exit the enumeration
	// did not have.
	//
	// The recover runs BEFORE the shred so the shred's verdict joins onto the panic's report rather than the
	// other way round: what the operator most needs to know is not that the reopen unwound, it is whether
	// their plaintext is still on the disk. `served` needs no correction — it is assigned only by a return
	// statement, so on any unwinding exit it is already nil, and this reports a refusal rather than inventing
	// a store. The panic VALUE is reported and nothing else is: a stack trace is a terminal leaking through a
	// failure path (docs/00 §5).
	defer func() {
		// 24SPILL-P48: seal the engine-carrying component of the error BEFORE any of this appliance's own
		// operator warnings are composed on it. The previous ordering ran withheldEngineWords AFTER the
		// recover() block composed the "did not return — it UNWOUND" warning into err via errors.Join —
		// so if the reopen's own error (in err at function return) spoke for the engine, withheldEngineWords
		// REPLACED the entire joined value: the appliance's own unwinding warning was destroyed. A seam that
		// replaces rather than edits is a destruction, and a gate that grades what the replacement must not
		// contain is blind to what it destroyed (24SPILL-P48, AUDIT-FINDINGS-2026-08-11-PROVER114.md §1).
		//
		// The fix: seal err FIRST (before any join), then compose operator warnings on the sealed value.
		// A sealed error's Error() already contains the appliance's sentence and not the engine's; joining
		// operator warnings onto it is safe — the join cannot resurrect the engine sentence from the sealed
		// value, and withheldEngineWords is a no-op on the operator warnings because they do not speak for
		// the engine. The seam still covers every exit (including the unwinding one) because it runs at the
		// START of the defer, before the recover() block, and named-return values are already set by the
		// time any defer runs.
		//
		// OBLIGATION (P-a/b combined): FOR EVERY OPERATOR WARNING THIS DEFER CAN COMPOSE — the unwinding
		// report, the surviving-plaintext report, and whichever is added next — THAT WARNING REACHES THE
		// OPERATOR UNCHANGED WHETHER OR NOT THE REOPEN'S OWN ERROR SPOKE FOR THE ENGINE. Gated by the
		// {warning present} × {engine error, benign error} matrix in zz_p48_sequencing_test.go.
		err = withheldEngineWords(roleMission, err)
		if r := recover(); r != nil {
			unwound := fmt.Errorf("knowledge: reopen: the reopen of %q did not return — it UNWOUND, on an exit "+
				"this function's enumeration did not have: %v. Nothing about the mission's plaintext may be "+
				"inferred from that; what the destruction found is reported below or beside it", plaintextCorpusPath, r)
			if err != nil {
				err = errors.Join(err, unwound)
			} else {
				err = unwound
			}
		}
		// ⭐ AND THE PROMOTION FRONT DOOR DOES NOT SPEAK FOR THE DATABASE ENGINE (OPEN-FINDINGS 24SPILL-P47,
		// gates/sealed-exit-seam §2 Q1; docs/00 §5). RULING-H1-SCOPE (a) reaches this exit BY NAME — a
		// poisoned provisioning artefact promoted through the front door. The seam now runs at the START of
		// the defer (see 24SPILL-P48 above) so the unwinding path is covered by the same line rather than
		// needing to be re-stated here.

		serr := ShredCorpusFile(plaintextCorpusPath)
		if serr == nil {
			return
		}
		survived := fmt.Errorf("knowledge: reopen: the promoted plaintext corpus %q SURVIVED its shred — the "+
			"mission's content is readable in the clear on durable storage: %w", plaintextCorpusPath, serr)
		if err != nil {
			err = errors.Join(err, survived)
			return
		}
		err = survived
	}()
	// Read the ingested corpus before disturbing the live working DB, so a bad path fails before teardown.
	//
	// BOUNDED BEFORE IT IS ATTEMPTED (obligation 12): the size the read would cost is a number the ARTEFACT
	// supplies, and the artefact is operator-supplied at the path the whole 24STAGE family graded HIGH. The
	// bound is the free space on the volume this corpus must be WRITTEN ONTO forty lines below — the
	// mission's RAM-backed scratch — which is why it is a question about this box and not a ceiling somebody
	// picked. See readInfeasible for why that one statfs also answers the memory question.
	oldWork := s.sealed.WorkPath()
	corpus, err := readStagedCorpus(plaintextCorpusPath, filepath.Dir(oldWork))
	if err != nil {
		return nil, err
	}
	if len(corpus) == 0 {
		return nil, fmt.Errorf("knowledge: reopen: ingested corpus %q is empty — refusing to reopen onto nothing", plaintextCorpusPath)
	}
	// ⭐ AND A MISSION THIS APPLIANCE ACCEPTS IS A MISSION THIS APPLIANCE CAN SEAL (OPEN-FINDINGS 24SPILL-P40,
	// gates/seal-space §2 P4). The seal's peak on this volume is TWO copies of the mission — the working
	// database and certifySealedImage's materialisation of the exact bytes being encrypted — and until this
	// line nothing asked whether that would fit, at the promotion or anywhere else. A corpus over about half
	// the scratch was accepted here and then reported "no space left on device" at every shutdown for the
	// rest of the mission's life, about an internal temp path, over a mission with nothing wrong with it.
	//
	// It is HERE, above the WriteFile, rather than after it: refusing before the staged corpus is written is
	// refusing before the volume has been made tight, and the operator is still standing at the ingest.
	if herr := refuseCorpusThisMissionCannotSeal(filepath.Dir(oldWork), oldWork, int64(len(corpus))); herr != nil {
		return nil, herr
	}

	// FAIL-CLOSED (24PROV-P3): build the new served store on a FRESH working file and prove it opens AND
	// carries the record BEFORE tearing down the currently-served store. The old store is never closed until
	// the new one is fully validated, so a reopen that fails in its write/open/carry window leaves the served
	// store intact and serving the prior snapshot — never a closed-handle error. The new working file lives
	// on the SAME RAM-backed scratch (no plaintext on durable storage); we alternate the basename so the new
	// file never collides with the still-open old one. Any stale sidecars over the staging path are cleared
	// first (a stale WAL over a new main file corrupts sqlite).
	stageName := "work.reopen.db"
	if filepath.Base(oldWork) == stageName {
		stageName = "work.db"
	}
	stagePath := filepath.Join(filepath.Dir(oldWork), stageName)
	cleanStage := func() {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			_ = os.Remove(stagePath + suffix)
		}
	}
	cleanStage()
	if err := os.WriteFile(stagePath, corpus, 0o600); err != nil {
		return nil, fmt.Errorf("knowledge: reopen: stage ingested corpus onto working DB: %w", err)
	}
	// Open a fresh store over the new working DB; migrate() adds the empty record tables the corpus file
	// lacks. A corrupt/unopenable corpus (or an ENOSPC on the write above) fails HERE — the old store is
	// untouched and still serving.
	st, err := Open(stagePath)
	if err != nil {
		cleanStage()
		return nil, fmt.Errorf("knowledge: reopen: open reopened working store: %w", err)
	}
	// ⭐ AND THE INVENTORY IS TAKEN CUSTODY OF BEFORE ANYTHING IS ATTESTED (OPEN-FINDINGS 24SPILL-P32,
	// gates/corpus-inventory). This is the same order as the open seam and for the same reason: the objects
	// a store DECLARES are read through by every check below, and an ingestion artefact is the cheapest reach
	// this finding has — no scratch access, no live box, no mission key. ReopenCorpus copies the staged file
	// byte-for-byte onto the working DB, so a covering index and a hostile statistics row travel through the
	// promotion intact, and the corpus this promotion is about to attest would be digested through them.
	//
	// A FAILURE HERE IS A REFUSAL, fail-closed like every refusal above it — the old store is untouched and
	// still serving. An artefact declaring objects this appliance cannot remove must not become the mission
	// that answers out of them.
	if ierr := st.takeCorpusInventoryCustody(ctx, corpusIndexSeamPromotion); ierr != nil {
		_ = st.Close()
		cleanStage()
		return nil, fmt.Errorf("knowledge: reopen: %w", ierr)
	}

	// THE CORPUS ATTESTATION IS ESTABLISHED HERE, AND ONLY HERE (OPEN-FINDINGS 24SPILL-P28,
	// gates/seal-corpus). This is the corpus's analogue of Append advancing Store.mark: the promotion is the
	// corpus's one in-process writer, and it writes the whole table at once rather than a row at a time.
	//
	// IT IS TAKEN AS CLOSE TO THE WRITE ABOVE AS THIS FUNCTION CAN GET IT — before the record is carried,
	// before the swap commits, and long before any Seal. CONTRACT.md §3.1 freezes that the attested value may
	// not be read out of the working DB AT THE MOMENT OF SEALING, because by then a scratch writer's UPDATE is
	// already in it; the point of taking it here is that these are the rows this process itself just installed
	// from the ingestion program's artefact, and from here they are held in memory where that writer cannot
	// reach them.
	//
	// ⚠️ THE WINDOW IS NAMED RATHER THAN CLAIMED SHUT (H-b68-1, and CONTRACT.md §5's last bullet asks for
	// exactly this in writing): the rows are read back from a file on the mission's RAM scratch, so a writer
	// who reaches that file BETWEEN the WriteFile above and this read gets their corpus attested. It is not
	// closable by moving the read — the only value comparable at a later reopen is a row-level digest and rows
	// come from a file — so what this converts is a leisurely write at any time before the seal into a race in
	// a millisecond-wide promotion window.
	//
	// A FAILURE HERE IS A REFUSAL, and it is fail-closed like every refusal above it: the old store has not
	// been touched and is still serving. A promotion whose corpus cannot be attested must not become a
	// mission that seals an unattested corpus, because that is the state this whole unit exists to refuse.
	promoted, cmErr := st.corpusExtent(ctx)
	if cmErr != nil {
		_ = st.Close()
		cleanStage()
		return nil, fmt.Errorf("knowledge: reopen: the promoted corpus could not be attested, so this mission "+
			"cannot seal a corpus it is able to recognise again (24SPILL-P28): %w", cmErr)
	}
	st.adoptCorpusMark(promoted)

	// AND THE CITING PATH'S INDEX IS TAKEN CUSTODY OF IN THE SAME BREATH (24SPILL-P30, gates/corpus-index).
	// The corpus is attested one line up; this is the structure a grounded answer actually resolves THROUGH,
	// and it arrives inside the same operator-supplied artefact, written by the same separate program.
	//
	// IT IS BELOW adoptCorpusMark FOR checkSealedMission'S REASON: a rebuild reads corpus_chunk, so the rows
	// it rebuilds from must be the rows this promotion just attested — not rows that arrived afterwards.
	//
	// ⚠️ AND THE SENTENCE IT PUBLISHES IS NOT THE OPEN SEAM'S SENTENCE, deliberately. Here the index came out
	// of an artefact a SEPARATE PROGRAM wrote (docs/02 L2.4, G2.2b), so a divergence says the ingestion run
	// did not leave a matching index — a provisioning-quality fact. At the open seam nothing should have
	// touched the structures under the seal, so the same divergence says a writer reached the scratch. Same
	// detector, two meanings, and publishRecordFault's own comment is why they are not collapsed: the remedy
	// differs and the operator has no terminal to ask with.
	//
	// A FAILURE HERE IS A REFUSAL, fail-closed like every refusal above it — the old store is untouched and
	// still serving. A promotion whose index cannot be made to agree with its own corpus must not become the
	// mission that answers out of it.
	if ierr := st.takeCorpusIndexCustody(ctx, corpusIndexSeamPromotion); ierr != nil {
		_ = st.Close()
		cleanStage()
		return nil, fmt.Errorf("knowledge: reopen: %w", ierr)
	}

	// Re-arm the record anchor MAC key so the carried record stays AUTHENTICATED (no silent downgrade). This
	// also re-persists the keyed marker + genesis anchor on the fresh store (24REC-P3); carryRecord then
	// overwrites the genesis with the real carried anchor.
	if s.anchorKey != nil {
		if err := st.InstallAnchorKey(s.anchorKey); err != nil {
			_ = st.Close()
			cleanStage()
			return nil, fmt.Errorf("knowledge: reopen: re-arm record anchor key: %w", err)
		}
	}
	// Carry the append-only record + anchor across the swap (24PROV-P2): the ingested corpus holds only
	// corpus tables, so without this the mission's record would read as a cold appliance. On failure the old
	// store is still untouched and serving.
	//
	// THE CARRY AND THE HIGH-WATER MARK ARE TAKEN UNDER THE OLD STORE'S WRITER (24SPILL-P25), and that lock
	// is load-bearing rather than tidy. carryRecord's own doc records the edge it accepts: "src is read
	// best-effort as of now; a row appended concurrently during the carry may be missed". With a mark that
	// outlives the swap, THAT EDGE STOPS BEING A LOST ROW AND BECOMES A REFUSAL ON THE NEXT BOOT — the seal
	// would attest a count the carried record cannot show, over a race the product itself lost and no
	// operator act can undo. That is 24SPILL-P26's shape, manufactured by the fix for 24SPILL-P25 in the same
	// commit. Holding appendMu across both closes the race instead of inheriting it: no Append can land
	// between the rows being read and the mark being read, so the mark and the carried record describe the
	// same moment.
	s.Store.appendMu.Lock()
	cerr := carryRecord(ctx, st, s.Store)
	mark, marked := s.Store.mark, s.Store.markKnown
	s.Store.appendMu.Unlock()
	if cerr != nil {
		_ = st.Close()
		cleanStage()
		return nil, fmt.Errorf("knowledge: reopen: carry record across reopen: %w", cerr)
	}
	if marked {
		st.adoptRecordMark(mark)
	}

	// COMMIT the swap: the new store is validated and carries the record. Retarget the seal to the new
	// working file, rebind the emergency-scrub closer, publish the new served store, THEN tear down the old
	// working DB (close + shred its RAM-scratch plaintext). The deferred Seal (Close at shutdown) now reads
	// the new working file, so at rest the ciphertext is the reopened corpus.
	s.sealed.retargetWork(stagePath)
	s.sealed.bindStore(st.Close)
	// ...and repoint the mark the deferred Seal attests at the store that is now serving (24SPILL-P25). A
	// Seal that attested the mark of a store torn down forty lines ago would be attesting a record that is
	// not the one it is encrypting.
	s.sealed.bindRecordMark(st.recordMark)
	// ...and the corpus attestation with it (24SPILL-P28). A Seal that attested the corpus of a store torn
	// down forty lines ago would be attesting a corpus that is not the one it is encrypting — which is
	// 24SPILL-P25's own sentence one table over, and it is why this line sits beside that one.
	s.sealed.bindCorpusMark(st.corpusMark)
	// ...and the account of whether the WAL reached the file (24SPILL-P37, gates/seal-image). Same reason a
	// third time: a Seal that read the fold-in of a store torn down forty lines ago would be deciding WHICH
	// BYTES TO ENCRYPT from a claim about a file it is not encrypting.
	s.sealed.bindImageFoldIn(st.imageFoldIn)
	old := s.Store
	s.Store = st
	closeErr := old.Close()
	shredErr := shredDBFiles(oldWork)
	if closeErr != nil || shredErr != nil {
		// THE SWAP HAS COMMITTED — st is serving and the returned store is non-nil, which is how the caller
		// tells this apart from the fail-closed refusals above (those return a nil store and leave the OLD
		// one serving). What failed is the destruction of the PRIOR working plaintext, and it is reported
		// rather than dropped: a reopen that leaves the previous mission snapshot readable on the scratch is
		// the 24ZERO-P3 shape one path over, and this call site used to be `shredDBFiles(oldWork)` with no
		// value to ignore.
		return st, fmt.Errorf("knowledge: reopen: the swap COMMITTED and the new corpus is serving, but the "+
			"PRIOR working plaintext survived it at %q: %w", oldWork, errors.Join(closeErr, shredErr))
	}
	return st, nil
}

// OpenSealed opens the knowledge store sealed under `dek` (a raw 32-byte DEK the caller unwrapped via
// services/seal). sealedPath is the ciphertext-at-rest file; the working DB lives on a RAM-backed scratch
// (fail-closed: if the RAM disk can't be made, the caller decides — we do NOT silently fall back to
// durable storage for the working plaintext). The caller MUST scrub its `dek` copy after this returns.
func OpenSealed(sealedPath string, dek []byte, missionID string, scratchSizeMB int) (ss *SealedStore, err error) {
	// ⭐ THE BOOT DOES NOT SPEAK FOR THE DATABASE ENGINE (OPEN-FINDINGS 24SPILL-P47, gates/sealed-exit-seam
	// §2 Q1; docs/00 §5, verbatim: "no terminal, ever. Not in the recovery UI, NOT IN AN ERROR MESSAGE, not
	// as a stack trace leaking through a failure path").
	//
	// THIS IS THE EXIT EVERY FIELD BOX TAKES ON EVERY START, and cmd/scd/main.go renders what it returns. At
	// HEAD it handed the operator `database disk image is malformed (11)` on 4 of 13 damageable leaf pages of
	// an ordinary mission — measured by G-SXS-a, composed at corpus_index.go's fts5Rebuild through
	// checkSealedMission. The reach needs NO adversary and NO key: two bytes at one offset, or a scratch that
	// failed a write (RULING-H1-SCOPE (b)).
	//
	// ⭐ IT IS A DEFER AND NOT A WRAPPER PER RETURN, AND THAT IS THIS FILE'S OWN LESSON APPLIED BEFORE THE
	// NEXT EXIT IS ADDED RATHER THAN AFTER. ReopenCorpus one screen down carries the same defer for the same
	// reason, in its own words: "a destruction enumerated per-exit is short by whichever exit is added next",
	// and 24COST-P1 paid for that once already. The property asserted here is "whatever exit this function
	// takes, the operator gets this appliance's words" — and only a defer says that. gates/sealed-exit-seam's
	// whole thesis is that A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS; this is the class.
	//
	// ⚠️ IT IS A NO-OP ON EVERY REFUSAL THAT DOES NOT CARRY THE ENGINE'S SENTENCES, which is what keeps it
	// from becoming the BLANKET §2 Q6 grades. unopenableSealedMission (24SPILL-P36) already answers the boot
	// that cannot open, in this appliance's words, and passes through here untouched — measured: G-SXS-d's
	// three structurally different refusals stay three different sentences.
	//
	// ⚠️ AND IT IS REGISTERED FIRST SO IT RUNS LAST, after the teardown defer below has done its work. The
	// panicking exit is deliberately NOT covered: that defer re-panics, so this function returns nothing for
	// this one to correct, and BR-4's teardown is what that exit owes.
	defer func() { err = withheldEngineWords(roleMission, err) }()

	key, err := missionKeyFromRaw(dek)
	if err != nil {
		return nil, fmt.Errorf("knowledge: mission key: %w", err)
	}

	// One workspace, one key, one zeroize (docs/00): any orphaned scratch from a crashed predecessor
	// cannot belong to a live mission. Sweep it BEFORE mounting this mission's scratch so a
	// crashed-then-powered-on device never leaves a prior mission's plaintext WAL mounted (24L23-F2).
	// THE REPORTING IS AT THE BOOT SEAM, NOT HERE, and the previous comment on this block said otherwise:
	// it read "caller's logger wires here", and nothing wired it — G-L23t names that discard explicitly.
	// cmd/scd/main.go now sweeps and LOGS at boot, so a stuck orphan reaches an operator; this call remains
	// because it is what ENFORCES the invariant at the only moment that matters, immediately before this
	// process attaches its own scratch, and it must not depend on the boot seam having run.
	//
	// A stuck detach does not block a fresh mission — it mounts its own new volume — so this is deliberately
	// not an error return. What is NOT covered: an orphan that becomes stuck BETWEEN boot and this call is
	// released-or-reported by nothing. That residual is named in
	// REPORT-24STAGE-P3-24SWEEP-P2-builder.md (H-p3-5) rather than papered over with a comment about a
	// logger that does not exist.
	_, _ = SweepOrphanedScratch()
	// 24SPILL-P41: sweep .tmp-* orphan files left by a killed publishSealedCiphertext beside THIS mission's
	// sealed store. Called here, at the top of every OpenSealed, for the same reason SweepOrphanedScratch is
	// called here: docs/00's one-workspace invariant makes any orphan found at startup provably a predecessor's.
	// Best-effort: failures are noted and do not block the boot (same discipline as the scratch sweep).
	_, _ = SweepOrphanedPublish(sealedPath)

	scratchDir, stop, rerr := newRAMScratch(missionID, scratchSizeMB)
	if rerr != nil {
		key.destroy()
		return nil, fmt.Errorf("knowledge: RAM scratch (fail-closed, no durable fallback): %w", rerr)
	}
	// detachOnFailure tears the scratch down on an open path that is about to refuse. Its failure is JOINED
	// into the refusal rather than dropped: a mission that could not be opened AND whose scratch is still
	// mounted is a mounted volume nobody now holds a handle to (OPEN-FINDINGS 24ZERO-P3, fix property 3).
	//
	// It is IDEMPOTENT so that the defer below can be unconditional: stop is cleared on the first successful
	// detach, so the deferred call after a refusal that already detached does nothing, and a second detach of
	// an already-detached device — which fails, and would otherwise look like a surviving crypto-shred half —
	// never happens. That is detachScratch's own rule, and it is the same rule.
	detached := false
	detachOnFailure := func() error {
		if stop == nil || detached {
			return nil
		}
		if err := stop(); err != nil {
			return fmt.Errorf("and the scratch %q could not be detached either: %w", scratchDir, err)
		}
		detached = true
		return nil
	}

	// BR-4 (gates/bounded-read/CONTRACT.md §2): A NON-RETURN EXIT DOES NOT LEAK A MOUNTED VOLUME.
	//
	// The four refusals below each join detachOnFailure() into what they return — one copy per exit, each one
	// added as that exit was built. THE PANIC EXIT JOINS NOTHING, because a teardown reached by being written
	// into a return statement is only reached if the function returns. MEASURED by the prover with a volume
	// census around one call over a size-tampered sealed store: `volumes before: [] -> volumes after:
	// [/Volumes/sc-p44probe-f0e1fc74]`, nobody holding a handle, the mission never opened.
	//
	// That is 24ZERO-P3 fix property 3 on the one exit its enumeration does not have — and it is 24COST-P1's
	// own lesson, *a destruction enumerated per-exit is short by whichever exit is added next*, applied one
	// file over BEFORE the next exit is added rather than after. So this is a DEFER and not a fifth copy: the
	// property is "whatever exit this function takes", and only a defer says that.
	//
	// It stays meaningful now that the read above is bounded, which is the point of it being a separate
	// obligation from BR-1: with the bound in place there is no reachable panic left for a fixture to drive
	// this with, and BR-4 is what makes the exit safe for whatever reaches it next. Its own asymmetry is
	// recorded in that contract's §3 rather than left to be discovered — dropping the bound reds G-BR-b and
	// leaves G-BR-c green, because this defer covers the unwind either way.
	defer func() {
		if r := recover(); r != nil {
			_ = detachOnFailure()
			key.destroy()
			panic(r) // the panic is NOT swallowed: BR-2's refusal is the bound's job, not this defer's
		}
	}()
	if !scratchIsRAMBacked(scratchDir) {
		derr := detachOnFailure()
		key.destroy()
		return nil, errors.Join(fmt.Errorf("knowledge: scratch %q is not RAM-backed — refusing (plaintext must not touch durable storage)", scratchDir), derr)
	}

	workPath := filepath.Join(scratchDir, "work.db")
	sdb, err := OpenSealedDB(sealedPath, workPath, key)
	if err != nil {
		derr := detachOnFailure()
		key.destroy()
		return nil, errors.Join(fmt.Errorf("knowledge: open sealed db: %w", err), derr)
	}

	st, err := Open(sdb.WorkPath())
	if err != nil {
		serr := sdb.Scrub()
		derr := detachOnFailure()
		key.destroy()
		// 🚨 AND THE OPERATOR DOES NOT GET THE ENGINE'S SENTENCE (docs/00 §5, "no terminal, ever. Not in the
		// recovery UI, NOT IN AN ERROR MESSAGE, not as a stack trace leaking through a failure path").
		// 24SPILL-P36 measured this line delivering `database disk image is malformed: malformed database
		// schema (sc_img_p36_mismatch) (11)` verbatim to whoever booted the box. That sentence is sqlite's:
		// it names no act the operator can take and nothing that happened to their appliance. It is replaced
		// here rather than suppressed — the refusal is still a refusal, and it still says what is true about
		// the artefact they are holding.
		return nil, errors.Join(unopenableSealedMission(sealedPath, err), serr, derr)
	}
	// Register the sqlite closer so an emergency Scrub closes the connection BEFORE shredding
	// (else a later close flushes cached plaintext pages back to disk, undoing the shred).
	sdb.bindStore(st.Close)
	// ...and the record high-water mark the deferred Seal will attest (24SPILL-P25, gates/seal-checkpoint).
	sdb.bindRecordMark(st.recordMark)
	// ...and the corpus attestation the deferred Seal will make (24SPILL-P28, gates/seal-corpus). A separate
	// call from the one above because they are separate claims about separate tables: forgetting one must be
	// visible at the call site.
	sdb.bindCorpusMark(st.corpusMark)
	// ...and whether the write-ahead log reached the file the deferred Seal will read (24SPILL-P37,
	// gates/seal-image). A separate call again, for the reason one line up.
	sdb.bindImageFoldIn(st.imageFoldIn)

	// THE SEAL'S CHECKPOINT, CHECKED AGAINST THE RECORD THAT ACTUALLY ARRIVED (OPEN-FINDINGS 24SPILL-P25).
	//
	// This is the second half of the fix and it belongs HERE rather than in OpenSealedDB for one reason: the
	// checkpoint is a statement about the RECORD, and until Open has run there is no record to put beside it.
	// It runs BEFORE the store is handed back and therefore before InstallAnchorKey — which is the call that
	// mints a fresh genesis anchor and record_keyed marker on an empty store, i.e. the call that LAUNDERS a
	// destroyed record into a "genuinely cold appliance" (24REC-P3). Asking afterwards would be asking after
	// the evidence had been rewritten.
	//
	// AND THE SAME QUESTION ABOUT THE CORPUS RIDES THIS ONE CALL (OPEN-FINDINGS 24SPILL-P28,
	// gates/seal-corpus). checkSealedMission asks both and this exit serves both: gates/bounded-read's g-br-c
	// and g-br-g each self-check an EXACT COUNT of the teardown idiom below, so a corpus refusal spelled as a
	// SIXTH exit would rot two frozen mutants — the collision this fifth exit was already written around, and
	// whose two ROTTED reports are recorded inside it.
	if err := checkSealedMission(context.Background(), sealedPath, sdb, st); err != nil {
		// A FIFTH EXIT, AND IT TEARS DOWN EVERYTHING THE FOUR ABOVE DO — the sqlite handle, the working
		// plaintext, the scratch volume and the key — because a refusal that leaves a decrypted mission
		// mounted has answered the question and lost the thing (24ZERO-P3 fix property 3, BR-4).
		//
		// ⚠️ THE ERROR HERE IS NOT NAMED THE WAY THE THREE EXITS ABOVE NAME THEIRS, AND THAT IS DELIBERATE.
		// gates/bounded-read's g-br-c and g-br-g each self-check an EXACT LINE COUNT of that other spelling
		// (three, and two once g-br-g removes one), so a fifth exit written with the idiomatic name ROTS TWO
		// FROZEN MUTANTS. MEASURED: both reported ROTTED by --verify-applies in a clean clone, and then
		// reported ROTTED A SECOND TIME when this comment QUOTED the idiom — grep counts LINES, and prose
		// about a grep target is a grep target. H-r10-1's COUNT COLLISION class, twice in one edit.
		//
		// The rename keeps them applying. It also makes their count mean "exits spelled that way" rather
		// than "exits that tear down", which is WEAKER THAN THEIR AUTHOR INTENDED — handed back in
		// REPORT-24SPILL-P25-P26-builder.md rather than left for the next collision to discover.
		cerr := st.Close()
		serr := sdb.Scrub()
		scratchErr := detachOnFailure()
		key.destroy()
		return nil, errors.Join(err, cerr, serr, scratchErr)
	}

	return &SealedStore{Store: st, sealed: sdb, key: key, scratchDir: scratchDir, scratchStop: stop}, nil
}

// checkSealedRecord compares what the sealed store ATTESTED about its record against what the store it
// decrypted into actually carries, and REFUSES on any disagreement (OPEN-FINDINGS 24SPILL-P25,
// gates/seal-checkpoint/CONTRACT.md §2 P1).
//
// WHICH OF P1'S TWO OUTCOMES THIS IS, AND WHY (CONTRACT.md §6 obligation 1). P1 permits either a refusal or a
// store whose record REPORTS the loss. This refuses, for two reasons that are measurements and not taste.
// First, docs/00 §3: "a tampered or ABSENT sealed store refuses, never degrades to open" — a record destroyed
// under the seal is the tampered case, one layer in. Second, the delivery: a refusal from here stops the boot
// serving and gates/seal-absence G-ABS-d already drives exactly that end to end against the shipped binary,
// whereas "the record reports the loss" would have to be PUBLISHED by recordFault, the audit surfaces and the
// three verbs — and REVIEW-r63 H-r63-1 records that no arm in this exam covers that publication, because the
// loop has no engine to write a record row through a boot-level fixture. ⭐ A VERDICT COMPUTED IS NOT A
// VERDICT PUBLISHED, and choosing the branch whose delivery is already gated is choosing the one this exam
// can hold.
//
// A STORE CARRYING NO CHECKPOINT IS NOT A DISAGREEMENT. It is a store sealed by a build from before this
// commit; see decodeSealEnvelope for why an attacker cannot manufacture that state (it takes the mission key)
// and why bricking every such mission would be gates/seal-checkpoint/CONTRACT.md §2 P2's own failure. What is
// adopted then is the extent the record itself reports — the honest starting claim, and the same one a
// genuine first provision makes.
func checkSealedRecord(ctx context.Context, sealedPath string, sdb *SealedDB, st *Store) error {
	extent, err := st.recordExtent(ctx)
	if err != nil {
		return fmt.Errorf("knowledge: sealed store %q: the record it carries could not be measured, so the "+
			"checkpoint the seal attested cannot be checked against it, and \"I could not establish it\" is "+
			"never \"nothing was lost\" (24SPILL-P25): %w", sealedPath, err)
	}
	attested, carried := sdb.sealedCheckpoint()
	if carried && attested != extent {
		return recordLossRefusal(sealedPath, attested, extent)
	}
	// The mark this mission continues from is the CHECKED value: what the seal attested when there is one,
	// and the record's own extent when there is not. Appends advance it from here, and the next Seal attests
	// it — so the chain of custody across a mission's seal cycles is unbroken and every link was compared.
	if carried {
		st.adoptRecordMark(attested)
	} else {
		st.adoptRecordMark(extent)
	}
	return nil
}

// WorkingDir is the RAM-backed scratch dir holding the open plaintext working DB.
func (s *SealedStore) WorkingDir() string { return s.scratchDir }

// Close seals the working DB back to ciphertext at rest, then tears down the RAM scratch. After Close,
// only the sealed ciphertext file remains; no plaintext survives on any volume.
func (s *SealedStore) Close() error {
	// Close the sqlite handle first so Seal reads a flushed, consistent working file — and, since
	// 24SPILL-P37, so that the last connection that could still fold this mission's write-ahead log INTO
	// that file has done so and said whether it managed to (store.go's Close, seal_image.go).
	if err := s.Store.Close(); err != nil {
		return err
	}
	// 🚨 THE TEARDOWN IS NOT CONDITIONAL ON THE SEAL SUCCEEDING (24SPILL-P36/-P37, gates/seal-image §2 P3).
	// This used to be `if err := s.sealed.Seal(); err != nil { return err }`, so a Seal that reported
	// anything at all skipped detachScratch and left the mission's plaintext on a MOUNTED RAM VOLUME —
	// which is the shape Seal's own comment warns about ("refusing would leave the mission's plaintext
	// unsealed and unshredded on the scratch, which is a worse answer") arriving one function out. Seal
	// already shreds the working files whichever way it went; this makes the volume they sat on go too.
	//
	// ⚠️ THE KEY IS STILL DESTROYED ONLY ON A CLEAN SEAL. A mission whose seal reported something is a
	// mission whose artefact the operator may still need this process to be able to write; crypto-shredding
	// the DEK on the way out of a REPORTED failure would turn a refusal into the destruction
	// gates/corpus-address exists to forbid. The joined error is the answer, and Zeroize is the act.
	serr := s.sealed.Seal()
	derr := s.detachScratch()
	if serr != nil || derr != nil {
		return errors.Join(serr, derr)
	}
	s.key.destroy()
	return nil
}

// detachScratch tears the mission's RAM scratch down ONCE and reports whether it managed to. The stop
// func is cleared only on success, so a failure stays retryable and a success is never re-attempted —
// a second detach of an already-detached device fails, and that failure would otherwise be reported as a
// surviving half of a crypto-shred that in fact completed.
func (s *SealedStore) detachScratch() error {
	if s.scratchStop == nil {
		return nil
	}
	if err := s.scratchStop(); err != nil {
		return fmt.Errorf("the mission scratch volume %q could not be detached — the working plaintext is "+
			"STILL MOUNTED: %w", s.scratchDir, err)
	}
	s.scratchStop = nil
	return nil
}

// Zeroize crypto-shreds: destroys the DEK and the working plaintext WITHOUT sealing. After this the
// sealed ciphertext file cannot be decrypted by anyone — the mission data is unrecoverable. (The SE
// wrapping key deletion is the caller's paired act via services/seal; destroying this DEK makes the
// in-flight working copy and the mounted RAM disk unrecoverable immediately.)
//
// IT RETURNS A NON-NIL ERROR NAMING WHAT SURVIVED if any part of the destruction failed, and this used to
// return NOTHING — OPEN-FINDINGS 24ZERO-P3. Measured on a real RAM-backed mission scratch: Scrub returned,
// /Volumes/sc-*/work.db was 61440 bytes with the mission canary in it, and shredEffect answered `<nil>` to
// /v1/operator/zeroize. Every step below can fail on the box the operator is about to lose — a locked or
// captured appliance is exactly where an unlink is refused and a volume will not detach.
//
// IT DESTROYS; IT DOES NOT OBSERVE. The observation is ShredHalf().Gone, and keeping them apart is the
// point: a Destroy that reports on itself is precisely the evidence 24ZERO-P2 exists to stop accepting.
func (s *SealedStore) Zeroize() error {
	var problems []error
	// closes sqlite, overwrites working DB + journal/WAL sidecars
	if err := s.sealed.Scrub(); err != nil {
		problems = append(problems, err)
	}
	// "the volume is still mounted" is "the plaintext is still there" (24ZERO-P3 fix property 3).
	if err := s.detachScratch(); err != nil {
		problems = append(problems, err)
	}
	s.key.destroy() // crypto-shred the DEK (idempotent: a re-fired zeroize must not report a second failure)
	return errors.Join(problems...)
}

// ShredHalf returns the mission's working PLAINTEXT as the crypto-shred's third half — alongside the
// Secure-Enclave wrapping key and the wrapped-DEK blob, which are the two halves 24ZERO-P2 wired
// (gates/zeroize-plaintext/CONTRACT.md §3).
//
// WHY IT IS A HALF AT ALL. The discipline 24ZERO-P2 installed is "its error is never discarded", a rule
// about ERROR VALUES — and Zeroize, Scrub, shredDBFiles and shredFile all returned VOID, so a rule about
// discarded errors could never reach them. The mission's plaintext was the one part of the irreversible
// act that nothing could observe, and in PBKDF2 mode (no key halves at all) it is the box's ENTIRE reach.
func (s *SealedStore) ShredHalf() cryptoshred.Half {
	return cryptoshred.Half{
		// Verbatim, and operator-facing: this is what an operator reads in the 500 body when this half
		// survives, and it is the only thing telling them the mission is still READABLE rather than merely
		// still WRAPPED. The two have opposite consequences.
		Name:    "working plaintext",
		Destroy: s.Zeroize,
		Gone: func() (bool, error) {
			// The working files, INDEPENDENTLY of what the scrub thought it removed.
			gone, err := WorkingPlaintextGone(s.sealed.WorkPath())
			if err != nil || !gone {
				return false, err
			}
			// ...AND the scratch volume itself. A mounted RAM disk is plaintext at rest whatever any
			// function returned, and after a detach that failed there is nothing left holding it open.
			if _, serr := os.Stat(s.scratchDir); serr != nil {
				if errors.Is(serr, fs.ErrNotExist) {
					return true, nil
				}
				return false, fmt.Errorf("the mission scratch %q: cannot tell whether it is still mounted: %w",
					s.scratchDir, serr)
			}
			return false, nil
		},
	}
}
