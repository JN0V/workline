# Live counts and held-out scores, combined (2026-11-20 to 12-04)

**Question.** A role's "8 of 10" is its held-out score **and** its live
rate ([ADR-0078 §1](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)).
What does each role's live mix of accepted and sent-back items say its
general score would be, given what it scores on held-out cases of each
kind? Read on 2026-12-09, with no agent; nothing here is a sign-off.

## The estimate

- **General score** = live share accepted × held-out score on accepted
  cases + live share sent back × held-out score on sent-back cases.
- **Live shares**: [the counter](../spec/conformance/live-rate.md) on
  JN0V/workline, 2026-11-20 to 12-04, both included, per day, summed.
- **Held-out scores**: the last measure of what `main` runs, per case
  (mean over 3 runs of points met × 10), then the mean over each kind's
  cases, the kind being the case's `verdict` in
  `tests/evaluation/heldout/reference.yaml`.

| Role | Live judged | Sent back | Share sent back | Held-out accepted | Held-out sent back | Estimate |
|---|---|---|---|---|---|---|
| Developer | 166 | 39 | 0.23 | 8.89 (3 cases) | 1.85 (6) | **7.2** |
| Reviewer | 33 | 24 | 0.73 | 8.33 (6) | 5.45 (11) | **6.2** |
| Tester | 56 | 0 | 0.00 | 8.33 (6) | 5.83 (6) | **8.3** |
| Product owner | 153 | 0 | 0.00 | 8.89 (3) | 3.33 (12) | **8.9** |

- **The tester's and the product owner's 0 sent back** say what the
  counter cannot see, not a perfect role (below). Their figure is the
  accepted cases' score, nothing more.
- Held-out runs: developer [48031868944](https://github.com/JN0V/workline/actions/runs/48031868944)
  ([#2769](https://github.com/JN0V/workline/pull/2769)); reviewer
  [48041621342](https://github.com/JN0V/workline/actions/runs/48041621342)
  ([#2807](https://github.com/JN0V/workline/pull/2807)); tester
  [48047843795](https://github.com/JN0V/workline/actions/runs/48047843795)
  ([#2758](https://github.com/JN0V/workline/pull/2758)); product owner
  [48267066758](https://github.com/JN0V/workline/actions/runs/48267066758)
  ([#2827](https://github.com/JN0V/workline/pull/2827)). Each run's
  `eval-replay-rows`, read again here.
- The developer's split matches [its page](developer-act-not-fault-2026-12.md):
  accepted 2664 10, 2722 6.7, 2733 10; sent back 1.85.
- **The developer's 2 `out` cases** (2531, 2723), which the owner took
  out of its score, are left out of both kinds.

## Other readings of the same counts

| Role | Reading | Judged | Sent back | Estimate |
|---|---|---|---|---|
| Developer | 2026-12-04 left out (the day the owner closed the line's open pull requests) | 144 | 27 | 7.6 |
| Developer | sent back scored 2.68: 2626, 2685 and 2714 re-run on 12-09 ([48342878704](https://github.com/JN0V/workline/actions/runs/48342878704), [48311805772](https://github.com/JN0V/workline/actions/runs/48311805772)) | 166 | 39 | 7.4 |
| Reviewer | 2026-12-04 left out | 23 | 17 | 6.2 |
| Reviewer | every developer change judged: a pass on one accepted is accepted (127), a right block too (9) | 136 | 24 | 7.8 |
| Tester | its objection answers: landed accepted, the rest sent back | 107 | 55 | 7.0 |
| Product owner | a block after a person's answer taken as sent back | 166 | 13 | 8.5 |

## The counts

Per role, summed over the 15 days (`-by day` gives each day):

| Role | Judged | Sent back | Accepted |
|---|---|---|---|
| Developer | 166 | 39 | 127 |
| Reviewer | 33 | 24 | 9 |
| Tester | 56 | 0 | 56 |
| Product owner | 153 | 0 | 153 |
| Documentalist | 13 | 1 | 12 |

The line's facts, same days:

- **`Part of`**: 76 of 176 developer pull requests opened (0 of 59
  before 11-27; 76 of 117 from 11-27).
- **Blocks** a bot set: 111; **after a person's answer**: 13.
- **Tester objection answers**: 107; **landed** (kept or rewritten): 52.
- On 2026-12-04 alone the tester has 51 judged: its Drafts closed by
  the owner with a comment, under [ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-decisions-taken)'s
  decision 3; the developer 22 judged, 12 sent back.

Read with:

```sh
go run ./tests/evaluation/liverate -repo JN0V/workline -since 2026-11-20 -until 2026-12-05 -by day
```

75 s, read-only `gh` calls, 0 agent tokens.

## Assumptions

- **A held-out kind stands for the live items of that kind**: today's
  role on a live item the owner accepted scores as on the accepted
  cases, on one sent back as on the sent-back cases.
- **The mix stays**: the window's share of sent-back items is the one
  the role would meet next. It was measured on the roles of 11-20 to
  12-04; the held-out scores are those of the roles of 12-08/09.
- **One send-back is one item**, whatever its size; a held-out case
  weighs the same as any other of its kind.
- **"Sent back" live** is a person's comment followed by a later head
  (developer, tester), a pass the person overruled (reviewer), a ready
  label a person took off (product owner). The held-out `verdict` is
  the owner's on the role's act. The two are close, not the same.

## Limits

- **Few cases**: 3 accepted cases for the developer and the product
  owner; a case moves the accepted score by up to 3 points. Each score
  also carries the scorer's known error, about ±1
  ([ADR-0078, amendment of 2026-12-07](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-07-g1-passes-on-the-scorers-known-error)).
- **3 runs**, not the 6 the V1 decision asks.
- **What the counter does not see**: a tester's Draft is rarely pushed
  after a comment; a person rarely takes a ready label off; a reviewer's
  false block is not told from a block later lifted. Their sent-back
  shares are floors.
- **The reviewer's live items** are only the developer changes a person
  sent back: most of them are the reviewer's misses by construction.
  The "every change judged" reading is the fairer mix, and the higher.
- **Push times on GitHub** are commit dates: a rebase dates every head
  alike, so a send-back can be missed.
- **In-sample**: workline only; its issues are largely about the roles
  themselves (as [the 12-04 scores](course-to-v1-2026-12/09-scores-2026-12-04.md)
  said).
- **No role is at 8 of 10 by this**: the ADR asks both halves, each
  at 8; the estimate is one number made of both, for reading, not for
  deciding.
