#!/bin/sh
# A cmd: agent writing the tests of "Multiply two numbers", in the `tested`
# fixture, whose test of "By zero" removes a file without checking it, as
# the project's lint finds (tester-mul-unchecked-once.sh). Asked again for
# a delta, told the lint's finding, it sends that one file alone, fixed;
# asked again whole, it sends nothing it can be read by.
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q 'tests-lint'; then
	printf '%s\n' "$prompt" | grep -q 'send only what changes' || { echo "not asked for a delta" >&2; exit 1; }
	cat <<'YAML'
- patch:
    file: tests/test_mul_by_zero.sh
    content: |
      # Scenario: By zero
      # Given the library, When I multiply 5 by 0, Then I get 0.
      . ./lib.sh
      rm -f mul.out || exit 1
      [ "$(mul 5 0)" = 0 ]
YAML
	exit 0
fi
cat <<'YAML'
- patch:
    file: tests/test_mul_two_by_three.sh
    content: |
      # Scenario: Two by three
      # Given the library, When I multiply 2 by 3, Then I get 6.
      . ./lib.sh
      [ "$(mul 2 3)" = 6 ]
- patch:
    file: tests/test_mul_by_zero.sh
    content: |
      # Scenario: By zero
      # Given the library, When I multiply 5 by 0, Then I get 0.
      . ./lib.sh
      rm -f mul.out
      [ "$(mul 5 0)" = 0 ]
- covers: {scenario: "Two by three", tests: ["test_mul_two_by_three"]}
- covers: {scenario: "By zero", tests: ["test_mul_by_zero"]}
YAML
