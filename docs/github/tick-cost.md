<!-- workline
sources:
  - internal/forge/cond.go#ReadIncrementally
  - internal/forge/cond.go#github.movedAt
  - internal/forge/cond.go#keptFor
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
  workflow back to its time, and, for the backlog, the issues.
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
  comments and its timeline.
