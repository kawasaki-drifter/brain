#!/bin/sh
# G-VID-3's live, automated half (phase-4 round 2, fix 3.1). Brings up a real brain-mediamtx
# container plus a real ffmpeg publisher (cmd/videopub) looping the committed clip, runs
# TestLiveVID3_RealFFmpegNeverSendsPublishMethods (internal/gate/gate_video_live_test.go —
# that file's own doc comment has the full rationale), then always tears both down.
#
# Per the brief: "If the testbed is not up, the gate fails, it does not skip." This script
# therefore never swallows a failure to bring the testbed up — `set -e` plus the trap's `exit
# "$status"` propagate it — and the Go test itself treats an empty/incomplete capture as a hard
# failure (t.Fatal/t.Error), never t.Skip, so a testbed that silently failed to come up still
# fails the gate rather than reporting a false PASS.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

PUBPID=""
cleanup() {
	status=$?
	if [ -n "$PUBPID" ]; then
		kill "$PUBPID" 2>/dev/null || true
		wait "$PUBPID" 2>/dev/null || true
	fi
	./scripts/video-testbed-down.sh >/dev/null 2>&1 || true
	exit "$status"
}
trap cleanup EXIT INT TERM

./scripts/video-testbed-up.sh >&2

go run ./cmd/videopub -rtsp-url rtsp://127.0.0.1:8554/gate-vid3-live -klv-addr 127.0.0.1:19999 >&2 &
PUBPID=$!

# Poll for the RTSP port instead of a fixed sleep, so this is only as slow as the container
# actually takes to come up — but still bounded, so a container that never comes up fails fast
# rather than hanging.
i=0
until nc -z 127.0.0.1 8554 2>/dev/null; do
	i=$((i + 1))
	if [ "$i" -gt 50 ]; then
		echo "gate-video-live: brain-mediamtx never came up on 127.0.0.1:8554" >&2
		exit 1
	fi
	sleep 0.2
done

# Give the publisher a moment to complete its own ANNOUNCE/RECORD handshake before the gate test's
# ffmpeg pull starts DESCRIBE-ing the same path — otherwise the first run reliably races a path
# that mediamtx has not finished registering yet.
sleep 2

go test ./internal/gate/... -run 'TestLiveVID3_RealFFmpegNeverSendsPublishMethods' -count=1 -v
