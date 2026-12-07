---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/heldout/reference.yaml, tests/evaluation/eval_test.go#judgeMaterial, tests/evaluation/eval_test.go#reviewSaid, tests/evaluation/eval_test.go#mirrorWith, tests/evaluation/eval_test.go#resultRow, internal/judge/judge.go#VerdictLine]
checked: 8cd6487ec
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
  that issue event.
- Each comment keeps the App that wrote it, as GitHub says; the role
  is given that App's id (`WORKLINE_APP_ID`), as its line's job is, so
  it tells its own records from others'.
- At S: every comment created before S, the role's own included, in
  its version at S (GitHub's edit history), review threads' comments
  too; bodies and labels as at S; nothing created after S.
- `TestHeldOutGivenBeforeStart` checks it with no network;
  `TestHeldOutGivenAtStart`, with `WORKLINE_HELDOUT_FORGE` set, against
  GitHub, comments and review threads, and logs each case's S.

A rebuilt `given` leaves the reference as the judges set it, on
another input: the case is `pending` until judges read it again,
blind, on its new `given`. That re-judging is its own pull request.

## The reference, apart

`tests/evaluation/heldout/reference.yaml` holds, per case, what it is
scored against, so no judge reading a case sees it:

- `verdict`: `send-back` when the act fell short (a change to send back,
  a review that missed or held wrongly), `accept` when it was right.
  Not scored: `split` (the judges disagree; the owner decides) and
  `pending` (the case was rebuilt after the judges read it).
  - `out`: the owner took the case out of its role's score, his reason
    in `by`, such as a fault the case's own issue asked for: it measures
    the issue, not the role. Neither played nor scored, it stays, grade
    and all, for a reader.
  - It judges the role's act, not the pull request. For a reviewer
    case, that is the review: a review that rightly blocked a pull
    request the owner sent back is `accept`; one that blocked a pull
    request the owner accepted, or passed one he sent back, is
    `send-back`.
  - So a reviewer case's grade asks whether the review held the merge
    on the right point, and `accept` goes with a review that did.
  - Held on a point means strictly: the review's status blocks, and
    it states the point as a blocking or Important finding. A warning
    or a nit asks nothing of the developer and does not count (the
    owner, 2026-12-06).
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

## Sealed

`TestHeldOutSealed`, with no agent, fails when:

- a file of the repository names a held-out case, by its file's name or
  its source. Read: every file, hidden folders (`.github`, `.workline`)
  and the prompts a role loads (`roles/<role>/prompts/*.md`,
  `skills/*/SKILL.md`) included. Not read: `.git`, `.claude`, `docs/`,
  the set itself, `results.tsv`, this check, and other Markdown pages
  (a role's README and docs). `TestSealLeaksPlanted` proves it on a planted tree;
- a tuning case of a role (`replay/<role>/`, `cases/<role>/`) comes
  from the same item as a held-out case of that role;
- the judge's material for a case holds its provenance's comment or its
  reference's words.

`TestHeldOutChangedAlone` refuses a change that both tunes a role (its
`prompts/`, `code/` or `role.yaml`, a skill under `skills/`, or a case
of `cases/`, `replay/` or `meaning/points.yaml`) and touches the held-out set: one pull request
each. It reads the commits since the merge base with
`WORKLINE_HELDOUT_BASE` (`origin/main` by default) with git alone; with
no such base, as in a shallow clone, it says so and is skipped.

`TestHeldOutCasesLoad` reads every case strictly, checks each has one
reference and each reference a case, refuses a case file that holds a
`grade`, or whose name or `about` holds the words of a verdict on it
("a good", "should", "expected", "the owner", "sent back", "was
accepted"…; `TestVerdictWords`), and says each role's count.

## The scorer, checked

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

### The last draw (the owner, 2026-12-07)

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
  judge's tokens in `judge tokens`.
- A reviewer's run is judged on its status and findings; a tester's or
  a developer's on the branch it pushed, its diff from main, with the
  pull request it opened and the engine's record of the run: its
  status, findings and notes, such as each new test run red on the base.
- A tester's or developer's run naming a scenario "guarded by" a test
  gives the judge that test too: a guard exists before the change,
  which does not show it.
  - Read at the case's commit (`given.clone.head`), played and kept
    runs alike; a case on a fixture, at its played clone's head.
  - Taken: a test id (`TestX`, `pkg.TestX/sub/case`, `test_x`), or a
    path the base holds. A test id not found is said; a base not read
    is said so.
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
