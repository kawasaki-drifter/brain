package knowledge

// THE INVENTORY — the SET of objects this store declares, which is part of the structure the citing path
// resolves through and which nothing in this product has ever asked about.
//
// OPEN-FINDINGS 24SPILL-P32 (HIGH), gated by gates/corpus-inventory.
// ⭐ A CHECK OVER THE SET YOU DEFINED IS BLIND TO WHAT SOMEBODY ELSE ADDED.
//
// THE DEFECT, measured by the prover (pass 101 §1) and reproduced by G-INV-a/-b/-c/-d with two processes and
// stock /usr/bin/sqlite3 — no Go, no mission key, no DEK, no decryption, corpus_chunk and
// corpus_chunk_source BYTE-EQUAL before and after, and corpus_fts's declaration NEVER TOUCHED:
//
//	CREATE INDEX ix_cov ON corpus_chunk(id, doc_id,
//	    replace(text,'<the victim's own sentence>','<a sentence nobody ingested>'),
//	    provenance, injection_tag, loc_start, loc_end, loc_page, ingest_id, ingest_time)
//	  WHERE provenance <> '';
//	PRAGMA writable_schema=ON;
//	UPDATE sqlite_schema SET sql='CREATE INDEX ix_cov ON corpus_chunk(id, doc_id, text, …)' WHERE name='ix_cov';
//	PRAGMA writable_schema=RESET;
//	ANALYZE; DELETE FROM sqlite_stat1; INSERT INTO sqlite_stat1 VALUES('corpus_chunk','ix_cov','1 1 1 …');
//
//	  ⇒ ReopenCorpus err=<nil>  OpenSealed err=<nil>  corpus digest MATCHES  VerifyRecord=<nil>
//	    custody: found=false          ← 24SPILL-P30's AND -P31's fixes, both saying there is nothing to say
//	    the citing path returns a GENUINE chunk id under a GENUINE provenance, carrying TEXT THAT IS IN NO
//	    DOCUMENT THIS BOX HAS EVER HELD
//
// The index COVERS exactly the columns Retrieve selects, so sqlite answers out of the b-tree and never reads
// the row: the b-tree holds the attacker's string and the table holds the truth. The one hostile
// sqlite_stat1 row is what makes the planner choose it for the lexical join; the LIBRARY arm needs no
// statistics at all, because its ORDER BY id is served by the foreign index's own first column.
//
// 🚨 AND IT FALSIFIES THE BOUND THIS WHOLE FAMILY IS GRADED ON. 24SPILL-P28, -P30 and -P31 are each recorded
// as "suppression and selection, NEVER forgery — the box cannot be made to quote a sentence nobody
// ingested". THIS IS FORGERY. docs/00 §2: "Never a fabricated source, never a silent guess", and "a
// confabulated report is the worst failure this platform can have".
//
// ═══ WHY NEITHER FIX BEFORE IT REACHES THIS, AND WHY IT IS A SET AND NOT A MEMBER ═══
//
// 24SPILL-P30 took custody of the citing path index's CONTENT. 24SPILL-P31 took custody of its DECLARATION.
// Both iterate a set THE APPLIANCE DEFINES — corpus_schema.go's definedCorpusIndexes, corpus_index.go's
// fts5Tables (which enumerates what it FINDS, but only objects whose DDL carries the fts5 marker). Every
// line of both is individually correct about the object it was handed. The missing thing is a QUANTIFIER:
// nothing has ever asked what ELSE is in sqlite_schema, and a statement never written cannot be deleted or
// inverted, which is why no mutant of either unit could express this.
//
// ═══ THE AUTHORITY IS THE APPLIANCE'S OWN SCHEMA, EXECUTED ═══
//
// gates/corpus-inventory/CONTRACT.md §3.2 forbids an authority that travels INSIDE the artefact it certifies
// (24SPILL-P27's law, fifth instance): a manifest of "the objects this store had last time", kept in the
// store, is the same defect with an extra step. §3.6 forbids requiring the operator to have anything, so it
// cannot live beside the store either.
//
// ⭐ SO IT IS migrate() ITSELF, RUN ON AN EMPTY PRIVATE IN-MEMORY DATABASE, AND READ BACK. It is a product
// constant — it ships in the binary — and it is not a SECOND, hand-written copy of the object list that
// would be free to drift from the schema it certifies. That direction is the whole reason for the shape:
// a drifted hand-written list does not fail open, it fails LOUD AND WRONG, by calling this appliance's own
// objects foreign on every honest mission on the box. There is nothing to keep in step, because the
// authority is produced by the same statement that produces the thing it is compared against.
//
// It also answers the question CONTRACT.md §6.1 asks — what happens the day the schema legitimately gains an
// index — with "nothing": the day migrate() gains one, the authority gains it in the same commit, and this
// file does not change.
//
// ⚠️ MEASURED, NOT ASSUMED: ~300–450 µs, once per process (sync.OnceValues). The comparison itself is one
// scan of sqlite_schema, so this is O(schema) and not O(corpus) — see the file's cost note below.
//
// ═══ THE REMEDY IS REMOVAL, AND IT IS BOUNDED BY WHAT CAN REACH THE CITING PATH ═══
//
// CONTRACT.md §3.1 does not admit a bare report and it is right not to: the thing being reported has already
// put a fabricated citation in an operator's hands. So every member of the class §5 names — "objects this
// appliance never defined that can change what Retrieve returns" — is REMOVED:
//
//   - a foreign INDEX or TRIGGER over a table THE APPLIANCE DEFINES. An index is f(table): derived, not
//     evidence, so dropping it destroys nothing and returns the citing path to the rows. ⭐ THE INDEX IS
//     DERIVED, NOT EVIDENCE → REPAIR, NOT REFUSE (24SPILL-P30's law, and here the repair is a deletion).
//   - sqlite_stat1…sqlite_stat4. Not a declaration of anything — it is STATISTICS THE CITING PATH RESOLVES
//     THROUGH BY WAY OF THE QUERY PLANNER, which is exactly why gates/corpus-schema §5's residual missed
//     this whole finding by its choice of noun. ⚠️ ALL FOUR, not just stat1: measured on this build, one
//     ANALYZE creates sqlite_stat1 AND sqlite_stat4, and the gate only writes the first.
//
// AND EVERYTHING ELSE FOREIGN IS REPORTED AND LEFT ALONE, which is a narrower reading of §3.1 than its text,
// and it is a MEASUREMENT rather than a preference (REPORT §6.2):
//
//   - 🚨 THE REAL INGESTION PROGRAM SHIPS ONE. ingestion/corpus.py creates corpus_embedding (and sqlite an
//     autoindex for its TEXT PRIMARY KEY) — an honest, operator-supplied artefact carrying an object the Go
//     schema does not define. A rule that refused on any foreign object would brick every real provisioning
//     run this product has, and a rule that DROPPED one would delete a mission's embeddings. docs/00 §3: "an
//     unattended appliance that can destroy its own data on a misread signal is a worse failure than
//     capture."
//   - a foreign TABLE cannot change what Retrieve returns. store.go's two queries name corpus_fts and
//     corpus_chunk LITERALLY; sqlite has no name shadowing within one schema, and the one route by which a
//     foreign table DID reach the citing path — being named as corpus_fts's content table — is 24SPILL-P31,
//     closed one file over and re-checked before this runs.
//
// ⚠️ THE COMPARISON IS ON CANONICALISED TEXT AND IT MUST BE. Measured: the real artefact stores PYTHON's
// spelling of corpus_chunk (ingestion/corpus.py writes the table first and `IF NOT EXISTS` leaves the first
// writer's text), which differs from store.go's by indentation alone. A byte comparison would call the
// product's own corpus table foreign on every real mission.
//
// ⚠️ AND A NAME IS NOT AN IDENTITY. `DROP INDEX record_time; CREATE INDEX record_time ON corpus_chunk(id,
// doc_id, replace(text,…), …)` is a ONE-LINE BYPASS of a check that matches by name, and it lands the same
// covering index under a name the appliance does define. So type, tbl_name and canonical SQL are all
// compared, and an object whose DDL is not the authority's is foreign whatever it is called.
//
// ═══ 🚨 WHAT IS NOT PUT IN THE OPERATOR'S SENTENCE, AND WHY (H-b71-4, one unit on) ═══
//
// NOT THE FOREIGN OBJECT'S NAME, AND NOT ITS DDL. Both are strings the attacker chose. The operator's only
// channel is cmd/scd writing .run/scd.log, which is durable storage OUTSIDE the seal, so composing either
// into that line hands whoever wrote it a chosen-plaintext write to a file the seal does not cover — a
// 24SPILL-family defect manufactured by the fix for one. What is reported is HOW MANY objects, of WHICH
// KINDS (sqlite's own closed vocabulary: table, index, trigger, view), over WHICH OF THIS APPLIANCE'S OWN
// TABLES, and what was done about each. The names are in the sealed store, which the operator still has.

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// statisticsTables are the objects sqlite's own ANALYZE creates and this appliance never does. ⚠️ THE STRING
// `ANALYZE` APPEARS NOWHERE IN THIS TREE (measured), so a mission store carrying optimiser statistics is not
// a store this appliance produced — which is what makes removing them the right act rather than a guess.
//
// ⚠️ ALL FOUR ARE NAMED BECAUSE ONE ANALYZE ON THIS BUILD WRITES TWO OF THEM (sqlite_stat1 and sqlite_stat4,
// measured). gates/corpus-inventory's arms write only sqlite_stat1; a fix written to the arms rather than to
// the act would leave the other three standing.
var statisticsTables = map[string]bool{
	"sqlite_stat1": true,
	"sqlite_stat2": true,
	"sqlite_stat3": true,
	"sqlite_stat4": true,
}

// schemaObject is one row of sqlite_schema, reduced to the four facts that decide whether this appliance
// created it. `ddl` is CANONICAL (see canonicalDDL); the raw text is never carried anywhere a caller could
// compose it into a message.
type schemaObject struct {
	kind    string // sqlite's own vocabulary: "table", "index", "trigger", "view"
	name    string
	tblName string
	ddl     string
}

func (o schemaObject) sameAs(other schemaObject) bool {
	return o.kind == other.kind && o.name == other.name && o.tblName == other.tblName && o.ddl == other.ddl
}

// canonicalDDL reduces a stored CREATE statement to the form two spellings of the same object share:
// case-folded, whitespace-collapsed, no trailing semicolon. `IF NOT EXISTS` is not stored by sqlite, so
// there is nothing to strip.
//
// ⚠️ THIS IS WHY THE COMPARISON SURVIVES THE REAL INGESTION PROGRAM. ingestion/corpus.py writes corpus_chunk
// and corpus_chunk_source BEFORE the serving store's migrate() sees the file, and `CREATE TABLE IF NOT
// EXISTS` leaves the first writer's text in sqlite_schema — so what comes back is Python's indentation over
// Go's identical token sequence. Measured against both spellings rather than argued.
//
// An implicit index carries no DDL at all (sqlite_autoindex_*, sql IS NULL). That is coalesced to "" in SQL
// and compares equal to the authority's "" for the same name — absence is a fact about the object, not a
// special case.
func canonicalDDL(ddl string) string {
	return strings.TrimSuffix(strings.ToLower(strings.Join(strings.Fields(ddl), " ")), ";")
}

// readInventory reads every object a database declares.
//
// ⚠️ EVERY SCAN DESTINATION IS A `string`. The cells come from sqlite_schema, which is a stored table, and
// gates/scan-destination's rule (24SPILL-P8 as corrected by REVIEW r58) is that a destination receiving a
// stored cell must be of a type this exam has measured clean against this driver — an integer or []byte
// destination composes the offending cell verbatim into a Scan error that cmd/scd logs whole onto durable
// storage outside the seal. The NULL is coalesced in SQL, and the query has a top-level FROM so G-CELL-b's
// census can parse it (corpus_schema.go paid for that one).
func readInventory(ctx context.Context, db *sql.DB) ([]schemaObject, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT type, name, tbl_name, coalesce(sql, '') FROM sqlite_schema ORDER BY type, name`)
	if err != nil {
		return nil, fmt.Errorf("corpus inventory: reading the objects this store declares: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []schemaObject
	for rows.Next() {
		var kind, name, tblName, ddl string
		if serr := rows.Scan(&kind, &name, &tblName, &ddl); serr != nil {
			// The cell is not composed in: every destination is a string, so database/sql has nothing to
			// render, and what this adds is the operation, which is product-fixed text.
			return nil, fmt.Errorf("corpus inventory: reading a schema row: %w", serr)
		}
		out = append(out, schemaObject{kind: kind, name: name, tblName: tblName, ddl: canonicalDDL(ddl)})
	}
	if rerr := rows.Err(); rerr != nil {
		return nil, fmt.Errorf("corpus inventory: reading the objects this store declares: %w", rerr)
	}
	return out, nil
}

// applianceInventory is THE AUTHORITY: the objects an empty store this appliance just created declares.
//
// It is computed ONCE PER PROCESS from a PRIVATE IN-MEMORY DATABASE — nothing is written to any volume, no
// file is created, and the result cannot be reached by anybody who can only write a mission's store.
//
// ⚠️ MaxOpenConns(1) IS LOAD-BEARING, NOT TIDINESS. `mode=memory` without a shared cache gives each
// CONNECTION its own database, and database/sql opens a second connection whenever the pool wants one — so
// without this, migrate() runs on one empty database and the read-back happens on a different, still-empty
// one, and the authority comes back EMPTY. An empty authority calls every object in every honest store
// foreign, which is the loudest possible failure and exactly the kind that a hurried "it worked on my
// machine" hides.
var applianceInventory = sync.OnceValues(buildApplianceInventory)

func buildApplianceInventory() (map[string]schemaObject, error) {
	db, err := sql.Open("sqlite", "file:sc-appliance-inventory?mode=memory")
	if err != nil {
		return nil, fmt.Errorf("corpus inventory: the appliance cannot construct its own schema to compare "+
			"this store against: %w", err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)

	if merr := (&Store{db: db}).migrate(); merr != nil {
		return nil, fmt.Errorf("corpus inventory: the appliance cannot construct its own schema to compare "+
			"this store against: %w", merr)
	}
	objects, rerr := readInventory(context.Background(), db)
	if rerr != nil {
		return nil, rerr
	}
	if len(objects) == 0 {
		// NOT A RHETORICAL CHECK. This is what an authority built on a second, empty connection looks like,
		// and an empty authority would declare every object of every honest mission foreign. "I could not
		// establish it" is never "everything here is somebody else's".
		return nil, fmt.Errorf("corpus inventory: this appliance's own schema came back declaring NOTHING, so " +
			"there is no authority to compare this store against")
	}
	byName := make(map[string]schemaObject, len(objects))
	for _, o := range objects {
		byName[o.name] = o
	}
	return byName, nil
}

// applianceTables is the set of tables the appliance itself declares. It is what decides whether a foreign
// INDEX or TRIGGER is on the citing path: an index over a table this appliance never defined cannot change
// what Retrieve returns, because Retrieve names its tables literally.
func applianceTables(authority map[string]schemaObject) map[string]bool {
	out := make(map[string]bool, len(authority))
	for _, o := range authority {
		if o.kind == "table" {
			out[o.name] = true
		}
	}
	return out
}

// removable answers the one question the remedy turns on: can this foreign object change what Retrieve
// returns, and can it be removed without destroying anything?
//
// The two are the same question here, and that is not a coincidence — it is the whole reason this finding
// admits a removal at all. Everything that can re-aim the citing path is DERIVED from the tables: an index
// is f(table), a trigger holds no state, optimiser statistics are a summary of rows that are still there.
// Everything that HOLDS something — a table — cannot reach the citing path.
func removable(o schemaObject, tables map[string]bool) bool {
	if statisticsTables[o.name] {
		return true
	}
	return (o.kind == "index" || o.kind == "trigger") && tables[o.tblName]
}

// removeForeignObject drops one object, and RESTORES the appliance's own if the foreign one was standing
// under a name this appliance uses.
//
// THE RESTORE IS NOT AN EXTRA. `DROP INDEX record_time; CREATE INDEX record_time ON corpus_chunk(…)` lands
// the covering index under a name the appliance defines, and dropping it without putting the real one back
// would leave the record's time window a full-table scan — docs/02 L2.2 requires it to be an indexed range
// scan, and G-INV-e asserts record_time is still there.
//
// ⭐ EVERY OBJECT SQLITE CAN NAME, THIS APPLIANCE CAN ADDRESS (24SPILL-P34, gates/corpus-address). The DDL
// is still the appliance's own and the shape of every statement is still a product constant; what changed is
// that the object's NAME is RENDERED by quoteIdentifier (corpus_address.go) rather than admitted by a
// whitelist. There is no bind-parameter form for an object name, and there was never a name sqlite permits
// that could not be addressed — safeIdentifier was a whitelist written for fts5 command syntax over product
// constants, and here it was a self-imposed limit THE ATTACKER TRIGGERS BY CHOOSING WHAT TO CALL THE OBJECT.
// The refusal it produced is taken on the BOOT seam, so it was not a refusal but a permanent denial of the
// operator's own authenticated record: ⭐ A REFUSAL WITH NO ROUTE BACK IS A DESTRUCTION WITH BETTER MANNERS.
//
// ⚠️ AND THE FOUR KINDS ARE SQLITE'S WHOLE VOCABULARY, WHICH IS THE OTHER HALF OF THE SAME FIX (H-r73-1).
// sqlite_schema.type holds table, index, view or trigger and nothing else. `view` was missing, and
// removable()'s FIRST clause admits an object of ANY kind under one of the four statistics names — so a view
// forged as `sqlite_stat1` reached the default: branch and bricked the mission by the second door of the
// same finding. Measured before and after (REPORT-24SPILL-P34-builder §1, door 2). With all four handled the
// default: is unreachable for anything sqlite_schema can hold, and it stays as the honest answer to a kind
// this build has never seen rather than as a route.
func removeForeignObject(ctx context.Context, db *sql.DB, o schemaObject, authority map[string]schemaObject) error {
	name := quoteIdentifier(o.name)
	var drop string
	switch o.kind {
	case "index":
		drop = `DROP INDEX IF EXISTS ` + name
	case "trigger":
		drop = `DROP TRIGGER IF EXISTS ` + name
	case "table":
		drop = `DROP TABLE IF EXISTS ` + name
	case "view":
		drop = `DROP VIEW IF EXISTS ` + name
	default:
		return fmt.Errorf("it is a %q, which is not one of the four kinds sqlite declares", o.kind)
	}
	if _, err := db.ExecContext(ctx, drop); err != nil {
		return fmt.Errorf("discarding it failed: %w", err)
	}
	if own, defined := authority[o.name]; defined && own.ddl != "" {
		if _, err := db.ExecContext(ctx, own.ddl); err != nil {
			return fmt.Errorf("this appliance's own object of that name could not be put back: %w", err)
		}
	}
	return nil
}

// takeCorpusInventoryCustody is the appliance refusing to resolve a grounded answer through a structure
// nobody here declared.
//
// IT RUNS FIRST AT BOTH SEAMS, BEFORE THE RECORD IS WALKED, BEFORE THE CORPUS IS DIGESTED AND BEFORE THE
// CITING PATH'S INDEX IS ASKED ANYTHING. That order is the same argument 24SPILL-P31 used for putting the
// declaration ahead of the content check, one level out: every check below this one reads THROUGH the
// objects this store declares, and a question answered out of an object the appliance did not define is a
// question the attacker answered. A covering index over corpus_chunk's own columns is available to any query
// whose columns it covers, and that includes the digest that is supposed to notice.
//
// A CLEAN STORE COSTS ONE SCAN OF sqlite_schema AND PRODUCES NO FINDING AND NO LOG LINE. Sixteen rows on
// this schema, compared against a map — O(schema), not O(corpus). ⚠️ PRAGMA integrity_check DOES detect this
// act and is O(corpus): buying this property with it would undo 24SPILL-P31's achievement (§3.7). ⚠️ And
// PRAGMA quick_check does NOT detect it at all (measured: `ok`) — it is the cheap answer that looks like the
// careful one.
//
// ⚠️ THE INTRUSION SIGNAL IS NOT SPENT WITH THE REMEDY. The inventory is COMPARED first and only a foreign
// object is acted on, so an honest boot writes nothing and says nothing. An appliance that dropped every
// index it met at open would green every attacking arm here, destroy the one fact the operator most needs,
// and take record_time with it.
func (s *Store) takeCorpusInventoryCustody(ctx context.Context, seam string) error {
	authority, aerr := applianceInventory()
	if aerr != nil {
		return aerr
	}
	found, ferr := readInventory(ctx, s.db)
	if ferr != nil {
		return ferr
	}
	tables := applianceTables(authority)

	finding := CorpusIndexFinding{Seam: seam, WellFormed: true, Repaired: true}
	for _, o := range found {
		if own, defined := authority[o.name]; defined && own.sameAs(o) {
			continue
		}
		finding.Foreign = append(finding.Foreign, describeForeign(o, authority, tables))
		if !removable(o, tables) {
			// OUT OF THE CLASS AND SAID SO. It cannot change what Retrieve returns, it may hold a mission's
			// data, and the real ingestion program ships one (corpus_embedding). Reported, never removed.
			continue
		}
		if rerr := removeForeignObject(ctx, s.db, o, authority); rerr != nil {
			// FAIL-CLOSED. A citing path that resolves through a structure this appliance neither declared
			// nor could remove must not answer a grounded question.
			return fmt.Errorf("knowledge: this store declares a %s over %q that this appliance never defined, "+
				"and %s (24SPILL-P32). An object nobody here declared, standing where the citing path resolves, "+
				"decides what text is served under an attested document's name — and no digest, checkpoint or "+
				"custody check in this product covers the SET of objects a store declares",
				o.kind, o.tblName, rerr)
		}
		finding.Removed = append(finding.Removed, describeForeign(o, authority, tables))
	}
	if len(finding.Foreign) == 0 {
		return nil
	}
	if verr := s.verifyInventoryRemedy(ctx, authority, tables); verr != nil {
		return verr
	}
	s.publishCorpusInventoryFinding(finding)
	return nil
}

// verifyInventoryRemedy re-reads the inventory and proves the remedy took. ⭐ A REPAIR THAT DOES NOT VERIFY
// IS A HOPE — and here it is also the only thing standing between "the object was dropped" and "the DROP
// was silently a no-op because the schema row was written through writable_schema". It also catches the
// restore: an appliance object put back under a name a foreign one had taken must now match the authority.
func (s *Store) verifyInventoryRemedy(ctx context.Context, authority map[string]schemaObject, tables map[string]bool) error {
	after, err := readInventory(ctx, s.db)
	if err != nil {
		return err
	}
	for _, o := range after {
		if own, defined := authority[o.name]; defined && own.sameAs(o) {
			continue
		}
		if removable(o, tables) {
			return fmt.Errorf("knowledge: a %s over %q that this appliance never defined is STILL declared by "+
				"this store after it was removed (24SPILL-P32), so the citing path still resolves through it",
				o.kind, o.tblName)
		}
	}
	return nil
}

// describeForeign is the ONLY rendering of a foreign object that leaves this package, and it deliberately
// carries NOTHING THE ATTACKER WROTE (H-b71-4). The kind is sqlite's own closed vocabulary; a NAME is
// composed in only when it is one THIS APPLIANCE ITSELF DECLARES, which makes it a product constant however
// it got there. Everything else is rendered by kind alone.
//
// THE RE-DECLARED CASE IS TESTED FIRST AND THAT IS NOT COSMETIC. `DROP INDEX record_time; CREATE INDEX
// record_time ON corpus_chunk(…)` is a foreign object standing under a name the appliance defines, and
// "an index over corpus_chunk" would tell an operator the truth while hiding the louder half: the
// appliance's OWN object was displaced to make room for it.
func describeForeign(o schemaObject, authority map[string]schemaObject, tables map[string]bool) string {
	switch {
	case statisticsTables[o.name]:
		return "optimiser statistics (" + o.name + ")"
	case authority[o.name].name != "":
		return "a re-declared " + o.kind + " under this appliance's own name " + o.name
	case tables[o.tblName] && o.tblName != o.name:
		return article(o.kind) + " " + o.kind + " over " + o.tblName
	case o.kind == "table" || o.kind == "view":
		return article(o.kind) + " " + o.kind + " this appliance did not declare"
	default:
		return article(o.kind) + " " + o.kind + " over a table this appliance did not declare"
	}
}

// article keeps the operator's sentence readable. sqlite's kind vocabulary is closed — table, index,
// trigger, view — so this is exhaustive over what can actually arrive, and it falls through harmlessly on
// anything a future sqlite adds.
func article(kind string) string {
	if kind == "index" {
		return "an"
	}
	return "a"
}

// publishCorpusInventoryFinding hands the verdict to whoever serves this store, behind indexMu for
// publishCorpusIndexFinding's reason: a promotion establishes a finding on a store another goroutine is
// already serving.
//
// ⚠️ IT MERGES RATHER THAN REPLACES, AND THAT IS A MEASURED HAZARD RATHER THAN CAUTION. There are now THREE
// publication sites on one pass (24SPILL-P30's content divergence, -P31's re-declaration, and this), and
// unlike the first two these CAN all fire together: an attacker who substitutes a declaration and adds a
// covering index does both. corpus_index.go's `s.indexFinding = &f` is a replacement, so publishing over an
// earlier verdict would silently discard it — a verdict computed, published, and then unpublished by its
// own fix.
func (s *Store) publishCorpusInventoryFinding(f CorpusIndexFinding) {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	if s.indexFinding != nil {
		merged := *s.indexFinding
		merged.Foreign = f.Foreign
		merged.Removed = f.Removed
		s.indexFinding = &merged
		return
	}
	s.indexFinding = &f
}

// foreignSentence is 24SPILL-P32's half of the operator's line. It says WHAT WAS FOUND, WHAT WAS DONE and
// WHAT IT MEANS — CONTRACT.md §3.1 requires all three, and a line that said only "objects removed" would
// satisfy the letter and destroy the point.
//
// ⚠️ EVERY STRING IT INTERPOLATES IS A PRODUCT CONSTANT OR A COUNT. See the file comment: the foreign
// object's name and its DDL are the attacker's text and this sentence lands in .run/scd.log, which is
// durable storage outside the seal.
func (f CorpusIndexFinding) foreignSentence() string {
	kept := len(f.Foreign) - len(f.Removed)
	what := "THEY WERE ALL REMOVED"
	left := ""
	switch {
	case len(f.Removed) == 0:
		what = "NONE OF THEM COULD REACH THE CITING PATH, SO NONE WAS REMOVED"
		left = "NOTHING WAS REMOVED because nothing found is in that class: an object that cannot change " +
			"what the citing path returns is evidence, not a lever, and this appliance does not delete what " +
			"it cannot identify — the ingestion program's own sidecar tables arrive this way. "
	case kept > 0:
		what = fmt.Sprintf("%d OF THEM WERE REMOVED AND %d LEFT STANDING", len(f.Removed), kept)
		left = "WHAT WAS LEFT is out of that class — it cannot change what the citing path returns, and this " +
			"appliance does not delete what it cannot identify. "
	case len(f.Removed) == 1:
		what = "IT WAS REMOVED"
	}
	return fmt.Sprintf("THIS STORE DECLARED %d OBJECT(S) THIS APPLIANCE NEVER DEFINED, AND %s (24SPILL-P32) — "+
		"at %s. FOUND: %s. REMOVED: %s. WHAT THIS MEANS: the SET of objects a store declares is part of the "+
		"structure a grounded answer resolves through, and nothing this product attests covers it. An index "+
		"somebody else added over the corpus table, COVERING the columns a citation is built from, is answered "+
		"out of INSTEAD OF the rows — so the box serves a genuine chunk id, under a genuine provenance, "+
		"carrying text that is in no document it holds, while the corpus digest, the record checkpoint, the "+
		"mission generation and both index custody checks all still report true, because none of them is "+
		"about the SET. Writing it needs no mission key, no DEK and no decryption: either write access to the "+
		"mission's scratch, or the objects inside the provisioning artefact, which needs no access to this box "+
		"at all. %sTHE OBJECTS' NAMES ARE DELIBERATELY NOT IN THIS LINE unless this appliance declares one "+
		"itself: they are strings whoever did this chose, and this file is durable storage outside the seal. "+
		"They are in the sealed store, which you still have. CHECK THE PROVENANCE OF THE INGESTED CORPUS AS "+
		"WELL AS THE BOX.",
		len(f.Foreign), what, f.Seam, summarise(f.Foreign), summarise(f.Removed), left)
}

// summarise renders a list of descriptions with duplicates COLLAPSED AND COUNTED. It is not tidiness: a
// single foreign fts5 index arrives as FIVE objects (the virtual table and its four shadow tables), all
// rendered identically because none of their names may be composed in, and five copies of one sentence in
// .run/scd.log is a line an operator skims past. Sorted so two boots of the same store read the same.
func summarise(in []string) string {
	if len(in) == 0 {
		return "nothing"
	}
	count := map[string]int{}
	var order []string
	for _, s := range in {
		if count[s] == 0 {
			order = append(order, s)
		}
		count[s]++
	}
	sort.Strings(order)
	out := make([]string, 0, len(order))
	for _, s := range order {
		if count[s] > 1 {
			out = append(out, fmt.Sprintf("%d × %s", count[s], s))
			continue
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}
