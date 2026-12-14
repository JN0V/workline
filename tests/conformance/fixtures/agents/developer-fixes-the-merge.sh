#!/bin/sh
# A cmd: agent on a round that brings its branch up to date (ADR-0078,
# decision 12): its worktree holds the branch with main merged in, clean,
# and main's test that lib.sh defines two functions red on it, the
# branch's mul() being a third. It fixes that test, a file main brought,
# to count three, and answers a note. EDIT=other: it edits a file neither
# side changed (README.md), refused.
set -eu
cat >/dev/null
[ -n "${WORKLINE_WORKTREE:-}" ] || { echo "no WORKLINE_WORKTREE" >&2; exit 1; }
grep -q '^mul()' lib.sh || { echo "main not merged into the branch: no mul() in lib.sh" >&2; exit 1; }
grep -q '^sub()' lib.sh || { echo "main not merged into the branch: no sub() in lib.sh" >&2; exit 1; }
if [ "${EDIT:-}" = other ]; then
	echo 'Edited by the round.' >> README.md
else
	printf '[ "$(grep -c "()" lib.sh)" = 3 ]\n' > tests/test_two_functions.sh
fi
echo "- note: \"tests/test_two_functions.sh: lib.sh holds main's sub() and this branch's mul() now\""
