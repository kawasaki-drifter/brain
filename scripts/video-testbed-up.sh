#!/bin/sh
# Brings up the real brain-mediamtx container (phase-4 brief item 1), configured for both RTSP
# and SRT (the brief's own wording: "publishing the clip as a live stream (RTSP and SRT)"). brain's
# own puller (internal/door/video) only ever uses RTSP — the on-box ffmpeg has no libsrt, and
# ffmpeg's RTSP output muxer cannot carry a generic KLV data track either way, both confirmed
# empirically (ops/phase-4/BUILD-REPORT.md "transport") — so SRT is enabled on the server per the
# brief's literal scope item, unused by the consumer.
#
# `make gate-phase4` does NOT require this (G-VID-1/2/4/5/7 are hermetic, like gate-phase2/3's own
# doubles). This is for: the live demo, and the one non-hermetic measurement G-VID-6 needs (real
# RF-DETR fps against a real running stream) — the same split gate-phase2/3 already draw.
#
# Containers and volumes live outside the repo (CLAUDE.md note); this script only touches them.
set -eu

NERDCTL="colima nerdctl --"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CONF_DIR="$HOME/.brain-video-testbed"
mkdir -p "$CONF_DIR"

cat > "$CONF_DIR/mediamtx.yml" <<'EOF'
logLevel: info
rtsp: yes
rtspAddress: :8554
srt: yes
srtAddress: :8890
webrtc: no
hls: no
rtmp: no
paths:
  all_others:
EOF

echo "video-testbed-up: pulling/starting brain-mediamtx..."
if ! $NERDCTL inspect brain-mediamtx >/dev/null 2>&1; then
	$NERDCTL run -d --name brain-mediamtx \
		-p 127.0.0.1:8554:8554 -p 127.0.0.1:8890:8890/udp \
		-v "$CONF_DIR/mediamtx.yml:/mediamtx.yml" \
		docker.io/bluenviron/mediamtx:latest
else
	$NERDCTL start brain-mediamtx >/dev/null
fi

echo "video-testbed-up: done."
echo "  RTSP: rtsp://127.0.0.1:8554/patrol-1 (brain's own puller uses this)"
echo "  SRT:  127.0.0.1:8890 (server-side only; brain's puller does not use it — see this script's own comment)"
echo "  Publish the fixture: go run $ROOT/cmd/videopub -rtsp-url rtsp://127.0.0.1:8554/patrol-1 -klv-addr 127.0.0.1:9999"
