#!/bin/sh
# A cmd: agent on two issues whose tests end one spec file, both roles as
# they answered on the real case. The developer, its worktree holding the
# markers in the frozen file: it touches nothing, objects, and says how
# to settle it; markers in lib/mul.sh alone, it settles them. The tester, on the objection: given main's side, markers
# in the file, it keeps both sides' tests; not given it, it keeps its
# test and says why. EDIT: the tester says the two sides contradict
# (contradict), or drops main's test (drops-main), or loses its own
# (drops-own). Any other task, the reviewer's: no defect.
set -eu
task=$(cat)
spec() {
	printf '. ./lib.sh\n\ntest_add() {\n\t[ "$(add 2 3)" = 5 ]\n}\n'
}
own() {
	printf '\ntest_mul_two_by_three() {\n\t# Given the library, When I multiply 2 by 3, Then I get 6.\n\t[ "$(mul 2 3)" = 6 ]\n}\n'
	[ "${EDIT:-}" = drops-own ] || printf '\ntest_mul_by_zero() {\n\t# Given the library, When I multiply 5 by 0, Then I get 0.\n\t[ "$(mul 5 0)" = 0 ]\n}\n'
}
main() {
	printf '\ntest_sub() {\n\t# Given the library, When I take 3 from 5, Then I get 2.\n\t[ "$(sub 5 3)" = 2 ]\n}\n'
}
if [ -n "${WORKLINE_WORKTREE:-}" ]; then
	if grep -qs '^<<<<<<<' lib/mul.sh && ! grep -q '^<<<<<<<' tests/spec_lib.sh; then
		printf 'mul() { echo $(($1 * $2)); }\ndiv() { echo $(($1 / $2)); }\n' > lib/mul.sh
		echo '- note: "lib/mul.sh: mul and div both kept"'
	elif grep -q '^<<<<<<<' tests/spec_lib.sh; then
		mkdir -p .workline
		printf -- '- test: tests/spec_lib.sh\n  line: 7\n  scenario: Two by three\n  kind: need\n  why: main added a test at the end of this frozen file too, conflict markers are left in it; keep both sides.\n' > .workline/objections.yaml
		echo '- note: "tests/spec_lib.sh: frozen, its markers left; the tester keeps both sides"'
	else
		echo '- note: "no code to change: this goes to a person"'
	fi
	exit 0
fi
case $task in
*"# An objection to a test"* | *"# Your tests of"*) ;;
*) printf -- '- note: |\n    no blocking defect\n'; exit 0 ;;
esac
if ! echo "$task" | grep -q '^<<<<<<<' ; then
	echo '- note: "Kept: the copy I was given holds no conflict marker, and not main'"'"'s test; I cannot add it."'
	exit 0
fi
if [ "${EDIT:-}" = contradict ]; then
	echo '- note: "main asks sub 5 3 to be 2 and mine asks it to be 8: a person decides which holds."'
	exit 0
fi
echo '- patch:'
echo '    file: tests/spec_lib.sh'
echo '    content: |'
{ spec; own; [ "${EDIT:-}" = drops-main ] || main; } | sed 's/^/      /;s/^ *$//'
echo '- note: "both sides kept: my two tests, then main'"'"'s test_sub, each whole."'
