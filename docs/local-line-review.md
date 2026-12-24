---
sources:
  - internal/line/states/localreview.go#localLines
  - internal/line/states/localreview.go#localRound
  - internal/line/states/localreview.go#localAnswers
  - internal/line/states/localreview.go#HeadTree
  - internal/line/states/localreview.go#sameConfig
  - internal/line/states/states.go#roundsDue
  - internal/line/landing/merge.go#SayVerdict
  - internal/forge/local.go#Local.Notes
  - roles/tester/code/objection.go#kinds
checked: 624716770
verified: agent:documentalist
---
# Review the merge request

Part of [the whole line with no forge](local-line.md).

No forge runs a job on a push here: the reconciler does, from `main`.

```sh
workline route reconcile --ai claude  # reviews !2's new head, runs a round due
workline issues show !2               # what the line found on it
```

- **The merge-request line** runs on each developer's request, not a
  draft, whose head has no verdict yet: the committer, the tester's
  check and the reviewer. Their findings go on `!2`.
- **The line's verdict** on that head is kept in the clone, for
  [the merge](local-line-merge.md). A new head is reviewed at the next
  reconcile.
- **A block is said on `!2`**: which step blocked, its findings, what
  you can do, in one comment edited at each run. What the
  gates found the change adds is in the gates' summary comment, as in
  CI ([what the findings become](gates-findings.md)).
- **The documentalist's patch on `!2`** (a doc fixed, or its `checked`
  moved) never holds the merge: apply it on `main` once `!2` is merged
  (`git apply`, then commit), since a commit on `!2` is a new head to
  review. Left out, that doc stays suspect.
- **A review round**: a finding, a gate's among them, or your comment
  (`workline issues comment '!2' --body "…"`), wakes the developer at
  the next reconcile ([the review loop](../roles/developer/docs/review-loop.md#a-round)).
  Its fix is committed on its branch, unless you
  have that branch checked out: then it says so and waits.
- **An objection on the tester's Draft** `!1`: the next reconcile runs
  the tester's answer, which keeps or rewrites the test, or adds the
  test it asks
  ([#1265](https://github.com/JN0V/workline/issues/1265)).
- **Each runs in a worktree of the head**, apart: your checkout is
  never read nor written.
- **The config it takes** is your clone's `.workline/config.yaml`, laid
  in that worktree, even an uncommitted change: the
  merge request's branch may hold another, committed one. This is
  intended: the runs take the line you run. In CI the line reads the
  config committed on the head.
- **A comment names you**: a review round names the author of your
  comment as the clone's `git config user.name`.
- **By hand**: [a merge request's step by hand](local-line-steps.md#a-merge-requests-step-by-hand).
