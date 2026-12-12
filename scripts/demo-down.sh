#!/bin/sh
# Tears down everything demo-up.sh started: braind, the video publisher, and the containers.
set -eu

for pidfile in "$HOME/.brain/demo-braind.pid" "$HOME/.brain/demo-videopub.pid"; do
	if [ -f "$pidfile" ]; then
		pid=$(cat "$pidfile")
		kill "$pid" 2>/dev/null || true
		rm -f "$pidfile"
	fi
done

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
./scripts/video-testbed-down.sh
./scripts/mumble-testbed-down.sh

echo "demo-down: braind and the video publisher stopped; containers removed."
