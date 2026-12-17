#!/bin/sh
# A cmd: agent whose run as role $1 blocks at its token cap (ADR-0064,
# §2): asked as that role, it reports 4,500 tokens in and 200 out, and
# answers nothing readable; asked as any other role, it answers as the
# fixture agent $2 does, given the arguments after it.
role=$1 agent=$2
shift 2
in=$(cat)
case "$in" in
  *"You are the $role of a software project."*)
    printf 'tokens-in: 4500\ntokens-out: 200\n' > "$WORKLINE_CALL"
    echo 'not: [read'
    exit 0 ;;
esac
printf '%s\n' "$in" | sh "$(dirname "$0")/$agent" "$@"
