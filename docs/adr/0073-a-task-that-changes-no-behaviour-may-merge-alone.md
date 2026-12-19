# ADR-0073: A task that changes no behaviour may merge alone, where the project lets it

- **Status:** accepted (built); removed on 2026-12-14
  ([amendment](#amendment-2026-12-14-task-merges-by-the-judge-removed));
  `task` listable again, with no judge, on 2026-12-18
  ([amendment](#amendment-2026-12-18-a-project-may-list-task))
- **Date:** 2026-11-25
- **Decided by:** the maintainer, 2026-11-25
- **Amends:** [ADR-0060 §4](0060-the-person-is-on-the-loop.md#4-a-person-validates-by-the-issues-kind)
  (a task waits for a person's yes, at `normal`)
- **Builds on:** [ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)
  (`merge.alone`), [ADR-0065 §3](0065-code-only-what-converges-language-knowledge-in-packs.md#3-one-definition-of-a-test-file)
  (one definition of a test file), [ADR-0005](0005-independence-takes-the-best-level-available.md)
  (the judge); principles 4, 12 and 15

## Context

- **At `normal`, only a reproduced bug's fix merges alone.** A task
  waits for a person's yes: `task` is a label an agent may put
  ([ADR-0060, amended 2026-11-03](0060-the-person-is-on-the-loop.md#amendment-2026-11-03-a-task-waits-as-a-feature)).
- **Most tasks change no behaviour**: a refactor, a rename inside a
  package, a comment. The person's yes on them reads code the tests
  already hold.
- **What makes a fix safe is evidence**, not its label: a test red on
  the base. A task needs its own evidence.

## Decision

**At `normal`, a task merges with no person's yes when it shows it
changes no behaviour, and only where the project lists it:
`merge: {autonomy: normal, alone: [task]}`. Off by default.**

### The facts that decide it

All of a fix's gates, as they are
([the developer's code](../engine/merge-policy.md#the-developers-code)): workline's own
commits, its head's verdict passed, the reviewer's verdict on its head,
no finding open that blocks or is Important. Then:

- **The tests as they were**: the change modifies, deletes or renames
  no file the project's test definition calls a test (the tester's
  `test-paths`). A test added is allowed. The checks green on the head
  then say the tests that passed before still pass.
- **Test paths the project set**: the tester's `test-paths`, or a
  listed pack. The generic guess misses a project's fixtures and
  folders of its own: with it, the task waits.
- **The judge's yes on the head**: the reviewer asks the judge
  ([roles/judge](../../roles/judge/role.yaml)) one question on the whole
  change and the issue: can a user or caller observe anything it adds,
  removes or changes? The label may be wrong. A yes is written on the
  reviewer's summary, by head; `workline follow` reads it there.
- **Bound to the head**: the yes counts only on the head it was given
  on, past the engine's own merges of the base. A head cut back or
  rebased since keeps its review, never the yes: the next push asks
  again.

### Excluded, always a person's yes

- **Person-only paths**: only where the project's `CODEOWNERS` lists
  them (workline's lists CI files and `.workline/`); with no
  `CODEOWNERS`, only the files that steer agents. Never alone, any kind
  ([ADR-0068 §4](0068-the-line-steps-back-on-its-own-drift.md#4-the-guard-is-guarded)).
  A project with no list holds no CI file this way.
- **A public interface changed** (an exported name, a declaration in a
  public header, a protocol message or topic, a stored key or data
  layout), **the toolchain or build platform changed**, **a limit or
  value a person chose changed**, **a test fixture, golden file or
  snapshot changed, or a new file changing which tests run or how**:
  the judge's examples. These need judgement; no path list or language
  rule tells them everywhere (principle 4).
- **Unsure is no**: a judge's no, unsure, no answer, a diff past the
  reviewer's `diff-lines-max`, or a head the judge did not answer on,
  waits (principle 15: a guess may only pass).

### Off by default, measured before it is turned on

- **A setting, not a level**: `task` joins `reader` in `merge.alone`;
  `cautious` refuses it, and `enterprising`, where a task merges by its
  release candidate already.
- **Asking apart from acting**: `merge: {shadow: [task]}`, at any
  level, has the reviewer ask the judge and say its answer on each
  task's pull request, while nothing merges on it. A project measures
  the judge this way before it lists `task` in `alone`.
- **No project turns it on before a measure**: DomoticsCore runs it in
  shadow, and lists it in `alone` only after 20 pull requests counted in
  [#2190](https://github.com/JN0V/workline/issues/2190), the tasks and
  the judge's answers counted apart.
- **A revert demotes it**, as any kind merged alone
  ([reverts](../engine/merge-policy.md#a-revert-demotes-its-kind)).

## Consequences

- **One judge call a push** on a task's pull request, only where
  `alone` or `shadow` lists `task`.
- **No new role, no new check**: the reviewer asks, the judge answers,
  the engine reads.
- **The auditor reads it**: the judge's answer is kept with the
  reviewer's findings judged, which its weekly sample draws; a merge
  alone is recorded as any `code`, its kind `task`.

## Not chosen

- **A path list for the toolchain** (`go.mod`, `Makefile`): language
  knowledge, partial, and the public interface and chosen values need
  judgement anyway.
- **Asking the judge in `workline follow`**: the job holding the write
  token calls no agent
  ([ADR-0034](0034-the-release-fix-follows-its-base.md)).

## Amendment 2026-12-14: task merges by the judge removed

- **Decided by:** the maintainer, 2026-12-14.
- **Why**:
  - Since [#2760](https://github.com/JN0V/workline/issues/2760) a change
    has one reader
    ([ADR-0078 §2](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
    The reviewer no longer asks the judge whether a task keeps the
    behaviour: nothing writes the judge's yes on a head.
  - So `merge: {alone: [task]}` could not work: every task waited, its
    wait saying no judge had answered.
  - `merge.shadow` was checked in the config and read by nothing.
- **Decision**: both are removed.
  - `merge.alone` lists `reader` and `contributor` only. A config
    listing `task` is refused, the run stopped, this amendment named.
  - `merge.shadow` is an unknown key: refused the same way.
  - The reviewer writes no `Behaviour kept` section, and `workline
    follow` reads no judge's yes on a task.
- **What a project does instead**: a task waits for a person's yes at
  `normal`, as before this ADR
  ([ADR-0060, amended 2026-11-03](0060-the-person-is-on-the-loop.md#amendment-2026-11-03-a-task-waits-as-a-feature)):
  the label `workline:accepted` on its pull request. At `enterprising`
  it merges by its milestone's release candidate, unchanged.
- **Brought back**, if ever, by a new ADR: a judge's answer the line
  writes again, measured before any task merges on it, as above.

## Amendment 2026-12-18: a project may list `task`

- **Decided by:** the owner, 2026-12-18
  ([#3125](https://github.com/JN0V/workline/issues/3125)).
- **Why**: the merge policy becomes routing data: `merge.alone` lists
  the kinds that merge with no person's yes, each a project's explicit
  choice. Refusing one kind there is a rule the list does not need.
- **Decision**:
  - `merge.alone` may list `task`. A task then merges once its gates
    pass, as a fix does: every gate passed, the reviewer's verdict on its
    head, no finding open that blocks or is Important. No judge is
    asked; the 2026-12-14 amendment still holds for the judge and for
    `merge.shadow`.
  - No level lists it at `normal`: a task there waits for a person's yes
    unless the project lists it. At `enterprising` it merges by its
    milestone's release candidate, unchanged.
