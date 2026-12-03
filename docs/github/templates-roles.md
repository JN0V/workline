---
sources:
  - defaults/ci/github/workline-develop.yml
  - defaults/ci/github/workline-gardening.yml
  - defaults/ci/github/workline-sample.yml
  - defaults/ci/github/workline-loop.yml
---
# Why the roles' and the schedule's templates do what they do

From [workline on GitHub Actions](../ci-github.md), beside
[the pull requests' templates](templates.md): the reasons their comments
leave out, to stay within the reviewer's `comment-block-max`.

## workline-develop.yml

Route `issue: [tester, developer]` in `.workline/config.yaml`.

- A person's label on an issue runs the role its state wakes: the tester
  on `workline:needs-tests`, the developer on `workline:ready`. A
  person's comment or edit on an issue on the line runs it when its step
  is due; the job that moves a state starts the next step. By hand with
  no issue: the first ready one nobody took.
- On its own pull request (`workline/developer/…`), the reviewer's
  verdict or the gates' report (their comments, written by the App), a
  person's comment or a project workflow failed on its branch runs a
  review round, its fix pushed on its branch.
- `propose` and `review`: the agent and a read token; your setup steps
  run first, from `.github/actions/workline-setup/action.yml` when you
  have it. `apply` and `review-apply`: the App's key, no AI key.
- `reconcile`: a read token and the right to start runs; it starts what
  an event missed. Started by the loop's tick ([the tick](../tick.md))
  or, where no loop runs, the hourly schedule; never by a run of its own.
- More: [the triggers](../../roles/developer/docs/triggers.md).

### The reconcile's gap

- The schedule keeps the line's gap, `routing.timed.reconcile.gap`
  minutes since the last reconcile ended, as the tick does: where the
  loop also runs, its reconcile may have ended minutes ago. The gap
  unread (no `yq`, no such setting): reconciled, as before.
- A run that reconciled nothing must not count as a reconcile: it
  cancels itself, so it ends `cancelled`, never `success`, and the
  lookup reads past it. Ended as a success, it would restart the gap each
  hour, and a gap above the hour would starve the schedule's reconcile.
  The cancel refused, it fails rather than succeeds.

## workline-gardening.yml

- The project's `schedule` line runs: by default the documentalist; add
  the product owner to keep the backlog ([CI](../ci.md)). Each task's
  pull request is updated when the task runs again; no more are proposed
  while `max-open-merge-requests` of them wait.
- The tester, when listed, writes a ready issue's tests, one a run,
  opened as a Draft; the developer takes the first ready issue nobody
  took, one a run. Install your test runner in `propose`, where they
  prove their work. workline-develop.yml takes an issue as soon as it is
  labelled ready.
- A release's dry run says what would hold the release if it were cut
  now, in the default branch's issue. The release never waits for docs.
- `propose`: with `CLAUDE_CODE_OAUTH_TOKEN`, Claude judges in the one
  step that needs it; without it, only derived blocks are regenerated.
  The subscription's limits are shared with its owner: run it at night,
  keep `ai-max-calls` and `max-open-merge-requests` low.
- `apply`: commits, pushes and opens or updates the pull request, then
  rebuilds on main those main moved under, or closes them, saying why
  (`workline follow --gardening`). With the App the pull request runs
  your checks by itself; with the job's own token, GitHub waits for
  someone to approve them, and Actions must be let create pull requests.

### The curator

- Each test's time and result are kept from one run to the next in the
  artifact `workline-curator`, read back here: one run within its 90
  days keeps it. Said in the job's summary.
- With the agent's token, the agent weighs one folder of tests and
  proposes a few redundant ones removed; the engine proves it with no
  agent (coverage and killed mutants before and after), and `apply`
  opens the pull request, merged by your merge policy
  ([the curator](../../roles/tester/docs/curator.md)).

## workline-sample.yml

- The docs: one in ten of those whose `checked` the documentalist moved
  in the week is read whole against its sources at that commit; the
  engine checks every quote. A `checked` found false labels the issue
  `documentalist-step-0`, and a pull request puts it back, for a person.
- The other roles' acts, one in ten per kind: the product owner's acts
  done alone, the findings the reviewer's judge kept or dropped, the
  commits the committer rewrote. Read, never written; one call an act,
  never on a model that acted, within `sample.ai-max-tokens` (400,000).
- The judge: `sample.judge` or the variable `WORKLINE_JUDGE`, an `--ai`
  value (`claude:opus` when the gardening vouches with Sonnet, or a
  `cmd:`). With none, the sample is listed for a person to read.
- Another week than the last whole one: run it by hand with `week`
  (`2026-W40`).
- `write` comments, labels and opens the pull request, with the App
  when there is one (Issues, Contents, Pull requests).

### The week's tallies

- A fork's pull request runs with no agent token, and what it uploads is
  anyone's: only this repository's runs are read. The jobs' names are
  the templates'.
- The week runs from its Monday 00:00 UTC to the next's 02:00: a run
  started on the Sunday ends after it. A week older than 8 days has its
  tallies gone, and its tokens come out low
  ([tokens in CI](../weekly-sample.md#what-it-writes)).

## workline-loop.yml

- Restarted by any pull request's check (workline.yml,
  workline-bounds.yml, workline-warn.yml) and by a person's `workline:`
  label on an issue or a pull request; the schedule is a last resort, for
  a repository with no pull request ([restarts](loop-restarts.md#restarts)).
- The App's key (`WORKLINE_APP_ID`, `WORKLINE_APP_PRIVATE_KEY`): the
  beat, in the environment `workline-app`, mints the App's token every
  45 minutes for the pin pull request alone, which writes `.github/workflows`; its reads and dispatches stay
  on the job token. No App, the pin is said not pushed
  ([the pin](../tick.md#the-pin)).

### One loop survives

- A loop's successor always starts: it waits in the concurrency group
  for the loop before it. Others unread, a run starts too: the group
  keeps one loop at a time.
- Of runs started together (several checks' restarts, labels, the
  schedule), the oldest goes on and each newer one ends, so exactly one
  survives, never none.
- A run for another label is no loop: its `alive` job skipped, though
  the run may still be listed queued or in progress.
