#!/bin/sh
# G-PRD-3: there is no publish-side media call reachable in brain's PRODUCT video code
# (internal/door/video, services/detect, cmd/rfdetr). The harness's own publisher
# (cmd/videopub, internal/testharness) legitimately constructs an RTSP ANNOUNCE/RECORD — it
# plays the part of the media server's own ingest publisher, exactly as cmd/replay plays the TAK
# server / hq-streams for CoT (G-PRD-1's own exclusion) — which is why this script does not scan
# those paths.
#
# Grep-level check (text search for every publish-shaped token: ANNOUNCE/RECORD methods, "-f
# rtsp"/"-f srt" as an OUTPUT muxer, "-listen 1" which puts ffmpeg's RTSP demuxer into SERVER
# mode, and srt:// which this on-box ffmpeg cannot even speak but must still never appear as a
# constructed string), PLUS TestBuildFFmpegArgs-shaped proof that the ONE ffmpeg invocation this
# package makes never contains any of them (internal/gate/gate_video_test.go's
# TestGateVID3_FFmpegArgsNeverPublish is the dynamic half — it calls the exact argv-building
# function, with no process execution, so a change to BuildFFmpegArgs is caught even if its
# output never got grepped as a literal string anywhere).
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
PRODUCT_DIRS="internal/door/video services/detect cmd/rfdetr cmd/braind"

fail=0

for pat in 'ANNOUNCE' 'RECORD' '-listen.{0,3}1' 'srt://' 'rtsp_flags.{0,3}listen'; do
	# Full-line comments are excluded: this file and internal/door/video's own doc comments
	# necessarily NAME these forbidden tokens to explain why they must never appear as code — the
	# audit is for the tokens appearing in CONSTRUCTED strings/arguments, not in English prose
	# about them.
	hits=$(grep -rnE "$pat" $PRODUCT_DIRS --include='*.go' 2>/dev/null | grep -v '_test\.go' | grep -vE '^\S+:[0-9]+:\s*//' || true)
	if [ -n "$hits" ]; then
		echo "gate-prd3: FAIL — publish-shaped token matching '$pat' found in product code:" >&2
		echo "$hits" >&2
		fail=1
	fi
done

# "-f rtsp" / "-f srt" as ffmpeg's OUTPUT muxer never appears in product code at all — the one
# place "-f rawvideo" (an INPUT decode target) is constructed is BuildFFmpegArgs, which this
# pattern does not match.
hits=$(grep -rnE '"-f",\s*"(rtsp|srt)"' $PRODUCT_DIRS --include='*.go' 2>/dev/null | grep -v '_test\.go' || true)
if [ -n "$hits" ]; then
	echo "gate-prd3: FAIL — an ffmpeg output muxer flag for rtsp/srt found in product code:" >&2
	echo "$hits" >&2
	fail=1
fi

# internal/door/video's ffmpeg invocation must construct exactly one URL argument (the "-i"
# input) — a second URL anywhere in the same exec.Command call would be a candidate output
# target. BuildFFmpegArgs is the only function in this package that builds ffmpeg's argv.
hits=$(grep -rn 'exec\.Command' internal/door/video --include='*.go' 2>/dev/null | grep -v '_test\.go' | grep -v 'exec\.CommandContext(ctx, "ffmpeg", BuildFFmpegArgs' || true)
if [ -n "$hits" ]; then
	echo "gate-prd3: FAIL — an ffmpeg invocation outside BuildFFmpegArgs's own argv was found:" >&2
	echo "$hits" >&2
	fail=1
fi

if [ "$fail" -ne 0 ]; then
	exit 1
fi
echo "gate-prd3: PASS — no publish-side media call reachable in brain's product video code"
