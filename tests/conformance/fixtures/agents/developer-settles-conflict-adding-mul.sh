#!/bin/sh
# A cmd: agent on a merge round, its worktree holding the markers of
# lib.sh: it settles them with a mul() that adds, so the frozen tests
# of #3 turn red on the merge. It answers a note.
set -eu
cat >/dev/null
[ -n "${WORKLINE_WORKTREE:-}" ] || { echo "no WORKLINE_WORKTREE" >&2; exit 1; }
grep -q '^<<<<<<<' lib.sh || { echo "no conflict markers in lib.sh" >&2; exit 1; }
printf 'add() { echo $(($1 + $2)); }\nmul() { echo $(($1 + $2)); }\n' > lib.sh
echo "- note: \"lib.sh: settled with one mul()\""
