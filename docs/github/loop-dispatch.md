<!-- workline
sources:
  - defaults/ci/github/workline-loop.yml#jobs.loop
  - internal/line/states/routing/timed.go#TimedJobs
  - internal/line/states/tick/tick.go#jobs
checked: e81df7b34
verified: agent:claude-code
-->
# Turn the loop's dispatching on

From [the GitHub loop](../tick.md#the-github-loop): a dry run until
the steps below.

- **Before**: the dry run's notices, a day, list what you expect.
- **Set the reconcile's time**: with none, a reconcile is due every
  beat no reconcile run is going. A `gap` keeps its calls in budget:

  ```yaml
  routing:
    timed:
      reconcile: {gap: 15}
  ```

- **The tick alone starts the reconcile**
  ([#2420](https://github.com/JN0V/workline/issues/2420)): no reconcile
  starts the next one, no heartbeat waits. With `gap: 15` and a 180 s
  beat, the first beat 15 minutes after the last reconcile ended starts
  the next: an issue whose step fell due, no event starting it, is
  found within 15 minutes and a beat.
- **Where no loop runs**, the template's hourly schedule starts the
  reconcile; within the gap of the last one's end, its run reconciles
  nothing and cancels itself, so the next schedule's run does not read
  it as a reconcile.
- **Then**: Settings → Secrets and variables → Actions → Variables →
  `WORKLINE_LOOP_DISPATCH` = `true`. The next loop run reads it: cancel
  the one going, then Run workflow, to take it now. `false` or unset is
  a dry run again.
- **Runs an event starts**: tick sees a run by its name only; one under
  another name, as a run named by its pull request, is not seen: a job
  tick lists may run beside it.
