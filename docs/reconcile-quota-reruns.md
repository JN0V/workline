---
sources:
  - internal/line/states/budget.go#quotaReruns
  - internal/line/states/budget.go#RerunWindow
  - internal/line/states/budget.go#RerunInput
  - internal/forge/rerun.go#Reruns
  - internal/forge/rerun.go#NamesQuota
  - internal/forge/rerun.go#LineWorkflows
  - internal/forge/rerun.go#LineJobs
  - internal/forge/rerun.go#ApplyTriggers
---
# Re-runs for the quota

Part of [`workline route reconcile`](commands-reconcile.md).

A run of the line's own workflows that the forge's API quota killed is
run again by the reconciler, once, after the quota's reset.

- **Which runs**: a failed run of the line's own workflows (GitHub:
  `workline-apply.yml`, `workline-develop.yml`; GitLab: a pipeline whose
  failed jobs are all `workline:` ones) in the last 24 hours. A run of
  any other workflow is never touched.
- **Killed by the quota**: it ended in the quota's hours just over —
  within two hours before the current one started —, the budget is not
  low now, and a failed job of it names the quota ("API rate limit
  exceeded", a secondary rate limit, an HTTP 429): on GitHub, its
  annotations, else its log; on GitLab, its log. Any other failure is
  left alone. A job's text can say it unasked: such a run is run again
  once, no more. GitLab's `RateLimit-Reset` ends a minute, not an hour:
  there the hours only hold a run an hour before it is looked at.
- **Before the reset**: the budget low, it waits for the next
  reconcile, after the reset. The reconciler never sleeps for it.
- **Once**: before the re-run, a comment carrying
  `<!-- workline:rerun <run id> -->` goes on its pull request, or its
  issue: the record that it was run again. An apply run, on the default
  branch, is the pull request's whose run started it: on GitHub, the
  run of `workline.yml` or `workline-warn.yml` that ended last before
  the apply was created. A re-run the forge refused
  never started: its record is taken back
  (`<!-- workline:rerun-unasked <run id> -->`), and the next reconcile
  asks it again.
- **Given up**: failed once more, or its pull request's head moved, it
  is given up, said once there, naming the quota
  (`<!-- workline:rerun-gave-up <run id> -->`). A run with neither pull
  request nor issue (the reconciler's own) is run again on its first
  attempt only, and said in the summary. GitLab numbers no pipeline's
  attempts: a pipeline whose failed job was retried and failed again is
  its second.
- **With `reconcile=list`**: only when `--input rerun=true` asks it, as
  GitLab's `workline:reconcile` does; `--input rerun=only` does that
  alone, as GitHub's job `quota-rerun` in `workline-develop.yml`, beside
  the reconciler's (it needs `actions`, `issues` and
  `pull-requests: write`, `checks: read`). A list without it writes
  nothing.
