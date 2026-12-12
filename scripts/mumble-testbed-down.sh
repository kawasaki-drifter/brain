#!/bin/sh
# Tears down the container mumble-testbed-up.sh started. Containers/volumes live outside the
# repo; nothing here touches files under version control (CLAUDE.md note).
set -eu
NERDCTL="colima nerdctl --"

$NERDCTL rm -f brain-murmur >/dev/null 2>&1 || true
echo "mumble-testbed-down: removed brain-murmur (if present)"
