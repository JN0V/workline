#!/bin/sh
# A cmd: agent whose tester's test passes on the base already: told so,
# asked again, its call fails, a machine error that ends the run after its
# second reader said NO OBJECTION (#3154). Run again, the tester gives the
# same answer: its reader's reading is the same input's.
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q "^# The tester's answer"; then
	echo '- note: NO OBJECTION'
	exit 0
fi
if printf '%s\n' "$prompt" | grep -q 'test-green-on-base'; then
	echo 'sim: the agent run failed' >&2
	exit 1
fi
cat <<'YAML'
- patch:
    file: tests/test_add_two_and_three.sh
    content: |
      # Scenario: Two and three
      . ./lib.sh
      [ "$(add 2 3)" = 5 ]
- covers: {scenario: "Two and three", tests: ["test_add_two_and_three"]}
YAML
