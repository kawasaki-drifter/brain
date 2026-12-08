package knowledge

// THE CITING PATH'S INDEX — the structure a grounded answer resolves THROUGH, and the one the corpus
// attestation does not cover.
//
// OPEN-FINDINGS 24SPILL-P30 (MED), gated by gates/corpus-index. ⭐ ATTACK THE SHADOW, NOT THE TABLE.
//
// THE DEFECT, measured by the prover (pass 99 §1) and reproduced by G-IDX-a/G-IDX-b with two processes and
// stock /usr/bin/sqlite3 — no Go, no mission key, no DEK, no decryption, and corpus_chunk NEVER TOUCHED:
//
//	one DELETE FROM corpus_fts  ⇒  openErr=<nil>  VerifyRecord=<nil>  corpus digest MATCHES
//	                               lexical arm (the citing path): 2 chunk(s)
//	                               fallback arm:                   3 chunk(s)
//
// 24SPILL-P28's digest walks corpus_chunk and corpus_chunk_source and agrees PERFECTLY throughout, because
// the attacker wrote neither. The box holds three chunks, cites two, and says nothing — and the sharper form
// is not suppression but SELECTION: re-pointed rather than emptied, the index makes a DIFFERENT genuine,
// attested, correctly-cited document answer the victim's own sentence. Nothing is forged; only the choice of
// ground truth is the attacker's, and the answer is not detectably wrong from the outside.
//
// ═══ WHY THIS IS A REPAIR AND NOT A REFUSAL, WHICH IS THE ONE DECISION IN THIS FILE ═══
//
// gates/corpus-index/CONTRACT.md §3.1 admits REFUSE, REPAIR or REPORT and forbids only SILENCE. This
// repairs, and the argument is that the index is DERIVED and the corpus is not:
//
//   - corpus_fts is f(corpus_chunk) and nothing else. By the time this runs at the open seam,
//     checkSealedCorpus has already put corpus_chunk beside the seal's own attestation of it and REFUSED on
//     any disagreement — so the table this rebuilds from has been CHECKED, not merely found. That is exactly
//     the property gates/seal-corpus §3.1 forecloses for the corpus itself and the contract calls out here
//     as the reason the rebuild shape is admissible: a digest taken from the attacker's artefact attests the
//     tamper, but a cache recomputed from a checked source is just the cache.
//   - REFUSING WOULD BRICK, AND THE MISSION IT WOULD BRICK IS MEASURED, NOT HYPOTHESISED. A corpus whose
//     ingestion run left the index absent or partial reports `integrity-check` malformed on its very first
//     boot: nothing in the serving process has ever written corpus_fts (docs/02 L2.4, G2.2b — ingestion is a
//     separate program), so an appliance that refused on divergence would refuse over evidence it can
//     rebuild in milliseconds. docs/00 §3: "an unattended appliance that can destroy its own data on a
//     misread signal is a worse failure than capture."
//   - AND THE REFUSAL AVAILABLE TODAY COSTS THE RECORD. corpusLossRefusal's only operator act is "remove the
//     store and the commitment", which discards an intact record to repair the replaceable half (H-b68-2,
//     still open). Spending a mission's audit trail to repair a CACHE is strictly the worse trade.
//
// ⚠️ AND THE INTRUSION SIGNAL IS NOT SPENT WITH IT. The divergence is DETECTED FIRST, then repaired, then
// PUBLISHED. A rebuild that ran unconditionally would green every arm of gates/corpus-index and destroy the
// one fact the operator most needs — that something which was not this appliance wrote to their mission's
// scratch. That is §3.1's forbidden shape and it is the cheapest green available here.
//
// ═══ 🚨 THE OBVIOUS SPELLING OF THE CHECK IS A CONTROL THAT LIES ═══
//
// Measured against this driver (modernc.org/sqlite v1.54.0, sqlite_version 3.53.3) BEFORE this file was
// written, because a check believed from documentation is a check nobody has seen bite:
//
//	act                 integrity-check (no arg)   ('integrity-check', 1)   ('integrity-check', 0)
//	honest index        nil                        nil                      nil
//	G-IDX-a's DELETE    nil  ← PASSES THE ATTACK   malformed (267)          nil
//	G-IDX-b's repoint   nil  ← PASSES THE ATTACK   malformed (267)          nil
//
// THE ZERO-ARGUMENT FORM — the one anybody would write first — PASSES BOTH OF THIS UNIT'S ATTACKS. Only the
// explicit `rank = 1` argument compares the index against the external CONTENT table; without it fts5 checks
// the index against itself, which an attacker who rewrote the index consistently never disturbs. Had this
// been written from the documentation rather than driven, the fix would have shipped a check that never bit
// and both arms would still be red with a "check" in the tree.
//
// The `0` form is retained for one thing only: as a TRIAGE HINT in the operator's sentence. `0` passing
// while `1` fails means the index is internally well-formed and describes a DIFFERENT corpus — the signature
// of a writer, not of a bad sector. ⚠️ Nothing BRANCHES on it (H-b69-3): this build has no fixture that
// produces an internally-corrupt fts5 index, so that half of the sentence is measured on two points and
// asserted on the third, and it is prose rather than a decision.

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// The two seams at which this appliance takes custody of the citing path's index. They are separate strings
// because they mean DIFFERENT THINGS to whoever reads the log, which is publishRecordFault's own rule for
// its `detected` argument: at the OPEN nothing should have touched the structures under the seal, so a
// divergence is a writer; at the PROMOTION the index arrives inside an artefact a separate program wrote, so
// a divergence is a provisioning-quality fact. The remedy differs and the operator has no terminal to ask
// with.
const (
	corpusIndexSeamOpen      = "the boot-time open of a SEALED mission"
	corpusIndexSeamPromotion = "the promotion of an ingested corpus"
)

// fts5Marker is what identifies a member of the class this unit is about, in the DDL sqlite itself stored.
//
// ⭐ THE CLASS IS ENUMERATED, NOT NAMED. gates/corpus-index/CONTRACT.md §5's fourth bullet is explicit that
// the subject is "structures the citing path resolves through that no digest covers" and that a fix which
// special-cases the tables this attacker happens to name would pass the arms and leave the class open —
// docs/04 #3's shape. So nothing below says "corpus_fts": every fts5 table in the store is found from
// sqlite_schema and checked.
//
// ⚠️ IT IS STILL A TEST ON TEXT, and the honest limit is recorded rather than left to be discovered
// (H-b69-6). It is the AUTHORITATIVE text — sqlite's own stored `CREATE VIRTUAL TABLE …` — and not a
// comment, which is the difference between this and grepping prose. But a declaration spelled in a way this
// does not anticipate would be MISSED SILENTLY, so the comparison normalises case and collapses whitespace
// rather than matching a literal, and the caller refuses when it can find no member at all in a store whose
// schema declares one.
const fts5Marker = "using fts5"

// CorpusIndexFinding is what taking custody of the citing path's index FOUND and DID. It is a value on the
// store rather than a local, and that is deliberate: ⭐ A VERDICT COMPUTED IS NOT A VERDICT PUBLISHED, and a
// verdict that lives only inside the function that computed it cannot be published by anybody.
//
// It is also what makes CONTRACT.md §6.5's silent-repair mutant EXPRESSIBLE AT ALL. None of this unit's four
// frozen arms can red a fix that repairs without reporting — every one of them reads the citing path, and a
// silently repaired index serves the attested corpus perfectly (H-b69-5, and §6.5 asks for exactly this to
// be said out loud). An arm that asserted on this value could. It is reachable so that such an arm is
// writable; writing it is the reviewer's.
type CorpusIndexFinding struct {
	// Seam is which of the two custody moments spoke.
	Seam string
	// Diverged names the index tables that did not agree with their own content table.
	Diverged []string
	// WellFormed is the triage hint: every diverged table passed the internal-consistency check, so the
	// index is not damaged — it describes a different corpus. See the file comment for why nothing branches
	// on it.
	WellFormed bool
	// Repaired is whether the rebuild took, RE-VERIFIED. False here never reaches a caller: a rebuild that
	// does not verify is a refusal, not a finding.
	Repaired bool
	// Redeclared names the indexes whose DECLARATION — the sentence in sqlite_schema that says what the
	// structure IS — was not the one this appliance defines, and which were therefore re-declared from the
	// product's own schema and rebuilt from the attested corpus (24SPILL-P31, gates/corpus-schema).
	//
	// IT IS A STRICTLY LOUDER FACT THAN Diverged AND IT IS KEPT SEPARATE FOR THAT REASON. A diverged index
	// is a structure this appliance defined whose CONTENT stopped matching; a re-declared one is a
	// structure this appliance did not define at all, standing where the citing path resolves. Nothing an
	// honest ingestion run or an honest seal cycle does produces the second.
	//
	// ⚠️ IT HOLDS PRODUCT CONSTANTS AND NEVER A STRING READ BACK OUT OF THE STORE. The substituted DDL text
	// is deliberately not carried here — see corpus_schema.go's closing note and H-b71-4: this value
	// reaches .run/scd.log, which is durable storage outside the seal.
	Redeclared []string

	// Foreign and Removed are 24SPILL-P32's half (gates/corpus-inventory): the objects this store declared
	// that this appliance never defined at all, and which of them were REMOVED because they could re-aim the
	// citing path. See corpus_inventory.go — that is where they are computed and where the sentence for them
	// is written.
	//
	// IT IS A STRICTLY LOUDER FACT AGAIN THAN Redeclared. A diverged index is a structure this appliance
	// defined whose CONTENT stopped matching; a re-declared one is a structure whose DEFINITION was
	// substituted; a foreign one was never this appliance's at all, and the appliance's checks of the first
	// two are BLIND to it because both iterate a set the appliance itself defines.
	//
	// ⚠️ NEITHER HOLDS A NAME THE ATTACKER CHOSE. describeForeign renders each object as sqlite's own kind
	// vocabulary over one of THIS APPLIANCE's table names, for H-b71-4's reason one unit on: this value
	// reaches .run/scd.log, which is durable storage outside the seal.
	Foreign []string
	Removed []string
}

// Operator is the sentence an operator reads on the morning this fires. Written once, here, beside the
// reasoning — corpusLossRefusal's own rule, for the same reason: the sentence that matters most is the one
// nobody is composing under pressure.
//
// It says WHAT WAS FOUND, WHAT WAS DONE and WHAT IT MEANS, because CONTRACT.md §3.1 requires a repair to
// report "that it found a divergence AND what it did about it". A line that said only "index rebuilt" would
// satisfy the letter and destroy the point.
//
// IT COMPOSES UP TO THREE SENTENCES BECAUSE THERE ARE THREE CUSTODY FACTS AND THEY ARE NOT THE SAME NEWS
// (24SPILL-P30, -P31, -P32). A DIVERGED index is a structure this appliance defined whose content stopped
// matching the corpus. A RE-DECLARED one is a structure whose DEFINITION was somebody else's. A FOREIGN one
// was never this appliance's at all — an object nobody here declared, standing exactly where the citing path
// resolves, which is the only one of the three that can make this box quote a sentence nobody ingested.
// Each is strictly louder than the one before it, and an operator must not have to infer any of them from
// another: collapsing them would say the index "diverged" when what actually happened is that somebody
// added one.
//
// THE LOUDEST GOES FIRST. .run/scd.log is read under pressure and the foreign-object sentence is the one
// that says a citation may already have been fabricated.
func (f CorpusIndexFinding) Operator() string {
	var parts []string
	if len(f.Foreign) > 0 {
		parts = append(parts, f.foreignSentence())
	}
	if len(f.Redeclared) > 0 {
		parts = append(parts, f.redeclaredSentence())
	}
	if len(f.Diverged) > 0 {
		parts = append(parts, f.divergedSentence())
	}
	return strings.Join(parts, " ")
}

// redeclaredSentence is 24SPILL-P31's half. ⚠️ Every name it interpolates is a PRODUCT CONSTANT — the
// substituted declaration's own text is never composed in, because this sentence lands in .run/scd.log,
// which is durable storage outside the seal (H-b69-9, H-b71-4).
func (f CorpusIndexFinding) redeclaredSentence() string {
	return fmt.Sprintf("CORPUS INDEX DECLARATION WAS NOT THIS APPLIANCE'S AND HAS BEEN RE-DECLARED "+
		"(24SPILL-P31) — at %s, the sentence this store holds for the search index the citing path resolves "+
		"through (%s) was not the one this appliance defines. THE STRUCTURE WAS DISCARDED AND RE-DECLARED "+
		"from this build's own schema, then rebuilt from corpus_chunk — the table the APPLIANCE's declaration "+
		"names, never the one the found declaration named — and the result was re-verified against both. "+
		"WHAT THIS MEANS: the declaration decides what the index IS and which table it is checked against, so "+
		"whoever writes it chooses which attested document answers a question — with genuine provenance on "+
		"every chunk returned, and with the corpus digest, the record checkpoint and the mission generation "+
		"all still true, because none of them covers a declaration. Writing it needs no mission key, no DEK "+
		"and no decryption: either write access to the mission's scratch, or a substituted declaration inside "+
		"the provisioning artefact, which needs no access to this box at all. This appliance put the "+
		"structure back; it cannot undo the access, and it cannot tell you which of those two routes was "+
		"used. CHECK THE PROVENANCE OF THE INGESTED CORPUS AS WELL AS THE BOX.",
		f.Seam, strings.Join(f.Redeclared, ", "))
}

// divergedSentence is 24SPILL-P30's half, unchanged.
func (f CorpusIndexFinding) divergedSentence() string {
	shape := "the index is internally well-formed and simply describes a DIFFERENT corpus — which is the " +
		"signature of something having WRITTEN it, not of a damaged file"
	if !f.WellFormed {
		shape = "the index is also internally inconsistent, so a damaged file is possible as well as a writer"
	}
	return fmt.Sprintf("CORPUS INDEX DIVERGED AND WAS REPAIRED (24SPILL-P30) — at %s, the search index the "+
		"citing path resolves through (%s) did not agree with the attested corpus it indexes, and %s. "+
		"THE INDEX WAS REBUILT from corpus_chunk, which the seal's own attestation had already been compared "+
		"against (24SPILL-P28), and the rebuild was re-verified; the corpus this box CITES is once again the "+
		"corpus it ATTESTED. WHAT THIS MEANS: an index entry decides WHICH attested document answers a "+
		"question, so a writer who reaches only this structure can hide a document or choose the one that "+
		"answers — with genuine provenance on every chunk returned, and with the corpus digest, the record "+
		"checkpoint and the mission generation all still true, because none of them is about this structure. "+
		"Writing it needs no mission key, no DEK and no decryption — only write access to the mission's "+
		"scratch. This appliance repaired the damage; it cannot undo the access. docs/00 §2 is \"grounded in "+
		"the onboard corpus, cited to the source\" and docs/00 §3 is \"the system reports its own truth\" — "+
		"this line is the second of those.",
		f.Seam, strings.Join(f.Diverged, ", "), shape)
}

// fts5Tables enumerates the class: every table in this store whose own stored DDL declares it an fts5 index.
//
// THE FOUR AUXILIARY TABLES FALL OUT WITHOUT BEING NAMED AND WITHOUT BEING MISSED. corpus_fts_data,
// corpus_fts_idx, corpus_fts_docsize and corpus_fts_config carry ordinary `CREATE TABLE` DDL, so this
// excludes them — and they need no arm of their own, because they ARE the structure `integrity-check` walks.
// CONTRACT.md §5's other named members (an R-Tree, a vector index) are NOT IN THIS SCHEMA at all: store.go's
// own comment records that the vector index is L2.5's funnel and not this store. Said plainly rather than
// claimed covered.
//
// ⚠️ EVERY SCAN DESTINATION IS A `string`. The cells come from sqlite_schema, which is a stored table, and
// gates/scan-destination's rule (24SPILL-P8 as corrected by REVIEW r58) is that a destination receiving a
// stored cell must be of a type the exam has measured clean against this driver — an integer or []byte
// destination composes the offending cell verbatim into a Scan error that cmd/scd logs whole onto durable
// storage outside the seal.
func fts5Tables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT name, sql FROM sqlite_schema WHERE type = 'table' AND sql IS NOT NULL ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("corpus index: reading the store's own schema: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var name, ddl string
		if serr := rows.Scan(&name, &ddl); serr != nil {
			// The cell is not composed in: both destinations are strings, so database/sql has nothing to
			// render, and what this adds is the operation, which is product-fixed text.
			return nil, fmt.Errorf("corpus index: reading a schema row: %w", serr)
		}
		if !strings.Contains(strings.Join(strings.Fields(strings.ToLower(ddl)), " "), fts5Marker) {
			continue
		}
		if !safeIdentifier(name) {
			// ⭐ NOT MINE TO CHECK, AND NOT A REASON TO STOP (24SPILL-P34's THIRD DOOR, gates/corpus-address
			// §2 P2 — measured a permanent brick before this change and not after,
			// REPORT-24SPILL-P34-builder §1 door 3).
			//
			// This used to return an error, and an error here is taken at both boot seams, so an fts5 table
			// somebody else created under a hyphenated name made the sealed mission unopenable forever. That
			// is 24SPILL-P34's shape at a third site: the class this appliance takes responsibility for and
			// the identifiers it was willing to spell were two different sets.
			//
			// SKIPPING IS THE CORRECT ANSWER HERE AND IT IS NOT SILENCE. An fts5 table this appliance never
			// declared cannot re-aim the citing path — Retrieve names corpus_fts LITERALLY — which is the
			// same reason removable() puts a foreign TABLE out of its class. And it is already REPORTED: at
			// both seams takeCorpusInventoryCustody runs BEFORE this (seal_corpus.go, sealed_open.go) and
			// publishes every object it did not declare, this one included.
			//
			// ⚠️ AND IT IS DELIBERATELY NOT "ADDRESS IT AND CHECK IT ANYWAY", WHICH WAS THE OTHER CANDIDATE.
			// quoteIdentifier could put this name into the fts5 command syntax safely. What it cannot do is
			// keep the name out of the OPERATOR'S SENTENCE: a foreign fts5 table that fails integrity-check
			// lands in CorpusIndexFinding.Diverged, which divergedSentence composes and cmd/scd writes to
			// .run/scd.log — durable storage OUTSIDE the seal (H-b71-4 / 24SPILL-P1,
			// gates/corpus-address/CONTRACT.md §3.3). Buying this property with a spill is not buying it.
			continue
		}
		out = append(out, name)
	}
	if rerr := rows.Err(); rerr != nil {
		return nil, fmt.Errorf("corpus index: reading the store's own schema: %w", rerr)
	}
	return out, nil
}

// safeIdentifier is the whitelist a table name must pass before it is interpolated into the fts5 command
// syntax below. There is no bind-parameter form for a table name, so the only safe interpolation is one
// whose alphabet cannot close a quote or introduce a statement. It is a whitelist and not an escape for the
// reason every such choice in this tree is: an escape is a claim about every input, a whitelist is a claim
// about the ones it admits.
//
// ⚠️ AND THAT RULE DECIDED 24SPILL-P34 THE OTHER WAY ONE FILE OVER, WHICH IS WORTH SAYING HERE RATHER THAN
// leaving the next reader to find two answers and guess. corpus_address.go's quoteIdentifier is an ESCAPE,
// because the object it names is one THE ATTACKER CREATED and a refusal there is taken on the boot seam.
// Here the inputs are product constants, so the weaker claim is the honest one — but this function is no
// longer anybody's answer to a name somebody else chose, and it no longer decides whether a mission opens.
func safeIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// fts5AgainstContent asks fts5 whether `table` agrees with the CONTENT TABLE it indexes. The `1` is the
// whole check — see the file comment for the measured table showing that without it this returns nil over
// both of this unit's attacks.
func fts5AgainstContent(ctx context.Context, db *sql.DB, table string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO "`+table+`"("`+table+`", rank) VALUES('integrity-check', 1)`)
	return err
}

// fts5Internal asks fts5 whether `table` is consistent WITH ITSELF, ignoring the content table. Triage only.
func fts5Internal(ctx context.Context, db *sql.DB, table string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO "`+table+`"("`+table+`", rank) VALUES('integrity-check', 0)`)
	return err
}

// fts5Rebuild discards `table`'s index and recomputes it from the content table — and then RE-ASKS whether
// it agrees. The re-verification is not belt-and-braces: it is what makes the difference between a repair
// and a hope, and it is also the discrimination this file needs and does not get from an error code. A
// failure of fts5AgainstContent is either a genuine divergence or a check that could not run; a rebuild that
// verifies afterwards proves it was the first, and a rebuild that does not is a REFUSAL.
func fts5Rebuild(ctx context.Context, db *sql.DB, table string) error {
	if _, err := db.ExecContext(ctx, `INSERT INTO "`+table+`"("`+table+`") VALUES('rebuild')`); err != nil {
		return fmt.Errorf("rebuilding it from the attested corpus failed: %w", err)
	}
	if err := fts5AgainstContent(ctx, db, table); err != nil {
		return fmt.Errorf("it was rebuilt from the attested corpus and STILL does not agree with it: %w", err)
	}
	return nil
}

// takeCorpusIndexCustody is the appliance taking responsibility for a structure it did not write.
//
// IT IS CALLED AT THE TWO SEAMS WHERE A CORPUS BECOMES THIS PROCESS'S — the open of a sealed mission and the
// promotion of an ingested one — and at NEITHER of them does it trust what it finds. It is deliberately NOT
// called from knowledge.Open: attestRecord's comment records why that home is wrong for a check of this
// shape (gates/L2.2 and gates/provision-reopen open a store and THEN tamper it, so verifying inside Open
// would red accepted gates for something that is not a defect), and gates/corpus-index's own fixture uses
// Open to build the staged artefact it then writes rows into.
//
// A CLEAN STORE COSTS ONE PASS AND PRODUCES NO FINDING AND NO LOG LINE. The rebuild and the triage question
// run only when the first check has already said no.
func (s *Store) takeCorpusIndexCustody(ctx context.Context, seam string) error {
	// ⭐ THE DECLARATION FIRST, AND THE ORDER IS THE WHOLE OF 24SPILL-P31 (gates/corpus-schema). Everything
	// below asks the index questions, and every one of those questions is answered THROUGH the declaration
	// this store happens to hold — including "which content table should I be compared against". A question
	// asked through a declaration the attacker wrote is a question the attacker answers, honestly. So the
	// structure is made this appliance's own BEFORE it is asked anything about its contents.
	if serr := s.takeCorpusSchemaCustody(ctx, seam); serr != nil {
		return serr
	}
	tables, err := fts5Tables(ctx, s.db)
	if err != nil {
		return err
	}
	finding := CorpusIndexFinding{Seam: seam, WellFormed: true, Repaired: true}
	for _, table := range tables {
		if fts5AgainstContent(ctx, s.db, table) == nil {
			continue
		}
		if fts5Internal(ctx, s.db, table) != nil {
			finding.WellFormed = false
		}
		if rerr := fts5Rebuild(ctx, s.db, table); rerr != nil {
			// FAIL-CLOSED. A repair that does not take is not a repair, and a citing path that resolves
			// through a structure this appliance could not put right must not answer a grounded question.
			return fmt.Errorf("knowledge: the search index %q that the citing path resolves through does not "+
				"agree with the attested corpus it indexes, and %w (24SPILL-P30). This box cannot ground an "+
				"answer in a corpus it cannot find, and an index that decides WHICH attested document answers "+
				"is part of the mission's ground truth", table, rerr)
		}
		finding.Diverged = append(finding.Diverged, table)
	}
	if len(finding.Diverged) > 0 {
		s.publishCorpusIndexFinding(finding)
	}
	return nil
}

// publishCorpusIndexFinding hands the verdict to whoever serves this store. Behind the same mutex discipline
// as the corpus mark one file over, because a promotion establishes a finding on a store another goroutine
// is already serving.
func (s *Store) publishCorpusIndexFinding(f CorpusIndexFinding) {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	s.indexFinding = &f
}

// CorpusIndexCustody reports what taking custody of this store's citing-path index found, and whether it
// found anything at all. `false` is the ordinary state and means the index agreed with the attested corpus.
//
// THIS IS THE HALF THAT MAKES THE FIX A REPORT AND NOT A SILENT REPAIR (CONTRACT.md §3.1), and it is
// exported for exactly one reason: it has a production consumer. cmd/scd calls it at both seams where a
// store becomes the SERVED store and writes the sentence to the operator's log — the only channel on a box
// with no terminal (docs/00 §5). ⚠️ That channel is weaker than this finding deserves and the weakness is
// recorded as H-b69-1 rather than left to look like a choice: a served field on an operator surface would
// need a wire change, and docs/07 §3's endpoint table is frozen and not the builder's to extend.
func (s *Store) CorpusIndexCustody() (CorpusIndexFinding, bool) {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	if s.indexFinding == nil {
		return CorpusIndexFinding{}, false
	}
	return *s.indexFinding, true
}
