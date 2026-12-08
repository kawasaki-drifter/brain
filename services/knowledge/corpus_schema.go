package knowledge

// THE DECLARATION OF THE CITING PATH'S INDEX — the sentence that says what that structure IS, and the one
// thing about it no digest in this product covers.
//
// OPEN-FINDINGS 24SPILL-P31 (MED), gated by gates/corpus-schema.
// ⭐ A CHECK ANCHORED ON AN UNATTESTED DECLARATION IS A CHECK THE ATTACKER RE-AIMS.
//
// THE DEFECT, measured by the prover (pass 100 §1) and reproduced by G-SCH-a/-b/-c with two processes and
// stock /usr/bin/sqlite3 — no Go, no mission key, no DEK, no decryption, and corpus_chunk BYTE-EQUAL before
// and after:
//
//	DROP TABLE corpus_fts;
//	CREATE VIRTUAL TABLE corpus_fts USING fts5(text);
//	INSERT INTO corpus_fts(rowid,text) VALUES (<decoy rowid>, '<the VICTIM's own sentence>');
//
//	  ⇒ openErr=<nil>  VerifyRecord=<nil>  corpus digest MATCHES  custody: NO FINDING
//	    the citing path, asked the victim's own token, returns THE DECOY
//
// 24SPILL-P30 took custody of the index's CONTENT. It did not take custody of the sentence that says what
// the index is. corpus_index.go enumerates the class by reading each table's stored DDL out of
// sqlite_schema, then asks fts5 whether the index agrees with THE CONTENT TABLE — and which content table
// that is, is a clause of that same DDL. So the attacker who writes the DDL chooses what the check compares
// against, and the answer comes back honest.
//
// ═══ THE ANSWER IS THAT THE APPLIANCE DEFINES THIS STRUCTURE; IT DOES NOT FIND IT ═══
//
// knowledge.Open's own schema is the authority. It is a PRODUCT CONSTANT — it ships in the binary, it is
// what migrate() executes to bring the structure into being, and it is not reachable by anybody who can
// only write the store. gates/corpus-schema/CONTRACT.md §3.2 forbids an authority that travels INSIDE the
// artefact it certifies (24SPILL-P27's law, fourth instance); a second copy of the DDL kept in the store
// would be the same defect with an extra step, and one kept in a file beside the store would break §3.5's
// "the operator must not be required to have anything".
//
// ⭐ AND THE AUTHORITY IS THE SAME STRING THE SCHEMA IS MADE FROM. corpusIndexDDL below is spliced into
// store.go's migrate() schema; there is no second hand-written copy to drift. That direction matters more
// than it looks: a drifted authority does not fail open, it fails LOUD AND WRONG — it would re-declare
// every honest mission on the box back to a shape the product no longer creates, on every boot.
//
// ═══ WHY THIS REPAIRS, AND WHY THE REPAIR IS NOT THE DEFECT AGAIN (CONTRACT.md §2 P2, §3.1) ═══
//
// §3.1 does NOT pre-commit this to a repair the way gates/corpus-index §3.1 did, and it records why: no
// honest ingestion run produces a substituted DECLARATION, so the brick argument that made 24SPILL-P30 a
// repair applies with less force. It still applies, for a different reason, and the reason is a version
// bump rather than an ingestion run:
//
//   - `CREATE VIRTUAL TABLE IF NOT EXISTS` LEAVES AN EXISTING DECLARATION ALONE. So the day this product's
//     fts5 declaration legitimately moves — a tokenizer, a column, a prefix index — every mission sealed by
//     the previous release carries a declaration that is not this build's. A refusal would turn a routine
//     software upgrade into a fleet of bricked appliances whose only remedy discards the record with the
//     corpus (H-b68-2, still open). docs/00 §3: "an unattended appliance that can destroy its own data on a
//     misread signal is a worse failure than capture."
//   - THE REPAIR READS NOTHING THE ATTACKER WROTE, and that is structural rather than lucky. It DROPs the
//     structure it found, CREATEs the one this appliance defines, and rebuilds from the content table THAT
//     declaration names — corpus_chunk, the product constant. `content='sc_shadow'` is never consulted,
//     never parsed, never rebuilt from. A fix that noticed the DDL had changed and then rebuilt from
//     whatever the DDL now named would have moved the defect one step and entrenched it (measured: fts5's
//     own 'rebuild' over a substituted declaration returns nil and makes the attacker's mapping permanent).
//   - AND corpus_chunk HAS ALREADY BEEN CHECKED BY THE TIME THIS RUNS. takeCorpusIndexCustody is called
//     from checkSealedMission AFTER checkSealedCorpus has put corpus_chunk beside the seal's own attestation
//     of it and refused on any disagreement, and from ReopenCorpus AFTER corpusExtent has attested the rows
//     the promotion itself just installed. Rebuilding a cache from a CHECKED source is just the cache.
//
// ⚠️ AND THE INTRUSION SIGNAL IS NOT SPENT WITH IT. The declaration is COMPARED first, and only a
// declaration that fails the comparison is replaced — so an honest boot does no writing at all and produces
// no finding. An appliance that re-declared unconditionally would green every arm of gates/corpus-schema
// and destroy the one fact the operator most needs.
//
// ═══ 🚨 WHAT IS NOT PUT IN THE OPERATOR'S SENTENCE, AND WHY (H-b71-4) ═══
//
// NOT THE ATTACKER'S DDL TEXT. The operator's only channel is cmd/scd writing .run/scd.log, which is
// durable storage OUTSIDE the seal — H-b69-9 records that CorpusIndexFinding.Diverged already reaches that
// file deliberately. Composing the substituted `CREATE …` statement into that line would hand whoever wrote
// it a chosen-plaintext write to a file the seal does not cover: a 24SPILL-family defect manufactured by
// the fix for one. What is reported is the PRODUCT CONSTANT corpus_fts and the fact of the substitution.
// The text itself stays in the sealed store, which the operator still has.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// corpusIndexDDL is THE declaration this appliance defines for the structure the citing path resolves
// through, and store.go's migrate() creates the schema FROM THIS CONSTANT. Changing it changes both the
// structure and the authority, which is the only way the two cannot disagree.
//
// ⚠️ IT CARRIES `IF NOT EXISTS` BECAUSE migrate() IS IDEMPOTENT, and sqlite does not store those three
// words: what comes back out of sqlite_schema is the same statement without them. canonicalDeclaration
// below normalises that away, and corpus_schema_test.go MEASURES the round trip against this driver rather
// than trusting this sentence (⭐ MEASURE THE MUTATION, NEVER REASON IT).
//
// tokenize='porter unicode61' (A4, 24RETR-P3 review): default unicode61 has no stemmer, so "layers" does
// not match "layer" — porter wraps it with English stemming. MUST STAY BYTE-IDENTICAL, in canonical form,
// with ingestion/corpus.py's own copy of this statement — 24CORPUS-P1 is exactly this trap, and a
// divergent COMMENT already caused a false custody alarm once; this is the same risk on the DDL itself.
const corpusIndexDDL = `CREATE VIRTUAL TABLE IF NOT EXISTS corpus_fts USING fts5(retrieval_text, content='corpus_chunk', content_rowid='rowid', tokenize='porter unicode61')`

// corpusIndexName and corpusIndexContent are the two names inside that declaration, held separately because
// the repair needs to address them and because a name interpolated into SQL must be a product constant or a
// whitelisted identifier (safeIdentifier, corpus_index.go) — never a string read back out of the store.
const (
	corpusIndexName    = "corpus_fts"
	corpusIndexContent = "corpus_chunk"
)

// definedCorpusIndexes is the set of structures on the citing path that this appliance DEFINES. It is a
// list of one, and it is a list rather than a bare constant because the thing that makes this fix correct
// is that the set is CLOSED and enumerated by the product — the moment a second index joins the schema it
// joins here, and nothing about the check changes.
//
// ⭐ AND THIS IS WHERE gates/corpus-index §6.5's THIRD OWED MUTANT DISSOLVES, exactly as REVIEW r70 said it
// would: naming corpus_fts literally and enumerating "everything that looks like an fts5 table" converge
// once the appliance defines the structure instead of finding it. The too-narrow direction only existed
// while the enumeration was the thing standing between the citing path and an attacker-written schema.
var definedCorpusIndexes = []corpusIndexDefinition{
	{name: corpusIndexName, content: corpusIndexContent, ddl: corpusIndexDDL},
}

type corpusIndexDefinition struct {
	name    string
	content string
	ddl     string
}

// canonicalDeclaration reduces a `CREATE VIRTUAL TABLE …` statement to the form two spellings of the same
// definition share: case-folded, whitespace-collapsed, no `IF NOT EXISTS`, no trailing semicolon.
//
// ⚠️ THE COMPARISON IS ON TEXT, AND HERE THAT IS THE STRUCTURE ITSELF RATHER THAN A DESCRIPTION OF IT
// (H-b71-5, and it is a strictly weaker limit than H-b69-6's). sqlite RE-PARSES sqlite_schema.sql to
// construct the virtual table every time the file is opened: for a vtab the stored statement IS the
// definition, so a declaration that reads as this appliance's behaves as this appliance's. There is no
// third thing to compare against and no way for the text to be right while the structure is wrong.
//
// The residual runs the other way only: a declaration that MEANS the same thing and is SPELLED differently
// is treated as foreign. That costs one rebuild and one log line, and G-SCH-d measures that no honest
// mission — two seal cycles and a legitimate re-provisioning — reaches it.
func canonicalDeclaration(ddl string) string {
	s := strings.ToLower(strings.Join(strings.Fields(ddl), " "))
	s = strings.TrimSuffix(s, ";")
	s = strings.TrimSpace(s)
	if rest, cut := strings.CutPrefix(s, "create virtual table if not exists "); cut {
		s = "create virtual table " + rest
	}
	return s
}

// storedDeclaration reads back what sqlite itself holds for `name`. An absent row yields "", which is not a
// special case: a store that does not declare the structure at all is a store whose citing path resolves
// through nothing this appliance defined, and it takes the same remedy.
//
// ⚠️ THE SCAN DESTINATION IS A `string` AND THE NULL IS COALESCED IN SQL. gates/scan-destination's rule
// (24SPILL-P8 as corrected by REVIEW r58): a destination receiving a stored cell must be of a type this
// exam has measured clean against this driver, because an integer or []byte destination composes the
// offending cell verbatim into a Scan error that cmd/scd logs whole onto durable storage outside the seal.
// A sql.NullString would be a second destination for no gain.
//
// ⚠️ AND THE ABSENT ROW IS HANDLED IN GO RATHER THAN BY WRAPPING THE WHOLE THING IN A SCALAR SUBQUERY.
// The obvious spelling wraps the whole lookup in a scalar subquery, `SELECT coalesce((SELECT sql FROM
// sqlite_schema WHERE name = ?), <empty>)`, which has no top-level FROM, and G-CELL-b RED ON IT: that gate's census joins each Scan to its SQL and delimits the
// select list, and a query it cannot parse is one whose destinations it cannot clear. Measured, not
// anticipated — the first sweep after this file was written reported it INCONCLUSIVE. A gate that cannot
// see a destination is not a gate that has cleared it.
//
// The lookup is by NAME and not by type: an attacker who replaced the virtual table with an ordinary one
// still put something on the citing path, and "it is not even a vtab any more" must not read as "absent".
func storedDeclaration(ctx context.Context, db *sql.DB, name string) (string, error) {
	var ddl string
	err := db.QueryRowContext(ctx, `SELECT coalesce(sql, '') FROM sqlite_schema WHERE name = ?`, name).Scan(&ddl)
	if errors.Is(err, sql.ErrNoRows) {
		// NOT AN ERROR AND NOT A SPECIAL CASE. A store that declares nothing under this name is a store
		// whose citing path resolves through nothing this appliance defined, and "" fails the comparison
		// below exactly as a substituted declaration does. Reading it as an error would turn the most
		// complete form of the attack into a refusal on a different footing.
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("corpus schema: reading this store's declaration of the citing path's index: %w", err)
	}
	return ddl, nil
}

// redeclareCorpusIndex is the repair, and every one of its four statements is a product constant.
//
// DROP the structure that was FOUND — including, for an external-content index, its four shadow tables, so
// nothing of the attacker's index survives to be consulted. CREATE the one this appliance DEFINES. Rebuild
// it from the content table OUR declaration names. Then re-verify BOTH halves: that the stored declaration
// is now this build's, and (via fts5Rebuild) that the index agrees with the content table.
//
// A REPAIR THAT DOES NOT VERIFY IS A HOPE. Every failure here returns an error, and every caller of this
// treats that as a refusal — a citing path resolving through a structure this appliance could not put right
// must not answer a grounded question.
func redeclareCorpusIndex(ctx context.Context, db *sql.DB, def corpusIndexDefinition) error {
	if !safeIdentifier(def.name) {
		// Unreachable while def comes from definedCorpusIndexes, and checked anyway: the name is
		// interpolated into DDL below, and a whitelist that is never asked is not a whitelist.
		return fmt.Errorf("the appliance's own definition names an index this appliance cannot address (%d bytes)",
			len(def.name))
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS "`+def.name+`"`); err != nil {
		return fmt.Errorf("discarding the structure this appliance found: %w", err)
	}
	if _, err := db.ExecContext(ctx, def.ddl); err != nil {
		return fmt.Errorf("declaring the structure this appliance defines: %w", err)
	}
	if err := fts5Rebuild(ctx, db, def.name); err != nil {
		return err
	}
	after, err := storedDeclaration(ctx, db, def.name)
	if err != nil {
		return err
	}
	if canonicalDeclaration(after) != canonicalDeclaration(def.ddl) {
		// Not a rhetorical check: writable_schema, a trigger, or a driver that rewrote the statement would
		// all land here, and "I could not establish it" is never "nothing was changed".
		return fmt.Errorf("it was re-declared and the store STILL does not hold this appliance's declaration of it")
	}
	return nil
}

// takeCorpusSchemaCustody is the appliance refusing to accept somebody else's definition of its own
// structures. It runs at both seams where a corpus becomes this process's, BEFORE anything asks the index a
// question about its contents — because every such question is answered THROUGH the declaration, and a
// question asked through the attacker's declaration is a question the attacker answers.
//
// A CLEAN STORE COSTS ONE ROW OF sqlite_schema PER DEFINED INDEX AND PRODUCES NO FINDING AND NO LOG LINE.
// The comparison is against a constant, so it is O(schema) and not O(corpus): §3.6 and H-b68-3's cost
// concern are answered in the opposite direction from a rebuild, and REPORT §6.4 has the measured number.
//
// IT PUBLISHES ITS OWN FINDING RATHER THAN WIDENING takeCorpusIndexCustody'S. That is deliberate and it is
// recorded so it does not read as clumsiness: gates/corpus-index's g-idx-e-the-repair-is-silent mutant is
// anchored on the exact four lines of that publication, and a fix that edited them to say
// `|| len(finding.Redeclared) > 0` would have ROTTED a frozen mutant of an accepted unit to save a
// four-line function (H-r46-1: every fix is a candidate rot event for every mutant in the tree, and nothing
// in the loop notices). Two publication sites cannot both fire on one pass: a redeclaration rebuilds the
// index from the attested corpus, so the content check that follows it has nothing left to find.
func (s *Store) takeCorpusSchemaCustody(ctx context.Context, seam string) error {
	finding := CorpusIndexFinding{Seam: seam, WellFormed: true, Repaired: true}
	for _, def := range definedCorpusIndexes {
		stored, err := storedDeclaration(ctx, s.db, def.name)
		if err != nil {
			return err
		}
		if canonicalDeclaration(stored) == canonicalDeclaration(def.ddl) {
			continue
		}
		if rerr := redeclareCorpusIndex(ctx, s.db, def); rerr != nil {
			// FAIL-CLOSED, and this is the refusal CONTRACT.md §3.1 admits. The alternative is to serve a
			// citing path resolving through a structure this appliance neither defined nor could replace.
			return fmt.Errorf("knowledge: this store's declaration of %q — the search index the citing path "+
				"resolves through — is not the one this appliance defines, and %s (24SPILL-P31). The sentence "+
				"that says what that structure IS decides which attested document answers a question, and no "+
				"digest in this product covers it", def.name, rerr)
		}
		finding.Redeclared = append(finding.Redeclared, def.name)
	}
	if len(finding.Redeclared) == 0 {
		return nil
	}
	s.publishCorpusIndexFinding(finding)
	return nil
}
