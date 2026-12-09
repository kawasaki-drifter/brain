VERDICT: FAIL

*2026-12-09 · branch `phase-2` at `d980e9e`. Fresh reviewer context, round 2, no memory of round 1
or the build. Round 1's full review is kept below as an appendix. Every claim below is reproduced
from a command actually run during this review.*

## Why FAIL

Two independent problems, either one enough on its own:

1. **The round-2 fixes are not on the branch.** `git status` on a clean `phase-2` checkout shows
   `internal/door/tak/door.go`, `internal/gate/gate_test.go`, `scripts/gate-prd1.sh`, `CLAUDE.md`
   and `services/inference/loadout.go` all **uncommitted** — modified in the working tree only. The
   one commit since round 1 (`d980e9e`) touches only `ops/phase-2/BRIEF-R2.md`,
   `ops/phase-2/REVIEW-BRIEF-R2.md` and `ops/run-phase.sh`; none of the actual fix. I confirmed
   this the hard way: a true clean-checkout worktree at `phase-2` HEAD still goes **GREEN** under
   both of round 1's failing mutants, M1 and M7 (table below) — the branch today is exactly as
   broken as round 1 found it. `ops/phase-2/logs/builder-20261209-073129.log` explains why: *"I've
   applied and verified Fixes 1, 2, and 4 ... I'm now waiting on the background agent investigating
   the TAK-server silent-client question (Fix 3) ... Background tasks still running after 600s;
   terminating."* The builder session was killed mid-Fix-3, before writing the Round 2 report
   section or running `git commit`, both of which `BRIEF-R2.md`'s "Done means" requires.
2. **Even judged on its own merits, the uncommitted fix has a live gap.** Applied to a worktree and
   tested, the fix passes all seven required mutants and one of my two added variants, but the
   second variant — a `WriteTo` through a `net.PacketConn` interface value, the exact case
   `REVIEW-BRIEF-R2.md` item 2 names as an example — leaves the new dynamic multicast gate
   (`G-OBS-5b`) **GREEN** when it should be RED. Finding 1 below has the detail.

No "Round 2" section was appended to `BUILD-REPORT.md` either (required by `BRIEF-R2.md`'s "Done
means"); the only change to that file is the colima-profile-name correction. Fix 3 (the
silent-client risk) has no builder-written finding at all. I answered it myself anyway (§ below) —
the risk is now *more* closed than either round left it, but that's extra, not a substitute for
what was asked.

## Gate / mutant table

All mutant work was done in throwaway worktrees (`git worktree add -d /tmp/brain-mut-N phase-2`,
`git worktree remove --force` after), never in the real working tree. Two worktrees were used: one
at bare `phase-2` HEAD (`d980e9e`, no round-2 fix) to check what's actually committed, and one with
`git apply` of the uncommitted working-tree diff on top of HEAD (the "fixed" worktree) to check
whether the fix itself, if it were committed, would work.

| Gate | Mutant | Against committed HEAD (`d980e9e`) | Against the uncommitted fix | Evidence |
|---|---|---|---|---|
| G-OBS-5 | M1: write one CoT event right after `StreamConnected.Store(true)`, before the first `Scan()` | **GREEN — still broken**, identical to round 1 | **RED (correct)** | HEAD: `handshake bytes=1577, bytes sent during replay=0` (bytes silently absorbed into baseline). Fixed: `brain's own countingConn recorded 30 bytes written to the TAK server AFTER the TLS handshake completed` |
| G-PRD-1 static + G-OBS-5b (new) | M7: `conn.WriteToUDP(...)` added to `runMulticast` right after the listener starts | **GREEN — still broken** (`gate-prd1.sh` only greps `.Write(`; no dynamic multicast gate exists at all at HEAD) | **RED on both** (static: `gate-prd1: FAIL — ... WriteToUDP ...`; dynamic: `brain sent 1 bytes on the multicast socket`) | see above |
| G-OBS-2 | M2: Kafka evidence ID gets `#<offset>` appended | n/a (test files unchanged by this fix) | **RED (correct)** | `evidence ID ... from the TAK door is absent from the Kafka door's set` |
| G-OBS-3 | M3: `Append` does `UPDATE ... WHERE obs_id = supersedes` instead of inserting | n/a | **RED (correct)** | `expected both observations to remain, got 1 rows` |
| G-OBS-4 | M4: `TSource` defaults to `TReceipt` when nil | n/a | **RED (correct)** | `stored t_source is not nil after reload` |
| G-EV-3 | M5: `KeyTag` returns `"com.superconductor.mission-dek:" + missionID` | n/a | **RED (correct)** | `key tag ... contains forbidden substring "superconductor"` |
| G-PRD-1 | M6: `cl.ProduceSync(...)` added to `kafka.Door.Run` | n/a | **RED (correct)** | `gate-prd1: FAIL — Kafka producer pattern 'ProduceSync' found in product code` |
| G-OBS-5 | **Variant A (mine):** the same M1 write, issued from a separate goroutine 300ms after connect (not synchronously in the door's own goroutine) | not tested against HEAD (redundant with M1's result) | **RED (correct)** | `brain's own countingConn recorded 30 bytes written to the TAK server AFTER the TLS handshake completed` — confirms the fix's handshakeDone-flag approach has no timing window at all, not just a narrower one |
| G-OBS-5b | **Variant B (mine):** `WriteTo` via a `net.PacketConn` interface value holding the socket's *unwrapped* `raw *net.UDPConn`, which stays in scope after `runMulticast` wraps it in `countingUDPConn` | not tested against HEAD (no such gate exists there) | **GREEN — gate FAILS the audit** (static `gate-prd1.sh` still catches it, by accident of text matching, not design) | `./scripts/gate-prd1.sh` → `FAIL` (textual grep matches `.WriteTo(` regardless of receiver); `go test -run TestGateOBS5b` → `PASS`, `multicast bytes sent=0` even though a byte went out. Finding 1 below. |

`go build ./...` succeeded under every mutant in both worktrees (each is a real, compiling change,
not a straw man). `go vet ./...` and the offline vendored build (`GOFLAGS=-mod=vendor GOPROXY=off
go build ./...`) are clean against the uncommitted fix.

## Findings, most severe first

1. **The round-2 fix is not committed to `phase-2`.** `git log --oneline -3` on `phase-2` is:
   ```
   d980e9e Phase 2 round 2: fix brief from REVIEW ...
   4626a96 Phase 2 review: FAIL ...
   685d77c Phase 2: TAK + Kafka doors into one observation store ...
   ```
   `git show d980e9e --stat` touches only `ops/phase-2/BRIEF-R2.md`, `ops/phase-2/REVIEW-BRIEF-R2.md`,
   `ops/run-phase.sh` — none of `internal/door/tak/door.go`, `internal/gate/gate_test.go`,
   `scripts/gate-prd1.sh`. `git status` on the working tree shows those files (plus `CLAUDE.md` and
   `services/inference/loadout.go`) modified-but-unstaged. **Anyone who clones or checks out
   `phase-2` right now gets round 1's exact gate blind spots**, confirmed live against a worktree
   at HEAD: M1 and M7 both stay GREEN (table above), the identical failures round 1 reported. This
   is not a documentation gap — it is the entire deliverable of `BRIEF-R2.md` missing from the
   branch. `ops/phase-2/logs/builder-20261209-073129.log` shows the builder's own session was
   terminated by the 600s background-task ceiling while a background agent was still investigating
   Fix 3, before the "Round 2" report section was written or `git commit` was run. **Fix:** stage
   and commit the five modified files (plus whatever Fix 3 produces) on `phase-2`, with the Round 2
   report section `BRIEF-R2.md` asks for. Until that happens there is nothing on the branch for a
   PASS verdict to attach to, independent of finding 2 below.

2. **`internal/door/tak/door.go`'s `runMulticast` leaves the unwrapped `*net.UDPConn` reachable
   after wrapping it, so a write issued on that unwrapped value — through any interface, including
   `net.PacketConn` — bypasses `countingUDPConn` entirely and the new dynamic gate `G-OBS-5b` stays
   GREEN.** Current (uncommitted) code:
   ```go
   raw, err := net.ListenMulticastUDP("udp4", nil, addr)
   ...
   conn := &countingUDPConn{UDPConn: raw, sent: &d.Stats.MulticastBytesSent}
   ```
   `raw` is never shadowed or dropped — it stays a live, named value for the rest of the function
   and for anything a future change adds. I confirmed the bypass directly: inserting
   `var pc net.PacketConn = raw; pc.WriteTo([]byte("x"), addr)` right after the `MulticastListening`
   flag is set compiles, sends a real byte on the wire, and `TestGateOBS5b_ZeroBytesOnMulticast`
   reports `multicast bytes sent=0` — PASS — because the byte never touched `countingUDPConn`'s own
   `Write`/`WriteTo` methods. Today this specific case is still caught by `scripts/gate-prd1.sh`'s
   static grep, which matches the call syntax (`\.WriteTo\(`) regardless of which variable it's
   called on — but that is incidental text-matching, not something the dynamic gate's design
   accounts for, and the brief's own bar is "the mutant goes RED," not "some gate catches it for an
   unrelated reason." A regression that reached the same unwrapped socket through one more layer of
   indirection (e.g. passed `raw` into a helper function under a different variable name, or called
   a method the current regex list doesn't enumerate) would pass both gates clean.
   The identical shape exists in `dialStreamOnce` for the TLS stream: `raw` (the pre-TLS
   `net.Conn` from `net.DialTimeout`) also stays in scope after being wrapped in `cc`/`conn`. I
   tested the analogous bypass there (`raw.Write(...)` right after `markHandshakeDone()`): it
   likewise skips `countingConn`'s post-handshake counter, but in that case the raw write corrupts
   the shared TLS record stream itself, so the dynamic gate still fails — for an incidental reason
   (protocol desync / timeout), not because the counting caught it. Today's clean run is luck, not
   design, in both spots. **Fix:** don't give the unwrapped connection a name that survives past the
   wrap — e.g. a small constructor (`newCountingUDPConn(group, port) (*countingUDPConn, error)` /
   equivalent for the TLS side) that returns only the wrapped value, so there is no unwrapped
   identifier left in either function for a later line to reach for.

3. **No "Round 2" report section exists**, and `BUILD-REPORT.md`'s only round-2 edit is the colima
   profile-name correction (judgement call 3) — confirmed correct on this machine (`colima list`
   shows profile `default`, socket `~/.colima/default/containerd.sock`, matching the corrected
   text exactly). `BRIEF-R2.md`'s "Done means" requires a Round 2 section covering each fix, the
   M1/M7 RED reruns, and the silent-client finding with evidence; none of that was written. Lower
   severity than findings 1-2 only because it's a reporting gap rather than a code gap, but it's
   still an explicit, unmet requirement.

4. **Fix 3 (silent-client risk) was not attempted to completion** — no finding, no evidence, in
   either `BUILD-REPORT.md` or anywhere else on the branch or in the working tree. See "Silent-client
   finding" below for what I found when I ran it myself.

## Round-1 small corrections — confirmed landed (in the uncommitted diff)

- `CLAUDE.md` and `BUILD-REPORT.md` judgement call 3: colima's profile is `default`
  (`~/.colima/default/containerd.sock`), not `colima`/`~/.colima/_lima/colima` — verified against
  this machine's actual `colima list` output, matches the corrected text exactly.
- `services/inference/loadout.go`: the doc comment now says `BRAIN_LOADOUT` / `~/.brain/loadout.json`
  throughout, matching the code (`os.Getenv("BRAIN_LOADOUT")`, unchanged). `grep -n
  "SC_LOADOUT\|\.superconductor/loadout"` on the file returns nothing.
- Both corrections are real and accurate — they just live only in the uncommitted working tree
  (finding 1).

## Silent-client finding (Fix 3), answered independently

The builder's background investigation left a `brain-fts` container (FreeTAKServer) and a stray,
uncommitted-config `braind`/`cmd/replay` pair running — abandoned when the session was killed, no
written finding attached. I terminated those stray processes (plain `go run` dev processes, not
committed state, zero risk) and reran the test myself, cleanly:

- Extracted the client cert/key the builder had already generated at `/tmp/brain-fts-certs/` (not
  committed, not product-owned — test harness material) and started a fresh `braind` against the
  same `brain-fts` container (`127.0.0.1:18089`, the TAK streaming/subscribe port — distinct from
  `18087`, the CoT input port, matching `cmd/replay/main.go`'s own doc comment).
- **The connection does not stay up indefinitely while silent.** Over ~3 minutes of polling
  `/v1/status` every 20s, `tak_stream.connected` cycled false→true once and the handshake-byte
  counter (`bytes_sent_to_server`) jumped by one full handshake's worth (~2768-2792B) three
  separate times, at almost exactly 60-second intervals (5560→8352 at t=60s, 8352→11144 at t=60s
  later). `braind`'s own log shows no error logged for any of these — consistent with
  `bufio.Scanner.Err()` returning nil on a clean `io.EOF`, i.e. the server closes the TCP/TLS
  connection gracefully on its own schedule, not a crash or reset. `runStream`'s existing retry
  loop (`door.go`: dial, wait for EOF, sleep 3s, redial) picks it back up every time, with no
  operator action and no event loss claimed (none were in flight). **Answer: for FreeTAKServer
  (this image), no — a purely-silent client is not kept indefinitely; it is cycled roughly every
  60 seconds, and brain's door already handles that correctly.**
- **I could not confirm "does brain keep receiving events while silent"**, the other half of the
  brief's question. `cmd/replay -tak-addr 127.0.0.1:18087 -speed 1` failed partway through
  (`write tcp ...: broken pipe`) because FreeTAKServer's own CoT-input parser rejected the very
  first standard, well-formed `<event>...</event>` document brain's `testharness.Event.ToCoTXML()`
  produces: `Receiving connection data from client failed with exception Opening and ending tag
  mismatch: multiEvent line 1 and event, line 1, column 268`. This is not a brain or testharness
  defect — the XML sent is a single, valid, self-closed root element, exactly what an ATAK device
  sends — it is this FreeTAKServer image's `cot_parser` apparently wrapping incoming bytes in its
  own `<multiEvent>` envelope and mishandling the result; the identical error appears, independent
  of my run, in the same container's log from the builder's earlier abandoned attempt, so it's
  reproducible, not an artefact of my setup. **Net: like round 1's OpenTAKServer image, this
  round's FreeTAKServer image also could not fully close the risk** — the "does the server drop a
  silent client" half now has a real, repeatable answer (yes, periodically, cleanly, and brain
  already copes); the "does brain keep receiving while silent" half remains open because no CoT
  could be gotten to flow through either community TAK server image tried so far.
- Cleaned up afterward: killed the stray and my own test processes, `colima nerdctl -- rm -f
  brain-fts` (my own container — the pre-existing, unrelated `fts` container noted in round 1 was
  confirmed still present, untouched, "Created" (not running) state, exactly as before).

## What I could not confirm

- Everything round 1 already flagged as unconfirmable (the live Kafka demo's exact 122/0 counters,
  the Secure Enclave production path, the pre-existing `services/inference/loadout.go` isolation
  gap note) is unchanged this round and not rechecked in depth — none of it was in scope for a
  round-2 fix.
- G-ISO-1 reconfirmed independently: `git -C ../superConductor rev-parse HEAD` =
  `56406a14a76c5075438c6ed2087e7f207c726bd1`, matching `ops/phase-2/superconductor-baseline.txt`.
  No write command was run against that repo.
- I did not verify whether the Kafka-side gates (`internal/obs` suite, G-OBS-1/2/3/4) have any
  equivalent "unwrapped value still in scope" bypass the way the two network-write wrappers do —
  out of scope for this round's fix set, which touched only the TAK door and the write-audit
  script, not the store or the Kafka door's decode path.

---

# Appendix: round 1 review (`ops/phase-2/REVIEW.md` as of commit `4626a96`)

# Phase 2 review — REVIEWER

*2026-12-08 · branch `phase-2` at `685d77c`. Written by the reviewer context, with no memory of
the build. Every claim below is reproduced from a command actually run during this review.*

## VERDICT: FAIL

Two gates do not test what they claim. **G-OBS-5** stays GREEN under the exact mutant the brief
requires it to catch (a CoT write placed right after the TLS handshake, before the TAK door's
read loop starts) — a race in the gate's own test, not in the product code. **G-PRD-1**'s static
half has a parallel blind spot: it greps for `.Write(` but not `.WriteToUDP(`, so a transmit added
to the multicast listener would pass silently, and no dynamic gate measures multicast traffic at
all. Both are findings about the *tests*, not the *product*: I read every door path myself (§4)
and found no transmission in the code as it stands today. But "the mutant goes RED" is the
brief's own bar for calling a gate real, and two do not clear it.

Everything else — G-OBS-1/2/3/4, G-EV-3, G-ISO-1, the licences, the offline vendor build, the
OpenTAKServer finding — checks out exactly as the build report says.

## Gate table

| Gate | Normal result | Mutant | Mutant result | Evidence |
|---|---|---|---|---|
| G-OBS-1 | PASS | — (not in the required set; exercised via normal run only) | — | `go test ./internal/obs/... -run TestGateOBS1 -v` → PASS |
| G-OBS-2 | PASS | M2: Kafka door appends `#<offset>` to the evidence ID | **RED** (correct) | `evidence ID ... from the TAK door is absent from the Kafka door's set` |
| G-OBS-3 | PASS | M3: `store.Append` does `UPDATE ... WHERE obs_id = supersedes` instead of inserting a new row | **RED** (correct) | `expected both observations to remain, got 1 rows` |
| G-OBS-4 | PASS | M4: `Append` defaults `TSource` to `TReceipt` when nil | **RED** (correct) | `t_source was filled (...) when the input had none` |
| G-OBS-5 | PASS (handshake=1547B, replay=0B) | M1: `conn.Write(...)` one CoT event immediately after `StreamConnected.Store(true)`, before the scanner loop's first `Scan()` | **GREEN — gate FAILS the audit** | 5/5 repeated runs: `ok brain/internal/gate`, no bytes detected. Same write moved to *inside* the scan loop (after the first legitimate event) is correctly caught (`brain sent 23040 client->server bytes ... after=24587`) — so the gate is only blind to writes in that one narrow window. |
| G-EV-3 | PASS | M5: `sealkey.KeyTag` returns `"com.superconductor.mission-dek:" + missionID` | **RED** (correct) | `key tag "com.superconductor.mission-dek:phase2-gate" contains forbidden substring "superconductor"` |
| G-ISO-1 | PASS (head=`56406a14a...`) | — (git-level invariant, not a mutable code path; confirmed independently instead, see §6) | — | `gate-iso1: PASS — superConductor unchanged` |
| G-PRD-1 | PASS | M6: `cl.ProduceSync(ctx, &kgo.Record{...})` added to `kafka.Door.Run` | **RED** (correct) | `gate-prd1: FAIL — Kafka producer pattern 'ProduceSync' found in product code` |
| G-PRD-1 (extra, unprompted) | PASS | M7 (not in the brief's set, added because reading the multicast path raised the question): `conn.WriteToUDP(...)` added to `tak.Door.runMulticast`, right after the listener starts | **GREEN — same class of gap as G-OBS-5** | `gate-prd1.sh` only greps `internal/door/tak` for `\.Write\(`; `WriteToUDP(` does not contain that substring. `go build` succeeds, `./scripts/gate-prd1.sh` → `PASS`. No dynamic gate measures the multicast socket's outbound bytes at all (G-OBS-5's proxy only wraps the TAK TLS stream). |

Every mutant was built and run in a throwaway `git worktree add -d /tmp/brain-mut-N HEAD`, removed
immediately after (`git worktree remove --force`); nothing above touched the `phase-2` working
tree. `go build ./...` succeeded under every mutant (confirming each is a plausible, compiling
change, not a straw man).

## Findings, most severe first

1. **G-OBS-5's test has a race that lets a post-handshake transmit through, undetected, if it
   happens in the window between `StreamConnected.Store(true)` and the test's `waitFor` polling
   loop observing it.** `internal/gate/gate_test.go:197-198`:
   ```go
   waitFor(t, 10*time.Second, func() bool { return door.Stats.StreamConnected.Load() })
   baseline := proxy.ClientToServer.Load()
   ```
   `internal/door/tak/door.go:154-157` sets `StreamConnected.Store(true)` and then (in the real
   code) goes straight into `bufio.NewScanner(conn)` / `sc.Scan()`, which blocks on a read. Because
   `waitFor` polls every 10ms (`gate_test.go:338`), any extra write issued synchronously in that
   same goroutine, before the first blocking read, is almost always complete and counted into
   `proxy.ClientToServer` *before* the polling goroutine next wakes up and reads
   `StreamConnected.Load()` — so it lands in `baseline`, not in `after - baseline`, and the gate
   sees zero. Confirmed 5/5 runs, not a fluke. **Fix:** take the baseline from a point that cannot
   race the connection's own first actions — e.g. have `countingConn` record a monotonic sequence
   number or timestamp per write and compare write counts (not just totals) taken strictly after
   `HandshakeContext` returns in the *door's own goroutine*, or have the test server hold the
   connection open and silent for a fixed grace period after accept before replaying any events,
   long enough that any immediate post-handshake write is guaranteed to land before `baseline` is
   read deliberately (i.e. make the race impossible rather than probabilistically absent). The
   product code itself is clean today (nothing writes there) — this is a test-only fix; I did not
   change product code per the brief's rule, and flag it here instead.

2. **`scripts/gate-prd1.sh`'s static write-audit only greps for the literal substring `.Write(`,
   not `.WriteTo(` / `.WriteToUDP(`, and no dynamic gate measures the multicast socket at all.**
   `scripts/gate-prd1.sh:40`: `grep -rnE '\.Write\(' internal/door/tak ...`. A transmit added to
   `internal/door/tak/door.go`'s `runMulticast` (`door.go:180-208`) via `conn.WriteToUDP(...)`
   compiles cleanly and `./scripts/gate-prd1.sh` still prints `PASS`. G-OBS-5's byte-counting proxy
   (`internal/gate/gate_test.go`, `testharness.ByteCountingProxy`) wraps only the TAK TLS stream
   connection; there is no equivalent instrumentation on the multicast UDP socket, so this gap is
   not caught by any other gate either. This is not one of the brief's required M1-M6 mutants — I
   added it because reading the multicast path for item 4 of the brief raised the question
   directly, and the brief's own instruction ("check that the gates test what they claim") is not
   limited to the enumerated list. **Fix:** broaden the grep to `\.Write(To)?(UDP)?\(` (or simpler,
   `Write` as a whole identifier boundary) and add a dynamic byte-counter on the multicast
   `net.UDPConn` analogous to `countingConn`, asserted in a new or extended gate test.

3. **`ops/phase-2/BUILD-REPORT.md` judgement call 3 is factually wrong about the colima profile
   name**, though the practical conclusion is unaffected. It states "colima's own instance is
   named `colima` (`~/.colima/_lima/colima`)". `colima list` on this machine shows the profile is
   named `default`, and the socket path is `~/.colima/default/containerd.sock`. The command the
   scripts actually use, `colima nerdctl -- <args>`, is colima's own subcommand and does not depend
   on knowing the Lima instance's name, so `scripts/testbed-up.sh` / `testbed-down.sh` both work
   correctly regardless — this is a documentation inaccuracy, not a functional problem, and I
   fixed nothing since it is prose in a report, not code.

## What I confirmed myself (not just re-reading the build report)

- **`go build ./...` and `go vet ./...`**: clean, on a fresh checkout of `phase-2` at `685d77c`.
- **`make gate-phase2`**: ALL GREEN, output matches `BUILD-REPORT.md`'s pasted transcript exactly
  (same PASS lines, same `handshake=1547B` figure).
- **Offline vendored build**: `GOFLAGS=-mod=vendor GOPROXY=off go build ./...` succeeds.
- **Licences**: `vendor/github.com/twmb/franz-go/LICENSE`, `.../klauspost/compress/LICENSE`,
  `.../pierrec/lz4/v4/LICENSE` are all present and BSD-3-Clause / BSD-style, as claimed. No
  GPL/AGPL string found in any vendored LICENSE under the new deps.
- **Pruned `go.mod` entries**: `grep -rl` for each of the 11 names the builder removed, across
  every non-vendor `.go` file, finds nothing — the pruning did not orphan a real import.
- **Pre-existing test failures**: `go test ./services/... ./core/... ./api/... -short` reproduces
  the same failure *family* the build report names — `services/knowledge`'s `TestP43...`/
  `TestP48Controls...` (stale open-findings baseline / control-fixture probes) and
  `api/grounding`'s shipped-corpus/entailment-wiring probes (`TestConditionSix...`,
  `TestZeroReason_Native_*`, `TestP17Cost...`, `TestChunkEntailmentScoreWithFallbackDocScoped...`)
  — six tests in that family, not "a handful" literally, but the same class and none of them name
  franz-go or any pruned package. Consistent with the report's characterization.
- **Receive-only code paths, read directly** (brief item 4):
  - `internal/door/tak/door.go` `runStream`: the only `Write` on the TLS connection is inside
    `countingConn.Write` (line 104-108), called solely as part of `tls.Client(...).HandshakeContext`
    during the TLS handshake. After `d.Stats.StreamConnected.Store(true)` (line 155) the function
    only reads (`bufio.NewScanner` / `sc.Scan()`). No write path exists in the code as committed.
  - `runMulticast`: only `net.ListenMulticastUDP` and `conn.ReadFromUDP`; no `WriteTo`/`WriteToUDP`
    call anywhere in the committed code. (Finding 2 above is about the *test's* ability to catch a
    *future* regression here, not about anything present today.)
  - `internal/door/kafka/door.go`: imports only `kgo.NewClient`, `kgo.ConsumeTopics`,
    `kgo.ConsumerGroup`, `PollFetches`, `EachRecord`/`EachError`. No `kgo.Record{}` construction, no
    `Produce`/`ProduceSync` call anywhere outside `internal/testharness`/`cmd/replay`.
  - `cmd/braind/main.go`: does not import `internal/testharness` or `cmd/replay` — confirmed by
    `go list -deps ./cmd/braind/...` showing neither in the dependency closure, so the one
    legitimate producer/writer in the repo (the test replayer) is not reachable from the shipped
    daemon.
  - **Conclusion for item 4: nothing in the committed code transmits.** The gaps found (1, 2 above)
    are about whether a future regression would be *caught*, not about present behaviour.
- **OpenTAKServer silent-client finding, rerun live**: `./scripts/testbed-up.sh` against
  `docker.io/9m2pju/opentakserver:latest` via `colima nerdctl --`. Reproduced exactly: supervisord
  spawns `opentakserver` and `cot_parser`, both exit status 1 repeatedly (every ~2-5s) after
  logging only `MediaMTX disabled` / `OpenTAKServer 1.7.13` / `Loading the database...`, until
  `gave up: opentakserver entered FATAL state, too many start retries too quickly`. Checked
  further than the build report did: `ss -tlnp` inside the container after the crash loop gives up
  shows only `nginx` (8080/8443/8446) and `eud_handler` (8089) listening — **port 8087, the CoT
  input port `scripts/testbed-up.sh` advertises for `cmd/replay -tak-addr`, never opens**, because
  the process that would own it never reaches a running state. The silent-client question is
  correctly reported as open; a real answer needs a working multi-container OpenTAKServer stack
  (Postgres/RabbitMQ per its own docs), not this single-container image. Torn down afterward with
  `scripts/testbed-down.sh`; the pre-existing, unrelated `fts` (FreeTAKServer) container noted on
  this machine was left untouched throughout.
- **G-ISO-1, independently**: `git -C ../superConductor rev-parse HEAD` = `56406a14a76c...`, matching
  both `ops/phase-2/superconductor-baseline.txt` and `CORE-IMPORT.md`. superConductor's working
  tree carries pre-existing *untracked* files (`ops/conductor/DIGEST-2026120{1..7}.md`, `STOP`,
  `scratch/`) dated 2026-12-02 through 2026-12-07 by mtime — all before this phase's builder run
  (first log timestamp 2026-12-08 21:53) and consistent with superConductor's own daily-digest
  automation from before the 2026-12-08 pause, not anything brain touched. `git ls-tree -r HEAD`
  (tracked content only) is what the gate hashes, so these untracked files don't affect the gate's
  correctness, but I note them since "nothing under `../superConductor` changed" could be read more
  broadly than the gate checks — I ran no write command against that repo (`rev-parse`, `status`
  only, both read-only; `status` was run from the `ai-root` directory, outside the gate script, to
  inspect the untracked files, and refreshes the index but writes nothing tracked).

## Anything I could not confirm

- **The live Kafka demo run** (builder's claim: "122-event patrol ... `/v1/status` showed
  `events_in:122, rejected:0`... `/v1/tracks` showed both ALPHA 1 and BRAVO 2") — I did not rerun
  `cmd/replay` against a live Redpanda container end-to-end with `braind` actually running; I
  confirmed Redpanda itself comes up cleanly and the topic creates successfully (§ above), and the
  Kafka door's decode path is exercised by `TestGateOBS2_DoorIndependence` against the same fixture
  data, but I did not independently reproduce the specific demo transcript with counters at
  exactly 122/0. Low risk: the decode path and the store's append path are both gate-tested
  directly, and 122 is just `2 callsigns × 61 reports` from the fixed patrol script, which checks
  out arithmetically (`Duration/Interval + 1 = 61` steps per callsign).
- **The Secure Enclave production path** — unverifiable from this headless, unsigned build, exactly
  as the build report says. I read `key_darwin.go` and confirm the fallback is gated on an explicit
  `allowSoftware` flag and is never silent (`Mode()` always names which path is active), but I did
  not have a signed, provisioned build to exercise the real SE branch.
- **A pre-existing, out-of-phase-2-scope isolation gap**, noticed while grepping for forbidden
  substrings repo-wide (not part of the required mutant set, and not introduced by this phase):
  `services/inference/loadout.go:14-20` still reads `~/.superconductor/loadout.json` as a fallback
  rung, even though `docs/CORE-IMPORT.md:46` records this path as already rewritten to
  `~/.brain/loadout.json`. Confirmed via `go list -deps ./cmd/braind/...` that `braind` does not
  import `services/inference`, so this is unreachable from anything phase-2 built or gates — it
  does not affect this phase's verdict. Flagging it for whoever wires in the model magazine later,
  since CLAUDE.md rule 2 is a standing rule for the whole repo, not just new code.

## Why the verdict is FAIL despite the product code reading clean

The brief is explicit: *"A gate that stays GREEN under its mutant is a FAIL of that gate, whatever
its normal result."* G-OBS-5 and (on the unprompted but directly relevant M7) G-PRD-1's static half
both stay green under a mutant that should turn them red. That is a FAIL of the gate per the
brief's own rule, independent of whether the product happens to be clean today — the whole point of
a gate is to catch the *next* regression, and right now these two would not. I did not touch
product code (none was needed — the issue is in the tests), and I did not touch
`internal/gate/gate_test.go` or `scripts/gate-prd1.sh` either, since the brief reserves test-code
changes for cases where "a gate cannot run as written" rather than runs-but-misses; these gates do
run, they just have a blind spot. Recommend: fix finding 1 and 2 above, then re-run this review's
mutants M1 and M7 to confirm RED, before re-declaring the phase-2 gate PASS.
