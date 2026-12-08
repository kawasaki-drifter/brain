// Package knowledge is the two stores (docs/01-ARCHITECTURE.md §7.0, docs/02-DELIVERABLES.md L2.2):
//
//	corpus  — what we already know.   READ-MOSTLY. Replaced at provisioning, NEVER written by the
//	          running system. Ingestion (ingestion/, provisioning-time Python — docs/05 §2) writes
//	          the file directly while the system is not serving.
//	record  — what the system has done. APPEND-ONLY. The memory and the audit trail at once.
//
// Both live in ONE FILE (docs/01 §7: one thing the disk governor watches, one thing to re-provision
// if it corrupts, one thing that can corrupt). The distinction is load-bearing and enforced
// structurally here, not by convention:
//
//   - the record is append-only in layers: (1) no Update/Delete/Set method on the Store API; (2) a
//     SQLite trigger ABORTS any UPDATE/DELETE (DML) against the record — refusing raw-DML edits too.
//     DDL is different: DROP TRIGGER+DELETE or DROP TABLE can still destroy the trail (SQLite triggers
//     are DML, not DDL), so prevention stops at DML. The DDL/at-rest layer is DETECTION not prevention:
//     a per-row hash chain (record_chain.go, VerifyRecord) makes any deletion/reorder/edit DETECTABLE
//     on read (24REC-P1), and the L2.3 seal is the at-rest confidentiality backstop. Honest claim:
//     raw DML cannot edit the record; raw DDL cannot edit it UNDETECTED
//     it. An audit trail you can edit is a diary.
//   - the corpus is read-only at runtime because Store has NO exported path that inserts a corpus
//     row. If the serving process cannot write the corpus, generated sandbox code cannot reach a
//     path that does (docs/01 §8 — "read-only is non-negotiable"). Open creates the corpus SCHEMA
//     (idempotent) so a not-yet-provisioned store reads empty; it never writes corpus CONTENT.
//
// Implemented to gates/L2.2/CONTRACT.md, which was written without reading this file.
package knowledge

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"brain/api/envelope"
	"brain/core/opaque"

	// Pure-Go SQLite (no CGo): the core toolchain stays C-free and Python-free (docs/05 §3), which
	// the self-heal reasoning depends on. FTS5 (BM25) and R-Tree are compiled in. The sqlite-vec
	// vector index is L2.5's retrieval funnel, not this store — see REPORT-L2.2 HOLES.
	_ "modernc.org/sqlite"
)

// MaxLimit is the hard cap on any query. Bounded means the bound is real, not advisory
// (docs/02 L2.2: "windowed and bounded — never a full-table scan").
const MaxLimit = 1000

// Store is the ONE FILE. Unexported fields only: there is no struct-literal back door, Open is the
// only constructor, and the method set below is the entire surface — which is what makes "no corpus
// write path" and "no record-mutation path" checkable properties rather than hopes.
type Store struct {
	db        *sql.DB
	anchorKey []byte // 24REC-P2: MAC key for the record anchor; nil = structural-only until the seal wires (24WIRE-P1)

	// classCol is whether THIS opened file's corpus_chunk carries the classification column (L2.7,
	// gates/L2.7/CONTRACT.md §3). CREATE TABLE IF NOT EXISTS (below) adds it only to a brand-new table —
	// an older file, or a gate fixture that raw-SQL-seeded corpus_chunk before this column existed
	// (gates/L3.8, gates/library-scoped-reads), keeps the shape it was created with. Read once at Open
	// (classificationColumnPresent) rather than requireCurrentCorpusSchema's refuse-the-store treatment:
	// unlike retrieval_text/parent_id, a document's classification is additive wire metadata no citing
	// path depends on, so the honest response to its absence is "this store has none to report", not a
	// refusal to open.
	classCol bool

	// THIS PROCESS CLOSED THE DOOR IT WAS READING THROUGH — a fact the appliance OWNS (24REC-P11,
	// attestationOutcome in record_chain.go). It is one of exactly two acts that let a failed attestation
	// stay silent, and it is held here rather than read off an error string for a reason that is not
	// tidiness: database/sql's `errDBClosed` ("sql: database is closed") is UNEXPORTED, so errors.Is cannot
	// reach it and the only alternative is matching its prose — the message match ErrRecordUnattested's own
	// doc rejects by name and gates/record-fault-truth/CONTRACT.md §8.3 refuses as a cheapest green.
	//
	// atomic rather than under appendMu: it is read by VerifyRecord, which is a READER and takes no write
	// lock, and borrowing the writer's lock to read it would make a boot-time verify contend with an append.
	closed atomic.Bool

	// THE WRITE PATH, SERIALISED AND PINNED TO ONE CONNECTION (24REC-P9). SQLite has a single writer, so the
	// serialisation costs nothing that was not already being paid; what it buys is that Append's readings of
	// PRAGMA data_version are comparable at all — that pragma is a LOCAL PROPERTY OF EACH CONNECTION, and it
	// is the signal that says whether anyone but this process has written the file since the writer last
	// walked the record's hash chain. See attestedPrefix in record_chain.go for the measurement and for why
	// every other outcome falls the safe way.
	appendMu  sync.Mutex
	writeConn *sql.Conn      // lazily pinned on the first Append; released by Close
	attested  attestedPrefix // the prefix the NEXT append may skip; only a committed append establishes it

	// THE RECORD'S HIGH-WATER MARK, HELD WHERE THE RECORD'S TABLES ARE NOT (24SPILL-P25,
	// gates/seal-checkpoint). It is (count, tail) as of the last committed Append — the same pair the
	// out-of-table anchor signs, kept in this process's memory, which is the one place on this box a writer
	// holding a path on the mission's RAM scratch cannot reach. Seal writes it into the ciphertext and the
	// next OpenSealed compares it against the record it actually got: that comparison is the difference
	// between a seal that is a CHECKPOINT and a seal that is an ENCODER. See seal_checkpoint.go for why it
	// cannot be read out of the working DB at seal time, which is the naive form of the same fix and a no-op.
	//
	// Guarded by appendMu, like `attested` beside it and for the same reason: the writer is what maintains
	// it, and a value maintained off the write path is a value two appends can disagree about.
	mark      recordCheckpoint
	markKnown bool

	// THE CORPUS'S ATTESTATION, HELD WHERE THE CORPUS TABLE IS NOT (24SPILL-P28, gates/seal-corpus). It is
	// (count, digest) as of the last PROMOTION — the corpus's one in-process writer is SealedStore.
	// ReopenCorpus, which installs the whole table at once rather than a row at a time — kept in this
	// process's memory for the same reason `mark` above is, and never re-read from the working DB at the
	// moment of sealing. See seal_corpus.go: at that moment the working DB is the artefact the attacker
	// rewrote.
	//
	// Its OWN mutex, and not appendMu: the record's mark is guarded by the record's writer because that
	// writer is what maintains it, and borrowing that lock for a value the append path neither reads nor
	// advances would make two unrelated claims contend and imply a relation between them that there is not.
	corpusMu    sync.Mutex
	corpusCP    corpusCheckpoint
	corpusKnown bool

	// WHAT TAKING CUSTODY OF THE CITING PATH'S INDEX FOUND (24SPILL-P30, gates/corpus-index), or nil when it
	// found nothing — which is the ordinary state and means the index agreed with the attested corpus.
	//
	// A VALUE ON THE STORE AND NOT A LOCAL, because ⭐ A VERDICT COMPUTED IS NOT A VERDICT PUBLISHED: the
	// divergence is found in services/knowledge and the only channel an operator reads is in cmd/scd, so a
	// finding that did not outlive the function that computed it would be the silent repair
	// gates/corpus-index/CONTRACT.md §3.1 forbids. Its own mutex for corpusMu's reason one field up.
	indexMu      sync.Mutex
	indexFinding *CorpusIndexFinding

	// THE PATH THIS STORE IS SERVED OUT OF, kept because 24SPILL-P37's remedy has to write a recovered
	// serialization BESIDE it and only the live connection can produce one. It is set right after the
	// struct literal below rather than inside it, deliberately: `s := &Store{db: db}` is the anchor of
	// gates/L2.2's accepted mutant g22f-second-file, and moving a field into that literal would rot an
	// accepted mutant for no property (H-r46-1 — every fix is a candidate rot event).
	path string

	// WHETHER THIS STORE WAS OPENED BY OpenReadOnly (24SIGN-P2, gates/self-knowledge-seal). Close still
	// runs for a store opened this way — OpenReadOnly makes no second Close — but the unconditional
	// `PRAGMA wal_checkpoint(TRUNCATE)` foldWalIntoImage issues is itself a write attempt against a
	// connection that promised (`immutable=1`) never to make one, and its failure-handling fallback
	// (VACUUM INTO a recovered copy) is meant for a mission store whose WAL genuinely could not be
	// folded, not for a read-only open that never had one to fold. Skipping the whole step here is the
	// honest response to "nothing was written to begin with", not a shortcut around a real check.
	readOnly bool

	// WHETHER THE WRITE-AHEAD LOG WAS FOLDED INTO THE FILE THIS MISSION IS ABOUT TO SEAL, and what this
	// appliance did when it could not be (24SPILL-P37, gates/seal-image). See seal_image.go.
	//
	// A VALUE ON THE STORE AND NOT A RETURN OF Close, for the reason that whole finding turns on:
	// SealedStore.Close is Store.Close → Seal → detachScratch, so an error out of the FIRST of those skips
	// the seal, skips the shred and leaves the mission's plaintext on a mounted RAM volume. The report has
	// to travel THROUGH the seal, the way the record mark's absence already does. Its own mutex for
	// corpusMu's reason above.
	foldMu sync.Mutex
	fold   walFoldIn
}

// Open opens (creating if absent) the one file. sqlite-vec + FTS5 + R-Tree in a single file is the
// appliance principle (docs/01 §7). It initialises the SCHEMA — record, corpus, and the append-only
// triggers — but writes no content: an empty store is a store whose corpus has not been provisioned
// and whose record has recorded nothing, which is the honest cold state.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("knowledge: empty store path")
	}
	// One connection file. WAL for durable append; foreign_keys off (schema has none). busy_timeout
	// so a concurrent reader/writer waits rather than erroring — one file, serialised writes.
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("knowledge: open %q: %w", path, err)
	}
	s := &Store{db: db}
	s.path = path
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("knowledge: schema %q: %w", path, err)
	}
	if err := s.requireCurrentCorpusSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	classCol, err := s.classificationColumnPresent()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	s.classCol = classCol
	return s, nil
}

// OpenReadOnly opens an EXISTING store for reading only (24SIGN-P2, gates/self-knowledge-seal): no
// schema migration, no journal-mode change, no write of any kind — not to the file, not to a
// `-wal`/`-shm` sidecar. It exists for the appliance's own pre-built, ship-time-only self-knowledge
// store (`scripts/build-self-knowledge.sh`), which must present identical bytes at every boot: a
// signed bundle's `codesign --verify --deep --strict` hashes it, and Open's unconditional `PRAGMA
// journal_mode=WAL` + `migrate()`'s `CREATE TABLE IF NOT EXISTS` DDL both write even against an
// already-migrated file, which is exactly what fails that check (measured, `24SIGN-P2`'s row).
//
// `mode=ro&immutable=1` is SQLite's own contract for exactly this shape — the caller is promising the
// file will not change while this connection is open — which lets the driver skip the WAL/SHM locking
// machinery entirely rather than relying on an absence of writes it never actually tried to avoid.
//
// Returns the same *Store type `Open` does: every existing read method (Retrieve, DistinctDocIDs,
// ChunksByID, RetrieveDoc, DocumentSummaries, …) keeps working unchanged on a Store opened this way.
func OpenReadOnly(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("knowledge: empty store path")
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return nil, fmt.Errorf("knowledge: open %q read-only: %w", path, err)
	}
	s := &Store{db: db}
	s.path = path
	s.readOnly = true
	if err := s.requireCurrentCorpusSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	classCol, err := s.classificationColumnPresent()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	s.classCol = classCol
	return s, nil
}

// classificationColumnPresent reports whether THIS file's corpus_chunk carries the classification
// column (L2.7) — same pragma_table_info idiom requireCurrentCorpusSchema uses just below, and for the
// same reason: a string destination read from a named column, never a column-count assumption.
func (s *Store) classificationColumnPresent() (bool, error) {
	rows, err := s.db.Query(`SELECT name FROM pragma_table_info('corpus_chunk') WHERE name = 'classification'`)
	if err != nil {
		return false, fmt.Errorf("knowledge: reading corpus_chunk's schema: %w", err)
	}
	defer func() { _ = rows.Close() }()
	has := rows.Next()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("knowledge: reading corpus_chunk's schema: %w", err)
	}
	return has, nil
}

// requireCurrentCorpusSchema refuses a store provisioned before retrieval_text existed (24INGEST-P3) or
// before parent_id existed (parent-child chunking arc, Step 2), rather than migrating it. CREATE TABLE IF
// NOT EXISTS leaves an existing corpus_chunk untouched — a store ingested by an older build is missing
// whichever of these columns postdates it, and this build's queries name them by column, so opening it
// would fail deep inside Retrieve/digestChunkTable with a bare "no such column" instead of a legible
// refusal naming the remedy. The remedy is re-provisioning, not a migration: retrieval_text is a
// synthesised heading-path prefix and a parent section is a synthesised span — neither is data an old
// store carries anywhere to backfill it from.
func (s *Store) requireCurrentCorpusSchema() error {
	// SELECT name FROM pragma_table_info(...), not `PRAGMA table_info(corpus_chunk)` scanned column-by-
	// column: the latter's cid/notnull/pk columns are declared INTEGER, and gates/scan-destination G-CELL-a
	// requires every scan destination on the corpus read path to be of a type measured clean against this
	// driver — an `int`/`any` destination composes the offending cell verbatim into its Scan error. The
	// table-valued-function form reads only the one column this check needs, as a `string` (the safe side),
	// so there is no unsafe destination to reason about at all.
	rows, err := s.db.Query(`SELECT name FROM pragma_table_info('corpus_chunk')`)
	if err != nil {
		return fmt.Errorf("knowledge: reading corpus_chunk's schema: %w", err)
	}
	defer func() { _ = rows.Close() }()

	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("knowledge: reading corpus_chunk's schema: %w", err)
		}
		have[name] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("knowledge: reading corpus_chunk's schema: %w", err)
	}
	if !have["retrieval_text"] {
		return fmt.Errorf("knowledge: this store was provisioned before retrieval_text (24INGEST-P3) — " +
			"its corpus_fts index predates the column BM25 now searches. Re-provision the corpus to bring " +
			"it up to the current schema; this store is refused rather than migrated")
	}
	if !have["parent_id"] {
		return fmt.Errorf("knowledge: this store was provisioned before parent_id existed " +
			"(parent-child chunking arc, Step 2) — the veto now entails against the parent section this " +
			"column references. Re-provision the corpus to bring it up to the current schema; this store " +
			"is refused rather than migrated")
	}
	return nil
}

// Close releases the file. Kept minimal and separate from the deliverable surface.
//
// The pinned write connection is released FIRST: an outstanding *sql.Conn is not an idle connection, so
// db.Close would leave the file held open by it — and on a sealed mission the very next thing that happens
// is Seal reading the working file and detachScratch tearing the RAM device down (sealed_open.go).
// ⭐ AND THE WRITE-AHEAD LOG IS FOLDED INTO THE FILE HERE, EXPLICITLY, BECAUSE THIS IS THE LAST MOMENT ANY
// CONNECTION CAN DO IT (OPEN-FINDINGS 24SPILL-P37, gates/seal-image). Open uses journal_mode(WAL), so from
// that line on this store's database is the main file PLUS its -wal; folding them together was sqlite's
// IMPLICIT, CONDITIONAL, UNREPORTED last-connection checkpoint, and a second process merely HOLDING a
// connection takes it away — sqlite skips it, says nothing, and this function returned <nil> either way.
// Seal is os.ReadFile(workPath) and runs AFTER this, with no handle left to ask.
//
// It is asked for on EVERY close and not only on a sealed one: a store whose WAL was not folded in is a
// store whose file is not its database, whoever reads that file next. See seal_image.go for the measured
// reason the discriminator is `ckpt == log` and neither `busy` nor the -wal's existence, and for the
// recovery that runs when the fold-in could not be completed. ⚠️ ITS FAILURE IS NOT RETURNED HERE — see the
// `fold` field's comment: an error out of this function skips the seal, the shred and the teardown.
//
// ⭐ AND THE SHUTDOWN DOES NOT SPEAK FOR THE DATABASE ENGINE EITHER (24SPILL-P43, gates/engine-words-seam
// §2 P1). ⚠️ THIS CALL SITE IS PRECAUTIONARY AND ITS EVIDENCE IS STATED AS ABSENT rather than implied: the
// builder's whole-image census drove 27 damaged pages and this method returned no error on any of them, so
// unlike Append's and InstallAnchorKey's this site closes a member of §2 P1's class that was never observed
// open. It is here because the class is "every exported entry point" and being on the seam costs a refusal
// nothing — withheldEngineWords is a no-op on every error that does not carry the engine's own sentences.
// Contest it there rather than by finding no measurement behind it.
func (s *Store) Close() error {
	s.appendMu.Lock()
	// 24REC-P11: recorded BEFORE anything is torn down, and before db.Close's own error is even known,
	// because what this flag states is THE DECISION and not its outcome. From this line on, a read of the
	// record that fails because the door is shut is a failure THIS PROCESS CAUSED — see attestationOutcome
	// in record_chain.go. A reader racing the teardown must land on "the appliance closed it", never on an
	// unexplained refusal that becomes a published tamper.
	s.closed.Store(true)
	s.releaseWriteConn()
	s.attested = attestedPrefix{}
	s.appendMu.Unlock()
	// A read-only store never had a WAL to fold in (immutable=1, no write ever attempted) — asking
	// anyway would itself be a write attempt against a connection that promised not to make one, and
	// its failure-handling fallback is meant for a mission store whose WAL genuinely could not be
	// folded (seal_image.go), not for this.
	if !s.readOnly {
		s.setImageFoldIn(s.foldWalIntoImage(context.Background()))
	}
	return withheldEngineWords(roleRecord, s.db.Close())
}

// writeConn/releaseWriteConn manage the pinned write connection. Both are called under appendMu ONLY — the
// pinning is what makes Append's data_version readings comparable, and a second caller taking a different
// connection would silently turn the comparison into a coin toss.
func (s *Store) pinWriteConn(ctx context.Context) (*sql.Conn, error) {
	// THE CONTEXT IS CHECKED EVEN WHEN THE CONNECTION IS ALREADY PINNED, and this line is a measured
	// regression rather than a precaution: database/sql checks the context when it HANDS OUT a connection,
	// and a pinned connection is never handed out again — so without it a client that hung up before the
	// transaction opened got the driver's "interrupted (9)" and errors.Is(err, context.Canceled) stopped
	// holding, for the one failure the writer most needs to be honest about (24REC-P7, G-L2.2j).
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.writeConn != nil {
		return s.writeConn, nil
	}
	c, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	s.writeConn = c
	return c, nil
}

func (s *Store) releaseWriteConn() {
	if s.writeConn != nil {
		_ = s.writeConn.Close()
		s.writeConn = nil
	}
}

// ReopenUnsealed opens a freshly-ingested plaintext corpus as a new served store and carries the
// append-only record from the currently-served store `old` into it (Q2, 24PROV-P2), so an UNSEALED online
// reopen preserves "what the system has done" (docs/00 §3) rather than presenting a cold record. It is the
// unsealed twin of SealedStore.ReopenCorpus's record carry. The old store is left OPEN and serving: on any
// failure this returns an error and the caller keeps serving the prior store (fail-closed, 24PROV-P3).
// `old` may be nil (a cold boot store with no record to carry). The corpus content arrives as a file this
// process OPENS — the serving process never gains an in-process corpus write path (G2.2b).
//
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE EITHER (OPEN-FINDINGS 24SPILL-P47, gates/sealed-exit-seam
// §2 Q1; docs/00 §5). MEASURED, not precautionary, and it is the exit NEITHER 24SPILL-P47's row NOR the
// builder's own H-b82-4 census named: on 4 of 13 damageable leaf pages of an ordinary mission this returned
// `knowledge: reopen (unsealed): carry record: carry record: read source anchor: database disk image is
// malformed (11)` to whoever reloaded the corpus (cmd/scd/main.go's reload path is this function's caller).
// The DEFER is the shape for the same reason ReopenCorpus's teardown is a defer — the property is "whatever
// exit this function takes", and an enumeration per return is short by whichever return is added next.
func ReopenUnsealed(newCorpusPath string, old *Store) (served *Store, err error) {
	defer func() { err = withheldEngineWords(roleMission, err) }()

	st, err := Open(newCorpusPath)
	if err != nil {
		return nil, fmt.Errorf("knowledge: reopen (unsealed): %w", err)
	}
	if old != nil {
		if err := carryRecord(context.Background(), st, old); err != nil {
			_ = st.Close()
			return nil, fmt.Errorf("knowledge: reopen (unsealed): carry record: %w", err)
		}
		// 24SPILL-P50: close the store this reopen REPLACES. The caller publishes `st` into the served
		// pointer under a comment stating "the reopen has already closed the store that was serving" — true
		// on the SEALED path (ReopenCorpus closes its old working store, sealed_open.go) and, until this
		// line, FALSE here: the replaced store's DB connection AND its un-folded WAL leaked on every
		// /v1/provision/ingest. The record is already carried across (above), so `old` holds nothing `st`
		// needs, and both paths close the prior store BEFORE the caller's atomic swap, so this is the same
		// ordering the sealed path already has. Best-effort, matching this file's `_ = st.Close()` on the
		// carry-error path: a close failure only leaves the resource leak this line removes, never touches
		// the corpus now serving, and is no worse than the state before this fix.
		_ = old.Close()
	}
	return st, nil
}

// migrate creates the schema idempotently. The record triggers are the structural half of
// append-only: they make UPDATE and DELETE on the record impossible at the storage layer, so the
// property does not depend on this package being the only writer of the file.
func (s *Store) migrate() error {
	const schema = `
-- The whole envelope is stored VERBATIM as one JSON blob in ` + "`data`" + `. The store never
-- decomposes it into the Domain block — carrying the envelope opaquely is exactly what "the core
-- never reads inside Domain" (gate G2.1a) demands, and it is what makes Domain round-trip verbatim
-- (gate G2.1f). The generic columns beside it exist ONLY to index and window queries (id, time,
-- kind, class are promoted, generic facts — docs/01 §4); nothing domain-specific is ever a column.
CREATE TABLE IF NOT EXISTS record (
	seq          INTEGER PRIMARY KEY AUTOINCREMENT,
	id           TEXT    NOT NULL,
	time_unix_ns INTEGER NOT NULL,
	kind         TEXT    NOT NULL,
	class        TEXT    NOT NULL,
	data         BLOB    NOT NULL,
	prev_hash    TEXT    NOT NULL,
	row_hash     TEXT    NOT NULL
);
-- Time-indexed so every Query is a windowed range scan, never a full-table scan (docs/02 L2.2).
CREATE INDEX IF NOT EXISTS record_time ON record(time_unix_ns);

-- APPEND-ONLY, enforced at the storage layer. The record is the audit trail; an audit trail you can
-- edit is a diary. There is also no Update/Delete/Set Go method (gate G2.2a) — this is the second,
-- deeper line: raw DML (UPDATE/DELETE) is refused; raw DDL is DETECTED by VerifyRecord — the hash chain (middle edits) + the out-of-table anchor (wipe/tail-truncation, 24REC-P2), not prevented; a PRESENT anchor is FORGE-resistant once MAC-keyed by the sealed mission key (24WIRE-P1), and a DELETED anchor on a keyed store is caught by the genesis anchor + record_keyed marker (24REC-P3).
-- THE TRIGGERS REFUSE UPDATE AND DELETE AND DO NOT REFUSE INSERT. Stated here because it went undisclosed
-- for four rounds of tamper-evidence work: a fabricated row needs no DDL at all, only a second connection to
-- this file, and chainRow is an UNKEYED SHA-256 over public columns so the forger chains competently with no
-- secret. The anchor's (count, tail_hash) is the SOLE custodian against an INSERT — and since 24REC-P6 so is
-- Append's own precondition (anchorAgreementTx): the writer REFUSES to extend a record that no longer
-- satisfies the anchor it carries, because re-MAC-ing a fresh anchor over an inserted row signed the very
-- forgery the verifier had just caught.
CREATE TRIGGER IF NOT EXISTS record_no_update
	BEFORE UPDATE ON record
	BEGIN SELECT RAISE(ABORT, 'record is append-only (docs/02 L2.2)'); END;
CREATE TRIGGER IF NOT EXISTS record_no_delete
	BEFORE DELETE ON record
	BEGIN SELECT RAISE(ABORT, 'record is append-only (docs/02 L2.2)'); END;

-- The record ANCHOR (24REC-P2): an out-of-record-table high-water mark — (count, tail_hash) plus a MAC
-- — updated in the SAME transaction as every Append. It catches the two tamper cases the in-record hash
-- chain CANNOT see because both leave a self-consistent surviving chain: a FULL WIPE (0 rows reads as a
-- cold appliance) and TAIL-TRUNCATION (deleting the newest rows keeps count==lastSeq). VerifyRecord
-- cross-checks the walked chain against this anchor: an empty/short record fails when the anchor says N
-- rows with tail hash H existed. SEPARATE table (survives DROP TABLE record); the mac authenticates a
-- PRESENT anchor so a DDL-capable attacker who REWRITES/FORGES it is defeated ONLY when a MAC key is present
-- (the sealed mission key, 24WIRE-P1). With no key (unsealed store today) the anchor is STRUCTURAL detection.
-- The MAC does not by itself defeat DELETION of the anchor (absence is judged before the MAC is read) — that
-- DROP-both case on a keyed store is closed by the genesis anchor + record_keyed marker below (24REC-P3).
-- Single-row invariant: id=0.
CREATE TABLE IF NOT EXISTS record_anchor (
	id         INTEGER PRIMARY KEY CHECK (id = 0),
	count      INTEGER NOT NULL,
	tail_hash  TEXT    NOT NULL,
	mac        TEXT    NOT NULL
);

-- The KEYED marker (24REC-P3). A single MAC'd row written ONCE, at the first InstallAnchorKey, that records
-- "this store was committed to keyed (authenticated) mode". It exists to defeat DROP-BOTH on a keyed store:
-- the record ANCHOR authenticates a PRESENT anchor, but says nothing about an ABSENT one — VerifyRecord's
-- not-present branch adjudicates absence BEFORE the MAC is read, so DROP TABLE record + DROP TABLE record_anchor
-- on a keyed store reopened empty would read cold (present=false, count=0), N authenticated rows silently gone
-- (24REC-P3). This marker is in a SEPARATE table from record/record_anchor, so the drop-both that destroys the
-- trail LEAVES it — and its survival is what tells VerifyRecord "the anchor's absence here is a WIPE, not a
-- genuinely-cold appliance". A genesis anchor (count=0) is written alongside it at keying so a cold keyed store
-- reads present=true; the marker gates that genesis so it is NEVER re-written on a reopen-after-wipe. Single-row
-- invariant: id=0. (A DDL attacker who ALSO drops THIS table returns to cold-shaped — the same recursion the
-- anchor has.)
--
-- WHERE THAT RECURSION ACTUALLY STOPS, CORRECTED (OPEN-FINDINGS 24SPILL-P24, prover pass 95). This comment
-- used to end "it terminates only at the seal, docs/00 §3", and that discharged the whole ladder onto a
-- branch that did not hold it: OpenSealedDB read an ABSENT sealed store as "there is no mission here", so
-- one unlink — no mission key, no DEK, no SQL, no decryption, only write access to a directory — returned
-- rows=0 with VerifyRecord nil and the box came up clean over three authenticated rows. Measured, and
-- reproduced to the byte over 57372 bytes of ciphertext by gates/seal-absence G-ABS-a.
--
-- What is true now, in two parts, because the two attackers are not the same attacker:
--
--   INSIDE THE STORE, the ladder does terminate at the seal. A DDL attacker is writing to the working DB,
--   which exists only on the RAM scratch of a running mission; at rest there is one ciphertext file and
--   every content tamper of it refuses (gates/L2.3's seven arms, re-proved by the same prover pass).
--
--   AT THE FILESYSTEM, it does not terminate — it is BOUNDED. Removing the sealed store is now refused
--   rather than answered as newness, because a successful Seal publishes a mission commitment beside it
--   (seal_commitment.go) and a cold open requires positive evidence that no mission was ever sealed at
--   that path. THE RESIDUE, NAMED RATHER THAN DISCHARGED AGAIN: a writer who can delete the store can
--   generally delete the commitment beside it, and a box with neither is indistinguishable from a box that
--   has never run. The commitment is sealed under the mission key, so it cannot be FORGED; nothing here
--   makes it undeletable. What this closes is the SILENT case — the box can no longer come up reporting
--   never-fired having fired. gates/seal-absence/CONTRACT.md §5 and REVIEW-r62 H-r62-2 hold that level
--   open deliberately; it is not claimed here.
CREATE TABLE IF NOT EXISTS record_keyed (
	id  INTEGER PRIMARY KEY CHECK (id = 0),
	mac TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS corpus_parent (
	id        TEXT PRIMARY KEY,
	text      TEXT NOT NULL,
	loc_start INTEGER NOT NULL DEFAULT 0,
	loc_end   INTEGER NOT NULL DEFAULT 0
);

-- The corpus. Read-only at runtime: no Store method inserts here — ingestion writes the file at
-- provisioning (docs/05 §2). provenance is NOT NULL because citation is a requirement, not a nicety
-- (docs/01 §7); injection_tag travels from ingestion and is re-checked at retrieval assembly (S.1).
--
-- provenance is three fields, not one (docs/02 L2.4, amended 2026-07-24): the SOURCE (provenance
-- column), the LOCATOR (loc_start/loc_end character-offset span into the source for text, loc_page for
-- paginated formats), and the INGEST IDENTITY (ingest_id = provisioning run, ingest_time = RFC3339 UTC
-- admission stamp). All default so a not-yet-provisioned cold store and any older 5-column write still
-- open; ingestion populates them and Retrieve carries them (gate g24g).
CREATE TABLE IF NOT EXISTS corpus_chunk (
	id             TEXT PRIMARY KEY,
	doc_id         TEXT NOT NULL,
	text           TEXT NOT NULL,
	-- What BM25 indexes. NOT the cited span: the text column above is the verbatim locator
	-- target (24INGEST-P1) and the veto's input, and both forbid synthesised prefixes. This
	-- column carries the section-heading path (and, for a table row, the table's header row)
	-- so a chunk is findable by the terms of the section/table it lives in without those terms
	-- entering the citation, the model's context, or the entailment premise (24INGEST-P3).
	retrieval_text TEXT NOT NULL,
	provenance     TEXT NOT NULL,
	injection_tag  TEXT NOT NULL DEFAULT '',
	loc_start      INTEGER NOT NULL DEFAULT 0,
	loc_end        INTEGER NOT NULL DEFAULT 0,
	loc_page       INTEGER NOT NULL DEFAULT 0,
	parent_id      TEXT    NOT NULL DEFAULT '' REFERENCES corpus_parent(id),
	ingest_id      TEXT    NOT NULL DEFAULT '',
	ingest_time    TEXT    NOT NULL DEFAULT '',
	-- L2.7 (gates/L2.7/CONTRACT.md §2/§3): the Scheme.Resolve-derived mark, or '' for a store/row that
	-- predates this column (classCol is false for such a store; the read path never selects this column
	-- by name in that case, so a pre-existing corpus_chunk missing it is never queried for it).
	classification TEXT    NOT NULL DEFAULT ''
);
-- FTS5 gives BM25 over exact tokens (part numbers, callsigns, IDs) — the lexical half of L2.5's
-- funnel. The store provides the index; the dense+RRF+rerank funnel is L2.5.
--
-- ⭐ THE DECLARATION IS SPLICED IN FROM corpusIndexDDL AND IS NOT WRITTEN OUT HERE (24SPILL-P31,
-- gates/corpus-schema). This statement is not only what CREATES the structure the citing path resolves
-- through; it is also what the appliance COMPARES the store's own stored declaration against at both
-- custody seams, because an attacker who writes sqlite_schema chooses that declaration and no digest in
-- this product covers it. A second hand-written copy of it would be free to drift, and a drifted
-- authority does not fail open — it re-declares every honest mission back to a shape this product no
-- longer creates, on every boot. One constant, spliced into the act that establishes it.
` + corpusIndexDDL + `;

-- Per-source locators (docs/02 L2.4 invariant (h); 24L24-F1/24L24-F3C). chunk↔provenance is many-to-many:
-- dedup accumulates every contributing source onto one chunk (24L24-F1). The locator MUST follow — the same
-- content sits at a DIFFERENT offset in each document, so each contributing source carries its OWN
-- character-offset span into THAT source. A deduped chunk naming N sources can then be cited INSIDE every
-- one of them (docs/00 §2), not just the first (a single shared span mis-cites all but the first source).
-- One row per (chunk, contributing source); seq preserves accumulation order. All default so an older
-- writer / cold store still opens; ingestion populates it and Retrieve carries it (gate g24h).
CREATE TABLE IF NOT EXISTS corpus_chunk_source (
	chunk_id  TEXT    NOT NULL REFERENCES corpus_chunk(id),
	seq       INTEGER NOT NULL DEFAULT 0,
	doc_id    TEXT    NOT NULL DEFAULT '',
	loc_start INTEGER NOT NULL DEFAULT 0,
	loc_end   INTEGER NOT NULL DEFAULT 0,
	loc_page  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (chunk_id, seq)
);
`
	_, err := s.db.Exec(schema)
	return err
}

// --- the record: APPEND-ONLY -------------------------------------------------
//
// There is deliberately no Update, Delete, Set, Remove, Overwrite or Truncate method. Not "we don't
// call them" — they do not exist, and the storage triggers back that up (gate G2.2a).

// Append validates via envelope.Validate() and REFUSES anything that fails, then appends one row.
// The store is where validation is enforced on the way in: an entry with no provenance class would
// be silently citable as anything (docs/00 §3), so the zero-value Envelope is refused here.
//
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE EITHER (OPEN-FINDINGS 24SPILL-P43, gates/engine-words-seam
// §2 P1). ⭐ A SEAM IS A CLASS OF CALL SITES, AND A HAND-WRITTEN LIST IS A SAMPLE OF IT: 24SPILL-P38 put the
// three READERS on engine_words.go's seam and stopped there, and this — the record's production WRITER,
// whose error cmd/scd/main.go:133-:140 returns UNCHANGED to the client on /v1/ask, /v1/report and
// /v1/compute — was never on it. Measured by prover pass 110 at TWO different damaged pages:
//
//	knowledge: refusing to append "p110" to the record: record anchor read: database disk image is malformed (11)
//	knowledge: refusing to append "p110" to the record: record tail: database disk image is malformed (11)
//
// 🚨 AND THE RATE IS THE ARGUMENT, NOT THE COUNTER-ARGUMENT: record_anchor is ONE page and EVERY append
// rewrites it, and the record's tail page is the page EVERY append inserts into. Those are exactly the two
// pages in flight when a scratch write fails, which needs no adversary, no mission key and no DEK.
//
// ⚠️ THE SEAM IS ON THE OUTERMOST RETURN AND NOT ON EACH READ, and that is the whole point rather than
// convenience. The anchor-agreement check alone can carry the engine's words out of FOUR different reads,
// the chain-agreement check a fifth, and the INSERT, the anchor write and the commit three more. Seaming
// the reads I could find would reproduce the defect this fix is for one level down — the ninth reader
// added next year is not on a list nobody re-derives. Here the class is closed by CONSTRUCTION: every path
// out of this function goes through one call.
//
// ⚠️ AND THIS COMMENT DELIBERATELY NAMES THOSE TWO CHECKS IN PROSE RATHER THAN BY SYMBOL, which is not
// style — it is a rot I caused and measured. gates/record-wiring's grec-f asserts its mutation landed by
// grepping THIS FILE for the bare name of the chain-agreement function; an earlier draft of this note
// spelled it, the grep found the PROSE, and the mutant refused to apply over a mutation that had applied
// perfectly. ⭐ A GREP CANNOT TELL CODE FROM PROSE (docs/04 #5) — the same trap Query's comment below
// records from the other side, arriving twice in one pass.
//
// ⚠️ AND THE VERDICTS SURVIVE IT, WHICH IS THE HALF MOST LIKELY TO BE MISSED (24SPILL-P43 (P-b)).
// withheldEngineWords is a NO-OP on every error that does not speak for the engine, so a tamper verdict
// keeps its own sentence byte for byte; and when it does fire, engineWordsWithheld.Unwrap keeps the cause
// reachable, so errors.Is(err, ErrRecordUnattested) still holds and cmd/scd/main.go:135 — 24REC-P8's only
// in-flight publication — stays armed. Both directions are gated by G-EWS-b.
//
// ⭐ AND THE WRITER'S HALF OF 24REC-P11 IS TAKEN HERE, FOR THE SAME REASON THE VERIFIER'S IS (record_chain.go,
// attestationOutcome): outside withheldEngineWords, so the third state's sentence composes around the
// withheld paragraph rather than being destroyed by it, and at ONE exit, so a return added below inherits it.
//
// ⚠️ IT IS SAFE TO PUT ON THE WHOLE OF Append ONLY BECAUSE attestationOutcome ASKS FOR THE MARK. This
// function's error space is much wider than an attestation — an invalid envelope, a failed marshal, a
// connection that would not open, an INSERT that would not commit — and none of those is a statement about
// the record. Only a read of the record's own tables that did not deliver carries recordReadFailure, and
// only that is classified. A defer here that classified everything would publish a record fault over a
// malformed envelope.
func (s *Store) Append(ctx context.Context, e envelope.Envelope) (err error) {
	defer func() { err = s.attestationOutcome(ctx, err) }()
	return withheldEngineWords(roleRecord, s.appendEnvelope(ctx, e))
}

func (s *Store) appendEnvelope(ctx context.Context, e envelope.Envelope) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("knowledge: refusing invalid envelope: %w", err)
	}
	// The whole envelope, verbatim. The store carries Domain by never touching it — it marshals the
	// envelope as a whole, so Domain rides inside the blob opaque and intact (gates G2.1a, G2.1f).
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("knowledge: marshalling envelope %q: %w", e.ID, err)
	}
	// 24REC-P9: the write path is SERIALISED and runs on ONE PINNED CONNECTION, because that is what makes
	// the data_version reading below a comparison rather than a coin toss (attestedPrefix, record_chain.go).
	s.appendMu.Lock()
	defer s.appendMu.Unlock()

	// The prefix this append may skip re-walking — AND ITS IMMEDIATE INVALIDATION. Nothing below
	// re-establishes it except a commit that succeeded, so every early return (a refusal, a hung-up client, a
	// disk error) leaves the NEXT append walking from genesis. Fail-safe by construction, rather than by an
	// audit of the return paths that someone has to redo after every edit.
	prefix := s.attested
	s.attested = attestedPrefix{}

	conn, err := s.pinWriteConn(ctx)
	if err != nil {
		return fmt.Errorf("knowledge: append connection %q: %w", e.ID, err)
	}
	// Tamper-evidence (24REC-P1): chain each row to its predecessor's hash. We compute the row hash
	// over the seq the insert WILL get (max(seq)+1), inside a transaction so the read-then-insert is
	// atomic against concurrent appends (one writer by design, but the tx makes the invariant explicit).
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		s.releaseWriteConn() // a connection that cannot begin is not one to keep pinned
		return fmt.Errorf("knowledge: append tx %q: %w", e.ID, err)
	}
	defer func() { _ = tx.Rollback() }()

	// THE FIRST STATEMENT IN THE TRANSACTION, and it is read here rather than later on purpose: measured in
	// exactly this position, a foreign commit that landed before this transaction began is visible to it.
	// An unreadable pragma is not an error — it is simply the absence of permission to skip anything.
	dataVersion, dvErr := dataVersionOf(ctx, tx)

	// 24REC-P6: ESTABLISH THAT THE RECORD STILL SATISFIES ITS OWN ANCHOR, BEFORE WRITING ANYTHING. This used
	// to read prev_hash off the table's tail and the seq off MAX(seq)+1 — both taken from the record as
	// found — and then re-MAC the anchor over the result, which signed an attacker's raw INSERT into
	// attestation on the operator's behalf. The append now extends the anchor's ATTESTED tail or it does not
	// happen: `attested` is the checked pre-state, and prev_hash, seq and the new anchor count are all
	// derived from THAT ONE VALUE rather than from a second look at a table someone else can write to.
	// A disagreement is a refusal — nothing is inserted, and the anchor is left exactly as it was found, so
	// VerifyRecord's verdict on the next boot is the verdict on the tamper and not on the appliance's
	// reaction to it.
	attested, err := anchorAgreementTx(ctx, tx, s)
	if err != nil {
		return fmt.Errorf("knowledge: refusing to append %q to the record: %w", e.ID, err)
	}
	// 24REC-P9: ...AND THAT THE CHAIN ITSELF STILL HOLDS. The check above compares the anchor's count, the
	// tail row_hash and MAX(seq); an in-place edit of a NON-TAIL row moves none of the three, so until this
	// line the set of tampers the WRITE PATH could publish was a PROPER SUBSET of the set the BOOT-TIME
	// verifier detects — the appliance could name a tamper at boot and not while it was serving, and served
	// the edited answer as fact until a restart that on this box may never come. The relation is closed by
	// both detectors calling ONE walk (walkChainFrom), not by this line naming a class.
	if err = s.chainAgreementTx(ctx, tx, prefix, dataVersion, dvErr == nil); err != nil {
		return fmt.Errorf("knowledge: refusing to append %q to the record: %w", e.ID, err)
	}
	prevHash := attested.hash
	nextSeq := attested.count + 1
	timeNS := e.Time.UnixNano()
	rowHash := chainRow(nextSeq, e.ID, timeNS, string(e.Kind), string(e.Class), data, prevHash)
	if _, err = tx.ExecContext(ctx,
		`INSERT INTO record (seq, id, time_unix_ns, kind, class, data, prev_hash, row_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		nextSeq, e.ID, timeNS, string(e.Kind), string(e.Class), data, prevHash, rowHash); err != nil {
		return fmt.Errorf("knowledge: appending %q: %w", e.ID, err)
	}
	// 24REC-P2: update the out-of-record-table high-water anchor in the SAME tx, so (count, tail_hash) and
	// the row it attests commit atomically. It is handed the ATTESTED pre-state, not a count — the new count
	// is one more than the count the anchor SIGNED FOR (24REC-P6), which is the same value nextSeq above is
	// derived from, so the row's seq and the anchor's count cannot disagree.
	if err = updateAnchorTx(ctx, tx, s, attested, rowHash); err != nil {
		return fmt.Errorf("knowledge: append anchor %q: %w", e.ID, err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("knowledge: append commit %q: %w", e.ID, err)
	}
	// THE HIGH-WATER MARK ADVANCES HERE, AND ONLY HERE (24SPILL-P25, gates/seal-checkpoint). It is set from
	// `nextSeq` and `rowHash` — the values this transaction DERIVED from the anchor's attested pre-state and
	// then committed — and never from a second look at `record`. That is 24REC-P6's rule ("the count that
	// gets signed must be derived from the count that was CHECKED") applied to the value the SEAL will
	// attest, and it is what makes the mark say what the record *reached* rather than what the table
	// currently *says*: a writer who drops the table after this line cannot walk it back.
	//
	// Unconditional, and BEFORE the data_version read below on purpose: that read is an optimisation whose
	// failure means "walk from genesis next time", and a failure to read a pragma must not cost the mission
	// the fact that it wrote a row.
	s.mark, s.markKnown = recordCheckpoint{Count: nextSeq, Tail: rowHash}, true

	// The record is now walked-and-sound through the row just committed. Record that, together with the
	// data_version reading that will later say whether anyone else has touched the file since. Read AFTER the
	// commit deliberately: it makes the scheme correct whether or not this connection's own writes move the
	// counter, because the value stored is the post-commit one either way. If it cannot be read there is no
	// permission to skip anything and the prefix simply stays invalid.
	if after, derr := dataVersionOf(ctx, conn); derr == nil {
		s.attested = attestedPrefix{valid: true, dataVersion: after, through: nextSeq, tail: rowHash}
	}
	return nil
}

// Query is BOUNDED. limit is REQUIRED and there is no unbounded variant (no QueryAll). It reads a
// time window of the record, most-recent first, and never returns more than MaxLimit rows.
//
// A previous build shipped a /picture endpoint with no limit cap and a /purge that accepted an
// unbounded future cutoff (which wipes everything) on an unauthenticated socket (docs/02 L2.2).
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE (OPEN-FINDINGS 24SPILL-P38 (P-f), gates/seal-readback
// §2 P4). This is the reader 24SPILL-P38 measured handing the operator "database disk image is malformed
// (11)" verbatim — the box OPENS over that payload, so seal_image.go's unopenableSealedMission is never
// reached, and docs/00 §5 forbids the sentence BY NAME. See engine_words.go for why the text is REPLACED
// rather than wrapped.
//
// ⚠️ THE PAIR IS UNCHANGED AND THAT IS DELIBERATE. Over 24SPILL-P38's payload this call returns 57 of the 60
// rows the mission appended TOGETHER WITH the error, and a caller that logs the error and serves the rows
// publishes a short audit trail as if it were the trail. What a caller should do with that pair is
// gates/seal-readback §5's named residual and H-r72-1's territory — no arm asserts it, and answering it here
// would be a second finding's fix smuggled into this one.
func (s *Store) Query(ctx context.Context, q Query) ([]envelope.Envelope, error) {
	if q.Limit <= 0 {
		return nil, fmt.Errorf("knowledge: Query needs Limit > 0 — bounded means the bound is REQUIRED, "+
			"not defaulted (a default is a number someone raises later); got %d", q.Limit)
	}
	if q.Limit > MaxLimit {
		return nil, fmt.Errorf("knowledge: Query Limit %d exceeds MaxLimit %d — the cap is enforced, not "+
			"advisory", q.Limit, MaxLimit)
	}
	// ⚠️ THE BOUND STAYS IN THIS FUNCTION AND THE READ IS WHAT MOVED, AND THAT IS THE EXAM'S SHAPE RATHER
	// THAN THE PRODUCT'S. gates/record-custody's g-rec-c anchors on this function's OPENING TWO LINES — the
	// signature and the lower-bound guard just above — because docs/02 L2.2's cap is the thing the custody
	// seam must not be moved above. Extracting the whole body rotted it; extracting everything BELOW the
	// bound leaves both of that mutant's anchors byte-identical and its guards (seam line > cap line) still
	// true. Measured with --verify-applies, not assumed. ⭐ H-r46-1 / REVIEW-r74.
	//
	// ⚠️ AND NOTHING IN THIS COMMENT QUOTES THE GUARD'S SOURCE LINE, WHICH IS NOT PEDANTRY — IT IS A ROT I
	// CAUSED AND MEASURED. gates/L2.2's g22c mutates the FIRST occurrence of that line and then greps the
	// file to prove it is gone; an earlier draft of this comment quoted it verbatim, the grep found the
	// PROSE, and the mutant reported "guard still present" and refused to apply over a mutation that had
	// applied perfectly. ⭐ A GREP CANNOT TELL CODE FROM PROSE (docs/04 #5) — the same trap seal-image's own
	// g-img-b documents from the other side, arriving here through a builder's comment.
	out, err := s.queryRecordRows(ctx, q)
	return out, withheldEngineWords(roleRecord, err)
}

func (s *Store) queryRecordRows(ctx context.Context, q Query) ([]envelope.Envelope, error) {
	// ⭐ AND THE SET OF OBJECTS THIS STORE DECLARES IS TAKEN CUSTODY OF HERE TOO, BEFORE THE ROWS ARE READ
	// (OPEN-FINDINGS 24SPILL-P35, gates/record-custody). 24SPILL-P33 put this question in front of
	// Retrieve; removable() admits an index over ANY table this appliance defines, so the REMEDY was never
	// corpus-scoped — ITS INVOCATION WAS. A covering index added over `record` while this mission is up is
	// answered out of INSTEAD OF the rows, so the same live handle that served the truth a second earlier
	// serves genuine ids under a genuine anchor carrying a tier this mission never claimed. See
	// record_custody.go for the measurement, for the CLASS this is one member of, and for the window this
	// does not close.
	//
	// IT IS AFTER THE BOUND AND BEFORE THE READ, and both halves are load-bearing. Before the read, because
	// a check that runs once the rows have been scanned reports correctly to a caller already holding the
	// forged envelopes. After the bound, because Limit is docs/02 L2.2's frozen property and a seam that
	// took an early return past it would answer this finding by re-opening the one a previous build shipped
	// (gates/record-custody/CONTRACT.md §2 P4, §6.6).
	if err := s.takeRecordCustodyAtRead(ctx); err != nil {
		return nil, err
	}

	var where []string
	var args []any

	if len(q.Kinds) > 0 {
		marks := make([]string, len(q.Kinds))
		for i, k := range q.Kinds {
			marks[i] = "?"
			args = append(args, string(k))
		}
		where = append(where, "kind IN ("+strings.Join(marks, ",")+")")
	}
	if !q.Since.IsZero() {
		where = append(where, "time_unix_ns >= ?")
		args = append(args, q.Since.UnixNano())
	}
	if !q.Until.IsZero() {
		where = append(where, "time_unix_ns <= ?")
		args = append(args, q.Until.UnixNano())
	}
	// Cursor is an opaque seq boundary for pagination: rows strictly older (smaller seq) than it.
	if q.Cursor != "" {
		cur, err := strconv.ParseInt(q.Cursor, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("knowledge: bad cursor %q", q.Cursor)
		}
		where = append(where, "seq < ?")
		args = append(args, cur)
	}

	sqlText := "SELECT seq, data FROM record"
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += " ORDER BY seq DESC LIMIT ?"
	args = append(args, q.Limit)

	rows, err := s.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("knowledge: query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []envelope.Envelope
	for rows.Next() {
		// THROUGH intCell, NOT INTO *int64. This is the THIRD reader of record.seq; 85ccaf3b routed the
		// other two (walkChainFrom, carryRecord) and did not reach this one, in a different file —
		// ⭐ A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS, AND A SWEEP THAT STOPS AT A FILE BOUNDARY
		// TESTS THE HYPOTHESIS ON PART OF THE CLASS. `gates/scan-destination` G-CELL-b was RED at HEAD on
		// exactly this line (CONTRACT.md §8.5) and this is its named remediation.
		//
		// TWO FACTS ABOUT ITS REACH, BOTH MEASURED THIS SESSION RATHER THAN REASONED, because between them
		// they are the whole severity argument and one of them was recorded the wrong way round:
		//
		//   1. THE CELL CANNOT BE POISONED HERE TODAY — seq is INTEGER PRIMARY KEY AUTOINCREMENT, a rowid
		//      alias, and SQLite refuses text in it outright: an INSERT of a corpus-shaped string into
		//      record.seq returns `datatype mismatch (20)` and stores nothing. That is affinity being an
		//      actual CONSTRAINT here, unlike every plain-INTEGER column around it.
		//   2. THE CHANNEL, HOWEVER, IS OPEN AND WIDE. §8.5 states that Store.Query's only production
		//      caller is cmd/scd/worthalook.go:36, which drops the error. There is a SECOND:
		//      cmd/scd/main.go:719 (handleTransparency) does `http.Error(w, err.Error(), 500)`. Measured:
		//      a failing Query renders as the response body `knowledge: query: sql: database is closed`,
		//      HTTP 500 — Query's composed text, verbatim, into an HTTP response.
		//
		// So the safety here rests ENTIRELY on fact 1, a schema property one ALTER TABLE from changing,
		// and not at all on the delivery. That is precisely the position the safe-side rule exists to
		// refuse: a destination should not have to be individually proven unexploitable to be made safe.
		var seq intCell
		var data []byte
		if err := rows.Scan(&seq, &data); err != nil {
			return nil, fmt.Errorf("knowledge: scan: %w", err)
		}
		// Reconstructed verbatim from the whole-envelope blob — Domain included, untouched.
		var e envelope.Envelope
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, fmt.Errorf("knowledge: unmarshalling record seq %d: %w", seq, err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Query selects a bounded time window of the record. See the field docs on the type.
type Query struct {
	Kinds  []envelope.Kind
	Since  time.Time
	Until  time.Time
	Limit  int // REQUIRED, > 0. Refused if <= 0; refused if > MaxLimit.
	Cursor string
}

// --- the corpus: READ-ONLY AT RUNTIME ----------------------------------------
//
// There is no exported write path on Store for the corpus. Ingestion (provisioning-time Python)
// writes the file directly while the system is not serving; the serving process only reads.

// Retrieve reads the corpus. It is BOUNDED (TopK required, capped at MaxLimit) and it will NEVER
// return a chunk with empty provenance — citation is a requirement, not a nicety (docs/01 §7): an
// uncitable chunk reaching the model is how an answer gets a source it cannot name.
//
// This is the store's read primitive over the corpus. The precision funnel — dense + BM25 → RRF →
// cross-encoder rerank → 3-5 (docs/01 §7) — is L2.5 and consumes this. When Text is present it
// ranks by FTS5/BM25; otherwise it returns a bounded slice of the corpus.
// ⭐ AND IT DOES NOT SPEAK FOR THE DATABASE ENGINE EITHER (24SPILL-P38 (P-f), gates/seal-readback §2 P4).
// This is the CITING path, and 24SPILL-P38 measured it answering "knowledge: retrieve: database disk image
// is malformed (11)" over an image whose seal had reported the shutdown clean. engine_words.go.
func (s *Store) Retrieve(ctx context.Context, q RetrieveQuery) ([]Chunk, error) {
	out, err := s.retrieveCorpus(ctx, q)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) retrieveCorpus(ctx context.Context, q RetrieveQuery) ([]Chunk, error) {
	if q.TopK <= 0 {
		return nil, fmt.Errorf("knowledge: Retrieve needs TopK > 0; got %d", q.TopK)
	}
	if q.TopK > MaxLimit {
		q.TopK = MaxLimit
	}

	// ⭐ AND THE SET OF OBJECTS THIS STORE DECLARES IS TAKEN CUSTODY OF HERE, BEFORE THE QUESTION IS ASKED
	// (OPEN-FINDINGS 24SPILL-P33, gates/corpus-live). ⭐ A CHECK AT THE SEAM IS A CLAIM ABOUT THE SEAM, NOT
	// ABOUT THE MISSION: 24SPILL-P32's custody was called from the two BOOTS and from nowhere else, and
	// docs/00 §1's box "runs dark" — it does not reboot between the plant and the next question. A covering
	// index added over corpus_chunk while this mission is up is answered out of INSTEAD OF the rows, so the
	// same live handle that served the truth a second earlier serves a genuine chunk id, under a genuine
	// provenance, carrying text that is in no document this box holds. See corpus_live.go for the
	// measurement, for why the cheap schema-cookie gate is deliberately NOT taken, and for the window this
	// does not close.
	//
	// IT IS BEFORE BOTH ARMS BECAUSE BOTH ARMS ARE FORGED BY IT, and the library arm is the cheaper of the
	// two (its ORDER BY id is served by the foreign index's own first column, so it needs no statistics row
	// at all). It costs one scan of sqlite_schema against a product constant — O(schema), not O(corpus).
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}

	var (
		rows *sql.Rows
		err  error
	)
	// provenance <> '' is the structural guard: an uncitable chunk cannot even be selected. The Go
	// re-check below is belt-and-suspenders on the same invariant.
	// LEFT JOIN corpus_parent, not a second per-chunk query: many admitted chunks share one parent (every
	// row of one table), so this costs one extra column per row rather than one extra round trip per
	// chunk. COALESCE to the empty/zero value on the unmatched side — parent_id can be '' (an older-shape
	// row that requireCurrentCorpusSchema would already have refused to open, or a defaulted test fixture)
	// — and NULL is not a type gates/scan-destination's intCell/string destinations accept.
	// classSelect/classScan — L2.7 (gates/L2.7/CONTRACT.md §3): appended only when THIS file's
	// corpus_chunk carries the column (classCol), so a fixture that raw-SQL-seeded the older shape
	// (gates/L3.8, gates/library-scoped-reads) is queried for exactly the columns it has.
	classSelect := ""
	if s.classCol {
		classSelect = ", c.classification"
	}
	scopeClause, scopeArgs := docIDsInClause("c.doc_id", q.DocIDs)
	if strings.TrimSpace(q.Text) != "" {
		args := append([]any{ftsQuery(q.Text)}, scopeArgs...)
		args = append(args, q.TopK)
		rows, err = s.db.QueryContext(ctx,
			`SELECT c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
			        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
			        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
			        c.ingest_id, c.ingest_time`+classSelect+`
			   FROM corpus_fts f JOIN corpus_chunk c ON c.rowid = f.rowid
			   LEFT JOIN corpus_parent p ON p.id = c.parent_id
			  WHERE corpus_fts MATCH ? AND c.provenance <> ''`+scopeClause+`
			  ORDER BY bm25(corpus_fts) LIMIT ?`,
			args...)
	} else {
		args := append(append([]any{}, scopeArgs...), q.TopK)
		rows, err = s.db.QueryContext(ctx,
			`SELECT c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
			        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
			        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
			        c.ingest_id, c.ingest_time`+classSelect+`
			   FROM corpus_chunk c
			   LEFT JOIN corpus_parent p ON p.id = c.parent_id
			  WHERE c.provenance <> ''`+scopeClause+` ORDER BY c.id LIMIT ?`,
			args...)
	}
	if err != nil {
		return nil, fmt.Errorf("knowledge: retrieve: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Chunk
	for rows.Next() {
		var c Chunk
		// The locator columns are scanned through intCell, not into the int fields directly: a scan
		// destination of a type the exam has not MEASURED clean is one database/sql may compose the CELL
		// into an error about, which is the whole mechanism of 24SPILL-P7 (see intCell — and note that
		// "is a sql.Scanner" is NOT the test; four of the standard library's own are on the leaking side).
		// This frame is the
		// one that has no withholding at all — it fails BEFORE chunkSources is ever called, so
		// corpusReadError cannot help it.
		var start, end, page, parentStart, parentEnd intCell
		dest := []any{&c.ID, &c.DocID, &c.Text, &c.RetrievalText, &c.Provenance, &c.InjectionTag,
			&start, &end, &page, &c.ParentID, &c.ParentText, &parentStart, &parentEnd,
			&c.IngestID, &c.IngestTime}
		if s.classCol {
			dest = append(dest, &c.Classification)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("knowledge: retrieve scan: %w", err)
		}
		c.Locator.Start, c.Locator.End, c.Locator.Page = int(start), int(end), int(page)
		c.ParentLocator.Start, c.ParentLocator.End = int(parentStart), int(parentEnd)
		if c.Provenance == "" {
			// Unreachable given the SQL filter, but the invariant is too important to leave implicit:
			// a chunk with no provenance never leaves Retrieve, full stop.
			continue
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The main scan is exhausted (connection released to the pool), so it is safe to issue the per-source
	// reads now. Each chunk's Sources are its per-source locators (invariant (h)); a chunk with no rows in
	// corpus_chunk_source (an older single-span writer, or a cold store) carries a nil Sources rather than
	// failing — absence is honestly represented, and g24h reds on the missing entry, not on a scan error.
	for i := range out {
		srcs, err := s.chunkSources(ctx, out[i].ID)
		if err != nil {
			// The error is returned AS IT CAME. It is composed by the function that holds the identity, and
			// composing it here — where out[i].ID is also in scope and `%q` is right there — is what
			// 24SPILL-P4 measured. See corpusReadError below.
			return nil, err
		}
		out[i].Sources = srcs
	}
	return out, nil
}

// DocIDsForChunks resolves exactly the chunk ids it is given to their document ids — a TARGETED lookup,
// never a bulk scan. `Retrieve`'s own `TopK` is capped at `MaxLimit` (docs/02 L2.2), which is the right
// bound for a retrieval round but the wrong tool for "does chunk X still exist": a caller that built a
// chunk-id→doc-id map by bulk-scanning the first `MaxLimit` chunks would silently lose any id sorting past
// the cap once the corpus exceeds it (`24WALR-P3`). This issues one `WHERE id IN (...)` against the ids
// actually asked for, so the result is correct at any corpus size — it costs one query sized to the
// caller's own citation list, not to the corpus. A chunk id with no matching row (removed from the corpus,
// never existed, or not citable — same `provenance <> ''` guard `Retrieve` enforces) is simply absent from
// the returned map: honest absence, not an error.
func (s *Store) DocIDsForChunks(ctx context.Context, chunkIDs []string) (map[string]string, error) {
	out, err := s.docIDsForChunks(ctx, chunkIDs)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) docIDsForChunks(ctx context.Context, chunkIDs []string) (map[string]string, error) {
	out := map[string]string{}
	// Dedupe so the query (and its placeholder count) is sized to the DISTINCT ids asked for, never to
	// however many times one chunk happens to be cited across the caller's rows.
	seen := make(map[string]bool, len(chunkIDs))
	args := make([]any, 0, len(chunkIDs))
	placeholders := make([]string, 0, len(chunkIDs))
	for _, id := range chunkIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		args = append(args, id)
		placeholders = append(placeholders, "?")
	}
	if len(args) == 0 {
		return out, nil
	}
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}
	const op = "resolving citation chunk ids to document ids"
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, doc_id FROM corpus_chunk WHERE provenance <> '' AND id IN (`+
			strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil, corpusReadFailure(op, fmt.Sprintf("%d requested chunk id(s)", len(args)), err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, docID string
		if err := rows.Scan(&id, &docID); err != nil {
			return nil, corpusReadFailure(op, fmt.Sprintf("%d requested chunk id(s)", len(args)), err)
		}
		out[id] = docID
	}
	if err := rows.Err(); err != nil {
		return nil, corpusReadFailure(op, fmt.Sprintf("%d requested chunk id(s)", len(args)), err)
	}
	return out, nil
}

// ChunksByID resolves exactly the chunk ids it is given to their full chunk content — a TARGETED lookup,
// never a bulk scan, the SAME shape DocIDsForChunks already takes for 24WALR-P3's doc-id resolution
// (`WHERE id IN (...)`, sized to the caller's own id list, correct at any corpus size). It exists because a
// caller that resolves a PRIOR citation by bulk-scanning Retrieve's own capped top-K (or a boot-time
// snapshot bounded by MaxLimit) silently loses any id sorting past that cap once the corpus exceeds it —
// `24THREAD-P1`, the same class of defect 24WALR-P3 named for document-id resolution. A requested id with
// no matching row (removed from the corpus, never existed, or not citable — the same `provenance <> ''`
// guard Retrieve enforces) is simply absent from the result: honest absence, not an error.
func (s *Store) ChunksByID(ctx context.Context, chunkIDs []string) ([]Chunk, error) {
	out, err := s.chunksByID(ctx, chunkIDs)
	return out, withheldEngineWords(roleCorpus, err)
}

func (s *Store) chunksByID(ctx context.Context, chunkIDs []string) ([]Chunk, error) {
	seen := make(map[string]bool, len(chunkIDs))
	args := make([]any, 0, len(chunkIDs))
	placeholders := make([]string, 0, len(chunkIDs))
	for _, id := range chunkIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		args = append(args, id)
		placeholders = append(placeholders, "?")
	}
	if len(args) == 0 {
		return nil, nil
	}
	if err := s.takeCorpusInventoryCustodyAtRead(ctx); err != nil {
		return nil, err
	}
	const op = "resolving citation chunk ids to their chunk content"
	// Same column set, same parent join and classCol handling as retrieveCorpus's own scan (above) — a
	// targeted lookup is still a read of the same table shape, not a second, independently-tuned one.
	classSelect := ""
	if s.classCol {
		classSelect = ", c.classification"
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.doc_id, c.text, c.retrieval_text, c.provenance, c.injection_tag,
		        c.loc_start, c.loc_end, c.loc_page, c.parent_id,
		        coalesce(p.text, ''), coalesce(p.loc_start, 0), coalesce(p.loc_end, 0),
		        c.ingest_id, c.ingest_time`+classSelect+`
		   FROM corpus_chunk c
		   LEFT JOIN corpus_parent p ON p.id = c.parent_id
		  WHERE c.provenance <> '' AND c.id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil, corpusReadFailure(op, fmt.Sprintf("%d requested chunk id(s)", len(args)), err)
	}
	defer func() { _ = rows.Close() }()

	var out []Chunk
	for rows.Next() {
		var c Chunk
		var start, end, page, parentStart, parentEnd intCell
		dest := []any{&c.ID, &c.DocID, &c.Text, &c.RetrievalText, &c.Provenance, &c.InjectionTag,
			&start, &end, &page, &c.ParentID, &c.ParentText, &parentStart, &parentEnd,
			&c.IngestID, &c.IngestTime}
		if s.classCol {
			dest = append(dest, &c.Classification)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, corpusReadFailure(op, fmt.Sprintf("%d requested chunk id(s)", len(args)), err)
		}
		c.Locator.Start, c.Locator.End, c.Locator.Page = int(start), int(end), int(page)
		c.ParentLocator.Start, c.ParentLocator.End = int(parentStart), int(parentEnd)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, corpusReadFailure(op, fmt.Sprintf("%d requested chunk id(s)", len(args)), err)
	}
	for i := range out {
		srcs, err := s.chunkSources(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Sources = srcs
	}
	return out, nil
}

// corpusReadError is how the corpus read path reports a failure that was ABOUT a particular chunk, and it
// exists so that a failure about an identity cannot be composed INTO a message naming it.
//
// OPEN-FINDINGS `24SPILL-P4` (prover pass 81), `gates/knowledge-spill/CONTRACT.md`. What shipped here was
// `fmt.Errorf("… for chunk %q: %w", out[i].ID, err)` — one line, correct-looking, and the identifier is
// composed into the message UNCONDITIONALLY, before anyone inspects the error. `cmd/scd` logs the errors of
// this path whole and `cmd/superd` hands `cmd/scd` fd 1 and fd 2 pointing at `runDir/target.log`, so the
// string comes to rest in plaintext on the volume that carries the sealed store and OUTSIDE it. Crypto-shred
// destroys what is encrypted under the DEK; this is not, so a completed, honest zeroize leaves it byte-intact.
//
// WHY THE FIX IS HERE AND NOT AT THE CALL SITE THAT PRINTS IT. Builder round b50 closed this class by
// sweeping `cmd/scd` for mission-derived values passed as FORMAT ARGUMENTS. It could not see this one,
// because it is not a format argument — it is an error string, built in a library package and printed by a
// caller with no idea what is inside it. A PERIMETER DEFINED OVER CALL SITES IS BLIND TO A VALUE THAT
// ARRIVES WRAPPED IN AN ERROR. So the perimeter has to be a property of the VALUE, enforced where the value
// is born, which is `H-b50-7`'s "at their source types" one package earlier than b50 placed it.
//
// WHAT IT DOES NOT CLAIM. `Chunk{ID, DocID, Provenance}` are `string` and are FROZEN
// (`gates/knowledge-spill/CONTRACT.md` §3, `gates/known-set` §4), so nothing here stops a future
// contributor writing `%q` of an id by hand — the compiler does not carry this the way it carries
// `opaque.Ref` itself. What this does is make the composed-by-hand form the ODD one out: the read path has
// one failure type, it takes the identity as a value it will withhold, and the ordinary way to report a
// failure about a chunk no longer has a slot for its name.
//
// THE IDENTITY IS STILL RETURNED TO THE CALLER, and that is not a loophole — it is the requirement.
// Retrieve's whole job is citation (`gates/L2.2` `G2.2e`); making the error clean by making the chunk
// anonymous would break the product to green a gate.
type corpusReadError struct {
	// op is product-fixed prose — it names the OPERATION, is identical on a blank box, and is therefore
	// outside core/opaque's perimeter by that package's own definition.
	op string
	// ref is the identity the operation was about. It renders as a count and a keyed handle; the operator
	// correlates on the handle, and `Reveal` is the audited route for anyone who genuinely needs the value.
	ref opaque.Ref
	err error
}

func (e *corpusReadError) Error() string {
	return fmt.Sprintf("knowledge: %s %v: %v", e.op, e.ref, e.err)
}

// Unwrap keeps errors.Is/As working through the withholding: the CAUSE is not withheld, only the identity.
// An operator diagnosing this needs to know it was a missing table or an IO error.
//
// ⚠️ THIS COMMENT USED TO GIVE A REASON, AND THE REASON WAS FALSE (`24SPILL-P7`, prover pass 82). It said
// the cause was safe to disclose because it is "product-fixed text from the driver". `database/sql`
// composes the OFFENDING COLUMN VALUE into a Scan error whenever the destination is off the SAFE side named
// in intCell below, so the cause was product-fixed text WITH A CORPUS CELL INSIDE IT — and the withheld
// identity and the disclosed cell arrived in the same log line. **The claim was not wrong about the code; it
// was wrong about `database/sql`, which nobody had read.** What makes it true now is intCell below, not the
// driver's good manners: the cause is safe because every destination on this path is of a type the exam
// MEASURED clean this run, or is intCell, whose withholding is driven rather than assumed
// (`gates/scan-destination` `G-CELL-b` + `G-CELL-c`).
//
// ⚠️ AND THAT SENTENCE HAS NOW BEEN WRONG TWICE, WHICH IS WHY IT NO LONGER NAMES A TYPE PROPERTY. Until
// REVIEW r58 it read "…is a string or a sql.Scanner", and `sql.NullInt64`, `sql.NullInt32`, `sql.NullBool`
// and `sql.NullFloat64` are all `sql.Scanner`s that compose the cell verbatim. Same shape as the 24SPILL-P7
// correction above, one level up: a reason that sounded like a mechanism and was a guess about one.
//
// ⚠️ AND THE CORRECTION ITSELF WAS FIRST WRITTEN TOO NARROW — it said "no destination on this path is
// NUMERIC any more" (`24SPILL-P8`, prover pass 83). See intCell: numeric is one member of the unsafe side,
// not the boundary.
func (e *corpusReadError) Unwrap() error { return e.err }

func corpusReadFailure(op, identity string, cause error) error {
	return &corpusReadError{op: op, ref: opaque.Wrap(identity), err: cause}
}

// intCell is a STORED INTEGER cell on its way into a Go integer, and it exists so that the DATABASE DRIVER
// never gets the chance to format the cell's contents into an error.
//
// It began as the CORPUS path's (a Locator's span). Since CENSUS-TRACKB-SEAL-S1 §5 it is also the RECORD
// path's: `record.time_unix_ns`, `record_anchor.count` and `record.seq` in record_chain.go, and since
// TRACKB-SEAL Session 2 the third reader of `record.seq`, in `Query` above. That was not a generalisation
// for its own sake — the record path was MEASURED disclosing a planted cell verbatim through
// `converting driver.Value type string ("…") to a int64`, onto the same durable channel, because the class
// rule below had been applied to the corpus reads and `gates/scan-destination` G-CELL-a's census marks the
// record reads "reported only — not a corpus read". ⭐ A CENSUS WHOSE PREDICATE EXCLUDES A MEMBER REPORTS
// THE CLASS CLEAN.
//
// OPEN-FINDINGS `24SPILL-P7` (prover pass 82), `gates/knowledge-spill/CONTRACT.md` §6 `G-KSP-b`; and the
// CLASS RULE below is `24SPILL-P8` (prover pass 83, as corrected by REVIEW r58's measurement),
// `gates/scan-destination/CONTRACT.md` `G-CELL-a` + Amendment 1 (`G-CELL-b`/`-c`).
//
// ═══ THE CLASS RULE, STATED BY ITS SAFE SIDE. THIS IS THE PART TO GREP. ═══
//
// **A SCAN DESTINATION THAT RECEIVES A STORED CELL MUST BE OF A TYPE THE EXAM HAS MEASURED CLEAN AGAINST
// THIS DRIVER. BELONGING TO `sql.Scanner` CLEARS NOTHING, AND NEITHER DOES ANY OTHER PROPERTY YOU CAN READ
// OFF A TYPE'S NAME.** The safe side is a MEASUREMENT, not a predicate — that is the whole correction, and
// it is the third revision of this rule (both earlier ones are below, kept because each was believed).
//
// The measurement, run against the product's own driver and re-run on every exam by
// `gates/scan-destination` `G-CELL-b`, which PRINTS THE MATRIX pass or fail:
//
//	CLEAN (the cell does not appear in the Scan error)   `string`  `[]byte`  `any`  `time.Time`
//	                                                     `sql.NullString`  `sql.NullTime`  `sql.RawBytes`
//	DISCLOSES THE CELL, VERBATIM                         `int` `int32` `int64` `uint64` `float64` `bool`
//	                                                     `sql.NullInt64`  `sql.NullInt32`
//	                                                     `sql.NullBool`   `sql.NullFloat64`
//
// ⚠️ DO NOT COPY THAT TABLE ANYWHERE AS A LIST OF NAMES. It is a photograph of a measurement, and its only
// authority is that `G-CELL-b` takes the photograph again every run and hard-stops INCONCLUSIVE — never
// clean — on a destination type it did not measure. A type that is on the clean side here and not on the
// clean side there is the gate being right and this comment being stale.
//
// ⚠️ "CLEAN" IS A CLAIM ABOUT THE ERROR TEXT AND NOTHING ELSE. `string`, `[]byte`, `any`, `sql.RawBytes`
// and `sql.NullString` are clean because they ACCEPT the cell with no error at all — the bytes still flow
// into the program, which is what a read is for. This rule bounds what `database/sql` COMPOSES INTO A
// FAILURE, which is the byte that ends up in a log line or an HTTP body next to an operator's own text.
//
// ⚠️ AN IN-PACKAGE `sql.Scanner` — `intCell` itself — IS NOT CLEARED BY ITS INTERFACE EITHER. It is clean
// because `Scan` and `parse` below WITHHOLD, and `gates/scan-destination` `G-CELL-c` drives that behaviour
// against a real poisoned store rather than trusting the type. Write a Scanner that delegates —
// `func (c *cell) Scan(v any) error { return c.n.Scan(v) }` with an `sql.NullInt64` inside — and it
// discloses while reading as a careful fix; both censuses in that unit clear it and only the drive catches
// it. That is a recorded mutant (`gcell-c-a-scanner-that-delegates-to-database-sql`), not a worry.
// ⭐ A CENSUS CLEARS A NAME; ONLY A DRIVE CLEARS A BEHAVIOUR.
//
// ⚠️ REVISION 2 OF THIS RULE SAID "A `string` OR A `sql.Scanner`", AND THE `sql.Scanner` HALF WAS
// MEASURABLY FALSE (REVIEW r58, 2026-08-02). Four standard-library implementations of that very interface
// compose the cell verbatim — see the matrix. The rule cleared them because pass 83 measured the interface
// through ONE implementation, written by the gate itself, which returned a constant error.
// ⭐ A MEASUREMENT OF ONE IMPLEMENTATION IS NOT A MEASUREMENT OF AN INTERFACE.
//
// ⚠️ REVISION 1 SAID "WHENEVER THE DESTINATION IS NUMERIC", AND THAT WORD WAS MEASURABLY TOO NARROW
// (`24SPILL-P8`, prover pass 83). There is not one composer, there are at least two, on different code
// paths: convertAssign's reflection branch formats with `%q` for the numeric destinations, and
// `driver.Bool.ConvertValue` formats with `%v` for a `*bool` — measured, `sql: Scan error on column index
// 0, name "c": sql/driver: couldn't convert "SECRET-CELL-VALUE-38SMB4471" into type bool`. **THE CELL,
// DISCLOSED, AND A BOOL IS NOT NUMERIC.** A future contributor adding a column that reads naturally as a
// flag — `is_redacted`, `ocr_verified`, `has_table` — and consulting that rule would CORRECTLY clear a
// `*bool`, and the failure would be silent.
//
// THE TWO CORRECTIONS ARE THE SAME MISTAKE, MADE TWICE, IN THE SAME DIRECTION: each stated the perimeter
// as a PROPERTY OF THE DESTINATION'S TYPE — numeric, then implements-an-interface — when the mechanism has
// no such property. What leaks is an open list of stdlib code paths that grows when `database/sql` does,
// and nobody notices when it should have been re-derived; so the rule is stated by its SAFE side, and the
// safe side is held by an executing measurement rather than by a sentence, precisely because a sentence is
// what was wrong both times. It is the same inversion `core/opaque` already made.
// ⚠️ The rule is a hypothesis about a MECHANISM, not a summary of this fix's call sites: *a fix at one site
// is a hypothesis about a CLASS*, and twice now the hypothesis, not the site, is what was wrong.
//
// ═══════════════════════════════════════════════════════════════════════════
//
// THE MECHANISM, WHICH IS NOT WHERE ANYONE WAS LOOKING. `corpusReadError` above withholds the IDENTITY a
// failure is ABOUT, and its Unwrap comment claimed the CAUSE was safe because it is "product-fixed text
// from the driver". It is not — see the rule above. SQLite's declared types are affinities, not
// constraints, so an INTEGER-declared locator column holds whatever ingestion wrote to it. Measured: the
// withheld identity and the disclosed corpus cell arrived in the SAME LOG LINE. The withholding was working
// perfectly. **A PERIMETER DRAWN AROUND A KIND OF VALUE IS BLIND TO THE SAME BYTES IN ANOTHER ROLE** — the
// identity the failure is about, and the cell value that caused it, are the same corpus.
//
// WHY THE FIX REMOVES THE COMPOSITION RATHER THAN SCRUBBING AFTER IT. The leak is closed by moving the
// destination onto the safe side, instead of by a filter over stdlib error text — and a filter would have
// to be right about every future message database/sql learns to print, which is a scanner that misses
// reporting success (`docs/04` #3). The two-composer measurement above is why: a filter written against
// `%q` would not have seen `%v`.
//
// THE SHAPE SURVIVES AND ONLY THE VALUE DOES NOT. database/sql still wraps this error as
// `sql: Scan error on column index N, name "loc_start": …`; the index and the column name come from the
// product's own SELECT and are identical on a blank box. What the operator loses is the byte that came out
// of their documents, which is the only thing they were never supposed to have here.
//
// ACCEPTANCE IS convertAssign's, DELIBERATELY. `*int` takes an int64 directly and otherwise stringifies
// the driver value and runs ParseInt; NULL is an error. Scan below does the same, so the only observable
// difference between the old destination and this one is the error TEXT. A poisoned store still FAILS —
// making the read path quiet would be making the error clean by making the product blind.
type intCell int

func (c *intCell) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		// convertAssign's own answer for the `*int` destination this type replaces — the point is that the
		// ACCEPTANCE is unchanged, not that numeric is the boundary (the class rule is on the type above).
		// It says nothing about any value.
		return fmt.Errorf("converting NULL to int is unsupported")
	case int64:
		*c = intCell(v)
		return nil
	case []byte:
		return c.parse(string(v))
	case string:
		return c.parse(v)
	default:
		return c.parse(fmt.Sprint(src))
	}
}

// parse converts the cell's text and, on failure, reports the SHAPE of what it found and withholds the
// text itself. The count and the keyed handle are `24SPILL-P1` resolution (B)'s "a count and an opaque
// handle" on the diagnostic channel, and the handle is what a developer correlates on.
func (c *intCell) parse(s string) error {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		// "stored cell", not "corpus cell": since CENSUS-TRACKB-SEAL-S1 §5 this type also carries the RECORD
		// read path's time_unix_ns and record_anchor.count, and an operator-facing line that names the wrong
		// table is the small, ordinary way a message stops being true. Nothing in gates/ anchors on this
		// text (checked) — the mutants for this unit are anchored on the destination type, which is the
		// mechanism, not on the prose.
		return fmt.Errorf("this stored cell is not an integer (%v); the cell's contents are mission-derived "+
			"and are NOT written to this channel (24SPILL-P7)", opaque.Wrap(s))
	}
	*c = intCell(n)
	return nil
}

// blobCell is a STORED BLOB cell on its way into a Go []byte, and it exists for the same reason intCell
// does, on the other side of the safe-side line: a bare `[]byte` destination measures clean against this
// driver (G-CELL-b's own matrix), but G-CELL-a's static census only declares a destination safe when it is
// a `string` or an in-package `sql.Scanner` (`24SCAN-P3`) — so `[]byte` alone is on the CLEAN side of the
// behaviour and off the SAFE side of the census. Wrapping it puts it on the declared safe side and under
// G-CELL-c's live drive, the same as intCell's own locator columns.
type blobCell []byte

func (c *blobCell) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*c = nil
		return nil
	case []byte:
		*c = append([]byte(nil), v...)
		return nil
	default:
		// %T is the Go type name only ("string"), never the value — the cell's contents are mission-derived
		// and are NOT written to this channel (24SCAN-P3), same withholding intCell.parse does for its own
		// unparseable case.
		return fmt.Errorf("this stored cell is not a blob (%T); the cell's contents are mission-derived "+
			"and are NOT written to this channel (24SCAN-P3)", v)
	}
}

// chunkSources reads the per-source locators for one chunk, accumulation-ordered (invariant (h); 24L24-F3C).
//
// It composes its own failures, because it is the function that HOLDS the chunk id — see corpusReadError.
// Returning a bare driver error and letting the caller say which chunk it was about is exactly the shape
// 24SPILL-P4 measured, and the caller's version of that line had the id in scope and a `%q` to hand.
func (s *Store) chunkSources(ctx context.Context, chunkID string) ([]SourceRef, error) {
	const op = "loading the per-source locators of a chunk"
	rows, err := s.db.QueryContext(ctx,
		`SELECT doc_id, loc_start, loc_end, loc_page
		   FROM corpus_chunk_source WHERE chunk_id = ? ORDER BY seq`, chunkID)
	if err != nil {
		return nil, corpusReadFailure(op, chunkID, err)
	}
	defer func() { _ = rows.Close() }()

	var out []SourceRef
	for rows.Next() {
		var sr SourceRef
		// Through intCell for 24SPILL-P7's reason (see the type). This is the frame where b51's withheld
		// identity and the driver's disclosed cell landed in the SAME LINE: the withholding was working
		// perfectly and the perimeter was drawn around the wrong thing.
		var start, end, page intCell
		if err := rows.Scan(&sr.DocID, &start, &end, &page); err != nil {
			return nil, corpusReadFailure(op, chunkID, err)
		}
		sr.Locator.Start, sr.Locator.End, sr.Locator.Page = int(start), int(end), int(page)
		out = append(out, sr)
	}
	if err := rows.Err(); err != nil {
		return nil, corpusReadFailure(op, chunkID, err)
	}
	return out, nil
}

// RetrieveQuery is a bounded read of the corpus. TopK is required.
type RetrieveQuery struct {
	Text string
	TopK int // REQUIRED, > 0. Refused if <= 0; capped at MaxLimit.
	// DocIDs, when non-empty, restricts the candidate set to these document ids BEFORE the
	// ORDER BY/LIMIT cut (a SQL WHERE, never a Go-side filter on an already-capped result) — a
	// post-filter starves a genuinely-matching document whose chunk does not survive the unscoped
	// wideK cut (24REPORT-P1, gates/report-scoped-retrieval CONTRACT.md §2). Nil or empty is
	// unscoped: byte-identical to today's behaviour (G-RSR-c). An id matching no chunk returns zero
	// rows, never a fallback to the unscoped result (G-RSR-d).
	DocIDs []string
}

// docIDsInClause builds "AND <col> IN (?, ?, ...)" plus its positional args for a non-empty DocIDs
// scope, or ("", nil) when ids is empty — the unscoped case must add nothing to the query at all, so
// an empty/nil scope is byte-identical to a query with no scoping concept (gates/report-scoped-retrieval
// RSR-3). Shared between the BM25 arm (retrieveCorpus) and the dense arm (RetrieveDenseScoped).
func docIDsInClause(col string, ids []string) (string, []any) {
	if len(ids) == 0 {
		return "", nil
	}
	args := make([]any, len(ids))
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		args[i] = id
		placeholders[i] = "?"
	}
	return fmt.Sprintf(" AND %s IN (%s)", col, strings.Join(placeholders, ",")), args
}

// Chunk is a corpus chunk with its mandatory citation. Provenance is never empty on a Chunk that
// leaves Retrieve; InjectionTag travels from ingestion and is re-checked at retrieval assembly (S.1).
//
// Mandatory provenance is three fields (docs/02 L2.4, amended 2026-07-24): the SOURCE (Provenance),
// the LOCATOR (where in the source this chunk's text lives — enough to cite INSIDE a source, not
// merely name it), and the INGEST IDENTITY (which provisioning run admitted the chunk, and when).
// Ingestion populates them; the values are ingestion's, the shape is frozen here (gates/L2.4 g24g).
type Chunk struct {
	ID    string
	DocID string
	Text  string
	// RetrievalText is "index this, cite that" (24INGEST-P3) made reachable a second time
	// (24GROUND-P33): the heading path and, for a table row, the table's own header — prepended ahead
	// of Text at ingest so a bare fact ("`| Go | **1.26.4** |`") reads with the context that makes it
	// legible as a statement ("`# superConductor — Repository, toolchain, topology\n## 3.
	// Toolchain\n| | |\n| Go | **1.26.4** |`"). It was already written to `corpus_chunk.retrieval_text`
	// and already indexed into `corpus_fts` — this is the first Retrieve caller that reads it back.
	// Empty only for a chunk ingested before 24INGEST-P3 (requireCurrentCorpusSchema already refuses
	// that shape) or a defaulted test fixture; a reader falls back to Text in that case, never to "".
	RetrievalText string
	Provenance    string
	InjectionTag  string
	Locator       Locator // the DocID (first-seen) source's span — one scalar span (docs/02 L2.4 field 2; g24g)
	// ParentText/ParentLocator carry the enclosing SECTION (parent-child chunking arc, Step 2) — a LARGER
	// verbatim span than Text, resolved from corpus_parent via corpus_chunk.parent_id (a LEFT JOIN in both
	// Retrieve queries, not a second per-chunk round trip: many admitted chunks share one parent — every
	// row of one table — so a join costs one extra column, not one extra query per chunk). .Page is
	// unused (always 0): a parent is a text span, never a paginated anchor. ParentText is "" when
	// ParentID is unset or names no row in corpus_parent (should not happen — FKs are not enforced here,
	// but every real ingest writes the parent before the chunk that references it, gates/L2.4) — the
	// grounding path (cmd/scd/attribute.go) falls back to entailing against Text alone in that case,
	// which is exactly the pre-arc behaviour and stays safe: it can only REFUSE a claim the parent might
	// have backed, never admit one the child alone would not have.
	ParentID      string
	ParentText    string
	ParentLocator Locator
	IngestID      string // provisioning-run id that admitted this chunk (field 3)
	IngestTime    string // RFC3339 UTC timestamp of admission              (field 3)
	// Sources is the PER-SOURCE locator (docs/02 L2.4 invariant (h); 24L24-F3C). chunk↔provenance is
	// many-to-many (24L24-F1): a deduped chunk names N sources, and the same content sits at a DIFFERENT
	// offset in each — so each contributing source carries its OWN span. Slicing every named source at its
	// own span recovers this chunk's text; a single shared span mis-cites all but the first source. There
	// is one entry per source named in Provenance (the first-seen source included), accumulation-ordered.
	Sources []SourceRef
	// Store names which corpus this chunk was retrieved from — "mission" or "appliance" (self-knowledge
	// corpus arc, step 3; docs/00 §6). It is NOT a column in corpus_chunk: a store's file IS one corpus
	// or the other by construction, so nothing in SQL needs to say which — this field is populated by
	// the Go RETRIEVAL CALLER (cmd/scd) after Retrieve/Query returns, one store at a time, and is empty
	// ("") for any caller that has not opted in (e.g. a single-store test). Retrieve/Query build a fresh
	// Chunk per row every call (no reuse across rows or calls), so setting this post-hoc is race-free.
	Store string
	// Classification is the Scheme.Resolve-derived mark this chunk's document was ingested with (L2.7,
	// gates/L2.7/CONTRACT.md §2). "" when the opened store's corpus_chunk predates the column
	// (classCol false) — never defaulted to Unmarked, which would be exactly the under-marking bait C2
	// exists to catch, one layer up the read path instead of inside Resolve itself.
	Classification string
}

// SourceRef pairs a contributing source document with the locator of this chunk's text INSIDE that source
// (docs/02 L2.4 invariant (h)). DocID is the same identifier that appears in the chunk's Provenance; Locator
// is a per-source character-offset span (§6a units — rune indices into the decoded source, not bytes).
type SourceRef struct {
	DocID   string
	Locator Locator
}

// Locator points inside a source (docs/02 L2.4). For TEXT it is a character-offset span [Start,End)
// into the document (Start==0 is legal iff the chunk begins the document); for PAGINATED formats Page
// is the 1-based page/page-span anchor (LIVE — OCR/Docling — and 0 for text).
type Locator struct {
	Start, End int
	Page       int
}

// ftsQuery turns free user text into a safe FTS5 MATCH expression: each whitespace-separated term is
// double-quoted (so FTS5 treats it as a literal, not syntax) and OR-joined. Empty terms are dropped.
// ftsStopwords are English function words dropped from a MATCH expression before the OR-join.
//
// WHY, MEASURED (24INGEST-P5, 2026-08-25, against the 361-chunk docs/ corpus). ftsQuery OR-joins every
// whitespace term, so "What is the Go version?" became
//
//	"What" OR "is" OR "the" OR "Go" OR "version?"
//
// and `"the"` alone admitted 345 of 361 chunks — 95% of the corpus entered the candidate set before
// ORDER BY bm25(...) LIMIT. BM25's IDF scores a function word near zero, so those chunks do not win ON
// the stopword; what they do is CROWD, because each also carries some of the content words. The answer
// to that question is the chunk `| Go | **1.26.4** |` and it sat at RANK 7 with FinalMax = 5: present in
// the index, retrieved by nothing, and the appliance answered that the corpus does not state a Go
// version over a corpus that holds it.
//
// Dropping these words moved that chunk to rank 4 (inside the cut) and, unlooked-for, moved "What does
// L5.6 do?" from ranking docs/07's "What this deliberately does NOT specify" section first to ranking
// docs/02's actual L5.6 definition first. "What are the six layers?" and "What is every verb response?"
// kept the same top-ranked document. Candidate sets fell from ~95% of the corpus to 2-20%.
//
// THE LIST IS ENGLISH FUNCTION WORDS ONLY. Nothing domain-specific belongs here: a word that carries
// meaning in a mission corpus must stay queryable, and the cost of a wrong entry is a question that can
// never be asked. Punctuation stripping was measured alongside this and made NO difference — FTS5
// tokenises inside a quoted phrase, so `"version?"` already matches the token `version` — so it is
// deliberately not done.
var ftsStopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "do": true, "does": true, "for": true, "from": true,
	"how": true, "in": true, "is": true, "it": true, "its": true, "of": true,
	"on": true, "or": true, "that": true, "the": true, "this": true, "to": true,
	"was": true, "what": true, "when": true, "where": true, "which": true,
	"who": true, "why": true, "will": true, "with": true,
}

func ftsQuery(text string) string {
	fields := strings.Fields(text)

	// Content words first. A query made ENTIRELY of function words ("what is it") would otherwise
	// produce an empty MATCH and retrieve nothing, turning a poor question into a broken one — so the
	// filter falls back to the unfiltered terms rather than ever emptying the expression.
	kept := make([]string, 0, len(fields))
	for _, f := range fields {
		if !ftsStopwords[strings.ToLower(strings.Trim(f, `.,?!:;()[]"'`))] {
			kept = append(kept, f)
		}
	}
	if len(kept) == 0 {
		kept = fields
	}

	quoted := make([]string, 0, len(kept))
	for _, f := range kept {
		quoted = append(quoted, `"`+strings.ReplaceAll(f, `"`, `""`)+`"`)
	}
	if len(quoted) == 0 {
		return `""`
	}
	return strings.Join(quoted, " OR ")
}
