GO ?= go

.PHONY: build vet test gate-phase2 gate-phase3 gate-phase4 gate-phase5 patrol voicegen videogen testbed-up testbed-down video-testbed-up video-testbed-down mumble-testbed-up mumble-testbed-down demo demo-down gate-phase7

build:
	$(GO) build ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

patrol:
	$(GO) run ./cmd/patrolgen

# make gate-phase2: one command, hermetic (no live containers needed — see
# ops/phase-2/BUILD-REPORT.md "gate scope" for why). G-OBS-1..5 and G-EV-3 are Go tests
# (internal/obs, internal/gate); G-ISO-1 and G-PRD-1 are grep/git scripts. scripts/testbed-up.sh
# brings up the real OpenTAKServer + Redpanda containers used for the separate, non-hermetic
# OpenTAKServer silent-client finding and the live demo — not required for this target.
# scripts/netaudit-scope.sh (phase-4 round 3) runs here too, not only in gate-phase4: it audits
# brain's WHOLE product closure (every go list -deps ./cmd/braind/... package, union cmd/rfdetr),
# which already includes the TAK and Kafka doors this phase owns — see ops/phase-4/BUILD-REPORT.md
# "Round 3" for why the scope is whole-closure, not per-door.
# The -run pattern is anchored to this phase's own tests (TestGateOBS*, TestGateEV3), not a bare
# 'Gate' substring — a bare pattern matches every later phase's TestGate* too, including phase 6's
# live, slow G-ANA tests, which blew gate-phase2's unmodified 10-minute go-test default and failed
# the whole gate-phaseN chain before it ever reached its own slow step (phase-6 REVIEW.md Finding 2).
gate-phase2: build vet
	@test -f testdata/patrol/cot.xml || $(MAKE) patrol
	$(GO) test ./internal/... -run '^TestGateOBS|^TestGateEV3' -v
	./scripts/gate-iso1.sh
	./scripts/gate-prd1.sh
	./scripts/netaudit-scope.sh
	@echo "gate-phase2: ALL GREEN"

voicegen:
	$(GO) run ./cmd/voicegen

# make gate-phase3: one command, hermetic — G-VOX-1..6 (internal/gate/gate_voice_test.go) run
# internal/door/mumble's REAL code against internal/testharness.MumbleServerDouble, not a live
# brain-murmur container (same split as gate-phase2's TAKServerDouble; ops/phase-3/BUILD-REPORT.md
# "gate scope"). It needs whisper-cli and the pinned model fetched to ~/.brain/models — both are
# an environment precondition on this machine, the same way gate-phase2 needs nothing live but
# assumes a working Go toolchain. phase 2's gate must stay green too (this target depends on it).
# scripts/netaudit-scope.sh runs again here (see gate-phase2's comment) so the whole-closure audit
# also covers the Mumble door on a bare `make gate-phase3`, not only via the gate-phase2 dependency.
gate-phase3: gate-phase2
	@test -f testdata/voice/script.json || (echo "testdata/voice/script.json missing — run 'make voicegen' (needs macOS say + ffmpeg) or restore the committed fixture" >&2; exit 1)
	$(GO) test ./internal/gate/... -run 'TestGateVOX' -v
	./scripts/gate-prd2.sh
	./scripts/netaudit-scope.sh
	@echo "gate-phase3: ALL GREEN"

videogen:
	$(GO) run ./cmd/videogen

# make gate-phase4: one command — G-VID-1/2/4/5/7 (internal/gate/gate_video_test.go) run
# internal/door/video's REAL code (Door.ProcessFrame/RecordKLV, the real Tracker, the real
# Geocoded, the real KLV codec) against internal/testharness.GenerateVideoScenario and
# testharness.DetectorDouble — no live container, same split gate-phase2/3's own doubles draw
# (ops/phase-4/BUILD-REPORT.md "gate scope"). G-VID-3 has THREE layers, all required here as of
# round 2: the static argv check (TestGateVID3_FFmpegArgsNeverPublish, inside the TestGateVID run
# above), the grep audit (scripts/gate-prd3.sh), and now the LIVE audit
# (scripts/gate-video-live.sh — a real ffmpeg RTSP session against a real brain-mediamtx
# container through a recording proxy, asserting the real methods sent; brings its own testbed up
# and down, fails hard rather than skipping if that testbed does not come up) plus the structural,
# type-resolved audit of every outbound-network-capable call in brain's WHOLE product closure
# (scripts/netaudit-scope.sh -> scripts/netaudit — go/packages + go/types, catches a call that
# bypasses BuildFFmpegArgs/argv entirely, which the other three layers cannot: REVIEW.md mutant
# D7 — AND, as of round 3, a call hidden one import hop away in services/detect, the real injected
# Detector backend that a video-only scope missed: round-2 REVIEW.md Finding 1). G-VID-6 (real RF-DETR fps)
# is still a non-hermetic measurement made by hand with `make video-testbed-up` + cmd/videobench,
# recorded in ops/phase-4/BUILD-REPORT.md — not required by this target. It needs the ONNX Runtime
# library and the pinned RF-DETR model fetched to ~/.brain/models — an environment precondition,
# the same way gate-phase3 needs whisper-cli and its own pinned model; colima running is a
# precondition for the live RTSP check, the same way it already is for gate-phase3's
# brain-murmur-adjacent live demos.
gate-phase4: gate-phase3
	@test -f testdata/video/clip.ts || (echo "testdata/video/clip.ts missing — run 'make videogen' (needs ffmpeg) or restore the committed fixture" >&2; exit 1)
	$(GO) test ./internal/gate/... -run 'TestGateVID' -v
	./scripts/gate-prd3.sh
	./scripts/netaudit-scope.sh
	./scripts/gate-video-live.sh
	@echo "gate-phase4: ALL GREEN"

# make gate-phase5: one command, hermetic by default — G-FUS-1/2/3/5 and G-EV-1/2
# (internal/gate/gate_fuse_test.go) run internal/fuse's REAL code (FuseContacts, Rules,
# EvidenceCheck) over a hand-built observation set in a real, temporary obs.Store, same split as
# every earlier phase's doors-against-doubles gates. G-FUS-4 has a hermetic half (a hostile
# transcript changes none of the deterministic fused/rule insights — they are computed BEFORE any
# VLM call runs) and a live half against brain's own Ollama at 127.0.0.1:11435 with qwen2.5vl:7b —
# an environment precondition exactly like gate-phase3/4's whisper-cli/RF-DETR model files; SKIPS
# (not fails) if that Ollama is unreachable, logged plainly rather than silently passed.
# netaudit-scope.sh runs again here (see gate-phase2's comment) so the whole-closure audit also
# covers internal/fuse's new Ollama VLM client (loopback-only by construction, G-NET-1) on a bare
# `make gate-phase5`, not only via the gate-phase4 dependency.
gate-phase5: gate-phase4
	$(GO) test ./internal/gate/... -run 'TestGateFUS' -v
	./scripts/netaudit-scope.sh
	@echo "gate-phase5: ALL GREEN"

# make gate-phase6: one command — G-ANA-2/3/4/7/9/10/11 (internal/gate/gate_ask_test.go,
# gate_report_test.go) are hermetic: they drive internal/analyst's REAL code (Retrieve,
# CheckClaims, Ask, Report) over a hand-built store with analyst.ScriptedDrafter (the brief's own
# "stub analyst"), the same doors-against-doubles split every earlier phase's gate already takes.
# G-ANA-1/5/6/8 are live against brain's own Ollama at 127.0.0.1:11435 with the analyst's pinned
# default (internal/gate's analystModel constant; qwen3:30b-a3b-instruct-2507-q4_K_M as of phase-6
# round 3 — see ops/phase-6/BUILD-REPORT.md "Round 3") — an environment precondition exactly like
# gate-phase3/4/5's own model files; SKIP (not fail), loudly, if that Ollama is unreachable. The
# -timeout is raised well past go test's 10-minute default: G-ANA-8 drives its own live Ask and a
# five-section (concurrent) SITREP, and the package runs every other live G-ANA test in the same
# process first; this model typically finishes the whole live suite in well under 20s, but the
# generous timeout is kept as a ceiling against a slow/unreachable engine, not a target.
# netaudit-scope.sh runs again here (see gate-phase2's comment) so the whole-closure audit
# also covers internal/analyst's new Ollama client (loopback-only by construction, digest-pinned
# and verified against the live engine, G-ANA-7) on a bare `make gate-phase6`.
gate-phase6: gate-phase5
	$(GO) test ./internal/gate/... -run 'TestGateANA' -v -timeout 1800s
	./scripts/netaudit-scope.sh
	@echo "gate-phase6: ALL GREEN"

# make gate-phase6-stable: phase-6 round-4 brief Fix 3 — "make gate-phase6 must pass 3
# consecutive times in a clean worktree at HEAD". Depends on gate-phase5, not gate-phase6, so the
# deterministic, already-exercised-once-is-enough chain (phases 2-5) runs ONCE; what repeats 3x
# is gate-phase6's own distinguishing content — the live G-ANA suite, the only non-deterministic
# part of this whole chain (ops/phase-6/REVIEW.md round 3: a live, greedy-decoded model landing
# on a different answer run to run against an identical input). netaudit-scope.sh runs once at
# the end, same as gate-phase6 itself — its own result cannot vary run to run (it is a static
# audit of the build, not a live model call), so repeating it 3x would add nothing.
#
# A warm-up call runs FIRST, outside the 3 measured runs below: gate-phase5's own last step
# (G-FUS-4) just loaded qwen2.5vl:7b into brain's Ollama; measured directly (round 4), the FIRST
# analyst call afterwards pays a real, reproducible model-swap cost (qwen2.5vl:7b evicted,
# qwen3:30b-a3b-instruct's own 25GB loaded back in) of ~20s on this machine — enough to land
# right on G-ANA-8's own tightened 20s Ask bound by coincidence, not by any latency regression in
# this phase's own code. G-ANA-8's bound (like round 3's own measured baseline it was tightened
# from) is a WARM-engine SLA, the same precondition every other phase's live gate already assumes
# (gate-phase3/4/5's own "model files" environment preconditions) — this warm-up pays that one-time
# swap cost OUTSIDE the 3 measured, asserted runs, so a real latency regression is still caught,
# but a cold swap this phase's own code has no control over is not mistaken for one.
#
# Round-5 Fix 2 (REVIEW.md round-4 Finding 2): the previous recipe line's own "$'" was GNU Make's
# one-character variable reference ($<one char>), silently expanding to empty and eating the
# shell quote that followed it — "$$" is the correct escape for a literal "$" here, same as the
# loop below's own "$$i". The recipe line also dropped its leading "-" (ignore-this-line's-exit):
# that prefix is exactly what made the broken line's own shell syntax error silent ("Error 2
# (ignored)") instead of stopping `make` — a genuinely broken warm-up (or a genuinely broken
# engine) must now fail the whole target loudly, the same posture every other recipe line here
# already takes, rather than quietly skipping the warm-up and mis-attributing its cost to run 1/3.
# `-v` is kept (not the old `>/dev/null 2>&1`) and an explicit "warm-up done" echo follows it, so
# the warm-up's own output is what confirms it actually ran, per this round's brief.
gate-phase6-stable: gate-phase5
	@echo "gate-phase6-stable: warm-up (pays gate-phase5's own VLM->text model swap cost; not timed, not asserted)"
	$(GO) test ./internal/gate/... -run '^TestGateANA1_LiveBridgeQuestionCitesFusedContact$$' -v -timeout 300s -count=1
	@echo "gate-phase6-stable: warm-up done"
	@for i in 1 2 3; do \
		echo "gate-phase6-stable: live G-ANA suite, run $$i/3"; \
		$(GO) test ./internal/gate/... -run 'TestGateANA' -v -timeout 1800s -count=1 || exit 1; \
	done
	./scripts/netaudit-scope.sh
	@echo "gate-phase6-stable: ALL GREEN (3/3 consecutive)"

testbed-up:
	./scripts/testbed-up.sh

testbed-down:
	./scripts/testbed-down.sh

video-testbed-up:
	./scripts/video-testbed-up.sh

video-testbed-down:
	./scripts/video-testbed-down.sh

mumble-testbed-up:
	./scripts/mumble-testbed-up.sh

mumble-testbed-down:
	./scripts/mumble-testbed-down.sh

# make demo (phase-7 brief item 5): one command, foreground, brings up the testbed, braind, the
# AU-AIR clip, the voice net and the CoT replay, and returns once the scenario's own data is in
# the store — ops/DEMO.md is the 15-minute walkthrough script to run against it afterward.
demo:
	./scripts/demo-up.sh

demo-down:
	./scripts/demo-down.sh

# make gate-phase7: the shell (G-UI-1/2), replay (G-REP-1), PDF export (G-PDF-1), the fine-tuned
# detector (G-DET-1) and the demo (G-DEMO-1). The hermetic Go tests run first — G-UI-1/2 drive a
# real headless Chrome (chromedp) against cmd/braind's own handler over an httptest.Server;
# G-REP-1/G-PDF-1 live in cmd/braind for the same reason (both need its unexported newServer/
# renderReportPDF); G-DET-1 splits across services/detect (digest/fails-closed, against the real
# fine-tuned model) and internal/gate (the flight-disjoint no-leak check, against the real
# generated dataset) — all four SKIP (not fail) when their on-disk artifact precondition is
# absent, the same posture gate-phase3/4/5's own model-file preconditions already take.
# G-DEMO-1 is live and non-hermetic (real containers, real Ollama, real `make demo`) — the same
# posture scripts/gate-video-live.sh already takes for G-VID-3/6 — and is NOT run by `go test`;
# it is its own script because it drives `make demo`/`make demo-down` directly.
gate-phase7: gate-phase6
	$(GO) test ./cmd/braind/... -run 'TestGateUI1|TestGateUI2|TestGateREP1|TestGatePDF1' -v -timeout 300s
	$(GO) test ./services/detect/... -run 'TestClient_FineTunedModel' -v -timeout 60s
	$(GO) test ./internal/gate/... -run 'TestGateDET1' -v -timeout 60s
	./scripts/gate-demo-live.sh
	./scripts/netaudit-scope.sh
	@echo "gate-phase7: ALL GREEN"
