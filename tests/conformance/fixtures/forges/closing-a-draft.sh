#!/bin/sh
# A forge plugged by a command (docs/spec/forge-command.md), for the cases
# of a close that deletes the branch. It writes each request, one line, to
# .git/forge-requests.jsonl in the repository it runs in, and answers as a
# forge holding issue 976, closed, and the tester's Draft of it, open from
# workline/tester/issue-976 until close-merge-request closes it.
set -eu
req=$(cat)
printf '%s\n' "$req" >> .git/forge-requests.jsonl
case "$WORKLINE_FORGE_OPERATION" in
issue) echo '{"id": 976, "title": "doctor says all is set up", "body": "x", "labels": [], "closed": true}' ;;
open-merge-requests)
	if [ -f .git/forge-draft-closed ]; then
		echo '{"branches": []}'
	else
		echo '{"branches": ["workline/tester/issue-976"]}'
	fi ;;
close-merge-request) touch .git/forge-draft-closed && echo '{}' ;;
*) echo '{}' ;;
esac
