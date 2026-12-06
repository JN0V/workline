#!/bin/sh
# A cmd: agent in a round on a red it does not fix: it only appends a
# line to lib.sh, so each round pushes a new head and the red stays.
set -eu
cat >/dev/null
[ -n "${WORKLINE_WORKTREE:-}" ] || { echo "no WORKLINE_WORKTREE" >&2; exit 1; }
echo "# tried" >> lib.sh
echo "- note: \"lib.sh: tried, the red is still there\""
