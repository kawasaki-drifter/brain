# How brain is built

*Ruled 2026-12-08 by the operator ("Make it so"). A deliberately lighter process than superConductor's.*

| Role | Who | When |
|---|---|---|
| Adjudicator | Claude in the operator's chat | Writes each phase's `BRIEF.md` and `REVIEW-BRIEF.md`; reads the review; sends the builder back with exact findings or merges; reports to the operator once per phase. |
| Builder | One fresh headless Claude Code context per phase (`ops/run-phase.sh N builder`) | Builds the phase on branch `phase-N`, writes `ops/phase-N/BUILD-REPORT.md`, stops. |
| Reviewer | One fresh headless Claude Code context at the phase gate (`ops/run-phase.sh N reviewer`) | Runs the gate, mutation-tests the load-bearing checks in a throwaway worktree, writes `ops/phase-N/REVIEW.md` with `VERDICT: PASS/FAIL`, stops. |

Not carried over from superConductor: the continuous loop, per-arc review, adjudicator/auditor lanes, the
ledger, large eval sets. Standing rules for every context are in `CLAUDE.md`. The operator is not asked
questions mid-phase; judgement calls are recorded in the reports.

Run: `tmux new -d -s brain-p2 'ops/run-phase.sh 2'` — progress in `ops/phase-2/STATUS`.
