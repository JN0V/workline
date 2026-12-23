#!/bin/sh
# A cmd: agent fixing line 10 of docs/tech/auth.md, in the `documented`
# fixture, cited from the setting, and moving `checked`, read from the
# prompt as a real agent would. HUNKS says how its hunks lie on the doc:
# overlap gives line 10 a second hunk over lines 9-10, which the first
# already changed (#3265's run: lines 1-4, then 3-5); reversed gives the
# hunk of line 10 before the one of the header; adjacent starts the hunk
# of line 10 on the line right after the header's hunk ends; past adds a
# line after line 99 of the 10-line doc; swapped gives the hunk of line 10,
# then the header's, its context running down to line 9 (#3265's parts
# swapped: lines 3 to 5, then 1 to 4); huge cites a line number no int holds.
prompt=$(cat)
old=$(printf '%s\n' "$prompt" | sed -n 's/^ *4 | checked: //p' | head -1)
new=$(printf '%s\n' "$prompt" | sed -n 's/.*sets `checked: \([0-9a-f]*\)`.*/\1/p' | head -1)
header() {
	cat <<YAML
    @@ -3,3 +3,3 @@
     sources: [src/auth/token.go]
    -checked: $old
    +checked: $new
     ---
YAML
}
line10() {
	cat <<'YAML'
    @@ -8,3 +8,3 @@
     ## Token refresh
     
    -Access tokens last one hour.
    +Access tokens last two hours.
YAML
}
printf '%s\n' '- patch: |' '    --- a/docs/tech/auth.md' '    +++ b/docs/tech/auth.md'
case "$HUNKS" in
overlap)
	header
	line10
	cat <<'YAML'
    @@ -9,2 +9,2 @@
     
    -Access tokens last one hour.
    +Access tokens last 120 minutes.
YAML
	;;
reversed)
	line10
	header
	;;
adjacent)
	header
	cat <<'YAML'
    @@ -6,5 +6,5 @@
     # Authentication
     
     ## Token refresh
     
    -Access tokens last one hour.
    +Access tokens last two hours.
YAML
	;;
past)
	header
	line10
	cat <<'YAML'
    @@ -99,0 +100,1 @@
    +Tokens are refreshed on each request.
YAML
	;;
swapped)
	line10
	cat <<YAML
    @@ -3,7 +3,7 @@
     sources: [src/auth/token.go]
    -checked: $old
    +checked: $new
     ---
     # Authentication
     
     ## Token refresh
     
YAML
	;;
huge)
	header
	cat <<'YAML'
    @@ -99999999999999999999,3 +99999999999999999999,3 @@
     ## Token refresh
     
    -Access tokens last one hour.
    +Access tokens last two hours.
YAML
	;;
esac
cat <<'YAML'
- claim:
    lines: "10"
    status: contradicted
    quote: "Access tokens last one hour."
    source:
      path: src/auth/token.go
      quote: "const TokenTTL = 7200"
    why: "7200 seconds are two hours"
YAML
