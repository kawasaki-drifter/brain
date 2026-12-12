#!/bin/sh
# Phase 4 round 3's fix: scripts/netaudit was scoped to ./internal/door/video/... only, so it
# never loaded services/detect — the real, already-wired-in Detector backend
# (cmd/braind/main.go's detectClient) — and a dial planted inside its spawnLocked (REVIEW.md
# round 2, Finding 1) sailed through every layer make gate-phase4 runs. The fix is not "add
# services/detect to one hardcoded list" (that just moves the same bug one hop over the next time
# a door grows a new backend); it is "audit brain's WHOLE product closure, every time."
#
# "Product closure" = every brain/* package go list -deps finds reachable from cmd/braind — every
# door (tak, kafka, mumble, video) and every service any of them use, transitively, however many
# import hops away — UNION cmd/rfdetr, services/detect's own spawned subprocess helper, and
# (phase-6 round 7) cmd/brain-entail, services/entail's own spawned subprocess helper for the
# NLI claim-support veto. Both unions exist for the identical reason: cmd/rfdetr/cmd/brain-entail
# are real, shipped product code (gate-prd3.sh's own PRODUCT_DIRS already treats cmd/rfdetr as
# such) but are reached by exec.Command at runtime, never by Go import, so go list -deps cannot
# find either on its own.
#
# The test-only / publisher-harness packages (internal/testharness, cmd/replay, cmd/videogen,
# cmd/patrolgen, cmd/voicegen, cmd/videopub, cmd/videobench) stay excluded — but this script does
# not just trust that exclusion, it ASSERTS it: if any of them were ever to become reachable from
# cmd/braind's own import graph (a real product path hiding behind what used to be a safe
# exclusion), this script fails loudly instead of silently continuing to exclude it.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

DEPS=$(go list -deps ./cmd/braind/... | grep '^brain/')

HARNESS="brain/internal/testharness brain/cmd/replay brain/cmd/videogen brain/cmd/patrolgen brain/cmd/voicegen brain/cmd/videopub brain/cmd/videobench brain/cmd/voicepub"
for h in $HARNESS; do
	if printf '%s\n' "$DEPS" | grep -qx "$h"; then
		echo "netaudit-scope: FAIL — $h is a test/publisher harness package, but it IS reachable from cmd/braind's own import graph now." >&2
		echo "  It can no longer be excluded from the audit without hiding a real product path; fix the" >&2
		echo "  import (or if it is now genuinely product code, add it to the audited set deliberately)." >&2
		exit 1
	fi
done

PKGS=$(printf '%s\nbrain/cmd/rfdetr\nbrain/cmd/brain-entail\n' "$DEPS")

# shellcheck disable=SC2086
go run ./scripts/netaudit $PKGS
