---
sources: [tests/evaluation/heldout_test.go#TestHeldOutScorer, tests/evaluation/heldout_test.go#TestHeldOutScorerReplay, tests/evaluation/heldout_test.go#readKept, tests/evaluation/eval_test.go#reviewSaid, tests/evaluation/eval_test.go#resultRow, internal/runner/judge/judge.go#VerdictLine]
checked: 8cd6487ec
---
# The held-out scorer, checked

The scorer judges the [held-out set](heldout.md)'s runs; this page says
how it is checked before its scores count.

The scorer is the evaluation's judge (`WORKLINE_JUDGE`), another model
than the role's own where it can be. Before its scores count, it is
checked on the roles' real outputs:

```sh
WORKLINE_EVAL=claude WORKLINE_JUDGE=claude:opus WORKLINE_HELDOUT_TOKENS=600000 \
  go test -count=1 -run 'TestHeldOutScorer/reviewer/' ./tests/evaluation/
```

- Each case: the judge's questions on `output`; a no is a send-back. A `split`, `pending` or `out` case is skipped.
- The judge ends its answer with `VERDICT: yes` or `VERDICT: no`; that
  line is read, never the note's first word, and an answer without it
  leaves the case not scored.
- It prints where the scorer and the reference agree, and the judge's tokens.
- Each case appends a row to `results.tsv`, case `scorer/<case>`,
  apart from the role's runs: `1/1` where the scorer agrees, `0/1`
  where not, empty when not scored; the judge's tokens in `judge tokens`.
- `WORKLINE_HELDOUT_TOKENS`, when set, stops asking past that many tokens.
- The gate (G1) asks 18 of 20 or more in agreement.

On played runs, kept with `WORKLINE_EVAL_KEEP`, the judge is asked
again with today's material and points, no role re-run:

```sh
WORKLINE_JUDGE=claude:opus WORKLINE_HELDOUT_REPLAY=<kept folder> \
  WORKLINE_HELDOUT_POINTS=missing-anchor,tests-or-why \
  go test -count=1 -run 'TestHeldOutScorerReplay' ./tests/evaluation/
```

- Each kept run of a held-out case: each point asked, or only the tags
  `WORKLINE_HELDOUT_POINTS` names.
- The verdicts go to `rejudged.tsv` in the kept folder: case, run,
  point, yes or no, the judge's reason, its tokens.
- A product owner's run kept with no `forge.json` is skipped: the
  issues it left are not there.
- A tester's or developer's run whose change was not kept is not
  asked, its line `not asked: change not kept`: it opened a pull
  request, or is a developer's, and its `change.diff` holds no branch
  pushed (kept before `keepRun` kept them). The judge would refuse a
  change it cannot see.
- A finding kept with no level, that its run's verdict does not hold,
  reads as of a level unknown, never as blocking.
- `WORKLINE_HELDOUT_TOKENS`, when set, stops asking past that many
  tokens; `rejudged.tsv` is written only when a point was judged.

## The last draw (the owner, 2026-12-07)

G1 ([ADR-0078, phase 1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-1-the-instrument))
was not passed: 17 of 20 on a fresh draw. Its ambiguous points were
fixed; one last draw decides, its rule written before it:

- **The draw**: 20 points, a new seed, none drawn before (nor split
  from one drawn); two blind readers each give their verdict by hand.
- **Borderline first**: a point either reader flags borderline goes to
  the owner, who rules on it before the judge's verdicts are opened.
- **Passed** at 18 of 20 or more, the judge against the hand.
- **Failed**: the points are not rewritten again. The pooled agreement
  over the draws is recorded as the scorer's known error, and the gate
  is amended by a dated owner decision.

The outcome:

- **Failed**: the judge agreed with the hand on 16 of 20 points.
- **The gate amended** by the owner on 2026-12-07
  ([ADR-0078's amendment](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-07-g1-passes-on-the-scorers-known-error)):
  the scorer counts as checked on the points no blind reader flags; its
  known error, about ±1 point of 10, goes with each held-out score.
- **The six borderline points** the owner ruled on are written into
  their points in `tests/evaluation/heldout/reference.yaml`.
