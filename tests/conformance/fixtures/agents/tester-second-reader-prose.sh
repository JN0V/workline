#!/bin/sh
# A cmd: agent whose second reader answers in prose, no `- note:` list, as
# on tester/dc-191 (#2326). Asked again, told its answer could not be read, it
# answers its objection as a note; with ALWAYS set, prose again. The
# tester sends 900 bytes, a test a cheap wrong limit of 700 still passes;
# told the objection, 601.
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q "^# The tester's answer"; then
	if [ -z "$ALWAYS" ] && printf '%s\n' "$prompt" | grep -q '^# Your previous answer was refused'; then
		echo '- note: "OBJECTION: a limit of 700 bytes in place of 600 still passes this test, which sends 900 bytes: send 601 bytes, the first one over."'
		exit 0
	fi
	cat <<'PROSE'
I read the test and the code. The test sends 900 bytes, so a limit of
700 bytes in place of 600 would still pass it. It should send 601 bytes.
PROSE
	exit 0
fi
bytes=900
if printf '%s\n' "$prompt" | grep -q 'A second reader read your answer'; then
	bytes=601
fi
cat <<YAML
- patch:
    file: tests/test_over_600_refused.sh
    content: |
      # Over the limit: Given a payload over 600 bytes, When I check it, Then it is refused.
      . ./lib.sh
      refused $bytes
- covers: {scenario: "Over the limit", tests: ["test_over_600_refused"]}
YAML
