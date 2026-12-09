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
# countingConn, and its multicast socket in countingUDPConn (door.go), specifically so no byte
# can reach either wire uncounted; gate tests TestGateOBS5_ZeroBytesToServer and
# TestGateOBS5b_ZeroBytesOnMulticast (internal/gate) are the dynamic half of this audit — they
# prove zero bytes cross after the handshake / on the multicast socket, not just that the
# suspicious call is absent from the source text.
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

# Any write-family call on a network connection anywhere under internal/door/** must be one of
# the counted, gate-prd1-allow-marked paths (countingConn.Write for the TLS stream,
# countingUDPConn's write-family methods for the multicast socket) or absent entirely. This
# covers TCP/TLS Write, every UDP write variant (WriteTo/WriteToUDP/WriteMsgUDP/
# WriteToUDPAddrPort/WriteMsgUDPAddrPort), and any Send*/Produce* call — REVIEW.md finding 2
# (mutant M7): the old check only matched the literal substring '.Write(', so '.WriteToUDP('
# added to the multicast listener passed silently. internal/door/kafka is covered by this same
# scan (in addition to the Kafka-specific patterns above).
hits=$(grep -rnE '\.(Write|WriteTo|WriteToUDP|WriteMsgUDP|WriteToUDPAddrPort|WriteMsgUDPAddrPort|Send[A-Za-z]*|Produce[A-Za-z]*)\(' internal/door --include='*.go' 2>/dev/null | grep -v '_test\.go' | grep -v 'gate-prd1-allow' || true)
if [ -n "$hits" ]; then
	echo "gate-prd1: FAIL — a write-family call exists on a door network connection outside the counted/allow-marked path:" >&2
	echo "$hits" >&2
	fail=1
fi

if [ "$fail" -ne 0 ]; then
	exit 1
fi
echo "gate-prd1: PASS — no Kafka producer, no CoT writer, reachable in brain's product code"
