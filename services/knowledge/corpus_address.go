package knowledge

// ADDRESSING — every object sqlite can name, this appliance can address.
//
// OPEN-FINDINGS 24SPILL-P34 (HIGH), gated by gates/corpus-address.
// ⭐ A CLASS THE REMEDY ADMITS AND AN IDENTIFIER THE REMEDY CANNOT ADDRESS ARE TWO DIFFERENT SETS, AND THE
// ATTACKER PICKS WHICH ONE THE OBJECT LANDS IN.
//
// THE DEFECT, measured by the prover (pass 103 §1) and re-measured by this builder before the fix
// (REPORT-24SPILL-P34-builder §1) — ONE statement, stock /usr/bin/sqlite3, a separate OS process, no mission
// key, no DEK, no decryption, no PRAGMA writable_schema, no ANALYZE and not even a covering index:
//
//	CREATE INDEX "ix-p103-brick" ON corpus_chunk(id, doc_id, text);
//
//	  ⇒ the LIVE mission stops answering grounded questions at the instant of the plant (24SPILL-P33's seam);
//	  ⇒ the ordinary seal ACCEPTS it, and the object is sealed INSIDE the artefact;
//	  ⇒ AND EVERY SUBSEQUENT OpenSealed REFUSES, on bytes that never change again.
//
// 24SPILL-P32 gave this appliance a remedy and removable() decides membership of its class. This file is
// what decides whether the remedy can ACT, and until now that was safeIdentifier — [A-Za-z_][A-Za-z0-9_]* ,
// a whitelist written for a different job (corpus_index.go, guarding fts5 command syntax over table names
// that are product constants). Nothing compared the two sets, each function was individually correct, and
// the attacker read both.
//
// ═══ WHY AN ESCAPE HERE AND A WHITELIST THERE, WHICH IS THE OPPOSITE OF THIS TREE'S USUAL ANSWER ═══
//
// corpus_index.go's safeIdentifier comment states the house rule and it is a good one: "an escape is a claim
// about every input, a whitelist is a claim about the ones it admits." ⭐ THE RULE IS RIGHT AND IT DECIDES
// THIS CASE THE OTHER WAY, because the two sites differ in who chooses the input and in what a refusal costs.
//
//   - At corpus_index.go the input is a PRODUCT CONSTANT and a refusal is unreachable. A claim about the
//     ones it admits is all that is needed, so the weaker claim is the honest one.
//   - Here the input is CHOSEN BY WHOEVER ATTACKED THE MISSION, and a refusal is taken on the BOOT seam,
//     where it is not a refusal but a permanent denial of the operator's own authenticated record. A claim
//     about the ones it admits is a claim the attacker simply steps outside of, once, having read it.
//
// ⭐ SO THE ONLY ADMISSIBLE SHAPE IS A TOTAL FUNCTION: one that has an answer for EVERY Go string, so that
// there is no input to refuse and therefore no branch to be reached (gates/corpus-address/CONTRACT.md §3.1 —
// the refusal must be unreachable BY CONSTRUCTION, not by the attacker's restraint). Widening the alphabet
// to admit a hyphen would move the boundary and leave it standing, and the next attacker reads the new one.
//
// ═══ AND THE ESCAPE IS SQLITE'S OWN, NOT ONE THIS FILE INVENTED ═══
//
// sqlite addresses every identifier it permits by DOUBLING THE DELIMITER. That is not a convention this
// appliance is adopting on trust: gates/corpus-address's own fixture carries the same three lines
// (quoteIdent), which is the exam demonstrating that the capability whose absence was this finding was
// always there. Measured, not argued: `DROP INDEX "ix-p103-brick"` works, and so does `DROP INDEX
// "ix""weird"` for a name holding a literal double quote.
//
// ═══ 🚨 THE CHEAPEST FIX IS WORSE THAN THE DEFECT, AND THAT IS WHY THIS IS AN ESCAPE AND NOT A CONCATENATION
//
// modernc.org/sqlite's ExecContext EXECUTES MULTIPLE STATEMENTS. Measured by the reviewer before freezing
// the arm (REVIEW-r73 §6) and re-measured against THIS function (TestQuoteIdentifierIsNeverAStatement):
// deleting the whitelist and writing `DROP INDEX IF EXISTS "` + name + `"` with an object named
//
//	ix"; DROP TABLE corpus_chunk; --
//
// DROPPED corpus_chunk AND RETURNED err=<nil> — a remote table-drop performed by the appliance's own remedy,
// silently, while reporting itself successful. gates/corpus-address §2 P3 exists because of that
// measurement and G-ADR-b is the arm that keeps it out.
//
// ═══ WHY TRUNCATION CANNOT BREAK IT EITHER, WHICH IS THE ONE CASE AN ESCAPE HAS TO ANSWER FOR ═══
//
// The single input for which the rendered token does not survive the trip to the driver is one holding a NUL
// byte: the C string the driver hands to sqlite ends there, so the statement is cut short. ⭐ AND THE CUT IS
// SAFE BY CONSTRUCTION, which is a property of the doubling rather than of good luck: inside the rendered
// token every `"` after the opening one occurs in a PAIR except the final closer, so any proper prefix of
// the token still has an unmatched opening quote. A truncated statement is therefore always an unterminated
// identifier — a syntax error — and never a shorter statement that means something else. Measured for four
// shapes in TestQuoteIdentifierIsNeverAStatement rather than reasoned here alone.
//
// A NUL-bearing name is in any case outside the property's own words: it is not a name sqlite can put in a
// DDL statement either, so it can only be forged through writable_schema, and what happens to it is recorded
// as a named residual in REPORT-24SPILL-P34-builder §6.3 rather than left to be discovered.

import "strings"

// quoteIdentifier renders `name` as exactly ONE sqlite identifier token, whatever it holds.
//
// ⭐ IT IS TOTAL. There is no string for which it has no answer, which is the whole point: a remedy built on
// it has no name-shaped reason to refuse, so the boot seam has no name-shaped route to a permanent denial.
//
// It is deliberately NOT exported and deliberately NOT general-purpose SQL escaping. It is the answer to one
// question — how this appliance names an object somebody else created — and the only callers are the remedy
// in corpus_inventory.go and its verification.
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
