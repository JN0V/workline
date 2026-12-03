---
sources:
  - cmd/workline/tick.go#tickCmd
  - internal/tick/tick.go#jobs
  - internal/tick/tick.go#Due
  - internal/tick/pin.go#pin
  - internal/forge/pin.go#Pinner
  - internal/routing/timed.go#TimedJobs
  - internal/routing/timed.go#checkTimed
  - internal/forge/runs.go#ErrNoRuns
  - internal/forge/runs.go#github.RunsGoing
  - internal/line/tick.go#BacklogDue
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

- **It decides, it starts nothing**: no agent, nothing written but
  [the pin](#the-pin). A workflow, a pipeline or a machine's timer
  starts what it lists.
- **Safe every minute**: the same state gives the same list. A job
  whose run is queued, waiting or running is not listed again.
- **Never a guess**: a read that fails lists no job that needs it, and
  says why on stderr. It exits 0 all the same.
- **On GitHub, a loop calls it**, a dry run by default: it logs what it
  would start; turned on, it starts exactly that
  ([the GitHub loop](#the-github-loop)).

## What it lists

| Job | Due when | Its run's name |
|---|---|---|
| `reconcile` | every tick; or its `at` or `gap`, when set | `workline develop reconcile` |
| `backlog` | Ready below its target and moved since the last backlog run ([#1549](https://github.com/JN0V/workline/issues/1549)); or an Urgent issue (`workline:priority/1`, or the name the product owner's `priority` setting reads) with no state or in `to-refine`, labelled since the last backlog run started, named in the reason; one whose labels are unread is said so ([#2322](https://github.com/JN0V/workline/issues/2322)) | `workline gardening backlog` |
| `nightly` | its `at` passed, no run since; not timed unless set | `workline gardening nightly` |
| `docs` | its `at` passed, no run since; `7 18 * * 0` shipped | `workline gardening docs` |
| `merge` | its `gap` passed since its last run; `60` shipped | `workline merge` |
| `sample` | its `at` passed, no run since; `43 5 * * 1` shipped | `workline sample` |
| `seeds` | its `at` passed, no run since; not timed unless set | `workline test seeds` |

- **A run's name is its key**: a run going under it keeps the job off
  the list; a run started under it since the job's time makes it done,
  whoever started it, green or not, but for the nightly and the
  backlog, where only a succeeded run counts. A run under another name
  is not seen.
- **Runs from before those names**: a `workline gardening` run counts
  as a backlog run, an old `workline develop heartbeat` as a reconcile
  ([#1761](https://github.com/JN0V/workline/issues/1761), [#2420](https://github.com/JN0V/workline/issues/2420)).
- **The nightly keeps the backlog**: a `workline gardening nightly` run
  or a `workline gardening docs and backlog` run (the template's full
  Sunday run, the product owner too) counts as a backlog run too, when
  it succeeded; a docs run alone does not
  ([#1765](https://github.com/JN0V/workline/issues/1765)). That full
  run counts as a docs run too.
- **Going**: a run requested, queued, waiting, pending or in progress,
  started in the last day; not one waiting longer on a person's approval.
- **One timed job a beat**, the sample alone: the others wait
  ([one timed job a beat](tick-timed.md)). A job [held](#the-hold) is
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
  backlog run and the merge, which merges what a person already
  accepted ([#2534](https://github.com/JN0V/workline/issues/2534)).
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
  said not read: only a reconcile with no time set is listed.

## The pin

Each beat, tick opens the pull request pinning the repository's own
workflows to workline's latest release, published on
[JN0V/workline](https://github.com/JN0V/workline/releases)
([#2528](https://github.com/JN0V/workline/issues/2528)).

- **When**: a workflow of its own (`.github/workflows/*.yml`,
  `.gitlab-ci.yml`) holds a `WORKLINE_VERSION` line older than the
  release; none, nothing opens. No list of repositories, no token to
  another: each repository's loop opens its own.
- **What it changes**: that line of each such workflow, nothing else,
  on the branch `workline-pin/<version>`, titled `ci: pin workline
  <version>`, the release notes in its body.
- **Its window**: from the release's archives built (release-please
  publishes it before GoReleaser uploads them,
  [#2152](https://github.com/JN0V/workline/issues/2152)) until 24 h
  after it was published; past it, no beat tries again.
- **Once a version**: a pin to that version ever opened, open, merged
  or closed by a person, opens no other.
- **Its merge is yours**: nothing labels it; your `workline:accepted`
  merges it once green. A release whose notes hold `BREAKING CHANGES`
  says so, those entries quoted as what to do.
- **Its token**: it writes `.github/workflows`, which GitHub's job
  token may not: tick pushes it and opens its pull request with the
  token in `WORKLINE_PIN_TOKEN`, a GitHub App's with `contents`,
  `pull-requests` and `workflows` write; its reads keep the forge's own
  token. [workline-loop.yml](../defaults/ci/github/workline-loop.yml)
  mints it from `WORKLINE_APP_ID` and `WORKLINE_APP_PRIVATE_KEY` every
  45 minutes. Unset or refused, it says why on stderr (`not read: pin:
  …`), and lists the jobs all the same.
- **GitHub only**: on GitLab and the other forges, tick says it opens
  no pin; move `WORKLINE_VERSION` by hand.

## The GitHub loop

[workline-loop.yml](../defaults/ci/github/workline-loop.yml) holds the
beat on GitHub, whose own schedule runs late or not at all
([ADR-0069's amendment](adr/0069-one-wake-every-five-minutes-starts-what-is-due.md#amendment-2026-11-17-a-beat-every-minute-no-event-moves-the-line)).

- **One long job**: `workline tick --forge github --json` every beat,
  on the default branch fetched again; its clone and tick's answers in
  `.git/workline` kept between beats ([cost](#cost)).
- **A dry run by default**: each job tick lists is logged as tick
  prints it, nothing starts; the run's closing notice counts them by
  name. A beat's log, tick's stderr first, indented, its quota line last:

  ```text
    workline: tick: 21 GitHub calls, 19 of them cost quota (2 answered 304 Not Modified)
    workline: tick: the job token's quota: 4120 of its 5000 core calls left (82%); the quota resets at 2026-11-30 15:00 UTC
  beat 12, 14:03:01 UTC: 2 due, a dry run
  would dispatch {"job":"reconcile","why":"every tick","key":"workline develop reconcile"}
  would dispatch {"job":"docs","why":"its time …","key":"workline gardening docs"}
  ```

- **The job token's quota** is said by tick each beat: the calls left
  of its limit, on the resource nearest spent, and the reset, by
  `rate_limit` at no cost; `unknown` when the forge says none or its
  read fails ([the hold](#the-hold)).
- **Dispatching**, the repository variable `WORKLINE_LOOP_DISPATCH` set
  to `true` ([turn it on](#turn-dispatching-on)): each job listed is
  started with `gh workflow run`, nothing else; logged `dispatched {…}`.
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
    it; **a job the loop does not know** is said, not started.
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
  day. Public repositories are not billed.
- **workline's own workflows**: which the loop starts in place of their
  triggers ([own workflows](github/own-workflows.md)).

### Restarts

A pull request's check (`workline loop, restarted`, a required check of
the template) dispatches the loop when no loop run is queued, in
progress, pending or waiting, the states its `alive` job reads
([#2453](https://github.com/JN0V/workline/issues/2453)); so does a
person's `workline:` label ([#2446](https://github.com/JN0V/workline/issues/2446));
the hourly schedule last: [the loop stays alive](github/loop-restarts.md).

- **A fork's pull request**: `workline`, `workline warn` and `workline
  bounds` (`pull_request_target`) compare the head's repository with
  this one, never the event's name: the job is skipped, no check
  restarts the loop. Safe: it checks out no code, holds `actions:
  write` alone, and the loop ends a run started while one goes.

### Turn dispatching on

A day of dry runs, the reconcile's `gap`, then `WORKLINE_LOOP_DISPATCH`
set to `true`: [turn dispatching on](github/loop-dispatch.md).

## Cost

No agent, no model token. The tick's calls an hour stay under a quarter
of the job token's quota
([ADR-0069 §3](adr/0069-one-wake-every-five-minutes-starts-what-is-due.md#3-api-cost)),
hence a beat of 180 s: listings read again by their `ETag`, a `304 Not
Modified` costing nothing, and, with `--issues`, an issue read again
only when it moved ([#2443](https://github.com/JN0V/workline/issues/2443)),
on GitHub as on GitLab ([#2581](https://github.com/JN0V/workline/issues/2581)).
What a beat reads, and its measures: [the tick's cost](github/tick-cost.md).
