package analyst

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"brain/internal/obs"
	"brain/internal/report"
)

// ReportSection is one filled template slot, carrying its own checked Lines so a caller (the UI,
// a gate) can inspect exactly what supported — or failed to support — this section, in addition
// to the rendered Markdown.
type ReportSection struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Lines []Line `json:"lines"`
}

// ReportResult is /v1/report's whole answer: the rendered Markdown (brief item 4: "export
// Markdown with keyframes referenced by evidence ID") plus the structured sections it was built
// from, for the UI to render with live citation links.
type ReportResult struct {
	Kind         string          `json:"kind"`
	Markdown     string          `json:"markdown"`
	Sections     []ReportSection `json:"sections"`
	MatchedTerms []string        `json:"matched_terms,omitempty"`
	Truncated    bool            `json:"truncated"`
}

// Report runs report.Sections(kind) through the identical claim → check → cited-or-UNKNOWN path
// Ask uses (brief item 4), one retrieval shared by every section (a report's sections are views
// over the SAME operation, not disjoint subsets of evidence — retrieving once, deterministically,
// keeps every section looking at one consistent snapshot of the store) and one draft call per
// section. A section with no supported claim renders UNKNOWN (brief item 4) — never a blank
// template slot, which a reader could mistake for "nothing happened" rather than "nothing is
// established".
func Report(ctx context.Context, store *obs.Store, drafter Drafter, kind report.Kind, missionID string, roster, areas []string, bound RetrievalBound, now time.Time) (ReportResult, error) {
	sections, err := report.Sections(kind)
	if err != nil {
		return ReportResult{}, err
	}

	// A single, broad retrieval (empty question: no callsign/grid/area term narrows it — see
	// retrieve.go's term-matching, which only fires on a non-empty match) — every section drafts
	// against the SAME evidence set, bounded exactly as Ask's is.
	retrieved, err := Retrieve(ctx, store, "", roster, areas, bound, now)
	if err != nil {
		return ReportResult{}, err
	}

	// A report has no user-supplied question text, so its scope is always the implicit "now" case
	// — QuestionTimeScope("", now) falls straight through to [now-DefaultLookback, now], one
	// shared anchor for every section, the same "as of" instant report.Render stamps on the
	// document.
	scope := QuestionTimeScope("", now)

	// REVIEW.md Finding 3: the five sections are independent (they share one retrieval, already
	// done above, and draft/check nothing of each other's) — run them CONCURRENTLY rather than
	// one sequential chat completion per section, which alone took SITREP ~2x over its 180s
	// bound (five sections at ~65-70s each on this M5/qwen3:32b). obs.Store's own query/mu
	// locking (store.go) makes concurrent CheckClaims/EvidenceCheck lookups safe; drafter.Draft
	// is one HTTP call per goroutine against Ollama (OLLAMA_NUM_PARALLEL=4 on this machine).
	resultSections := make([]ReportSection, len(sections))
	g, gctx := errgroup.WithContext(ctx)
	for i, sec := range sections {
		g.Go(func() error {
			drafts, err := drafter.Draft(gctx, sec.Question, retrieved.ContextBlock, now)
			if err != nil {
				// A model-side failure for ONE section (a reply truncated mid-reasoning and left
				// unparseable, a slow/unreachable engine, ...) degrades to that section alone
				// reading UNKNOWN — never the whole report failing over one section's draft call,
				// the same "a report must always come back" posture G-ANA-3 already established
				// for a section with no surviving claim. The error itself is logged server-side,
				// never placed in the UNKNOWN line's own reason (parseClaims' own error message
				// quotes the model's raw, unchecked reply text — G-ANA-4 forbids that reaching
				// the API/UI even inside an error string).
				log.Printf("analyst: report: drafting section %q: %v", sec.Label, err)
				resultSections[i] = ReportSection{Field: sec.Field, Label: sec.Label,
					Lines: []Line{unknownLine("drafting failed for this section (see server log)")}}
				return nil
			}
			lines, err := CheckClaims(gctx, store, obs.InsightReportClaim, sec.Question, drafts, scope)
			if err != nil {
				return fmt.Errorf("analyst: report: checking section %q: %w", sec.Label, err)
			}
			if len(lines) == 0 {
				// G-ANA-3/brief item 4: a section with NO surviving claim is UNKNOWN, never a
				// blank slot and never silently omitted from the rendered document.
				lines = []Line{unknownLine("no claim was drafted for this section, or every drafted claim failed its evidence check")}
			}
			resultSections[i] = ReportSection{Field: sec.Field, Label: sec.Label, Lines: lines}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return ReportResult{}, err
	}

	filled := map[string]string{}
	for _, rs := range resultSections {
		filled[rs.Field] = renderSectionMarkdown(rs.Lines)
	}

	md, err := report.Render(kind, missionID, now, filled)
	if err != nil {
		return ReportResult{}, err
	}
	return ReportResult{
		Kind: string(kind), Markdown: md, Sections: resultSections,
		MatchedTerms: retrieved.MatchedTerms, Truncated: retrieved.Truncated,
	}, nil
}

// renderSectionMarkdown turns Lines (already checked — see CheckClaims) into the Markdown
// bullets report.Render substitutes into the template. It runs strictly AFTER every Line's own
// evidence check, so nothing it produces here is itself treated as evidence anywhere (G-ANA-9):
// this function's output is read by report.Render as a plain template VALUE, never fed back into
// internal/fuse.EvidenceCheck or into any cited-evidence lookup.
func renderSectionMarkdown(lines []Line) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		if l.Unknown {
			b.WriteString("- UNKNOWN")
			if l.FailedCheck != "" {
				b.WriteString(" (")
				b.WriteString(l.FailedCheck)
				b.WriteString(")")
			}
			continue
		}
		b.WriteString("- ")
		b.WriteString(l.Text)
		if len(l.CitedEvidenceIDs) > 0 {
			b.WriteString(" [")
			b.WriteString(strings.Join(l.CitedEvidenceIDs, ", "))
			b.WriteString("]")
		}
	}
	return b.String()
}
