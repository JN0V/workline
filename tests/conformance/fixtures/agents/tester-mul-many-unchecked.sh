#!/bin/sh
# A cmd: agent writing the tests of "Multiply two numbers", in the `tested`
# fixture, its test of "By zero" holding 2,000 `rm` lines the project's
# lint finds unchecked: a re-ask carrying its findings is far past the
# tester's context budget. Asked again for a delta, it sends that one
# file, each `rm` checked.
prompt=$(cat)
check=
if printf '%s\n' "$prompt" | grep -q 'tests-lint'; then
	check=' || exit 1'
fi
{
	echo '- patch:'
	echo '    file: tests/test_mul_by_zero.sh'
	echo '    content: |'
	echo '      . ./lib.sh'
	i=0
	while [ $i -lt 2000 ]; do
		echo "      rm -f mul.$i.out$check"
		i=$((i + 1))
	done
	echo '      [ "$(mul 5 0)" = 0 ]'
	if [ -z "$check" ]; then
		cat <<'YAML'
- patch:
    file: tests/test_mul_two_by_three.sh
    content: |
      . ./lib.sh
      [ "$(mul 2 3)" = 6 ]
- covers: {scenario: "Two by three", tests: ["test_mul_two_by_three"]}
- covers: {scenario: "By zero", tests: ["test_mul_by_zero"]}
YAML
	fi
}
