---
sources: [tests/evaluation/liverate/main.go, tests/evaluation/liverate/rate.go, tests/evaluation/liverate/github.go]
checked: 376a5a03f
---
# Live rate — the owner's send-backs, per role and week

A role's "8 of 10" is a held-out replay score and its live rate, both
([ADR-0078, decision 1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-decisions-taken)).
The live rate is read from the forge: per role and week, the items a
person judged and those they sent back.

```sh
go run ./tests/evaluation/liverate -repo JN0V/workline -since 2026-11-23
```

```
week        role           judged  sent back
2026-11-30  developer      81      25
```

## What each role's items are

- **Developer and tester**: their changes (the branch `workline/<role>/…`)
  closed that week.
  - Judged: merged, or commented by a person.
  - Sent back: a later head followed a person's comment.
- **Reviewer**: each developer change sent back, by the week it closed.
  - Counted when the verdict check had a state on the head the person
    judged (the last commit before their comment).
  - Sent back: that verdict was a pass the person overruled.
- **Product owner**: each issue the line set ready, by that week.
  - Sent back: a person then took off the ready label, or a label the
    line had put on the issue before it.
- Any role whose branch it is shows too (the documentalist's).

## How it reads

- A person is any author but a bot: the owner's assistant, acting on
  the owner's word, counts as the owner.
- Raw counts: no target, no threshold, no rate computed in code. What a
  count means for a role is judged in its status page and the daily
  measure.
- `-since` and `-until` bound the weeks; `-ready` and `-verdict` name
  the project's label and check.
- GitHub is read through `gh` and its login, two searches of GraphQL
  pages. Another forge is another reader of the same changes and
  readies.

## What it does not see

- A send-back closed with no later push (the owner closed it): judged,
  not sent back.
- A tester's Draft is rarely pushed after a comment: its count of sent
  back stays low; the owner's word on a Draft is read in the held-out
  set instead.
- A false block of the reviewer: a merge needs its pass, so it is not
  told apart from a block later lifted.
