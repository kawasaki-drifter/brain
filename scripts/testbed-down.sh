#!/bin/sh
# Tears down the testbed containers started by testbed-up.sh. Containers/volumes live outside
# the repo; nothing here touches files under version control (CLAUDE.md note).
set -eu
NERDCTL="colima nerdctl --"

for name in brain-ots brain-redpanda; do
	$NERDCTL rm -f "$name" >/dev/null 2>&1 || true
done
echo "testbed-down: removed brain-ots, brain-redpanda (if present)"
