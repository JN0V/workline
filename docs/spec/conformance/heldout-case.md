---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/given_test.go, tests/evaluation/heldout/reference.yaml, tests/evaluation/eval_test.go#judgeMaterial, tests/evaluation/summary/heldout.go]
checked: 3283cecc2
---
# Held-out set — what a case is

Part of [the held-out set](heldout.md).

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
  A product owner case whose timed run read the issue for its kind
  alone is played on its issue event too: that task holds none of the
  facts its points ask (the owner, 2026-12-21).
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
  reason he took. Each later ruling of the owner on a point is added,
  dated, with its reason; the point is reworded to read as ruled.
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
