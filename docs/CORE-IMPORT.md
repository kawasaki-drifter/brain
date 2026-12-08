# brain — core import record

*2026-12-08 · phase 1. The superConductor core packages brain is built on, where they came from, and every change
made on the way in. Until the shared module is extracted (`00-PRODUCT.md` Open 4), this file is the seam.*

## Source

| | |
|---|---|
| Repository | `~/code/ai-root/superConductor` (read only; superConductor is paused and was not modified) |
| Commit | `main` @ `56406a14a76c5075438c6ed2087e7f207c726bd1` ("OPS: PAUSED at the operator's word") |
| Method | `git archive 56406a14a api services core go.mod go.sum vendor` extracted into this repo |
| Module path | `superconductor` → `brain` (every import rewritten) |
| Toolchain | go 1.26.4 darwin/arm64; `vendor/` carried so the build is offline |

The magazine work is on superConductor `main` (the `feature/magazine` branch differs from `main` only in
documents), so it is in this import.

## What came in

| Layer | Packages | Lines (non-test Go) |
|---|---|---|
| L0 / custody | `core/*` (artefact, auth, bundlepath, capability, cryptoshred, dekblob, heal, opaque, repair-broker, supervisor, updater, wallablate), `services/seal` (Secure Enclave–wrapped DEK, `seal_darwin.go`) | ~3,600 |
| L1 | `services/router`, `services/inference` (loadout, digest pinning, magazine substrate, Ollama) | ~3,800 |
| L2 | `api/envelope`, `api/wire`, `api/grounding`, `services/entail`, `services/knowledge` (record chain, sealed open, store), `services/rerank` | ~21,400 |
| L3 | `services/agent` (report assembly, cited-or-UNKNOWN), `services/guard`, `services/sandbox`, `services/export`, `services/classification`, `services/operator`, `services/plugin`, `api/prompts` | ~6,200 |
| Total | | **34,649** |

## What was left out, and why

| Left out | Why |
|---|---|
| `services/codeagent` | The Code surface is mothballed in superConductor (2026-12-05) and has no role in brain. |
| `cmd/*` (scd, superd, scd-entail, scd-recover …) | The daemons are product-specific. brain writes its own `cmd/` against these packages; superConductor's are the reference. |
| `superConductor/` Swift app, `superConductorRecovery/` | The Instrument shell is re-presented over brain's surfaces in phase 7, imported then. |
| `gates/`, `eval/`, `ops/`, `docs/` | superConductor's own evidence and constitution. brain's gates are authored for brain. |
| `ingestion/` (Docling path) | brain ingests streams, not PDFs. Op documents can reuse it later if wanted. |

## Isolation edits (the only non-mechanical changes)

brain and superConductor run on the same Mac. These edits stop brain reading or writing superConductor's state:

| Was | Now | Where |
|---|---|---|
| `SC_*` environment variables (8 files) | `BRAIN_*` | `os.Getenv` call sites in api/services/core |
| `~/.superconductor/loadout.json` | `~/.brain/loadout.json` | `services/inference/loadout.go` |
| `~/Library/Application Support/superConductor/run` | `~/Library/Application Support/brain/run` | `core/bundlepath/bundlepath.go` |
| seal commitment sentinel `superconductor: a mission …` | `brain: a mission …` | `services/knowledge/seal_commitment.go` |

The Secure Enclave key tag and keychain access group are not hard-coded in `services/seal`; the caller passes
them. brain's `cmd/` must pass its own (brain tag, brain access group) — never superConductor's. That is a
gate property for phase 2.

Not changed, deliberately: superConductor-specific vocabulary inside `api/grounding/support.go` and the
export renderer's product name. They are domain words, not state, and are reviewed when those packages are
first exercised by brain.

## Verification at import

- `go build ./...` — clean.
- `go vet ./...` — clean.
- `go test -short` on `core/...`, `services/seal`, `services/inference`, `services/router`, `api/envelope` — pass.
- The full test suite (knowledge, grounding, agent) is not yet run; several tests expect superConductor's
  fixtures and live models. Phase 2 decides which carry over.
