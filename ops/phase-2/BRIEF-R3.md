# Phase 2 brief — BUILDER, round 3 (finish and commit)

*Written 2026-12-09 by the adjudicator after round-2 review (`ops/phase-2/REVIEW.md`, commit 4c39402,
VERDICT: FAIL). Read that review first. This is the last fix round for phase 2.*

## Process rules for this round (why round 2 failed)

Round 2's fixes were correct but never committed: the session was killed by the 600 s background-task
ceiling while a background agent investigated the silent-client question. So:

- **Do not start background agents or background tasks.** Everything in the foreground.
- **Commit as soon as each fix is green**, before starting the next one. Never leave work uncommitted.
- Long waits (the 10-minute silent test) run as a foreground command with an explicit timeout.

## Fix 1 — commit the round-2 work

The working tree on `phase-2` holds the round-2 fixes uncommitted: `internal/door/tak/door.go`,
`internal/gate/gate_test.go`, `scripts/gate-prd1.sh`, `CLAUDE.md`, `services/inference/loadout.go`,
`ops/phase-2/BUILD-REPORT.md`. The reviewer confirmed they make M1 and M7 go RED. Check them with
`make gate-phase2` and commit them first.

## Fix 2 — no unwrapped connection left reachable (REVIEW round 2, finding 2)

In both `runMulticast` and `dialStreamOnce` the raw socket stays named after being wrapped, so a write on
it bypasses the counter (`var pc net.PacketConn = raw; pc.WriteTo(...)` leaves G-OBS-5b green). Restructure
so the only connection value either function can reach is the counting wrapper — for example small
constructors that open the socket and return only the wrapped value. Then prove it: the reviewer's
variant B, and the analogous raw-write on the TLS side, must both turn the **dynamic** gates RED on their
own (not only the static grep). Commit.

## Fix 3 — silent-client finding, finish it (timeboxed, 45 minutes of effort at most)

The round-2 reviewer established with FreeTAKServer (`brain-fts` container, already running; the old
`fts` container must not be touched): a silent client is disconnected cleanly about every 60 s, and
brain's door reconnects automatically. Still unknown: **does brain keep receiving events across those
cycles?** FreeTAKServer's CoT-input parser rejected the replayer's XML (`multiEvent` tag mismatch).

Try, in order, stopping at the first that works:
1. Feed CoT to FreeTAKServer the way an ATAK client does (connect a second, *sending* test client on the
   streaming port and send SA plus events), rather than the bare input port.
2. Adjust only the test replayer's framing (newline-delimited, XML declaration, etc.) if that is what
   FreeTAKServer needs. Never change brain's own parser to suit one server.
3. If neither works inside the timebox, stop and record the partial answer honestly.

Report: events sent vs events brain stored across at least 3 disconnect cycles, and any gap. If gaps
exist, note them as a phase-3 follow-up (do not redesign the door now). Commit.

## Fix 4 — the Round 2/3 report

Append a "Rounds 2–3" section to `ops/phase-2/BUILD-REPORT.md`: each fix, mutant reruns M1, M7 and the
reviewer's variants A and B showing RED (throwaway worktrees), and the silent-client finding with numbers.
Leave `brain-fts` running for the reviewer and say so. Commit. Stop.
