# The hard-coded rules on each role, audited (2026-12-08)

**Question.** Which rules on the four V1 roles are set in stone, in
engine code or in a prompt line, and make a role rigid where a person
in that job would judge? For each one: keep it, loosen it, or delete it.

**Date and base.** Read on 2026-12-08 at `origin/main` `d6ed7459e`.
The open phase-2 pull requests were read too; what they already remove
is listed on each page and not proposed again.

## Why this audit

- **The owner's guidance of 2026-12-07**, in
  [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md):
  rules and points are flexible first, restricted only when sure; role
  rules are too strict as they stand ("castrating").
- **The owner's request of 2026-12-08**: find the rules set in stone
  that make the roles rigid, the checks on keywords first, which the
  maintainer named as the worst, and say for each whether to keep, loosen or
  delete it.

## Method

- **One run per role**, each independent of the others, by reading
  only: no replay, no agent call, nothing pushed or commented.
- **A rule** is any place where the engine refuses, rewrites, holds,
  retries or checks a role's answer by a fixed test, or where a prompt
  line mandates or forbids mechanically.
- **The human-counterpart test** decides each verdict: would a
  competent person in that role follow the rule, and would a colleague
  reject the work for breaking it?
  - **KEEP**: a fact only the engine can prove, safety, or a real loss.
  - **LOOSEN**: to guidance, a warning, or a field the agent fills.
  - **DELETE**: the rule goes.
- **Each rule** gives its `file:line`, an example (a conformance case,
  an issue, a held-out case), the issue that added it, the verdict and
  a confidence. Each page ends with its top 5 changes, the conformance
  cases they touch, and where its author is unsure.

## Caveat: the held-out cases were read

- **The auditors read the sealed held-out cases** and their points
  (`tests/evaluation/heldout/reference.yaml`) to see which rule a miss
  hinges on.
- **So a fix that cites a held-out case moves that case to the tune
  set**: it can no longer measure the fix
  ([ADR-0078 §1](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md)).
- **Nothing here is measured.** Gains are ceilings or estimates; each
  change still needs its failing case or a held-out measure.

## The roles

| Role | Page | Critique | In one line |
|---|---|---|---|
| Product owner | [product-owner.md](product-owner.md) | [product-owner-critique.md](product-owner-critique.md) | The engine re-judges the role's answer by string tests; delete four holds, let it propose instead of asking homework |
| Tester | [tester.md](tester.md) | [tester-critique.md](tester-critique.md) | Keywords twice: in its own doc tests and in the engine's reading of its answer; a prose scenario needs no keyword test |
| Developer | [developer.md](developer.md) | [developer-critique.md](developer-critique.md) | The least keyword-ridden role; the rigid half is the review round, its forms and its throw-aways |
| Reviewer | [reviewer.md](reviewer.md) | [reviewer-critique.md](reviewer-critique.md) | After PR [#2760](https://github.com/JN0V/workline/pull/2760): what the reader is not shown, how its answer is parsed, rules that silence it, and the spec review |

## The critiques

- **One a role**, each by a run other than the audit's, reading the
  code at `d6ed7459e` to check every LOOSEN and DELETE: agree, agree
  with caution, or disagree, with a lighter form where it disagrees.
- **Each ends** with the KEEPs it questions, what the audit missed,
  the safest changes with most gain, and the riskiest.
- **What they change most**: several audit premises were false on
  the code (the product owner's A1 and B7, the reviewer's closing
  phrase in R9), and some changes taken alone would bring back the
  failure their rule was added for (the developer's B8, the tester's
  R1 end).

## Decisions of 2026-12-08 (the maintainer, in session)

Each "block" is a numbered top change on the role's audit page, taken
in the critique's form where they differ.

- **Tester**: apply the audit's changes 1-4, with the critique's
  safeguards.
- **Product owner**: blocks 1-4 in the critique's corrected form.
  - No unjust Blocked, with the lighter A1 and A7.
  - Correct rather than ask; read an issue as a person would.
  - Triage as a proposal.
  - Keep A5, A6, B6 and B7.
- **Developer**: blocks 1-4.
  - Never discard a good fix for its form.
  - A refused file is posted as an inert suggestion; fix the prompt's
    contradiction; `pending.txt` becomes a setting; a new text file
    may be executable.
  - Notes read as a person would read them.
  - A softer round, measured.
  - Not done: B6, B8, A2, G26-29, G30-32.
- **Reviewer**: blocks 1-3, after
  [#2760](https://github.com/JN0V/workline/pull/2760).
  - Show the reader the whole: a far cap on the author's text and the
    whole commit range; the ignored files changed are named; the
    default ignore no longer hides `.txt` and `.md` build files.
  - Mechanical rules never withhold the review: `internal-code` warns
    by default; `long-comment` and the bug-story rule are deleted.
  - The tester's answer is shown, labelled as a role's.
  - Block 4, the spec review, waits on held-out spec cases
    ([#2802](https://github.com/JN0V/workline/issues/2802)).

## Edits made for these pages

- **Kept whole**: every rule, `file:line`, number and verdict as the
  runs wrote them.
- **Changed**: the harness's lines at the top and local paths removed,
  issue and pull request numbers made links, a title and a preface line
  added, and the three pages over 200 lines split into a page and its
  rule pages.
- **Corrected after the pull request's review**, each said where it
  stands: the developer's non-test Go line count (7,615, with its
  command), its caps' lines (`role.yaml:74-82`), the reviewer's tally
  (KEEP 10, LOOSEN 9), and how the product owner's 141 refusals were
  counted. A quoted word of the maintainer's is replaced by a neutral
  wording.
- **The critiques** are kept as written: the harness's lines and local
  paths removed, issue, pull request and ADR numbers made links, bold
  labels made headings, a title and a preface line added.
