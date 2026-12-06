#!/bin/sh
# A cmd: agent playing the product owner's Order, as the instruction asks
# it: the priority is worked out from what it is given. The issues come in
# its prompt (title, body, "Waits on", a person's priority); the gaps come
# from the status pages of the repository's roles, `## Gaps to 1.0`, read
# at $FIXTURES/../../../roles, or from the one page named in $1 (a case
# that needs a gap marked closed). Priority 1 only for an issue that names
# an open gap, or links an issue it holds that names one; any other, 3,
# with one line why. A person's priority is kept: a note says so when the
# issue names no gap. It follows the rule only when its prompt carries it
# (a rule about gaps, and a priority 3); without, it orders at 2 as
# before.
pages="$FIXTURES/../../../roles"
awk -v pages="$pages" -v override="$1" '
function judged(block, id,   b) {
	if (block !~ (id "([^0-9]|$)")) return 0
	b = tolower(block)
	if (b ~ /closed/) return 0
	return (b ~ /open/) ? 1 : 0
}
function gapopen(id,   role, dir, f, line, insec, cur, res) {
	if (override != "") {
		f = override
	} else {
		role = id
		sub(/ G[0-9]+$/, "", role)
		dir = role
		gsub(/ /, "-", dir)
		f = pages "/" dir "/docs/status.md"
	}
	insec = 0; cur = ""; res = 0
	while ((getline line < f) > 0) {
		if (line ~ /^## /) {
			if (insec) res = res || judged(cur, id)
			cur = ""
			insec = (line ~ /^## Gaps to 1\.0/)
			continue
		}
		if (!insec) continue
		if (line ~ /^[-*] /) {
			res = res || judged(cur, id)
			cur = line
		} else {
			cur = cur " " line
		}
	}
	if (insec) res = res || judged(cur, id)
	close(f)
	return res
}
function scan(id,   s, g) {
	s = txt[id]
	named[id] = ""
	opened[id] = ""
	while (match(s, /(reviewer|developer|tester|product owner) G[0-9]+/)) {
		g = substr(s, RSTART, RLENGTH)
		if (named[id] == "") named[id] = g
		if (gapopen(g)) { opened[id] = g; break }
		s = substr(s, RSTART + RLENGTH)
	}
}
BEGIN { n = 0; inissue = 0 }
{
	all = all "\n" $0
	if ($0 ~ /^## #[0-9]+ /) {
		cur = $2
		sub(/^#/, "", cur)
		ids[++n] = cur
		txt[cur] = $0
		inissue = 1
		next
	}
	if ($0 ~ /^# /) { inissue = 0; next }
	if (!inissue) next
	if ($0 ~ /^Priority: .*a person.s: kept/) person[cur] = 1
	if ($0 ~ /^Waits on: /) { waits[cur] = $0; next }
	txt[cur] = txt[cur] "\n" $0
}
END {
	low = tolower(all)
	gate = (low ~ /gap/ && low ~ /priority:? ?3/)
	for (i = 1; i <= n; i++) scan(ids[i])
	out = 0
	for (i = 1; i <= n; i++) {
		id = ids[i]
		level = 2
		why = "Next after the others."
		if (gate) {
			held = ""
			for (j = 1; j <= n; j++) {
				m = ids[j]
				if (m == id || opened[m] == "") continue
				if (index(waits[m], "#" id " (open") > 0 && txt[id] ~ ("#" m "([^0-9]|$)")) held = m
			}
			if (opened[id] != "") {
				level = 1
				why = "it names " opened[id] ", open on its status page."
			} else if (held != "") {
				level = 1
				why = "it holds #" held ", which names an open gap."
			} else {
				level = 3
				if (named[id] != "") why = "its only gap, " named[id] ", is closed."
				else why = "it names no gap and holds no gap issue."
			}
		}
		if (person[id]) {
			if (gate && level == 3) {
				if (named[id] == "") printf "- note: \"#%s keeps the priority a person set: it names no gap.\"\n", id
				else printf "- note: \"#%s keeps the priority a person set: it names no open gap.\"\n", id
				out++
			}
			continue
		}
		printf "- order: {issue: %s, priority: %d, why: \"%s\"}\n", id, level, why
		out++
	}
	if (out == 0) print "- note: \"nothing to propose\""
}
'
