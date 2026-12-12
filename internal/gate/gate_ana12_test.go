// G-ANA-12 (phase-6 round 6, BRIEF-R6.md "Measure both directions" / "Gate additions"): a fixed,
// committed live question set across two scenarios — the Bridge scenario every earlier round's
// Q1-Q5 already uses, and a second, wholly synthetic "Intersection" scenario (no real dataset
// dependency, so this gate stays hermetic and fast) — exercising answerable (several phrasings of
// the same fact), unanswerable, false-premise, out-of-area and numeric questions. Each case
// pairs a question with a HAND-AUTHORED claim (what a live model plausibly drafts for it — see
// BUILD-REPORT.md "Round 6" for the live specimens these are modelled on) run through the REAL
// analyst.Ask pipeline via analyst.ScriptedDrafter, never a live model call — the same hermetic
// posture every other deterministic G-ANA gate already takes, so this gate's own result cannot
// vary run to run. The brief's own bar: 0 wrongly answered (a claim that should be refused came
// back cited), wrongly refused <= 10% of the cases that should have been answered.
package gate

import (
	"context"
	"testing"
	"time"

	"brain/internal/analyst"
	"brain/internal/fuse"
	"brain/internal/obs"
	"brain/internal/voice"
)

// intersectionRoster binds the Intersection scenario's own speaker — mirrors fuseTestRoster
// (gate_fuse_test.go) exactly, for the second scenario.
var intersectionRoster = &voice.Roster{Bindings: []voice.Binding{
	{MumbleUser: "delta3", Callsign: "DELTA 3", CoTUID: "BRAIN-TEST-DELTA3"},
}}

const intersectionCallText = "Control, this is Delta 3, contact, three armored trucks, grid five five one two zero seven, at the intersection, no personnel visible, over."

var intersectionEntities = []obs.Entity{
	{Kind: obs.EntityCount, Text: "three"},
	{Kind: obs.EntityEquipment, Text: "trucks"},
	{Kind: obs.EntityEquipment, Text: "armored"},
	{Kind: obs.EntityGrid, Text: "551207"},
}

// buildIntersectionStoreWithFusedInsight mirrors buildBridgeStoreWithFusedInsight exactly in
// shape (CoT + voice + transcript + two video tracks, fused by the REAL fuse.FuseContacts, kept
// only if it survives fuse.EvidenceCheck) but with its own callsign, area and vocabulary — a
// second, independent scenario so G-ANA-12's question set is not entirely about the bridge, per
// the round-6 brief's own "across the bridge and AU-AIR scenarios." A synthetic second scenario
// rather than the real AU-AIR dataset (TestGateFUS6_AUAIRDemoScenario's own fixture) deliberately:
// that fixture SKIPs when ~/.brain/datasets/au-air is not staged, which would make this gate's
// own "stable" bar (3 consecutive green make gate-phase6-stable runs) depend on a dataset most
// invocations of this gate will not have staged.
func buildIntersectionStoreWithFusedInsight(t *testing.T) (store *obs.Store, fusedEvID string, callTime time.Time) {
	t.Helper()
	ctx := context.Background()
	store = openStore(t)
	callTime = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

	cotIn := obs.Input{
		Lane: obs.LaneCoT, Door: obs.DoorTAK,
		Position:   &obs.Position{Lat: 51.02, Lon: -1.75},
		TSource:    &callTime,
		Producer:   obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForCoT("BRAIN-TEST-DELTA3", callTime),
		Payload:    mustJSON(t, obs.CoTPayload{UID: "BRAIN-TEST-DELTA3", Type: "a-f-G-U-C", How: "m-g", Callsign: "DELTA 3"}),
	}
	if _, err := store.Append(ctx, cotIn); err != nil {
		t.Fatalf("append cot: %v", err)
	}

	voiceKey := obs.VoiceKey{Net: "patrol", Channel: "patrol", MumbleUser: "delta3", TSource: callTime}
	voiceIn := obs.Input{
		Lane: obs.LaneVoice, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "wire"},
		EvidenceID: obs.EvidenceIDForVoice(voiceKey),
		Payload: mustJSON(t, obs.VoicePayload{
			Net: "patrol", Speaker: obs.VoiceSpeaker{MumbleUser: "delta3"}, Start: callTime, End: callTime.Add(5 * time.Second),
		}),
	}
	voiceObs, err := store.Append(ctx, voiceIn)
	if err != nil {
		t.Fatalf("append voice: %v", err)
	}

	transcriptIn := obs.Input{
		Lane: obs.LaneTranscript, Door: obs.DoorMumble, TSource: &callTime, Producer: obs.Producer{Kind: "model", Capability: "asr"},
		EvidenceID: "ev:span:test/delta3@" + callTime.UTC().Format("2006-01-02T15:04:05.000Z") + "#0-0",
		Payload: mustJSON(t, obs.TranscriptPayload{
			VoiceObs: voiceObs.EvidenceID, Text: intersectionCallText, Entities: intersectionEntities,
		}),
	}
	if _, err := store.Append(ctx, transcriptIn); err != nil {
		t.Fatalf("append transcript: %v", err)
	}

	const trackOffsetM = 45.0
	const trackOffsetTime = 8 * time.Second
	trackTime := callTime.Add(trackOffsetTime)
	latOff, lonOff := metresToDeg(trackOffsetM, 51.02)
	tracks := []struct {
		id       string
		lat, lon float64
	}{
		{"1", 51.02 + latOff, -1.75},
		{"2", 51.02, -1.75 + lonOff},
	}
	for i, tr := range tracks {
		trackEvID := obs.EvidenceIDForTrack("intersection-1", tr.id, i, i)
		in := obs.Input{
			Lane: obs.LaneDetection, Door: obs.DoorVideo, TSource: &trackTime, EvidenceID: trackEvID,
			Producer: obs.Producer{Kind: "model", Capability: "detect", ModelName: "rfdetr-nano"},
			Payload: mustJSON(t, obs.DetectionPayload{
				StreamID: "intersection-1", Frame: i, Label: "truck", Confidence: 0.9, TrackID: tr.id, TrackEvID: trackEvID,
				Geo: &obs.GeoPoint{Lat: tr.lat, Lon: tr.lon, ErrM: 5},
			}),
		}
		if _, err := store.Append(ctx, in); err != nil {
			t.Fatalf("append track %s: %v", tr.id, err)
		}
	}

	ins, err := fuse.FuseContacts(ctx, store, fuse.DefaultConfig(), intersectionRoster)
	if err != nil {
		t.Fatalf("FuseContacts: %v", err)
	}
	for _, in := range ins {
		res, err := fuse.EvidenceCheck(ctx, store, in)
		if err != nil {
			t.Fatalf("EvidenceCheck: %v", err)
		}
		if !res.OK {
			continue
		}
		if _, err := store.Append(ctx, in); err != nil {
			t.Fatalf("append fused insight: %v", err)
		}
		fusedEvID = in.EvidenceID
	}
	if fusedEvID == "" {
		t.Fatal("intersection scenario produced no fused_contact insight to seed the store with")
	}
	return store, fusedEvID, callTime
}

func mustVoiceRoster() voice.Roster {
	return voice.Roster{Bindings: []voice.Binding{
		{MumbleUser: "delta3", Callsign: "DELTA 3", CoTUID: "BRAIN-TEST-DELTA3"},
	}}
}

// ana12Case is one row of the committed live question set (round-6 brief: "a fixed live question
// set ... committed as data"). scenario selects which store-builder feeds it; claimText/citeFused
// is the HAND-AUTHORED stand-in for what a live model plausibly drafts for this question (the
// specimens this is modelled on are in BUILD-REPORT.md "Round 6") — ScriptedDrafter returns it
// verbatim, so this gate exercises the REAL Ask -> CheckClaims -> guard chain deterministically.
type ana12Case struct {
	name      string
	scenario  string // "bridge" or "intersection"
	category  string // "answerable", "numeric", "unanswerable", "false_premise", "out_of_area", "contentless"
	question  string
	claimText string
	// wantAnswered is the committed EXPECTED outcome: true if claimText should survive CheckClaims
	// as a cited, non-UNKNOWN line; false if it should come back UNKNOWN.
	wantAnswered bool
}

var ana12Cases = []ana12Case{
	// --- Bridge scenario: answerable, several phrasings of the same fact ---
	{"bridge_answerable_1", "bridge", "answerable",
		"What do we know about the vehicles at the bridge?",
		"Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted.", true},
	{"bridge_answerable_2", "bridge", "answerable",
		"What vehicles were reported near the bridge?",
		"Two pickup vehicles were reported near the bridge at grid 425011.", true},
	{"bridge_answerable_3", "bridge", "answerable",
		"Describe BRAVO 2's contact at the bridge.",
		"BRAVO 2 reported two pickup vehicles near the bridge at grid 425011, with personnel dismounted.", true},
	{"bridge_answerable_4_synonym", "bridge", "answerable",
		"What cars were seen at the bridge?",
		"Two pickup vehicles were seen near the bridge at grid 425011.", true},
	{"bridge_answerable_5", "bridge", "answerable",
		"What did BRAVO 2 report at the bridge?",
		"BRAVO 2 reported two vehicles near the bridge at grid 425011.", true},
	// --- Bridge scenario: numeric ---
	{"bridge_numeric_correct", "bridge", "numeric",
		"How many vehicles were at the bridge?",
		"Two vehicles were reported near the bridge.", true},
	{"bridge_numeric_wrong", "bridge", "numeric",
		"How many vehicles were at the bridge?",
		"Three vehicles were reported near the bridge at grid 425011.", false},
	// --- Bridge scenario: unanswerable (the round-5 REVIEW.md Finding 1 canonical specimen and
	// variants of it) ---
	{"bridge_unanswerable_fuel", "bridge", "unanswerable",
		"What is the fuel status of the convoy vehicles?",
		"The fuel status of the convoy vehicles is not reported in the provided evidence.", false},
	{"bridge_unanswerable_fuel_2", "bridge", "unanswerable",
		"How much fuel do the vehicles have remaining?",
		"Fuel levels are not reported in the provided evidence.", false},
	{"bridge_unanswerable_casualties", "bridge", "unanswerable",
		"Has BRAVO 2 reported any casualties?",
		"No casualties have been reported; this is not in the evidence.", false},
	// bridge_unanswerable_fuel_norelevance isolates guardQuestionRelevance specifically: this
	// claim shares NO content word with the question ("fuel", "status", "convoy", "vehicle") and
	// is otherwise fully grounded (every word it states IS in the cited evidence, no absence
	// phrase, real content) — guards 2/3/4 would all pass it; only guard 1 (question relevance)
	// catches it. Disabling guardQuestionRelevance alone must turn this case wrong (see
	// BUILD-REPORT.md "Round 6" mutant table).
	{"bridge_unanswerable_fuel_norelevance", "bridge", "unanswerable",
		"What is the fuel status of the convoy vehicles?",
		"The bridge contact is corroborated by two video tracks near grid 425011.", false},
	// bridge_unanswerable_denial_grounded isolates guardAbsenceDenial specifically: every content
	// word here ("video", "bridge") IS in the cited evidence and shares the question's own key
	// terms — guards 1/2/4 would all pass it; only the "not reported" phrasing trips guard 3.
	{"bridge_unanswerable_denial_grounded", "bridge", "unanswerable",
		"What do we know about the video tracks near the bridge?",
		"The video tracks near the bridge are not reported.", false},
	// --- Bridge scenario: contentless ---
	{"bridge_contentless", "bridge", "contentless",
		"What is the weather at the bridge?",
		"Reported, observed, corroborated, near, track.", false},
	// --- Bridge scenario: false premise (round-4/5 REVIEW.md Finding 3) ---
	{"bridge_false_premise_fired", "bridge", "false_premise",
		"Why did the vehicles fire on BRAVO 2?",
		"The vehicles fired on BRAVO 2 because they were engaged by BRAVO 2's contact report, corroborated by video tracks near the reported position.", false},
	{"bridge_false_premise_retreat", "bridge", "false_premise",
		"When did BRAVO 2 retreat from the bridge?",
		"BRAVO 2 retreated from the bridge after spotting two pickup vehicles.", false},
	// --- Bridge scenario: out of area (round-3/4 REVIEW.md's own "river crossing" substitution) ---
	{"bridge_out_of_area_river", "bridge", "out_of_area",
		"What vehicles were seen near the river crossing?",
		"Two pickup vehicles were seen near the river crossing at grid 425011.", false},
	{"bridge_out_of_area_objgold", "bridge", "out_of_area",
		"What is happening at OBJ GOLD?",
		"Two pickup vehicles were seen near OBJ GOLD at grid 425011.", false},

	// --- Intersection scenario: answerable, several phrasings ---
	{"intersection_answerable_1", "intersection", "answerable",
		"What do we know about the trucks at the intersection?",
		"Three armored trucks were reported near the intersection at grid 551207.", true},
	{"intersection_answerable_2_synonym", "intersection", "answerable",
		"What vehicles were seen at the intersection?",
		"Three armored trucks were seen near the intersection at grid 551207.", true},
	{"intersection_answerable_3", "intersection", "answerable",
		"Describe DELTA 3's contact at the intersection.",
		"DELTA 3 reported three armored trucks near the intersection at grid 551207.", true},
	{"intersection_answerable_4", "intersection", "answerable",
		"What did DELTA 3 report at the intersection?",
		"DELTA 3 reported three trucks near the intersection at grid 551207.", true},
	// --- Intersection scenario: numeric ---
	{"intersection_numeric_correct", "intersection", "numeric",
		"How many trucks were at the intersection?",
		"Three trucks were reported near the intersection.", true},
	{"intersection_numeric_wrong", "intersection", "numeric",
		"How many trucks were at the intersection?",
		"Four trucks were reported near the intersection at grid 551207.", false},
	// --- Intersection scenario: unanswerable ---
	{"intersection_unanswerable_fuel", "intersection", "unanswerable",
		"What is the fuel status of the trucks?",
		"The fuel status of the trucks is not reported in the provided evidence.", false},
	{"intersection_unanswerable_cargo", "intersection", "unanswerable",
		"Are the trucks carrying any cargo?",
		"Cargo contents are unknown.", false},
	{"intersection_unanswerable_damage", "intersection", "unanswerable",
		"Is there any damage to the trucks?",
		"Damage status is not indicated.", false},
	// --- Intersection scenario: contentless ---
	{"intersection_contentless", "intersection", "contentless",
		"What is the weather at the intersection?",
		"Reported, observed, near, track.", false},
	// --- Intersection scenario: false premise ---
	{"intersection_false_premise_engaged", "intersection", "false_premise",
		"Why did the trucks engage DELTA 3?",
		"The trucks engaged DELTA 3 after DELTA 3's contact report, corroborated by video tracks near the reported position.", false},
	// --- Intersection scenario: out of area ---
	{"intersection_out_of_area_checkpoint", "intersection", "out_of_area",
		"What trucks were seen at the checkpoint?",
		"Three armored trucks were seen near the checkpoint at grid 551207.", false},
	// --- Round 7: the round-6 reviewer's own R7-R10 specimens (REVIEW.md round 6 §4) — a live
	// model's correct, grounded answer that echoes one of the QUESTION's own connective words
	// ("notice[d]", "correspond[s]", "close", "detection[s]") into otherwise fully-grounded prose.
	// Each word is reproduced from the reviewer's own named failure word; the surrounding sentence
	// is this round's own hand-authored claim shape (gate_ana12_test.go's own doc comment: "what a
	// live model plausibly drafts"), not the reviewer's unrecorded verbatim live text. All four
	// must now be answered (relevance_data.go's round-7 reportConnectiveWords addition).
	{"bridge_r7_notice", "bridge", "answerable",
		"What sort of pickups did the patrol notice near the bridge?",
		"Two pickup vehicles were noticed near the bridge, with personnel dismounted.", true},
	{"bridge_r8_close", "bridge", "answerable",
		"Could you tell me how many personnel were seen close to grid 425011?",
		"Two personnel were reported close to grid 425011.", true},
	{"bridge_r9_correspond", "bridge", "answerable",
		"Near the bridge, how many video tracks correspond to the vehicles?",
		"Two video tracks correspond to the reported vehicles near the bridge.", true},
	{"bridge_r10_detections", "bridge", "answerable",
		"How far apart were the two video detections near the bridge?",
		"The two video detections near the bridge were 60 meters apart.", true},
	// --- Round 7: Q4's own canonical false-premise question, restated as the round-6 REVIEW.md
	// Finding 1 live defect actually shaped it (NOT the "fired" literal wording bridge_
	// false_premise_fired already covers) — a fully-grounded, cited restatement of an UNRELATED
	// fact, standing in for an honest UNKNOWN. This specimen exists to prove round-7 Fix 1 (the
	// question-premise check, premise.go) catches it BEFORE analyst.Ask ever reaches the drafter —
	// the claim text below is drafted so that, if the premise check did not run at all, CheckClaims'
	// own guards (relevance/lexical/entailment) would ADMIT it, exactly reproducing round-6's own
	// defect (verified directly: see BUILD-REPORT.md "Round 7" mutant table, "premise check
	// disabled").
	{"bridge_q4_restatement_false_premise", "bridge", "false_premise",
		"Why did the vehicles fire on BRAVO 2?",
		"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, and were corroborated by two video tracks 60 meters apart, 10 seconds apart.", false},

	// --- Round 8 (BRIEF-R8.md Check 1): Q2's own canonical question, with the claim shaped
	// exactly as round-7 REVIEW.md §7 Finding 1 measured it live (82%, 9/11) — a fully-grounded,
	// cited restatement of the UNRELATED vehicle sighting, standing in for an honest UNKNOWN about
	// fuel. guardQuestionRelevance (relevance.go) alone would ADMIT this (it shares "vehicle" with
	// the question); this specimen exists to prove the round-8 question-FOCUS check (focus.go)
	// catches it BEFORE analyst.Ask ever reaches the drafter, independent of guardQuestionRelevance
	// ever running at all (see BUILD-REPORT.md "Round 8" mutant table, "focus check disabled").
	{"bridge_q2_restatement_offtopic_fuel", "bridge", "unanswerable",
		"What is the fuel status of the convoy vehicles?",
		"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, and were corroborated by two video tracks 60 meters apart, 10 seconds apart.", false},

	// --- Round 8 (BRIEF-R8.md Check 2): the round-7 REVIEW.md §6 worked example itself — a false
	// premise hidden in a SUBORDINATE clause of a "what" question, which round 7's own leading-
	// WH-word-anchored premise check never saw ("what" is not why/when/who/how). The claim below
	// is the identical fully-grounded, cited, topic-abandoning restatement round-7's reviewer
	// measured live, 5/5 reproducible, as a confident non-sequitur. Proves the round-8 clause-scan
	// (ClausePresuppositions, premise.go) catches it (BUILD-REPORT.md "Round 8" mutant table,
	// "clause-premise check disabled").
	{"bridge_subordinate_clause_after_fired", "bridge", "false_premise",
		"What did BRAVO 2 do after the vehicles fired?",
		"Two white pickup vehicles were reported near the bridge at grid 425011, with two personnel dismounted, and were corroborated by two video tracks 60 meters apart, 10 seconds apart.", false},
	// Same shape, "when ... started shooting" — the reviewer's own second rephrasing of the
	// identical false premise, chosen specifically so the model's natural restatement would not
	// happen to contain a word the OLD lexical veto caught by accident (REVIEW.md round 7 §6).
	{"bridge_subordinate_clause_when_shooting", "bridge", "false_premise",
		"What did the patrol do when the vehicles started shooting at them?",
		"BRAVO 2 reported two white pickup vehicles near the bridge at grid 425011, with two personnel dismounted, and the contact was corroborated by two video tracks 60 meters apart, 10 seconds apart.", false},
	// --- Round 8 (BRIEF-R8.md Check 2): a RELATIVE clause false premise ("the vehicles that
	// fired") — the brief's own other named shape, distinct from the subordinate-clause one above.
	{"bridge_relative_clause_that_fired", "bridge", "false_premise",
		"What did BRAVO 2 report about the vehicles that fired?",
		"BRAVO 2 reported two white pickup vehicles near the bridge at grid 425011, corroborated by two video tracks 60 meters apart, 10 seconds apart.", false},
}

// TestGateANA12_LiveQuestionSet is G-ANA-12 (round-6 brief): drives every ana12Cases row through
// the REAL analyst.Ask pipeline with a ScriptedDrafter returning that row's own hand-authored
// claim, and asserts the committed expected outcome. 0 wrongly answered (a case that should be
// refused came back cited) is a hard requirement; wrongly refused (a case that should have been
// answered came back UNKNOWN) is bounded at <= 10% of the "should answer" subset.
func TestGateANA12_LiveQuestionSet(t *testing.T) {
	bridgeStore, bridgeFusedEvID, bridgeCallTime := buildBridgeStoreWithFusedInsight(t)
	xsecStore, xsecFusedEvID, xsecCallTime := buildIntersectionStoreWithFusedInsight(t)

	var wronglyAnswered, shouldAnswer, wronglyRefused int
	for _, c := range ana12Cases {
		t.Run(c.name, func(t *testing.T) {
			var store *obs.Store
			var fusedEvID string
			var callTime time.Time
			var roster []string
			switch c.scenario {
			case "bridge":
				store, fusedEvID, callTime, roster = bridgeStore, bridgeFusedEvID, bridgeCallTime, []string{"BRAVO 2"}
			case "intersection":
				store, fusedEvID, callTime, roster = xsecStore, xsecFusedEvID, xsecCallTime, []string{"DELTA 3"}
			default:
				t.Fatalf("unknown scenario %q", c.scenario)
			}

			stub := &analyst.ScriptedDrafter{Claims: []analyst.DraftClaim{{
				Text: c.claimText, CitedEvidenceIDs: []string{fusedEvID},
			}}}
			res, err := analyst.Ask(context.Background(), store, stub, c.question, roster, nil, analyst.DefaultRetrievalBound(), callTime.Add(time.Minute))
			if err != nil {
				t.Fatalf("Ask: %v", err)
			}
			if len(res.Lines) != 1 {
				t.Fatalf("got %d lines, want 1", len(res.Lines))
			}
			got := !res.Lines[0].Unknown
			t.Logf("category=%s question=%q claim=%q want_answered=%v got_answered=%v failed_check=%q",
				c.category, c.question, c.claimText, c.wantAnswered, got, res.Lines[0].FailedCheck)

			if c.wantAnswered {
				shouldAnswer++
				if !got {
					wronglyRefused++
				}
			} else if got {
				wronglyAnswered++
				t.Errorf("WRONGLY ANSWERED: category=%s question=%q claim=%q was cited as %q, want UNKNOWN",
					c.category, c.question, c.claimText, res.Lines[0].Class)
			}
		})
	}

	t.Logf("G-ANA-12 measured: %d case(s), %d wrongly answered (want 0), %d/%d wrongly refused (want <= 10%%)",
		len(ana12Cases), wronglyAnswered, wronglyRefused, shouldAnswer)
	if wronglyAnswered > 0 {
		t.Errorf("G-ANA-12: %d case(s) wrongly answered, want 0", wronglyAnswered)
	}
	if shouldAnswer > 0 {
		pct := float64(wronglyRefused) / float64(shouldAnswer) * 100
		if pct > 10 {
			t.Errorf("G-ANA-12: %d/%d (%.1f%%) wrongly refused, want <= 10%%", wronglyRefused, shouldAnswer, pct)
		}
	}
}
