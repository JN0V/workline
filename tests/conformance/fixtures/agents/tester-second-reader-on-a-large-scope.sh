#!/bin/sh
# A cmd: agent on a Scope past the tester's context budget: its task,
# and its second reader's, the tester's task and its answer, are read in
# parts; a part asked apart notes nothing. The reader objects to a test
# of 900 bytes; told so, the tester sends 601. Each test file carries
# 400 lines of notes: the answer is long too.
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q '^# Part [0-9]* of [0-9]* of your task'; then
	echo '[]'
	exit 0
fi
if printf '%s\n' "$prompt" | grep -q "^# The tester's task"; then
	echo '- note: "OBJECTION: a limit of 700 bytes in place of 600 still passes this test, which sends 900 bytes: send 601 bytes, the first one over."'
	exit 0
fi
bytes=900
if printf '%s\n' "$prompt" | grep -q 'A second reader read your answer'; then
	bytes=601
fi
notes=$(awk 'BEGIN { for (i = 1; i <= 400; i++) printf "      # a note on the payload, line %04d of the reasons it holds\n", i }')
cat <<YAML
- patch:
    file: tests/test_over_600_refused.sh
    content: |
      # Over the limit: Given a payload over 600 bytes, When I check it, Then it is refused.
$notes
      . ./lib.sh
      refused $bytes
- covers: {scenario: "Over the limit", tests: ["test_over_600_refused"]}
YAML
