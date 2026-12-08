//go:build gate

package inference

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// gates/provision-loadout-containment (G-PLC-g) -- D-118 (ops/conductor/DECISIONS-LOG.md, RULED
// 2026-11-20, delegated). Today nothing observes the Go-side validateTag against the same
// expected-decision table the shell gate (gates/provision-loadout-containment/g_plc_test.go,
// TestGPLCc_ParityWithGoSideRefusalBoundary) asserts scripts/provision-loadout.sh against -- so a
// future change to validateTag could silently diverge from the shell copy while every existing gate
// stays green. This file is the Go-side half of that seam.
//
// REVIEWER-AUTHORED EXAM, not product code, despite living in this product package: D-118 rejected
// exporting validateTag purely to let an external test call it (Option 2, "widens a production API
// surface for a test and still cannot run Go inside the shell path"), so the only route to the
// unexported seam is an in-package test file. CLAUDE.md's "never write to gates/" names the
// directory the reviewer owns; it does not relax the reviewer's authority to author an in-package
// gate test where reaching the seam requires one -- the same exception cmd/scd's own *_gate_test.go
// files already use for unexported product-package functions. No production code in this file.
//
// Both this test and TestGPLCc read the SAME shared table --
// gates/provision-loadout-containment/testdata/tag_decisions.json -- so a tag added to either side's
// coverage is automatically asserted on the other; neither side carries its own hand-copy of the
// other's expected decision. See CONTRACT.md §6 for the full property.
//
// Owed mutant: gates/provision-loadout-containment/mutants/g-plc-g-widen-validatetag-slash-check.sh
// narrows validateTag's segment guard from `strings.ContainsAny(seg, "/\\")` to backslash-only,
// mirroring the shell's own historical defect (24SEC-11(a)) -- this test must go RED on
// "model:sub/latest" and "reg.example.com:5000/library/model:latest", both of which the shared table
// marks expectRefuse=true on account of an embedded forward slash alone.
func TestValidateTagMatchesSharedDecisionTable(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	// services/inference -> repo root is two levels up, same convention
	// gates/provision-loadout-containment/g_plc_test.go's repoRoot helper uses.
	tablePath := filepath.Join(wd, "..", "..", "gates", "provision-loadout-containment", "testdata", "tag_decisions.json")
	raw, err := os.ReadFile(tablePath)
	if err != nil {
		t.Fatalf("TestValidateTagMatchesSharedDecisionTable: reading shared decision table %s: %v", tablePath, err)
	}
	var cases []struct {
		Tag          string `json:"tag"`
		ExpectRefuse bool   `json:"expectRefuse"`
		Note         string `json:"note"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("TestValidateTagMatchesSharedDecisionTable: parsing %s: %v", tablePath, err)
	}
	if len(cases) == 0 {
		t.Fatalf("TestValidateTagMatchesSharedDecisionTable: %s is empty -- nothing to assert", tablePath)
	}

	for _, c := range cases {
		c := c
		t.Run(c.Tag, func(t *testing.T) {
			gotRefuse := validateTag(c.Tag) != nil
			if gotRefuse != c.ExpectRefuse {
				t.Fatalf("validateTag(%q) refuse=%v, shared table (%s) says expectRefuse=%v (%s) -- "+
					"the Go-side decision and the table it shares with the shell gate disagree.",
					c.Tag, gotRefuse, tablePath, c.ExpectRefuse, c.Note)
			}
		})
	}
}
