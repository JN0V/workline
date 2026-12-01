<!-- workline
sources:
  - internal/forge/cond.go#ReadConditionally
  - internal/forge/cond.go#github.movedAt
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
- **Only what moved, with `--issues`**
  ([#2443](https://github.com/JN0V/workline/issues/2443)): each
  listing, the open issues and the open pull requests, is read once a
  beat. An open issue's comments and timeline, its blockers and
  sub-issues, read once, are kept in the clone's `.git/workline/etags.json` with the time the issues'
  listing said it last changed, and read again only when it moved, or
  an hour after they were read; its blockers and sub-issues also when
  the listing counts another number of them. The timelines of the issues that moved
  are read together, one GraphQL call a hundred issues.
  - **Measured on 61 open issues**: 68 calls the first beat, 6 a quiet
    beat, all answered 304; 12 a beat where 5 issues moved, 7 of them
    costing quota. A busy hour at 180 s: about 200 calls, under 240.
  - **GitHub only**: GitLab reads each issue's comments and timeline
    every beat.
