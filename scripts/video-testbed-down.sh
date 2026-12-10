#!/bin/sh
# Tears down the container scripts/video-testbed-up.sh started. Containers/volumes live outside
# the repo; nothing here touches files under version control (CLAUDE.md note).
set -eu
NERDCTL="colima nerdctl --"
$NERDCTL rm -f brain-mediamtx >/dev/null 2>&1 || true
echo "video-testbed-down: removed brain-mediamtx (if present)"
