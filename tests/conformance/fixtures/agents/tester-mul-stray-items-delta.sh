#!/bin/sh
# tester-mul-unchecked-delta.sh, each of its two answers ending with an
# item that is the engine's to write: a label, then a comment.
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
- comment: "The lint finding is fixed."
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
- label: {add: [tests-written]}
YAML
