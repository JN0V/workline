---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/heldout/reference.yaml, tests/evaluation/eval_test.go#scoreRun, tests/evaluation/summary/heldout.go, tests/evaluation/fingerprint/fingerprint.go, tests/evaluation/fingerprint/apart_test.go#roundApart, tests/evaluation/summary/before.go, .github/workflows/eval-replay.yml]
checked: 3283cecc2
---
# Held-out set — the score

Part of [the held-out set](heldout.md).

## The score

A role's held-out score, out of 10 (the owner, 2026-12-07;
[ADR-0078's amendment](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-07-80-of-points-is-a-mean-over-cases)):

- **A case weighs 1**; its points share that weight equally.
- **A run's score**: the mean, over the cases it scored, of (points
  got in the case / points of the case) × 10.
- **A role's score**: the mean of its runs' scores, with their standard
  deviation, sample and population.
- **Runs are told apart by the `run` column**, never by order: rows
  of many jobs interleave, and a run may lack a case. In a run, a
  case's last row counts, scored or not: a rerun naming its run
  replaces that case's row there and makes no run of its own; an
  unscored rerun leaves the case unscored in that run. A rerun
  completes its run only on the same workline commit (the last one
  changing what plays or scores a case, which a commit of docs alone
  does not move) and agent: another lands on another line.
- **A run with no case scored** counts as no run, never as 0: the
  summary names it apart, and gives no score when no run is left.
- **Its known error**: each held-out score is reported with the
  scorer's known error, about ±1 point
  ([ADR-0078's amendment of the same day](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-07-g1-passes-on-the-scorers-known-error)).
- **A decision on less than 1 point** (an arm against its baseline, or
  the 7 at G2): the points where the two sides differ are read blind by
  hand, and the borderline ones ruled by the owner, before deciding.
  A ruling is written into its point and the case's `by`
  ([the reference](heldout-case.md#the-reference-apart)). The case
  stays held out: a ruling tunes no role. A point reworded moves the
  case's fingerprint, so the role's next measure plays the case again.
  The ruling's pull request judges the kept runs again on it
  (`TestHeldOutScorerReplay`) and quotes the result.
- **Rows with no run id** (written before the column): the mean over
  cases of each case's mean share, with no per-run score nor spread.
- `go run ./tests/evaluation/summary` prints it from `results.tsv`'s
  held-out rows, per arm as dispatched: role, workline commit and the
  `agent` column. The models and judge a row names are those that
  answered, from case to case, and split no score. The scorer's rows
  (`scorer/<case>`) are no role's run and are left out. Each score
  prints with its known error, `±1`.
- **Without the cases apart**: an arm that played a case marked
  `act-not-fault` gets a second line, `<role> without <n>
  act-not-fault`, its score over the other cases. The marks are read
  from `heldout/reference.yaml` beside the results file, else the
  repository's.

## A measure reused

A role's change is compared against `main`'s last measure; `main` is
not measured again while nothing its score depends on changed (the
owner, 2026-12-10).

- **Recorded**: each `TestHeldOut` row of `results.tsv` holds, in
  `fingerprint`, what its score depends on, five parts of 8 hex:
  - `role`: the role's files the `workline` binary is built from, its
    Go and what it embeds (`role.yaml`, prompts, criteria); not its
    README, docs nor tests, which no run reads;
  - `engine`: the binary's other files, as `go list` names them, with
    `go.mod` and `go.sum`; another measured role's files are left out
    but its `role.yaml`, which the developer's proof reads, and, for
    the tester, the product owner's code, which applies its
    `verification`. `TestMeasuredRolesApart` and
    `TestTesterRunsTheActs` hold that cut;
  - `harness`: `tests/evaluation/*.go`, which builds, plays and judges
    the case, the judge's prompt included; but `round_test.go`, the
    Round L scorer, which reads no held-out case
    ([the V1 rounds' tooling](../../research/rounds-v1-tooling.md)).
    `TestRoundToolingApart` holds that cut: no `init`, `TestMain`,
    package variable nor method on a harness type there, none of its
    names used by another harness file;
  - `case`: its file, and its reference's `verdict` and `grade`; not
    `by`, `said` nor `act-not-fault`, which no scorer reads;
  - `settings`: every `WORKLINE_*` variable the measure sets, which the
    harness reads or passes to the engine (the agent, the judge, an
    arm's settings, an engine setting such as `WORKLINE_AI_WAITS`);
    not where its rows and kept files go nor its run's name. With a
    `claude` agent or judge, the version of the `claude` CLI that
    played it, as `claude --version` says.
- **The CLI, pinned**: `eval-replay.yml` installs
  `@anthropic-ai/claude-code` at its `cli` input's version, a fixed
  default, and `before` reads that default (`-cli` gives another). A
  new CLI is a pull request moving the default; `main`'s next measure
  follows it. A dispatch naming another version measures an arm.
- **Not in it**: the model a name answers with (`claude:opus` after a
  release); the `models` and `judge` columns say it, and `before`
  checks them, below.
- **Kept**: a run's rows reach `results.tsv` by a pull request, the
  `eval-replay-rows` artifact appended, `main`'s and an arm's alike.
  The file is append-only.
- **Before measuring `main`**, on its checkout:

  ```sh
  go run ./tests/evaluation/summary before developer   # -eval claude -judge claude:opus, by default
  ```

  - the cases scored, `send-back` or `accept`: a `split`, `pending` or
    `out` case has no row to reuse nor to measure;
  - per case: the runs recorded with its fingerprint and their mean,
    or the parts that moved since its last row;
  - runs of one fingerprint pool, whatever dispatch made them; in a
    run, a case's last row counts;
  - the models the reused rows name, the judge's included, are said;
    one model at two releases (`claude-opus-5-5`, `claude-opus-5-6`)
    is not pooled: in a case's rows, that case is measured again;
    across cases, no case is reused. A run that asked fewer models (no
    verifier) pools;
  - every case at 3 runs or more: the role's score, reused, no
    measure; else the cases to measure, as a `run` pattern for
    `eval-replay.yml`, with the runs each lacks;
  - `-rows base.tsv` writes the rows reused, the baseline for
    `summary compare`; `-set KEY=VALUE` gives an arm's settings.
- **Rows written before the column** have no fingerprint and are never
  reused. Rows written before the CLI was pinned (2026-12-11) name no
  CLI: they match no checkout that pins one; `-cli none` reads them
  at their own commits.
- **The re-seal of 2026-12-16**
  ([#3004](https://github.com/JN0V/workline/pull/3004)) changed the
  seal and the refusal in `tests/evaluation/*.go`: the harness part
  moved, so no held-out row recorded before it is reused. Each role's
  next measure plays every case again, 3 runs each; at its base no case
  had 3 runs to reuse either.
