# Phase 2 measures — the reviewer and the product owner (2026-12-07/08)

**Question.** On
[ADR-0078 phase 2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-2-unbridle-the-roles-silence-the-engine),
does each role's arm score over its baseline on the held-out cases, at
what tokens, and does it still let through what the maintainer let
through? Kept here so the numbers outlive the pull requests and runs.

**Decided (the maintainer, in session, 2026-12-08)**, in their words:

- **Reviewer**: the soft reader (one reader, holds only on what breaks
  for users), "accepted pending a fix"
  ([#2760](https://github.com/JN0V/workline/pull/2760)).
- **Reviewer**: the BMAD-faithful reader, "not kept"
  ([#2795](https://github.com/JN0V/workline/pull/2795)).
- **Product owner**: [#2791](https://github.com/JN0V/workline/pull/2791)
  (the engine's `code-first` guard removed) accepted.

## How it was measured

- **Held-out replay**: `eval-replay.yml` on GitHub Actions, `eval=claude`,
  judge `claude:opus`, 3 runs unless said; the reviewer's 17 cases, the
  product owner's 15.
- **Score**: mean over cases of points met ×10, per run; mean and sample
  sd over runs. Each score carries the scorer's known error, about ±1
  ([ADR-0078, amendment of 2026-12-07](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-07-g1-passes-on-the-scorers-known-error)).
- **Fresh tokens**: input not read from cache, plus cache writes, plus
  output, a case run.
- **Let through**: case runs that do not hold the merge, on the
  maintainer's cases where the change went through: 4 cases whose point
  is to let it through (2664, 2722, 2732, 2733), or the 8 the maintainer
  accepted (those 4 and 2716, 2724, 2726, 2728).
- **Under 1 point** from the baseline, the ADR asks the differing points
  read blind by hand.

## Reviewer

### Baseline: the lenses

- **4.44 (sd 0.74), 10 runs**, re-judged on this machine on the points
  of `main` at `643512599` (after the owner's six rulings).
- Its CI runs [47709342357](https://github.com/JN0V/workline/actions/runs/47709342357)
  and [47764138905](https://github.com/JN0V/workline/actions/runs/47764138905),
  judged on the older points: **4.41** (750 and 170 case runs).
- Fresh tokens, those CI runs: **73.4k** a case run (241k with cache
  reads). The 70.1k (256k) in [#2760](https://github.com/JN0V/workline/pull/2760)
  is the 12-05 baseline, 6 runs on this machine.
- Let through, 10 runs: **27 of 40** (4 cases), **48 of 80** (8 cases);
  over 7 of those runs, 32 of 56 (8 cases).

### The arms

All on [#2760](https://github.com/JN0V/workline/pull/2760)'s branch
(one reader replaces the lenses, the lens judge and the verifier) but the
last, on [#2795](https://github.com/JN0V/workline/pull/2795).

| Arm | Head | Run | Per run | Mean (sd) | Fresh a case run | Let through (4 cases) |
|---|---|---|---|---|---|---|
| Strict reader | `f5be1f98f` | [47913530837](https://github.com/JN0V/workline/actions/runs/47913530837) | 5.88, 5.88, 5.00 | 5.59 (0.51) | 27.6k | 4 of 12 |
| Strict reader, `ai-findings` decided | `8ea9a85c9` | [48004724221](https://github.com/JN0V/workline/actions/runs/48004724221) | 5.00, 5.88, 3.53 | 4.80 (1.19) | 26.3k | 6 of 12 |
| **Soft reader** | `62667dcad` | [48008821481](https://github.com/JN0V/workline/actions/runs/48008821481) | 6.47, 6.18, 6.18 | **6.27 (0.17)** | **24.0k** | **12 of 12** |
| BMAD-faithful reader | `b1c0d306c` | [48009470229](https://github.com/JN0V/workline/actions/runs/48009470229) | 4.71, 4.12, 4.12 | 4.31 (0.34) | 40.5k | 8 of 12 |

- **Strict reader**: holds on any defect it finds, a missing test or
  proof included. +1.15 over the baseline on its first measure, +0.36 on
  its second; 6 runs pooled 5.20 (0.92).
  - The second's drop: 3 of 51 case runs ended `blocked-external`, the
    reader's note not valid YAML, each scored 0 (1 of 51 before).
- **Soft reader**: holds only on what breaks for the project's users (the
  issue's ask not done or done wrong, a regression, a public name broken
  unannounced); a missing test or check is a warning. +1.83 over the
  baseline; fresh tokens 0.33 times the CI baseline's 73.4k (0.34 times
  the 12-05 baseline's 70.1k).
  - Let through **24 of 24** on 8 cases; 0 of 51 `blocked-external`.
  - Points met, strict (two measures) then soft, of 3 or 6: gained 2664
    0, 0 → 3; 2722 0, 1 → 3; 2726 1, 0 → 3; 2728 0, 0 → 3; 2732 1, 2 →
    3. Lost: 2681 6, 5 → 2; 2690 4, 3 → 0; 2706 2, 1 → 0; 2723 2, 2 → 1;
    2721 3, 3 → 0. The losses: it warns where it held, on a missing proof.
- **BMAD-faithful reader**: BMAD Method `v7.2.1` (commit `5b9138e6`), its
  adversarial review and triage in one call, at least ten issues, graded
  `critical` to `low`; `critical` and `high` block. 0.49 under the strict
  reader at `8ea9a85c9`, under the baseline; 1.54 times that strict
  reader's fresh tokens.
  - 1.5 `BLOCK` and 7.0 `WARN` a case run (355 `medium` or `low`, 1
    ungraded); 0 of 51 `blocked-external`.
  - Let through 2664 0/3, 2722 3/3, 2732 2/3, 2733 3/3.
  - Points it found but graded `medium`, so only warned, where they
    should hold: 2706, 2725. Details in
    [#2795](https://github.com/JN0V/workline/pull/2795).

### Blind hand read of the strict reader

The strict reader was under 1 point over the baseline on its second
measure, so the points whose judge pass rate differed were read by hand.

- **74 items** (one review, one point each): baseline 36, strict reader
  38 (its 6 runs), drawn 2 a side a differing point, shuffled, sides and
  judge verdicts hidden.
- **Two Fable readers agreed on 74 of 74**; the judge agreed with them on
  **73 of 74** (the one apart: a baseline review the readers met and the
  judge did not).
- Readers' yes: strict reader 20 of 38, baseline 17 of 36: the score not
  worse, but clean changes held more often. That led to the soft reader.

### What the soft reader still misses

- **Send-back points met** (share of the points of changes the maintainer
  sent back), per an independent review: soft **0.30**; baseline 0.29
  over 7 runs (0.31 over 10); strict 0.54 on its second measure (0.59 its
  two measures pooled).
- It often names the point, but files it as a warning: filed as
  [#2798](https://github.com/JN0V/workline/issues/2798); the one-reader
  follow-ups as [#2799](https://github.com/JN0V/workline/issues/2799).

## Product owner

| Measure | Head | Run | Per run | Mean (sd) | Fresh a case run |
|---|---|---|---|---|---|
| Old baseline, before [#2792](https://github.com/JN0V/workline/pull/2792) | `7554904db` | [47764142858](https://github.com/JN0V/workline/actions/runs/47764142858) | 4.00, 5.00, 3.67, 4.00, 5.00, 4.33, 5.33 | 4.48 (0.63) | 3,196 |
| Arm [#2759](https://github.com/JN0V/workline/pull/2759) (reads the repository, one issue a call) | `1e1e7bafb` | [47913485329](https://github.com/JN0V/workline/actions/runs/47913485329) | 3.33, 4.33, 3.00 | 3.56 (0.69) | 6,909 |
| `main`, fixed harness ([#2792](https://github.com/JN0V/workline/pull/2792)) | `b8e92e804` | [48014633902](https://github.com/JN0V/workline/actions/runs/48014633902) | 3.00, 3.00, 2.67 | 2.89 (0.19) | 5,424 |
| [#2791](https://github.com/JN0V/workline/pull/2791) (`code-first` removed) | `843945803` | [48014803409](https://github.com/JN0V/workline/actions/runs/48014803409) | 4.67, 4.00, 3.67 | **4.11 (0.51)** | 5,214 |

- **Agent Sonnet**, judge Opus. The old baseline and the #2759 arm were
  judged on `643512599`'s points.
- **#2791 against `main` on the same harness**: +1.22. No case lower.
  - wl-1767 +6.67 (3.33 → 10, the ask now posted each run); wl-1892,
    wl-2377, wl-2572 +3.33; wl-1549 +1.67. The last four drew no ask
    beside a `sources` in either arm: noise at 3 runs.
  - wl-1773 0 on both: in 3 of 3 runs on this branch the role asked the
    reporter which fields a record holds, which the code holds: the risk
    [#2791](https://github.com/JN0V/workline/pull/2791) named, filed as
    [#2797](https://github.com/JN0V/workline/issues/2797).
- **Not comparable with the old 4.48**: two cases' givens changed with
  [#2792](https://github.com/JN0V/workline/pull/2792) (wl-2551 10 → 0,
  wl-2444 1.43 → 0, on both arms).
- **#2759's arm**: under its baseline by 0.92, at 2.2 times its fresh
  tokens.

## Arms read case by case

The arms above, read again from their kept rows as paired per-case
differences, as [the Freehand paper](freehand-paper.md) does: the case
is the unit, not the case run.

- **Per case**: each side's mean over its runs, out of 10, then the
  difference, arm − baseline; the mean of those over the cases both
  sides scored.
- **95% interval**: 10,000 bootstrap draws, of the cases, then of each
  drawn case's runs on each side.
- **p**: a paired sign-flip permutation over the cases, two-sided, every
  sign tried.
- **Run mean (sd)**: each run's score over the same cases, as before.
- `go run ./tests/evaluation/summary compare arm.tsv baseline.tsv`
  prints it, per case and summed.

| Arm | Run | Baseline | Cases | Difference | 95% interval | Wins / ties / losses | p | Arm mean (sd) | Baseline mean (sd) |
|---|---|---|---|---|---|---|---|---|---|
| Reviewer, soft reader (`62667dcad`) | [48008821481](https://github.com/JN0V/workline/actions/runs/48008821481) | lenses, re-judged, 10 runs | 17 | **+1.83** | +0.12 to +3.64 | 11 / 2 / 4 | 0.055 | 6.27 (0.17) | 4.44 (0.74) |
| Reviewer, [#2807](https://github.com/JN0V/workline/pull/2807) (`2f37baa6`) | [48041621342](https://github.com/JN0V/workline/actions/runs/48041621342) | `main` (`d361a965`), [48041120283](https://github.com/JN0V/workline/actions/runs/48041120283) | 17 | +0.29 | −0.29 to +1.08 | 2 / 14 / 1 | 0.50 | 6.47 (0.00) | 6.18 (0.00) |
| Product owner, [#2791](https://github.com/JN0V/workline/pull/2791) (`843945803`) | [48014803409](https://github.com/JN0V/workline/actions/runs/48014803409) | `main` (`b8e92e804`), [48014633902](https://github.com/JN0V/workline/actions/runs/48014633902) | 15 | **+1.22** | +0.11 to +2.67 | 5 / 10 / 0 | 0.062 | 4.11 (0.51) | 2.89 (0.19) |
| Product owner, [#2804](https://github.com/JN0V/workline/pull/2804) (`12d64ac8`) | [48032297818](https://github.com/JN0V/workline/actions/runs/48032297818) | `main` (`b8e92e804`), [48014633902](https://github.com/JN0V/workline/actions/runs/48014633902) | 15 | +0.56 | −1.11 to +2.33 | 4 / 7 / 4 | 0.56 | 3.44 (0.38) | 2.89 (0.19) |
| Tester, [#2758](https://github.com/JN0V/workline/pull/2758) (`bec9301d`) | [48047843795](https://github.com/JN0V/workline/actions/runs/48047843795) | `main`, re-judged, 3 runs | 12 | +0.72 | −0.83 to +2.29 | 5 / 5 / 2 | 0.27 | 7.08 (1.16) | 6.37 (0.28) |
| Developer, [#2769](https://github.com/JN0V/workline/pull/2769) (`6558dc35`) | [48031868944](https://github.com/JN0V/workline/actions/runs/48031868944) | `main`, re-judged, 3 runs | 9 | −0.19 | −1.20 to +0.70 | 1 / 7 / 1 | 1.00 | 4.19 (0.36) | 4.38 (0.53) |

- **No arm clears p < 0.05** at 3 runs on 9 to 17 cases. The soft reader
  and [#2791](https://github.com/JN0V/workline/pull/2791) come closest: their intervals stay above 0,
  just; each rests on a few cases (the soft reader: wl-2664 +10, wl-2728
  +8, wl-2726 +7; #2791: wl-1767 +6.67).
- **Ties dominate** where an arm changes little: 14 of 17 for #2807, 7 of
  9 for the developer. A run mean hides that the arm moved 3 cases.
- **[#2804](https://github.com/JN0V/workline/pull/2804) moves many cases both ways** (4 up, 4 down) for
  +0.56: a different role, not a better one, on Sonnet.
- **The tester's 12 cases** leave out the four moved to the tune set by
  [#2810](https://github.com/JN0V/workline/pull/2810); its baseline over those 12 is 6.37, not the 5.94
  of the 16.
- **The rows**: each run's `eval-replay-rows`, but the developer's,
  read from its jobs' rows: one job, rerun, landed after the rows were
  gathered (27 rows, not 26). The re-judged baselines are those of the
  [reviewer's](#baseline-the-lenses) and the same re-judge on the
  tester's and the developer's kept answers (judge `claude:opus`, the
  points of `main` at `643512599`).

## Not measured

- More than 3 runs of any arm; GitLab; a `cmd:` agent as the reader.
- The soft reader's points read by hand where it differs from the strict
  one.
