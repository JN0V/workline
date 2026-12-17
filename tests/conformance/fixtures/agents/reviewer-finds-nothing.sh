#!/bin/sh
# A cmd: agent whose reviewer finds nothing: asked as the reviewer, it
# answers no finding; asked as any other role, it answers as the fixture
# agent $1 does, given the arguments after it.
agent=$1
shift
in=$(cat)
case "$in" in
  *"You are the reviewer of a software project."*) echo '[]'; exit 0 ;;
esac
printf '%s\n' "$in" | sh "$(dirname "$0")/$agent" "$@"
