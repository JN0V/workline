#!/usr/bin/env bash
# Run the line simulator's seeds on one commit, the clocks on, and write
# a summary: pass, red (each with its issue) or failure (each seed to
# replay). The candidate's gate is 3,000 seeds on the commit that ships
# (ADR-0078, decision 11); the night runs 1,000 (.github/workflows/test.yml).
# How to run it and read it: docs/research/rounds-v1-tooling.md.
# Exit: 0 pass or red only, 1 a failure (a shard broken included), 3 refused.
set -euo pipefail

usage() {
  cat >&2 <<'EOF'
usage: seeds.sh [--seeds N] [--base B] [--shards K] [--out DIR] [<commit>]
  --seeds N   seeded runs in all (default 3000)
  --base B    the first seed (default: the time now, in seconds); seeds B to B+N-1
  --shards K  go test processes side by side, each a slice of the seeds (default 4)
  --out DIR   where the worktree, the logs and summary.md go: new, empty or
              an earlier run's (default ~/.cache/workline/seeds/<commit>)
  <commit>    the commit to run (default HEAD)
The first shard also runs the rest of the simulator once: every trace,
pair, group and the full chain (SIM_CHAIN=1), whose reds name their issue.
EOF
  exit 3
}

seeds=3000 base=$(date +%s) shards=4 out= commit=HEAD
while [ $# -gt 0 ]; do
  case $1 in
    --seeds) [ $# -ge 2 ] || usage; seeds=$2; shift ;;
    --base) [ $# -ge 2 ] || usage; base=$2; shift ;;
    --shards) [ $# -ge 2 ] || usage; shards=$2; shift ;;
    --out) [ $# -ge 2 ] || usage; out=$2; shift ;;
    -*) usage ;;
    *) commit=$1 ;;
  esac
  shift
done
for n in "$seeds" "$base" "$shards"; do
  case $n in ''|*[!0-9]*) echo "refused: $n is not a whole number" >&2; exit 3 ;; esac
done
[ "$shards" -ge 1 ] && [ "$seeds" -ge "$shards" ] || { echo "refused: $shards shards for $seeds seeds" >&2; exit 3; }

root=$(git rev-parse --show-toplevel)
sha=$(git -C "$root" rev-parse --verify -q "$commit^{commit}") || { echo "refused: no commit $commit" >&2; exit 3; }
# The folder is the script's: its marker, or the default one under the cache.
# A folder holding anything else is refused, never cleaned.
mark=.seeds-out
if [ -z "$out" ]; then
  out=${XDG_CACHE_HOME:-$HOME/.cache}/workline/seeds/${sha:0:9}
  mkdir -p "$out" && touch "$out/$mark"
fi
mkdir -p "$out"
out=$(cd "$out" && pwd)
if [ ! -e "$out/$mark" ]; then
  [ -z "$(ls -A "$out")" ] || { echo "refused: $out holds files seeds.sh did not write: give a new or empty --out" >&2; exit 3; }
  touch "$out/$mark"
fi
rm -f "$out"/shard-* "$out/summary.md"   # an earlier run's, never read into this one's
rm -rf "$out/tmp"
src=$out/src
# The worktree an earlier run left: this run's own path only, never a prune
# of the person's other worktrees; -f takes the path back when it is gone.
git -C "$root" worktree remove --force "$src" 2>/dev/null || rm -rf "$src"
git -C "$root" worktree add -f -q --detach "$src" "$sha"
pids=()
# A kill or Ctrl-C stops the shards, every process below them, before the
# worktree they run in goes.
stop() {
  local p
  for p in "$@"; do
    stop $(pgrep -P "$p" || true)
    kill "$p" 2>/dev/null || true
  done
}
trap 'git -C "$root" worktree remove --force "$src" 2>/dev/null || true' EXIT
trap 'stop "${pids[@]}"; exit 130' INT
trap 'stop "${pids[@]}"; exit 143' TERM
mkdir -p "$out/tmp"
export GOTMPDIR=$out/tmp TMPDIR=$out/tmp

# Each shard its slice of the seeds, the last one the remainder.
per=$((seeds / shards))
start=$(date -u +%Y-%m-%dT%H:%M:%SZ)
t0=$(date +%s)
for ((k = 0; k < shards; k++)); do
  b=$((base + k * per)) n=$per
  [ $k -eq $((shards - 1)) ] && n=$((seeds - k * per))
  run='^TestSeeds$'
  [ $k -eq 0 ] && run='.'   # the first shard: the whole simulator once
  # Its exit code kept whatever it is: errexit would leave no file behind.
  (
    cd "$src"
    rc=0
    SIM_SEED_BASE=$b SIM_SEEDS=$n SIM_CHAIN=1 go test -json -count=1 -timeout 0 -run "$run" ./tests/simulator/ \
      >"$out/shard-$k.json" 2>"$out/shard-$k.err" || rc=$?
    echo "$rc" >"$out/shard-$k.exit"
  ) &
  pids+=($!)
  echo "shard $k: seeds $b to $((b + n - 1))${run/./, and every other test once}" | sed 's/\^TestSeeds\$//'
done
for p in "${pids[@]}"; do wait "$p" || true; done
minutes=$(( ($(date +%s) - t0 + 59) / 60 ))

# The reds: a skip naming its issue ("red: #n"). The seeds' failures: the
# seed, its trace and property, and the line that replays it.
# Each from its JSON line's Output, its quotes unescaped; the OutputType
# Go may put after it ("error" on a failure's lines) dropped.
unq() { sed 's/\\"/"/g'; }
lines() { sed 's/,"OutputType":"[^"]*"}$/}/' "$out"/shard-*.json; }
reds=$(lines | grep '"Output":"[^"]*red: [#d]' |
  sed -n 's/.*"Test":"\([^"]*\)".*"Output":" *[a-z_]*\.go:[0-9]*: \(red: .*\)\\n"}$/\1 — \2/p' | unq | sort -u || true)
seedfails=$(lines | grep ', seed [0-9]*: ' |
  sed -n 's/.*"Output":" *[a-z_]*\.go:[0-9]*: \(.*\)\\n"}$/\1/p' | unq | sort -u || true)
replays=$(lines | grep '"Output":" *replay: SIM_SEED=' |
  sed -n 's/.*"Output":" *\(replay: .*\)\\n"}$/\1/p' | unq | sort -u || true)
failed=$(cat "$out"/shard-*.json | grep -h '"Action":"fail"' |
  sed -n 's/.*"Test":"\([^"]*\)".*/\1/p' | sort -u || true)
# A shard counts only with its code 0 and TestSeeds passed in its JSON: a
# test binary killed, or one that never built, names no failed test.
codes= broken=
for ((k = 0; k < shards; k++)); do
  c=$(cat "$out/shard-$k.exit" 2>/dev/null || echo none)
  codes+="${codes:+ }$c"
  if [ "$c" != 0 ]; then
    broken+="shard $k exited ${c/#none/with no code}: read shard-$k.err and shard-$k.json"$'\n'
  elif ! grep -q '"Action":"pass",.*"Test":"TestSeeds",' "$out/shard-$k.json"; then
    broken+="shard $k: TestSeeds did not pass, its seeds did not all run: read shard-$k.json"$'\n'
  fi
done
broken=${broken%$'\n'}
count() { [ -z "$1" ] && echo 0 || printf '%s\n' "$1" | wc -l; }
bullets() { [ -n "$1" ] && printf '%s\n' "$1" | sed "s/^/- ${2-}/; s/\$/${2-}/" || echo "None."; }

verdict=pass
[ -n "$reds" ] && verdict=red
if [ -n "$failed" ] || [ -n "$broken" ]; then verdict=failure; fi
{
  echo "# Seeds on ${sha:0:9}: $verdict"
  echo
  echo "- Commit: \`$sha\`; started $start, $minutes min, $shards shards (exit codes: $codes)."
  echo "- Seeds: $seeds, from $base to $((base + seeds - 1)) (\`SIM_SEED_BASE\`, \`SIM_SEEDS\`), the full chain on (\`SIM_CHAIN=1\`)."
  echo "- Reds: $(count "$reds"); failed tests: $(count "$failed"); seeds failed: $(count "$seedfails"); shards broken: $(count "$broken")."
  echo
  echo "## Reds, each with its issue"
  echo
  bullets "$reds"
  echo
  echo "## Seeds failed, to replay"
  echo
  echo "Each: \`SIM_SEED=<n> go test -count=1 -run '^TestSeeds\$' ./tests/simulator/\`, or the shrunk line."
  echo
  bullets "$seedfails"
  [ -n "$replays" ] && { echo; bullets "$replays" '`'; }
  echo
  echo "## Tests failed"
  echo
  bullets "$failed"
  echo
  echo "## Shards broken"
  echo
  bullets "$broken"
} >"$out/summary.md"
cat "$out/summary.md"
echo
echo "logs: $out/shard-*.json; summary: $out/summary.md"
[ "$verdict" != failure ]
