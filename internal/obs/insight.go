package obs

import (
	"fmt"
	"time"
)

// InsightKind is the closed set of claims internal/fuse derives (phase-5 brief, Part B).
type InsightKind string

const (
	InsightFusedContact        InsightKind = "fused_contact"
	InsightNewContact          InsightKind = "new_contact"
	InsightAreaEntry           InsightKind = "area_entry"
	InsightCASEVAC             InsightKind = "casevac"
	InsightNetSilent           InsightKind = "net_silent"
	InsightFeedStale           InsightKind = "feed_stale"
	InsightKeyframeDescription InsightKind = "keyframe_description"

	// InsightAskClaim and InsightReportClaim are phase-6 additions: a structured claim the analyst
	// (internal/analyst) drafted in answer to a question (/v1/ask) or for one section of a report
	// (/v1/report). Unlike every kind above, these are NEVER appended to the store — an Ask or
	// Report answer is ephemeral, re-derived per request from observations and insights already
	// there, so they are deliberately absent from validInsightKinds (schema.go): a caller that
	// tried to Append one would be refused as "unknown kind", the honest behaviour for a payload
	// shape this store never persists. The two kinds exist only so internal/fuse.EvidenceCheck
	// (which inspects the payload, never the store's schema) can run over them exactly as it runs
	// over a fused/rule claim — one §4.3 implementation, not a second copy of it for the analyst.
	InsightAskClaim    InsightKind = "ask_claim"
	InsightReportClaim InsightKind = "report_claim"
)

// Class is the provenance class an insight carries (docs/00-PRODUCT.md §3). Defined here, not
// borrowed from api/envelope.Class, because internal/obs is brain's own domain package and does
// not depend on the inherited core (docs/01-ARCHITECTURE.md §1's seam rule) — the four values are
// spelled identically on purpose, so the two never drift apart in meaning, only in package.
type Class string

const (
	ClassMeasured   Class = "measured"
	ClassInferred   Class = "inferred"
	ClassComputed   Class = "computed"
	ClassUngrounded Class = "ungrounded"
)

// Join is the design doc §4.3 point 4 shape: a fused claim that crosses lanes names its join —
// distance in metres and time gap in seconds, both COMPUTED from the cited observations'
// positions and times, never generated text.
type Join struct {
	DistanceM float64 `json:"distance_m"`
	TimeGapS  float64 `json:"time_gap_s"`
}

// InsightPayload is the §3 "insight" lane payload (phase-5 extension to the design doc). Text is
// the claim's human-readable sentence; CitedEvidenceIDs is every evidence ID the claim rests on
// (§4.3 point 1); TWindowStart/TWindowEnd is the claim's own declared time window, which must
// contain every cited observation's t_source (§4.3 point 2, internal/fuse.EvidenceCheck).
type InsightPayload struct {
	Kind             InsightKind `json:"kind"`
	Class            Class       `json:"class"`
	Text             string      `json:"text"`
	CitedEvidenceIDs []string    `json:"cited_evidence_ids"`
	TWindowStart     time.Time   `json:"t_window_start"`
	TWindowEnd       time.Time   `json:"t_window_end"`

	// Join is set only for a cross-lane fused claim (§4.3 point 4); nil for a rule firing or a VLM
	// description, neither of which names a join.
	Join *Join `json:"join,omitempty"`

	// RuleID names the deterministic rule that fired (InsightNewContact/AreaEntry/CASEVAC/
	// NetSilent/FeedStale); "" for a fused contact or a VLM description.
	RuleID string `json:"rule_id,omitempty"`

	// ModelName/WeightsDigest attribute a VLM description (InsightKeyframeDescription) to the
	// model and pinned digest that produced it (docs/00 §3: "every line names its producer").
	// Both "" for a fused claim or a rule firing, neither of which a model produced.
	ModelName     string `json:"model_name,omitempty"`
	WeightsDigest string `json:"weights_digest,omitempty"`
	// KeyframeEvidenceID is the track evidence ID whose stored keyframe the VLM described —
	// always also present in CitedEvidenceIDs; named separately so a renderer can fetch the image
	// directly without re-parsing the citation list.
	KeyframeEvidenceID string `json:"keyframe_evidence_id,omitempty"`
}

// insightKey is one insight's own identity string, folded into every evidence ID kind below —
// deterministic from the claim's own content (which evidence it joins, which rule, which
// keyframe) so re-running fusion over the same store mints the identical ID rather than a new row
// per run (mirrors EvidenceIDForTrack's "minted once" stability rule).

// EvidenceIDForFused derives the design doc §4.1 "fused" evidence ID (phase-5 addendum): a
// cross-lane join, keyed by the sorted, joined cited evidence IDs so the same set of underlying
// facts always derives the identical fused ID regardless of iteration order.
func EvidenceIDForFused(key string, tReceipt time.Time) string {
	return fmt.Sprintf("ev:fused:%s@%s", key, tReceipt.UTC().Format("2006-01-02T15:04:05.000Z"))
}

// EvidenceIDForRule derives the design doc §4.1 "rule" evidence ID (already named in the table:
// "<rule_id>@<t_receipt>" -> "the firing and its inputs").
func EvidenceIDForRule(ruleID string, tReceipt time.Time) string {
	return fmt.Sprintf("ev:rule:%s@%s", ruleID, tReceipt.UTC().Format("2006-01-02T15:04:05.000Z"))
}

// EvidenceIDForVLM derives the design doc §4.1 "vlm" evidence ID (phase-5 addendum): a keyframe
// description, keyed by the keyframe's OWN track evidence ID plus the model tag that described
// it, so the same keyframe described twice by two different models yields two distinct insights,
// never a silent overwrite.
func EvidenceIDForVLM(keyframeEvID, modelName string, tReceipt time.Time) string {
	return fmt.Sprintf("ev:vlm:%s/%s@%s", keyframeEvID, modelName, tReceipt.UTC().Format("2006-01-02T15:04:05.000Z"))
}
