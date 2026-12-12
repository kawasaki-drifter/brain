#!/bin/sh
# Brings up a real Mumble (Murmur) server for the voice net — phase-7 brief item 5's "the voice
# net" as part of `make demo`'s live scenario. `make gate-phase3` does NOT require this (G-VOX
# is hermetic, against internal/testharness.MumbleServerDouble, the same split testbed-up.sh and
# video-testbed-up.sh already draw for their own doors).
#
# Containers and volumes live outside the repo (CLAUDE.md note); this script only touches them.
set -eu

NERDCTL="colima nerdctl --"

echo "mumble-testbed-up: starting brain-murmur..."
if ! $NERDCTL inspect brain-murmur >/dev/null 2>&1; then
	$NERDCTL run -d --name brain-murmur \
		-p 127.0.0.1:64738:64738 -p 127.0.0.1:64738:64738/udp \
		ghcr.io/mumble-voip/mumble-server:latest
else
	$NERDCTL start brain-murmur >/dev/null 2>&1 || true # already running is not an error
fi

echo "mumble-testbed-up: brain-murmur listening on 127.0.0.1:64738 (TCP+UDP)"
