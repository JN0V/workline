<!-- workline
sources:
  - internal/forge/cond.go#ReadIncrementally
  - internal/forge/cond.go#github.movedAt
  - internal/forge/cond.go#keptFor
  - internal/forge/cond.go#pullsMovedAt
  - internal/forge/github.go#github.LabelEvents
  - internal/forge/hold.go#github.Tip
  - internal/forge/cond.go#keptTip
  - internal/forge/runs.go#github.RunsGoing
  - cmd/workline/tick.go#tickCmd
checked: e81df7b34
verified: agent:claude-code
-->
# The tick's cost

From [the tick](../tick.md#cost): what a beat reads on GitHub, and what
it costs of the job token's quota.

- **The beat's budget**: the tick's calls an hour stay under a quarter
  of the job token's 1,000 GitHub documents, 5,000 measured ([ADR-0069 §3](../adr/0069-one-wake-every-five-minutes-starts-what-is-due.md#3-api-cost)).
  - **A quiet trial copy**: 5 calls of quota its first beat, then 0 to
    2 a beat, the others answered 304
    ([#1764](https://github.com/JN0V/workline/pull/1764),
    [#1783](https://github.com/JN0V/workline/pull/1783)); 60 s holds.
  - **A busy repository**: about 10 calls of quota a beat, even read
    conditionally: 600 an hour at 60 s, 200 at 180 s. Hence 180 s.
  - **A dispatch** is 1 call more.
- **GitHub reads, each tick**: the job token's quota (`rate_limit`, free:
  [the hold](../tick.md#the-hold)), the runs going (1 call: the last day's
  runs, every workflow, while fewer than 100), each timed job's
  workflow back to its time, and, for the backlog, the issues and the
  label events of those in Ready or past it. With Ready at its limit,
  also what the gate into Ready reads to count it: the tester's open
  Drafts, the open pull requests, and each claim's comments and who
  edited them ([#2708](https://github.com/JN0V/workline/issues/2708)).
- **Conditional reads**: each listing read again sends its last answer's
  `ETag`; GitHub's `304 Not Modified` costs no quota
  ([#1762](https://github.com/JN0V/workline/issues/1762)).
  - Said on stderr: `workline: tick: 5 GitHub calls, 0 of them cost
    quota (5 answered 304 Not Modified)`.
  - Then the quota, from the tick's one `rate_limit` reading:
    `workline: tick: the job token's quota: 4120 of its 5000 core calls
    left (82%); the quota resets at 2026-11-30 15:00 UTC`
    ([#2611](https://github.com/JN0V/workline/issues/2611)).

## Only what moved, with `--issues`

From [#2443](https://github.com/JN0V/workline/issues/2443): the open
issues' and open pull requests' listings are read once a beat. An open
issue's comments, timeline, blockers and sub-issues, once read, are
kept in the clone's `.git/workline/etags.json` with the time the
issues' listing said it last changed, and read again only when it
moved; its blockers and sub-issues also when the listing counts another
number of them. The moved issues' timelines are read together, one
GraphQL call a hundred issues.

- **A new runner's first beat** keeps nothing yet: it reads every open
  issue, 68 calls on 61 open issues, each costing quota.
- **The hourly refresh**: a kept read is read again, moved or not, an
  hour after it was read, plus a share of half an hour by the issue
  number's last digit: a pull request naming an issue, or an edited
  comment, may leave its last-changed time as it was. So a first beat's
  reads come back a tenth a beat, not all at once: about 6 issues a
  beat, their comments answered 304, their timelines in one GraphQL
  call, 1 call of quota.
- **Measured on 61 open issues**: 6 calls a quiet beat, all answered
  304; 13 a beat of the hourly refresh, 1 costing quota; 12 a beat where
  5 issues moved, 7 costing quota. A busy hour at 180 s: about 200
  calls, under 240.
- **GitLab too** ([#2581](https://github.com/JN0V/workline/issues/2581)):
  an open issue's notes and label events, its comments and timeline, are
  kept with the `updated_at` the issues' listing gives, and read again
  only when it moved, or by the same hourly refresh. A quiet beat reads
  the issues' listing and none of their notes or label events. GitLab's
  listings are not read by their `ETag`, nor its timelines together: an
  issue that moved costs its two listings, its notes read once for its
  comments and its timeline. Its label events are read through the
  timeline's listing kept. A merge request's notes are not kept: read
  each time asked.

## Ready at its limit

The gate into Ready and the backlog's trigger count Ready the same way
([#2708](https://github.com/JN0V/workline/issues/2708)): at its limit,
the tick reads what the gate reads.

- **Kept as an issue's comments are**: its label events, by the
  issues' listing; a pull request's comments and who edited them, by
  the pull requests' listing.
- **A pull request waiting only for a person's yes**: the gate reads its
  tip's checks, one GraphQL call. Kept by the head commit the pull
  requests' listing says, once every suite is completed and no check
  pending; read again after a push, while a suite runs, and an hour
  after it was read. So a check run again on the same commit is seen
  within the hour, either way: a red tip run green again holds the
  files up to an hour more, a green one run red frees them as long.
  Ten such pull requests: about 10 calls an hour, where reading them
  each beat cost 200. Not in the measure below: the copy had none.
- **Measured with Ready at its limit**, on a copy of a C++ library's
  repository (5 issues in Ready, every one waiting on a claim; 7 claims
  holding files), a beat at 180 s:

  | Kept | First beat | Each beat after |
  |---|---|---|
  | Before the gate's count, Ready counted by its label | 7 | 0 |
  | The gate's count, nothing more kept | 44 | 32: 640 an hour |
  | The gate's count, label events and pull requests' comments kept | 44 | 2: 40 an hour |

  The 2 left: the open pull requests' list by branch, and the token's
  own login, neither read by its `ETag`. The hourly refresh adds the
  first beat's reads back, a tenth a beat: about 30 an hour more.
  Below the limit, the same copy: 16 a beat before (the label events,
  each beat), 0 now.
