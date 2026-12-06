#!/bin/sh
# A cmd: agent playing the product owner on issue 9 (#1773): it writes
# into the Scope the word of the answers its task quotes as not read
# before. Given both of Ann's new answers quoted unread, the refunded
# sale then the other currency, it writes both; given only the last, it
# writes that one alone.
task=$(cat)
nl='
'
case "$task" in
*"Not read before:$nl> A sale refunded the next month counts in that month.$nl${nl}Their latest:$nl> And a sale in another currency"*)
  scope='`src/export/csv.go`: the writer. A sale refunded the next month counts in that month; a sale in another currency counts at the day'"'"'s rate.'
  ;;
*)
  scope='`src/export/csv.go`: the writer. A sale in another currency counts at the day'"'"'s rate.'
  ;;
esac
printf '%s\n' "- refine: {issue: 9, scope: \"$scope\", sources: [src/export/csv.go], why: \"Ann's answers settle it: written into the Scope.\"}"
