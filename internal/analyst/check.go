package analyst

import (
	"context"
	"encoding/json"
	"fmt"

	"brain/internal/fuse"
	"brain/internal/obs"
)

// Line is what CheckClaims returns and the ONLY shape that may cross into /v1/ask, /v1/report or
// the UI (G-ANA-4) — a draft claim that passed internal/fuse.EvidenceCheck, or an UNKNOWN line
// naming the check that failed it. There is no field here for the model's raw, unchecked text:
// a caller that only ever constructs Line through CheckClaims structurally cannot leak one.
type Line struct {
	Text             string   `json:"text"`
	Class            string   `json:"class"` // obs.Class value when Unknown is false; "" otherwise
	CitedEvidenceIDs []string `json:"cited_evidence_ids,omitempty"`
	Unknown          bool     `json:"unknown"`
	FailedCheck      string   `json:"failed_check,omitempty"` // set only when Unknown
}

// CheckClaims runs internal/fuse.EvidenceCheck — docs/design/observation-and-evidence.md §4.3,
// the SAME deterministic implementation internal/fuse.Engine itself uses, not a second copy of
// it — over every drafted claim, and returns one Line per claim in the same order: a checked
// claim stays a claim (class obs.ClassMeasured, since passing checks 1-3 is exactly what the
// design doc's own class table names as measured's requirement), a claim that fails any point of
// §4.3 becomes an UNKNOWN line naming the failed check, NEVER a silently dropped claim and NEVER
// the model's raw text (G-ANA-2, G-ANA-3's "never drops its UNKNOWN lines").
//
// kind is obs.InsightAskClaim or obs.InsightReportClaim — recorded on the obs.Input EvidenceCheck
// inspects, but the claim is NEVER appended to store (these are ephemeral answers; see
// obs.InsightAskClaim's own doc comment). model/digest attribute the claim to the analyst that
// drafted it, carried for logging/BUILD-REPORT.md measurement — not written anywhere persistent.
func CheckClaims(ctx context.Context, store *obs.Store, kind obs.InsightKind, claims []DraftClaim) ([]Line, error) {
	out := make([]Line, 0, len(claims))
	for _, c := range claims {
		payload := obs.InsightPayload{
			Kind: kind, Class: obs.ClassMeasured, Text: c.Text,
			CitedEvidenceIDs: c.CitedEvidenceIDs, TWindowStart: c.TWindowStart, TWindowEnd: c.TWindowEnd,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("analyst: marshalling candidate claim: %w", err)
		}
		candidate := obs.Input{Lane: obs.LaneInsight, Door: obs.DoorFuse, Payload: raw}

		res, err := fuse.EvidenceCheck(ctx, store, candidate)
		if err != nil {
			return nil, fmt.Errorf("analyst: evidence check: %w", err)
		}
		if !res.OK {
			// G-ANA-4 / reviewer mutant A3 ("/v1/ask returns the raw draft when the check
			// fails"): Text is DELIBERATELY omitted here. c.Text is the model's unchecked draft
			// — the very thing that just failed §4.3 — and it must never reach the API or UI,
			// not even labelled as a rejected attempt. Only the fact of the failure and which
			// check named it may cross this boundary.
			out = append(out, unknownLine(res.Failed))
			continue
		}
		out = append(out, Line{
			Text: c.Text, Class: string(obs.ClassMeasured), CitedEvidenceIDs: c.CitedEvidenceIDs, Unknown: false,
		})
	}
	return out, nil
}

// unknownLine is the UNKNOWN shape for a report section/aspect the model drafted no claim for at
// all — distinct from a claim that failed its check (FailedCheck names the §4.3 point), named
// here so report.go's "a section with no supported claim says UNKNOWN" never has to construct a
// Line by hand with a different shape than CheckClaims' own failures use.
func unknownLine(reason string) Line {
	return Line{Unknown: true, FailedCheck: reason}
}
