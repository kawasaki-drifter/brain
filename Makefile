GO ?= go

.PHONY: build vet test gate-phase2 gate-phase3 patrol voicegen testbed-up testbed-down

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
gate-phase2: build vet
	@test -f testdata/patrol/cot.xml || $(MAKE) patrol
	$(GO) test ./internal/... -run 'Gate' -v
	./scripts/gate-iso1.sh
	./scripts/gate-prd1.sh
	@echo "gate-phase2: ALL GREEN"

voicegen:
	$(GO) run ./cmd/voicegen

# make gate-phase3: one command, hermetic — G-VOX-1..6 (internal/gate/gate_voice_test.go) run
# internal/door/mumble's REAL code against internal/testharness.MumbleServerDouble, not a live
# brain-murmur container (same split as gate-phase2's TAKServerDouble; ops/phase-3/BUILD-REPORT.md
# "gate scope"). It needs whisper-cli and the pinned model fetched to ~/.brain/models — both are
# an environment precondition on this machine, the same way gate-phase2 needs nothing live but
# assumes a working Go toolchain. phase 2's gate must stay green too (this target depends on it).
gate-phase3: gate-phase2
	@test -f testdata/voice/script.json || (echo "testdata/voice/script.json missing — run 'make voicegen' (needs macOS say + ffmpeg) or restore the committed fixture" >&2; exit 1)
	$(GO) test ./internal/gate/... -run 'TestGateVOX' -v
	./scripts/gate-prd2.sh
	@echo "gate-phase3: ALL GREEN"

testbed-up:
	./scripts/testbed-up.sh

testbed-down:
	./scripts/testbed-down.sh
