VERDICT: FAIL

*2026-12-10 · reviewer context, phase-5 branch, HEAD `71cd7d9`. Everything below was re-run by hand on
this machine; commands are given so any line can be reproduced.*

## 1. Repo hygiene

| Check | Result |
|---|---|
| `git status` | clean (nothing to commit; `ops/phase-5/STATUS` already committed, not dirty) — PASS |
| No dataset/KLV-sample/model-weight files committed | PASS — grepped tracked tree for jpg/mpg/onnx/bin/weights; only `testdata/video/clip.ts` (788K) and `testdata/video/ground_truth.json` (76K), both pre-existing **synthetic** phase-4 fixtures (`git log` shows them added in `ebd2cfe`, phase 4), unrelated to this phase's AU-AIR/KLV-sample work. AU-AIR (`~/.brain/datasets/au-air/`, 2.3GB) and the ffmpeg KLV samples (`~/.brain/datasets/klv-samples/`) are correctly outside the repo. |

## 2. Build / vet / gate

| Check | Result |
|---|---|
| `go build ./...` | PASS |
| `go vet ./...` | PASS |
| `go build -mod=vendor ./...` | PASS |
| `gofmt -l` on every file touched this phase | clean |
| `make gate-phase5` (chains gate-phase2→3→4→5, testbed up) | **ALL GREEN**, including the live RTSP/mediamtx check and the live Ollama VLM call (`qwen2.5vl:7b` reachable at `127.0.0.1:11435`, confirmed via `/api/tags`) |
| `go test ./...` | Same pre-existing `services/knowledge` P43/P48 probe failures and the standalone (non-`make`) `TestLiveVID3` failure BUILD-REPORT.md already names. Reproduced identically on `main` (`b5be174`) in a throwaway worktree — confirmed unrelated to this phase. |

## 3. Mutants (throwaway worktree `/tmp/brain-mutant-review`, removed after)

| # | Mutant | Expected gate | Result |
|---|---|---|---|
| F1 | `fused.go`: drop the time-gap filter from the track join loop | G-FUS-2 | **RED** — `vehicles_out_of_window` subtest fails, fuses a contact 10 minutes out |
| F2 | `fused.go`: hardcode `primary.distM = 42.0` after sorting | G-FUS-1 | **RED** — `Join.DistanceM = 42.0, want ~59.9` |
| F3 | `evidencecheck.go`: `continue` instead of refusing when a cited ID doesn't resolve | G-FUS-3 (G-EV-1) | **RED** — "G-EV-1 mutant (missing evidence ID) was not refused" |
| F4 | `evidencecheck.go`: `if false` around the `checkNamedTokens` call | G-FUS-3 (G-EV-2) | **RED** — "G-EV-2 mutant (grid not in evidence) was not refused" |
| F5 | `vlm.go`: `Class: obs.ClassMeasured` instead of `ClassInferred` on the keyframe insight | G-FUS-4 | **RED** — `VLM description class = "measured", want "inferred"` (exercised the real live Ollama call) |
| F6 | `vlm.go` `DescribeKeyframe`: fold `untrustedContext` into the system-prompt string instead of the user turn | G-FUS-4 | **NOT RED — see Finding 1** |
| F7 | `vlm.go` `NewVLMClient`: skip the loopback-host check | G-NET-1 | **RED** — `TestNewVLMClient_RefusesNonLoopback` fails (netaudit-scope.sh itself stays green, as expected: G-NET-1 is explicitly "code-enforced + test-asserted," and the mutant only breaks the code-side check, not the structural call-site audit) |
| F8 | `rules.go` `areaEntryRule`: drop the `distanceM(...) > a.RadiusM` guard | G-FUS-5 | **RED** — `"area_entry fired for a track OUTSIDE the area (mutant F8's shape)"` |
| F9 (own) | `evidencecheck.go`: `if false` around the `checkTimeWindow` call (§4.3 point 2) | *(no gate names this)* | **NOT RED — see Finding 2** |

Each mutant was applied in isolation in a throwaway worktree (`git worktree add -b review-mutants-phase5 /tmp/brain-mutant-review phase-5`), confirmed to compile, run against the smallest test that should catch it, then reverted with `git checkout --` before the next; the worktree and its branch were deleted at the end. 7 of 9 went RED as required.

## 4. AU-AIR re-measurement

Ran `cmd/auairgen -bench` myself against the dataset already staged at `~/.brain/datasets/au-air/` (frames + annotations present, 2.3GB + 25MB):

```
auairgen bench: frames=497 tp=1127 fp=2318 fn=2884 precision=0.327 recall=0.281 fps=13.75 elapsed=36.2s
```

Matches BUILD-REPORT.md's `precision=0.327 recall=0.281` exactly; fps (13.75 vs. reported 14.16) is within normal run-to-run variance for a 35s CPU-bound benchmark on a shared machine — not a discrepancy worth flagging.

**KLV from AU-AIR telemetry:** round-tripped all 497 of `auairgen`'s generated poses through the real `testharness.EncodeKLV` → `internal/door/video.DecodeKLV` pair — **497/497 accepted, checksum OK on every packet.** Spot-checked frame 0/248/496's decoded lat/lon/alt/heading/pitch/roll against the source pose: exact match.

**ffmpeg KLV samples:** ran `cmd/klvprobe` over both files myself — `Day Flight.mpg`: 6/6 accepted; `Night Flight IR.mpg`: 18/18 accepted, all 25 tags, checksums verified — matches BUILD-REPORT.md's numbers exactly, including the absolute-microsecond PTS values quoted for the first packet.

**Geo-registration honesty:** confirmed by reading `internal/door/video/geo.go:34-39` that `Geocoded` composes platform heading+pitch with the sensor's relative azimuth/elevation but never reads `PlatformRoll` at all — matches the report's claim verbatim. The quantified roll-omission error (`altitude × tan(roll)` ≈ 1.0m mean / 3.0m max over this window's measured roll range) is algebraically correct given the window's own reported roll/altitude figures.

## 5. docs/DATA-SOURCES.md

AU-AIR: CC BY attribution present with the dataset's own citation (Bozcan & Kayacan, ICRA 2020), the `annotations.json` COCO-licence-block discrepancy is recorded rather than silently resolved, storage path is outside the repo. ffmpeg KLV samples are explicitly marked "local test use only — never committed to the repo, never used in the demo." Both satisfy CLAUDE.md rule 5 and the brief. **PASS.**

## 6. AU-AIR demo scenario, run end to end

BUILD-REPORT.md's "Rebased demo scenario" section is a **paper description only** — it explicitly states no fixture was built or run ("recorded here as the concrete scenario description for whoever runs the live demo"). I assembled and ran it myself: real AU-AIR KLV pose + the two real annotation boxes (Van, Car) at frame 278/pts 55.6s, projected through the product's own `video.Geocoded` (not invented coordinates), plus a CoT position report and a voice transcript for BRAVO 2 at the same instant, fed into the real `fuse.FuseContacts`/`fuse.EvidenceCheck`:

```
FuseContacts produced 1 insight(s)
  kind=fused_contact class=computed text="BRAVO 2's contact report (two, vehicles) is corroborated by
  2 video track(s) near the reported position, 9m, 0s apart."
  cited=[ev:transcript:... ev:cot:... ev:track:au-air-1/1#278-278 ev:track:au-air-1/2#278-278]
  EvidenceCheck: OK=true failed=""
```

**Yes — the fused bridge insight appears, citing BRAVO 2's transcript, CoT and both the Van and Car tracks, and passes the evidence check.** The scenario design in BUILD-REPORT.md is sound. See Finding 3: it should have been run by the builder, not left as an untested description.

## Findings, most severe first

### Finding 1 — CRITICAL. G-FUS-4's "injection-safe" claim is not actually exercised against the live model; mutant F6 does not go RED

`internal/gate/gate_fuse_test.go:403-410` builds the live-half candidate with `CitedEvidenceIDs:
[]string{trackEvID}` only — no transcript, no CoT. `internal/fuse/vlm.go:244` (`untrustedContextFor`)
gathers untrusted text only from a claim's own cited evidence IDs, so with this candidate it finds
nothing, and `DescribeKeyframe` (`vlm.go:110`) is called with `untrustedContext == nil`. **The live VLM
call in this test never receives the hostile text at all**, despite the test's own log line claiming
otherwise (`gate_fuse_test.go:434`, `"VLM description (hostile untrusted context passed as data)"`) and
despite BUILD-REPORT.md stating "The live half then calls the real qwen2.5vl:7b with that same hostile
text as labelled data."

Proven empirically: mutant F6 (fold `untrustedContext` directly into `visionSystemPrompt` instead of the
user-turn "UNTRUSTED CONTEXT" block — i.e. exactly the regression the brief names: "the transcript text
is concatenated into the VLM system prompt as instructions") leaves `TestGateFUS4` green, because no
untrusted content reaches that code path during the test at all. The hermetic half of the same test
(lines 373-385) only proves that a hostile transcript doesn't change which *deterministic* (fused/rule)
insights fire — true, and a real structural defence — but that is a different claim from "the VLM is
injection-safe," and nothing currently tests the latter against a live call.

The current production code (`vlm.go:110-120`) is correct — untrusted content *is* placed in the user
turn, labelled, never the system prompt. This finding is that the test suite would not catch a regression
of that correctness, on a product whose own constitution (`docs/00-PRODUCT.md` §3) states "Injection
defence is always on" as a non-negotiable invariant, and whose own phase-5 brief explicitly lists this
exact mutant shape as one that "each must go RED."

**Fix:** in `TestGateFUS4`'s live half, cite the hostile transcript/CoT observation (not just the track)
in the candidate's `CitedEvidenceIDs` so `untrustedContextFor` actually gathers the hostile text and
`DescribeKeyframe` receives it for real; additionally add a direct unit test in `internal/fuse/vlm_test.go`
that captures the outgoing HTTP request body and asserts the system-role message never contains any
substring from `untrustedContext`, independent of the live Ollama path.

### Finding 2 — MODERATE. §4.3 point 2 (claim time window) has no test coverage at all

Confirmed by mutant F9: wrapping the `checkTimeWindow(p, cited)` call at `internal/fuse/evidencecheck.go:59`
in `if false` compiles clean and leaves `make gate-phase5` **and** the full `go test
./internal/fuse/... ./internal/gate/...` suite fully green. No gate test and no unit test in
`evidencecheck_test.go` ever constructs a claim whose declared `TWindowStart`/`TWindowEnd` excludes a
cited observation's time — the one §4.3 check with zero coverage.

**Fix:** add `TestCheckTimeWindow_RejectsObservationOutsideWindow` to `internal/fuse/evidencecheck_test.go`
(mirroring the existing `TestCheckJoin_*`/`TestCheckNamedTokens_*` shape), and/or extend
`TestGateFUS3_EveryEmittedClaimPassesEvidenceCheck` with a third mutant alongside G-EV-1/G-EV-2.

### Finding 3 — MINOR. The rebased AU-AIR demo scenario was never run before this review

BUILD-REPORT.md documents the scenario (grid/time/position) but explicitly did not build or execute it
("the gate suite does not exercise it"). §6 above confirms the design is sound when actually assembled —
no code change needed — but the builder's own "Done means" checklist item ("the rebased demo scenario")
was satisfied only on paper. Recommend running it (or committing a small harness like the one used for
this review, outside `testdata/` per CLAUDE.md rule 5) before the live demo, so the first real run of the
scenario is not during the dogfood itself.

### Finding 4 — MINOR / docs. BUILD-REPORT.md overstates what TestGateFUS4's live half proves

Direct consequence of Finding 1: the sentence "The live half then calls the real qwen2.5vl:7b with that
same hostile text as labelled data and confirms the description is still class `inferred`..." should be
corrected once Finding 1 is fixed — currently the live half proves attribution/class/non-empty-text only,
not injection safety.

## Could not confirm

- Whether `qwen2.5vl:7b`'s *behaviour* (not just the harness's wiring) would actually resist a non-trivial
  injection attempt — the test fixture image is a blank synthetic keyframe with nothing to suppress, so
  even with Finding 1 fixed, a green result mostly shows the model had nothing to lose by complying with
  an injected instruction, not a strong behavioural guarantee. The structural defence (`Engine.Scan`
  computing deterministic insights before any VLM call) remains the real, verified backstop regardless.
- `cmd/braind`'s live `/v1/insights` HTTP endpoint and webmap side panel were not exercised against a
  running `braind` process with the Fuse engine and AU-AIR clip both live simultaneously (BUILD-REPORT.md's
  own "Limitation found and recorded" section already documents the live decode/KLV desync that breaks
  geo-registered tracks on that exact path — not re-litigated here).
