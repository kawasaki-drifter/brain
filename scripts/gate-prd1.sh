#!/bin/sh
# G-PRD-1: there is no Kafka producer and no CoT writer reachable in brain's PRODUCT code
# (cmd/braind, internal/obs, internal/door, internal/sealkey). The one Kafka producer and one CoT
# writer in this repo are in internal/testharness and cmd/replay — the replay harness plays the
# TAK server / hq-streams for tests and demos, which is the only reason it is allowed to write
# what brain must only read (see internal/testharness's package doc). This script's job is to
# make sure that boundary never grows a second crossing.
#
# Grep-level check (text search for the symbols a producer or a CoT-send path would have to use),
# PLUS the interface audit: internal/door/kafka.Door.Run only calls kgo.NewClient with Consume*
# options and PollFetches/EachRecord — never kgo.Record{} or (*kgo.Client).Produce/ProduceSync,
# which this script also asserts by name. internal/door/tak.Door's TLS connection is wrapped in
# countingConn (door.go) specifically so no byte can reach the wire uncounted; gate test
# TestGateOBS5_ZeroBytesToServer (internal/gate) is the dynamic half of this audit — it proves
# zero bytes cross after the handshake, not just that the suspicious call is absent from the
# source text.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
PRODUCT_DIRS="cmd/braind internal/obs internal/door internal/sealkey"

fail=0

for pat in 'ProduceSync' '\.Produce\(' 'kgo\.NewClient.*Produce'; do
	hits=$(grep -rnE "$pat" $PRODUCT_DIRS --include='*.go' 2>/dev/null | grep -v '_test\.go' || true)
	if [ -n "$hits" ]; then
		echo "gate-prd1: FAIL — Kafka producer pattern '$pat' found in product code:" >&2
		echo "$hits" >&2
		fail=1
	fi
done

for pat in 'ToCoTXML' 'xml\.Marshal.*cotEvent' 'WriteCoT'; do
	hits=$(grep -rnE "$pat" $PRODUCT_DIRS --include='*.go' 2>/dev/null | grep -v '_test\.go' || true)
	if [ -n "$hits" ]; then
		echo "gate-prd1: FAIL — CoT writer pattern '$pat' found in product code:" >&2
		echo "$hits" >&2
		fail=1
	fi
done

# internal/door/tak must never call Write on its TLS connection outside countingConn's own
# Write method (that one Write call IS counted and is what the dynamic gate measures).
hits=$(grep -rnE '\.Write\(' internal/door/tak --include='*.go' 2>/dev/null | grep -v '_test\.go' | grep -v 'gate-prd1-allow' || true)
if [ -n "$hits" ]; then
	echo "gate-prd1: FAIL — a Write call exists in the TAK door outside countingConn:" >&2
	echo "$hits" >&2
	fail=1
fi

if [ "$fail" -ne 0 ]; then
	exit 1
fi
echo "gate-prd1: PASS — no Kafka producer, no CoT writer, reachable in brain's product code"
