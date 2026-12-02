---
sources:
  - defaults/ci/github/workline-develop.yml
  - roles/developer/code/developer.go
  - internal/line/states.go
checked: 56278a72f
verified: agent:claude-code
---
# The triggers: the issue line on GitHub

Part of [when an issue becomes ready](triggers.md#when-an-issue-becomes-ready),
with [workline-develop.yml](../../../defaults/ci/github/workline-develop.yml).

## What starts a run

- **A person's answer**: a comment or a body edit on an issue bearing
  a `workline:` label starts its run, which asks the line, no agent,
  whether its step is due: a blocked issue's answer is read at once
  ([#1414](https://github.com/JN0V/workline/issues/1414)). A comment
  counts from the project's people or the issue's author.
- **The next step, in the same run**: once `apply` applied, it asks
  the line, no agent, whether the issue's new state is due, and the
  same run takes it: its next pair of jobs, `propose-next` then
  `apply-next`, then `propose-last` and `apply-last`, the same steps,
  not a run of its own; each job still reads the line cold, on its
  own runner
  ([#2516](https://github.com/JN0V/workline/issues/2516)). Three steps
  a run, as a label on refine to the developer's pull request; due
  again after the last pair, `apply-last` starts its run
  (`workflow_dispatch`, which the job's own token may start). Not
  due, it asks again after 10 and 20 s: GitHub lists a comment the
  apply just wrote some seconds later.
- **Back from a Scope ask**: a ready issue whose own pull request is
  open is no new claim. Its step is the review round on that pull
  request: the line lists it, and `apply` starts the round
  ([#1013](https://github.com/JN0V/workline/issues/1013)).
- **Room freed**: `apply` starts nothing for the issues that waited
  for the room its move freed, as the developer taking a ready issue
  frees Ready. The next reconcile starts them: the loop's tick starts
  it, or the hourly schedule where no loop runs
  ([#2421](https://github.com/JN0V/workline/issues/2421)).
## The hourly reconcile, one run at a time

- **On the tick**, the `reconcile` job starts what an event missed, at
  most `reconcile-max` issues a run, the one waiting longest first, each
  its own run. [The loop's tick](../../../docs/tick.md) starts it, each
  `routing.timed.reconcile` gap after the last ended; where no loop
  runs, the hourly schedule does. No reconcile starts the next one: [no
  heartbeat](../../../docs/github/heartbeat.md)
  ([#2420](https://github.com/JN0V/workline/issues/2420)).
- **The runs the API quota killed**: in the same run, the
  `quota-rerun` job runs again, once, the failed jobs of a run of the
  line the forge's quota killed, after its reset, recorded and, given
  up, said on its issue or pull request
  ([the reconciler](../../../docs/commands-reconcile.md),
  [#2511](https://github.com/JN0V/workline/issues/2511)); its own token
  may comment and run again, the reconciler's reads.
- **Not on a label**: a `workline:` label or a comment starts the
  issue's own step, never the reconcile. One at a time
  ([#789](https://github.com/JN0V/workline/issues/789)).
- **One run an issue at a time**
  ([#806](https://github.com/JN0V/workline/issues/806)): a run of an
  issue's step is named `workline develop #<n>`. The reconciler and
  the night skip an issue with such a run queued or running; the next
  step past a run's last pair starts its run even so, which ends at
  once if not due.
- **Not due, ended at once**: `propose` asks the line first, no agent;
  a step acted on already ends there, before your setup steps and the
  agent are installed.
- The `propose` job holds the agent and a read token, your setup steps
  run there ([the project's environment](triggers.md#the-projects-environment)); `apply` holds the
  App's key, no AI key.
