# The process engineer's agent, standing for the model on the fixture
# days under runs/ (#89). It stands for the model's reading, not its
# judgement: what these cases prove is the plumbing around the role (the
# role's files reaching the task, the shared pre's `runs` and `issues`
# given, the shared post applying an issue or a comment), not that a
# model writes a good proposal; that is tried for real (#89's `## Tried`).
#
# So it acts only on what its task holds, nothing written in here:
# - the role's instruction: without its rules (a loop is ten runs or
#   more; without the run records, nothing), it answers nothing;
# - the run records: each run's id, its role, its issue, its tokens,
#   counted from the records as the task gives them;
# - the open issues: one whose title is the loop's, by its number.
task=$(cat)
say_note() { printf -- '- note: "%s"\n' "$1"; }

# The role's instruction, or nothing: emptying or breaking it turns the
# cases red, as the model would no longer know what to look for.
case "$task" in
*"ten runs or more in a day is a loop"*) ;;
*) echo '[]'; exit 0 ;;
esac
case "$task" in
*"Without the run records, open no issue"*) ;;
*) echo '[]'; exit 0 ;;
esac

runid='[0-9]\{8\}T[0-9]\{6\}\.[0-9]\{9\}-[a-z-]*'
if ! printf '%s\n' "$task" | grep -q "$runid"; then
  say_note "The run records are not given: no issue, no comment."
  exit 0
fi
ids=$(printf '%s\n' "$task" | grep -o "$runid" | grep -- '-developer$' | sort -u)
count=$(printf '%s\n' "$ids" | grep -c developer)
if [ "$count" -lt 10 ]; then
  say_note "$count developer runs on the day: below ten, no loop; a failure seen once is a note."
  exit 0
fi

# The tokens, as the records hold them: each developer call's tokens in
# and out, read under the run's id until the next run's.
tokens=$(printf '%s\n' "$task" | awk '
  /[0-9]T[0-9]+\.[0-9]+-[a-z]/ { dev = ($0 ~ /[0-9]T[0-9]+\.[0-9]+-developer/) }
  dev { while (match($0, /"tokens-(in|out)":[0-9]+/)) { t = substr($0, RSTART, RLENGTH); sub(/.*:/, "", t); s += t; $0 = substr($0, RSTART + RLENGTH) } }
  END { print s + 0 }')
# The issue the runs were on, as the records name it.
on=$(printf '%s\n' "$task" | awk '/kind: issue/ {k=1; next} k && /id: [0-9]+/ {sub(/.*id: /, ""); print; k=0}' | sort | uniq -c | sort -rn | awk 'NR==1 {print $2}')
day=$(printf '%s\n' "$ids" | head -1 | cut -c1-8)
day="$(printf '%s' "$day" | cut -c1-4)-$(printf '%s' "$day" | cut -c5-6)-$(printf '%s' "$day" | cut -c7-8)"
title="The developer runs again and again on issue $on"
list=$(printf '%s\n' "$ids" | sed 's/^/        - /')

# An open issue already on that loop, by its title and its number.
open=$(printf '%s\n' "$task" | grep -F "$title" | grep -o '#[0-9]*' | head -1 | tr -d '#')
if [ -n "$open" ]; then
  cat <<EOF
- comment:
    issue: $open
    body: |
      Seen again on $day: $count developer runs on issue $on, $tokens tokens, the issue unmoved:

$list
EOF
  exit 0
fi
cat <<EOF
- issue:
    title: "$title"
    body: |
      ## Need

      The person who runs the line pays for runs that move nothing: a step
      looping on one issue spends the project's token budget and holds
      the queue.

      ## Example

      $count developer runs on issue $on on $day, $tokens tokens, the
      issue unmoved:

$list

      ## Validation

      - **Loop stopped:** Given a step ran 10 times on one issue without
        moving it, When it would run again, Then it does not.
EOF
