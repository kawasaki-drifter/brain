# Phase 6 — accepted with limits

*2026-12-12. Phase 6 (the analyst: Ask and cited-or-UNKNOWN reports) ran eight build/review rounds. Round 8 was
agreed with the operator as the last ("run round 8 on those terms", 17:36): if it failed, phase 6 is accepted with
its limits documented and work moves to phase 7. Round 8's review (`REVIEW.md`, commit 3459b49) returned FAIL on
one wrongly answered question. This file is that documentation. Phase 7 starts only on the operator's word.*

## What phase 6 delivers (verified by the round-8 reviewer)

- Ask (`/v1/ask`) and reports (`/v1/report`: SITREP, SPOTREP/SALUTE, timeline) on
  `qwen3:30b-a3b-instruct-2507-q4_K_M`, schema-constrained output, digest pinned, loopback only.
  Ask ≈ 2 s when the analyst is called; ≈ 0.01 s when a question-side check answers UNKNOWN first.
- Every shown line is a checked claim or an explicit UNKNOWN naming its failed check; no unchecked draft text
  reaches the API or UI; UNKNOWN lines are never dropped; templates never count as evidence.
- Question-side checks before the analyst: question focus (Q2 "fuel status" → UNKNOWN, 10/10) and every-clause
  premise (Q4 and "What did BRAVO 2 do after the vehicles fired?" → UNKNOWN, 5/5 and 10/10).
- Answer-side checks: evidence IDs resolve; numbers compared numerically; system-computed claim windows against the
  question's time scope; relevance, absence and contentless guards; NLI entailment
  (`cross-encoder/nli-deberta-v3-small`, Apache-2.0, digest pinned) plus the lexical-support guard.
- `make gate-phase6-stable` green 3/3 at HEAD; G-ANA-12 (builder set) 0 wrongly answered, 0/15 wrongly refused.

## Open defects (known, reproducible)

| # | Defect | Specimen | Rate | Root cause |
|---|---|---|---|---|
| L1 | **Wrong answer** to a question about an attribute the store never mentions, when phrased with a locative instead of "of/for/'s" | "What is the weather visibility near the bridge?" → restates the bridge contact as `measured` | 4/5 live | `QuestionFocus` extracts attribute-of-object only from literal "of"/"for"/possessive; "near X" evades it and the relevance guard's "shares one key term" bar passes |
| L2 | Wrongful refusal: ordinary report verbs not in the allow-list | "How many pickups did the video confirm?" (`confirm`); "What grid coordinate was given for the vehicle sighting?" (`coordinate`) | reproducible | lexical-support guard still acts as a veto alongside NLI |
| L3 | Wrongful refusal: a callsign in a claim tripping the injection guard | "What kind of vehicles did BRAVO 2 spot?" | reproducible | analyst injection guard over-matches roster names |
| L4 | Overall wrongful-refusal rate on unseen questions | combined reviewer + held-out sets | 13.0 % (3/23) | L2 + L3 |

## Safe use until these are fixed

- The demo uses a fixed, rehearsed question list (Q1, Q2, Q4, the SITREP), all verified correct.
- Free-form questions about conditions or attributes near a place (weather, visibility, fuel, ammunition, morale)
  can be wrongly answered with an unrelated grounded fact (L1). Do not demo those.

## Recommended fix when work returns here

Replace pattern-based focus extraction with a dependency-parse or NLI test of "does any retrieved observation
address *<the question's head noun phrase>*?" applied to every question, and remove the lexical-support guard as a
veto (diagnostic only) once NLI-only is re-measured against L1–L3. Re-run the round-8 reviewer's 12 questions.
