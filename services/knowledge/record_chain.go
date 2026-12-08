package knowledge

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
)

// Tamper-evidence for the append-only record (24REC-P1 arm a + 24REC-P2). SQLite triggers block
// UPDATE/DELETE (DML) but NOT DDL: a DROP TRIGGER+DELETE or DROP TABLE destroys the trail and Open silently
// recreates it empty. Prevention at the storage layer is impossible; DETECTION is the design. TWO mechanisms
// compose, because one alone has a blind spot the other covers (audit F1, 2026-07-27):
//
//  1. Per-row HASH CHAIN — row_hash = SHA256(seq ‖ id ‖ time_unix_ns ‖ kind ‖ class ‖ data ‖ prev_hash).
//     Catches MIDDLE-row deletion, reordering, and edits (they break continuity). But it CANNOT see a full
//     WIPE (0 rows reads as a cold appliance) or TAIL-TRUNCATION (deleting the newest rows leaves a
//     self-consistent chain with count==lastSeq) — both leave a valid-looking surviving chain.
//  2. Out-of-table ANCHOR (24REC-P2) — a (count, tail_hash) high-water mark in a SEPARATE table, updated
//     atomically with each Append, MAC-tagged. VerifyRecord cross-checks the walked chain against it, so an
//     empty/short record fails when the anchor attests N rows existed. This closes the wiped==cold and
//     tail-truncation holes the chain alone missed.
//
// HONEST LIMIT: with no MAC key (the unsealed store today) the anchor is STRUCTURAL — it catches an attacker
// who truncates/wipes `record` but does NOT also rewrite the anchor row. A DDL attacker who rewrites BOTH,
// with no external key, returns the store to the cold-shaped state. The sealed mission key MAC-ing the anchor
// (24WIRE-P1) authenticates a PRESENT anchor, so it defeats a FORGED/rewritten one — but NOT a DELETED one on
// its own: VerifyRecord's `!present` branch judges absence before the MAC is read. The DROP-both case on a
// keyed store is closed by a persisted genesis anchor + the out-of-record-table record_keyed marker (24REC-P3,
// InstallAnchorKey/ensureKeyedGenesis): a cold keyed store reads present=true, a WIPED one reads present=false
// with the surviving marker attesting the store was keyed — so absence is tamper, not cold. The L2.3 seal is
// the at-rest confidentiality backstop (docs/00 §3); it and the anchor compose, neither replaces the other.

const genesisPrevHash = "" // the row before the first row hashes over an empty prev

// chainRow computes a row's hash over its immutable fields + the previous row's hash.
func chainRow(seq int64, id string, timeNS int64, kind, class string, data []byte, prevHash string) string {
	h := sha256.New()
	var num [8]byte
	binary.BigEndian.PutUint64(num[:], uint64(seq))
	h.Write(num[:])
	h.Write([]byte(id))
	binary.BigEndian.PutUint64(num[:], uint64(timeNS))
	h.Write(num[:])
	h.Write([]byte(kind))
	h.Write([]byte(class))
	h.Write(data)
	h.Write([]byte(prevHash))
	return hex.EncodeToString(h.Sum(nil))
}

// anchorMACKey is the key that authenticates the record anchor (24REC-P2). When nil (the unsealed store
// today), the anchor is written with a fixed structural tag and provides STRUCTURAL detection only — it
// catches an attacker who truncates/wipes the record but does not also REWRITE the anchor row. When the
// sealed mission key is present (24WIRE-P1), InstallAnchorKey installs it and the anchor is HMAC-authenticated,
// so a present anchor cannot be FORGED. The MAC does NOT by itself defeat an attacker who DELETES the anchor:
// absence is adjudicated before the MAC is read. The genesis anchor + record_keyed marker (24REC-P3) close
// that DELETE-both hole on a keyed store. The key is process-local, never persisted in the DB.
var _ = "anchor" // keep gofmt anchor for the block below

// anchorMAC computes the anchor's authentication tag over (count, tail_hash). With a key it is HMAC-SHA256;
// with no key it is a plain SHA256 STRUCTURAL tag (unforgeable-to-a-naive-attacker, not to a DDL attacker
// who recomputes it — that gap closes when the mission key wires, 24REC-P2/24WIRE-P1).
func (s *Store) anchorMAC(count int64, tailHash string) string {
	var num [8]byte
	binary.BigEndian.PutUint64(num[:], uint64(count))
	if s.anchorKey != nil {
		m := hmac.New(sha256.New, s.anchorKey)
		m.Write(num[:])
		m.Write([]byte(tailHash))
		return "hmac:" + hex.EncodeToString(m.Sum(nil))
	}
	h := sha256.New()
	h.Write(num[:])
	h.Write([]byte(tailHash))
	return "struct:" + hex.EncodeToString(h.Sum(nil))
}

// InstallAnchorKey installs the MAC key that authenticates the record anchor (called by the sealed store once
// the mission key is available, 24WIRE-P1). Until then the anchor is structural-only. On the FIRST keying of a
// store it also persists the keyed marker + genesis anchor (24REC-P3, ensureKeyedGenesis) so a later
// anchor-absence on this keyed store is detectable as tamper rather than read cold. It is called on every open
// of a keyed store (provision re-installs the mission key each open); after the first it is idempotent — it
// NEVER re-writes the genesis, so a wiped anchor stays absent and detectable.
//
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE (OPEN-FINDINGS 24SPILL-P43, gates/engine-words-seam §2 P1;
// docs/00 §5). ⚠️ THIS ONE IS NOT WHAT THE FINDING MEASURED AND IT LEAKS ANYWAY, which is the finding's own
// law arriving a second time inside the fix for it: a census over EVERY damageable b-tree page of an honest
// mission (27 pages, builder's probe) found this method handing the operator
//
//	record keyed-marker read: database disk image is malformed (11)
//
// on the page record_keyed lives on — a page the gate's two damage sites never touch. It reads record_keyed
// and record_anchor on EVERY OPEN OF EVERY KEYED STORE, which is every boot of every sealed mission, so it
// is on the operator's path more often than any reader is.
func (s *Store) InstallAnchorKey(key []byte) error {
	s.anchorKey = append([]byte(nil), key...)
	return withheldEngineWords(roleRecord, s.ensureKeyedGenesis(context.Background()))
}

// keyedMarkerMAC authenticates the record_keyed marker over a fixed domain label with the installed anchor key.
// Its presence — not this tag — drives the tamper decision (a forged marker only helps the defender, by making
// a store LOOK keyed); the MAC is retained so a forged/absent-key marker can be distinguished if ever needed.
func (s *Store) keyedMarkerMAC() string {
	m := hmac.New(sha256.New, s.anchorKey)
	m.Write([]byte("sc-record-keyed:v1"))
	return "hmac:" + hex.EncodeToString(m.Sum(nil))
}

// rowQueryer is the single-row read both *sql.DB and *sql.Tx provide. The anchor and the keyed marker are
// read through it so the same code can ask the QUESTION OF THE TRANSACTION that is about to extend the
// record, rather than of a second pool connection that is looking at a different moment. That distinction is
// the whole of anchorAgreementTx below: a check-then-use whose check reads a DIFFERENT object from the one
// the use writes has checked nothing.
type rowQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// keyedMarkerPresent reports whether the record_keyed marker row exists — i.e. whether this store was ever
// committed to keyed (authenticated) mode. It survives a DROP TABLE record / DROP TABLE record_anchor (separate
// table), which is exactly what lets VerifyRecord tell a WIPED keyed store from a genuinely-cold one.
func (s *Store) keyedMarkerPresent(ctx context.Context) (bool, error) {
	return s.keyedMarkerPresentFrom(ctx, s.db)
}

// keyedMarkerPresentFrom is keyedMarkerPresent against a caller-chosen queryer (the Append transaction).
func (s *Store) keyedMarkerPresentFrom(ctx context.Context, q rowQueryer) (bool, error) {
	var one int
	switch err := q.QueryRowContext(ctx, `SELECT 1 FROM record_keyed WHERE id = 0`).Scan(&one); err {
	case sql.ErrNoRows:
		return false, nil
	case nil:
		return true, nil
	default:
		// 24REC-P11: a read of the record's own tables that did not deliver. The marker travels in the
		// unwrap tree; the sentence is untouched, which is why gates/engine-words-seam G-EWS-d still reads
		// exactly what it read before.
		return false, readFailed(fmt.Errorf("record keyed-marker read: %w", err))
	}
}

// ensureKeyedGenesis persists, on the FIRST keying of a store, the keyed marker AND (if no anchor yet exists) a
// genesis anchor row (count=0, tail=genesis, MAC'd). Together these make anchor-absence on a keyed store
// unambiguous tamper (24REC-P3): the genesis anchor gives a cold keyed store present=true (so it verifies
// clean), while the marker — which survives the drop-both that destroys record+record_anchor — records that the
// store WAS keyed, so a later present=false is a WIPE. It is idempotent by the marker: once the marker exists it
// returns without touching the anchor, so a reopen after a wipe does NOT re-mint the genesis and re-hide the
// tamper. It does not clobber an existing populated anchor (only writes genesis when record_anchor is empty).
func (s *Store) ensureKeyedGenesis(ctx context.Context) error {
	present, err := s.keyedMarkerPresent(ctx)
	if err != nil {
		return err
	}
	if present {
		return nil // already committed to keyed mode — never re-write the genesis (a wiped anchor must stay absent)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("keyed genesis: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO record_keyed (id, mac) VALUES (0, ?) ON CONFLICT(id) DO NOTHING`, s.keyedMarkerMAC()); err != nil {
		return fmt.Errorf("keyed genesis: write marker: %w", err)
	}
	var have int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM record_anchor WHERE id = 0`).Scan(&have); err != nil {
		return fmt.Errorf("keyed genesis: read anchor: %w", err)
	}
	if have == 0 {
		// A cold keyed store carries a genesis anchor so present=true; a real anchor (from Append/carry) is
		// left untouched. tail_hash is genesisPrevHash — the same empty tail VerifyRecord walks to on 0 rows.
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO record_anchor (id, count, tail_hash, mac) VALUES (0, 0, ?, ?) ON CONFLICT(id) DO NOTHING`,
			genesisPrevHash, s.anchorMAC(0, genesisPrevHash)); err != nil {
			return fmt.Errorf("keyed genesis: write genesis anchor: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("keyed genesis: commit: %w", err)
	}
	return nil
}

// carryRecord copies the append-only record — every row plus the out-of-table anchor — VERBATIM from src
// into dst, preserving each row's seq and hash chain and the anchor's (count, tail_hash, mac). It is the
// record half of an online corpus reopen (Q2, 24PROV-P2): the ingested corpus file carries only corpus
// tables, so a reopen that swaps the working DB would drop the mission's record and it would read as a cold
// appliance — the wiped==cold case 24REC-P2's anchor exists to defeat, reached through the product reopen
// route. Carrying rows VERBATIM (not re-Appending them, which would re-timestamp and re-chain) keeps the
// chain and the anchor MAC intact, so dst.VerifyRecord attests exactly what src did. dst must already have
// the anchor MAC key installed (if any) before it is served, so anchorMAC over the carried (count,
// tail_hash) matches the carried mac. src is read best-effort as of now; a row appended concurrently during
// the carry may be missed — an accepted edge of a single-operator online reopen (the CONTRACT's in-flight
// deferral).
func carryRecord(ctx context.Context, dst, src *Store) error {
	type recRow struct {
		// intCell, not int64 — the same class rule as walkChainFrom below, at the OTHER reader of the same
		// two columns. carryRecord's scan error goes to cmd/scd's provision/ingest log line, which is the
		// same durable channel by a different route.
		seq         intCell
		id          string
		timeNS      intCell
		kind, class string
		data        []byte
		prevHash    string
		rowHash     string
	}
	// Read the whole record oldest-first into memory before writing, so no read cursor is held on src while
	// writing dst.
	rows, err := src.db.QueryContext(ctx,
		`SELECT seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash FROM record ORDER BY seq ASC`)
	if err != nil {
		return fmt.Errorf("carry record: read source record: %w", err)
	}
	var recs []recRow
	for rows.Next() {
		var r recRow
		if serr := rows.Scan(&r.seq, &r.id, &r.timeNS, &r.kind, &r.class, &r.data, &r.prevHash, &r.rowHash); serr != nil {
			_ = rows.Close()
			return fmt.Errorf("carry record: scan source row: %w", serr)
		}
		recs = append(recs, r)
	}
	if cerr := rows.Err(); cerr != nil {
		_ = rows.Close()
		return fmt.Errorf("carry record: iterate source record: %w", cerr)
	}
	_ = rows.Close()

	// The out-of-table anchor (may be absent for a genuinely cold record that never appended).
	// intCell for `count` for the class rule's reason: record_anchor.count is plain INTEGER, so it is a
	// STORED cell with affinity rather than a constraint, exactly like time_unix_ns.
	var aCount intCell
	var aTail, aMAC string
	haveAnchor := true
	switch serr := src.db.QueryRowContext(ctx,
		`SELECT count, tail_hash, mac FROM record_anchor WHERE id = 0`).Scan(&aCount, &aTail, &aMAC); serr {
	case sql.ErrNoRows:
		haveAnchor = false
	case nil:
	default:
		return fmt.Errorf("carry record: read source anchor: %w", serr)
	}

	if len(recs) == 0 && !haveAnchor {
		return nil // genuinely cold source: nothing to carry, dst stays honestly cold
	}

	tx, err := dst.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("carry record: begin dest tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, r := range recs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO record (seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			int64(r.seq), r.id, int64(r.timeNS), r.kind, r.class, r.data, r.prevHash, r.rowHash); err != nil {
			return fmt.Errorf("carry record: insert row seq=%d: %w", r.seq, err)
		}
	}
	if haveAnchor {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO record_anchor (id, count, tail_hash, mac) VALUES (0, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET count=excluded.count, tail_hash=excluded.tail_hash, mac=excluded.mac`,
			int64(aCount), aTail, aMAC); err != nil {
			return fmt.Errorf("carry record: insert anchor: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("carry record: commit: %w", err)
	}
	return nil
}

// attestedTail is the record's state BEFORE an append, as the anchor attests it and as the record has been
// checked to agree with it: the number of rows the anchor signs for, and the tail row_hash it signs. It is
// produced only by anchorAgreementTx, and it is the ONLY thing updateAnchorTx will extend.
//
// It is a type rather than two int64/string arguments for one reason (24REC-P6): the count that gets signed
// must be derived from the count that was CHECKED, not from a second look at the table. Passing the checked
// pre-state through means deleting the check does not weaken a guard — it removes the value the append needs,
// and the package stops compiling.
type attestedTail struct {
	count int64  // rows the anchor attests existed before this append
	hash  string // the tail row_hash the anchor attests, or genesisPrevHash for an honestly-cold record
}

// ErrRecordUnattested is what every refusal below carries, and it is carried so a CALLER can tell a TAMPER
// VERDICT apart from every other reason a read or a write of the record can fail (OPEN-FINDINGS 24REC-P8,
// then 24REC-P10).
//
// ⭐ IT IS ONE SYMBOL AND BOTH DETECTORS ANSWER IT, WHICH IS 24REC-P10's WHOLE FIX. It began as the writer's
// discriminator alone; VerifyRecord — the BOOT/SEAM verifier — composed the same distinction away at its own
// boundary and handed cmd/scd an error that said nothing about which kind of failure it was. Its caller
// therefore published on `err != nil`, and a client closing a browser tab mid-ingest refused five operator
// surfaces until reboot over a record the appliance had measured intact. publishRecordFault's comment
// already claimed the two detectors could not drift on what a tamper COSTS; they drifted on what a tamper
// IS. ⚠️ A SECOND SENTINEL WOULD HAVE REINSTATED THE DRIFT — see unattested, below, for why the verifier's
// verdicts carry THIS one without carrying its words.
//
// WHY A SENTINEL AND NOT A MESSAGE MATCH. Append's error reaches cmd/scd on the client's own context, so the
// same return value carries `context.Canceled` (a browser tab closed mid-stream), a disk error, an invalid
// envelope, and — only sometimes — *"the record you are extending was edited behind your back"*. Only the
// last of those is a statement about the RECORD, and only it may be published as the appliance's state: a
// caller that publishes on `err != nil` takes the box down every time a client hangs up, which is 24REC-P7's
// live defect installed at a second site. Discriminating on the prose would put that safety property at the
// mercy of a word this file is free to reword; the sentinel makes it a thing the compiler carries.
//
// ITS TEXT IS THE PREFIX EVERY REFUSAL ALREADY HAD, so wrapping with `%w: ` reproduces each message byte for
// byte — the operator's sentence does not change, and neither does what the gates read off the wire.
//
// It is deliberately NOT carried by the plumbing errors in the same function (extent read, tail read, anchor
// read). Those are how a cancelled context ARRIVES here, and a cancelled context has detected nothing.
var ErrRecordUnattested = errors.New("REFUSING to extend an unattested record")

// anchorAgreementTx establishes, INSIDE the append transaction and BEFORE any row is written, that the record
// about to be extended ALREADY SATISFIES THE ANCHOR IT CARRIES — and returns that anchor's attested tail as
// the thing the append will extend. On disagreement it REFUSES; nothing is written and the fault is left
// exactly as it was found.
//
// 24REC-P6 — THE PRODUCT'S OWN WRITER LAUNDERED THE FORGERY THE PRODUCT'S OWN VERIFIER HAD CAUGHT. Append
// used to read prev_hash from the table's tail and count from MAX(seq)+1 — every input taken from the record
// an attacker had just edited — and then MAC'd the result with the sealed mission key. A raw INSERT (no DDL:
// the append-only triggers refuse UPDATE/DELETE and do not refuse INSERT) made VerifyRecord refuse with
// "anchor attests 2 row(s) but only 3 present"; ONE ordinary served /v1/ask then re-issued the anchor over
// the attacker's row and the appliance attested the forgery on that boot and every boot after it. The
// attacker never touched record_anchor. The product signed it for them.
//
// The chain cannot be the defence here and the reason is worth keeping next to the code: chainRow is an
// UNKEYED SHA-256 over public columns, so a forger computes a valid prev_hash and row_hash with no secret.
// The out-of-table anchor's (count, tail_hash) is the SOLE custodian — and it was exactly what Append
// overwrote.
//
// WHAT IT IS AND IS NOT. It is the cheap STRUCTURAL subset of VerifyRecord: that function's anchor
// cross-checks (count and tail) plus its seq-continuity check. It is NOT the chain walk — no per-row
// SHA-256, no row decode — because putting an unbounded chain walk on every served operation is the cost
// argument that already rejected per-read verification (cmd/scd/main.go), and because a full VerifyRecord
// here would make every append depend on a context whose lifetime is a client's (24REC-P7, open). It does
// not need the walk: the only tamper an anchor re-issue can LAUNDER is one that leaves a self-consistent
// surviving chain and disagrees with the anchor alone. A middle-row EDIT is not laundered by a fresh anchor
// — VerifyRecord recomputes that row's hash and still refuses, whatever the anchor says.
//
// ⚠️ ITS REFUSALS ARE FINDINGS AND ARE NEVER RE-CLASSIFIED (24REC-P11). Everything below this function's
// three reads is a comparison the appliance made having READ the record successfully, so a refusal here is
// a statement about the record already; only the reads themselves can fail without establishing anything,
// and only they are marked (readFailed). An earlier draft of the 24REC-P11 fix classified this whole
// function's error space, which both attached "the record could not be READ" to refusals produced by a
// completed read AND made gates/L2.2's g-l22j-a-refusal-carries-only-its-sentence VACUOUS — measured, not
// reasoned: the mutant applied, and the gate stayed green because the fail-safe re-added the sentinel the
// mutation had removed. ⭐ A FAIL-SAFE WIDE ENOUGH TO COVER A CLASSIFICATION MAKES THAT CLASSIFICATION
// UNOBSERVABLE.
func anchorAgreementTx(ctx context.Context, tx *sql.Tx, s *Store) (attestedTail, error) {
	// The record as it stands, read through THIS transaction.
	var count, lastSeq int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(MAX(seq),0) FROM record`).Scan(&count, &lastSeq); err != nil {
		return attestedTail{}, readFailed(fmt.Errorf("record extent: %w", err))
	}
	tail, err := lastHashTx(ctx, tx)
	if err != nil {
		return attestedTail{}, fmt.Errorf("record tail: %w", err)
	}

	signedCount, signedTail, present, authentic, err := s.readAnchorFrom(ctx, tx)
	if err != nil {
		return attestedTail{}, err
	}

	if !present {
		// No anchor. Legitimate ONLY for a store that has never appended and was never keyed — the same
		// adjudication VerifyRecord makes, for the same reasons, in the same order.
		if count > 0 {
			return attestedTail{}, fmt.Errorf("%w: %d row(s) present but the anchor is missing — the high-water anchor was removed (record_anchor dropped), so appending would mint a fresh anchor over rows nothing attests", ErrRecordUnattested, count)
		}
		keyed, kerr := s.keyedMarkerPresentFrom(ctx, tx)
		if kerr != nil {
			return attestedTail{}, kerr
		}
		if keyed {
			return attestedTail{}, fmt.Errorf("%w: the store is keyed but the record anchor is absent — a keyed store's genesis anchor must persist, so its absence means record and record_anchor were dropped; appending would re-mint an anchor over a destroyed trail and make the wipe read cold", ErrRecordUnattested)
		}
		return attestedTail{count: 0, hash: genesisPrevHash}, nil // honestly cold: the genesis is what we extend
	}
	if !authentic {
		return attestedTail{}, fmt.Errorf("%w: the anchor's MAC does not verify (count=%d, tail=%q) — the high-water anchor was tampered, and appending would replace it with one that does verify", ErrRecordUnattested, signedCount, short(signedTail))
	}
	// The anchor authenticates. The record must ALREADY match it — these are VerifyRecord's own cross-checks,
	// asked before the write rather than after it.
	if count != signedCount {
		return attestedTail{}, fmt.Errorf("%w: the anchor attests %d row(s) but %d are present — rows were inserted or removed behind the append-only surface, and appending would re-sign the anchor over them (24REC-P6)", ErrRecordUnattested, signedCount, count)
	}
	if tail != signedTail {
		return attestedTail{}, fmt.Errorf("%w: the anchor attests tail %q but the record's tail is %q — the tail row was altered or replaced, and appending would chain onto it and re-sign it (24REC-P6)", ErrRecordUnattested, short(signedTail), short(tail))
	}
	if lastSeq != count {
		return attestedTail{}, fmt.Errorf("%w: seq discontinuity — %d row(s) present but the tail seq is %d, so %d row(s) were deleted from the middle", ErrRecordUnattested, count, lastSeq, lastSeq-count)
	}
	return attestedTail{count: signedCount, hash: signedTail}, nil
}

// attestedPrefix is the rows THIS PROCESS has already walked and found sound, plus the one reading that says
// nobody else has touched the file since it did.
//
// It is the whole of 24REC-P9's cost answer, and the cost is real and was measured before the design was
// chosen: the walk is linear at ~2.9 µs/row on a ~2 KB envelope (474 µs at 1e2 rows, 28.9 ms at 1e4, 143.7 ms
// at 5e4) and the record has no retention policy, so an unconditional walk per append is O(n) per served
// answer growing without bound and O(n²) over the appliance's life. That is the cost argument b45 rejected a
// per-append walk on, and 24REC-P9 is explicit that — unlike 24REC-P8 — it is NOT falsified for this class.
//
// WHY THE PREFIX IS SOUND. The record is append-only through the product. If this process walked rows 1..k
// and NOTHING BUT THIS PROCESS has written the file since, rows 1..k cannot have changed: the only rows that
// could differ are ones this process itself wrote, whose hashes it computed. So a walk is owed exactly when
// somebody else wrote — and PRAGMA data_version is precisely that signal.
//
// WHY THE WRITE PATH IS PINNED TO ONE CONNECTION. PRAGMA data_version is documented as A LOCAL PROPERTY OF
// EACH DATABASE CONNECTION: two readings taken on different pool connections are not comparable at all, so
// the comparison below is only meaningful because every Append runs on the same connection. Measured on
// modernc.org/sqlite, all four directions the design rests on: a foreign connection's DROP TRIGGER + in-place
// UPDATE moves it (twice running, so it is not a one-shot); a write on the pinned connection itself does not;
// a POOL write does (which is why pinning is required and not tidiness); and it moves as read by the FIRST
// statement of a fresh transaction, which is the position Append reads it in.
//
// EVERY OTHER OUTCOME FALLS THE SAFE WAY. Pragma unreadable → walk. Value moved → walk. Prefix absent (a
// fresh store, a reopen, an append that failed for any reason at all) → walk. The single direction that
// would be unsafe — "unchanged" while a foreign connection committed — is the one measured above, and it is
// also the one gates/record-wiring G-REC-f drives end-to-end against the shipped binary: its tamper is
// applied from a second connection while the box is serving. If this signal ever stops firing, that gate
// goes RED. The optimisation cannot silently defeat the property it is an optimisation of.
type attestedPrefix struct {
	valid       bool
	dataVersion int64
	through     int64  // the seq of the last row walked and found sound
	tail        string // that row's row_hash — the chain value the next walk continues from
}

// dataVersionOf reads SQLite's per-connection change counter. See attestedPrefix for what it means and for
// what was measured about it.
func dataVersionOf(ctx context.Context, q rowQueryer) (int64, error) {
	var v int64
	if err := q.QueryRowContext(ctx, `PRAGMA data_version`).Scan(&v); err != nil {
		return 0, fmt.Errorf("record data_version: %w", err)
	}
	return v, nil
}

// chainAgreementTx is anchorAgreementTx's OTHER HALF — the two tamper classes the anchor's (count, tail,
// lastSeq) comparison structurally cannot see, because both leave all three untouched (24REC-P9).
//
// It runs AFTER anchorAgreementTx and that order is deliberate: an inserted or deleted row is refused by the
// anchor first, in the sentence it has always been refused in, so the class 24REC-P6 closed keeps its exact
// message and the gates and mutants that read it keep meaning what they meant.
//
// THE SENTINEL DISCRIMINATION IS THE SAFETY HALF AND IT IS PRESERVED EXACTLY. A verdict — the walk's
// statement about the RECORD — carries ErrRecordUnattested and becomes the appliance's published state. A
// failure to READ the record does not, and that is where a cancelled client context lands: this walk gives
// cancellation many more places to arrive than the old structural check did, which is precisely the
// false-positive risk 24REC-P9 warns about, and the reason recordVerdict is a TYPE rather than a message
// match. Both directions are gated by gates/L2.2 G-L2.2j against VerifyRecord as the oracle.
//
// ⭐ AND THE WALK'S FAILURE TO READ CARRIES THAT FACT OUT OF HERE (24REC-P11). `record chain: %w` composes
// over an error walkChainFrom has already marked with readFailed when the ROWS THEMSELVES WOULD NOT READ —
// a stored cell that is not the integer the schema says it is, a b-tree page whose header the engine will
// not follow. Nothing is added or decided here; Store.Append's exit is where a marked read becomes the
// appliance's published state, because that is the one place outside the engine-words seam.
func (s *Store) chainAgreementTx(ctx context.Context, tx *sql.Tx, prefix attestedPrefix, dataVersion int64, dataVersionRead bool) error {
	afterSeq, prev := int64(0), genesisPrevHash
	if dataVersionRead && prefix.valid && prefix.dataVersion == dataVersion {
		afterSeq, prev = prefix.through, prefix.tail
	}
	if _, err := walkChainFrom(ctx, tx, afterSeq, prev); err != nil {
		var verdict *recordVerdict
		if errors.As(err, &verdict) {
			return fmt.Errorf("%w: %s", ErrRecordUnattested, verdict.sentence)
		}
		return fmt.Errorf("record chain: %w", err)
	}
	return nil
}

// updateAnchorTx writes the high-water anchor (count, tail_hash, mac) inside the Append transaction, so the
// anchor and the row it attests commit atomically.
//
// It takes the pre-state it is EXTENDING, not a finished count, and that is the 24REC-P6 fix: the new count
// is `extending.count + 1` — one more than the count the ANCHOR SIGNED FOR and that the record was checked
// to match — never MAX(seq)+1 read back off the table. Bare monotonicity is not enough and this is the
// distinction: with a signed count of 2 and a forged row inserted, MAX(seq)+1 is 4, and 4 exceeds 2, so a
// "the new count must be larger" rule passes and still launders. Only the DERIVATION closes it.
func updateAnchorTx(ctx context.Context, tx *sql.Tx, s *Store, extending attestedTail, tailHash string) error {
	count := extending.count + 1
	_, err := tx.ExecContext(ctx,
		`INSERT INTO record_anchor (id, count, tail_hash, mac) VALUES (0, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET count=excluded.count, tail_hash=excluded.tail_hash, mac=excluded.mac`,
		count, tailHash, s.anchorMAC(count, tailHash))
	return err
}

// readAnchor returns the persisted (count, tail_hash) and whether the anchor exists + authenticates. ok
// is false when the anchor row is missing (a cold store that never appended — legitimate) OR its MAC does
// not verify (tampered anchor). The caller distinguishes cold-store from tamper by whether the record
// itself has rows.
func (s *Store) readAnchor(ctx context.Context) (count int64, tailHash string, present, authentic bool, err error) {
	return s.readAnchorFrom(ctx, s.db)
}

// readAnchorFrom is readAnchor against a caller-chosen queryer (the Append transaction).
func (s *Store) readAnchorFrom(ctx context.Context, q rowQueryer) (count int64, tailHash string, present, authentic bool, err error) {
	var mac string
	// `count` is a STORED cell (record_anchor.count, plain INTEGER = affinity, not a constraint), so it is
	// scanned through intCell for 24SPILL-P8's class rule and only then assigned to the int64 return.
	var countCell intCell
	row := q.QueryRowContext(ctx, `SELECT count, tail_hash, mac FROM record_anchor WHERE id = 0`)
	switch serr := row.Scan(&countCell, &tailHash, &mac); serr {
	case sql.ErrNoRows:
		return 0, "", false, false, nil
	case nil:
		count = int64(countCell)
		return count, tailHash, true, hmac.Equal([]byte(mac), []byte(s.anchorMAC(count, tailHash))), nil
	default:
		// 24REC-P11: the anchor's own cells are stored bytes like any other. This is the read the prover's
		// cheapest reach breaks — `UPDATE record_anchor SET count='not-a-number'`, on a table that carries
		// no append-only trigger at all — and until it was marked, both detectors refused and neither said
		// anything, while the audit surfaces served all 60 rows 200 as fact.
		return 0, "", false, false, readFailed(fmt.Errorf("record anchor read: %w", serr))
	}
}

// recordMark returns the high-water mark this PROCESS has established for the record, and whether it has
// one at all (24SPILL-P25, gates/seal-checkpoint). It is what Seal attests.
//
// Under appendMu, because the writer is what maintains it (see Store.mark). Reading it costs the append
// path nothing that matters: Seal is called after the sqlite handle has been closed, so there is no append
// left to contend with, and the lock is here for the invariant rather than for the contention.
func (s *Store) recordMark() (recordCheckpoint, bool) {
	s.appendMu.Lock()
	defer s.appendMu.Unlock()
	return s.mark, s.markKnown
}

// adoptRecordMark installs the high-water mark a reopened store starts from. It is called by OpenSealed
// AFTER the sealed checkpoint has been compared against the record that actually arrived, so what is adopted
// is a value that has been CHECKED — never one read straight off the working DB and believed.
//
// It also carries the mark across an online corpus reopen (ReopenCorpus), which is the one other way a
// SealedStore's served *Store is replaced.
func (s *Store) adoptRecordMark(cp recordCheckpoint) {
	s.appendMu.Lock()
	defer s.appendMu.Unlock()
	s.mark, s.markKnown = cp, true
}

// recordExtent is THE RECORD'S OWN ANSWER to the question the mark answers from memory: how many rows are in
// this table right now, and what is the tail's hash. It is the untrusted half of the comparison — the half
// a writer on the mission's scratch controls — and it exists so that the two can be put side by side.
//
// COUNT(*) is COMPUTED BY SQLITE, so no stored byte reaches the int64 below (gates/scan-destination
// G-CELL-b's own perimeter rule); the tail goes through lastHash, whose destination is sql.NullString and is
// on the measured-clean side of 24SPILL-P8's class rule.
func (s *Store) recordExtent(ctx context.Context) (recordCheckpoint, error) {
	var count int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM record`).Scan(&count); err != nil {
		return recordCheckpoint{}, readFailed(fmt.Errorf("record extent: %w", err))
	}
	tail, err := s.lastHash(ctx)
	if err != nil {
		return recordCheckpoint{}, fmt.Errorf("record extent tail: %w", err)
	}
	return recordCheckpoint{Count: count, Tail: tail}, nil
}

// lastHash returns the row_hash of the current tail (the highest seq), or genesis if the record is empty.
func (s *Store) lastHash(ctx context.Context) (string, error) {
	var rh sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT row_hash FROM record ORDER BY seq DESC LIMIT 1`).Scan(&rh)
	if err == sql.ErrNoRows {
		return genesisPrevHash, nil
	}
	if err != nil {
		return "", readFailed(err)
	}
	if !rh.Valid {
		return genesisPrevHash, nil
	}
	return rh.String, nil
}

// lastHashTx is lastHash within a transaction (used by the chained Append).
func lastHashTx(ctx context.Context, tx *sql.Tx) (string, error) {
	var rh sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT row_hash FROM record ORDER BY seq DESC LIMIT 1`).Scan(&rh)
	if err == sql.ErrNoRows {
		return genesisPrevHash, nil
	}
	if err != nil {
		return "", readFailed(err)
	}
	if !rh.Valid {
		return genesisPrevHash, nil
	}
	return rh.String, nil
}

// recordVerdict is a statement ABOUT THE RECORD — a tamper the walk found — as opposed to a failure to READ
// the record. It is the same discrimination ErrRecordUnattested carries one level up (24REC-P8), pushed down
// to where the two are actually produced, and for the same reason: a cancelled client context, a closed
// store and a disk error all arrive at the walk as errors, and NONE of them has detected anything. Only a
// verdict may become the appliance's published state.
//
// It carries the SENTENCE and not the prefix, because the two callers say it differently on purpose:
// VerifyRecord speaks as the boot-time verifier ("record verify: …") and the writer speaks as the writer
// ("REFUSING to extend an unattested record: …"). The prefix is the caller's; the finding is the walk's.
type recordVerdict struct{ sentence string }

func (v *recordVerdict) Error() string { return v.sentence }

// unattested marks an error as A STATEMENT ABOUT THE RECORD — it makes errors.Is(err, ErrRecordUnattested)
// true — WITHOUT putting the sentinel's own words in front of the caller's sentence (OPEN-FINDINGS
// 24REC-P10, gates/record-fault-truth §1/§2).
//
// ⭐ WHY NOT `fmt.Errorf("%w: …", ErrRecordUnattested, …)`, WHICH IS WHAT THE WRITER USES TWENTY LINES UP.
// The sentinel's TEXT is the writer's own prefix — "REFUSING to extend an unattested record" — chosen so
// that anchorAgreementTx's `%w: ` reproduces each of its refusals byte for byte (see the sentinel's doc).
// The BOOT-TIME verifier's prefix is "record verify: ". Wrapping with `%w` here would prepend the WRITER's
// sentence to the VERIFIER's, which is both a rewrite of every operator sentence VerifyRecord has ever
// emitted and a lie about which detector spoke — the exact distinction recordVerdict above exists to keep
// ("the prefix is the caller's; the finding is the walk's"). The classification must travel WITHOUT the
// prose, so it travels in the unwrap tree and not in the text.
//
// ⚠️ AND THAT IS NOT A SECOND DISCRIMINATOR. It is the SAME symbol, frozen by gates/L2.2 G-L2.2j and
// guarded on by cmd/scd's writer, now answerable at the other detector's oracle. A caller asks one question
// — errors.Is(err, ErrRecordUnattested) — and gets the same answer from both. What differs between the two
// detectors is what a tamper COSTS, which publishRecordFault already unifies; what must NOT differ is what a
// tamper IS, and at HEAD it did.
//
// The product already ships this exact shape and its reasoning one file over: engineWordsWithheld
// (engine_words.go) is an error whose Error() is its own sentence and whose Unwrap keeps errors.Is/As alive
// for callers that reason programmatically. Rendering goes through Error(); classification goes through
// Unwrap. Here both branches of the tree matter, so Unwrap returns both: the sentence's own chain (so
// nothing an existing caller can already ask stops being askable) and the sentinel.
type unattested struct{ err error }

func (u *unattested) Error() string { return u.err.Error() }

func (u *unattested) Unwrap() []error { return []error{u.err, ErrRecordUnattested} }

// unattestedf builds a verdict — a refusal that IS a statement about the record — from the caller's own
// sentence. Every call site below keeps its format string byte-identical to the one it has always had.
func unattestedf(format string, a ...any) error {
	return &unattested{fmt.Errorf(format, a...)}
}

// recordReadFailure marks an error as A READ OF THE RECORD'S OWN STORED BYTES THAT DID NOT DELIVER — the
// domain 24REC-P11 quantifies over, carried out of the reader that met it and into the detector that has to
// decide what it means.
//
// ⭐ IT IS A PROVENANCE MARK AND NOT A DECISION, AND THE SPLIT IS THE FIX'S SHAPE. The decision needs two
// facts the reader does not have — whether the caller withdrew the question, and whether this process closed
// the store — and it has to be taken OUTSIDE withheldEngineWords or the sentence it composes is replaced on
// exactly the failures that most need it (24SPILL-P48). So the reader says *"this was a read and it did not
// deliver"*, in the unwrap tree and never in the text (Error() is its cause's, so nothing renders
// differently and no gate that reads an operator sentence moves), and Store.VerifyRecord and Store.Append
// decide at their exits.
type recordReadFailure struct{ err error }

func (r *recordReadFailure) Error() string { return r.err.Error() }

func (r *recordReadFailure) Unwrap() error { return r.err }

// readFailed marks a read of the record's own tables that did not deliver. Every reader of those tables in
// this package calls it on its plumbing returns, and ONLY on those: a verdict is a finding the walk made by
// reading the record successfully, and re-marking it would say that a completed read had failed.
func readFailed(err error) error {
	if err == nil {
		return nil
	}
	var verdict *recordVerdict
	if errors.As(err, &verdict) {
		return err
	}
	return &recordReadFailure{err}
}

// attestationOutcome IS THE THIRD STATE, AND IT IS THE WHOLE OF 24REC-P11 (HIGH, gates/record-fault-truth
// G-RFT-d): *attested / tampered / **CANNOT BE ATTESTED***, carried on the ONE frozen discriminator.
//
// ⭐⭐ 24REC-P10 FIXED "A FAILED READ MUST NOT BE PUBLISHED AS A TAMPER". ITS DUAL — "A TAMPER MUST NOT BE
// PUBLISHED AS A FAILED READ" — IS NOT THE SAME PROPERTY, AND IT IS THE ONE THE ADVERSARY CHOOSES. That fix
// partitioned this function's world into a READ domain (cancelled context · expired deadline · closed
// store — every member chosen by the WORLD) and a RECORD domain (five tampers — every member chosen by the
// TAMPERER), and left no cell for a read failure THE TAMPERER CHOSE. The prover measured that the cell is
// not empty and costs one statement: `UPDATE record_anchor SET count='not-a-number'` on a table that
// carries no append-only trigger at all — no DDL, no key, no DEK, no live box — after which NEITHER
// detector published anything and both audit surfaces served the whole unattestable trail 200 as fact.
// Two bytes on one b-tree page of the file reach the same bin with NO SQL AT ALL.
//
// ⭐ THE INVERSION IS THE FIX, AND IT IS WHY THIS IS A CLASS RATHER THAN A LIST. Every cheap green
// gates/record-fault-truth/CONTRACT.md §8.3 names is a POSITIVE list of failures that count — "the integer
// cell", "the malformed image" — and a positive list is wrong the day the storage layer learns a new
// sentence. intCell's own doc records that exact mistake being made TWICE, in the same direction, and says
// why: the perimeter has no property to enumerate. So the rule is stated by its SAFE side, which is this
// package's own law where it already faces this question (attestedPrefix: *"EVERY OTHER OUTCOME FALLS THE
// SAFE WAY"*):
//
//	A FAILURE TO ATTEST IS A STATEMENT THAT THE RECORD CANNOT BE ATTESTED, UNLESS THE APPLIANCE CAN NAME
//	THE ACT — ITS OWN, OR ITS CALLER'S — THAT STOPPED IT ASKING.
//
// There are exactly two such acts and NEITHER IS A PROPERTY OF WHAT CAME BACK, which is the whole point:
// a bin selected by the failure the tamperer induces is a bin the tamperer picks.
//
//  1. THE CALLER WITHDREW THE QUESTION. Asked two ways on purpose. ctx.Err() is the AMBIENT fact and it is
//     the load-bearing half: pinWriteConn's own comment records the measurement that a cancellation
//     arriving mid-statement reaches the caller as the driver's `interrupted (9)`, at which point
//     errors.Is(err, context.Canceled) stops holding. The errors.Is pair is asked as well so that a
//     withdrawal that outlives its context — an error carried past the read — is still recognised.
//  2. THIS PROCESS CLOSED THE DOOR IT WAS READING THROUGH. Store.Close sets s.closed, and that flag exists
//     because database/sql's errDBClosed is UNEXPORTED: errors.Is cannot reach it, and matching its prose
//     is the message match ErrRecordUnattested's own doc rejects by name. The appliance answers this one
//     from what it DID, not from what it was told.
//
// Everything else — an unreadable cell, a malformed page, a disk error, a failure shape nobody has
// enumerated yet — is the third state. ⚠️ THAT INCLUDES SHAPES WITH NO ADVERSARY IN THEM AT ALL (bit rot, a
// scratch that failed a write). This function does not distinguish them and must not: which of the two it
// was is exactly what an unread record cannot tell you, and RULING-H1-SCOPE-2026-08-10 (b) puts the
// no-adversary member in scope for the same property. What the operator's five surfaces should cost in the
// natural case is 24REC-Q1's, and no arm here answers it.
//
// ⚠️ IT IS NOT A SECOND DISCRIMINATOR AND cmd/scd IS NOT TOUCHED. The publication guard stays the single
// errors.Is(err, ErrRecordUnattested) that both detectors have asked since 24REC-P8 — one symbol, one
// question, one cost (CONTRACT.md §2, gates/L2.2 G-L2.2j). What is added is a MEMBER of the published set,
// not a second way to ask about it, and the member carries its own sentence rather than a second flag,
// because ⭐ a classification that travels in the PROSE cannot ride a sentence owed to somebody else.
func (s *Store) attestationOutcome(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	// ⚠️ ONLY A READ THAT DID NOT DELIVER IS IN THIS DOMAIN, AND THE NARROWNESS IS LOAD-BEARING TWICE OVER.
	// A wider version of this function — one that classified everything an attestation could return — was
	// written first and MEASURED wrong in both directions: it attached "the record could not be READ" to
	// refusals the appliance composed having read it perfectly well, and it made gates/L2.2's
	// g-l22j-a-refusal-carries-only-its-sentence go GREEN under its own mutation, because a fail-safe wide
	// enough to cover a classification makes that classification unobservable (gates/destroyed-warning
	// CONTRACT.md §4(f)'s law, at a second site). Store.Append reaches this line with marshalling failures,
	// invalid envelopes and failed INSERTs too; none of them is an attestation and none may be published as
	// one.
	var failed *recordReadFailure
	if !errors.As(err, &failed) {
		return err
	}
	// Already a verdict: the walk or the anchor comparison established a tamper and said so in its own
	// words. Nothing here re-classifies a finding that was made.
	if errors.Is(err, ErrRecordUnattested) {
		return err
	}
	// (1) the caller withdrew the question.
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	// (2) this process closed the door.
	if s.closed.Load() {
		return err
	}
	return &unattested{fmt.Errorf("THE RECORD COULD NOT BE READ, SO IT CANNOT BE ATTESTED (24REC-P11). "+
		"This is NOT a finding that the trail was edited — the appliance did not get far enough to have "+
		"one — and it is NOT a statement that the trail is sound. What it is: the question was asked "+
		"correctly, on a store this process had not closed, with nobody waiting on a request that had "+
		"already been withdrawn, and THIS MISSION'S OWN STORED BYTES DID NOT COME BACK. An unreadable "+
		"record is not an intact one, so what the appliance has done is not served as fact while it "+
		"cannot be read: %w", err)}
}

// rowsQueryer is the multi-row read both *sql.DB and *sql.Tx provide — the multi-row twin of rowQueryer
// above, and it exists for the identical reason: the WRITER must be able to ask the chain question OF THE
// TRANSACTION that is about to extend the record, not of a second pool connection looking at a different
// moment.
type rowsQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// chainWalk is what one walk of the record's hash chain established.
type chainWalk struct {
	rows    int64  // how many rows this walk covered (NOT necessarily the whole record — see afterSeq)
	lastSeq int64  // the seq of the last row walked, or afterSeq if it covered none
	tail    string // the row_hash of the last row walked (which the walk RECOMPUTED and matched), or prevHash
}

// walkChainFrom is THE ONE PLACE a row's chain link is checked and a row's hash is recomputed — and that is
// the whole of 24REC-P9's fix (HIGH).
//
// THE PROPERTY IT EXISTS TO MAKE TRUE: *the set of tampers the WRITE PATH publishes must not be a proper
// subset of the set the BOOT-TIME VERIFIER detects.* Before this function there were two detectors —
// VerifyRecord walked the chain, anchorAgreementTx compared count/tail/lastSeq — and two tamper classes
// lived in the gap between them: `chain break at seq N` and `row N hash mismatch — its contents were
// edited`. An in-place edit of a NON-TAIL row moves neither the count, nor the tail row_hash, nor MAX(seq),
// so the writer could not see it; the verifier named it precisely. Measured live: the appliance served the
// edited answer 200 as fact, with the authentic id, time, producer and tier of an answer it really gave,
// for the rest of the boot — on a box not expected to restart, with no amount of ordinary use revealing it.
//
// THE FIX IS NOT "ALSO CHECK ROW HASHES ON APPEND", AND 24REC-P9 SAYS SO IN ITS OWN TEXT: that closes
// today's gap and leaves the RELATION ungated, which is the same mistake one class further along. What
// closes the relation is that both detectors now call THIS function, so a class added to the walk is added
// to both of them, in the same commit, by construction. *A fix at one site is a hypothesis about a class.*
//
// afterSeq/prevHash exist for the writer's amortisation ONLY (see attestedPrefix): a walk that starts at
// genesis passes 0 and genesisPrevHash and is exactly what it always was.
func walkChainFrom(ctx context.Context, q rowsQueryer, afterSeq int64, prevHash string) (chainWalk, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash FROM record WHERE seq > ? ORDER BY seq ASC`,
		afterSeq)
	if err != nil {
		// 24REC-P11: the three plumbing returns of this function are marked and the two VERDICT returns
		// below are not, which is the same distinction this function has always drawn — a verdict is what
		// the walk FOUND, these are the walk not happening. This one and `iterate` are where a b-tree page
		// the engine will not follow arrives; `scan` below is where a stored cell that is not the integer
		// the schema declares arrives. Both are statements about the record and neither is a tamper.
		return chainWalk{}, readFailed(fmt.Errorf("query: %w", err))
	}
	defer rows.Close()

	w := chainWalk{lastSeq: afterSeq, tail: prevHash}
	for rows.Next() {
		// THROUGH intCell, NOT INTO *int64 (CENSUS-TRACKB-SEAL-S1 §5, measured). 24SPILL-P8's class rule
		// is that a scan destination reading a stored cell must be of a type the exam has MEASURED clean
		// (see intCell; when this line was written the rule still said "a `string` or a `sql.Scanner`",
		// which REVIEW r58 measured false — four of the standard library's own Scanners disclose), and it
		// was applied to the CORPUS read path only — `gates/scan-destination` G-CELL-a's census marks
		// these very lines "reported only — not a corpus read". MEASURED HERE, on the real driver:
		// `time_unix_ns` is plain INTEGER, so affinity (not a constraint) lets it hold text, and
		// database/sql composed the cell into
		//   `Scan error on column index 2, name "time_unix_ns": converting driver.Value type string
		//    ("<the cell, verbatim>") to a int64: invalid syntax`
		// which VerifyRecord's caller hands to log.Printf — i.e. onto runDir/target.log, plaintext, mode
		// 0644, on the volume carrying the sealed store and OUTSIDE it, where no crypto-shred reaches it.
		//
		// `seq` goes through it too, and that is the class rule being obeyed rather than the exploit being
		// patched: seq is INTEGER PRIMARY KEY, which SQLite genuinely enforces, so it cannot hold text
		// today. The rule is stated by its SAFE SIDE precisely so a destination does not have to be
		// individually proven exploitable to be made safe — ⭐ A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A
		// CLASS, and pass 83's finding was that the hypothesis, not the site, was wrong.
		var seq, timeNS intCell
		var id, kind, class, rowPrev, rowHash string
		var data []byte
		if serr := rows.Scan(&seq, &id, &timeNS, &kind, &class, &data, &rowPrev, &rowHash); serr != nil {
			return chainWalk{}, readFailed(fmt.Errorf("scan: %w", serr))
		}
		// Back to int64 for everything downstream: the ONLY thing intCell changes is the error text on a
		// cell that is not an integer. Acceptance is unchanged (see the type), so chainRow hashes exactly
		// the values it always did and no verdict moves.
		seqN, timeNSN := int64(seq), int64(timeNS)
		if rowPrev != w.tail {
			return chainWalk{}, &recordVerdict{fmt.Sprintf("chain break at seq %d — prev_hash mismatch (row references %q, chain tail is %q): a preceding row was deleted, reordered, or altered", seqN, short(rowPrev), short(w.tail))}
		}
		want := chainRow(seqN, id, timeNSN, kind, class, data, rowPrev)
		if want != rowHash {
			return chainWalk{}, &recordVerdict{fmt.Sprintf("row %d hash mismatch — its contents were edited (stored %q, recomputed %q)", seqN, short(rowHash), short(want))}
		}
		w.tail = rowHash
		w.rows++
		w.lastSeq = seqN
	}
	if rerr := rows.Err(); rerr != nil {
		return chainWalk{}, readFailed(fmt.Errorf("iterate: %w", rerr))
	}
	return w, nil
}

// VerifyRecord walks the hash chain from genesis and returns an error at the first break — a deleted,
// reordered, truncated, or edited row. A clean empty record verifies (genesis with no rows). This makes
// DDL tampering DETECTABLE though not preventable (24REC-P1).
//
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE (24SPILL-P38 (P-f), gates/seal-readback §2 P4). Over two
// bytes on a `record` leaf this is the reader that refuses while every other surface stays up, and at HEAD
// it handed the operator "record verify: query: database disk image is malformed (11)". ⚠️ EVERY VERDICT
// BELOW IS THIS APPLIANCE'S OWN SENTENCE AND NONE OF THEM IS TOUCHED — withheldEngineWords is a no-op on an
// error that does not carry the engine's words, which is what keeps this from becoming a blanket that loses
// the operator the tamper diagnosis. engine_words.go.
//
// ⭐ AND ITS ERROR SAYS WHICH KIND OF FAILURE IT IS (24REC-P10, gates/record-fault-truth). A VERDICT — a
// tamper this function established by reading the record — satisfies errors.Is(err, ErrRecordUnattested).
// A FAILURE TO READ — a cancelled client context, an expired deadline, a closed store, a disk error — does
// NOT, because it established nothing. That is the same question the WRITER's caller has asked since
// 24REC-P8, asked of the same symbol, so the two detectors cannot disagree about what a tamper is; the
// publication decision belongs to cmd/scd's attestRecord and this function does not make it. ⚠️ The
// distinction survives withheldEngineWords: its Unwrap keeps the cause's chain reachable.
//
// ⭐ AND A READ THAT FAILED IS NOT A STATEMENT THAT NOTHING IS WRONG (24REC-P11, gates/record-fault-truth
// G-RFT-d). The defer below is the BOOT/SEAM detector's half of that fix, and it decides here rather than
// where the read failed for one reason: it must run OUTSIDE withheldEngineWords. The third state's sentence
// then composes AROUND the withheld paragraph instead of being replaced by it, so on a malformed image the
// operator reads both what the appliance cannot do and what that means for the trail — and no engine
// sentence is reachable through either, because engineWordsWithheld.Error() is the paragraph alone.
func (s *Store) VerifyRecord(ctx context.Context) (err error) {
	defer func() { err = s.attestationOutcome(ctx, err) }()
	return withheldEngineWords(roleRecord, s.verifyRecord(ctx))
}

func (s *Store) verifyRecord(ctx context.Context) error {
	walk, werr := walkChainFrom(ctx, s.db, 0, genesisPrevHash)
	if werr != nil {
		var verdict *recordVerdict
		if errors.As(werr, &verdict) {
			return unattestedf("record verify: %s", verdict.sentence)
		}
		// NOT A VERDICT, AND THE SENTENCE MUST NOT SAY IT IS ONE (24REC-P10). The walk did not finish, so
		// nothing about the record was established: this is a cancelled client context, an expired deadline,
		// a closed store or a disk error arriving where a verification was ATTEMPTED. "record verify: …"
		// claims a verification happened and its finding was bad — the appliance published exactly that
		// sentence over an intact record and told the operator to restore or re-provision an undamaged
		// mission. The prefix is now the truth: the record could not be READ.
		return fmt.Errorf("record read: %w", werr)
	}
	prev, count, lastSeq := walk.tail, walk.rows, walk.lastSeq
	// Continuity of seq: AUTOINCREMENT never reuses, so a gap where count < lastSeq means rows were
	// deleted from the MIDDLE even if the remaining chain happens to be self-consistent.
	if count > 0 && lastSeq != count {
		return unattestedf("record verify: seq discontinuity — %d rows present but tail seq is %d: %d row(s) deleted", count, lastSeq, lastSeq-count)
	}

	// 24REC-P2: cross-check the walked chain against the out-of-record-table anchor. The in-record chain
	// CANNOT see a full WIPE (0 rows reads as cold) or TAIL-TRUNCATION (deleting the newest rows keeps
	// count==lastSeq) — both leave a self-consistent surviving chain. The anchor is the external high-water
	// mark that makes those detectable: it says how many rows existed and what the tail hash was.
	anchorCount, anchorTail, present, authentic, aerr := s.readAnchor(ctx)
	if aerr != nil {
		return aerr
	}
	if !present {
		// No anchor row. Legitimate ONLY for a cold store that has never appended (count==0). If the record
		// has rows but no anchor, the anchor was dropped/never-written — treat as tamper, not cold.
		if count > 0 {
			return unattestedf("record verify: %d rows present but the anchor is missing — the high-water anchor was removed (record_anchor dropped); the trail cannot be attested", count)
		}
		// count==0 AND no anchor. On an UNSEALED store this is a genuinely-cold appliance. But a KEYED store
		// persists a genesis anchor at InstallAnchorKey (24REC-P3): if it was ever keyed yet the anchor is now
		// absent, the anchor (and record) tables were DROPPED — a WIPE of a keyed store reads byte-cold otherwise.
		// The record_keyed marker survives that drop-both (separate table), so its presence disambiguates.
		keyed, kerr := s.keyedMarkerPresent(ctx)
		if kerr != nil {
			return kerr
		}
		if keyed {
			return unattestedf("record verify: the store is keyed but the record anchor is absent — a keyed store's genesis anchor must persist, so its absence means record and record_anchor were dropped (DROP TABLE record; DROP TABLE record_anchor): the authenticated trail was destroyed and reads cold")
		}
		return nil // genuinely cold: no rows, no anchor, never keyed
	}
	if !authentic {
		return unattestedf("record verify: anchor MAC does not verify — the high-water anchor was tampered (count=%d, tail=%q)", anchorCount, short(anchorTail))
	}
	// The anchor authenticates. The surviving record MUST match it exactly, or rows were removed.
	tail := prev // prev now holds the last walked row_hash (genesis if empty)
	if count != anchorCount {
		return unattestedf("record verify: WIPE/TRUNCATION — anchor attests %d row(s) but only %d present: %d row(s) removed (the wiped==cold and tail-truncation cases)", anchorCount, count, anchorCount-count)
	}
	if tail != anchorTail {
		return unattestedf("record verify: tail hash mismatch — anchor tail %q but record tail %q: the tail row was altered or replaced", short(anchorTail), short(tail))
	}
	return nil
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
