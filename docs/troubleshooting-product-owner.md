---
sources: [roles/product-owner/code/productowner.go]
checked: 7506b1e2c
verified: agent:claude-code
judged: 5c1573b
judged-in-parts: 5c1573b
---
# Troubleshooting the product owner

When the product owner pauses, or an issue gets nothing. Part of
[troubleshooting](troubleshooting.md); the role:
[the product owner](../roles/product-owner/README.md).

## Paused, or nothing at all

- `proposals-waiting`: more issues wait on your answer than
  `proposals-weigh-at` (10): the role still reads every issue, and
  proposes only what it judges you must decide now. Answer some —
  `workline:accepted`, a comment, the label taken off.
  `proposal-held`: drafts from an earlier run, not labelled yet so you
  are not mailed many at once; labelled once fewer wait.
- `left-for-later`: the role left an act for a later run, its reason
  said; it reads that issue first next time.
- "Its task read in N parts" in the summary: the issues of the night
  passed the role's context budget, so the agent read them in parts and
  answered once on the whole. Nothing to do; every issue was read. Fewer
  parts cost fewer calls: lower `issues-per-run` or `code-lines-max`.
- `setting-gone`: `ignored-runs-max` or `weekly-sample` is no longer read;
  take it off.
- `setting-out-of-range`: a number is outside the range the role expects
  ([settings](../roles/product-owner/docs/settings.md#the-roles-own)); the
  warning says the value it ran with. Set one in the range.
- `split-size`, `split-title`, `rename-title`, `open-title`,
  `milestone-title`, `sources-unknown`, `depend-issue` as warnings: an act
  past what is usual (about 6 parts, a title of about 120 characters or a
  milestone's of 60, about 5 files or blockers) was not dropped on the
  count, the agent's reason said; its mode or a cap may still only
  propose or hold it. Without the warning, the act was dropped: no part, file or
  blocker named, or a title no forge takes (over 255 characters, or on
  several lines); the agent rewords it at the next run.
- `values-where`, blocking: the `priority` or `effort` setting names a
  family of labels the project has none of, or GitLab's weight on GitLab
  Free; name one it has, or `auto`
  ([settings](../roles/product-owner/docs/settings.md#priority-and-effort)).
  `priority-elsewhere`: the issue holds a priority in another family; keep
  one.
- No effort set: `effort-nowhere`, the `effort` setting is unset;
  `effort-unread`, the issue names no file, or its code did not fit the
  run's budget: name its files in its Scope. `effort-once`: the role
  estimates each issue once; a person's change stands. `effort-parent`:
  GitLab sums a parent's weight from its parts'; estimate the parts.
- GitHub's fields visible to organization members only:
  `priority-blind`, the token is the job's own, an App's, or no member's:
  run with a member's token; `priority-hidden`, the act is set to propose,
  and a proposal would show the value: turn it to `act`.
- It runs only where routed: `schedule: [documentalist, product-owner]`
  for the night's read; on `issue` for an issue labelled
  `workline:to-refine`, or blocked with news
  ([the line of states](spec/routing.md#the-line-of-states)).
- `autonomy: cautious` notes and proposes: see the issues bearing
  `workline:proposed`.

## An issue gets nothing

- An issue you commented on is read first, set aside or not: set aside,
  your comment brings it back, completed as any other unless it says "not
  now". A comment written before you took `workline:proposed` off goes
  with that "not now", and does not bring it back.
- An issue gets nothing: the summary's "read, left incomplete" says why —
  no file found for its Scope (link or name its files, or write the Scope
  yourself), or nothing drafted (read again once it changes or someone
  comments).
- An issue refined never goes ready, the reviewer after it in the line
  ([#128](https://github.com/JN0V/workline/issues/128)): `spec-not-reviewed` — the reviewer reads `specs-per-run` issues a
  run (5), the rest the next (`spec-waits`), none without an agent or
  with `forge-writes: false`; a spec past the reviewer's context budget
  is read in parts, never held for its size; `spec-findings-open` —
  read the reviewer's comment on the issue; `spec-rounds-spent` — a
  person decides: `workline:accepted`, or `workline:ready` by hand.
- An issue labelled `workline:parked`: a person set it aside; no role
  reads it until the label is taken off
  ([#1752](https://github.com/JN0V/workline/issues/1752)).
- `kind-missing`: a full read gave an issue no kind; the next light
  read gives it one
  ([the kind](../roles/product-owner/docs/kind.md)).
- A kind of act stays proposed on an issue where a person undid one.
  Once people undid it `undone-weigh-at` times across the issues
  (`undone-past`), the role weighs each act of that kind, and asks you
  where it judges you should decide.

## A record or a file it cannot read

- A hidden record does not read
  ([#302](https://github.com/JN0V/workline/issues/302)): the issue is
  held, said each run, never read as none.
  - `state-broken`: mend the product owner's comment, or delete it.
  - `proposal-unread`: copy the proposed sections into the issue.
  - `spec-record-unread`: delete the reviewer's comment, or accept the
    issue (`workline:accepted`).
- A file the issues were imported from, archived since, flags them each
  time it is edited: name it in `archived`
  ([ADR-0032](adr/0032-a-changed-need-flags-the-issues-built-on-it.md)).
- Nothing said stuck though issues wait: `stuck-unknown` says
  which issues the forge gives no day for — the local forge keeps none, a
  plugged forge may refuse `trail` or give comments without `created`.
- `lines-unread`: an issue imported from a file, whose lines cannot be
  followed — the commit it was opened at gone after a force-push, or
  beyond a shallow clone: fetch the whole history (`fetch-depth: 0`).
