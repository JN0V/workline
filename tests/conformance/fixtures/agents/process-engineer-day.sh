# The process engineer's agent, standing for the model on the fixture day
# runs/loop-day (#89): it acts only on what its task holds. The run
# records given (the shared pre's `runs`): ten developer runs on issue 7,
# each named by its id. The open issues given (`issues`): one already on
# that loop. With an issue already on the loop, it comments the day's
# evidence there; with none, it opens one issue whose Example names the
# runs; without the records, it does nothing.
task=$(cat)
ids=$(printf '%s\n' "$task" | grep -o '20261129T08[0-5][05]00\.000000000-developer' | sort -u)
count=$(printf '%s\n' "$ids" | grep -c developer)
if [ "$count" -lt 10 ]; then
  echo '[]'
  exit 0
fi
list=$(printf '%s\n' "$ids" | sed 's/^/        - /')
case "$task" in
*"The developer runs again and again on issue 7"*)
  cat <<EOF
- comment:
    issue: 9
    body: |
      Seen again on 2026-11-29: $count developer runs on issue 7, 420000 tokens, the issue unmoved:

$list
EOF
  ;;
*)
  cat <<EOF
- issue:
    title: "The developer runs again and again on issue 7"
    body: |
      ## Need

      The person who runs the line pays for runs that move nothing: a step
      looping on one issue spends the project's token budget and holds
      the queue.

      ## Example

      $count developer runs on issue 7 on 2026-11-29, between 08:00 and
      08:45, 420000 tokens, the issue unmoved:

$list

      ## Validation

      - **Loop stopped:** Given a step ran 10 times on one issue without
        moving it, When it would run again, Then it does not.
EOF
  ;;
esac
