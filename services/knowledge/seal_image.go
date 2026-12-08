package knowledge

// THE SEAL READS A FILE. IT NEVER ASKED WHETHER THAT FILE WAS THE DATABASE.
//
// OPEN-FINDINGS 24SPILL-P37 (HIGH, prover pass 105) and 24SPILL-P36 (HIGH, prover pass 104), gated
// together by gates/seal-image. Two questions, one line apart at seal_db.go's `os.ReadFile(s.workPath)`,
// and neither was ever asked:
//
//	24SPILL-P37  ARE THESE BYTES *THE* DATABASE?  store.go opens with journal_mode(WAL), so from that line
//	             on the database is work.db PLUS work.db-wal. Store.Close was db.Close(), and folding the
//	             WAL in is sqlite's IMPLICIT, CONDITIONAL, UNREPORTED last-connection checkpoint. A second
//	             process merely HOLDING an sqlite connection takes it away: sqlite skips it, REPORTS
//	             NOTHING, and Close() returns <nil>. Seal then encrypted a main file missing everything the
//	             session did, under the real mission key, and detachScratch destroyed the -wal three lines
//	             later.
//	24SPILL-P36  ARE THESE BYTES *A* DATABASE?  One forged sqlite_schema row whose `type` disagrees with
//	             its `sql`, and sqlite rejects the whole image. Every attestation is minted CORRECTLY, from
//	             memory, exactly as designed, and wrapped around bytes that can never be parsed again.
//	             ⭐ THE SEAL LAUNDERS CORRUPTION INTO AUTHENTICITY.
//
// ⭐ THEY ARE ONE STATEMENT'S TWO HALVES — *the bytes I am sealing are not the database* — and the reason
// they are fixed together is an interlock the builder measured in its own dry pass and the reviewer gated
// on (gates/seal-image/CONTRACT.md §1): the obvious P36 fix is `parseCheck(s.workPath)`, and SQLITE OPENS
// BY PATH. Under P37's condition a path-parse opens work.db AND work.db-wal, replays the WAL, finds a
// perfectly sound mission and answers CLEAN — about a database the seal does not capture.
//
// ═══ WHAT WAS MEASURED BEFORE ANY OF THIS WAS WRITTEN (p37_checkpoint_probe_test.go) ═══
//
// 🚨 THE OBVIOUS DISCRIMINATOR IS FALSE, AND SO IS THE SECOND-MOST-OBVIOUS ONE. On this host, against the
// product's own handle and a real separate /usr/bin/sqlite3 process:
//
//	holder                       PRAGMA wal_checkpoint(TRUNCATE)   the MAIN FILE ALONE afterwards
//	─────────────────────────────────────────────────────────────────────────────────────────────
//	nobody                       busy=0  log=0   ckpt=0            3 of 3 rows
//	connected, idle              busy=0  log=0   ckpt=0            3 of 3 rows   ← 24SPILL-P37's holder
//	inside an open READ TXN      busy=1  log=36  ckpt=36           3 of 3 rows   ← COMPLETE, and busy=1
//	read TXN pinned BEFORE the   busy=1  log=40  ckpt=28           0 of 4 rows, "database disk image is
//	  session's writes                                               malformed" — NOT EVEN A DATABASE
//
// ⭐ SO THE DISCRIMINATOR IS `ckpt == log` AND IT IS NEITHER `busy == 0` NOR `log == 0`. `busy` is about a
// LOCK and `log` is about the WAL's LENGTH; only `ckpt == log` is about whether every frame that was in the
// write-ahead log is now in the file about to be sealed. Both of the others refuse an HONEST mission the
// moment any reader happens to be inside a transaction, which is gates/seal-image §2 P5 — the same shape as
// the `os.Stat(workPath+"-wal")` discriminator the reviewer measured false before freezing an arm on it
// (CONTRACT §3.3), arriving one layer down.
//
// ⭐ AND THE FOURTH ROW IS THE INTERLOCK ARRIVING AS ONE MEASURED FACT: a partial checkpoint does not leave
// a SHORT database, it leaves a MALFORMED one. 24SPILL-P37's state IS 24SPILL-P36's artefact.
//
// ═══ THE SHAPE ═══
//
//  1. ⭐ THE CHECKPOINT IS ASKED FOR AND ITS STATUS IS READ (CONTRACT §3.2). It is taken by the LIVE HANDLE
//     inside Store.Close, because that is the only connection that can still do the work — H-b76-2's trap
//     inverted, and the opposite of P36's constraint one function away.
//  2. ⚠️ A WAIT IS NOT A REMEDY (§3.5). Nothing here blocks on a lock: a busy TRUNCATE is answered, not
//     waited on. `VACUUM INTO` needs no checkpoint lock at all, and it recovered every row in 1.3–3.3 ms in
//     exactly the states where the checkpoint could not (measured, Q3/Q4).
//  3. ⭐ THE PARSE CERTIFIES THE BYTES, NOT THE PATH (§3.1). `pt` is materialised and asked to parse. The
//     builder's own Q3 measured the path shape being defeated by the same writer it was written against
//     (DIRECTION B: forged before the read, restored after ⇒ the permanent brick sealed with the check
//     GREEN). After Store.Close nothing holds a lock on workPath, so a second read of that path is a claim
//     about a different byte string from the one being encrypted.
//  4. ⚠️ AND THE PARSE MUST NOT ITSELF SPILL (§3.4). `?mode=ro` — the DSN a read-only check obviously
//     reaches for — is the one that LEAVES -wal/-shm standing after close, because a read-only connection
//     cannot delete files it opened. `?mode=ro&immutable=1` creates nothing AND is the semantically correct
//     question, because Seal captures the main file only. Both temporaries are named in dbSidecars, so
//     shredDBFiles destroys them and WorkingPlaintextGone looks for them BY CONSTRUCTION rather than by a
//     remembered extra call — which is the caveat the builder's own Q4 recorded against this shape.
//  5. 🚨 REFUSING IS NOT AN ANSWER ON ITS OWN, AND Seal's OWN COMMENT SAYS SO: refusing "would leave the
//     mission's plaintext unsealed and unshredded on the scratch, which is a worse answer". So a refusal
//     here is JOINED into Seal's return AFTER the ciphertext has landed and the plaintext has been
//     shredded, exactly as the record mark's and the commitment's failures already are. The operator gets
//     the sentence AT THE TIME; the bytes are preserved; nothing survives on the scratch.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
)

// The two files this mechanism may create beside the working DB. Both are mission PLAINTEXT and both are
// members of dbSidecars, so the destruction (shredDBFiles) and the observation (WorkingPlaintextGone) reach
// them without either being told about them.
const (
	// sealRecoverSuffix holds a recovered serialization of the database when the checkpoint could not fold
	// every frame in. It is what Seal encrypts in that case.
	sealRecoverSuffix = "-recovered"
	// sealCheckSuffix holds the materialisation of the exact bytes being sealed, so the parse is a claim
	// about THEM and not about a path a second process still owns.
	sealCheckSuffix = "-sealcheck"
)

// applianceDataTables are the two tables the mission's own content lives in. An image that parses but does
// not declare them is not this mission's database, whatever else it is.
var applianceDataTables = []string{"record", "corpus_chunk"}

// walFoldIn is sqlite's own answer to "is the file I am about to seal the database I just closed", plus
// what this appliance did about it when the answer was no.
//
// ⭐ IT IS A RECORD OF AN ACT, NOT AN OBSERVATION OF A FILE. gates/seal-image §5 is explicit that no arm
// observes work.db-wal, and this type deliberately holds no size, no path and no existence flag: the
// question is what sqlite MOVED, and -wal's existence and length are host- and driver-dependent (§3.3).
type walFoldIn struct {
	// asked is whether the checkpoint was requested at all. A zero walFoldIn is "nobody asked", which is
	// the pre-24SPILL-P37 state and is reported as such rather than as success.
	asked bool
	busy  int64
	log   int64
	ckpt  int64
	// err is the checkpoint statement's own failure. A checkpoint that could not even be issued is not a
	// checkpoint that succeeded, and this is the field that stops it reading as one.
	err error
	// recoveredPath is set when the fallback materialised a complete image, and is what Seal then reads.
	recoveredPath string
	recoverErr    error
}

// whole reports whether every frame that was in the write-ahead log is now in the main file.
//
// ⭐ ckpt == log IS THE WHOLE OF IT, AND THE TWO CHEAPER READINGS ARE BOTH WRONG — see the file comment's
// matrix. sqlite answers (-1, -1) for a database that is not in WAL mode at all, and -1 == -1 is the right
// answer there too: there was no write-ahead log, so nothing was left out of the image.
func (w walFoldIn) whole() bool { return w.asked && w.err == nil && w.ckpt == w.log }

// image is the path Seal must read: the recovered serialization if one was needed, otherwise the working
// file itself.
func (w walFoldIn) image(workPath string) string {
	if w.recoveredPath != "" {
		return w.recoveredPath
	}
	return workPath
}

// report is the operator's sentence when the image could not be made whole, and NIL when it could. It is
// joined into Seal's return rather than returned from Store.Close, because SealedStore.Close is
// Store.Close → Seal → detachScratch: an error out of the first of those skips the seal, skips the shred
// and leaves the mission's plaintext on a mounted RAM volume.
func (w walFoldIn) report(sealedPath string) error {
	switch {
	case !w.asked:
		return fmt.Errorf("sealed at rest, but NO WAL CHECKPOINT WAS TAKEN before the working database was "+
			"read — this appliance cannot say whether %q holds everything this mission committed "+
			"(24SPILL-P37)", sealedPath)
	case w.err != nil:
		return fmt.Errorf("sealed at rest, but THE WAL CHECKPOINT COULD NOT BE ASKED FOR, so this appliance "+
			"cannot say whether %q holds everything this mission committed (24SPILL-P37): %w", sealedPath, w.err)
	case w.whole():
		return nil
	case w.recoveredPath != "" && w.recoverErr == nil:
		return nil
	default:
		return fmt.Errorf("sealed at rest, but THE WORKING DATABASE COULD NOT BE MADE WHOLE BEFORE IT WAS "+
			"SEALED: of %d page(s) in this mission's write-ahead log, sqlite could move only %d into the file "+
			"that was encrypted, and a recovered copy could not be taken either (%v). Something else held an "+
			"sqlite connection to the mission's working database across this shutdown — ⚠️ IT NEED NOT HAVE "+
			"WRITTEN ANYTHING, and on this appliance nothing but this process should have been connected at "+
			"all. What %q is missing is what this session did (24SPILL-P37)",
			w.log, w.ckpt, w.recoverErr, sealedPath)
	}
}

// foldWalIntoImage is 24SPILL-P37's fix, and it runs on the LIVE HANDLE because no later caller can.
//
// ⚠️ IT NEVER RETURNS AN ERROR AND THAT IS DELIBERATE. Its caller is Store.Close, whose error skips the
// seal, the shred and the teardown. What it returns is a REPORT, which Seal joins into the operator's
// answer after the mission has been made safe.
func (s *Store) foldWalIntoImage(ctx context.Context) walFoldIn {
	f := walFoldIn{asked: true}
	// TRUNCATE rather than PASSIVE: it is the mode that also resets the log, so the honest path leaves no
	// write-ahead log for the next boot to replay. Its REFUSAL to reset (busy=1) is not a failure to fold
	// in — that is what ckpt == log is read for, and reading `busy` instead would refuse honest missions.
	if err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&f.busy, &f.log, &f.ckpt); err != nil {
		f.err = err
	}
	if f.whole() {
		return f
	}
	// THE FALLBACK, AND IT IS NOT A WAIT (§3.5). VACUUM INTO reads through this connection — which sees the
	// write-ahead log — and writes a complete standalone database that needs no checkpoint lock and carries
	// no sidecars. Measured recovering 4 of 4 rows in 3.3 ms from the state where the checkpoint moved 28 of
	// 40 pages and left an image sqlite called malformed.
	if s.path == "" {
		f.recoverErr = errors.New("this store does not know its own path")
		return f
	}
	recovered := s.path + sealRecoverSuffix
	// A stale one is shredded rather than removed: it is a previous attempt's mission plaintext.
	if err := shredFile(recovered); err != nil {
		f.recoverErr = err
		return f
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO '`+strings.ReplaceAll(recovered, "'", "''")+`'`); err != nil {
		f.recoverErr = err
		return f
	}
	f.recoveredPath = recovered
	return f
}

// imageFoldIn is the accessor Seal reads, bound the way recordMark and corpusMark are — a func rather than
// a value, because an online corpus reopen replaces the served *Store and a value captured at open would go
// on describing a store that is no longer serving.
func (s *Store) imageFoldIn() (walFoldIn, bool) {
	s.foldMu.Lock()
	defer s.foldMu.Unlock()
	return s.fold, s.fold.asked
}

func (s *Store) setImageFoldIn(f walFoldIn) {
	s.foldMu.Lock()
	s.fold = f
	s.foldMu.Unlock()
}

// certifySealedImage is 24SPILL-P36's fix, and it certifies THE BYTES.
//
// ⭐ `pt` IS THE ARGUMENT AND A PATH IS NOT, which is the whole difference between this and the shape the
// builder's own dry pass measured being defeated (CONTRACT §3.1, §6.3). `pt` has already been read; it is
// what Encrypt will be handed; nothing any other process does to the scratch from here changes it. The
// materialisation exists only because sqlite parses files and not byte slices, and it is destroyed before
// this function returns.
//
// 🚨 THE STATEMENT IS THE SCHEMA READ, AND WHICH STATEMENT IT IS WAS MEASURED RATHER THAN REASONED
// (§6.2, p36_seal_parse_probe_test.go's matrix). `sql.Open` alone and `PRAGMA schema_version` are BOTH
// 100 % BLIND over the forged image — the second of those is a coherent fix satisfying every word of
// 24SPILL-P36 (P-a), and it is gates/seal-image §6.8's first owed mutant for exactly that reason. sqlite
// defers the schema parse until something needs it; reading sqlite_schema's rows is what needs it.
func certifySealedImage(pt []byte, workPath string) error {
	check := workPath + sealCheckSuffix
	if err := shredFile(check); err != nil {
		return fmt.Errorf("the image about to be sealed could not be certified, because a previous "+
			"certification's copy could not be destroyed first: %w", err)
	}
	if err := os.WriteFile(check, pt, 0o600); err != nil {
		return fmt.Errorf("the image about to be sealed could not be certified: %w", err)
	}
	cerr := parseCertify(check)
	// ⚠️ SHREDDED WHETHER OR NOT THE PARSE SUCCEEDED, and its failure is JOINED rather than replacing the
	// verdict: a certification that refused AND left a plaintext copy of the mission on the scratch would
	// have answered an availability finding by opening a confidentiality one (docs/00 §1).
	return errors.Join(cerr, shredFile(check))
}

// sealScratchCopies is HOW MANY COPIES OF THE MISSION THE SCRATCH MUST CARRY AT THE SEAL'S PEAK, and it is
// the number 24SPILL-P40 exists because nobody wrote down.
//
// TWO. certifySealedImage above materialises the exact bytes being sealed as a file, because sqlite parses
// files and not byte slices (24SPILL-P36's fix, and `pt` rather than a path is the whole of that finding),
// and it does so on the SAME fixed-size RAM scratch the mission is being served from. So at that instant
// the volume holds the working database AND a second full copy of it.
//
// ⚠️ IT IS A RATIO AND NOT A SIZE. Nothing here reads provisionScratchMB and nothing asserts a percentage:
// the requirement is expressed against the volume the mission is actually on, so it survives the appliance's
// scratch constant moving in either direction.
//
// ⚠️ AND THE THIRD COPY IS NOT COUNTED, DELIBERATELY. foldWalIntoImage writes a recovered serialization
// beside the working DB when the write-ahead log could not be folded in — a 3× peak — but that limb fires
// only when something ELSE held an sqlite connection across the shutdown, which is already an anomaly this
// seal reports through ferr. Pricing every mission at 3× would cost a third of every box's capacity to
// insure against a state that is itself a reported fault. It is recorded in REPORT-seal-space-builder.md as
// a residual rather than left to be discovered.
const sealScratchCopies = 2

// workingSetBytes is what the mission's working files occupy on the scratch right now — the main file and
// every sidecar or appliance working copy dbWorkingSet knows about, which is the one list the destruction
// and the observation already share.
func workingSetBytes(path string) int64 {
	var n int64
	for _, p := range dbWorkingSet(path) {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			n += fi.Size()
		}
	}
	return n
}

// refuseCorpusThisMissionCannotSeal is 24SPILL-P40's fix, and it is a REFUSAL AT THE PROMOTION rather than
// a smaller seal (gates/seal-space/CONTRACT.md §2 P4, §3.10).
//
// ⭐ AN HONEST MISSION WITH NOTHING WRONG WITH IT WAS ACCEPTED BY THE APPLIANCE AND THEN ACCUSED BY IT AT
// EVERY SHUTDOWN FOR THE REST OF ITS LIFE. Measured by prover pass 107 on a 32 MB scratch: 4 000 chunks
// (16.7 % of the volume) sealed clean; 12 000 chunks (49.7 %) were accepted at this promotion and then
// answered "the image about to be sealed could not be certified: write …-sealcheck: no space left on
// device" at every shutdown thereafter. The seal itself completed, so what that costs is not data — it is a
// FALSE ACCUSATION and a halved capacity, and docs/00 §5's answer to the sentence itself is that "no space
// left on device" plus an internal temp path is a fact about the appliance's own sizing, not about the
// operator's mission.
//
// ⭐ SO THE ANSWER IS GIVEN WHERE THE OPERATOR IS STILL ASKING. "This corpus is too large for this box's
// scratch", said at the ingest, is honest and timely, and CONTRACT §2 P4 names it as in contract; what is
// out of contract is accepting the corpus and then failing at every shutdown. It is fail-closed exactly like
// every other refusal in ReopenCorpus: the old store has not been touched and is still serving.
//
// ⚠️ WHAT IT CANNOT SEE IS THE RECORD'S GROWTH. The rows a mission appends after this promotion are written
// to the same working DB and nothing re-asks this question, so a mission accepted here can still outgrow its
// scratch through use. That is priced in the REPORT rather than silently claimed covered.
func refuseCorpusThisMissionCannotSeal(scratchDir, oldWork string, corpusBytes int64) error {
	available, ok := availableBytes(scratchDir)
	if !ok {
		// readBound's direction, for readBound's reason and not by analogy: this is the volume decision for
		// an OPERATOR-SUPPLIED artefact, and "I could not establish it" is not permission to promote a
		// mission this box may then be unable to seal.
		return fmt.Errorf("knowledge: reopen: the free space on the mission's working volume %q could not be "+
			"read, so it cannot be shown that a corpus of %d bytes is one this box would be able to SEAL "+
			"(24SPILL-P40). Refusing at the promotion, where the mission that is serving is untouched, rather "+
			"than at a shutdown that has no way back", scratchDir, corpusBytes)
	}
	// The working files this promotion is REPLACING come back when the swap commits (shredDBFiles(oldWork)
	// below), so they are headroom rather than occupancy. Without this a re-ingest of a similar-sized corpus
	// onto a healthy mission would be refused for space the promotion itself is about to release.
	need := corpusBytes * sealScratchCopies
	if available+workingSetBytes(oldWork) >= need {
		return nil
	}
	return fmt.Errorf("knowledge: reopen: THIS CORPUS IS TOO LARGE FOR THIS MISSION'S SCRATCH, and this is "+
		"the moment to say so. The ingested corpus is %d bytes; sealing it needs room on %q for the corpus "+
		"AND a second full copy of it (%d bytes in all) at the instant of the seal, because the image is "+
		"certified as a database before it is encrypted (24SPILL-P36) and that certification is a copy on "+
		"this same volume. There are %d bytes to work with.\n"+
		"WHAT THIS MEANS: nothing is wrong with the corpus and nothing is wrong with this box. The mission "+
		"that is serving has NOT been touched and is still serving — this refusal costs the promotion and "+
		"nothing else. An appliance that accepted this corpus would answer \"no space left on device\" at "+
		"EVERY shutdown for the rest of the mission's life, about an internal path the operator has no way "+
		"to act on (24SPILL-P40).\n"+
		"RECOVERY: ingest a corpus this box can seal. The mission's scratch is sized by the appliance when "+
		"the mission is provisioned and is not an operator setting on this build, so a larger corpus needs a "+
		"box provisioned with a larger scratch — which is a provisioning decision, made where the appliance "+
		"is built, and not something this refusal can carry out.",
		corpusBytes, scratchDir, need, available+workingSetBytes(oldWork))
}

// parseCertify asks sqlite the question §2 P2 is written in: is this a database this product can open?
//
// ⭐ AND THEN IT ASKS WHETHER THE MISSION CAN BE READ OUT OF IT, WHICH IS A DIFFERENT QUESTION AND WAS THE
// WHOLE OF 24SPILL-P38 (gates/seal-readback). The schema read below is bounded by the DOMAIN of its
// statement: sqlite_schema lives on the schema pages, so it reads 1 page in 61 of a 250 KB mission and 1 in
// 2 470 of a 10 MB one. ⭐ THE SEAL CERTIFIED THE TABLE OF CONTENTS, NOT THE BOOK.
func parseCertify(path string) error {
	// immutable=1 promises sqlite there is no other connection, so it neither creates nor deletes a sidecar
	// and never replays a write-ahead log — which is also the semantically correct question here, because
	// Seal captures the main file and only the main file (§3.4, dry-pass Q5).
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return unopenableImage()
	}
	defer func() { _ = db.Close() }()

	if derr := certifyImageDeclaresTheMission(db); derr != nil {
		return derr
	}
	// ⭐ AND THIS IS ADDED TO THE TWO READINGS ABOVE AND REPLACES NEITHER (24SPILL-P38 (P-b),
	// gates/seal-readback/CONTRACT.md §2 P3). THE FOUR PAYLOAD CLASSES HAVE FOUR DETECTORS AND NO TWO OF
	// THEM NEST — measured, not reasoned:
	//
	//	a forged sqlite_schema row      the schema read DETECTS   ·  quick_check DETECTS
	//	two bytes on a data leaf        the schema read BLIND     ·  quick_check DETECTS   ← 24SPILL-P38
	//	DROP TABLE record               the membership DETECTS    ·  quick_check BLIND, it answers "ok"
	//	a well-formed foreign index     both BLIND                ·  the inventory custody's question
	//
	// So the membership test above is NOT redundant with this one: `DROP TABLE record` leaves a database
	// quick_check calls "ok" (measured by the gate's own fixture before it plants it), and a fix that had
	// swapped one statement for the other would have closed 24SPILL-P38 and reopened 24SPILL-P36's other half.
	return certifyImageReadsOut(db)
}

// certifyImageDeclaresTheMission is 24SPILL-P36's reading, MOVED INTO A FUNCTION OF ITS OWN AND OTHERWISE
// UNTOUCHED — not one byte of it changed, deliberately.
//
// ⚠️ THE SHAPE IS CHOSEN BY THE EXAM AND THE REASON IS RECORDED BECAUSE IT IS NOT AN IMPROVEMENT TO THE
// PRODUCT. gates/seal-image's g-img-b-the-parse-is-asked-as-pragma-schema_version anchors on this block
// ENDING at its `return nil`, and 24SPILL-P38's fix had to add a second reading after it. Appending inside
// parseCertify rewrote that terminal statement and ROTTED the mutant — measured, `--verify-applies`, not
// feared. Lifting the block out whole leaves the anchor byte-identical. ⭐ H-r46-1 / REVIEW-r74: where a fix
// can hold the property without spending a reviewer's re-authoring, it should — the same fork seal_db.go's
// shred/commitment ordering settled the same way.
//
// ⚠️ AND THAT IS NOT THE SAME AS SAYING g-img-b IS UNHARMED. It applies again; whether it still REDS is a
// question about EFFECT and not about anchors, and REPORT-seal-readback-builder.md §5 answers it by running
// it rather than by arguing about it.
func certifyImageDeclaresTheMission(db *sql.DB) error {
	rows, qerr := db.QueryContext(context.Background(), `SELECT type, name FROM sqlite_schema`)
	if qerr != nil {
		return unopenableImage()
	}
	defer func() { _ = rows.Close() }()

	declared := map[string]bool{}
	for rows.Next() {
		var kind, name string
		if serr := rows.Scan(&kind, &name); serr != nil {
			return unopenableImage()
		}
		if kind == "table" {
			declared[name] = true
		}
	}
	if rerr := rows.Err(); rerr != nil {
		return unopenableImage()
	}
	for _, want := range applianceDataTables {
		if !declared[want] {
			return fmt.Errorf("knowledge: THE IMAGE THIS SEAL WAS ABOUT TO ENCRYPT IS NOT THIS MISSION'S "+
				"DATABASE: it parses, and it does not declare the table this appliance keeps its %s in "+
				"(24SPILL-P36). %s", missionTableRole(want), imageRecoveryAdvice())
		}
	}
	return nil
}

// certifyImageReadsOut is 24SPILL-P38's fix: it asks whether the mission can still be READ OUT of the image
// about to be encrypted, over every page of it rather than over its table of contents.
//
// 🚨 THE SPELLING IS THE FIX, AND THE OBVIOUS SPELLING IS 100 % BLIND WHILE LOOKING EXACTLY LIKE IT. Measured
// at HEAD through this product's own driver over this exact payload (p38_image_domain_probe_test.go, the
// builder's dry pass at 72147b87 §3.1):
//
//	QueryRow(`PRAGMA quick_check`).Scan(&s); if err != nil   BLIND     err=<nil>, and the row is the report
//	the SAME statement, comparing the ROW to "ok"            DETECTS
//	every row read                                           DETECTS   2 rows, then rows.Err() is the engine's
//	CONTROL — the honest image                                         one row, "ok"
//
// ⭐ SQLITE'S INTEGRITY PRAGMAS DO NOT FAIL. THEY RETURN PROSE IN A ROW — one per problem, and the single
// string "ok" when there is none. So the verdict here is the ROW'S VALUE; an answer of NO rows is a refusal,
// because a check that returned nothing is not a check that passed; and rows.Err() is read as well, because
// on this payload the walk itself ends in the engine's own error partway through the report.
//
// ⚠️ AND NOTHING IT READS IS EVER EMITTED. quick_check's prose is sqlite's own words about sqlite's own
// b-trees ("Tree 7 page 15: btreeInitPage() returns error code 11"), and docs/00 §5 is "no terminal, ever …
// NOT IN AN ERROR MESSAGE". The lines are COUNTED and the count is what the operator is told — the same
// decision unopenableSealedMission already makes one function down, arriving at the second seam.
func certifyImageReadsOut(db *sql.DB) error {
	rows, qerr := db.QueryContext(context.Background(), `PRAGMA quick_check`)
	if qerr != nil {
		return imageCouldNotBeRead()
	}
	defer func() { _ = rows.Close() }()

	faults, answers := 0, 0
	for rows.Next() {
		var line string
		if serr := rows.Scan(&line); serr != nil {
			return imageCouldNotBeRead()
		}
		answers++
		if strings.TrimSpace(line) != "ok" {
			faults++
		}
	}
	// ⭐ WHAT WAS FOUND IS REPORTED BEFORE THE FACT THAT THE WALK BROKE OFF, and that order is deliberate.
	// On this payload the pragma reports two problems and THEN ends in the engine's own error, so a function
	// that let the broken-off walk overwrite the count would tell the operator "I could not finish" when it
	// had in fact found the damage and could say how much. docs/00 §3, "the system reports its own truth".
	if faults > 0 {
		return imageDoesNotReadOut(faults)
	}
	if rerr := rows.Err(); rerr != nil {
		// Nothing was reported and the report itself broke off. That is not "no problems found" —
		// 24SPILL-P28's own sentence is the rule: "I could not establish it" is never "nothing was changed".
		return imageCouldNotBeRead()
	}
	if answers == 0 {
		return imageCouldNotBeRead()
	}
	return nil
}

// imageDoesNotReadOut is the sentence for an image that parses, declares every table this mission keeps its
// content in, and whose pages this appliance cannot walk. It is 24SPILL-P38's operator-facing half.
//
// 🚨 IT CARRIES NONE OF THE ENGINE'S OWN WORDS AND IT NAMES NO DESTRUCTION. The count is this appliance's own
// observation; quick_check's prose is sqlite's (docs/00 §5). And gates/corpus-address §2 P2's ⭐ a refusal
// with no route back is a destruction with better manners — imageRecoveryAdvice is what stands in its place.
func imageDoesNotReadOut(faults int) error {
	return fmt.Errorf("knowledge: THE IMAGE THIS SEAL WAS ABOUT TO ENCRYPT IS THIS MISSION'S DATABASE AND "+
		"THIS APPLIANCE CANNOT READ THE MISSION OUT OF IT (24SPILL-P38). It parses and it declares every "+
		"table this mission's content lives in — which is why the seal used to report this shutdown CLEAN — "+
		"but %d of the checks this appliance makes over the whole file came back wrong, so the pages the "+
		"corpus and the record actually live on cannot all be walked. The mission's working database on the "+
		"RAM scratch was damaged while the mission was live; ⚠️ TWO BYTES AT ONE OFFSET IS ENOUGH, and that "+
		"needed no mission key, no DEK and no decryption, only write access to the scratch — or a failing "+
		"scratch and no attacker at all. %s", faults, imageRecoveryAdvice())
}

// imageCouldNotBeRead is the sentence for the case where the reading itself did not finish — the pragma
// could not be asked, answered nothing, or broke off partway through its own report.
//
// ⭐ IT IS A REFUSAL AND NOT A PASS, which is the half a check of this shape loses first. 24SPILL-P28's own
// sentence is the rule this follows: "I could not establish it" is never "nothing was changed".
func imageCouldNotBeRead() error {
	return fmt.Errorf("knowledge: THE IMAGE THIS SEAL WAS ABOUT TO ENCRYPT COULD NOT BE CHECKED THROUGH TO "+
		"THE END (24SPILL-P38). It parses and it declares every table this mission's content lives in, and "+
		"then this appliance's read of the whole file stopped before it had an answer — so this shutdown is "+
		"NOT being reported as clean, because an appliance that could not establish that the mission is "+
		"readable has not established that it is. %s", imageRecoveryAdvice())
}

// unopenableImage is the sentence for an image sqlite will not parse.
//
// 🚨 IT CARRIES NONE OF THE ENGINE'S OWN WORDS, AND THAT IS docs/00 §5 BY NAME: "no terminal, ever. Not in
// the recovery UI, NOT IN AN ERROR MESSAGE, not as a stack trace leaking through a failure path."
// 24SPILL-P36 measured the operator receiving "database disk image is malformed: malformed database schema
// (sc_img_p36_mismatch) (11)" verbatim. That sentence names no act the operator can take and nothing that
// happened to their box.
func unopenableImage() error {
	return fmt.Errorf("knowledge: THE IMAGE THIS SEAL WAS ABOUT TO ENCRYPT IS NOT A DATABASE THIS PRODUCT "+
		"CAN OPEN (24SPILL-P36). The mission's working database on the RAM scratch was altered while the "+
		"mission was live, in a way that makes sqlite reject the whole file — ⚠️ ONE ROW IN ITS TABLE OF "+
		"CONTENTS IS ENOUGH, and it needed no mission key, no DEK and no decryption, only write access to "+
		"the scratch. %s", imageRecoveryAdvice())
}

// imageRecoveryAdvice is the half a refusal owes the operator: what actually happened to their data, and
// what is true about the artefact they are holding.
//
// ⭐ IT DOES NOT TELL THEM TO DELETE ANYTHING. Prover pass 105 measured the refused artefact still carrying
// the operator's corpus and sixteen schema objects under the same key, while the refusal one seam over
// instructed them to remove it. A refusal with no route back is a destruction with better manners
// (gates/corpus-address §2 P2), and this one at least does not name the destruction as the route.
func imageRecoveryAdvice() string {
	return "THE SEAL WAS STILL WRITTEN AND THE MISSION'S PLAINTEXT WAS STILL DESTROYED: the bytes are " +
		"preserved at rest under this mission's own key, and they still hold the corpus that was " +
		"provisioned — what this refusal says is that this appliance cannot open them again, so it will " +
		"not report the shutdown as clean. This is the state docs/02 L5.6's recovery shell exists for " +
		"(Repair / Restart / Zeroize, always alive, no terminal); L5.6 is Track B and not built, so there " +
		"is no in-product act that returns this mission today."
}

// missionTableRole names an appliance table in the operator's words rather than sqlite's.
func missionTableRole(table string) string {
	if table == "record" {
		return "record of what it has done"
	}
	return "provisioned corpus"
}

// engineImageSentences are sqlite's own words for "I will not parse this file". They are used HERE, once,
// to CLASSIFY — and they are never emitted. 24SPILL-P36 measured every one of them reaching the operator.
var engineImageSentences = []string{
	"database disk image is malformed",
	"malformed database schema",
	"file is not a database",
	"file is encrypted or is not a database",
}

// unopenableSealedMission is what the boot says when the working store inside a sealed artefact will not
// open. It is 24SPILL-P36's other half: the seal now refuses at the time, but every box in the field that
// was ALREADY sealed in this state boots into this line, and at HEAD that line handed over the engine's
// sentence verbatim (docs/00 §5 forbids it by name).
//
// ⭐ THE UNDERLYING ERROR IS READ AND NOT REPEATED. Classifying on it is this appliance deciding what
// happened; printing it is this appliance making the operator read a database engine's diagnostics on the
// worst morning of a deployment.
func unopenableSealedMission(sealedPath string, err error) error {
	msg := err.Error()
	for _, s := range engineImageSentences {
		if strings.Contains(msg, s) {
			return fmt.Errorf("knowledge: sealed mission %q REFUSES to open: the database inside it is not one "+
				"this product can parse (24SPILL-P36). It decrypted correctly and it is authentic — the record "+
				"checkpoint, the corpus attestation, the generation and the mission commitment are all intact and "+
				"valid — so what is wrong with it was wrong BEFORE it was encrypted, on the RAM scratch, while the "+
				"mission was live. ⚠️ ONE ROW IN ITS TABLE OF CONTENTS IS ENOUGH, and that needed no mission key, "+
				"no DEK and no decryption, only write access to the scratch.\n"+
				"⚠️ THE CORPUS THAT WAS PROVISIONED IS STILL IN THESE BYTES. Do not remove %q: this refusal is "+
				"not a diagnosis that the artefact is empty, it is this appliance saying it cannot open it, and "+
				"the two are different. This is the state docs/02 L5.6's recovery shell exists for (Repair / "+
				"Restart / Zeroize, always alive, no terminal); L5.6 is Track B and not built, so there is no "+
				"in-product act that returns this mission today.", sealedPath, sealedPath)
		}
	}
	// Anything else — a permission, a missing scratch, a disk — is not this finding, and inventing a
	// 24SPILL-P36 sentence for it would be worse than the wrapper it replaced.
	return fmt.Errorf("knowledge: open working store: %w", err)
}
