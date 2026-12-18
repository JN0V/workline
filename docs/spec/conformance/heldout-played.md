---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/eval_test.go#judgeMaterial, tests/evaluation/eval_test.go#mirrorWith, tests/evaluation/eval_test.go#heldOutClean, tests/evaluation/eval_test.go#notScored, tests/evaluation/eval_test.go#heldOutInputs, tests/evaluation/eval_test.go#heldOutVersion, tests/evaluation/eval_test.go#worklineVersion, .github/workflows/eval-replay.yml]
checked: 3283cecc2
---
# Held-out set — played

Part of [the held-out set](heldout.md).

## The scorer, checked

Before its scores count, the scorer is checked on the roles' real
outputs by hand: [the scorer, checked](heldout-scorer.md), with the
gate G1 and its last draw.

## Played

```sh
WORKLINE_EVAL=claude WORKLINE_JUDGE=claude:opus go test -count=3 -timeout 240m \
  -run '^TestHeldOut$/developer/' ./tests/evaluation/
```

- `-count=3` measures and compares; `-count=6` is for the V1 decision
  only ([ADR-0078's amendment of
  2026-12-06](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-06-three-runs-to-measure-six-to-decide)).

- `TestHeldOut` plays the roles on the set, as `TestReplay` does; its
  rows in `results.tsv` read `heldout` in the measure column, its
  judge's tokens in `judge tokens`, and the run each belongs to in
  `run`: `WORKLINE_EVAL_RUN` when set, else the process's start and id,
  with `.2`, `.3`… for each further pass of `-count` (counted per
  test: `TestHeldOut`'s passes apart from `TestReplay`'s). In CI it is
  the dispatch's run id and run number; a rerun of one case sets
  `WORKLINE_EVAL_RUN` to the run it completes, with `runs` 1 (the
  workflow refuses more: its jobs would share one id).
- A case `split` or `pending` is played and must reach its role, as
  any other; its act is logged (what it applied, its notes, the role's
  answer, its findings) and kept under `WORKLINE_EVAL_KEEP`, then the
  case is skipped with the reference's `by`: no check is asked, no row
  is written, so no score counts it. A case `out` is not played.
- A row names the last commit changing what plays or scores it
  (`heldOutVersion`: `heldOutInputs`, below), whose tree holds what
  played as `HEAD`'s does; not the last commit changing what is
  evaluated, which a replay row names and a commit to a skill or a
  grade alone leaves behind; `+changes` when the tree had changes in
  `heldOutInputs`. A commit of docs or rows alone leaves it as it was,
  so a dispatch it lands during stays one run; `eval-replay.yml` also
  resolves its ref once and checks out that commit in every job.
  `TestHeldOut` and `TestHeldOutScorer` refuse a tree with changes
  before any case plays, unless
  `WORKLINE_HELDOUT_LOCAL=1` says it is a local try: a setting, so its
  rows' fingerprint is never a measure's.
  - Checked (`heldOutInputs`, `git status`): what is evaluated (`cmd`,
    `internal`, `roles` but their READMEs and pages, `roles/*/docs`,
    `go.mod`,
    `tests/evaluation/cases`, `replay` and `*.go`,
    `tests/conformance/fixtures/repos`); what else the engine embeds or
    is built from (`skills`, `defaults`, `workline.go`, `go.sum`); and
    the set itself, `tests/evaluation/heldout`, its grades included.
  - Not checked: any other path, the docs, a role's pages and
    `results.tsv` among them, so rows appended or a page edited never
    refuse a run.
- A reviewer's run is judged on its status and findings; a tester's or
  a developer's on the branch it pushed, its diff from main, with the
  pull request it opened and the engine's record of the run: its
  status, findings and notes, such as each new test run red on the base.
- A tester's or developer's run naming a scenario "guarded by" a test
  gives the judge that test too: a guard exists before the change,
  which does not show it.
  - Read at the case's starting commit (`given.clone.head`), played
    and kept runs alike; a case on a fixture, at its played clone's
    head.
  - Taken: a Go test name (`TestX`, `pkg.TestX/sub/case`), or a path
    that commit holds. A test name not found is said; a commit not
    read is said so.
- A case whose run never reaches the role's agent fails, never scores 0:
  no call, or each failed with no token spent (its agent unavailable).
- A case plays in a sandbox outside every git repository: the role's
  working folder, `--repo`, temporary folder and git's search stop
  there; the caller's `GIT_*` settings stay out. HOME stays: the
  agent's login is what is evaluated.
- `TestHeldOutReachesItsRole`, with no agent, plays every case with its
  temporary folder inside the test's own checkout, and fails when a case
  left that checkout's branch, head, status or config changed.
- It runs only when `-run` names it.

With no agent, no token spent, `TestHeldOutReachesItsRole` plays every
case with an agent that fails at once: each must reach its role's call.

```sh
go test -count=1 -timeout 30m -run '^TestHeldOutReachesItsRole$' ./tests/evaluation/
```
