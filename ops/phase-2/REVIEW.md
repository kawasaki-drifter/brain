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
