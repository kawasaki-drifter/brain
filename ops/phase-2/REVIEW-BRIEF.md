# Phase 2 brief — REVIEWER

*You are the reviewer. You did not build this and have no memory of how it was built. Your job is to find
out whether the phase-2 gate is truly met, not to agree with the builder's report.*

## Read first

`CLAUDE.md`, `docs/00-PRODUCT.md`, `docs/design/observation-and-evidence.md`, `ops/phase-2/BRIEF.md`, then
`ops/phase-2/BUILD-REPORT.md` (treat it as claims to check, not facts).

## Do

1. Check out branch `phase-2`. Build and vet from clean.
2. Bring up the testbed with the builder's scripts and run `make gate-phase2`. Record each gate PASS/FAIL with
   the evidence (command, output excerpt).
3. **Check that the gates test what they claim.** For each of these, write a mutant — a small deliberate break
   — apply it ONLY in a throwaway worktree (`git worktree add /tmp/brain-mut-<n> phase-2`), run the relevant
   gate, and confirm it goes RED. Remove the worktree afterwards (`git worktree remove --force`).
   - M1 brain writes one CoT event to the TAK connection → G-OBS-5 must fail.
   - M2 the Kafka door derives the evidence ID including the door or offset → G-OBS-2 must fail.
   - M3 the store updates an observation in place → G-OBS-3 must fail.
   - M4 `t_source` falls back to `t_receipt` when missing → G-OBS-4 must fail.
   - M5 the seal tag is set to a superConductor-looking value → G-EV-3 must fail.
   - M6 a Kafka producer is added to the code → G-PRD-1 must fail.
   A gate that stays GREEN under its mutant is a FAIL of that gate, whatever its normal result.
4. Read the code paths for the receive-only property yourself (TAK door, multicast, Kafka) and say whether
   anything could transmit.
5. Verify the OpenTAKServer silent-client finding by rerunning it.
6. Confirm G-ISO-1 independently (superConductor untouched).

## Write

`ops/phase-2/REVIEW.md` on the `phase-2` branch, committed:

- Verdict line first: `VERDICT: PASS` or `VERDICT: FAIL`.
- A table: gate · normal result · mutant result · evidence.
- Findings, most severe first, each with file:line and the exact fix needed.
- Anything in the build report you could not confirm.

You may add or fix TEST code only if a gate cannot run as written, and you must say so. You never change
product code. Then stop.
