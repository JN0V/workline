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
       round-l.sh score <dir> [--judge <agent>]
  prepare  builds the engine at the candidate (default HEAD) into <dir>/bin,
           then makes each copy in <dir>/<name>: repo/, origin.git, its issues
  drive    a pass is, on each copy, `workline route reconcile` then
           `workline follow`, as a schedule would; each kept in <copy>/log/,
           its run folders in <copy>/runs/
           (--ai: none, claude or cmd:<command>; default none; --passes 1;
           --every 300 seconds between passes); a task or an enhancement
           showing workline:proposed waits on a person's yes: --accept
           gives it, workline:accepted, kept in <copy>/log/accepted.tsv;
           never a bug's
  score    each chain against the replay cases its issue came from, and the
           round's bars: <dir>/score/summary.md (--judge: the judge of the
           cases' meaning points, default none: those are skipped, said so)
EOF
  exit 3
}

[ $# -ge 2 ] || usage
cmd=$1 dir=$2
shift 2
candidate=HEAD only= ai=none passes=1 every=300 judge=none accept=0
while [ $# -gt 0 ]; do
  case $1 in
    --candidate) [ $# -ge 2 ] || usage; candidate=$2; shift ;;
    --only) [ $# -ge 2 ] || usage; only=$2; shift ;;
    --ai) [ $# -ge 2 ] || usage; ai=$2; shift ;;
    --passes) [ $# -ge 2 ] || usage; passes=$2; shift ;;
    --every) [ $# -ge 2 ] || usage; every=$2; shift ;;
    --judge) [ $# -ge 2 ] || usage; judge=$2; shift ;;
    --accept) accept=1 ;;
    *) usage ;;
  esac
  shift
done
for n in "$passes" "$every"; do
  case $n in ''|*[!0-9]*) echo "refused: $n is not a whole number" >&2; exit 3 ;; esac
done
root=$(git rev-parse --show-toplevel)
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

copies() { # the copies prepared, or those --only names
  sed -n 's/^ *- name: //p' "$dir/round.yaml" | while read -r c; do
    if [ -z "$only" ] || [[ ",$only," == *",$c,"* ]]; then echo "$c"; fi
  done
}

proposed() { # a copy's open issues showing workline:proposed, not accepted yet: "<n>" or "<n> bug"
  "$wl" issues --repo "$1" 2>/dev/null | while IFS= read -r line; do
    [[ $line =~ ^#([0-9]+)\ +open\ .*\[([^]]*)\]$ ]] || continue
    labels=", ${BASH_REMATCH[2]},"
    [[ $labels == *", workline:proposed,"* && $labels != *", workline:accepted,"* ]] || continue
    if [[ $labels == *", bug,"* ]]; then echo "${BASH_REMATCH[1]} bug"; else echo "${BASH_REMATCH[1]}"; fi
  done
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
  failed=0
  for ((p = 1; p <= passes; p++)); do
    for c in $(copies); do
      repo=$dir/$c/repo log=$dir/$c/log
      mkdir -p "$log"
      at=$(date -u +%Y%m%dT%H%M%SZ)
      if ! git -C "$repo" checkout -q main 2>"$log/$at-checkout.err"; then
        echo "pass $p, $c: skipped, its work tree does not go back to main (read $log/$at-checkout.err)"
        failed=$((failed + 1))
        continue
      fi
      rm -f "$log/$at-checkout.err"
      step "$wl" route reconcile --repo "$repo" --ai "$ai" --json >"$log/$at-reconcile.json" 2>"$log/$at-reconcile.err" ||
        { echo "$c: reconcile exited $? (read $log/$at-reconcile.err)"; failed=$((failed + 1)); }
      step "$wl" follow --repo "$repo" --json >"$log/$at-follow.json" 2>"$log/$at-follow.err" ||
        { echo "$c: follow exited $? (read $log/$at-follow.err)"; failed=$((failed + 1)); }
      # The engine drops a repository's run folders past its last 50: each
      # kept in <copy>/runs, where the scorer reads them too.
      runs=$(git -C "$repo" rev-parse --path-format=absolute --git-common-dir)/workline/runs
      if [ -d "$runs" ]; then
        mkdir -p "$dir/$c/runs"
        cp -a -u "$runs/." "$dir/$c/runs/" || { echo "$c: its run folders not kept"; failed=$((failed + 1)); }
      fi
      # A proposal on a task or an enhancement waits on a person's yes.
      # --accept gives it at this pass, as a person would by command; the
      # scorer reads accepted.tsv and never counts it as a person's. A
      # bug's is never given: the round's bar is bugs merged with none.
      while read -r n kind; do
        if [ "$accept" = 0 ] || [ "$kind" = bug ]; then
          echo "pass $p, $c: #$n waits on a person's yes (workline:proposed${kind:+, a bug})"
        elif step "$wl" issues label "$n" --add workline:accepted --repo "$repo" >/dev/null 2>"$log/$at-accept-$n.err"; then
          rm -f "$log/$at-accept-$n.err"
          printf '%s\t%s\t%s\n' "$at" "$n" "$p" >>"$log/accepted.tsv"
          echo "pass $p, $c: #$n labelled workline:accepted, the drive's yes (--accept), not a person's"
        else
          echo "$c: #$n not labelled workline:accepted (read $log/$at-accept-$n.err)"
          failed=$((failed + 1))
        fi
      done < <(proposed "$repo")
      echo "pass $p, $c: $("$wl" issues --repo "$repo" 2>/dev/null | tr '\n' ' ' | cut -c1-300)"
    done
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
