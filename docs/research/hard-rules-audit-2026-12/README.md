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

| Role | Page | In one line |
|---|---|---|
| Product owner | [product-owner.md](product-owner.md) | The engine re-judges the role's answer by string tests; delete four holds, let it propose instead of asking homework |
| Tester | [tester.md](tester.md) | Keywords twice: in its own doc tests and in the engine's reading of its answer; a prose scenario needs no keyword test |
| Developer | [developer.md](developer.md) | The least keyword-ridden role; the rigid half is the review round, its forms and its throw-aways |
| Reviewer | [reviewer.md](reviewer.md) | After PR [#2760](https://github.com/JN0V/workline/pull/2760): what the reader is not shown, how its answer is parsed, rules that silence it, and the spec review |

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
