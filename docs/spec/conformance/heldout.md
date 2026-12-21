---
sources: [tests/evaluation/heldout_test.go, tests/evaluation/given_test.go, tests/evaluation/heldout/reference.yaml, tests/evaluation/eval_test.go#judgeMaterial, tests/evaluation/eval_test.go#mirrorWith, tests/evaluation/eval_test.go#heldOutClean, tests/evaluation/eval_test.go#notScored, tests/evaluation/eval_test.go#scoreRun, tests/evaluation/eval_test.go#heldOutInputs, tests/evaluation/eval_test.go#heldOutVersion, tests/evaluation/eval_test.go#worklineVersion, tests/evaluation/summary/heldout.go, tests/evaluation/fingerprint/fingerprint.go, tests/evaluation/fingerprint/apart_test.go#roundApart, tests/evaluation/summary/before.go, .github/workflows/eval-replay.yml]
checked: 3283cecc2
---
# Held-out set — the owner's judgements, never tuned on

The [replay set](replay.md) tunes the roles: each fix was written from
its cases, so a gain there is an upper bound. The held-out set measures
them on what no fix was written from
([ADR-0078 §1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)).

What a case is, the forge at S and the reference, apart, are on
[their own page](heldout-case.md).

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
- 2026-12-21, the refill for the product owner: eight fresh cases
  (seven of DomoticsCore, one of workline), frozen that day before any
  next change to its prompts, their date in each reference's `by`.
  Two blind judges read them the same day, with wl-1645, wl-1647,
  wl-1654, wl-1881 and wl-208: a point both rejected dropped, three
  reworded, each reference's `by` saying which. Product owner: 23
  held-out cases.

## Named for a measure

A record's measure that names a held-out case names it here, so no
file the seal reads holds its id.

- [ADR-0080 §5](../../adr/0080-a-count-makes-a-role-work-differently.md#5-estimates-read-as-estimates),
  a size read as an estimate: developer wl-2364, its points
  `[size-questioned]` and `[whole-delivered]`
  ([#3006](https://github.com/JN0V/workline/issues/3006)). Its act
  went to about +407 lines of non-test Go on an estimate of about +260.
  Added 2026-12-16: developer 15 held-out cases, 10 scored.

The scorer, checked, and how the set is played are on [their page](heldout-played.md);
the score, and a measure reused, on [theirs](heldout-score.md).
