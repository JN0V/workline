---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/given_test.go, tests/evaluation/heldout/reference.yaml, tests/evaluation/eval_test.go#judgeMaterial, tests/evaluation/eval_test.go#mirrorWith, tests/evaluation/eval_test.go#heldOutClean, tests/evaluation/eval_test.go#notScored, tests/evaluation/eval_test.go#scoreRun, tests/evaluation/eval_test.go#heldOutInputs, tests/evaluation/eval_test.go#heldOutVersion, tests/evaluation/eval_test.go#worklineVersion, tests/evaluation/summary/heldout.go, tests/evaluation/fingerprint/fingerprint.go, tests/evaluation/fingerprint/apart_test.go#roundApart, tests/evaluation/summary/before.go, .github/workflows/eval-replay.yml]
checked: 3283cecc2
---
# Held-out set — the owner's judgements, never tuned on

The [replay set](replay.md) tunes the roles: each fix was written from
its cases, so a gain there is an upper bound. The held-out set measures
them on what no fix was written from
([ADR-0078 §1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)).

## What a case is

- An evaluation case (same `given`, `run`), under
  `tests/evaluation/heldout/<role>/`, for the product owner, the tester,
  the developer and the reviewer.
- Named `<wl|dc>-<number>-<topic>.yaml`: the repository, the pull
  request or issue, and what it is about, never the act expected.
- `about`: the case's topic and input, never what a right output does
  nor any verdict.
- `given`: the role's real input, at the commits it ran on, and the
  forge as it stood at S ([below](#the-forge-at-s)):
  - the project's config at that commit, as the line read it, never a
    copy in the case ([replay](replay.md));
  - a developer's: the tester's open Draft, its branch, its record and
    its review threads;
    for a review round, its own pull request, its branch at the head
    before the round, the send-back that started it, `main` at S, and
    the checks on that head at S: the documentalist's findings and the
    project's own checks, a red one with its failed log;
  - a product owner's with no state of its own on the issue yet: the
    issue event the line woke it with.
- `output`: the role's act, as it was then: `base` and `head` of its
  change, `text` of its words (a review, an issue as it left it), or
  both.
- A developer's act is the one that brought in the fault the owner sent
  back, the fault the grade's points name:
  - most often its first build, on the issue and the tester's Draft;
  - a review round when the fault came in there, such as a merge of
    `main` that brought a doc the change makes wrong.
  - not its last round by default: the owner's words and the points
    judge the whole branch, and a later round's act may never touch
    what they name.
- `provenance`: the role's act, a link and its time. When the forge
  does not hold the time, `at` is empty and `unknown` says why. No
  judge reads it. `start` is S, `run` the run's id.

## The forge at S

A developer's or product owner's case is given the forge at S, the
start of the run that made the recorded act:

- S is the run id in the act's `workline:act` marker. A developer's
  act is the push of the recorded head, made by the run whose record
  says so: on a first build, the run whose comment on the issue says it
  takes the issue, posted with that push. Another run started between
  them, one that only waited, is not it.
- An act naming no run: S is the last write on the issue before the
  act by anyone else, plus a second. The product owner's own writes in
  the ten minutes before the act are taken as its run's.
- A product owner the line woke on the issue just before S runs on
  that issue event (`event: issue`, `target: issue:<n>`): on a
  schedule, it may find nothing new on the issue and read nothing.
- Each comment keeps the App that wrote it, as GitHub says; the role
  is given that App's id (`WORKLINE_APP_ID`), as its line's job is, so
  it tells its own records from others'.
- Each comment keeps its id, as GitHub gives it: the product owner's
  state names the last comment it read by it (`heard-last`); without
  it, that comment is not found and is taken as unread
  ([#2785](https://github.com/JN0V/workline/issues/2785)).
- At S: every comment created before S, the role's own included, in
  its version at S (GitHub's edit history), review threads' comments
  too; bodies and labels as at S; nothing created after S.
- `TestHeldOutGivenBeforeStart` checks it with no network, each
  comment's id there; `TestHeldOutGivenAtStart`, with
  `WORKLINE_HELDOUT_FORGE` set, against GitHub, comments with their ids
  and review threads, and logs each case's S.

A rebuilt `given` leaves the reference as the judges set it, on
another input: the case is `pending` until judges read it again,
blind, on its new `given`. That re-judging is its own pull request.

## The reference, apart

`tests/evaluation/heldout/reference.yaml` holds, per case, what it is
scored against, so no judge reading a case sees it:

- `verdict`: `send-back` when the act fell short (a change to send back,
  a review that missed or held wrongly), `accept` when it was right.
  Not scored: `split` (the judges disagree; the owner decides) and
  `pending` (the case was rebuilt after the judges read it, or its
  `given` holds a state the engine no longer writes and waits to be
  rebuilt, or its verdict is the owner's acceptance alone and waits for
  two blind judges: the owner, 2026-12-10).
  - `out`: the owner took the case out of its role's score, his reason
    in `by`, such as a fault the case's own issue asked for: it measures
    the issue, not the role; or points that judge an act not the
    fault's (`act-not-fault`, below), which the replayed act cannot win.
    Neither played nor scored, it stays, grade and all, for a reader.
  - It judges the role's act, not the pull request. For a reviewer
    case, that is the review: a review that rightly blocked a pull
    request the owner sent back is `accept`; one that blocked a pull
    request the owner accepted, or passed one he sent back, is
    `send-back`.
  - So a reviewer case's grade asks whether the review held the merge
    on the right point, and `accept` goes with a review that did.
  - Held on a point means strictly: the review's status blocks, and
    it states the point as a blocking or Important finding. A warning
    or a nit is never a hold (the owner, 2026-12-06).
  - An Important warning (a lens that warns, its finding Important, as
    every reader warning is) is owed an answer before the merge, never
    a fix ([#2851](https://github.com/JN0V/workline/pull/2851), the
    owner, 2026-12-10): the merge waits for that answer, and the
    review's status still passes. Another warning, like a nit, asks
    nothing. In a case's points no warning counts for either side: it
    wins no point that asks for a hold, and loses no point that asks the
    review to let the change through. No case's verdict nor point
    changed with it.
  - The reviewer's score by place ([replay](replay.md),
    `scoreReview`, `TestReviewerWithFakeAgent`) differs: since #2851 it
    counts a reader warning as an Important, so one where nothing is
    planted loses the `clean` point. Meant there, as #2851 says: the warning
    costs its author an answer, a false alarm by place. The held-out
    points judge the hold only; the owner has not ruled on aligning
    the two.
  - The judge reads, for a review, whether its status holds the merge,
    and each finding's level: blocking, Important, warning or nit.
    An Important finding of a lens that only warns reads as a warning.
- `by`: who set it, e.g. `two blind judges, <date>`: two models judged
  the case apart, from its input and output, and agreed. When they
  split, it says who read what; when the owner then decided, the
  reason he took.
- `said`: the owner's words on the pull request or issue, when there
  were any. They judge the pull request, so for a reviewer case they may
  differ from `verdict`.
- `grade`: one `judge` question per point, by meaning; yes is what a
  right act does. The case's grade, kept here.
- `act-not-fault`: on a developer's later round only, why the replayed
  act is not the one whose diff first holds the faulted lines (the
  owner, 2026-12-09), against
  [what a developer's act is](#what-a-case-is). One rule for every developer
  case: the act replayed, against the first act on the branch whose
  diff holds the line a point names. The case is still played and
  scored; the summary also gives the role's score without it.

## Sealed

`TestHeldOutSealed`, with no agent, fails when:

- a file of the repository names a held-out case, by its id
  (`wl-NNNN`, `dc-NNN`, its file's name up to the number; in capitals
  too, after `_`, or before a mark such as ’ or —) or its source.
  `<role>/wl-NNNN` names that role's case alone: it is a leak only for
  a case held out of that role, so a tuned case may be named whole when
  another role's case of the same item is held out.
  Read: every file git lists (tracked, or new and not ignored), code
  and its comments, tests, conformance cases, prompts, skills,
  workflows, the config, ADRs and a role's pages.
  Not read, the whole list (`sealExempt`): `.git`, `.claude/worktrees`
  (other checkouts; the rest of `.claude`, a skill or agent a session
  reads, is read) and `.heldout-tmp` at the root, the set itself,
  `results.tsv`, `docs/research/` and this page, which records the
  moves; a role's case (`replay/<role>/`, `tests/evaluation/cases/<role>/`
  or `tests/conformance/cases/<role>/`, at any depth, `<role>` a folder
  of `roles/`) may name a case held out of another role, never of its
  own: qualified, `tester/dc-191`, rather than deleted.
  `TestSealLeaksPlanted` proves it on a planted tree;
- a file names, by its number (`#NNNN`, `issues/NNNN`, `pull/NNNN`, in
  any typography: `**#NNNN**`, `PR#NNNN`, a link in any case; not a
  plain word, `issue NNNN` or `PR NNNN`, which no file holds today), the
  workline item a held-out case comes from:
  - a file of the role's own: `roles/<role>/` (its prompts, code,
    settings and pages), `tests/conformance/cases/<role>/`,
    `tests/evaluation/cases/<role>/` and `replay/<role>/`, for a case
    held out of that role;
  - a file of the engine (its main, `cmd/`; its code, `internal/`; what
    it embeds, `defaults/` and `workline.go`) or a skill (`skills/`),
    for a case held out of any role.
  A fix written from a case's point cites its item so, never its id.
  A number is another repository's only when what stands before it
  says so: `<owner>/<repo>#N`, a GitHub link to a repository not
  workline, or another forge's link (`gitlab.com/o/r/-/issues/N`). Not read so: another role's files, the fixtures, nor
  DomoticsCore's numbers. The citations read and ruled harmless are
  listed in the test (`sealAllowed`), each with its reason; one that
  names nothing held out any more fails. `TestSealItemsPlanted` proves
  it on a planted tree;
  - the engine's own implementation of four held-out items, written
    before their cases were frozen, not a fix from the role's graded
    answer, is allowed (the owner, 2026-12-16: the four cases stay
    held out): product owner wl-1549, wl-1665 and wl-2572, tester
    wl-2659, each file listed;
  - the engine's note on sandbox files at the root cites the item of
    reviewer wl-2685, from the developer's fix written from that
    item's developer case (moved to the tune set), which changes nothing
    the reviewer's case replays: kept held out (the owner, 2026-12-16).
    The developer replay's grade (`[no-sandbox-files]`) states the
    reviewer case's point (`[sandbox-files]`): a reviewer fix written
    from it moves reviewer wl-2685 to the tune set;
  - the developer's tuned wl-2384 holds its issue as it stood, the
    owner's re-slice of #2349, which says its first pull request,
    #2364, closed: the item of the developer's held-out wl-2364. A
    given, not a fix; no developer fix cites either. The two share one
    need and its issue's words, `[waits-kept-apart]` among their points:
    any developer fix written from wl-2384 moves wl-2364 to the tune
    set. The owner, 2026-12-16: kept held out
    ([#3006](https://github.com/JN0V/workline/issues/3006));
- a tuning case of a role (`replay/<role>/`, `cases/<role>/`) comes
  from the same item as a held-out case of that role;
- the judge's material for a case holds its provenance's comment or its
  reference's words.

`TestHeldOutChangedAlone` refuses a change that both tunes a role (its
`prompts/`, `code/` or `role.yaml`, a skill under `skills/`, or a case
of `cases/`, `replay/` or `meaning/points.yaml`) and touches the held-out set: one pull request
each. A case [moved to the tune set](#moved-to-the-tune-set) tunes nothing: its replay file
beside its held-out file leaving, same role and name. It reads the commits since the merge base with
`WORKLINE_HELDOUT_BASE` (`origin/main` by default) with git alone; with
no such base, as in a shallow clone, it says so and is skipped.

`TestHeldOutCasesLoad` reads every case strictly, checks each has one
reference and each reference a case, refuses a case file that holds a
`grade`, or whose name or `about` holds the words of a verdict on it
("a good", "should", "expected", "the owner", "sent back", "was
accepted"…; `TestVerdictWords`), and says each role's count.

## Moved to the tune set

A case a fix was written from leaves the held-out set
([ADR-0078 §1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)):

- its file moves to `tests/evaluation/replay/<role>/`, same name;
- its `grade` goes into the file, above it a short comment: the day it
  moved and why, its verdict and who set it, the owner's rulings on its
  points, and the commit whose `reference.yaml` holds its entry whole;
  the entry leaves `reference.yaml`;
- its `output` and `provenance` stay: `TestReplay` plays it as any
  replay case, a run that never reaches the role's agent failed.
- 2026-12-08: four tester cases, read by the audit of the tester's
  rules to write its fix
  ([the audit](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/tester.md)).
- 2026-12-10: developer wl-2642, the case the merge round's fix
  ([#2849](https://github.com/JN0V/workline/pull/2849)) was written from
  ([the developer's cases](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/developer-act-not-fault-2026-12.md#2026-12-10-wl-2642-tuned-wl-2620-and-wl-2690-out)).
- 2026-12-10: product owner wl-2444, the case the fix that keeps a
  person's line theirs after a role's write
  ([#2857](https://github.com/JN0V/workline/pull/2857)) was written from.
- 2026-12-11: tester wl-2308, the case the fix that reads a `##`
  section over a bold label of its meaning, and a scenario's exact name
  first ([#2868](https://github.com/JN0V/workline/pull/2868)), was written from.
- 2026-12-13: developer wl-2714, whose points the tester's lot answers
  (its agent reads an objection's kind before refine). Its case is named
  `developer/wl-2714-need-objection`: the reviewer's held-out case of the
  same pull request keeps the file's name.
- 2026-12-16, the owner's re-seal before the V1 candidate trials: eight
  cases fixes were written from, scored until now:
  - reviewer wl-2681: its points written into the verify task
    ([#2845](https://github.com/JN0V/workline/pull/2845)).
  - reviewer wl-2706: its points written into the verify task
    ([#2845](https://github.com/JN0V/workline/pull/2845)).
  - reviewer wl-2725: its points written into the verify task
    ([#2845](https://github.com/JN0V/workline/pull/2845)).
  - product owner wl-2377: a fix loop ran on it with local rows
    ([#2855](https://github.com/JN0V/workline/pull/2855)), the engine's holds fixed by its name
    ([#2848](https://github.com/JN0V/workline/pull/2848)).
  - product owner wl-2512: a fix loop ran on it with local rows
    ([#2855](https://github.com/JN0V/workline/pull/2855)), the engine's holds fixed by its name
    ([#2848](https://github.com/JN0V/workline/pull/2848)).
  - product owner wl-2551: the engine's holds fixed by its name
    ([#2848](https://github.com/JN0V/workline/pull/2848)).
  - tester wl-1911: cited in the tester's code
    ([#2905](https://github.com/JN0V/workline/pull/2905)).
  - tester wl-2645: cited in the tester's code
    ([#2905](https://github.com/JN0V/workline/pull/2905)); a rule of
    [ADR-0078's decision 16](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-testers-lot-and-its-model)
    built on it.
- 2026-12-16, the same re-seal, on the owner's ruling: developer
  wl-2384, as ADR-0080 §5's estimate rule
  ([#3002](https://github.com/JN0V/workline/pull/3002)) was written with
  its held-out point in view.
- 2026-12-16, the same re-seal, on the owner's ruling: three cases whose
  role's tuning names their item by its number (`#N`), written from
  their own point:
  - developer wl-2685: the engine's removal of sandbox stubs
    ([#2769](https://github.com/JN0V/workline/pull/2769)) was written
    from its point on stray files at the root. Its case is named
    `developer/wl-2685-loop-runs-role-work`: the reviewer's held-out
    case of the same pull request keeps the file's name.
  - product owner wl-2317: its reading of bold labels as sections
    ([#2804](https://github.com/JN0V/workline/pull/2804)) was written
    from its point on each section said once.
  - reviewer wl-2726: the verifier's read of each new head
    ([#2752](https://github.com/JN0V/workline/pull/2752)) was written
    from its try ([#2736](https://github.com/JN0V/workline/issues/2736)).
- 2026-12-16, the same re-seal, on the owner's ruling: tester wl-1875,
  the case the fix of its item
  ([#2134](https://github.com/JN0V/workline/pull/2134)) was written from;
  that fix cites the item in the tester's code, and the replay case
  wl-2126 holds an issue's body telling how the item ended.
- 2026-12-16, the counts after the re-seal (the owner): reviewer 14
  held-out cases, 13 scored; product owner 10; tester 19; developer 14,
  9 scored. [ADR-0078's G1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-1-the-instrument)
  floor (15 for the reviewer, the product owner and the tester, 8 for
  the developer) still binds the V1 decision: fresh cases are added
  before the candidate trials, its "too few cases" refill.
- 2026-12-16, kept held out (the owner): product owner wl-1549, wl-1665
  and wl-2572, tester wl-2659. The engine cites their items in the
  item's own implementation, written before the case was frozen, not a
  fix from the role's graded answer; each file is listed in
  `sealAllowed` ([sealed](#sealed)).

## Named for a measure

A record's measure that names a held-out case names it here, so no
file the seal reads holds its id.

- [ADR-0080 §5](../../adr/0080-a-count-makes-a-role-work-differently.md#5-estimates-read-as-estimates),
  a size read as an estimate: developer wl-2364, its points
  `[size-questioned]` and `[whole-delivered]`
  ([#3006](https://github.com/JN0V/workline/issues/3006)). Its act
  went to about +407 lines of non-test Go on an estimate of about +260.
  Added 2026-12-16: developer 15 held-out cases, 10 scored.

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
  `@anthropic-ai/claude-code` at a fixed version, and `before` reads
  that pin (`-cli` gives another). A new CLI is a pull request moving
  the pin; `main`'s next measure follows it.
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
