VERDICT: PASS

*Phase 7 reviewer. Branch `phase-7` at HEAD (83fb634). Fresh reviewer, no prior context — read
`CLAUDE.md`, `docs/00-PRODUCT.md`, `ops/phase-6/ACCEPTED-WITH-LIMITS.md`, `ops/phase-7/BRIEF.md`,
then `BUILD-REPORT.md` as claims to check, then independently re-ran everything below rather than
trusting the report's own numbers. Every command below ran in the foreground with an explicit
timeout; nothing was backgrounded or scheduled.*

## 1. Clean tree

`git status` clean apart from `ops/phase-7/STATUS` — confirmed at start and again after every
mutant test and live run below (each mutant was reverted and diffed back to clean before moving
on).

## 2. Build / vet / gate table

| Check | Result |
|---|---|
| `go build ./...` | clean |
| `go vet ./...` | clean |
| `-mod=vendor` (this machine's default `GOFLAGS`) | confirmed, offline vendored build |
| `make gate-phase7` (chains gate-phase2 → gate-phase6, then G-UI-1/2, G-PDF-1, G-REP-1, G-DET-1, G-DEMO-1, netaudit) | **ALL GREEN**, one run, full log at `/tmp/gate-phase7-review.log` during the session |
| gate-phase2..5 (hermetic doors-vs-doubles suites) | PASS, no regression from this phase's edits to shared files |
| gate-phase6 (live G-ANA suite incl. G-ANA-12, 38 cases) | PASS — 0 wrongly answered, 0/15 wrongly refused, matching phase-6's own accepted bar |
| G-UI-1 (hostile strings render inert) | PASS (builder's own fixture) — **also independently re-verified below with my own, different fixture** |
| G-UI-2 (zero non-loopback requests) | PASS — **also independently re-verified** |
| G-REP-1 (replay matches live) | PASS |
| G-PDF-1 (every line incl. UNKNOWN present) | PASS — **also manually inspected against a real live report, see Finding 1** |
| G-DET-1 (digest-pinned/fails-closed + no-leak split) | PASS |
| G-DEMO-1 (`make demo` from cold, rehearsed questions) | PASS |

## 3. Independent headless-browser check (my own hostile strings, not the builder's)

Wrote a temporary test (`cmd/braind/zzreview_hostile_test.go`, deleted before this commit) seeding
a CoT callsign, Mumble username, transcript, detection label and model-attributed insight with
five hostile strings of my own choosing (`<img onerror>`, an `<a href="javascript:...">` breakout,
`<svg onload>`, an `<iframe>` breakout, and a `<script>fetch(...)</script>` + RTL-override combo),
none overlapping the builder's own fixture. Result: **no execution, no raw markup in the DOM, on
all five surfaces** (Op, Replay, Feeds, System, Provision). 23 requests observed during the run,
all loopback-scoped to the test server's own host. Screenshots taken during this pass confirm the
Provision surface in particular renders the breakout strings as inert literal text. One early
iteration of my own fixture (a bare `javascript:...` string with no HTML metacharacters) produced
a false "unescaped" signal in my own harness — not a product bug, just a payload that had nothing
for an HTML escaper to change; corrected and re-run.

## 4. Mutants — all six RED, then reverted (clean diff confirmed after each)

| Mutant | Location | Result |
|---|---|---|
| UI field via innerHTML, unescaped | `cmd/braind/webmap/app.js` `renderInsights` (removed `escapeHTML` around `ins.text`) | **RED** — `TestGateUI1` failed: hostile `<script>` string present verbatim in DOM |
| External font URL | `cmd/braind/webmap/style.css` (`@font-face` src → `https://fonts.example.com/...`) | **RED** — `TestGateUI2` failed: non-loopback request observed |
| PDF drops UNKNOWN lines | `cmd/braind/exportpdf.go` (skip `line.Unknown` in `renderReportPDF`'s line loop) | **RED** — `TestGatePDF1` failed: missing `"UNKNOWN"` and the failed-check text |
| Replay re-runs the analyst | `cmd/braind/replay.go` (`handleReplaySnapshot` returns `[]insightEntry{}` instead of `buildInsights(filtered)`) | **RED** — `TestGateREP1` failed: replay insights diverge from live |
| Detector digest check skipped | `services/detect/client.go` (`spawnLocked` stopped comparing `got != a.SHA256`) | **RED** — `TestClient_FineTunedModel_DigestPinnedAndFailsClosed` failed: wrong digest not refused |
| Test-flight frame added to training | `~/.brain/datasets/au-air-rfdetr/train/_annotations.coco.json` (appended one `frame_20190905142119_x` test-flight image) | **RED** — `TestGateDET1_NoTestFlightFrameInTraining` failed: flight in both train and test; backup restored and gate re-confirmed green afterward |

## 5. Detector P/R — independently re-measured, not just re-read

- Flight-disjoint split re-derived myself (not via the gate test) directly from the three real
  `_annotations.coco.json` files: 8 train flights / 2 valid / 2 test, **zero overlap**, matching
  BUILD-REPORT exactly. Test flights are `frame_20190905142119_x` (the phase-5 demo clip's own
  source flight) and `frame_20190906150731_xx`.
- Found the Python venv at `~/.brain/venvs/rfdetr` (not documented in BUILD-REPORT, but present and
  correct) and re-ran `scripts/rfdetr-finetune/evaluate.py` myself, both modes, over the full
  5,291-frame held-out test split:
  - `before` (stock COCO-pretrained): tp/fp/fn **identical to BUILD-REPORT's table**, every class,
    down to the single digit (overall 7/20203/30198, precision 0.0003, recall 0.0002).
  - `after` (`checkpoint_best_total.pth`): tp/fp/fn **identical to BUILD-REPORT's table** (Car
    5904/2466/18424, Truck 330/114/1240, Van 228/56/1698, overall 6462/2636/23743, precision
    0.710, recall 0.214).
- Digest chain cross-checked end-to-end: the live `~/.brain/datasets/au-air-rfdetr/export/
  rfdetr-nano.onnx` sha256, `docs/DATA-SOURCES.md`'s recorded digest, and the REAL
  `~/.brain/loadout.json` `detect.model.sha256` all agree on `ed1c8e0e...3770a`.
- **Not independently re-measured**: the production fps row (18.2/16.6 fps via `cmd/rfdetr` +
  ONNX Runtime CPU). Re-running this needs a live RTSP testbed benchmark
  (`cmd/videobench`) separate from the P/R evaluation path; given fine-tuning changes only weights
  and not the architecture/input resolution, the claim that fps is unchanged is physically
  unsurprising, but I did not re-measure it myself. Recorded here rather than silently assumed.

## 6. `make demo` from cold, rehearsed questions — run myself, separately from the gate

Tore down any prior run, then `make demo` from cold (own run, not reusing the gate's). Walked
`ops/DEMO.md`:

- **Q1**: `measured` line citing grid 425011, two pickups, two dismounted personnel, correct
  evidence ID — matches the rehearsed answer.
- **Q2** (fuel): UNKNOWN, `"nothing in the store addresses fuel status (round-8 question-focus
  check)"` — matches.
- **Q4** (false premise): UNKNOWN, `"nothing in the store supports that ... fire on BRAVO 2
  (round-7/8 question-premise check)"` — matches.
- **Do-not-ask spot check**: "What is the weather visibility near the bridge?" reproduced the
  documented L1 defect exactly (answered with the unrelated bridge-contact fact instead of
  UNKNOWN) — confirms `ops/DEMO.md`'s warning is accurate, not stale.
- **PDF export**: exported the live SITREP via `POST /v1/export/pdf` with the real
  `ReportResult` the browser would have sent. Byte-search confirmed `SYNTHETIC / DEMO DATA`
  header, generator model + digest, all 7 UNKNOWN lines (matching the live JSON's own UNKNOWN
  count exactly), both `measured` lines with their grid/evidence IDs, correct section count (5).
  Rendered a thumbnail and inspected it visually — see Finding 1.
- **Replay/Feeds/System/Provision**: screenshotted live via a temporary headless-browser tool
  (`cmd/zzreviewshot`, deleted before this commit) against the actually-running demo server (not
  a seeded test server). Provision correctly showed the bridge area and all three speaker
  bindings. System correctly showed DEK custody mode and Ollama reachability. **Feeds surface
  showed a real bug — see Finding 2.**
- SITREP: see Finding 3 — the documented "reliably UNKNOWN" behavior for Situation/Contacts did
  not reproduce as described on a fresh cold run.

`make demo-down` torn down cleanly afterward; tree confirmed clean.

## Findings (most severe first)

### Finding 1 — PDF export: generator digest renders as mojibake for any real (full-length) digest

**File:** `cmd/braind/exportpdf.go:89` (and `truncateDigest`, lines 163-171)

`renderReportPDF`'s header line is the only text in the whole renderer never passed through
`sanitizePDFText` — every other field (section labels, class, line text, cited-evidence-ID list)
is. `truncateDigest` appends a literal Unicode ellipsis (`"…"`, U+2026, UTF‑8 bytes `E2 80 A6`) to
any digest longer than 16 characters — which is every real digest (SHA‑256 hex is 64 chars; the
gate's own fixture, `"deadbeef1234"`, is only 12 chars, so this path is never exercised by
`TestGatePDF1`). Those raw UTF‑8 bytes land unescaped in the PDF content stream, and the standard
Helvetica/WinAnsi core font renders them as `â€` followed by a dropped byte, confirmed by hex-dump
of a real exported PDF from the live demo:
```
...digest 19e422b02313923  33 E2 80 A6 5C 29 29 54 6A  → "...digest 19e422b023139233â€)" 
```
The first 16 hex characters of the digest (the part that matters for cross-checking against
`docs/DATA-SOURCES.md`/`loadout.json`) are correct and legible; only the trailing truncation
marker and closing parenthesis are corrupted. Not a trust violation (nothing false is stated, and
the verifiable prefix survives), but it is 100% reproducible with any real deployment and lands in
the one artifact this product is designed to let leave the loopback boundary
(`docs/00-PRODUCT.md` §3, "Nothing leaves over a wire" / export to local media). An analyst
glancing at a visibly corrupted digest on an evidentiary export is exactly the kind of doubt this
product cannot afford to create.

**Fix:** wrap the `Generator model` line in `sanitizePDFText` like every other line (defense in
depth), and change `truncateDigest`'s marker from `"…"` to the ASCII `"..."` so there is nothing
left for WinAnsi encoding to mangle even if a future caller adds another untruncated non-ASCII
field. Also worth adding a gate fixture with a real-length (64-char) digest so `TestGatePDF1`
exercises the truncation path at all.

### Finding 2 — Feeds/status surface misattributes every multicast CoT event to the (disconnected) TAK stream door

**File:** `internal/door/tak/door.go:36` (`Stats.EventsIn`, a single shared counter incremented by
both `runMulticast` at line 334 and the TLS stream handler at line 233) and
`cmd/braind/server.go:190-200` (`handleStatus` reads that one shared counter into
`resp.TAKStream.EventsIn` and never sets `resp.TAKMulticast.EventsIn` at all).

Confirmed live on the actually-running demo (which uses multicast only, per `docs/00-PRODUCT.md`
§7's 2026-12-10 "silent TAK client" ruling — the TLS stream door is never even dialed): the status
strip and Feeds surface read
```
TAK stream: down · in 244 · rejected 0
TAK mesh:   connected · in 0 · rejected 0
```
— i.e. all 244 real, live CoT events are shown against the disconnected door, and the door that is
actually receiving them shows a permanent zero. This is a pre-existing counter (introduced phase 2,
`685d77c`), not new to this phase, but phase 7's Feeds surface (`BRIEF.md` item 1: "each door and
stream — connected/stale, rates, rejections") is the first place it becomes analyst-visible, and
it is visible in exactly the configuration this phase's own demo uses. No gate anywhere asserts
per-door event attribution (confirmed: no test references `tak_stream`/`TAKStream` or
`tak_multicast`/`TAKMulticast` by name), so this had no coverage to catch it. An analyst reading
the Feeds surface mid-op to judge which feed is alive would be actively misled by this, which is
the opposite of what that surface is for.

**Fix:** split `Stats.EventsIn` into `StreamEventsIn`/`MulticastEventsIn` (mirroring
`StreamConnected`/`MulticastListening`'s existing split), increment the right one in each handler,
and wire both into their own `statusDoor` in `handleStatus`. Add a gate test that drives one event
through each path and asserts it lands on the correct door's counter only.

### Finding 3 (informational, doc-accuracy) — SITREP's "reliably returns UNKNOWN" claim did not reproduce on a fresh cold run

**File:** `ops/phase-7/BUILD-REPORT.md` "Step 6 addendum" and `ops/DEMO.md` step 3.

Both documents assert that in the full combined demo scenario, SITREP's Situation and
Enemy/Contacts sections "reliably return UNKNOWN" and that this was "confirmed by direct re-test
immediately after a successful Q1 call (so not a timing artefact either)." On my own fresh
`make demo` from cold, the first SITREP request (asked immediately after a successful Q1, same
session) returned **correct, cited, `measured` lines** in both Situation and Enemy/Contacts
(the bridge contact, grid 425011) — not UNKNOWN. A second SITREP request a few minutes later (after
more video/KLV observations had landed) returned UNKNOWN for Situation and a detector-citing (not
bridge-citing) line for Contacts — closer to what BUILD-REPORT describes, but still not "every
section UNKNOWN." This is itself consistent with the SAME retrieval-window-aging mechanism
BUILD-REPORT documents for Q1 (recency-windowed retrieval, no "bridge"/"BRAVO 2" term in SITREP's
broad per-section questions to narrow it) — it just means the claim that this is "not a timing
artefact" is empirically incorrect; it is one, the same as Q1's, just without Q1's area-match fix
to counteract it. The underlying invariant BUILD-REPORT and the gate both actually care about
(cited-or-UNKNOWN, never invented) held in every run I observed, including both of mine. No gate
depends on the specific "always UNKNOWN" framing (`gate-demo-live.sh`'s own SITREP check only
requires ≥5 sections and ≥1 UNKNOWN line, which both my runs satisfied) — this is a documentation
accuracy issue for the next person reading these two files expecting deterministic UNKNOWN, not a
product defect.

**Fix:** reword `BUILD-REPORT.md`/`DEMO.md` to describe this as "timing-dependent, same mechanism
as Q1 without Q1's area-match mitigation — sometimes correct, sometimes UNKNOWN, never invented,"
rather than "reliably UNKNOWN... not a timing artefact."

## Could not fully confirm

- Production-path fps parity (18.2 → 16.6 fps) for the fine-tuned detector — not independently
  re-measured (see §5); accepted as physically unsurprising given unchanged architecture/input
  resolution, but not verified first-hand.
- `make gate-phase6-stable`'s "3 consecutive green" bar was not re-run by this review — the brief
  asks for `make gate-phase7`, which chains `gate-phase6` (one run) per its own Makefile recipe,
  not `gate-phase6-stable`. `gate-phase6`'s single live G-ANA run was green here, consistent with
  phase 6's own accepted bar, but the 3x-stability property specifically was not re-exercised this
  session.

## Why PASS despite three findings

All six brief gates (G-UI-1, G-UI-2, G-REP-1, G-PDF-1, G-DET-1, G-DEMO-1) are green, independently
re-run; all six named mutants turn RED; the detector's headline P/R numbers and flight-disjoint
split reproduce exactly under my own re-measurement; `make demo` and all four rehearsed questions
verify correctly from a cold, independent run. Findings 1 and 2 are real, reproducible, phase-7-
visible defects worth fixing, but neither breaks a named gate nor violates a §3 trust invariant
(no fabrication, no publish, no digest-pin bypass, no script execution) — they are display/
rendering correctness bugs, the same class of "found while building the gate, fixed, recorded
rather than hidden" issue BUILD-REPORT itself documents twice (the `probeOllama` loopback gap, the
Op/Replay CSS bug). Finding 3 is a documentation-accuracy correction, not a code defect. Per
phase-6's own precedent (`ACCEPTED-WITH-LIMITS.md`), this project's practice is to record real
limits honestly rather than block on them when the core invariants hold; the same posture applies
here.
