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
- **The next step, the loop alone**: no run's end starts another.
  `apply` and `review-apply` start nothing; the
  [loop's beat](../../../docs/tick.md#the-github-loop) lists, with
  `workline tick --issues`, each issue's step, review round and
  tester's answer due, and starts each by `workflow_dispatch`, within
  one beat (180 s), Urgent first. `WORKLINE_LOOP_DISPATCH` off, none
  starts ([#2444](https://github.com/JN0V/workline/issues/2444)).
- **Backed off**: a step whose run ended with its issue's `workline:`
  state label the same as when it started waits one beat
  (`WORKLINE_LOOP_BEAT_SECONDS`, else 180 s) from that run's end, before
  the loop lists it again. A comment or a body
  edit is no move.
- **No `workflow_run`**: a project's workflow ending on the developer's
  branch, or a person's reply in a thread, wakes no round here: the
  reconciler's list holds the round it makes due, and the loop's beat
  starts it.
- **Back from a Scope ask**: a ready issue whose own pull request is
  open is no new claim. Its step is the review round on that pull
  request: the line lists it, and the loop's beat starts the round
  ([#1013](https://github.com/JN0V/workline/issues/1013)).
- **Room freed**: the issues that waited for the room a move freed,
  as the developer taking a ready issue frees Ready, the loop's next
  beat lists and starts
  ([#2421](https://github.com/JN0V/workline/issues/2421)).
## The hourly reconcile, one run at a time

- **It lists, it starts nothing**: the `reconcile` job says in its
  summary each issue's step, review round and tester's answer due, at
  most `reconcile-max` issues, the one waiting longest first; the
  loop's beat starts them ([#2444](https://github.com/JN0V/workline/issues/2444)).
  Its run: by hand (`reconcile=true`) or the hourly schedule, each
  `routing.timed.reconcile` gap after the last ended. No reconcile
  starts the next one: [no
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
  issue's step is named `workline develop #<n>`. The loop's tick and
  the night skip an issue with such a run queued or running.
- **Not due, ended at once**: `propose` asks the line first, no agent;
  a step acted on already ends there, before your setup steps and the
  agent are installed.
- The `propose` job holds the agent and a read token, your setup steps
  run there ([the project's environment](triggers.md#the-projects-environment)); `apply` holds the
  App's key, no AI key.
