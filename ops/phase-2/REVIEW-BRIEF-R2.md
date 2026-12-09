# Phase 2 brief — REVIEWER, round 2

*You are a fresh reviewer with no memory of earlier rounds. Round 1 (`ops/phase-2/REVIEW.md`, read it)
returned FAIL on two gate blind spots. The builder has since applied the fixes in
`ops/phase-2/BRIEF-R2.md`. Treat the builder's "Round 2" report section as claims to check.*

## Do

1. Everything in `ops/phase-2/REVIEW-BRIEF.md` again, from a clean checkout of `phase-2`: build, vet,
   `make gate-phase2`, and **all seven mutants M1–M7** (M1–M6 as defined there; M7 = a `WriteToUDP` added to
   the multicast listener right after it starts), each in a throwaway worktree, each must go RED.
2. Add two variants of your own that probe the same properties differently (for example: a write sent
   from a separate goroutine a second after connect; a `WriteTo` via a `net.PacketConn` interface
   value). They must go RED too.
3. Rerun the silent-client test yourself and confirm or refute the builder's finding.
4. Confirm the round-1 small corrections landed.

## Write

Replace `ops/phase-2/REVIEW.md` (keep round 1 as an appendix) with a first line that is exactly
`VERDICT: PASS` or `VERDICT: FAIL`, then the gate/mutant table, findings most severe first, and anything
you could not confirm. Commit on `phase-2`. You change no product code. Stop.
