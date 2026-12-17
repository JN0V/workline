<!-- workline
sources:
  - internal/forge/retry.go#retry
  - internal/forge/retry.go#failure
  - internal/forge/retry.go#again
  - internal/forge/retry.go#RateWaitEnv
  - internal/forge/retry.go#ProjectEnv
  - internal/forge/retry.go#asked
  - internal/forge/retry.go#aside
  - internal/forge/cli.go#runAnswer
  - internal/forge/cli.go#asksHeads
  - internal/forge/cli.go#ghOnce
  - internal/forge/cli.go#ghFailure
  - internal/forge/cli.go#ghCall.err
  - internal/forge/cli.go#ghRead
  - internal/forge/budget.go#Budget.Low
  - internal/forge/budget.go#Budgeted
  - internal/forge/budget.go#github.Budget
  - internal/line/states/budget.go#BudgetWaitMax
  - internal/line/states/budget.go#waitBudget
checked: c46a93d6c
verified: agent:claude-code
judged-in-parts: eb16524
-->
# A GitHub call that fails for a moment

From [workline on GitHub Actions](../ci-github.md#what-the-jobs-may-do).

GitHub can answer a call with a 502, refuse it for its rate, or not
answer at all, for a moment. workline calls GitHub through `gh`, which
has no option to try a call again, nor a timeout
([#491](https://github.com/JN0V/workline/issues/491)). workline tries
such a call again before it calls the forge unreachable, by the same
rule as [on GitLab](../gitlab/calls.md):

- **A read** (a GET, a GraphQL query) is tried again when it gets no
  answer within 60 s, its connection drops or is refused, or GitHub
  answers a 5xx (but 501), a 429, or a 403 for its rate limit.
- **A write** (a POST, PATCH, PUT, DELETE, a GraphQL mutation) is tried
  again only when GitHub certainly did not take it: no connection could
  be made, or GitHub refused it for its rate.
- **A write answered late, or with a 5xx, is not sent again**: GitHub
  may have taken it, and sending it twice could post a comment twice.
  The failure says so: "a write: not sent again, GitHub may have taken
  it". Run it again later
  ([troubleshooting](../troubleshooting-limits.md)).
- **3 tries in all**, 2 s then 4 s apart. The wait GitHub asks is waited
  for instead, up to 60 s; a longer one is not, said:
  - its `Retry-After`;
  - for a rate limit spent, its `X-RateLimit-Reset`;
  - when it asks nothing, a minute, as
    [GitHub's docs](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)
    ask.
- **A run of the line** (`workline route issue`, `route reconcile`)
  waits longer for a rate limit spent, up to 5 minutes, its roles' calls
  too ([the API budget](#the-api-budget), [the line](../spec/routing.md#the-line-of-states)).
- **Never tried again**: a certificate refused, any other 4xx.
- **After the last try**, the failure says so: "(tried 3 times)".

How workline reads what `gh` gives:

- **The status and the wait asked**: `gh` is asked for each answer's
  headers (`--include`), taken out of what is read.
- **No answer**: `gh` prints each answer as it comes, a page's too; one
  that prints nothing for 60 s is stopped.
- **A host not reached**: `gh` does not tell a host that does not exist
  from a name not resolved for a moment. Nothing was sent: tried again.
- **Many pages**: a read that fails on one is read again from the first.
- **A 304 Not Modified** is no failure: the listing read
  conditionally uses its last answer
  ([the tick's cost](../tick.md#cost)).

## The API budget

A CI job's own token (`GITHUB_TOKEN`) has its calls an hour for the
whole repository; a busy hour of the line of states can spend them
([#804](https://github.com/JN0V/workline/issues/804)).

- **Documented**: GitHub documents
  [1,000 core REST calls an hour](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)
  for a repository's job token.
- **Observed here**: 5,000 core REST calls an hour, observed on this
  repository's job token on 2026-11-30, a develop run logging at 12:47
  UTC `API budget low: 378 of 5000 core calls left this hour, reset at
  13:03 UTC`. The line's sums take 5,000.
- **GraphQL points apart**: the GraphQL points are a pool of their own,
  counted separately from the core REST calls.
- **Your project's**: each project reads its own ceiling in the loop's
  beat line, the job token's quota tick says each beat:
  `workline: tick: the job token's quota: 4120 of its 5000 core calls
  left (82%); …` ([the GitHub loop](../tick.md#the-github-loop)).

- **Read first, at no cost**: a run of the line asks GitHub's
  `rate_limit`, which counts against no limit, before it reads an issue.
- **Under a tenth left**, of the REST calls or the GraphQL points, the
  reset within 5 minutes: the run waits for it, then goes on. Its
  summary and a warning (`api-budget-low`) say how much was left and
  how long it waited.
- **The reset further off: deferred.** The run reads and runs nothing,
  and ends with no failure. Its summary and a warning
  (`api-budget-deferred`) give the reset's time. The issue's step stays
  due: the hourly reconciler runs it after the reset.
- **Why 5 minutes**: a job that waits holds a runner. On a busy hour,
  twenty runs waiting would hold every runner a free plan gives, and
  the pull requests' tests would queue behind them.
- **Spent half-way**: a call refused for the rate waits for a reset
  within 5 minutes too, said in the job's log; a later one fails the
  step as the forge out of reach, and the reconciler runs it again
  ([no record kept](../spec/routing.md#once-a-state-the-record)).
- **The line's alone**: the project's tests, checks and agents run
  without this wait, so a test of the project never reads it
  ([#940](https://github.com/JN0V/workline/issues/940)), nor the line's
  other variables ([the list](../environment-roles.md#the-lines-own)).
- **GitLab** says its budget only in each answer's headers: a run there
  reads nothing first.

## Fewer calls on a busy hour

Every workflow of a repository shares its token's quota: the line spends
as few calls as the same work allows
([#2378](https://github.com/JN0V/workline/issues/2378)).

- **Read conditionally in CI**: a run of the line on a CI
  (`GITHUB_ACTIONS`, `GITLAB_CI` or `CI` set) reads its listings, the
  open issues and the workflow runs, conditionally, as
  [the tick](../tick.md#cost) does: a listing read again sends its last
  answer's ETag, and GitHub's 304 Not Modified costs no quota. The
  open pull requests too
  ([#2443](https://github.com/JN0V/workline/issues/2443)).
- **Kept within a job**: the answers live in the clone's
  `.git/workline/etags.json`, so a job's later steps read again what
  its earlier ones read at no cost. They are lost with the runner: no
  CI cache keeps them from one run to the next, since answers restored
  from a cache that other workflows can write could be forged.
- **No room read after a step**: the `apply` job reads no open issue
  again once its step is applied; the next reconcile sees the room it
  freed ([#2421](https://github.com/JN0V/workline/issues/2421)).
- **The room read, bounded**: where a CI job asks which issues waiting
  for room have it now (`--input reconcile=list --input room=true`, as
  GitLab's job does), it reads an issue's comments and
  timeline only while the state it would go to has room for those found
  due, one more read to say it waits, and while fewer than reconcile-max
  of those read would start (the one more, only said to wait, not
  counted), in the backlog's order: on 62 open issues, a few issues
  read, not all 62. The rest wait for the next
  event or the hourly reconciler.
- **Longest first among those read, the trade-off**: how long an issue
  waited is known only from its comments and timeline, the very calls
  the bound spares; the listing says no time. The room read starts the
  one waiting longest first among the issues it read, taken in the
  backlog's order; with more waiting than room, one that waited longer
  but sits later in that order is not read, and waits for the next
  event or the hourly reconciler, which reads every open issue and
  starts the one waiting longest first.
