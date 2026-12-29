# Process engineer — where it stands (2026-12-30)

**In one line:** reads the CI runs of the last 7 days and the open
issues of one project, and proposes at most two issues on what failed in
the line itself. A role made of files only, on the engine's shared steps
([ADR-0070](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md)).
Beta, opt-in; its need is
[#89](https://github.com/JN0V/workline/issues/89).

- **Proven so far**: the plumbing, on a fake forge with a scripted agent.
  No real agent has read a real week yet, so nothing is known of how good
  its proposals are.
- **A run**: one agent call; its tokens and time are not measured.

A try is told in its pull request's `## Tried`
([ADR-0043](../../../docs/adr/0043-a-try-is-told-in-its-pull-request.md)).

## To leave beta

Beta until the three criteria of
[ADR-0036](../../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md)
hold:

1. **Nothing buildable in Missing**: open; the list is [below](#missing).
2. **The main issue validated on real use**: open.
   [#89](https://github.com/JN0V/workline/issues/89)'s Validation. The bar
   proposed, the maintainer's to set before it is measured: over two real
   weeks, they keep at least one proposal in two.
3. **AI verdicts measured**: open. The bar proposed: one recorded week
   played three times, each failure its records show found each time, and
   nothing invented on a quiet day
   ([#89](https://github.com/JN0V/workline/issues/89)).

## Built

- **The role's files**: [`role.yaml`](../role.yaml), its
  [instruction](../prompts/instruction.md), no code.
- **What it reads**: `runs` and `issues`, two of the
  [shared inputs](../../../docs/spec/role-contract.md#layout).
- **What it writes**: issues, two a run at most (`issues-max`), and a
  note. An issue arrives with `needs-triage`, as any a role opens
  ([opening issues](../../../docs/spec/backlog-acts/opening.md)).
- **Its brief is guarded**: its prompts are in
  [`CODEOWNERS`](../../../CODEOWNERS), as
  [ADR-0068 §4](../../../docs/adr/0068-the-line-steps-back-on-its-own-drift.md#4-the-guard-is-guarded)
  asks.

## Missing

- **A try with a real agent** on a real project's week
  ([#89](https://github.com/JN0V/workline/issues/89)).
- **Cases of its own**, conformance and evaluation
  ([#89](https://github.com/JN0V/workline/issues/89)). The two inputs have
  theirs, `inputs-runs-*` and `inputs-issues-*`, in
  [the engine's cases](../../../tests/conformance/cases/engine).
- **Several projects in one run**, each one's schedule and held issues,
  and the runs grouped: past about 20,000 bytes the oldest are cut
  ([#89](https://github.com/JN0V/workline/issues/89)).
- **The tokens of a run**, which it says it does not know
  ([#2634](https://github.com/JN0V/workline/issues/2634)).
- **New evidence commented on the open issue** that covers a failure: a
  note names it today ([#89](https://github.com/JN0V/workline/issues/89)).
- **The measure before and after** a change it proposed
  ([#2530](https://github.com/JN0V/workline/issues/2530)).
- **A part of a role moved to code, or back**: it needs the weekly
  sample, which it does not read
  ([#89](https://github.com/JN0V/workline/issues/89)).
- **GitLab**: its runs are not read, so the run stops
  ([the inputs](../../../docs/spec/role-contract.md#layout)).
