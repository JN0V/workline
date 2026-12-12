<!-- workline
sources:
  - defaults/ci/github/workline-develop.yml#run-name
  - defaults/ci/github/workline-develop.yml#on
  - defaults/ci/github/workline-develop.yml#env.WORKLINE_VERSION
  - defaults/ci/github/workline-develop.yml#jobs.reconcile
  - internal/line/states/tick/tick.go#jobs
checked: 3f432ab14
verified: agent:claude-code
-->
# No heartbeat: the tick starts the reconcile

From [the developer's triggers](../../roles/developer/docs/triggers.md#when-an-issue-becomes-ready).

```mermaid
flowchart LR
  tick["<b>the loop's tick</b><br/>every beat, 180 s"] -- "its gap passed" --> rec["<b>reconcile</b><br/>what an event missed"]
  sched["<b>the hourly schedule</b>"] -. "where no loop runs" .-> rec
```

Until [#2420](https://github.com/JN0V/workline/issues/2420), each
reconcile started the next one: a run named `workline develop
heartbeat` waited the wait timer of the environment
workline-heartbeat, then reconciled, and started another. That chain
spent a run every few minutes on its own, whatever the line's
`reconcile` setting said. It is gone from
[workline-develop.yml](../../defaults/ci/github/workline-develop.yml):

- **The loop's tick starts the reconcile**: at each beat,
  [`workline tick`](../tick.md) lists `reconcile` once its
  `routing.timed.reconcile` gap has passed since the last reconcile
  ended, and the loop dispatches `workline develop reconcile`
  (`reconcile=true`). With `gap: 15` and a 180 s beat, a step that fell
  due and that no event started is found within 15 minutes and a beat.
- **Where no loop runs**, the workflow's hourly schedule starts the
  reconcile itself, as GitHub runs it: late, or not at all
  ([research](../research/reliable-schedule.md)). Where the loop runs
  too, the schedule's run keeps the line's gap: within
  `routing.timed.reconcile.gap` minutes of the last reconcile's end, it
  says so in its summary, reconciles nothing and cancels itself: a
  cancelled run is not read as a reconcile by the next schedule's run,
  so the schedule never starves itself of one.
- **By hand**: `gh workflow run workline-develop.yml -f reconcile=true`.
- **No reconcile starts another**, and no `workline:` label starts
  one: a label starts its issue's own step.
- **The branch's head**: the `reconcile` job checks out the branch as
  it starts, so a fix to `.workline/config.yaml` merged while its run
  queued acts on it ([#898](https://github.com/JN0V/workline/issues/898)).
  The workflow file's own steps stay those of the commit the run started
  on, and so does its engine: the release `WORKLINE_VERSION` pins
  ([ADR-0071](../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#1-the-line-runs-a-pinned-release)).
- **When it last ran**: read from the workflow's runs named `workline
  develop reconcile`, the tick's and the schedule's, newest first, one
  call a page of 100, 5 pages at most each.

## Upgrading

- **Copy the template again**, or remove from your copy the jobs
  heartbeat and reconcile-due, the step "The next reconcile, by the
  heartbeat", `reconcile`'s `needs: heartbeat`, the input value
  `reconcile=next` and its run name.
- **The environment workline-heartbeat** is no longer read: delete
  it, Settings → Environments, or
  `gh api -X DELETE repos/OWNER/REPO/environments/workline-heartbeat`.
  A heartbeat run still waiting there is then rejected, and starts
  nothing.
- **The variable `WORKLINE_RECONCILE_GAP_MINUTES`** is no longer read:
  the gap is `routing.timed.reconcile` in `.workline/config.yaml`
  ([set the reconcile's time](../tick.md#turn-dispatching-on)). Delete
  it if you set it.
- **Until the loop dispatches**, work that no event starts waits for
  the hourly schedule.

## What it costs

- **A day**: one reconcile a gap at most, 96 at `gap: 15`, none while a
  reconcile runs; no heartbeat run.
- **API calls**: the reconcile's own, and 1 a page to read when it last
  ran ([the budget](calls.md#the-api-budget)).
- **Each `workline:` label**: its issue's step alone; no job asks
  whether a reconcile is due.
