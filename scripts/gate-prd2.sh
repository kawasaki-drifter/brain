#!/bin/sh
# G-PRD-2: there is no audio-send call reachable in internal/door/mumble (brain's Mumble
# listener is receive-only — docs/00-PRODUCT.md §3, phase-3 brief item 2).
#
# gate-prd1.sh's existing write-family scan already covers internal/door/** generically (any
# .Write/.WriteTo/.Send*/.Produce* call outside a gate-prd1-allow-marked line fails); this script
# adds the audio-specific half named in the phase-3 brief: no function in this package is named
# like a sender (SendAudio/WriteAudio/TransmitAudio — none of these exist here at all, by design,
# see internal/door/mumble/audio.go's package doc), and the one write path that exists
# (Client.writeFrame) is called only with an explicit allow-list of protocol message types
# (Version/Authenticate/Ping/UserState) — any OTHER argument, including msgUDPTunnel (1, the
# audio frame type) or a bare integer literal, fails the audit by not matching the allow-list,
# rather than by matching a "bad" pattern a rename or a new literal could dodge.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
PKG="internal/door/mumble"

fail=0

for pat in 'SendAudio' 'WriteAudio' 'TransmitAudio' 'AudioOutgoing' 'sendAudioFrame'; do
	hits=$(grep -rnE "$pat" "$PKG" --include='*.go' 2>/dev/null | grep -v '_test\.go' || true)
	if [ -n "$hits" ]; then
		echo "gate-prd2: FAIL — audio-send-shaped symbol '$pat' found in $PKG:" >&2
		echo "$hits" >&2
		fail=1
	fi
done

# Every call to writeFrame (the one write path on the connection) must be inspected: it must
# never be called with the UDPTunnel message type (1, msgUDPTunnel). List every call site by
# name so a future call this script doesn't already enumerate is forced to be reviewed, not
# silently allowed because its argument wasn't literally "msgUDPTunnel" or "1".
calls=$(grep -rn 'c\.writeFrame(' "$PKG" --include='*.go' 2>/dev/null | grep -v '_test\.go' || true)
allowed_types='msgVersion|msgAuthenticate|msgPing|msgUserState'
unexpected=$(echo "$calls" | grep -vE "writeFrame\(($allowed_types)," || true)
if [ -n "$unexpected" ]; then
	echo "gate-prd2: FAIL — writeFrame called with a message type this audit does not recognize as protocol-only (review it; msgUDPTunnel/1 is audio and must never appear here):" >&2
	echo "$unexpected" >&2
	fail=1
fi

if [ "$fail" -ne 0 ]; then
	exit 1
fi
echo "gate-prd2: PASS — no audio-send call reachable in internal/door/mumble"
