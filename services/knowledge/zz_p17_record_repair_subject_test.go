package knowledge

// BUILDER'S OWN TESTS for 24REC-P17 — the subject of the verdict must have existed. **THEY DECIDE NOTHING**
// (`PROMPT-BUILD.md` §3): `gates/record-fault-performable-act` `G-PRF-e` is the specification and the only
// thing that counts. These exist for the standing rule — prove a check BITES on a real violation before
// trusting its green — and they reach two states the arm deliberately does not:
//
//   - the ZERO-BYTE file, which is the same defect one state over (SQLite treats a zero-length file as a
//     valid EMPTY database, so `Open` would write a whole schema into it) and which `G-PRF-e` cannot see,
//     because both its cells remove the file outright. Recorded as a HOLE in `REPORT-24REC-P17-builder.md`;
//   - the ANTI-VACUITY control that makes every refusal below mean something: on a store that IS there, the
//     act still acts.
//
// ⚠️ THE ASSERTION IN EVERY CASE IS TWO-PART — the error AND the file system. An act that refuses and mints
// its subject anyway has performed the strictly larger act it was refusing (`CONTRACT.md` §7.7).

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestP17RepairRefusesASubjectThatIsNotThereAndCreatesNothing is 24REC-P17 (P1) and (P3) together, because
// they are one property: the refusal is only worth anything if the refusing invocation left the path as it
// found it.
func TestP17RefusesASubjectThatIsNotThereAndCreatesNothing(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name  string
		at    func(t *testing.T, dir string) string // returns the path handed to the act
		wants string
	}{
		{
			// RUN A / RUN C of the row: a path that names nothing — one mistyped character, an unmounted
			// volume, a file moved aside.
			name:  "a path that names nothing",
			at:    func(t *testing.T, dir string) string { return filepath.Join(dir, "stroe.db") },
			wants: "THERE IS NO STORE AT THAT PATH",
		},
		{
			// RUN D: the store was there, the box served from it, and it is gone. Identical to the state
			// above from the act's point of view, and that is the point — this is the one that loses a
			// mission.
			name: "a store that was there and has been lost",
			at: func(t *testing.T, dir string) string {
				path := filepath.Join(dir, "store.db")
				s := mkAt(t, path)
				p15rSeed(t, s, 5)
				if err := s.Close(); err != nil {
					t.Fatalf("SETUP: %v", err)
				}
				for _, p := range []string{path, path + "-wal", path + "-shm"} {
					if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
						t.Fatalf("SETUP: losing %s: %v", p, err)
					}
				}
				return path
			},
			wants: "THERE IS NO STORE AT THAT PATH",
		},
		{
			// ⭐ THE ZERO-BYTE FILE. An existence check alone declares this one safe, and it is not: an
			// empty file IS an empty database, so the act would mint the whole schema into it and then ask
			// its own handiwork whether it attested. A write that never landed reaches it with no actor.
			name: "an EMPTY file where the store should be",
			at: func(t *testing.T, dir string) string {
				path := filepath.Join(dir, "store.db")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("SETUP: %v", err)
				}
				if err := f.Close(); err != nil {
					t.Fatalf("SETUP: %v", err)
				}
				return path
			},
			wants: "EMPTY",
		},
		{
			name: "a DIRECTORY where the store should be",
			at: func(t *testing.T, dir string) string {
				path := filepath.Join(dir, "store.db")
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatalf("SETUP: %v", err)
				}
				return path
			},
			wants: "DIRECTORY",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := tc.at(t, dir)
			before := whatIsAtP17(t, path)

			out, err := RepairRecordAnchor(ctx, path)
			if err == nil {
				t.Fatalf("THE ACT REPORTED SUCCESS over %s: %q. 24REC-P17: an act that can create the "+
					"artefact it adjudicates cannot report on it.", tc.name, out.Note)
			}
			if !errors.Is(err, ErrRecordAnchorNotRepairable) {
				t.Fatalf("the refusal does not carry ErrRecordAnchorNotRepairable, so cmd/scd cannot tell a "+
					"decline from a failure to run: %v", err)
			}
			if out.Acted {
				t.Fatalf("the act refused AND says it wrote: %v", out)
			}
			if !containsP17(err.Error(), tc.wants) {
				t.Fatalf("the refusal does not say which state it met (wanted %q): %v", tc.wants, err)
			}

			// (P3) AND THE FILE SYSTEM IS AS IT WAS. A refusal that first creates its own subject has
			// performed the strictly larger act it is refusing.
			if after := whatIsAtP17(t, path); after != before {
				t.Fatalf("THE REFUSAL CHANGED THE PATH IT REFUSED: %q was %s and is now %s. 24REC-P17 (P3): "+
					"a guard placed below the branch that performs the act it forbids is not a guard.",
					path, before, after)
			}
			// AND NOTHING ELSE WAS DROPPED BESIDE IT EITHER — the sidecars a real open would leave.
			for _, sidecar := range []string{path + "-wal", path + "-shm"} {
				if _, serr := os.Stat(sidecar); serr == nil {
					t.Fatalf("the refusal left %q behind, so this invocation opened the store it declined "+
						"to adjudicate.", sidecar)
				}
			}
			t.Logf("refused, and touched nothing: %v", err)
		})
	}
}

// TestP17TheRefusalIsNotUnconditional is the ANTI-VACUITY CONTROL, and it is the whole reason the four
// refusals above mean anything: `CONTRACT.md` §8.11 records that a builder who made this act refuse EVERY
// path would satisfy `G-PRF-e`'s two cells, and that what stops it is the arms which require the act to WORK.
// This is that requirement, here, next to the guard it constrains.
func TestP17TheRefusalIsNotUnconditional(t *testing.T) {
	ctx := context.Background()
	path := p15rBox(t, 5, p15rBreakCountCell)

	out, err := RepairRecordAnchor(ctx, path)
	if err != nil {
		t.Fatalf("THE EXISTENCE GUARD REFUSED THE STATE THE ACT EXISTS FOR — a store that is there, in the "+
			"third state. The refusal must DISCRIMINATE, or it is a brick with a sentence in front of it: %v", err)
	}
	if !out.Acted {
		t.Fatalf("the act did not write on the state it exists for: %s", out.Note)
	}

	// AND THE SECOND RUN — the act is printed on both channels and an operator runs it twice — still finds
	// nothing to do rather than tripping the new guard.
	again, aerr := RepairRecordAnchor(ctx, path)
	if aerr != nil {
		t.Fatalf("the second run over a record that now attests must not fail: %v", aerr)
	}
	if again.Acted {
		t.Fatalf("the second run WROTE: %s", again.Note)
	}

	// ⭐ AND ITS VERDICT IS ABOUT THE FILE (24REC-P17 P2). The sentence an operator reads must not assert
	// anything about an appliance this invocation never linked to this path — the act was handed a path and
	// adjudicated what was at it.
	if !containsP17(again.Note, path) {
		t.Fatalf("the nothing-to-do verdict does not name the file it is about: %s", again.Note)
	}
	if !containsP17(again.Note, "A VERDICT ABOUT THAT FILE AND NOTHING MORE") {
		t.Fatalf("the nothing-to-do verdict does not bound itself to the file it adjudicated, so it reads as "+
			"a verdict about the operator's box (24REC-P17 P2): %s", again.Note)
	}
	t.Logf("acted, then found nothing to do, and said what it was about: %s", again.Note)
}

func whatIsAtP17(t *testing.T, path string) string {
	t.Helper()
	fi, err := os.Stat(path)
	switch {
	case os.IsNotExist(err):
		return "nothing"
	case err != nil:
		t.Fatalf("stat %q: %v", path, err)
		return ""
	case fi.IsDir():
		return "a directory"
	default:
		return "a file of " + strconv.FormatInt(fi.Size(), 10) + " byte(s)"
	}
}

func containsP17(hay, needle string) bool { return strings.Contains(hay, needle) }
