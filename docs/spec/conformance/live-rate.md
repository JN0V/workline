---
sources: [tests/evaluation/liverate/main.go, tests/evaluation/liverate/rate.go, tests/evaluation/liverate/line.go, tests/evaluation/liverate/github.go]
checked: 376a5a03f
---
# Live rate — the owner's send-backs, per role and week or day

A role's "8 of 10" is a held-out replay score and its live rate, both
([ADR-0078, decision 1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-decisions-taken)).
The live rate is read from the forge: per role and week or day, the
items a person judged, sent back and accepted; then the line's facts
the counter of [ADR-0078 §1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)
names.

```sh
go run ./tests/evaluation/liverate -repo JN0V/workline -since 2026-11-20 -until 2026-12-05 -by day
```

```
day         role           judged  sent back  accepted
2026-12-01  developer      18      7          11

day         developer opened  Part of  blocks  after a person's answer  objection answers  landed
2026-12-01  11                8        13      1                        15                 10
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
- **Accepted**: judged and not sent back.

## The line's facts

- **Part of**: the developer's changes opened that day or week, and
  those whose description opens on `Part of #n`.
- **Blocks**: each time a bot set the blocked label on an issue.
  - After a person's answer: the issue was blocked before, and a person
    commented on it since that block.
- **Objection answers**: the tester's replies in its Drafts' threads.
  - Landed: a test kept or rewritten, as the reply's record says; not,
    an answer the line refused or one saying it lacks code. A settle, a
    block or a person asked is no answer here.

## How it reads

- A person is any author but a bot: the owner's assistant, acting on
  the owner's word, counts as the owner.
- Raw counts: no target, no threshold, no rate computed in code. What a
  count means for a role is judged in its status page and the daily
  measure.
- `-since` and `-until` bound the period; `-by` is `week` or `day`;
  `-ready`, `-blocked` and `-verdict` name the project's labels and
  check.
- GitHub is read through `gh` and its login, five searches of GraphQL
  pages: about 75 s for two weeks of workline. Another forge is another
  reader of the same types.
- The drift issue shows the window's counts after each merge
  ([the wake's issue](../../wake-issue.md)); this tool reads any past
  period.

## What it does not see

- A send-back closed with no later push (the owner closed it): judged,
  not sent back.
- A tester's Draft is rarely pushed after a comment: its count of sent
  back stays low; the owner's word on a Draft is read in the held-out
  set instead.
- A false block of the reviewer: a merge needs its pass, so it is not
  told apart from a block later lifted.
- A pull request the owner closed with a comment counts as judged: a
  day of bulk closes (2026-12-04, [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-decisions-taken)'s
  decision 3) inflates it.
- A block after a person's answer is not told apart from a block for
  another reason that came later; which role it falls to is read in
  its reason, on the issue.
- An issue's last 100 timeline items, a Draft's first 50 threads of 50
  comments: beyond, unread.
