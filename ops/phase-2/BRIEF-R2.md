# Phase 2 brief — BUILDER, round 2 (fix)

*Written 2026-12-09 by the adjudicator after `ops/phase-2/REVIEW.md` (commit 4626a96) returned
VERDICT: FAIL. Work on branch `phase-2`. Read REVIEW.md in full first. The product code was found clean;
every required fix is about the gates' ability to catch a future regression, plus one open risk.*

## Fix 1 — G-OBS-5 race (REVIEW finding 1)

The gate's baseline is read after the door's goroutine may already have written, so a write placed
between `StreamConnected.Store(true)` and the first `Scan()` is never counted. Make the race impossible,
not improbable. Required property: **any byte the client sends after the TLS handshake completes is
counted against the gate, whenever it is sent.** Recommended shape: the counting layer records handshake
completion itself (from inside the handshake call, in the door's goroutine) and counts post-handshake
bytes separately from handshake bytes; the gate asserts post-handshake bytes == 0. No polling-based
baseline.

## Fix 2 — multicast blind spot (REVIEW finding 2, mutant M7)

- Broaden `scripts/gate-prd1.sh` so any write-family call on a network connection in `internal/door/**`
  fails it: at least `Write`, `WriteTo`, `WriteToUDP`, `WriteMsgUDP`, `WriteToUDPAddrPort`, `Send*`,
  `Produce*`. Exclude only `internal/testharness` and `cmd/replay`, as now.
- Add a dynamic check: wrap the multicast `net.UDPConn` (or the `net.PacketConn` the door uses) in a
  counting wrapper the same way the TLS stream is, and extend G-OBS-5 (or add G-OBS-5b) to assert zero
  bytes sent on the multicast socket across a full multicast replay.

## Fix 3 — the open risk: does a TAK server tolerate a silent client?

The single-container OpenTAKServer image crash-loops. Answer the question this round, timeboxed:

1. Try a proper OpenTAKServer stack (its own docs: OpenTAKServer + RabbitMQ, plus MediaMTX optional),
   as separate containers in a `brain-` prefixed compose/network, via `colima nerdctl --`.
2. If that does not come up within a reasonable effort, use **FreeTAKServer** as the test server instead.
   An old `fts` container already exists on this machine: **do not touch it.** Start a new one named
   `brain-fts` from `ghcr.io/freetakteam/freetakserver` on non-clashing ports.
3. With brain's TAK door connected and silent for at least 10 minutes while the replayer feeds CoT, record:
   does the server drop, flag or keep the client; does brain keep receiving events. Put the evidence
   (logs, counts) in the report. Either server's answer closes the risk; say which one was used.

## Fix 4 — small corrections

- `BUILD-REPORT.md` judgement call 3: correct the colima profile name (`default`, socket
  `~/.colima/default/containerd.sock`). Note in CLAUDE.md's Environment section that `colima nerdctl --`
  is the working container command, not `nerdctl.lima`.
- `services/inference/loadout.go`: the code already uses `~/.brain`, but the comment still says
  `~/.superconductor/loadout.json` and `SC_LOADOUT`. Fix the comment to match the code.

## Done means

- `make gate-phase2` green, with the strengthened gates.
- Append a "Round 2" section to `ops/phase-2/BUILD-REPORT.md`: each fix, how it now catches M1 and M7
  (show the mutant runs RED — use a throwaway worktree), and the silent-client finding with evidence.
- Commit on `phase-2`. Stop.
