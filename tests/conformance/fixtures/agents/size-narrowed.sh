#!/bin/sh
# A cmd: agent playing the product owner asked on issue 3's size
# (ADR-0064, step 3): it narrows the Scope a person wrote to the one
# file its need needs, lib.sh, then sends it back to its tests; with $1
# `unblock-first`, it writes the unblock before the refine.
cat >/dev/null
refine='- refine: {issue: 3, scope: "- `lib.sh`: multiply beside add.", sources: [lib.sh], why: "the wide file is not what the need needs"}'
unblock='- unblock: {issue: 3, to: tests, why: "its Scope narrowed to the file its need needs"}'
if [ "${1:-}" = unblock-first ]; then
  printf '%s\n%s\n' "$unblock" "$refine"
else
  printf '%s\n%s\n' "$refine" "$unblock"
fi
