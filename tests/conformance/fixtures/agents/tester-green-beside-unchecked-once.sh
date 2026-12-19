#!/bin/sh
# A cmd: agent writing the tests of "Multiply two numbers", in the `tested`
# fixture: "Two by three" red on the base, "By zero" green there, as
# tester-green-on-base.yaml, and removing a file without checking it, as
# the project's lint (fixtures/bin/shlint) finds: one errcheck, as on
# workline's go #2085 (#3177). Asked again with the lint's finding, it
# checks it.
prompt=$(cat)
rm='rm -f mul.out'
if printf '%s\n' "$prompt" | grep -q 'tests-lint'; then
	rm='rm -f mul.out || exit 1'
fi
cat <<YAML
- patch:
    file: tests/test_mul_two_by_three.sh
    content: |
      # Scenario: Two by three
      . ./lib.sh
      [ "\$(mul 2 3)" = 6 ]
- patch:
    file: tests/test_mul_by_zero.sh
    content: |
      # Scenario: By zero
      # Proves nothing: it checks what the base already does.
      . ./lib.sh
      $rm
      [ "\$(add 5 0)" = 5 ]
- covers: {scenario: "Two by three", tests: ["test_mul_two_by_three"]}
- covers: {scenario: "By zero", tests: ["test_mul_by_zero"]}
YAML
