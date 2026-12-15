---
type: reference
sources: [internal/line/issue/record/size.go, roles/product-owner/code/size.go]
status: draft
checked: 2264e21a
verified: agent:claude-code
---
# The size of an issue

Part of [Refining to ready](refine.md): its size predicted at ready, and a larger size granted.

## Its size at ready

On the line's refine step, the task asks the product owner to predict
the issue's size before `ready`
([ADR-0064, §2](../../adr/0064-size-is-a-target-not-a-wall.md#2-two-checkpoints)),
in the same call:

- **Against its normal**: the fresh tokens an issue of its kind spends
  here, the project's 85th percentile kept by `workline size`, else the
  seed (400k, doubled at the highest effort); times its tier.
- **From** its Scope's files, its scenarios and its effort.
- **Well past it**: a `split`, `too-big: true`, and no `ready`; or, its
  need atomic, `size` with `tier: large`, then `ready`. A part of a
  split is offered no split, an issue with a tier no grant.
- **A bug, its tests first**: in place of the split, `ready` with
  `too-big: true`; once its tests are written, the line asks its split
  ([split on size](split.md#split-on-size)).

## Granting a size

```yaml
- size: {issue: 12, tier: large, why: "one parser: no part of it passes its tests alone"}
```

- **What it does**: puts `workline:size/large` on the issue; every size
  target of the runs on it doubles (its context budget, token cap, code
  and change given at once). Said on the issue, kept in its state
  (`size: large`), counted and sampled by the auditor.
- **Checked**: `large` alone; `x-large` is a person's (`size-person`);
  an issue with a tier already is never granted (`size-kept`); one the
  role granted once, never again: a person who took the label off
  decided (`size-once`).
- **`large` doubles the backstop too**: the issue's runs in all stop
  at 8× its normal. At its backstop, the product owner is asked once to
  split it or, with no tier yet, grant it `large`; passed again, a
  person decides
  ([routing](../routing.md#the-line-of-states)).
- **Mode**: `act` at `normal` and `enterprising`, `propose` at
  `cautious` ([autonomy](autonomy.md)).
