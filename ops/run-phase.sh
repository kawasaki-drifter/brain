#!/bin/zsh
# brain phase driver: one builder context, then one fresh reviewer context.
# Usage: ops/run-phase.sh <N> [builder|reviewer|both]   (default both)
# Writes ops/phase-N/STATUS as it goes; logs in ops/phase-N/logs (not committed).
set -u
N="$1"; WHAT="${2:-both}"
REPO="/Users/dave/code/ai-root/brain"
DIR="$REPO/ops/phase-$N"
mkdir -p "$DIR/logs"
cd "$REPO" || exit 2
export PATH="$HOME/.local/go/bin:/opt/homebrew/bin:$PATH"
export BASH_MAX_TIMEOUT_MS=2700000 BASH_DEFAULT_TIMEOUT_MS=600000
status() { print -r -- "$(date -u +%FT%TZ) $*" >> "$DIR/STATUS"; }

run_role() {
  local role="$1" brief="$2" log="$DIR/logs/$1-$(date +%Y%m%d-%H%M%S).log"
  status "$role START (log $log)"
  {
    print -r -- "You are the ${(U)role} for brain phase $N. Your brief follows. Repo: $REPO."
    print -r -- ""
    cat "$brief"
  } | claude -p --permission-mode acceptEdits --output-format text > "$log" 2>&1
  local rc=$?
  status "$role END rc=$rc"
  return $rc
}

if [[ "$WHAT" == builder || "$WHAT" == both ]]; then
  run_role builder "$DIR/${BRIEF:-BRIEF.md}" || { status "builder failed; reviewer not started"; exit 1; }
fi
if [[ "$WHAT" == both ]]; then
  dirty=$(git -C "$REPO" status --porcelain | grep -v "ops/phase-$N/STATUS" || true)
  if [[ -n "$dirty" ]]; then
    status "builder left uncommitted work; reviewer NOT started: $(print -r -- "$dirty" | tr '\n' ' ')"
    exit 3
  fi
fi
if [[ "$WHAT" == reviewer || "$WHAT" == both ]]; then
  run_role reviewer "$DIR/${REVIEW:-REVIEW-BRIEF.md}"
  v=$(git -C "$REPO" show "phase-$N:ops/phase-$N/REVIEW.md" 2>/dev/null | grep -m1 -E '^[#[:space:]]*VERDICT:' || echo "VERDICT: (no review file)")
  status "$v"
fi
status "DONE"
