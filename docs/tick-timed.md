---
sources:
  - internal/line/states/tick/tick.go#oneABeat
  - internal/line/states/routing/timed.go#TimedJobs
checked: e81df7b34
verified: agent:claude-code
---
# One timed job a beat

From [what the tick lists](tick.md#what-it-lists): a catch-up starts the
timed jobs one by one, not in one burst on the API quota
([#2459](https://github.com/JN0V/workline/issues/2459)).

- **One a tick**: of `nightly`, `docs`, `merge` and `sample`,
  at most one is listed, the first due in
  [the table's](tick.md#what-it-lists) order; each other one due is
  said on stderr: `docs: waits for a later beat`. The next beat lists
  the next one.
- **Not counted**: the reconcile, its issues' items with `--issues`,
  the backlog run, which an Urgent issue starts, and workline's
  `seeds`, which start no agent and cost none of the job token's calls:
  listed when due, whatever else is due or going.
- **The sample alone**: not listed while the nightly's, the docs' or
  the merge's run is going (`sample: waits for the nightly to end`),
  and none of those listed while the sample's is (`merge: waits for the
  sample to end`). A seeds run keeps nothing waiting, nor waits.
- **A failed run yields the beat**: a job whose last run since its time
  failed, the nightly, of which only a succeeded run counts, is listed
  only when no other timed job is due; else it is said
  (`nightly: its run "workline gardening nightly" at … failed; it
  yields the beat to docs, and waits for a later beat`). A nightly
  failing fast does not keep `merge`, the merge queue's hourly net,
  from its beat.
