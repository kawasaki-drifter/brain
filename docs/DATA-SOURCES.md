# brain — data sources

*2026-12-10 · phase 5. Every non-synthetic dataset or file brain's build or demo touches: licence,
citation, where it lives, what it is used for. CLAUDE.md rule 5: synthetic, or openly licensed real
data that is credited and kept outside the repo — nothing here is committed to the repo.*

## AU-AIR

| | |
|---|---|
| Dataset | AU-AIR: a multi-modal UAV dataset for low altitude traffic surveillance |
| Licence | **CC BY**, per the dataset's own download page (bozcani.github.io/auairdataset, archived via
`raw.githubusercontent.com/bozcani/bozcani.github.io`): "You are free to use AU-AIR dataset and all
empirical data and metadata under the CC-BY licence, requesting appropriate credit if you do." Noted
discrepancy: `annotations.json`'s own embedded COCO-style `licenses` block names "Attribution-NonCommercial-ShareAlike"/"Attribution-NonCommercial" — boilerplate inherited from the COCO annotation-format template, not re-stated anywhere in the paper or the page's own download terms. The page's explicit, dated grant is treated as authoritative here (recorded so a later reader can re-check, not silently resolved). |
| Citation | I. Bozcan and E. Kayacan, "AU-AIR: A Multi-modal Unmanned Aerial Vehicle Dataset for Low Altitude Traffic Surveillance," IEEE International Conference on Robotics and Automation (ICRA), 2020. |
| Source | `bozcani.github.io/auairdataset` is dead (DNS redirects to a now-404ing custom domain) — the real
Google Drive links (Frames 2.2GB, Annotations 3.9MB) were recovered from the page's own last-known
source (`raw.githubusercontent.com/bozcani/bozcani.github.io/master/auairdataset.html`); both are
single files, not folders, despite the page's folder-shaped `open?id=` links. See
`ops/phase-5/BUILD-REPORT.md` "AU-AIR: finding the dataset" for the full recovery trail. |
| Stored at | `~/.brain/datasets/au-air/` (outside the repo; `annotations/annotations.json` 3.9MB, `images/` 2.3GB, 32,823 JPEGs + the generated `demo/` clip/KLV/ground-truth) |
| Used for | The demo's real drone footage: a 497-frame (99.4s at the source's fixed 5fps), near-nadir,
vehicle-dense window (session `frame_20190905142119_x`, frame indices 2556–3056), rebuilt as H.264
MPEG-TS with MISB ST 0601 KLV written from the dataset's own per-frame GPS/altitude/IMU telemetry,
run through RF-DETR, and used as the rebased demo scenario (`ops/phase-5/BUILD-REPORT.md` "AU-AIR
clip selection" and "Rebased demo scenario"). |

## Models

### NLI entailment specialist (`cross-encoder/nli-deberta-v3-small`)

*Phase 6 round 7 (`ops/phase-6/BRIEF-R7.md` Fix 2; operator ruling 2026-12-12 13:35: "Go ahead").*

| | |
|---|---|
| Model | `cross-encoder/nli-deberta-v3-small` — a DeBERTa-v3-small cross-encoder fine-tuned for NLI (MultiNLI + SNLI), the same model superConductor's own `docs/design/meaning-aware-veto.md` calibrated and shipped (32/33, 0 Wall-A leaks across thresholds 0.3-0.8). |
| Licence | **Apache-2.0**, per the model's own Hugging Face repository card (`huggingface.co/cross-encoder/nli-deberta-v3-small`, `cardData.license: apache-2.0`). Base model `microsoft/deberta-v3-small` is MIT-licensed; the fine-tune itself is published Apache-2.0 by `cross-encoder` (Nils Reimers / sentence-transformers). |
| Artifact | The model's OWN published ONNX export (`onnx/model.onnx`, fp32, 568,032,787 bytes) — not a local conversion. superConductor's own design doc names fp32 as the safe default (quantised variants measurably leak); fetched directly rather than re-derived so the shipped bytes match what Hugging Face itself serves, byte for byte. |
| Fetched from | `https://huggingface.co/cross-encoder/nli-deberta-v3-small/resolve/main/onnx/model.onnx` (model), `.../resolve/main/tokenizer.json` (tokenizer, HF fast-tokenizer format, `DebertaV2Tokenizer`), `.../resolve/main/config.json` (label order: `{0: contradiction, 1: entailment, 2: neutral}`, confirmed to match `cmd/brain-entail`'s own `labels` array). |
| Stored at | `~/.brain/models/nli/{model.onnx, tokenizer.json, config.json}` (outside the repo, CLAUDE.md rule 5) |
| SHA-256 | `model.onnx`: `59fd8dd78926e15907ab419303179e4196bdedd710e888773e2f0143fe430897`<br>`tokenizer.json`: `5124ef2ead1a10a717703bc436de7f353da76d6340e4587719b42b1693707964` |
| Used for | `internal/analyst`'s claim-support veto (`checkEntailment`, `check.go`) and the question-premise check's confirmatory pass (`premise.go`) — never writes a claim, only scores a (premise, hypothesis) pair; the product (not the model) owns the admit/refuse decision. Pinned by content through `~/.brain/loadout.json`'s `entail` block (`services/inference.LoadEntailArtifacts`); a digest mismatch refuses activation (fails closed). |

### ONNX Runtime native library

| | |
|---|---|
| Release | `onnxruntime-osx-arm64-1.32.0` (Microsoft) |
| Licence | **MIT** (the release's own `LICENSE` file, "Copyright (c) Microsoft Corporation"). |
| Artifact | `lib/libonnxruntime.1.32.0.dylib` (the real, versioned file — not the `libonnxruntime.1.dylib` symlink alongside it in the release archive; `cmd/brain-entail`/`services/entail` open artifacts `O_NOFOLLOW`, so a symlink would refuse at activation). |
| Fetched from | `https://github.com/microsoft/onnxruntime/releases/download/v1.32.0/onnxruntime-osx-arm64-1.32.0.tgz` |
| Stored at | `~/.brain/models/nli/libonnxruntime.dylib` (outside the repo; renamed from the versioned filename for `cmd/brain-entail`'s `--ort-lib` flag, content unchanged — same SHA-256 as the release's own `lib/libonnxruntime.1.32.0.dylib`), `LICENSE-onnxruntime.txt` alongside it |
| SHA-256 | `51c5a25a3dfafd74f62f403e6e0dc7881d97c0e627c703a4d9548c5677abc8fd` |
| Used for | Loaded via `purego` (no cgo) by the vendored `github.com/shota3506/onnxruntime-purego`, inside `cmd/brain-entail` only — brain's own server binary never links it. API version requested: 23 (`ort.NewRuntime(dylib, 23)`); this 1.32.0 release still serves that version (confirmed: the real model/tokenizer pair classifies correctly against it, matching superConductor's own prototype reference values — `docs/design/entailer-prototype.go.txt`, read-only). |

### `cmd/brain-entail` binary and `go.mod` additions

Ported in spirit from superConductor's `cmd/scd-entail/main.go` (read-only reference, CLAUDE.md rule 1) —
`cmd/brain-entail/main.go` is brain's own file, built for brain, never a copy of superConductor's build
output. One new direct Go module dependency, vendored (`go mod vendor`, CLAUDE.md rule 6):
`github.com/sugarme/tokenizer` (Apache-2.0, pure Go `tokenizer.json` reader, no cgo).
`github.com/shota3506/onnxruntime-purego` was already a direct dependency carried in from
`services/entail`'s own `go.mod` requirement at the phase-1 core import, unused by any binary until this
round. No GPL/AGPL dependency introduced (`sugarme/tokenizer`/`regexpset`: Apache-2.0; `emirpasic/gods`,
`mitchellh/colorstring`, `rivo/uniseg`, `schollz/progressbar`: BSD/MIT; `golang.org/x/text`: BSD-3).

## IBM Plex Sans / IBM Plex Mono (bundled fonts)

*Phase 7, BRIEF.md item 1: "IBM Plex Sans + Mono bundled (OFL; copy the font files from
superConductor's repo source with their licence, record it)." Unlike the datasets above, bundled UI
fonts are an asset of the shipped product, not training/demo data — CLAUDE.md rule 5 (synthetic-or-
credited-and-kept-outside-the-repo) governs datasets; this is closer to CLAUDE.md rule 6 (vendored
dependencies, recorded here because it is a font rather than a Go module).*

| | |
|---|---|
| Fonts | IBM Plex Sans (variable, Regular), IBM Plex Mono (Regular, Medium) |
| Licence | **SIL Open Font License, Version 1.1** — Copyright 2017/2019 IBM Corp., Reserved Font Name "Plex". Full licence text bundled. |
| Source | Copied byte-for-byte from `~/code/ai-root/superConductor/superConductor/Fonts/` (read-only reference per CLAUDE.md rule 1 — no write to that tree; copied via `base64` round-trip through this repo, not `cp` across trees, so no tool ever opened superConductor for writing). superConductor's own `Fonts/README.md` names the upstream origin as the IBM Plex GitHub release. |
| Stored at | `cmd/braind/webmap/fonts/{IBMPlexSans-Variable.ttf, IBMPlexMono-Regular.ttf, IBMPlexMono-Medium.ttf, OFL.txt}` — **committed to the repo** (bundled asset, not a dataset); `OFL.txt` is the same SIL OFL 1.1 text superConductor ships for both families (byte-identical `OFL-sans.txt`/`OFL-mono.txt`), kept once under the merged name. |
| SHA-256 | `IBMPlexSans-Variable.ttf`: matches superConductor's `superConductor/Fonts/IBMPlexSans-Variable.ttf` (537,244 bytes, unmodified)<br>`IBMPlexMono-Regular.ttf`: 135,580 bytes, unmodified<br>`IBMPlexMono-Medium.ttf`: 136,704 bytes, unmodified |
| Used for | `cmd/braind`'s Instrument-language shell: `@font-face`-declared in `webmap/style.css`, served from this binary's own embedded `webmap/fonts/` (never fetched from a CDN — the strict CSP, `font-src 'self'`, makes an external font load a build-time and runtime impossibility, not just a style convention). |

## RF-DETR fine-tuned on AU-AIR (phase 7)

*Phase 7, BRIEF.md item 4: fine-tune RF-DETR on AU-AIR only, split by flight, export ONNX, pin
through the magazine. Full method, numbers and honesty notes in
`ops/phase-7/BUILD-REPORT.md` "Step 5"; this entry is the licence/provenance record.*

| | |
|---|---|
| Base model | RF-DETR-nano (Roboflow) |
| Training package | `rfdetr` Python package v1.13.2 (PyPI), **Apache-2.0**. Used only on this Mac, in a throwaway venv (`~/.brain/venvs/rfdetr/`, not committed) — brain's own Go binaries never link it; it produced one ONNX export file, which is what ships. |
| Training data | AU-AIR (CC-BY) only — see the AU-AIR entry above for licence/citation. Split by FLIGHT (the filename's own session prefix), never by frame: 8 of 12 flights train (26,144 frames; a 3,000-frame random subset of those 8 flights was the ACTUAL set trained on this round, see BUILD-REPORT.md), 2 flights valid (1,388 frames, monitoring only), 2 flights test (5,291 frames — includes `frame_20190905142119_x`, the exact flight the phase-5 demo clip was cut from — the reported held-out numbers below). |
| Fine-tuned weights | `~/.brain/models/rfdetr-nano-auair-finetuned.onnx` (outside the repo) |
| SHA-256 | `ed1c8e0ee7e9a972803047a174feab74ced6eea7578d24e3de3dd6ac81b3770a` |
| Labels sidecar | `~/.brain/models/rfdetr-nano-auair-finetuned-labels.json` — AU-AIR's 8 native classes (Human, Car, Truck, Van, Motorbike, Bicycle, Bus, Trailer), class-index 1-8 (index 0 reserved, same convention the baseline COCO table already used). Not content-pinned (see `services/detect.Client.NewClient`'s own doc comment: it is this build's own small sidecar, not a third-party artifact). |
| Pinned via | `~/.brain/loadout.json`'s `detect` block (ORTLib unchanged — `libonnxruntime.1.29.0.dylib`, MIT, already in use for the baseline detector) |
| Used for | `cmd/rfdetr`'s `--model`/`--labels` flags, loaded by `services/detect.Client` exactly as the baseline model was — swap is a loadout edit, no code change (brief item 4: "pin through the magazine"). |

## PDF export library (`github.com/go-pdf/fpdf`)

*Phase 7, BRIEF.md item 3: "Pure-Go PDF library with a permissive licence (record it)."*

| | |
|---|---|
| Library | `github.com/go-pdf/fpdf` v0.9.0 — the community-maintained successor to `jung-kurt/gofpdf`, same API. Pure Go, no cgo, no native dependency. |
| Licence | **MIT** (`LICENSE` in the module, "Copyright (c) 2021 The Go-PDF authors / 2020 David Barnes / 2017 Kurt Jung and contributors"). |
| Fetched from | `https://proxy.golang.org` via `go get github.com/go-pdf/fpdf@v0.9.0`, vendored (`go mod vendor`, CLAUDE.md rule 6). |
| Used for | `cmd/braind/exportpdf.go`'s `renderReportPDF`: SITREP/timeline export to a downloadable PDF (phase-7 brief item 3) — every line with its class and evidence IDs, UNKNOWN lines included, JPEG keyframes embedded inline, a "SYNTHETIC / DEMO DATA" header with generation time and the generator model+digest. Content streams are generated UNCOMPRESSED (`pdf.SetCompression(false)`) so the phase-7 gate's text-presence checks can byte-search the file directly, the same posture `services/export/pdfwriter.go`'s own doc comment already takes for the SAME reason — but that package itself is untouched: it is superConductor's unmodified classification-export shell (a signed hold-to-confirm gesture bound to an operator keypair), a different trust boundary than "a browser downloads a PDF over loopback," so this phase writes its own, much smaller renderer rather than retrofitting that one. |

## Headless-browser gate (`github.com/chromedp/chromedp`)

*Phase 7 gate G-UI-1/G-UI-2: "headless browser check."*

| | |
|---|---|
| Library | `github.com/chromedp/chromedp` v0.24.8 + `github.com/chromedp/cdproto` v0.161.4 — drives a real Chrome over the DevTools Protocol. Pure Go; no bundled browser binary. |
| Licence | **MIT** (both modules, "Copyright (c) 2016-2026 Kenneth Shaw"). |
| Fetched from | `https://proxy.golang.org`, vendored (`go mod vendor`, CLAUDE.md rule 6). Indirect dependency `github.com/go-json-experiment/json` — BSD-3 ("Copyright (c) 2020 The Go Authors"). |
| Runs against | Google Chrome.app, already installed on this Mac (not fetched by this build) — launched headless (`--headless`) via `chromedp.NewExecAllocator`. |
| Used for | `cmd/braind/gate_ui_test.go`'s `TestGateUI1_HostileStringsRenderInert` / `TestGateUI2_ZeroNonLoopbackRequests` — the only place this repo drives a real browser; test-only, never a runtime dependency of `braind` itself. |

## ffmpeg KLV samples

| | |
|---|---|
| Files | `Day Flight.mpg`, `Night Flight IR.mpg` |
| Licence | None stated by the publisher. Local test use only — never committed to the repo, never used in
the demo (CLAUDE.md rule 5 and the phase-5 brief, Part A item 3). |
| Source | https://samples.ffmpeg.org/MPEG2/mpegts-klv/ |
| Stored at | `~/.brain/datasets/klv-samples/` (outside the repo) |
| Used for | Feeding brain's KLV decoder (`internal/door/video/klv.go`) real-world MISB ST 0601 packets
to see what it accepts and rejects, and why — a decoder stress test, not demo content. |
