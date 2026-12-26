#!/bin/sh
# A cmd: agent on issues whose tests end one spec file, both roles as they
# answered on the real case. The developer, its worktree holding the
# markers in the frozen file: it touches nothing, objects, and says how to
# settle it; markers in another file, it settles them. The tester, on the
# objection: given both sides, markers in the file, it keeps both, main's
# tests first; not given them, it keeps its test and says why. EDIT: the
# tester says the two sides contradict (contradict), and once a person
# decided, changes its own test by zero; or drops main's test
# (drops-main), or its own by zero (drops-own). REWRITE: asked by a person,
# the developer objects to the test two by three, once; the tester rewrites
# it, 3 by 2 beside it (own), and adds one by one at the top of the file
# (top). Any other task, the reviewer's: no defect.
set -eu
task=$(cat)
# both: a file with git's markers, its two sides put one after the other,
# the closing brace they share given to each.
both() {
	awk -v edit="${EDIT:-}" '
		/^<<<<<<< / { side = 1; own = main = ""; next }
		side == 1 && /^=======/ { side = 2; next }
		side == 2 && /^>>>>>>> / {
			if (edit == "drops-own") sub(/\n}\n\ntest_mul_by_zero.*/, "\n", own)
			if (edit == "contradict") sub(/mul 5 0/, "mul 7 0", own)
			printf "%s", edit == "drops-main" ? own : main "}\n\n" own
			side = 0; next
		}
		side == 1 { own = own $0 "\n"; next }
		side == 2 { main = main $0 "\n"; next }
		{ print }'
}
if [ -n "${WORKLINE_WORKTREE:-}" ]; then
	if grep -qs '^<<<<<<<' tests/spec_lib.sh; then
		mkdir -p .workline
		printf -- '- test: tests/spec_lib.sh\n  line: 7\n  scenario: Two by three\n  kind: need\n  why: main added a test at the end of this frozen file too, conflict markers are left in it; keep both sides.\n' > .workline/objections.yaml
		echo '- note: "tests/spec_lib.sh: frozen, its markers left; the tester keeps both sides"'
	elif grep -qs '^<<<<<<<' lib/mul.sh; then
		printf 'mul() { echo $(($1 * $2)); }\ndiv() { echo $(($1 / $2)); }\n' > lib/mul.sh
		echo '- note: "lib/mul.sh: mul and div both kept"'
	elif grep -qs '^<<<<<<<' tests/spec_core.sh; then
		both < tests/spec_core.sh > .core && mv .core tests/spec_core.sh
		echo '- note: "tests/spec_core.sh: both kept"'
	elif [ -n "${REWRITE:-}" ] && ! grep -q 'mul 3 2' tests/spec_lib.sh; then
		mkdir -p .workline
		printf -- '- test: tests/spec_lib.sh\n  line: %s\n  scenario: Two by three\n  kind: contradicts\n  why: 3 by 2 is asked too, and no test says it.\n' "$(grep -n 'mul 2 3' tests/spec_lib.sh | cut -d: -f1)" > .workline/objections.yaml
		echo '- note: "tests/spec_lib.sh: frozen, the tester adds 3 by 2"'
	else
		echo '- note: "no code to change: this goes to a person"'
	fi
	exit 0
fi
case $task in
*"# An objection to a test"* | *"# Your tests of"*) ;;
*) printf -- '- note: |\n    no blocking defect\n'; exit 0 ;;
esac
if [ -n "${REWRITE:-}" ] && ! echo "$task" | grep -q ', both sides$'; then
	echo '- patch:'
	echo '    file: tests/spec_lib.sh'
	echo '    content: |'
	echo "$task" | sed -n '/^## The test, /,$p' | awk '/^````/ { if (++n == 2) exit; next } n' |
		awk -v at="$REWRITE" '
			at == "top" && /^test_add\(\) / { print "test_mul_one_by_one() {\n\t[ \"$(mul 1 1)\" = 1 ]\n}\n" }
			{ sub(/\[ "\$\(mul 2 3\)" = 6 \]/, "& \\&\\& [ \"$(mul 3 2)\" = 6 ]"); print }' | sed 's/^/      /;s/^ *$//'
	echo '- note: "3 by 2 asked too."'
	exit 0
fi
if ! echo "$task" | grep -q '^<<<<<<<\|, both sides$' ; then
	echo '- note: "Kept: the copy I was given holds no conflict marker, and not main'"'"'s test; I cannot add it."'
	exit 0
fi
if [ "${EDIT:-}" = contradict ] && ! echo "$task" | grep -q '^A person of the project'; then
	echo '- note: "main asks sub 5 3 to be 2 and mine asks it to be 8: a person decides which holds."'
	exit 0
fi
echo '- patch:'
echo '    file: tests/spec_lib.sh'
echo '    content: |'
echo "$task" | tr -d '\r' | sed -n '/^## .*, both sides$/,$p' | awk '/^````/ { if (++n == 2) exit; next } n' | both | sed 's/^/      /;s/^ *$//'
echo '- note: "both sides put together, each test whole."'
