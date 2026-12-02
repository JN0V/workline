<!-- workline
sources:
  - defaults/ci/github/workline-loop.yml#on
  - defaults/ci/github/workline-loop.yml#jobs.loop
  - defaults/ci/github/workline.yml#jobs.loop
  - .github/workflows/workline-loop.yml
checked: e81df7b34
verified: agent:claude-code
-->
# The loop stays alive

From [the GitHub loop](../tick.md#the-github-loop): one loop run at a
time, and a dead one back within minutes.

- **One at a time**: its concurrency group; a run started while a loop
  runs starts nothing. Of runs started together (several checks'
  restarts, labels, the schedule), only the oldest goes on: a run ends when an
  older one is queued, in progress or waiting, never for a newer one,
  so exactly one survives, never none.
- **Before GitHub's 6 h**: after 340 minutes of beats, it dispatches its
  successor, which waits in the group; not after a crash or a cancel.
- **Tick failing 10 beats in a row**: the loop stops, says why, starts
  no successor; the next pull request's check or `workline:` label
  restarts it, its hourly schedule as a last resort.

## Restarts

- **By any pull request's check**: the template's required checks,
  [workline.yml](../../defaults/ci/github/workline.yml),
  [workline-bounds.yml](../../defaults/ci/github/workline-bounds.yml)
  and [workline-warn.yml](../../defaults/ci/github/workline-warn.yml),
  each hold a small job, `workline loop, restarted` (`actions: write`).
  No loop run queued, in progress, pending or waiting (the states the
  loop's `alive` job reads), it dispatches workline-loop.yml on the
  default branch; one there, it starts nothing, and none waits behind it.
  - **About 25 checks an hour** on a busy repository: a dead loop is
    back within minutes, a dry run or dispatching as
    `WORKLINE_LOOP_DISPATCH` says.
  - **The job never fails the check**: runs unread or a dispatch refused
    are said; on a fork's pull request it is skipped, bounds'
    `pull_request_target` too: the head's repository is compared, never
    the event's name.
- **By a person's `workline:` label** on an issue or a pull request
  ([#2446](https://github.com/JN0V/workline/issues/2446)): the
  template's workline-loop.yml is started by `issues` and
  `pull_request_target` `labeled`; its `alive` job lets a label starting
  with `workline:` through, ends the run for any other, and ends it too
  when a loop runs, so three labels in a minute start one loop at most.
  - **Only a restart**: the run starts no role work; its loop reads
    state and starts what is due, a dry run or dispatching as
    `WORKLINE_LOOP_DISPATCH` says. Never the pull request's code: the
    loop checks out the default branch.
  - **This repository's own copy** has it too, ported by a person: the
    line's developer does not edit `.github/`.
- **By its hourly schedule**, a last resort (GitHub runs it hours late)
  a repository with no pull request still needs; or by hand (Run
  workflow).
