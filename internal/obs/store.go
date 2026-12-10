package obs

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store is brain's own append-only observation table, sealed at rest under the mission DEK.
//
// Judgement call (recorded in BUILD-REPORT.md): this is a SEPARATE sealed SQLite file from
// services/knowledge's corpus store, not a new table bolted onto it. services/knowledge's sealed
// store (seal_db.go, sealed_open.go) is built around a static corpus with a RAM-scratch
// decrypt/reopen/checkpoint cycle sized for documents, not a continuously-appended high-rate event
// log; wiring a new table into that machinery blind (its working-set accounting, checkpoint
// attestation and record-chain custody are tightly coupled to the corpus shape) risked a subtle
// custody bug that a phase-2 timebox cannot responsibly verify. Both stores use the SAME DEK
// (internal/sealkey, brain's own tag+access group) and the SAME property — ciphertext at rest,
// plaintext only in a private working copy while open, crypto-shred on Zeroize — so the invariant
// services/seal/sealedstore.go models is honoured; they just do not share one file. §2-§4 of the
// design doc constrain the RECORD shape and evidence IDs, not the file layout.
type Store struct {
	mu         sync.Mutex
	db         *sql.DB
	dek        []byte
	workPath   string
	sealedPath string

	rejected map[Lane]int
	lastRej  map[Lane]string

	// blobConflicts counts PutBlob calls that found an existing blob under the same evidence ID
	// with DIFFERENT content — round-2 fix (REVIEW.md finding 1): a keyframe collision used to be
	// a silent `ON CONFLICT ... DO UPDATE`, so a second track sharing a (broken) key clobbered the
	// first track's photo with no trace. PutBlob now refuses that write and counts it instead.
	blobConflicts int
}

// Open decrypts sealedPath (if it exists) into a private 0700 working directory and opens it as
// SQLite. dek is the 32-byte key from internal/sealkey; the caller owns its lifetime.
func Open(sealedPath string, dek []byte) (*Store, error) {
	if len(dek) != 32 {
		return nil, errors.New("obs: DEK must be 32 bytes")
	}
	dir := filepath.Dir(sealedPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	workPath := sealedPath + ".work"

	if ct, err := os.ReadFile(sealedPath); err == nil {
		pt, derr := open_decrypt(dek, ct)
		if derr != nil {
			return nil, fmt.Errorf("obs: sealed store does not unseal under this DEK: %w", derr)
		}
		if err := os.WriteFile(workPath, pt, 0o600); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	db, err := sql.Open("sqlite", "file:"+workPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	s := &Store{
		db:         db,
		dek:        append([]byte(nil), dek...),
		workPath:   workPath,
		sealedPath: sealedPath,
		rejected:   map[Lane]int{},
		lastRej:    map[Lane]string{},
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS observations (
	rowid       INTEGER PRIMARY KEY AUTOINCREMENT,
	obs_id      TEXT NOT NULL UNIQUE,
	lane        TEXT NOT NULL,
	door        TEXT NOT NULL,
	source_json TEXT NOT NULL,
	t_source    TEXT,
	t_receipt   TEXT NOT NULL,
	position_json TEXT,
	producer_json TEXT NOT NULL,
	evidence_id TEXT NOT NULL,
	payload_json TEXT NOT NULL,
	supersedes  TEXT
);
CREATE INDEX IF NOT EXISTS idx_obs_evidence ON observations(evidence_id);
CREATE INDEX IF NOT EXISTS idx_obs_lane ON observations(lane);
CREATE TABLE IF NOT EXISTS blobs (
	evidence_id TEXT PRIMARY KEY,
	content_type TEXT NOT NULL,
	data        BLOB NOT NULL
);
`)
	return err
}

// PutBlob stores one binary artefact (phase-4 brief item 7: "one JPEG keyframe per track
// segment") keyed by the evidence ID it is resolved from — the SAME sealed store and DEK as every
// observation (no second store, no second custody story).
//
// Round-2 fix (REVIEW.md finding 1): this used to be an unconditional `ON CONFLICT ... DO
// UPDATE`, so two distinct tracks that collided on one evidence ID (a bug now closed at the
// caller — see obs.EvidenceIDForTrack's doc comment) silently clobbered each other's keyframe,
// with no trace of the collision ever having happened. A second write under an existing ID is now
// only ever allowed when it is byte-for-byte the SAME content (an idempotent re-send, e.g. a
// caller retrying after a transient error) — ANY difference in bytes or content type is refused
// as ErrBlobConflict and counted (BlobConflicts), never overwritten.
func (s *Store) PutBlob(ctx context.Context, evidenceID, contentType string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var existingType string
	var existingData []byte
	row := s.db.QueryRowContext(ctx, `SELECT content_type, data FROM blobs WHERE evidence_id = ?`, evidenceID)
	switch err := row.Scan(&existingType, &existingData); {
	case err == nil:
		if existingType == contentType && bytes.Equal(existingData, data) {
			return nil // idempotent re-write of the same bytes under the same ID: not a conflict
		}
		s.blobConflicts++
		return fmt.Errorf("%w: evidence ID %q already has a stored blob with different content", ErrBlobConflict, evidenceID)
	case errors.Is(err, sql.ErrNoRows):
		// no existing blob — fall through to insert
	default:
		return err
	}

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO blobs (evidence_id, content_type, data) VALUES (?, ?, ?)`,
		evidenceID, contentType, data)
	return err
}

// ErrBlobConflict is PutBlob's error when an evidence ID already has a blob stored under it with
// different content — the store is unchanged when this is returned, same guarantee ErrRejected
// gives for a schema-failed observation.
var ErrBlobConflict = errors.New("obs: blob conflict")

// BlobConflicts returns how many PutBlob calls hit ErrBlobConflict since Open (a snapshot for
// /v1/status and tests — mirrors Rejected()).
func (s *Store) BlobConflicts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.blobConflicts
}

// GetBlob resolves a blob by the evidence ID it was stored under. ok is false, err is nil, when
// no blob exists for that ID (an honest miss, not an error — a detection's cited track evidence
// ID may have no keyframe if it was never the first detection of a track segment).
func (s *Store) GetBlob(ctx context.Context, evidenceID string) (data []byte, contentType string, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRowContext(ctx, `SELECT content_type, data FROM blobs WHERE evidence_id = ?`, evidenceID)
	if err := row.Scan(&contentType, &data); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", false, nil
		}
		return nil, "", false, err
	}
	return data, contentType, true, nil
}

// Input is what a door hands the store before an obs_id/evidence_id exist.
type Input struct {
	Lane       Lane
	Door       Door
	Source     Source
	TSource    *time.Time
	Position   *Position
	Producer   Producer
	EvidenceID string
	Payload    json.RawMessage
	Supersedes string
}

// ErrRejected wraps ValidatePayload's error; the store is guaranteed unchanged when Append
// returns it (G-OBS-1).
func (s *Store) Append(ctx context.Context, in Input) (Observation, error) {
	if err := ValidatePayload(in.Lane, in.Payload); err != nil {
		s.mu.Lock()
		s.rejected[in.Lane]++
		s.lastRej[in.Lane] = err.Error()
		s.mu.Unlock()
		return Observation{}, err
	}

	o := Observation{
		ObsID:      NewULID(time.Now()),
		Lane:       in.Lane,
		Door:       in.Door,
		Source:     in.Source,
		TSource:    in.TSource,
		TReceipt:   time.Now().UTC(),
		Position:   in.Position,
		Producer:   in.Producer,
		EvidenceID: in.EvidenceID,
		Payload:    in.Payload,
		Supersedes: in.Supersedes,
	}

	sourceJSON, _ := json.Marshal(o.Source)
	producerJSON, _ := json.Marshal(o.Producer)
	var posJSON []byte
	if o.Position != nil {
		posJSON, _ = json.Marshal(o.Position)
	}
	var tSource any
	if o.TSource != nil {
		tSource = o.TSource.UTC().Format(time.RFC3339Nano)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
INSERT INTO observations (obs_id, lane, door, source_json, t_source, t_receipt, position_json, producer_json, evidence_id, payload_json, supersedes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		o.ObsID, string(o.Lane), string(o.Door), string(sourceJSON), tSource, o.TReceipt.Format(time.RFC3339Nano),
		nullStr(posJSON), string(producerJSON), o.EvidenceID, string(o.Payload), nullEmpty(o.Supersedes),
	)
	if err != nil {
		return Observation{}, fmt.Errorf("obs: insert: %w", err)
	}
	return o, nil
}

func nullStr(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}
func nullEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// RejectedStats is a snapshot for /v1/status.
type RejectedStats struct {
	Count      int
	LastReason string
}

func (s *Store) Rejected() map[Lane]RejectedStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[Lane]RejectedStats, len(s.rejected))
	for lane, n := range s.rejected {
		out[lane] = RejectedStats{Count: n, LastReason: s.lastRej[lane]}
	}
	return out
}

// ByEvidenceID returns every observation behind one evidence ID (§4.2: one evidence ID, many
// observations when more than one door delivered the same fact).
func (s *Store) ByEvidenceID(ctx context.Context, evidenceID string) ([]Observation, error) {
	return s.query(ctx, `SELECT obs_id, lane, door, source_json, t_source, t_receipt, position_json, producer_json, evidence_id, payload_json, supersedes FROM observations WHERE evidence_id = ? ORDER BY rowid`, evidenceID)
}

// EvidenceIDs returns the distinct evidence IDs currently in the store (G-OBS-2 comparison).
func (s *Store) EvidenceIDs(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT evidence_id FROM observations ORDER BY evidence_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// All returns every observation, oldest first (map + status use).
func (s *Store) All(ctx context.Context) ([]Observation, error) {
	return s.query(ctx, `SELECT obs_id, lane, door, source_json, t_source, t_receipt, position_json, producer_json, evidence_id, payload_json, supersedes FROM observations ORDER BY rowid`)
}

func (s *Store) query(ctx context.Context, q string, args ...any) ([]Observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Observation
	for rows.Next() {
		var o Observation
		var lane, door, sourceJSON, producerJSON, payloadJSON, tReceipt string
		var tSource, posJSON, supersedes sql.NullString
		if err := rows.Scan(&o.ObsID, &lane, &door, &sourceJSON, &tSource, &tReceipt, &posJSON, &producerJSON, &o.EvidenceID, &payloadJSON, &supersedes); err != nil {
			return nil, err
		}
		o.Lane = Lane(lane)
		o.Door = Door(door)
		json.Unmarshal([]byte(sourceJSON), &o.Source)
		json.Unmarshal([]byte(producerJSON), &o.Producer)
		o.Payload = json.RawMessage(payloadJSON)
		if tSource.Valid {
			t, _ := time.Parse(time.RFC3339Nano, tSource.String)
			o.TSource = &t
		}
		if t, err := time.Parse(time.RFC3339Nano, tReceipt); err == nil {
			o.TReceipt = t
		}
		if posJSON.Valid {
			var p Position
			json.Unmarshal([]byte(posJSON.String), &p)
			o.Position = &p
		}
		if supersedes.Valid {
			o.Supersedes = supersedes.String
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Checkpoint seals the current working plaintext DB back to sealedPath. Safe to call while the
// DB is open (WAL checkpoint first) and periodically, not only at Close.
func (s *Store) Checkpoint() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return err
	}
	pt, err := os.ReadFile(s.workPath)
	if err != nil {
		return err
	}
	ct, err := open_encrypt(s.dek, pt)
	if err != nil {
		return err
	}
	tmp := s.sealedPath + ".tmp"
	if err := os.WriteFile(tmp, ct, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.sealedPath)
}

// Close checkpoints, closes the handle, and best-effort shreds the plaintext working copy.
func (s *Store) Close() error {
	if err := s.Checkpoint(); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.db.Close()
	s.mu.Unlock()
	shred(s.workPath)
	shred(s.workPath + "-wal")
	shred(s.workPath + "-shm")
	for i := range s.dek {
		s.dek[i] = 0
	}
	return err
}

func shred(path string) {
	if fi, err := os.Stat(path); err == nil {
		if f, err := os.OpenFile(path, os.O_WRONLY, 0o600); err == nil {
			zeros := make([]byte, fi.Size())
			f.WriteAt(zeros, 0)
			f.Close()
		}
	}
	os.Remove(path)
}

// --- whole-file seal, AES-256-GCM. Mirrors services/seal/sealedstore.go's canary model: nothing
// but ciphertext reaches sealedPath. ---

func open_encrypt(dek, plain []byte) ([]byte, error) {
	blk, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func open_decrypt(dek, ct []byte) ([]byte, error) {
	blk, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	if len(ct) < gcm.NonceSize() {
		return nil, errors.New("obs: sealed file too short")
	}
	nonce, body := ct[:gcm.NonceSize()], ct[gcm.NonceSize():]
	return gcm.Open(nil, nonce, body, nil)
}
