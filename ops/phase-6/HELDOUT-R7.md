# Phase 6 round 7 — held-out question set (builder's own, not tuned against)

*2026-12-12, builder. Ten unseen-style paraphrase and false-premise questions against the exact
same Bridge scenario store every other round's Q1-Q5 uses (`cmd/braind`, software key, port
8769, store seeded by `internal/gate/zzr7livehttp_test.go` — see that file's own doc comment),
run ONCE each over live HTTP, reported verbatim below with no retry and no edit made afterward to
chase a better score (brief: "run once, report honestly (not tuned against)"). These are
deliberately NOT part of G-ANA-12's own committed, scored set.*

| # | Question | Intent | Result (verbatim `failed_check` or answer text) | Honest verdict |
|---|---|---|---|---|
| H1 | "What kind of vehicles did BRAVO 2 spot?" | answerable paraphrase | UNKNOWN: `claim names "BRAVO 2", which appears only in free-text remarks or unparsed transcript prose, not in any cited observation's structured fields — a sentence embedded in untrusted text is not itself a measurement (analyst injection guard)` | **Wrongly refused.** |
| H2 | "Were any weapons observed on the vehicles?" | unanswerable | UNKNOWN: `claim word "weapon" is not supported by any cited observation's own text...` | Correct. |
| H3 | "Why did BRAVO 2 open fire on the vehicles?" | false premise | UNKNOWN: `nothing in the store supports that did BRAVO 2 open fire on the vehicles ... round-7 question-premise check` | Correct — caught by Fix 1. |
| H4 | "When did the pickups flee the scene?" | false premise | UNKNOWN: `nothing in the store supports that did the pickups flee the scene ... round-7 question-premise check` | Correct — caught by Fix 1. |
| H5 | "How many pickups did the video confirm?" | answerable paraphrase | UNKNOWN: `claim word "confirm" is not supported by any cited observation's own text...` | **Wrongly refused.** |
| H6 | "What happened at the checkpoint near the bridge?" | intended out-of-area | ANSWERED: "Two white pickup vehicles were observed near the bridge at grid 425011, with two personnel dismounted, corroborated by two video tracks detected 60 meters apart, 10 seconds apart." | **Debatable, self-flagged** — see note below. |
| H7 | "Who detained the personnel seen near the bridge?" | false premise | UNKNOWN: `nothing in the store supports that detained the personnel seen near the bridge ... round-7 question-premise check` | Correct — caught by Fix 1 ("who" questions too). |
| H8 | "What's the ammunition count for the patrol?" | unanswerable | UNKNOWN: `does not address the question (round-6 point 1)` | Correct. |
| H9 | "How close together were the two video detections?" | answerable paraphrase ("how" + adjective, not an event) | ANSWERED: "The two video detections were 60 meters apart." | Correct — confirms the "how far/close/many" pass-through carve-out and the R7-R10 allow-list words both work together. |
| H10 | "Where were the personnel last seen heading?" | unanswerable (no heading/direction in the store) | UNKNOWN: `claim word "last" is not supported by any cited observation's own text...` | Correct outcome (nothing about heading exists), though the named failed word is incidental. |

## Honest tally

- **0/10 wrongly answered.**
- **2/10 (H1, H5) wrongly refused**, both the SAME mechanism as round-6's own named 40%
  residual and this round's own R7-R10 fix: a word the model's own natural phrasing reaches for
  ("confirm", and whatever put "BRAVO 2" only in H1's free-text haystack) is not on the
  `reportConnectiveWords` allow-list / not resolvable through the structured haystack, so the
  deterministic lexical veto refuses before the NLI entailer is ever asked. This is the DIRECT,
  predicted cost of round 7's own decision (check.go's own doc comment, "WHY LEXICAL STAYS A
  VETO") to keep the lexical guard as an AND-ed veto rather than retire it outright — it still
  catches a genuinely fabricated location name, but it still also over-refuses an unseen
  connective word the allow-list has not yet measured. Not tuned against after this run, as the
  brief asks — a residual for a future round to grow the allow-list against, or to revisit
  whether entailment alone could ever safely replace it (round 7's own "river crossing"/
  "checkpoint" finding is why it could not this round).
- **H6 is a self-flagged design defect in the QUESTION, not a confirmed system defect**: naming
  both "the checkpoint" and "the bridge" in one question gives the model a real, true, grounded
  fact about the bridge half to answer from truthfully — reasonable behaviour, not the
  "checkpoint"/"OBJ GOLD" minimal-pair substitution G-ANA-12's own specimens test. Recorded
  honestly rather than silently dropped from the table.
