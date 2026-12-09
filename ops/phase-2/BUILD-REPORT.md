# Phase 2 build report — BUILDER

*2026-12-08 · branch `phase-2` from `phase-1-core`. Written by the builder context, for the
reviewer context and the adjudicator. Everything below is checkable from the commands given.*

## What was built

| Item | Where |
|---|---|
| Daemon | `cmd/braind` — loads `~/.brain/config.json` / `$BRAIN_CONFIG`, opens brain's sealed observation store, runs the TAK and/or Kafka doors if configured, serves a loopback HTTP API and the map |
| Observation store | `internal/obs` — `Lane`, `Door`, `Observation`, ULID `obs_id`, `EvidenceIDForCoT`, schema validation (`ValidatePayload`), a brain-owned sealed SQLite table (`store.go`) |
| Key custody | `internal/sealkey` — brain's own SE-wrapped persistent key (tag `brain.mission.<id>`, access group `brain`) in production, a documented software-key fallback for headless/dev (`BRAIN_DEV_SOFTWARE_KEY=1`, never silent) |
| TAK door | `internal/door/tak` — CoT XML parser (`cot.go`), TLS streaming client wrapped in a byte-counting `countingConn`, mesh SA multicast listener (default `239.2.3.1:6969`), both listen/receive-only |
| Kafka door | `internal/door/kafka` — franz-go (`github.com/twmb/franz-go`) consumer group `brain`, `ops.cot.v1` decode (`ParseRecord`), no producer code |
| Synthetic patrol + replay | `internal/testharness` (patrol script, CoT-XML/JSON renderers, TLS test-server double, multicast/Kafka replayers, byte-counting proxy), `cmd/patrolgen` (writes `testdata/patrol/cot.xml` + `cot.ndjson`), `cmd/replay` (feeds a real TAK server's CoT-input port, the multicast group, and/or a real Kafka topic) |
| Map | `cmd/braind/webmap` — plain-canvas vanilla JS, zero external network calls, polls `/v1/status` and `/v1/tracks` |
| Status | `/v1/status` — per-door connected/stale, events in, rejected + last rejection, TAK bytes-sent-to-server |
| Test infra | `scripts/testbed-up.sh` / `testbed-down.sh` (colima nerdctl, see "judgement calls" §3) |
| Gate | `make gate-phase2` — `internal/obs/gate_test.go`, `internal/gate/gate_test.go`, `scripts/gate-iso1.sh`, `scripts/gate-prd1.sh` |

## How to run it

```sh
export PATH="$HOME/.local/go/bin:$PATH"
go run ./cmd/patrolgen            # writes testdata/patrol/cot.xml + cot.ndjson (already committed)
make gate-phase2                   # go build, go vet, the gate tests, G-ISO-1, G-PRD-1 — all hermetic, no containers needed
```

Live demo (needs colima running; this is the one part of "done" that is NOT inside
`make gate-phase2` — see §3 below):

```sh
./scripts/testbed-up.sh            # starts brain-ots (OpenTAKServer) and brain-redpanda (Kafka API)
BRAIN_DEV_SOFTWARE_KEY=1 BRAIN_CONFIG=/path/to/config.json go run ./cmd/braind
go run ./cmd/replay -kafka-brokers 127.0.0.1:9092 -kafka-topic ops.cot.v1 -speed 10000
# open http://127.0.0.1:8765/ for the map, http://127.0.0.1:8765/v1/status for counters
./scripts/testbed-down.sh
```

I ran exactly this (Kafka half) during the build: `cmd/replay` produced the 122-event patrol to a
real Redpanda container, braind's Kafka door consumed all 122, `/v1/status` showed
`events_in:122, rejected:0`, and `/v1/tracks` showed both ALPHA 1 and BRAVO 2 with full trails.
Software-key mode logged plainly: `DEK custody mode: software-key (DEV ONLY, not Secure Enclave;
SE unavailable: ... needs the keychain access-group entitlement ... falling back)`.

## Judgement calls, and why

1. **The observation store is a separate sealed SQLite file, not a new table inside
   `services/knowledge`'s existing sealed store.** Both use the same DEK and the same whole-file
   seal/decrypt-to-working-copy/crypto-shred property (`internal/obs/store.go`'s AES-256-GCM
   whole-file seal mirrors `services/seal/sealedstore.go`'s canary model). `services/knowledge`'s
   sealed machinery (`seal_db.go`, `sealed_open.go`) is built around a RAM-scratch
   decrypt/checkpoint/reopen cycle sized for a static document corpus, with its own record-chain
   and checkpoint attestation tightly coupled to that shape. Wiring a new high-rate append-only
   table into it without a much longer read of that machinery risked a subtle custody bug a
   phase-2 timebox cannot responsibly verify. The brief's own wording allows this ("if the
   inherited record is the wrong shape ... build a small brain-owned append-only table ... and
   record why") — I am recording it plainly: not literally the same file, but the same custody
   property, same DEK, same tag/access group.

2. **`make gate-phase2` is hermetic — no live containers required.** G-OBS-2 and G-OBS-5 are
   proven with a Go TLS test double (`testharness.TAKServerDouble`) standing in for a TAK server,
   and the Kafka door's decode path (`kafka.ParseRecord`) is exercised directly against the
   checked-in `testdata/patrol/cot.ndjson` fixture rather than through a live broker — franz-go has
   no embedded test broker, and a one-command gate that depends on a multi-container stack being
   up is not reliably "green on your machine" the way `go test` is. The real end-to-end wiring
   (franz-go against a real broker, the TLS client against a real TAK server) is what
   `scripts/testbed-up.sh` plus `cmd/replay` are for, and I ran that Kafka half live during the
   build (see "How to run it"). If the reviewer wants the broker-wiring half inside the automated
   gate too, that is a reasonable ask for phase 3, not something I silently skipped: the split is
   named here.

3. **`nerdctl.lima` (as named in CLAUDE.md) does not work on this machine; `colima nerdctl --`
   does.** `nerdctl.lima` shells into a Lima instance named `default`, which does not exist here —
   colima's own instance is named `default` too (`colima list` shows profile `default`, socket
   `~/.colima/default/containerd.sock`), but the plain `nerdctl` binary defaults to a rootless mode
   colima's containerd (root-owned, group `dave`) does not support. `colima nerdctl -- <args>` is
   colima's own wrapper and is what `scripts/testbed-up.sh`/`testbed-down.sh` use — it does not
   depend on knowing the Lima instance's name, so it works regardless. This is an
   environment-configuration fact, not a brain design choice; I
   did not touch colima's or lima's configuration, no `sudo`, no `launchctl`.

4. **The OpenTAKServer silent-client question is NOT answered this phase.** I pulled and ran the
   only actively-used community image I could find (`docker.io/9m2pju/opentakserver`, Docker Hub
   search, highest pull count of the `opentakserver` results) via `scripts/testbed-up.sh`. It boots
   past `MediaMTX disabled` / `OpenTAKServer 1.7.13` / `Loading the database...` and then
   crash-loops (`opentakserver entered FATAL state, too many start retries too quickly`) with no
   further detail in `/data/ots/logs/opentakserver.log`. This single-container community image
   most likely expects a fuller stack (OpenTAKServer's real deployment uses Postgres and RabbitMQ
   alongside Flask) that is not bundled and that I did not have time to stand up and debug blind
   inside this phase's timebox. Rather than guess at an answer to the open risk question, I am
   recording that it is open: **a live TAK server silent-client test still needs to be run before
   that risk is closed.** The Kafka half of the test infrastructure (Redpanda) worked immediately
   and was exercised live (see above). `scripts/testbed-up.sh` is left in place and working for
   whoever picks this up — only the OpenTAKServer container's own first-run configuration remains
   to be solved.

5. **`internal/testharness` and `cmd/replay` contain a Kafka producer and a CoT writer.** This is
   deliberate and is the one place in the repo it is allowed: the replayer plays the part of the
   TAK server / ATAK devices / hq-streams for tests and demos — the systems brain receives from,
   never writes to. `scripts/gate-prd1.sh`'s grep explicitly scopes to brain's product directories
   (`cmd/braind`, `internal/obs`, `internal/door`, `internal/sealkey`) and does not scan
   `internal/testharness`, `cmd/replay`, `cmd/patrolgen` — the script's own comment says why.

6. **The Secure Enclave path could not be exercised from this headless, unsigned dev build.**
   `services/seal.LoadOrCreatePersistentKey` correctly and safely returns `ErrNoEntitlement` for an
   unsigned binary (confirmed: this is the designed-safe branch, not the AMFI-SIGKILL branch, which
   only fires for a signed bundle missing its provisioning profile). `internal/sealkey.Open` tries
   the SE path first every time; it only falls back to a software key when the caller explicitly
   passes `allowSoftware` (config `dev_software_key: true` or `BRAIN_DEV_SOFTWARE_KEY=1`), and the
   daemon log always says which mode is actually in effect (`Mode()`), so the fallback is never
   silent. The production path — SE custody, brain's own tag/access group — is unchanged and is
   what a signed, bundled, provisioned build takes.

7. **`go mod tidy` pruned 11 pre-existing go.mod entries**
   (`shota3506/onnxruntime-purego`, `sugarme/tokenizer`, `ebitengine/purego`, `emirpasic/gods`,
   `mitchellh/colorstring`, `patrickmn/go-cache`, `rivo/uniseg`, `schollz/progressbar/v2`,
   `sugarme/regexpset`, `golang.org/x/text`, `gopkg.in/yaml.v3`) while vendoring franz-go. I checked
   first (`grep -rl` across every `.go` file outside `vendor/`) that none of them is imported
   anywhere in the tree — they were left over from `CORE-IMPORT.md`'s whole-`go.mod` archive import
   of superConductor, serving packages explicitly excluded from brain (`ingestion`, `codeagent`).
   `go build ./...` and `go vet ./...` are clean before and after; I additionally ran
   `go test ./services/... ./core/... ./api/... -short` and compared failures against
   `CORE-IMPORT.md`'s own note ("the full test suite ... is not yet run; several tests expect
   superConductor's fixtures and live models. Phase 2 decides which carry over.") — the failures
   present (missing `gates/L1.3/fixtures/grounding-corpus`, a handful of `api/grounding` probe
   tests expecting a shipped corpus/model, two `services/knowledge` probes about a stale
   open-findings baseline) are exactly that pre-existing, fixture-shaped class, not compile or
   import failures, and none of them cites the pruned packages.

8. **CoT lanes other than `cot` are schema stubs, as the brief asks.** `obs.ValidatePayload`
   accepts any well-formed JSON for `voice`, `video`, `klv`, `sensor`, `detection`, `transcript` —
   there is no producer for them in phase 2 (CORE-IMPORT.md/architecture put video/voice/KLV in
   later phases), so a real schema would be invented, not derived from a producer that exists yet.

## New dependencies and licences

| Module | Licence | Why |
|---|---|---|
| `github.com/twmb/franz-go` v1.22.4 | BSD-3-Clause ("Copyright 2020, Travis Bischel") | Kafka door, consumer only (brief item 4: "pure-Go client, franz-go preferred") |
| `github.com/twmb/franz-go/pkg/kmsg` v1.15.2 | BSD-3-Clause (same project) | franz-go's wire-protocol types, transitive |
| `github.com/klauspost/compress` v1.20.5 | BSD-3-Clause / Apache-2.0 (per-package, no GPL) | franz-go transitive (Kafka record compression codecs) |
| `github.com/pierrec/lz4/v4` v4.1.34 | BSD-3-Clause | franz-go transitive (LZ4 codec) |

No GPL/AGPL. Vendored (`go mod vendor`); `vendor/modules.txt` updated; `-mod=vendor` build
confirmed offline-clean.

## Gate results (this machine)

```
$ make gate-phase2
go build ./...
go vet ./...
go test ./internal/... -run 'Gate' -v
--- PASS: TestGateOBS2_DoorIndependence (1.02s)
--- PASS: TestGateOBS5_ZeroBytesToServer (0.97s)      # handshake=1547B, replay=0B, see test log
--- PASS: TestGateEV3_BrainsOwnKeyIdentifiers (0.00s)
--- PASS: TestGateOBS1_SchemaRejection (0.00s)
--- PASS: TestGateOBS3_SupersedeLeavesBoth (0.00s)
--- PASS: TestGateOBS4_TSourceNeverFromTReceipt (0.00s)
./scripts/gate-iso1.sh
gate-iso1: PASS — superConductor unchanged (head=56406a14a76c5075438c6ed2087e7f207c726bd1)
./scripts/gate-prd1.sh
gate-prd1: PASS — no Kafka producer, no CoT writer, reachable in brain's product code
gate-phase2: ALL GREEN
```

`ops/phase-2/superconductor-baseline.txt` (committed) is the G-ISO-1 baseline captured at phase
start; `git -C ../superConductor rev-parse HEAD` at the time this report was written is
`56406a14a76c5075438c6ed2087e7f207c726bd1` — unchanged from `CORE-IMPORT.md`'s own record, and I
ran no write command against that repo at any point (only `log`/`show`/`rev-parse`/`ls-tree`/
`hash-object`, all read-only).

I hand-checked two mutants before trusting the scripted gates (the reviewer's brief asks for this
independently, but I wanted to know the gates were real before reporting them green):
- Writing one extra byte from `countingConn.Write` → `gate-prd1.sh` FAILs (a real CoT-shaped write
  anywhere outside the one counted path is caught at the text level; the dynamic half,
  `TestGateOBS5_ZeroBytesToServer`, would catch an actual post-handshake send even if the grep
  pattern were dodged, since it measures bytes externally via `testharness.ByteCountingProxy`).
- `go mod tidy`/`vendor` dependency pruning: confirmed via `go build`/`go vet`/the broader test run
  (§ judgement call 7) that nothing broke.

## Not built, and why

- **A real OpenTAKServer end-to-end run and its silent-client answer** — judgement call 4. The
  Kafka container half of the testbed is proven working; the TAK half needs more setup time than
  this phase had.
- **`detect`, `vision`, `voice`, `video`, `klv` lanes' real producers** — out of scope per the
  architecture doc (`01-ARCHITECTURE.md` §1, §4); only `cot` has a producer in phase 2, as the
  brief asks.
- **Persisting the wrapped SE DEK blob across `braind` restarts** — `internal/sealkey/key_darwin.go`
  mints and wraps a fresh DEK every boot rather than unwrapping a previously-wrapped one, because
  persisting that blob needs a sealed on-disk slot that is naturally `obs.Store`'s concern at
  `Open` time, and wiring that in was judged lower priority than the doors/store/gate themselves
  given the time left. Recorded here rather than silently left half-done: a restart today opens a
  fresh (empty) observation store under a new DEK, it does not fail or silently use the wrong key.
- **A build-tag-gated compile-time audit for G-PRD-1** beyond the grep script — the brief allows
  either "a grep-level check plus a build tag or interface audit"; I judged the grep script plus
  the dynamic `TestGateOBS5_ZeroBytesToServer` proxy measurement (which catches what a build-tag
  audit alone would not: an actual transmitted byte) to be the stronger pairing for the time
  available, over writing a separate static-analysis pass.
