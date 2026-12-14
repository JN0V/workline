---
sources:
  - internal/line/states/seconds.go#momentOf
  - internal/line/states/seconds.go#Measure
  - defaults/routing.yaml#budgets.queue
  - internal/line/landing/merge.go#ownQueue
checked: 624716770
verified: agent:documentalist
---
# A merge queue or a merge train

```mermaid
flowchart LR
  mr["<b>Merge request</b><br/>the whole line, on its head"] --> yes["<b>A person</b><br/>accepts it"]
  yes --> queue["<b>The queue or train</b><br/>merges it on the base"]
  queue --> gates["<b>workline</b><br/>the gates alone, no agent"]
  gates --> merged["merged, its checks green"]
```

A merge queue (GitHub) or a merge train (GitLab Premium) tests each
merge request merged on the base, and on those ahead of it, before it
merges. Worth turning on once main's run is red more than once a week,
as its [issue](main-after-merge.md) counts
([ADR-0051](adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-2-strict-up-to-date-dropped)).
workline's run there guards that combination only
([ADR-0050](adr/0050-each-act-has-its-moment-and-a-wait-budget.md#4-what-the-table-holds-to)):

- **The gates alone**, on the merged result: what it adds over the
  commit it was built on, the base's tip or the group ahead of it.
- **No agent** asked.
- **Not run, said**: the committer, the documentalist, the reviewer. The
  summary names them: their verdict is the head's, given on the merge
  request.
- **Nothing written for a head**: no fix, no comment, no verdict kept
  ([`--verdict` is refused](merge-queue-commands.md)). The head's
  verdict and the person's yes stay the merge request's
  ([ADR-0042](adr/0042-the-engine-merges-by-the-projects-policy.md)).
- **No gate in the line**: nothing is checked, said, and the check passes.
- **Its wait**: the gates' own time; workline's budget there is a minute
  ([ADR-0050](adr/0050-each-act-has-its-moment-and-a-wait-budget.md#1-a-wait-budget-per-moment)).
  The summary says each gate's seconds; over that minute, one line more
  names the gate that took the most, never a block (`queue` in
  [the budgets](spec/routing.md#each-steps-seconds-a-moments-budget)).
  `Measure`, in `seconds.go`, sets it from the `queue` budget of
  `routing.yaml`, once it has found the run is a queue's.

## workline's own merge queue

With no native queue nor merge train, on a base that requires branches
up to date, `workline follow` keeps a queue of its own
([ADR-0075](adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md#7-a-merge-queue-of-our-own)),
with no setting:

- **In it**: the accepted merge requests, auto-merge on, that the forge
  holds behind the base.
- **Its order**: the priority of the issue each closes, then when its
  auto-merge was turned on.
- **The head**: the first held by nothing. Only it is said behind, for
  its developer to merge the base in; the others wait, so one merge
  runs one CI, not one each.
- **Passed over, said**: a red check, a conflict, an open conversation,
  a person's comment unanswered, a person's branch, a head its
  developer's round failed to bring up to date (`behind-round-failed`).
- **Checks pending**: the head keeps its place 30 minutes after its
  update, up to date now, nothing else updated; then is passed over.
- **The run's summary**, a line each: `#7: head of the queue, said
  behind main for its developer to bring up to date`, `#8: queued,
  position 2`, `#9: passed over: a red check`.
- **The forge's own queue first**: on a base where the forge runs its
  own merge queue (GitHub's `merge_queue` rule) or merge train (GitLab's
  `merge_trains_enabled`), workline updates none held behind: a push
  drops a pull request from GitHub's queue. The summary says it once.
  When that could not be read, a warning (`merge-state-unread`) says so,
  and workline's own queue updates none that run.

## GitHub: a merge queue

Its checks and its yes: [a merge queue on GitHub](github/merge-queue.md).

## GitLab: a merge train

On Premium: [a merge train on GitLab](gitlab/merge-train.md).

## The commands, for another CI

[The commands, for another CI](merge-queue-commands.md).
