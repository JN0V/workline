#!/bin/sh
# A cmd: agent on a merge round (ADR-0067): its worktree holds the
# branch with main merged in, lib.sh's conflict markers in it. It keeps
# both sides, main's sub() and its own mul(), the markers gone. EDIT:
# leaves the markers (markers); or settles lib.sh and edits NOTES.md,
# a file main changed, not in conflict (other); or keeps its own side only,
# dropping main's sub() (ours). It answers a note.
# On the round after a merge pushed red, no marker left: it fixes
# tests/test_lib_lists.sh, which main brought, to count mul() too; or,
# told a red test is frozen, objects to it (frozen); or misses the red,
# a comment added to lib.sh (miss); or answers a note alone (note).
set -eu
task=$(cat)
[ -n "${WORKLINE_WORKTREE:-}" ] || { echo "no WORKLINE_WORKTREE" >&2; exit 1; }
if ! grep -q '^<<<<<<<' lib.sh; then
	case "${EDIT:-}" in
	frozen)
		echo "$task" | grep -q 'a frozen test' || { echo "the task does not say the red test is frozen" >&2; exit 1; }
		mkdir -p .workline
		printf -- '- test: tests/test_mul_by_zero.sh\n  line: 3\n  kind: wrong\n  why: main runs each test from tests/, so ./lib.sh is not found.\n' > .workline/objections.yaml
		echo "- note: \"tests/test_mul_by_zero.sh: frozen, objected to\""
		;;
	note)
		echo "- note: \"tests/test_lib_lists.sh: main's test, left to a person\""
		;;
	miss)
		echo '# mul multiplies' >> lib.sh
		echo "- note: \"lib.sh: a comment\""
		;;
	*)
		printf '[ "$(grep -c "() {" lib.sh)" = 3 ]\n' > tests/test_lib_lists.sh
		echo "- note: \"tests/test_lib_lists.sh: counts mul() too\""
		;;
	esac
	exit 0
fi
case "${EDIT:-}" in
markers) ;;
ours) printf 'add() { echo $(($1 + $2)); }\nmul() { echo $(($1 * $2)); }\n' > lib.sh ;;
*)
	printf 'add() { echo $(($1 + $2)); }\nsub() { echo $(($1 - $2)); }\nmul() { echo $(($1 * $2)); }\n' > lib.sh
	[ "${EDIT:-}" != other ] || echo 'Edited by the merge round.' >> NOTES.md
	;;
esac
echo "- note: \"lib.sh: kept main's sub() and this branch's mul()\""
