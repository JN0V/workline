#!/bin/sh
# A cmd: agent on a bug: its tester names docs-checks, and told a bug
# takes only a test red on the base, writes that test; its second reader
# objects. Asked again, it keeps its test when its prompt gives it back,
# the answer the reader objected to; shown its refused docs-checks note
# instead, its test is lost, and it names none.
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q "^# The tester's answer"; then
	echo '- note: "OBJECTION: a mul that returns 6 for any input still passes; check 2 by 4 too."'
	exit 0
fi
if printf '%s\n' "$prompt" | grep -q 'A second reader read your answer'; then
	if ! printf '%s\n' "$prompt" | grep -q '^## tests/test_mul_two_by_three.sh'; then
		echo '- note: "proof: none — my test is not given back to me."'
		exit 0
	fi
	cat <<'YAML'
- patch:
    file: tests/test_mul_two_by_three.sh
    content: |
      # Scenario: Two by three
      . ./lib.sh
      [ "$(mul 2 3)" = 6 ] && [ "$(mul 2 4)" = 8 ]
- covers: {scenario: "Two by three", tests: ["test_mul_two_by_three"]}
YAML
	exit 0
fi
if printf '%s\n' "$prompt" | grep -q 'bug-proof-new-tests'; then
	cat <<'YAML'
- patch:
    file: tests/test_mul_two_by_three.sh
    content: |
      # Scenario: Two by three
      . ./lib.sh
      [ "$(mul 2 3)" = 6 ]
- covers: {scenario: "Two by three", tests: ["test_mul_two_by_three"]}
YAML
	exit 0
fi
echo '- note: "proof: docs-checks — the issue reads as a wording slip."'
