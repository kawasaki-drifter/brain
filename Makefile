GO ?= go

.PHONY: build vet test gate-phase2 patrol testbed-up testbed-down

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

testbed-up:
	./scripts/testbed-up.sh

testbed-down:
	./scripts/testbed-down.sh
