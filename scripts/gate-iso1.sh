#!/bin/sh
# G-ISO-1: nothing under ../superConductor changed during the phase. Read-only git commands only
# (CLAUDE.md rule 1: never write to superConductor, not even `git status`, which refreshes the
# index — so this uses `git show`/`rev-parse`/`ls-tree`, never `git status` or `git diff`).
#
# First run captures a baseline (committed to ops/phase-2/); every later run — including the
# reviewer's, in a fresh context — compares against that same committed baseline, so "before" and
# "after" survive the builder/reviewer context switch.
set -eu

SC_DIR="${SC_DIR:-$(cd "$(dirname "$0")/../../superConductor" && pwd)}"
BASELINE="$(dirname "$0")/../ops/phase-2/superconductor-baseline.txt"

if [ ! -d "$SC_DIR" ]; then
	echo "gate-iso1: SKIP — $SC_DIR not found on this machine" >&2
	exit 0
fi

head=$(git -C "$SC_DIR" rev-parse HEAD)
tree=$(git -C "$SC_DIR" ls-tree -r HEAD | git -C "$SC_DIR" hash-object --stdin)

if [ ! -f "$BASELINE" ]; then
	mkdir -p "$(dirname "$BASELINE")"
	{
		echo "head=$head"
		echo "tree=$tree"
	} > "$BASELINE"
	echo "gate-iso1: PASS (baseline captured: $head)"
	exit 0
fi

base_head=$(grep '^head=' "$BASELINE" | cut -d= -f2)
base_tree=$(grep '^tree=' "$BASELINE" | cut -d= -f2)

if [ "$head" != "$base_head" ] || [ "$tree" != "$base_tree" ]; then
	echo "gate-iso1: FAIL — superConductor changed during the phase" >&2
	echo "  baseline head=$base_head tree=$base_tree" >&2
	echo "  now      head=$head tree=$tree" >&2
	exit 1
fi

echo "gate-iso1: PASS — superConductor unchanged (head=$head)"
