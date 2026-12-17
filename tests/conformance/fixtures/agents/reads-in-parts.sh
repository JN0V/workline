#!/bin/sh
# A cmd: agent for a task read in parts: a part asked apart answers a
# note; the call that answers on the whole says it read in parts. A part
# holding the word MARK-PAST-WINDOW fails as a model past its context
# window does; the answer told so says what it chose, and why.
in=$(cat)
case "$in" in
  *"# The rest of your task, read in parts"*)
    case "$in" in
      *"past your model's context window"*)
        echo '- note: "read in parts; one part was past my window: answered on what I read, that part named as left, for it repeats the lines around it"' ;;
      *) echo '- note: "read in parts: one answer on the whole task"' ;;
    esac ;;
  *"MARK-PAST-WINDOW"*)
    echo "API Error: 400 prompt is too long: 250000 tokens > 200000 maximum" >&2
    exit 1 ;;
  *"of your task, lines"*)
    echo '- note: "this part repeats the line of the task"' ;;
  *) echo '[]' ;;
esac
