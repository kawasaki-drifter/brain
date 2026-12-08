#!/bin/sh
# Brings up the real OpenTAKServer and Redpanda (single-node, Kafka-API-compatible) containers
# used for: (1) the OpenTAKServer silent-client finding (phase-2 brief item 6), and (2) a live,
# non-hermetic end-to-end demo of both doors against real servers. `make gate-phase2` does NOT
# require this — it is hermetic (ops/phase-2/BUILD-REPORT.md explains the split).
#
# Containers and volumes live outside the repo (CLAUDE.md note); this script only touches them.
#
# Invocation note for this Mac: CLAUDE.md says "nerdctl.lima" — on THIS machine that wrapper
# shells into a lima instance named "default" which does not exist; colima's own instance is
# named "colima" and nerdctl inside it defaults to a rootless mode colima does not set up. The
# working invocation, discovered and used here, is `colima nerdctl -- <args>` (colima's own CLI
# subcommand, talking to its containerd over the forwarded socket). No sudo, no launchctl.
set -eu

NERDCTL="colima nerdctl --"

echo "testbed-up: pulling/starting OpenTAKServer..."
if ! $NERDCTL inspect brain-ots >/dev/null 2>&1; then
	$NERDCTL run -d --name brain-ots \
		-p 127.0.0.1:8087:8087 -p 127.0.0.1:8089:8089 -p 127.0.0.1:19023:19023 \
		docker.io/9m2pju/opentakserver:latest
else
	$NERDCTL start brain-ots >/dev/null
fi

echo "testbed-up: pulling/starting Redpanda..."
if ! $NERDCTL inspect brain-redpanda >/dev/null 2>&1; then
	$NERDCTL run -d --name brain-redpanda \
		-p 127.0.0.1:9092:9092 \
		docker.io/redpandadata/redpanda:latest \
		redpanda start --mode dev-container --smp 1 --memory 512M \
		--kafka-addr 0.0.0.0:9092 --advertise-kafka-addr 127.0.0.1:9092
else
	$NERDCTL start brain-redpanda >/dev/null
fi

echo "testbed-up: waiting for Redpanda to accept connections..."
for i in $(seq 1 30); do
	if $NERDCTL exec brain-redpanda rpk cluster info >/dev/null 2>&1; then
		break
	fi
	sleep 1
done

$NERDCTL exec brain-redpanda rpk topic create ops.cot.v1 2>/dev/null || true

echo "testbed-up: done."
echo "  OpenTAKServer CoT input: 127.0.0.1:8087 (plain TCP, for cmd/replay -tak-addr)"
echo "  OpenTAKServer TLS stream/admin: see its own docs for the streaming port/cert enrollment"
echo "  Redpanda: 127.0.0.1:9092, topic ops.cot.v1"
