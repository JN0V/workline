---
type: reference
sources: [roles/product-owner/code/acts/blocked.go, internal/line/issue/record/backlog.go, internal/line/issue/record/guard.go]
status: draft
checked: eccf903f1
verified: agent:claude-code
---
# A blocked issue

Part of [Refining to ready](refine.md): reading a blocked issue again, and moving it on.

## A blocked issue read again

The line wakes the role on a blocked issue with news on it, or a week on
([routing](../routing.md#blocked-read-again),
[ADR-0059, amended](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-01-blocked-is-read-again)).
The task says why it was blocked, what is new, and the state it came
from.

```yaml
- unblock: {issue: 12, to: tests, why: "#9, which it waited on, is merged."}
- blocked: {issue: 12, why: "The objection needs the maintainer's call.", person: true}
```

- **`unblock`** moves it to `to`: refine, or the state it came from
  (`revisit-from`; Ready for one a developer had claimed). Every other
  state's label off; the role's comment says why, and
  that putting `workline:blocked` back undoes it. Another `to` is
  dropped (`unblock-to`).
- **`blocked`** keeps it there, its reason said afresh in the role's
  comment; `person: true` says only a person can lift it. Nothing moved.
- **Done alone**, at every level, as `unready` is: cheap, undone by a
  label. Either on an issue not blocked is dropped (`not-blocked`); a
  `ready` on a blocked one too (`blocked-first`).
- **Or a `close`**, by its own rules.
- **A `refine` alone** moves nothing: a rewrite lifts no block. The
  engine's own move back to refine
  ([#1206](https://github.com/JN0V/workline/issues/1206)) went with the
  block it lifted, "left lacking", which no issue gets now: such an
  issue waits on its reporter in refine instead.
- **The developer's ask for its Scope**, from before
  [#1228](https://github.com/JN0V/workline/issues/1228) made the Scope a hint
  ([ADR-0059, amended](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-03-a-fix-outside-the-scope-asks-the-product-owner)):
  the task names the files. To widen it, a `refine` rewrites the Scope
  whole, the files in it, then `unblock` to ready: the developer
  resumes on its pull request. Else `blocked`, why not.
- **A run too big for its role**
  ([ADR-0064, step 3](../../adr/0064-size-is-a-target-not-a-wall.md#2-two-checkpoints)):
  woken at once (`size`, the role), told what crossed with the run's
  numbers, and the issue's fresh tokens so far against its normal and
  its backstop ([#1193](https://github.com/JN0V/workline/issues/1193)).
  To narrow it, a `refine` rewrites the Scope whole, fewer files, a
  person's Scope too, then `unblock` to its state. A narrowing not
  written holds the unblock beside it (`scope-not-narrowed`); sent back
  as it is, the next crossing waits for a person. Its need atomic — no part
  passes its own scenarios apart — at the
  normal size: `size` with `tier: large`, then `unblock`
  ([ADR-0064, step 4](../../adr/0064-size-is-a-target-not-a-wall.md#3-the-product-owner-decides-once-a-state-an-issue)).
  Parts that pass apart, the issue no part itself: a `split`,
  `too-big: true` ([split on size](split.md#split-on-size)), then
  `blocked`, `person: true`: a person accepts it from its parts. Else
  `blocked`, `person: true`, why it cannot be narrowed.
- **An issue at its backstop**
  ([routing](../routing.md#the-line-of-states);
  [#2947](https://github.com/JN0V/workline/issues/2947)): its runs in
  all reached 4× its normal times its tier, so a narrower Scope lifts
  nothing. Parts that pass apart: a `split`, as above. Its need atomic,
  with no tier yet: `size` with `tier: large`, which doubles the
  backstop too, then `unblock`. A part is never split again; with a
  tier, nothing but a split is open. Else `blocked`, `person: true`.

## An issue at the line's guard

The line wakes the role on an issue past `max-hops`, in its state, not
blocked ([routing](../routing.md#the-line-of-states),
[#3017](https://github.com/JN0V/workline/issues/3017)): the task says
the count and the state (`revisit` and `revisit-from`, as above). The
same two acts answer it, on that issue alone (`Proposal.Guard`), never
dropped there as `not-blocked`:

- **`unblock`** `to` its state: on, the state's role run in the same
  step; `to: refine`: another course. Its comment says "Weighed #12 at
  its guard and …", which the line reads back (`record.GuardRead`).
- **`blocked`**, `person: true`: moved to Blocked, for a person.
  Naming no person, it blocks nothing and calls no one: on in its
  state, its reason said ("… sent it on, in tests, naming no person").
- **Nothing on it**, or its answer refused (`unblock-to`,
  `once-a-run`): no judgement came, never read as one; Blocked, for a
  person, said (`hops-blocked`).
