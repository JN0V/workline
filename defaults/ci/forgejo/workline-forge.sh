#!/bin/sh
# workline's forge on Forgejo or Gitea (Codeberg included), plugged by a
# command (docs/spec/forge-command.md):
#
#   forge: 'cmd:sh defaults/ci/forgejo/workline-forge.sh'     # .workline/config.yaml
#
# One request a run: JSON on the input, its answer as JSON on the output;
# an exit other than 0 says the forge is unreachable. Needs curl and jq, and:
#
#   FORGEJO_URL    https://codeberg.org, or your instance (no trailing /)
#   FORGEJO_TOKEN  a token with the repository's issue and pull request
#                  scopes, write, and the user's, read; read-only is
#                  enough for `workline item`; `comments` needs its user
#                  to administer the repository
#   FORGEJO_REPO   owner/name (default: read from the `origin` remote)
#
# Forgejo and Gitea answer the GitHub-like API /api/v1. A sample, written
# against their API documentation: not yet tried on a live instance.
set -eu

: "${FORGEJO_URL:?set FORGEJO_URL, e.g. https://codeberg.org}"
: "${FORGEJO_TOKEN:?set FORGEJO_TOKEN}"
if [ -z "${FORGEJO_REPO:-}" ]; then
	FORGEJO_REPO=$(git remote get-url origin | sed -E 's#\.git$##; s#^.*[:/]([^/]+/[^/]+)$#\1#')
fi
base="$FORGEJO_URL/api/v1/repos/$FORGEJO_REPO"
req=$(cat)
arg() { printf '%s' "$req" | jq -r "$1"; }
arg_json() { printf '%s' "$req" | jq -c "$1"; }

# api METHOD PATH [JSON]: the answer on the output; fails on any HTTP error.
api() {
	if [ $# -ge 3 ]; then
		printf '%s' "$3" | curl -fsS -X "$1" -H "Authorization: token $FORGEJO_TOKEN" \
			-H 'Content-Type: application/json' --data-binary @- "$base$2"
	else
		curl -fsS -X "$1" -H "Authorization: token $FORGEJO_TOKEN" "$base$2"
	fi
}

# all PATH: every page of a list, as one array.
all() {
	page=1
	out='[]'
	while :; do
		sep='?'
		case "$1" in *\?*) sep='&' ;; esac
		got=$(api GET "$1${sep}limit=50&page=$page") || exit 1
		len=$(printf '%s' "$got" | jq length) || exit 1
		[ "$len" -eq 0 ] && break
		out=$(printf '%s\n%s' "$out" "$got" | jq -sc add) || exit 1
		page=$((page + 1))
	done
	printf '%s' "$out"
}

# The comment holding a marker, by id, on an issue or pull request (they
# share numbers and comments on Forgejo, as on GitHub); with a login, the
# last that user wrote.
comment_with() { # number marker [login]
	cw=$(api GET "/issues/$1/comments") || exit 1
	printf '%s' "$cw" | jq -r --arg m "$2" --arg u "${3:-}" \
		'map(select((.body | contains($m)) and ($u == "" or .user.login == $u))) | if $u == "" then .[0] else .[-1] end | .id // empty'
}

# The token's user: workline's own account, whose comments keep the
# records a role reads back. A lookup refused, or no login,
# fails the operation, loud: never anyone taken for workline.
me() {
	user=$(curl -fsS -H "Authorization: token $FORGEJO_TOKEN" "$FORGEJO_URL/api/v1/user") || {
		echo "the token's user could not be read: the token needs the user scope, read" >&2
		exit 1
	}
	login=$(printf '%s' "$user" | jq -r '.login // empty')
	[ -n "$login" ] || {
		echo "the token's user has no login" >&2
		exit 1
	}
	printf '%s' "$login"
}

open_issue_titled() { # title
	oi=$(all "/issues?state=open&type=issues") || exit 1
	printf '%s' "$oi" | jq -r --arg t "$1" 'map(select(.title == $t)) | .[0].number // empty'
}

label_id() { # name; created when missing
	ls=$(all "/labels") || exit 1
	id=$(printf '%s' "$ls" | jq -r --arg n "$1" 'map(select(.name == $n)) | .[0].id // empty') || exit 1
	if [ -z "$id" ]; then
		made=$(api POST "/labels" "$(jq -nc --arg n "$1" '{name: $n, color: "#ededed"}')") || exit 1
		id=$(printf '%s' "$made" | jq -r .id) || exit 1
	fi
	printf '%s' "$id"
}

case "$WORKLINE_FORGE_OPERATION" in
ping)
	# The forge answers, the token is accepted (the user) and the repository
	# is readable: `{}`; else `{"error": "…"}`, which the doctor warns with.
	fail() { jq -nc --arg e "$1" '{error: $e}'; exit 0; }
	code=$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: token $FORGEJO_TOKEN" \
		"$FORGEJO_URL/api/v1/user" 2>/dev/null) || code=000
	case "$code" in
	200) ;;
	000) fail "the forge cannot be reached at $FORGEJO_URL" ;;
	401 | 403) fail "the token is refused by $FORGEJO_URL (HTTP $code): check FORGEJO_TOKEN" ;;
	*) fail "the forge answered HTTP $code on /api/v1/user at $FORGEJO_URL" ;;
	esac
	code=$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: token $FORGEJO_TOKEN" \
		"$base" 2>/dev/null) || code=000
	case "$code" in
	200) echo '{}' ;;
	000) fail "the forge cannot be reached at $FORGEJO_URL" ;;
	401 | 403) fail "the token is refused on the repository $FORGEJO_REPO (HTTP $code): it needs its read scope" ;;
	404) fail "the repository $FORGEJO_REPO is not found, or the token cannot see it: check FORGEJO_REPO and the token's scopes" ;;
	*) fail "the forge answered HTTP $code on the repository $FORGEJO_REPO" ;;
	esac
	;;
issue)
	got=$(api GET "/issues/$(arg .id)") || {
		echo "the issue could not be read" >&2
		exit 1
	}
	printf '%s' "$got" | jq -c '{id: .number, title, body: (.body // ""), labels: [.labels[].name], closed: (.state == "closed")}'
	;;
all-issues)
	# Open and closed, pull requests left out. Forgejo and Gitea keep no
	# close reason: `reason` is left out, and the engine reads a closed
	# issue as done (docs/spec/forge-command.md).
	got=$(all "/issues?state=all&type=issues") || exit 1
	printf '%s' "$got" | jq -c '{issues: [.[] | select(.pull_request == null)
		| {id: .number, title, body: (.body // ""), labels: [(.labels // [])[].name], closed: (.state == "closed")}]}'
	;;
comments)
	# Oldest first, each with its author and its day; `insider` when the author may
	# write to the repository (Forgejo's permission: write, admin or owner),
	# asked once an author — which needs the token's user to administer the
	# repository: a lookup refused fails the operation, loud, rather than
	# taking everyone for an outsider. An author gone (404) is outside.
	# Forgejo's API has no bot field: its system users (a negative id: the
	# ghost, the actions user) and a login ending in "-bot" or "[bot]" are
	# bots, whose `agreed` never counts. `own`: the token's user wrote it.
	# The endpoint has no pages (it takes `since` and `before` only): read once.
	got=$(api GET "/issues/$(arg .target.id)/comments")
	self=$(me)
	perms='{}'
	tmp=$(mktemp)
	# One login a line, read whole; put in the URL escaped, curl's globbing
	# off: a login like `ci[bot]` is a name, not a range.
	printf '%s' "$got" | jq -r '[.[].user.login] | unique | .[]' > "$tmp.logins"
	while IFS= read -r u; do
		code=$(curl -gsS -o "$tmp" -w '%{http_code}' -H "Authorization: token $FORGEJO_TOKEN" \
			"$base/collaborators/$(jq -rn --arg u "$u" '$u | @uri')/permission") || exit 1
		case "$code" in
		200) p=$(jq -r '.permission // "none"' "$tmp") ;;
		404) p=none ;;
		*)
			echo "the permission of $u could not be read (HTTP $code): the token's user must administer the repository" >&2
			rm -f "$tmp" "$tmp.logins"
			exit 1
			;;
		esac
		perms=$(printf '%s' "$perms" | jq -c --arg u "$u" --arg p "$p" '. + {($u): $p}')
	done < "$tmp.logins"
	rm -f "$tmp" "$tmp.logins"
	printf '%s' "$got" | jq -c --argjson perms "$perms" --arg self "$self" '{comments: [.[] | {body: (.body // ""), author: .user.login,
		insider: ($perms[.user.login] | IN("write", "admin", "owner")),
		bot: ((.user.id // 0) < 0 or (.user.login | test("(-bot|\\[bot\\])$"))), own: (.user.login == $self)} + (if .created_at then {created: .created_at} else {} end)]}'
	;;
comment | sticky)
	n=$(arg .target.id)
	marker=$(arg .marker)
	text=$(printf '%s' "$req" | jq -c '{body: (.body + "\n\n" + .marker)}')
	# `own`: only the token's user's, another's left and its own posted
	# after it.
	who=
	if [ "$(arg '.own // false')" = true ]; then
		who=$(me)
		[ -n "$who" ] || exit 1
		[ -n "$(comment_with "$n" "$marker")" ] && req=$(printf '%s' "$req" | jq -c '.create = true')
	fi
	id=$(comment_with "$n" "$marker" "$who")
	if [ -n "$id" ]; then
		[ "$WORKLINE_FORGE_OPERATION" = sticky ] && api PATCH "/issues/comments/$id" "$text" >/dev/null
	elif [ "$WORKLINE_FORGE_OPERATION" = comment ] || [ "$(arg .create)" = true ]; then
		api POST "/issues/$n/comments" "$text" >/dev/null
	fi
	echo '{}'
	;;
label)
	n=$(arg .target.id)
	# One name a line, read whole: a label's name may hold spaces.
	names=$(arg '(.add // [])[]')
	ids=
	while IFS= read -r l; do
		[ -n "$l" ] || continue
		lid=$(label_id "$l") || exit 1
		ids="$ids$lid
"
	done <<EOF
$names
EOF
	if [ -n "$ids" ]; then
		api POST "/issues/$n/labels" "$(printf '%s' "$ids" | jq -Rsc 'split("\n") | map(select(. != "") | tonumber) | {labels: .}')" >/dev/null
	fi
	names=$(arg '(.remove // [])[]')
	while IFS= read -r l; do
		[ -n "$l" ] || continue
		cur=$(api GET "/issues/$n/labels") || exit 1
		id=$(printf '%s' "$cur" | jq -r --arg n "$l" 'map(select(.name == $n)) | .[0].id // empty') || exit 1
		if [ -n "$id" ]; then api DELETE "/issues/$n/labels/$id" >/dev/null || exit 1; fi
	done <<EOF
$names
EOF
	echo '{}'
	;;
open-issue)
	n=$(open_issue_titled "$(arg .title)")
	if [ -n "$n" ]; then
		marker=$(arg .marker)
		if [ -z "$(comment_with "$n" "$marker")" ]; then
			api POST "/issues/$n/comments" "$(printf '%s' "$req" | jq -c '{body: (.body + "\n\n" + .marker)}')" >/dev/null
		fi
	else
		made=$(api POST "/issues" "$(printf '%s' "$req" | jq -c '{title, body: (.body + "\n\n" + .marker)}')") || exit 1
		n=$(printf '%s' "$made" | jq -r .number)
	fi
	jq -nc --argjson n "$n" '{id: $n}'
	;;
keep-issue)
	n=$(open_issue_titled "$(arg .title)")
	if [ -n "$n" ]; then
		api PATCH "/issues/$n" "$(arg_json '{body}')" >/dev/null
	elif [ "$(arg .create)" = true ]; then
		made=$(api POST "/issues" "$(arg_json '{title, body}')") || exit 1
		n=$(printf '%s' "$made" | jq -r .number)
	else
		n=0
	fi
	jq -nc --argjson n "$n" '{id: $n}'
	;;
open-merge-request)
	# Forgejo and Gitea mark a draft by a `WIP:` title prefix, not a field.
	wip='def wip: if .draft == true and (.title | ascii_upcase | test("^\\s*(WIP:|\\[WIP\\])") | not) then "WIP: " + .title else .title end; '
	got=$(all "/pulls?state=open") || exit 1
	n=$(printf '%s' "$got" | jq -r --arg b "$(arg .branch)" 'map(select(.head.ref == $b)) | .[0].number // empty')
	if [ -n "$n" ]; then
		api PATCH "/pulls/$n" "$(arg_json "$wip"'{title: wip, body}')" >/dev/null
	else
		made=$(api POST "/pulls" "$(arg_json "$wip"'{head: .branch, base, title: wip, body}')") || exit 1
		n=$(printf '%s' "$made" | jq -r .number)
	fi
	jq -nc --argjson n "$n" '{id: $n}'
	;;
open-merge-requests)
	got=$(all "/pulls?state=open") || exit 1
	printf '%s' "$got" | jq -c --arg p "$(arg .prefix)" '{branches: [.[].head.ref | select(startswith($p))] | sort}'
	;;
close-merge-request)
	# Its comment once, by its marker, then closed; the branch stays.
	got=$(all "/pulls?state=open") || exit 1
	n=$(printf '%s' "$got" | jq -r --arg b "$(arg .branch)" 'map(select(.head.ref == $b)) | .[0].number // empty')
	if [ -n "$n" ]; then
		if [ -z "$(comment_with "$n" "$(arg .marker)")" ]; then
			api POST "/issues/$n/comments" "$(printf '%s' "$req" | jq -c '{body: (.body + "\n\n" + .marker)}')" >/dev/null
		fi
		api PATCH "/pulls/$n" '{"state": "closed"}' >/dev/null
	fi
	echo '{}'
	;;
delete-branch)
	# The engine asks it for its own branch, the pull request closed, no other open on it.
	api DELETE "/branches/$(arg .branch)" >/dev/null
	echo '{}'
	;;
merge-request-branch)
	got=$(api GET "/pulls/$(arg .id)") || exit 1
	printf '%s' "$got" | jq -c '{branch: .head.ref, here: (.head.repo.full_name == .base.repo.full_name), title: .title, body: (.body // "")}'
	;;
merge-requests)
	# The open pull requests, each with where it goes and who opened it: a
	# bot as for `comments`; a fork's head kept under refs/pull/<n>/head.
	got=$(all "/pulls?state=open") || exit 1
	printf '%s' "$got" | jq -c '{"merge-requests": [.[]
		| {id: .number, branch: .head.ref, base: .base.ref, here: ((.head.repo.full_name // "") == .base.repo.full_name),
		title: (.title // ""), author: .user.login, bot: ((.user.id // 0) < 0 or (.user.login | test("(-bot|\\[bot\\])$"))),
		head: "refs/pull/\(.number)/head"}]}'
	;;
*)
	printf '{"error": "unknown operation %s"}\n' "$WORKLINE_FORGE_OPERATION"
	;;
esac
