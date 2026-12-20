#!/usr/bin/env bash
# Round L (ADR-0078, decision 11): the candidate's line on four local
# copies, C++, Kotlin, Go and Python, seeded from real issues; its
# chains scored against the maintainer's recorded judgements. Local
# only: each copy's origin is a bare repository beside it, its forge
# the local one; nothing reaches a real forge.
# How to run it and read it: docs/research/rounds-v1-tooling.md.
# Exit: 0 done, 1 a step failed (drive goes on to the end first), 3 refused.
set -euo pipefail

usage() {
  cat >&2 <<'EOF'
usage: round-l.sh prepare <dir> [--candidate <commit>] [--only cpp,kotlin,go,python]
       round-l.sh drive <dir> [--ai <agent>] [--passes N] [--every SECONDS] [--accept] [--only ...]
                        [--idle N] [--stop-idle]
       round-l.sh score <dir> [--judge claude:<model>@<effort> | cmd:<command>]
  prepare  builds the engine at the candidate (default HEAD) into <dir>/bin,
           then makes each copy in <dir>/<name>: repo/, origin.git, its issues
  drive    a pass is, on each copy, `workline route reconcile` then
           `workline follow`, as a schedule would; each kept in <copy>/log/,
           its run folders in <copy>/runs/
           (--ai: none, claude or cmd:<command>; default none; --passes 1;
           --every 300 seconds between passes); a task's or an
           enhancement's proposal (workline:proposed), and its merge
           request when follow says it waits for one, wait on a person's
           yes: --accept gives it, workline:accepted, kept in
           <copy>/log/accepted.tsv; never a bug's. An issue whose product
           owner asked its reporter, and whose answer round.yaml holds from
           the recorded history, gets it once, the drive's, kept in
           <copy>/log/answered.tsv. Each pass prints, a line a
           copy, its issues and merge requests: number, state, labels.
           After --idle passes in a row (default 6) where every copy's
           reconcile said `nothing due`, it says so once (--idle 0:
           never); --stop-idle ends the drive there instead
  score    each chain against the replay cases its issue came from, and the
           round's bars: <dir>/score/summary.md (--judge: the judge of the
           cases' meaning points, claude:<model>@<effort> or cmd:<command>,
           refused at once in another form; default none: those are skipped,
           said so)
EOF
  exit 3
}

[ $# -ge 2 ] || usage
cmd=$1 dir=$2
shift 2
candidate=HEAD only= ai=none passes=1 every=300 judge=none accept=0 idle=6 stopidle=
while [ $# -gt 0 ]; do
  case $1 in
    --candidate) [ $# -ge 2 ] || usage; candidate=$2; shift ;;
    --only) [ $# -ge 2 ] || usage; only=$2; shift ;;
    --ai) [ $# -ge 2 ] || usage; ai=$2; shift ;;
    --passes) [ $# -ge 2 ] || usage; passes=$2; shift ;;
    --every) [ $# -ge 2 ] || usage; every=$2; shift ;;
    --judge) [ $# -ge 2 ] || usage; judge=$2; shift ;;
    --accept) accept=1 ;;
    --idle) [ $# -ge 2 ] || usage; idle=$2; shift ;;
    --stop-idle) stopidle=1 ;;
    *) usage ;;
  esac
  shift
done
root=$(git rev-parse --show-toplevel)
# The judge goes to the cases' points and to the meaning scorer: the
# scorer's own check (tests/evaluation/meaning -check) refuses one it
# would not read before a test runs, never after hours of scoring.
if [ "$judge" != none ]; then
  why=$(cd "$root" && go run ./tests/evaluation/meaning -check -judge "$judge" 2>&1) ||
    { echo "refused: --judge $judge: ${why%$'\n'exit status *}" >&2; exit 3; }
fi
for n in "$passes" "$every" "$idle"; do
  case $n in ''|*[!0-9]*) echo "refused: $n is not a whole number" >&2; exit 3 ;; esac
done
# Read in base 10: a leading 0 would make bash read 08 as octal, and fail.
passes=$((10#$passes)) every=$((10#$every)) idle=$((10#$idle))
mkdir -p "$dir"
dir=$(cd "$dir" && pwd)
wl=$dir/bin/workline

# A kill or Ctrl-C stops what the script started, every process below it,
# before its worktree goes: each long step runs in the background, waited
# (a step in the foreground would hold the trap until it ends).
stop() {
  local p
  for p in "$@"; do
    stop $(pgrep -P "$p" || true)
    kill "$p" 2>/dev/null || true
  done
}
trap 'stop $(pgrep -P $$ || true); exit 130' INT
trap 'stop $(pgrep -P $$ || true); exit 143' TERM
step() { "$@" & wait $!; }
stepin() { (cd "$1" && shift && exec "$@") & wait $!; } # step, in a folder

# states: a copy's issues and merge requests, a line: each its number,
# state and labels, its branch for a merge request; the titles left out,
# so that a long one hides no other. A list not read is said, its error
# kept in the file $2; an empty one is said too.
states() {
  local list code=0
  list=$("$wl" issues --repo "$1" 2>"$2") || code=$?
  if [ "$code" -ne 0 ]; then echo "its issues not read, exit $code (read $2)"; return; fi
  rm -f "$2"
  if [ -z "$list" ]; then echo "no issue nor merge request"; return; fi
  printf '%s\n' "$list" | awk '{
    out = $1 " " $2; line = $0; branch = ""
    if (match(line, /  \([^()]* into [^()]*\)$/)) { branch = substr(line, RSTART + 2); line = substr(line, 1, RSTART - 1) }
    if (match(line, /  \[[^][]*\]$/)) out = out " " substr(line, RSTART + 2)
    if (branch != "") out = out " " branch
    printf "%s%s", (NR > 1 ? "; " : ""), out
  } END { print "" }'
}

copies() { # the copies prepared, or those --only names
  sed -n 's/^ *- name: //p' "$dir/round.yaml" | while read -r c; do
    if [ -z "$only" ] || [[ ",$only," == *",$c,"* ]]; then echo "$c"; fi
  done
}

labels() { # a line of `workline issues`: its labels, as ", a, b," ("" none)
  local re='  \[([^]]*)\](  \([^)]*\))?$'
  if [[ $1 =~ $re ]]; then echo ", ${BASH_REMATCH[1]},"; fi
}

yeses() { # what on a copy waits on a person's yes, a line each "<ref>\t<why>", why ending ", a bug" for a bug's
  # An open issue showing workline:proposed, not accepted yet; a developer's
  # merge request, not accepted yet, that follow (its JSON, $2) said
  # waits for one: its finding `waits-for-a-yes`.
  local list line l bug mr n
  list=$("$wl" issues --repo "$1" 2>/dev/null) || return 0
  while IFS= read -r line; do
    [[ $line =~ ^#([0-9]+)\ +open\  ]] || continue
    n=${BASH_REMATCH[1]} l=$(labels "$line") bug=
    [[ $l == *", workline:proposed,"* && $l != *", workline:accepted,"* ]] || continue
    [[ $l != *", bug,"* ]] || bug=", a bug"
    printf '#%s\tworkline:proposed%s\n' "$n" "$bug"
  done <<<"$list"
  for mr in $(awk '/^      "rule": /{w = /"waits-for-a-yes"/} w && /^      "where": "![0-9]+"/{gsub(/[^0-9]/, ""); print; w = 0}' "$2" 2>/dev/null); do
    line=$(grep -E "^!$mr +open " <<<"$list") || continue
    [[ $line =~ \(workline/developer/([0-9]+)\ into\ [^\)]*\)$ ]] || continue
    n=${BASH_REMATCH[1]} bug=
    [[ $(labels "$line") != *", workline:accepted,"* ]] || continue
    l=$(grep -E "^#$n " <<<"$list") || continue # its issue unread: no yes, a bug's maybe
    [[ $(labels "$l") != *", bug,"* ]] || bug=", a bug"
    printf '!%s\tthe merge of #%s%s\n' "$mr" "$n" "$bug"
  done
}

answers() { # a copy's recorded answers in round.yaml, a line each "<issue>\t<answer>"
  # As prepare writes it (yaml.v3): `- id: <n>` opens an issue, its
  # answer one line, plain or 'single-quoted' with '' for a quote.
  awk -v copy="$1" '
    /^ *- name: / { c = $0; sub(/^ *- name: /, "", c) }
    /^ *- id: [0-9]+$/ { id = $NF }
    c == copy && /^ *answer: / {
      a = $0; sub(/^ *answer: /, "", a)
      if (a ~ /^\047.*\047$/) { a = substr(a, 2, length(a) - 2); gsub(/\047\047/, "\047", a) }
      print id "\t" a
    }' "$dir/round.yaml"
}

case $cmd in
prepare)
  sha=$(git -C "$root" rev-parse --verify -q "$candidate^{commit}") || { echo "refused: no commit $candidate" >&2; exit 3; }
  src=$dir/workline-src
  [ -e "$src" ] && { echo "refused: $src is there: one candidate a round folder" >&2; exit 3; }
  # A folder prepared before holds its candidate: another is refused before
  # anything is built, the copies' hooks calling bin/workline by its path.
  if [ -f "$dir/round.yaml" ]; then
    was=$(sed -n 's/^candidate: //p' "$dir/round.yaml")
    [ "$was" = "$sha" ] || { echo "refused: $dir holds a round on ${was:0:9}, not ${sha:0:9}: one candidate a round folder" >&2; exit 3; }
  fi
  # -f takes back this path alone when a killed run left it registered.
  git -C "$root" worktree add -f -q --detach "$src" "$sha"
  trap 'git -C "$root" worktree remove --force "$src" 2>/dev/null || true' EXIT
  mkdir -p "$dir/bin" "$dir/tmp"
  stepin "$src" env GOTMPDIR="$dir/tmp" go build -o "$wl.new" ./cmd/workline
  if [ -f "$dir/round.yaml" ] && [ "$("$wl.new" version)" != "$(sed -n 's/^workline: //p' "$dir/round.yaml")" ]; then
    rm -f "$wl.new"
    echo "refused: the engine built at ${sha:0:9} is not the one $dir/round.yaml names" >&2
    exit 3
  fi
  mv -f "$wl.new" "$wl"
  echo "the candidate: ${sha:0:9}, $("$wl" version)"
  stepin "$root" go run ./tests/evaluation/round -dir "$dir" -workline "$wl" -candidate "$sha" ${only:+-only "$only"}
  ;;
drive)
  [ -x "$wl" ] && [ -f "$dir/round.yaml" ] || { echo "refused: prepare $dir first" >&2; exit 3; }
  # Each run's result kept whole; a step that fails is said, the drive goes
  # on to the next copy and pass, and exits 1 at its end.
  # An idle pass: every copy's reconcile said `nothing due`, and moved no
  # stale issue back to refine nor brought a head up to date, the two acts
  # it adds with no step (its notices, late or stalled, move nothing); and
  # the drive gave no yes (--accept), whose next reconcile has work.
  # After --idle of them in a row, said once until one moves; --stop-idle
  # ends there. A step that fails is never idle: what it did is not known.
  failed=0 idles=0
  for ((p = 1; p <= passes; p++)); do
    moved=0
    for c in $(copies); do
      repo=$dir/$c/repo log=$dir/$c/log
      mkdir -p "$log"
      at=$(date -u +%Y%m%dT%H%M%SZ)
      if ! git -C "$repo" checkout -q main 2>"$log/$at-checkout.err"; then
        echo "pass $p, $c: skipped, its work tree does not go back to main (read $log/$at-checkout.err)"
        failed=$((failed + 1)) moved=1
        continue
      fi
      rm -f "$log/$at-checkout.err"
      if step "$wl" route reconcile --repo "$repo" --ai "$ai" --json >"$log/$at-reconcile.json" 2>"$log/$at-reconcile.err"; then
        f=$log/$at-reconcile.json
        grep -q '^  "summary": "reconcile: nothing due' "$f" &&
          ! grep -qE '^  "summary": .*; [0-9]+ (stale issues? back to refine|merge-request heads? with no checks brought up to date)' "$f" ||
          moved=1
      else
        echo "$c: reconcile exited $? (read $log/$at-reconcile.err)"; failed=$((failed + 1)) moved=1
      fi
      step "$wl" follow --repo "$repo" --json >"$log/$at-follow.json" 2>"$log/$at-follow.err" ||
        { echo "$c: follow exited $? (read $log/$at-follow.err)"; failed=$((failed + 1)) moved=1; }
      # The engine drops a repository's run folders past its last 50: each
      # kept in <copy>/runs, where the scorer reads them too.
      runs=$(git -C "$repo" rev-parse --path-format=absolute --git-common-dir)/workline/runs
      if [ -d "$runs" ]; then
        mkdir -p "$dir/$c/runs"
        cp -a -u "$runs/." "$dir/$c/runs/" || { echo "$c: its run folders not kept"; failed=$((failed + 1)); }
      fi
      # A proposal on a task or an enhancement waits on a person's yes, as
      # does its developer's merge request. --accept gives it at this pass,
      # as a person would by command; the scorer reads accepted.tsv and
      # never counts it as a person's. A bug's is never given: the round's
      # bar is bugs merged with none.
      while IFS=$'\t' read -r ref why; do
        n=${ref#\#}
        if [ "$accept" = 0 ] || [[ $why == *", a bug" ]]; then
          echo "pass $p, $c: $ref waits on a person's yes ($why)"
        elif step "$wl" issues label "$n" --add workline:accepted --repo "$repo" >/dev/null 2>"$log/$at-accept-$n.err"; then
          rm -f "$log/$at-accept-$n.err"
          printf '%s\t%s\t%s\n' "$at" "$n" "$p" >>"$log/accepted.tsv"
          echo "pass $p, $c: $ref labelled workline:accepted, the drive's yes (--accept), not a person's"
          moved=1
        else
          echo "$c: $ref not labelled workline:accepted (read $log/$at-accept-$n.err)"
          failed=$((failed + 1)) moved=1
        fi
      done < <(yeses "$repo" "$log/$at-follow.json")
      # An open issue whose product owner asked its reporter (its mark
      # `product-owner/ask` on the issue), and whose recorded history
      # holds the answer: the drive gives it once, as its reporter did,
      # said on the issue to be the drive's and kept in answered.tsv. The
      # scorer counts it as the drive's answer, never as a person's yes.
      while IFS=$'\t' read -r n text; do
        [ -n "$text" ] || continue
        awk -F'\t' -v n="$n" '$2 == n { f = 1 } END { exit !f }' "$log/answered.tsv" 2>/dev/null && continue
        # grep reads to the end, never -q: under pipefail, the engine
        # writing on after a match into a closed pipe fails the check.
        "$wl" issues --repo "$repo" 2>/dev/null | grep -E "^#$n +open " >/dev/null || continue
        "$wl" issues show "$n" --repo "$repo" 2>/dev/null | grep -F '<!-- workline:product-owner/ask' >/dev/null || continue
        said="$text"$'\n\n'"(Its reporter's answer as the recorded history holds it, given by Round L's drive, not by a person.)"
        if step "$wl" issues comment "$n" --body "$said" --repo "$repo" >/dev/null 2>"$log/$at-answer-$n.err"; then
          rm -f "$log/$at-answer-$n.err"
          printf '%s\t%s\t%s\n' "$at" "$n" "$p" >>"$log/answered.tsv"
          echo "pass $p, $c: #$n answered as its recorded history holds it: the drive's answer, not a person's"
          moved=1
        else
          echo "$c: #$n not answered (read $log/$at-answer-$n.err)"
          failed=$((failed + 1)) moved=1
        fi
      done < <(answers "$c")
      echo "pass $p, $c: $(states "$repo" "$log/$at-issues.err")"
    done
    if [ "$moved" -eq 1 ]; then idles=0; else idles=$((idles + 1)); fi
    if [ "$idles" -eq "$idle" ] && [ "$idle" -gt 0 ] && [ "$p" -lt "$passes" ]; then
      # N passes in a row are N-1 waits apart.
      apart=$(((idle - 1) * every))
      span="$((apart / 60)) min"; [ "$apart" -ge 60 ] || span="$apart s"
      said="1 pass"; [ "$idle" -eq 1 ] || said="$idle passes in a row over $span"
      said="$said, every copy's reconcile said nothing due: the labels above say what each issue waits on"
      if [ -n "$stopidle" ]; then
        left="$((passes - p)) passes"; [ $((passes - p)) -ne 1 ] || left="1 pass"
        echo "pass $p: $said; --stop-idle: the drive stops, $left not run"
        break
      fi
      echo "pass $p: $said; the drive goes on (--stop-idle would end it here)"
    fi
    if [ "$p" -lt "$passes" ]; then step sleep "$every"; fi
  done
  [ "$failed" -eq 0 ] || { echo "$failed steps failed" >&2; exit 1; }
  ;;
score)
  [ -f "$dir/round.yaml" ] || { echo "refused: no $dir/round.yaml: prepare it first" >&2; exit 3; }
  mkdir -p "$dir/score"
  rm -f "$dir/score/findings.jsonl"
  stepin "$root" env WORKLINE_ROUND="$dir" WORKLINE_JUDGE="$judge" WORKLINE_EVAL_FINDINGS="$dir/score/findings.jsonl" \
    WORKLINE_EVAL_ARM=round-l go test -count=1 -timeout 0 -run '^TestRoundChains$' -v ./tests/evaluation/ >"$dir/score/test.log" 2>&1 ||
    { tail -30 "$dir/score/test.log"; exit 1; }
  if [ "$judge" != none ] && [ -s "$dir/score/findings.jsonl" ]; then
    # The reviewer's findings on each chain, read by the meaning scorer
    # against the points the maintainer's send-backs made on the issue.
    stepin "$root" go run ./tests/evaluation/meaning -findings "$dir/score/findings.jsonl" -judge "$judge" -out "$dir/score/meaning"
  fi
  cat "$dir/score/summary.md"
  ;;
*) usage ;;
esac
