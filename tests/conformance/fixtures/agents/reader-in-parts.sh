#!/bin/sh
# A cmd: agent as the reviewer's reader asked in parts: each part answers
# that nothing holds the merge. The engine builds its prompt, so a part
# past the reviewer's context budget is refused before it runs.
# READER_PARTS_SLOW: "<k>:<seconds>", part k answers after that long.
# READER_PARTS_DOWN: the parts ("2 3") whose every call fails as an
# overloaded provider does.
# READER_PARTS_WANT: a text every part's question holds; else it fails,
# saying so.
task=$(cat)
k=$(printf '%s\n' "$task" | sed -n 's/.*This is part \([0-9][0-9]*\) of [0-9][0-9]*\..*/\1/p' | head -n 1)
[ -n "$k" ] || { echo "reader stand-in: not a part of the reader's question" >&2; exit 1; }
if [ -n "${READER_PARTS_WANT:-}" ]; then
	case $task in
	*"$READER_PARTS_WANT"*) ;;
	*) echo "reader stand-in: part $k does not hold \"$READER_PARTS_WANT\"" >&2; exit 1 ;;
	esac
fi
for down in ${READER_PARTS_DOWN:-}; do
	if [ "$down" = "$k" ]; then
		echo 'API Error: 529 Overloaded. This is a server-side issue, usually temporary.' >&2
		exit 1
	fi
done
case ${READER_PARTS_SLOW:-} in
"$k":*) sleep "${READER_PARTS_SLOW#*:}" ;;
esac
printf -- '- note: |\n    no blocking defect\n'
