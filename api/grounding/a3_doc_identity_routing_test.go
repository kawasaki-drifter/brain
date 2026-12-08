package grounding

import "testing"

// A3 (ops/CAMPAIGN-2026-09-10.md, ticket #7) unit acceptance: QuestionMatchesAnyDocIdentity is the
// decision function cmd/scd's cross-store routing gate calls directly. Real appliance identity set
// throughout (scripts/build-self-knowledge.sh's own 10-file list) so these tests exercise the SAME
// shape production actually gates on, not a simplified stand-in.

var applianceDocIDs = []string{
	"00-PRODUCT.md", "01-ARCHITECTURE.md", "02-DELIVERABLES.md", "03-METHOD.md",
	"04-ANTIPATTERNS.md", "05-REPO.md", "06-AUDIT.md", "07-APP-API.md",
	"08-MODEL-BOUNDARY.md", "README.md",
}

func TestQuestionMatchesAnyDocIdentity_NamedDoc_Matches(t *testing.T) {
	question := "What does the architecture doc say about the entail runner?"
	if !QuestionMatchesAnyDocIdentity(question, applianceDocIDs) {
		t.Fatalf("a question naming %q's own identity token (architecture) must match", "01-ARCHITECTURE.md")
	}
}

func TestQuestionMatchesAnyDocIdentity_FilenameVerbatim_Matches(t *testing.T) {
	question := "summarise 07-APP-API.md for me"
	if !QuestionMatchesAnyDocIdentity(question, applianceDocIDs) {
		t.Fatal("a question naming the doc's own filename verbatim must match")
	}
}

// TestQuestionMatchesAnyDocIdentity_ContextlessFollowUp_NoMatch is A3's pinned negative control #1
// (ticket #6/#7's own measured leak, ops/DEPLOY-WINDOW-RECORD-2026-09-10.md): a contextless follow-up
// naming no document at all must leave the appliance store off.
func TestQuestionMatchesAnyDocIdentity_ContextlessFollowUp_NoMatch(t *testing.T) {
	question := "expand on the answer"
	if QuestionMatchesAnyDocIdentity(question, applianceDocIDs) {
		t.Fatal("a contextless follow-up naming no document must not match any appliance identity")
	}
}

// TestQuestionMatchesAnyDocIdentity_MissionDocNamed_NoMatch is A3's pinned negative control #2 (docket
// #7/ticket #8's own dogfood case): a question naming an exact MISSION doc must not match the
// APPLIANCE'S OWN identity set — the two stores' identities must not bleed into each other.
func TestQuestionMatchesAnyDocIdentity_MissionDocNamed_NoMatch(t *testing.T) {
	question := "summarise the ministerial foreword in ncsc_annual-review_2022"
	if QuestionMatchesAnyDocIdentity(question, applianceDocIDs) {
		t.Fatal("a question naming a MISSION document must not match the appliance's own identity set")
	}
}

// TestQuestionMatchesAnyDocIdentity_SharedExtensionAlone_NoMatch proves the universal-token drop: every
// one of the appliance's 10 files shares the "md" extension, so an ordinary question using that bare
// word must not, by itself, turn the appliance store on.
func TestQuestionMatchesAnyDocIdentity_SharedExtensionAlone_NoMatch(t *testing.T) {
	question := "what does the abbreviation md stand for"
	if QuestionMatchesAnyDocIdentity(question, applianceDocIDs) {
		t.Fatal("a token shared by every given docID (the 'md' extension) must not, alone, trigger a match")
	}
}

func TestQuestionMatchesAnyDocIdentity_NoDocIDs_NeverMatches(t *testing.T) {
	if QuestionMatchesAnyDocIdentity("what does 01-ARCHITECTURE.md say", nil) {
		t.Fatal("an empty docID list (e.g. no self-knowledge store, or a failed identity query) must never match")
	}
}

// TestQuestionMatchesAnyDocIdentity_SingleDocID_UniversalRuleDoesNotOverStrip guards the len(docIDs)==1
// edge case: with only one candidate, EVERY one of its own tokens is trivially "shared by all docIDs"
// under a naive count — the universal-token rule must not degenerate to stripping everything in that case.
func TestQuestionMatchesAnyDocIdentity_SingleDocID_UniversalRuleDoesNotOverStrip(t *testing.T) {
	if !QuestionMatchesAnyDocIdentity("what does the architecture doc say", []string{"01-ARCHITECTURE.md"}) {
		t.Fatal("with a single docID, its own identity tokens must still be usable for matching")
	}
}
