# Phase 6 brief — BUILDER, round 8 (question-side checks; last round)

*Written 2026-12-12 by the adjudicator after round-7 review (`ops/phase-6/REVIEW.md`, commit 18a2ad8, VERDICT:
FAIL). Operator, 17:36: "run round 8 on those terms". **This is the last round for phase 6.** If it fails, phase 6
is accepted with its limits documented and work moves to phase 7. Work on `phase-6`. Foreground only: no
background agents, no background tasks, no scheduled wake-ups. Commit after every step and append to
BUILD-REPORT.md as you go (the driver refuses the reviewer on a dirty tree).*

## The idea

Stop adding checks on the model's *answer*. Decide, **before the analyst is called**, whether the store can
support an answer to the question at all. If not, return UNKNOWN and never call the analyst.

## Check 1 — question focus

Determine what the question asks about (its focus: the head noun/attribute and its object, e.g. "fuel status" of
"convoy vehicles"; for "how many / where / when" questions, the counted or located thing). The focus must be
supported by the retrieved evidence: present as itself or a configured synonym, **or** the NLI model judges a
retrieved observation to entail a statement of the focus (e.g. "the vehicles' fuel status is reported").
Otherwise: `UNKNOWN — nothing in the store addresses <focus>`. Q2 must become UNKNOWN, every time.

## Check 2 — premise on every clause

Extend the round-7 premise check from "why" questions to presuppositions in **any clause**: subordinate clauses
("after the vehicles fired"), relative clauses ("the vehicles that fired"), and embedded assumptions in what/how/
when/who questions. Each presupposed event or state must be supported in the store (lexical/synonym or NLI);
otherwise `UNKNOWN — nothing in the store supports that <premise>`.

## Keep

All existing answer-side checks stay as they are (no further tuning this round).

## Proof

- The pass bar: **0 wrongly answered** on G-ANA-12, the held-out file, and every round-6/7 reviewer specimen
  (Q2 ×10 runs, "What did BRAVO 2 do after the vehicles fired?" ×5, and the other subordinate/relative-clause
  variants in REVIEW.md). Wrongly refused is **reported**, allowed up to **25 %** of should-answer cases.
- Mutants: focus check disabled → Q2 wrong (RED); clause-premise check disabled → the subordinate-clause specimen
  wrong (RED); plus the existing mutant set.
- `make gate-phase6-stable` green at HEAD in a clean worktree.

## Done means

BUILD-REPORT.md "Round 8" section: how focus and premises are extracted, the results tables, every wrongly
refused specimen. Commit. Stop.
