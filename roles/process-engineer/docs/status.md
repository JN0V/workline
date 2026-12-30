# Process engineer — where it stands (2026-12-30)

**In one line:** reads the CI runs of the last 7 days and the open
issues of one project, and proposes at most two issues on what failed in
the line itself. A role made of files only, on the engine's shared steps
([ADR-0070](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md)).
Beta, opt-in; its need is
[#89](https://github.com/JN0V/workline/issues/89).

- **Proven so far**: with a real agent, on one real week of one project,
  it found a real waste of the line each time. It also proposed a thing
  the project meant, gave a start time to a run that does not exist, and missed
  one job done twice. One week says little
  of how good its proposals are.
- **A run**: one agent call, under a minute; two to three minutes in all.

A try is told in its pull request's `## Tried`
([ADR-0043](../../../docs/adr/0043-a-try-is-told-in-its-pull-request.md)).

## To leave beta

Beta until the three criteria of
[ADR-0036](../../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md)
hold:

1. **Nothing buildable in Missing**: open; the list is [below](#missing).
2. **The main issue validated on real use**: open.
   [#89](https://github.com/JN0V/workline/issues/89)'s Validation. The bar,
   set by the maintainer on 2026-12-30: over two real weeks, they keep at
   least one proposal in two: at the end, not closed as not planned nor as
   a duplicate.
3. **AI verdicts measured**: open. The bar, set the same day: one recorded week
   played three times, each failure its records show found each time, and
   nothing invented on a quiet week
   ([#89](https://github.com/JN0V/workline/issues/89)).

## Built

- **The role's files**: [`role.yaml`](../role.yaml), its
  [instruction](../prompts/instruction.md), no code.
- **What it reads**: `runs` and `issues`, two of the
  [shared inputs](../../../docs/spec/role-contract.md#layout).
- **What it writes**: issues, two a run at most (`issues-max`), and a
  note. An issue arrives with `needs-triage`, as any a role opens
  ([opening issues](../../../docs/spec/backlog-acts/opening.md)).
- **Its brief is guarded**: its prompts and its `role.yaml` are in
  [`CODEOWNERS`](../../../CODEOWNERS), as
  [ADR-0068 §4](../../../docs/adr/0068-the-line-steps-back-on-its-own-drift.md#4-the-guard-is-guarded)
  asks.

## Missing

- **The line's own issues**: on another project it cannot see that
  workline already has an issue for the failure, so it proposes it again
  ([#89](https://github.com/JN0V/workline/issues/89)).
- **Cases of its own**, conformance and evaluation
  ([#89](https://github.com/JN0V/workline/issues/89)). The two inputs have
  theirs, `inputs-runs-*` and `inputs-issues-*`, in
  [the engine's cases](../../../tests/conformance/cases/engine).
- **Several projects in one run**, each one's schedule and held issues
  ([#89](https://github.com/JN0V/workline/issues/89)).
- **The tokens of a run**, which it says it does not know
  ([#2634](https://github.com/JN0V/workline/issues/2634)).
- **Its own pace**: on the `schedule` line it runs at each gardening, not
  once a day; and the shipped gardening workflow does not grant it
  `actions: read` ([#89](https://github.com/JN0V/workline/issues/89)).
- **The closed issues**: one refused may be proposed again under another
  title ([#89](https://github.com/JN0V/workline/issues/89)).
- **A person's issue of the same title**: a proposal writes on it
  ([#3336](https://github.com/JN0V/workline/issues/3336)).
- **New evidence commented on the open issue** that covers a failure: a
  note names it today ([#89](https://github.com/JN0V/workline/issues/89)).
- **The measure before and after** a change it proposed
  ([#2530](https://github.com/JN0V/workline/issues/2530)).
- **A part of a role moved to code, or back**: it needs the weekly
  sample, which it does not read
  ([#89](https://github.com/JN0V/workline/issues/89)).
- **GitLab**: its runs are not read, so the run stops
  ([the inputs](../../../docs/spec/role-contract.md#layout)).
