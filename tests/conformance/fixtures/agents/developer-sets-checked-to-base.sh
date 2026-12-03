#!/bin/sh
# A cmd: agent on a review round whose pull request's doc names, in
# `checked`, a commit of its own branch: it sets it to the merge-base of
# its branch and the default branch, a commit the base holds, and answers
# a note.
set -eu
cat >/dev/null
[ -n "${WORKLINE_WORKTREE:-}" ] || { echo "no WORKLINE_WORKTREE" >&2; exit 1; }
base=$(git merge-base HEAD origin/main)
sed -i "s/^checked: .*/checked: $base/" docs/tech/lib.md
echo "- note: \"docs/tech/lib.md: checked set to the base's commit\""
