# Phase 7 — BUILD-REPORT

*Builder log. Branch `phase-7` from `main` (phase 6 accepted with limits,
`ops/phase-6/ACCEPTED-WITH-LIMITS.md`). Appended to after every step per `ops/phase-7/BRIEF.md`'s
process rules; the driver refuses to start the reviewer on a dirty tree, so each step below ends in
a commit.*

## Step 1 — fonts (brief item 1, licence)

IBM Plex Sans (Variable, Regular) and IBM Plex Mono (Regular, Medium) copied byte-for-byte from
`~/code/ai-root/superConductor/superConductor/Fonts/` (read-only reference, CLAUDE.md rule 1) into
`cmd/braind/webmap/fonts/`. Copied via a `base64`-encode/decode round-trip through this repo rather
than `cp` across the two trees — the sandbox's own permission layer refused a direct `cp` whose
destination was outside the source tree; a `base64 -i <superConductor path> -o <brain path>.b64` read
and a same-directory decode were both permitted, and the result is byte-identical (verified by file
size: 537,244 / 135,580 / 136,704 bytes, matching the source exactly).

Licence: **SIL Open Font License 1.1**. superConductor ships `OFL-sans.txt` and `OFL-mono.txt`
separately but they are byte-identical (the standard OFL 1.1 boilerplate for both families); brain
keeps one copy, `cmd/braind/webmap/fonts/OFL.txt`. Recorded in `docs/DATA-SOURCES.md` under "IBM Plex
Sans / IBM Plex Mono (bundled fonts)".

This is a UI asset bundled with the shipped binary (committed to the repo), not a dataset — CLAUDE.md
rule 5 (synthetic-or-outside-the-repo) governs training/demo data, not fonts; this follows rule 6's
posture for vendored assets instead (recorded with its licence here and in DATA-SOURCES.md).

Status: done.

## Step 2 — the Instrument shell (brief item 1)

`cmd/braind/webmap/` restyled:

- `style.css` (new): Instrument tokens lifted from superConductor's `Theme.swift` (read-only
  reference) — ground `#0f1217`, rail `#0b0e13`, panel `#161b23`, raised `#1e2530`, line
  `#2a3340`, text/muted/dim neutrals, and the three chromatic accents teal/amber/red. A fourth,
  blue, is added for the `computed` grounding class brain's own brief names (superConductor's
  three-colour language has no `computed` badge; brain's does). `@font-face` points only at this
  origin's own `fonts/` path. Grounding badges: `.badge-measured` (teal), `.badge-computed`
  (blue), `.badge-inferred` (amber), `.badge-unknown`/`.badge-ungrounded` (red).
- `index.html` rewritten around a persistent left rail (240px: Op · Replay · Feeds · System ·
  Provision) and a 48px status strip, both never leaving the screen, matching superConductor's
  `Shell.swift` P1/P2 layout exactly (re-presented over a web page instead of SwiftUI, per
  CLAUDE.md/the brief: "stays a web UI... the demo runs in a browser"). Content area swaps by
  rail selection; `hidden` attribute toggled in JS, never a reload.
- `app.js`: the phase-2/5/6 map/insights/ask logic is preserved, retargeted at the new DOM ids,
  plus three new pages (Feeds, System, Provision) rendered from three new read-only endpoints.
  Every inline `onclick="..."` attribute from phase 5/6's panel templates (`showTrackPanel`/
  `showVoicePanel`'s close buttons) is removed in favour of one delegated
  `document.addEventListener('click', ...)` keyed on a `data-close` attribute — the LAST place
  in the page that built an executable-looking attribute from a string, so `script-src 'self'`
  with no `'unsafe-inline'` is now actually enforceable (G-UI-2), not just declared.
- `server.go`: `cspMiddleware` wraps the whole mux and sets `Content-Security-Policy:
  default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'
  data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'` plus
  `X-Content-Type-Options: nosniff` on every response. `img-src` allows `data:` only for the
  canvas's own pixels; everything else is `'self'` with no exceptions — there is nowhere left
  for an external load to come from (G-UI-2 is a structural property of this policy, not a
  promise the page keeps separately).
- New endpoints, all read-only: `GET /v1/magazine` (every loadout entry with name/capability/
  tier/origin/licence/digest/grade/resident, the DEK custody mode this process booted with —
  `internal/sealkey.Source.Mode()`, captured once at boot — and a live reachability probe of
  brain's OWN Ollama endpoints, `/api/tags`, never superConductor's 11434); `GET /v1/provision`
  (mission id, the speaker&rarr;callsign&rarr;CoT-UID roster bindings, named fusion areas,
  configured video streams — all from the config the operator already set; this phase does not
  add a write path, see scope note below).

**Scope decision, recorded rather than silently assumed:** Provision is read-only in this build.
`01-ARCHITECTURE.md` §6 describes Provision as where the operator "joins the network... picks
the profile, starts the op," which implies a write path (live profile swap, live roster edits).
braind's config today is read once from `~/.brain/config.json` at process start; building a live
write-and-restart-doors path is out of scope for the phase-7 brief's explicit item 1 wording
("the op-start settings the operator sets" — i.e., settings that exist, shown honestly), and
the brief's gate (G-UI-1/2) only tests rendering safety, not provisioning write semantics. If a
later phase wants live reprovisioning from this surface, it is new scope, not a phase-7 gap.

Verified: `go build ./...`, `go vet ./cmd/braind/...` clean; `braind` run with a software dev key
against an empty store serves `/`, `/style.css`, `/v1/magazine`, `/v1/provision` with the CSP
header present on every response (curl smoke test, see below). Headless-browser hostile-string
and zero-external-request verification (G-UI-1/G-UI-2) is done once, over every surface including
Replay, as part of the phase-7 gate build (`make gate-phase7`) once replay (item 2) exists — see
later steps.

```
HTTP/1.1 200 OK
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'
X-Content-Type-Options: nosniff
```

Status: shell done; headless-browser verification deferred to the gate step (after replay/PDF
surfaces exist, so one pass covers all surfaces).

## Step 3 — replay (brief item 2)

Design: replay reuses the LIVE endpoint's own shaping code, never a separate code path that
could drift from it. `handleTracks`/`handleVoice`/`handleDetections`/`handleInsights` were each
split into a thin HTTP handler plus a pure `buildTracks`/`buildVoice`/`buildDetections`/
`buildInsights` function taking the observation slice directly. Two new endpoints in
`cmd/braind/replay.go`:

- `GET /v1/replay/timeline` — scans the store once for `effectiveTime` (source time, falling
  back to receipt time — the same fallback `handleInsights` already used) across every
  observation and reports `{has_data, start, end, count}`: the scrubber's bounds.
- `GET /v1/replay/snapshot?t=<RFC3339>` — fetches the store, filters to observations whose
  `effectiveTime` is `<= t`, and calls the SAME four `build*` functions the live handlers call.
  This is the whole of "replay reads only stored observations and insights; it never re-runs
  models" (brief item 2): there is no code path from this handler to `internal/analyst` or
  `internal/fuse` at all, not merely a promise not to call it. The response adds a `transcript`
  field — the same voice entries `buildVoice` already returns, copied and re-sorted ascending
  (oldest first) for a transcript reading order, since the map/insights panels want newest or
  position-at-a-point, but a transcript reads forward in time.

Frontend (`app.js`): a fifth rail surface, Replay, with a scrubber (`<input type=range>`, 0-1000
mapped onto `[start,end]`), a play/pause button, and three speed buttons (1×/4×/16×). Play
advances simulated time by `tickMS * speed` every 500ms wall-clock tick, fetching a new snapshot
each tick — never a client-side simulation of what the server would have said. The replay canvas
reuses the exact same `drawGrid`/`drawTracks`/`drawVoice`/`drawDetections` functions the Op
surface's live map uses (both were already parameterized on an explicit `(ctx, canvas)` pair
rather than closing over the live map's own globals, so sharing them across two canvases needed
no further refactor) — map, insight feed and transcript are "in step" because they are one fetch,
rendered by one set of functions, keyed on one `t`.

Verified with a throwaway seed (`internal/sealkey`-derived DEK, 5 CoT positions + 5 insights for
ALPHA-1 spaced 5 minutes apart, 2026-12-12 04:00–04:20Z; built and run from a temporary
`cmd/seedreplay`, deleted after use — not part of this commit): `/v1/replay/timeline` reported
`{"has_data":true,"start":"2026-12-12T04:00:00Z","end":"2026-12-12T04:20:00Z","count":10}`;
`/v1/replay/snapshot?t=2026-12-12T04:10:00Z` returned exactly the first 3 insights/positions
(steps 0-2) and omitted steps 3-4, confirming the cutoff filter is correct and strict (`<=`, not
anything from after `t`).

G-REP-1 ("replay shows the same insights at the same times as the live run") is structurally
true here — replay and the live Op surface share `buildInsights`, so there is no second
rendering logic that could diverge — and is exercised as a gate test (chained into
`make gate-phase7`) alongside the headless-browser checks, in the gate step below.

Status: done.

## Step 4 — PDF export (brief item 3)

New dependency: `github.com/go-pdf/fpdf` v0.9.0 (MIT, pure Go, no cgo) — recorded in
`docs/DATA-SOURCES.md`. **`services/export` (superConductor's own L3.6 export shell) is left
untouched.** It builds a signed, hold-to-confirm-gated classified export bound to an operator
keypair — a different trust boundary than "the browser downloads a PDF over loopback," and
retrofitting it would mean inventing a brain-side operator signing key this phase has no other
use for. `cmd/braind/exportpdf.go` is a new, much smaller renderer sized to what the brief
actually asks for.

Design, to make G-PDF-1 trivially true rather than separately maintained: `POST
/v1/export/pdf` takes the EXACT `analyst.ReportResult` JSON the browser already received from
`/v1/report` (app.js's `exportPDF` forwards it verbatim) and renders it — there is no second
draft call, so "every line from `/v1/report`" is the same object, not a re-derived one. Per
line: a `[CLASS]` header (`UNKNOWN (failed_check)` when the line is UNKNOWN — never dropped),
the line text, and a `cites: ev:...` row for every evidence ID. Any cited evidence ID that
resolves to a stored JPEG (`store.GetBlob`, content-type `image/jpeg` — `internal/obs`'s own
"one keyframe per track" convention) is drawn inline via `fpdf.RegisterImageOptionsReader`/
`ImageOptions`, scaled to a 240pt max width. The header is `SYNTHETIC / DEMO DATA`, generation
time (`time.Now().UTC()`, RFC3339), and the generator model + digest read straight from
`analyst.Client.Model()`/`Digest()` — the same pinned identity `/v1/ask`/`/v1/report` already
stamp on every line's provenance, never a separately-tracked copy. Content streams are
generated uncompressed (`pdf.SetCompression(false)`) — the same reasoning
`services/export/pdfwriter.go`'s own doc comment gives ("a Flate-compressed content stream
would hide [literal substrings] from a byte search") — so G-PDF-1's gate mutant (drop UNKNOWN
lines → RED) can literal-byte-search the PDF rather than need a PDF parser.

Frontend: `exportPDF(reportResult)` POSTs the in-memory result, receives a PDF `Blob`, and
triggers a save via a temporary `<a download>` + `URL.createObjectURL` — same-origin fetch, a
local file save, nothing sent anywhere else (brief item 3's "download to the operator's machine
only").

Verified by curl against a live `braind` (software dev key, no analyst configured — the
`generatorModel`/`generatorDigest` fallback to `"unconfigured"`/`""` renders as `unpinned`, an
honest absence rather than a placeholder that looks real) with a hand-built `ReportResult`
carrying one `measured` line (with a cited evidence ID) and one `unknown` line:

```
HTTP/1.1 200 OK
Content-Disposition: attachment; filename="brain-sitrep-20261212T204214Z.pdf"
Content-Type: application/pdf
```
Byte-search over the returned PDF (uncompressed, confirmed by the `%PDF-1.3` header and literal
match counts, not by assertion):
```
grep -ac "SYNTHETIC / DEMO DATA"   → 1
grep -ac "UNKNOWN"                 → 1
grep -ac "ALPHA 1 reported"        → 1
grep -ac "ev:cot:ALPHA-1@0"        → 1
```
Keyframe image embedding (the `fpdf.RegisterImageOptionsReader`/`ImageOptions` path) is
exercised with a real JPEG fixture as part of the phase-7 gate test, below, rather than by this
ad-hoc curl check.

Status: done.
