---
sources:
  - cmd/workline/tick.go#tickCmd
  - internal/line/states/tick/tick.go#jobs
  - internal/line/states/tick/tick.go#Due
  - internal/line/states/routing/timed.go#TimedJobs
  - internal/line/states/routing/timed.go#checkTimed
  - internal/forge/runs.go#ErrNoRuns
  - internal/forge/runs.go#github.RunsGoing
  - internal/line/states/tick.go#BacklogDue
  - defaults/ci/github/workline-loop.yml#on
  - defaults/ci/github/workline-loop.yml#jobs.loop
checked: e81df7b34
verified: agent:claude-code
---
# The tick

```mermaid
flowchart LR
  beat["<b>A regular beat</b><br/>a loop, a schedule, a timer"] --> tick["<b>workline tick</b><br/>the forge, the routing<br/>no AI"]
  tick --> list["<b>The jobs due</b><br/>each with why"]
  list --> start["<b>The caller</b><br/>starts those, nothing else"]
```

`workline tick` lists the line's jobs due now
([ADR-0069](adr/0069-one-wake-every-five-minutes-starts-what-is-due.md),
[#1665](https://github.com/JN0V/workline/issues/1665)).

- **It decides, it starts nothing**: no agent, nothing written. A
  workflow, a pipeline or a machine's timer starts what it lists.
- **Safe every minute**: the same state gives the same list. A job
  whose run is queued, waiting or running is not listed again.
- **Never a guess**: a read that fails lists no job that needs it, and
  says why on stderr. It exits 0 all the same.
- **On GitHub, a loop calls it** and starts exactly what it lists, on
  by default on a public repository
  ([the GitHub loop](#the-github-loop)).

## What it lists

| Job | Due when | Its run's name |
|---|---|---|
| `reconcile` | its `gap` passed since its last run ended; `15` shipped; with none set, every tick where its runs are not read, as no gap can be kept; or set `{}` | `workline develop reconcile` |
| `backlog` | Ready below its target, counted as its gate counts it ([#2708](https://github.com/JN0V/workline/issues/2708)), and moved since the last backlog run ([#1549](https://github.com/JN0V/workline/issues/1549)); or an Urgent issue (`workline:priority/1`, or the name the product owner's `priority` setting reads) with no state or in `to-refine`, labelled since the last backlog run started, or with no state and any person's comment since, whether it waits on someone or not ([#2707](https://github.com/JN0V/workline/issues/2707)), named in the reason; one whose labels are unread is said so ([#2322](https://github.com/JN0V/workline/issues/2322)) | `workline gardening backlog` |
| `nightly` | its `at` passed, no run since; not timed unless set | `workline gardening nightly` |
| `docs` | its `at` passed, no run since; `7 18 * * 0` shipped | `workline gardening docs` |
| `merge` | its `gap` passed since its last run; `60` shipped | `workline merge` |
| `sample` | its `at` passed, no run since; `43 5 * * 1` shipped | `workline sample` |
| `seeds` | its `at` passed, no run since; not timed unless set | `workline test seeds` |

- **A run's name is its key**: a run going under it keeps the job off
  the list; a run started under it since the job's time makes it done,
  whoever started it, green or not, but for the nightly and the runs
  that count as a backlog run under another name (a nightly, the full
  Sunday run), where only a succeeded run counts. A run under another
  name is not seen.
- **A failed `workline gardening backlog` run** counts as the last
  backlog run for 60 minutes after its end, then no more: one is tried
  again, for an Urgent issue that waited too.
  - **The run before it failed too**: it counts until that one is 24
    hours old. A lasting failure costs two runs in 24 hours.
  - **Meanwhile** Ready dropping, or an issue newly Urgent, starts one
    as after any run.
  - **Said** at each beat it holds a run back: `backlog: its run
    "workline gardening backlog", ended …, failed: tried again at …`.
- **Runs from before those names**, `workline gardening` and
  `workline develop heartbeat`, are not seen; `workline doctor` says a
  workflow that still names a heartbeat run, or a gardening one that
  names no `run-name`, to copy its template again.
- **The nightly keeps the backlog**: a `workline gardening nightly` run
  or a `workline gardening docs and backlog` run (the template's full
  Sunday run, the product owner too) counts as a backlog run too, when
  it succeeded; a docs run alone does not
  ([#1765](https://github.com/JN0V/workline/issues/1765)). That full
  run counts as a docs run too.
- **Going**: a run requested, queued, waiting, pending or in progress,
  started in the last day; not one waiting longer on a person's approval.
- **One timed job a beat**, the sample alone: the others wait, but
  the seeds ([one timed job a beat](tick-timed.md)). A job [held](#the-hold) is
  not listed and takes no beat.
- **`--issues`**: in the place of the reconcile, each issue's step,
  review round and tester's answer the reconciler finds due, as its own
  job, reading only what moved since the last beat ([cost](#cost)).

## The hold

The job token's calls are the whole repository's: under 30% of them
left, issue work keeps what is left until the quota resets
([#2460](https://github.com/JN0V/workline/issues/2460)).

- **Read once a tick, before listing**: GitHub's `rate_limit`, free and
  not counted in the tick's calls. That one reading is the hold's, and
  the line ending the tick's stderr
  ([#2611](https://github.com/JN0V/workline/issues/2611)):
  `workline: tick: the job token's quota: 4120 of its 5000 core calls left (82%); the quota resets at 2026-11-30 15:00 UTC`.
  The forge says none, or its read fails:
  `workline: tick: the job token's quota is unknown: the forge says none`,
  the jobs due listed as usual.
- **On GitLab**, which has no call saying the quota, it is read from the
  `RateLimit-*` headers of an answer: the reconcile's reads of the
  issues, for its fewer steps below. The tick's hold is not built for
  GitLab: GitLab has no runs read, so a tick makes no read before the
  hold, lists no heavy timed job, and says the quota unknown
  ([#2534](https://github.com/JN0V/workline/issues/2534)).
- **The heavy timed jobs held**: every timed job but the reconcile, the
  backlog run, the seeds, which cost no call, and the merge, which
  merges what a person already accepted ([#2534](https://github.com/JN0V/workline/issues/2534)).
  Each held is said on stderr, with the calls left and when the quota
  resets, or that the forge said no reset time:
  `sample: due (…), held: the job token has 250 of its 1000 core calls
  left (25%), under 30%; the quota resets at 2026-11-30 09:00 UTC`.
  The quota back, they are listed again, one a beat.
- **Fewer issue steps a run**: the reconcile, the loop's or with
  `--issues`, starts fewer than `reconcile-max`, in proportion to what
  is left, at least one, Urgent first: 8 at 30%, 6 at 25%, 2 at 8%. Said
  as the finding `api-budget-dosed`, with `--issues` on stderr. Under
  10%, a run of the line waits for the reset or is deferred, as before.
- **No read, no hold**: a read that fails, or a forge that says no
  budget, holds nothing; the failure is said on stderr.

Each beat's log ends with the job token's limit and calls left ([the GitHub loop](#the-github-loop)).

## The times

In `.workline/config.yaml`, under `routing.timed`, job by job:

```yaml
routing:
  timed:
    nightly: {at: "17 2 * * *"}   # a cron, UTC
    merge: {gap: 15}              # minutes since its last run started
    sample: off
```

- **`at` or `gap`**, never both, and one of them but for the
  reconcile: the config is refused, naming the job.
- **Neither is a late limit**: a job hours late runs once.
- **`backlog`** takes no time: `off`, or Ready's rule.
- **Not set**, a job keeps its shipped time, in the table above.

## Run it

```sh
workline tick                     # one line per job due, or "nothing due"
workline tick --json              # [{"job": …, "why": …, "key": …}], [] when none
workline tick --json --issues     # each issue's step, round and answer, as its own job
workline tick --now 2026-11-16T02:20:00Z --json   # a fixed clock, for tests
```

- **`--forge`**: where the issues and the runs are read; the project's
  `forge` setting by default.
- **Runs are read on GitHub** (and the tests' fake forge). Elsewhere
  (GitLab, a forge kept in the clone, a command's, none) the runs are
  said not read: only a reconcile with no time set is listed, every
  tick; on GitHub too, when the reconcile's runs cannot be read.

## The GitHub loop

[workline-loop.yml](../defaults/ci/github/workline-loop.yml) holds the
beat on GitHub, whose own schedule runs late or not at all
([ADR-0069's amendment](adr/0069-one-wake-every-five-minutes-starts-what-is-due.md#amendment-2026-11-17-a-beat-every-minute-no-event-moves-the-line)).

- **One long job**: `workline tick --forge github --json` every beat,
  on the default branch fetched again; its clone and tick's answers in
  `.git/workline` kept between beats ([cost](#cost)).
- **A dry run**, the repository variable `WORKLINE_LOOP_DISPATCH` set
  to `false`: each job tick lists is logged as tick prints it, nothing
  starts; the run's closing notice counts them by name. A beat's log,
  tick's stderr first, indented, its quota line last:

  ```text
    workline: tick: 21 GitHub calls, 19 of them cost quota (2 answered 304 Not Modified)
    workline: tick: the job token's quota: 4120 of its 5000 core calls left (82%); the quota resets at 2026-11-30 15:00 UTC
  beat 12, 14:03:01 UTC: 2 due, a dry run
  would dispatch {"job":"reconcile","why":"no run in the last 15 min (gap 15)","key":"workline develop reconcile"}
  would dispatch {"job":"docs","why":"its time …","key":"workline gardening docs"}
  ```

- **The job token's quota** is said by tick each beat: the calls left
  of its limit, on the resource nearest spent, and the reset, by
  `rate_limit` at no cost; `unknown` when the forge says none or its
  read fails ([the hold](#the-hold)).
- **Dispatching**, the variable unset on a public repository, or `true`
  ([turn it on](#turn-dispatching-on)): each job listed is started with
  `gh workflow run`, nothing else; logged `dispatched {…}`.
  - **Its workflow**: `reconcile` in workline-develop.yml (`reconcile=true`);
    `backlog`, `nightly`, `docs` in workline-gardening.yml (`job=<job>`);
    `merge`, `sample` in their own; `seeds` in workline's test.yml (`job=seeds`).
  - **Once**: a job going is not listed; a key dispatched within a beat
    and a minute is held (`held {…}`), its run maybe not listed yet:
    `HOLD_SECONDS`, 240, never under the beat + 60 s. A handover keeps
    it: the loop passes its holds still going to its successor, the
    input `held`, and the successor's beats hold them
    ([#1798](https://github.com/JN0V/workline/issues/1798)).
  - **A failed dispatch** is said, tried again at the next beat listing
    it. **A job the loop does not know** is said, not started.
  - **A workflow not in the repository**: the job GitHub refuses for it
    is held until some 4 minutes after the loop's run ends, then tried
    once by the next loop. A workflow added meanwhile waits for that, up
    to six hours; a loop cancelled and started by hand holds nothing.
- **One at a time, alive**: one loop run survives, its successor
  dispatched before GitHub's 6 h ([restarts](#restarts)).
- **Its release**: v0.79.0 at least; an older one has no `tick`, and the
  loop says so and stops.
- **Its beat**: 180 s, or the variable `WORKLINE_LOOP_BEAT_SECONDS`.
  The job token's calls an hour are the whole repository's: 5,000
  measured on 2026-11-30, where GitHub documents 1,000 ([#2460](https://github.com/JN0V/workline/issues/2460));
  60 s only where a tick costs little quota ([cost](#cost)).
- **Tick failing 10 beats in a row**: the loop stops, says why, starts
  no successor; the next pull request's check or `workline:` label
  restarts it, its hourly schedule as a last resort ([restarts](#restarts)).
- **Its cost on a private repository**: about 1,440 runner minutes a
  day, so there, the variable unset, no loop job runs, and no pull
  request check restarts it.
  Public repositories are not billed.
- **workline's own workflows**: which the loop starts in place of their
  triggers ([own workflows](../CONTRIBUTING.md#worklines-own-workflows)).

### Restarts

A pull request's check (`workline loop, restarted`, a required check of
the template) dispatches the loop when no loop run is queued, in
progress, pending or waiting, the states its `alive` job reads; so
does a person's `workline:` label; the hourly schedule last: [it stays
alive](install/github.md#restarts).

- **A fork's pull request**: `workline`, `workline warn` and `workline
  bounds` (`pull_request_target`) compare the head's repository with
  this one, never the event's name: the job is skipped, no check
  restarts the loop. Safe: it checks out no code, holds `actions:
  write` alone, and the loop ends a run started while one goes.

### Turn dispatching on

On a public repository, nothing to do; on a private one,
`WORKLINE_LOOP_DISPATCH` set to `true`; `false` for a dry run:
[turn it on](install/github.md#turn-it-on).

## Cost

No agent, no model token. The tick's calls an hour stay under a quarter
of the job token's quota, hence a beat of 180 s: listings read again by
their `ETag`, a `304 Not Modified` costing nothing, and, with
`--issues`, an issue read again only when it moved, on GitHub as on
GitLab.
What the loop costs on GitHub: [what it costs](install/github.md#what-it-costs).
