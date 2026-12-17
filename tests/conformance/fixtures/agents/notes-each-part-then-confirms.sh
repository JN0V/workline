#!/bin/sh
# A cmd: agent that trusts its notes on a task read in parts: each part
# asked apart answers a note holding the part's own text (base64); the
# call answering on the whole decodes its notes back, then confirms every
# doc it can see in part 1 and in them (confirm-every-doc.sh).
fx=$(dirname "$0"); in=$(cat)
case "$in" in
  *"# The rest of your task, read in parts"*)
    { printf '%s\n' "$in"; printf '%s\n' "$in" | grep -o 'PARTB64:[A-Za-z0-9+/=]*' | sed 's/^PARTB64://' |
        while read -r b; do printf '%s' "$b" | base64 -d; done; } | sh "$fx/confirm-every-doc.sh" ;;
  *"of your task, lines"*) printf -- '- note: "PARTB64:%s"\n' "$(printf '%s\n' "$in" | base64 -w0)" ;;
  *) printf '%s\n' "$in" | sh "$fx/confirm-every-doc.sh" ;;
esac
