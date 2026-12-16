---
type: reference
sources: [roles/product-owner/code/acts/depend.go, internal/line/issue/record/order.go, roles/product-owner/code/acts/board.go, roles/product-owner/code/productowner.go, internal/forge/forge.go]
status: draft
checked: 8538d558
verified: agent:claude-code
judged-in-parts: ab42560
---
# The order, and what is next

Part of [Acts on the backlog](../backlog-acts.md): the backlog's order, the issues offered next, and those stuck.

## The order, and what waits

**The backlog's order** is derived, never stored: an Urgent issue
(priority 1) first, whatever its milestone ([ADR-0075 §6](../../adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md#6-urgent-before-the-milestone));
then the nearest milestone first, among Urgent issues too (by its due date, GitHub's and GitLab's alike, a milestone with one
before a milestone without; then by title, in version order, `v1.9.0`
before `v1.10.0`; an issue in none after every one in one), then the
priority (an issue with none after 4), then the effort, the lightest
first, one with none read as Medium — never a score, so a noisy effort
never carries an issue across priorities (ADR-0040's value-vs-effort
grid) —, then the lowest number (`record.Less`) — and an issue that
waits on an open issue after
it, whatever its labels ([What an issue waits on](depend.md);
`record.Order`). The task lists the issues not read in that order, those
given by title marked with the open issues they wait on.

`record.Order` is Kahn's: the next issue is the first,
by `Less`, whose blockers among those ordered are all placed; a blocker
closed, or not an open issue, holds nothing back, so a blocker closed
puts the issue back where its labels say. When none can be placed, those
left hold a cycle: it is reported, the cycle's first issue by `Less` placed — never one that only waits on it —, and
the order goes on — the cycle never followed. `ready` is allowed on a blocked issue,
its sections say it is understood, not that it can start; but **the
first ready issue offered** is the first in the order bearing
`workline:ready`, not `workline:blocked` nor `workline:parked`
(nor, where the product owner's `untestable-label` is set, carrying it: held like a parked one, and never moved to ready)
([ADR-0059](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md)),
that waits on no open issue and has no parts
(`record.Offered`, `acts.Next`) — to whoever builds next, person
or developer role (#117); the job's summary lists the first
`next-listed` of them ("What is next, what is stuck", below), the rest
counted.

Every run, with or without an agent, says it in its findings:
`next-ready` (info) the issues offered first, `waiting` (info) each issue
waiting on an open one, `dependency-cycle` (warn) each cycle, "#12 waits
on #14, #14 waits on #12".

## What is next, what is stuck

The job's summary says two lists (ADR-0031, ADR-0038), computed by `pre` at every
run, with or without an agent, from the forge as it is — nothing of them
stored:

- **Next** (`next-ready`): the first `next-listed` (5) issues of the order
  (`record.Order`): bearing `workline:ready`, not blocked nor parked (nor carrying the `untestable-label`), waiting on no open issue,
  no parts; each with its milestone and priority. At 0, none. With the
  role's `priority` or `effort` set, each with its cell of the grid
  instead — "High · Effort Low → quick win", a value missing said, its
  priority alone while no effort is kept —, and the ready issues missing
  a value counted (`next-unestimated`): "3 of 9 ready issues have no
  priority: they follow their number." Values visible to organization
  members only, on a public repository, are never shown: the order kept,
  "Values hidden" said (`values-hidden`).
- **Stuck** (`stuck`): each issue waiting on a person for more than
  `stuck-days` (14) days, with the day it started and how long — on a
  run woken for one issue, that issue's own waits alone (#804):

| Waits on | Since | Read from |
|---|---|---|
| someone to start it: `workline:ready`, no pull or merge request nor commit naming it since | the day it last got the label | the forge's `Trail`: GitHub's timeline, GitLab's label events and "mentioned in" notes, a plugged forge's `trail` |
| its reporter: the last round written to them, no person's comment after it ([The conversation with the reporter](conversation.md)) | that round's day | the comment's `created`, as the forge gives it |
| a person's answer: a proposal on the issue | the day first proposed | the state's `since`, carried to the same act decided again |
| a second judge: announced obsolete, due, neither closed nor kept | the day its delay ended | the announcement's `announced` and `close-obsolete.days` — listed once due, whatever `stuck-days` |

A link older than the label started nothing. An issue appears once, in
its first list: one in Next is not stuck; one waiting for two reasons is
said for the first in the table's order. An issue whose day the forge does
not say is not said stuck, and the run says so (`stuck-unknown`, info;
warn when the forge failed to answer).
