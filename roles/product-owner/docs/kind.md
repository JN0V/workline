---
sources: [roles/product-owner/code/acts/kind.go, roles/product-owner/code/backlog.go, roles/product-owner/code/kinds.go, roles/product-owner/role.yaml]
checked: cf8d4d9f
verified: human:JN0V
---
# The kind it sets

Part of [the product owner](../README.md). An issue's kind is the
forge's
([ADR-0039](../../../docs/adr/0039-issue-sections-are-read-by-meaning-the-kind-is-the-forges.md#c-the-role-sets-the-kind-label)):
bug, feature or task, read from its labels.

```mermaid
flowchart LR
  read["<b>An issue read</b><br/>no kind label"] --> act["<b>kind</b><br/>bug, feature, task"]
  act --> label["<b>The label</b><br/>the project's own"]
  label --> merge["<b>The merge</b><br/>told by it"]
```

## Why it matters

- **A bug's fix merges by the policy** once a test that failed on the
  base proves the bug; **a feature or a task waits** for a person's
  yes at `normal`: a `task` set here merges alone only where the
  project lists `task` in `merge.alone`
  ([ADR-0060](../../../docs/adr/0060-the-person-is-on-the-loop.md#4-a-person-validates-by-the-issues-kind),
  [the developer's merge](../../../docs/engine/merge-policy.md#the-developers-code)).
- **An issue with no kind** waits for a kind label (`bug`, `enhancement`,
  `task`), even at `enterprising`.
- **At `merge: {autonomy: enterprising}`**, a feature merges alone too:
  made ready, it is put in the next open milestone, whose release
  candidate a person tries
  ([the release candidate](../../../docs/release-candidate.md)).

## What it does

- **On each issue it reads with no kind label**, the agent proposes
  `kind`: `bug`, `feature` or `task`, and why. The task names each
  such issue: "Kind: none yet — propose `kind` on #888".
- **A bug is something that exists and is wrong**, by its own
  contract: code, a doc, an output, a message or a test; a wrong doc or
  output is a bug, even when no user sees it
  ([#1020](https://github.com/JN0V/workline/issues/1020)). A `task`
  changes no behaviour and fixes nothing wrong.
- **An answer that gives none** is said in the run, `kind-missing`,
  never silent; the light read below gives it its kind
  ([#895](https://github.com/JN0V/workline/issues/895)).
- **The label**: the first of the project's names for that kind it
  has; none, the first name, created by the forge as it labels.

  | Kind | Names read and set, the first the project has |
  |---|---|
  | bug | `bug`, `fix`, `type::bug`, `kind/bug` |
  | feature | `enhancement`, `feature`, `type::feature`, `kind/feature` |
  | task | `task`, `chore`, `type::maintenance`, `kind/task` |

- **`kinds`** names the project's own list per kind
  ([settings](settings.md)).
- **Said on the issue**, in the role's one comment: "Labelled `bug`, a
  bug. Wrong? Change the label; the role does not set it again."
- **By level**: `normal` sets 10 a run, `enterprising` 20, `cautious`
  proposes it on the issue.

## Issues it read before

An issue read before the act existed is not read again until it
changes. A light read gives it a kind
([#878](https://github.com/JN0V/workline/issues/878)):

- **What the agent reads**: each title and its whole body, never its
  code nor its comments: a chore's first lines may hide a defect.
- **Which issues**: open, no kind label, no kind the role set before,
  not set aside. First those a merge waits on: a developer on it
  (`workline:developing`), then ready or at its tests
  (`workline:needs-tests`); then the backlog's order.
  Gardening runs only, never a run woken for one issue.
- **How many**: a pace on reading, never a cut on the kinds it sets:
  the act's `weigh-at`, less the issues read in full this run with no
  kind, is what one run's task holds; the others, named in the summary,
  are read at the next runs, first those a merge waits on. None while
  the act is `off`.
- **One call**: beside the full read when there is one; else a task of
  its own, `kind`, with a short instruction
  ([prompts/tasks/kind.md](../prompts/tasks/kind.md)). It answers `kind` or
  `note` only; anything else is dropped, said.
- **More than a kind**: an issue that asks more — whether it is worth
  doing, a closing to weigh — gets `full: true` on its `kind`; it is
  read in full at a later run
  ([ADR-0078](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
- **Its cost**, by the engine's estimate on a real backlog: alone, with
  its short instruction, about a quarter of what the full instruction
  costs
  ([measures](../../../docs/research/token-costs-measured.md#product-owner)).

## A person's kind holds

- **A person's label is never swapped**: an issue a kind label of a
  person's tells keeps it (`kind-kept`), checked again just before the
  label is put.
- **The role's own `task` guess may be corrected, once**: the label it
  set is kept in the issue's state; while it is still on the issue, a
  later full read told "the role's own guess" may propose another kind:
  its label comes off, the new one goes on, and the state says
  `kind: bug, corrected`: never swapped again. Its own `bug` or
  `feature` is kept: a feature turned bug would merge with no person's
  yes.
- **A person's change or removal is never undone** (`kind-kept`,
  `kind-once`).
- **A bug a person labelled is never turned into a feature**: not by
  the role, and not when its bug is not reproduced ([the tester's
  hand-over](../../tester/docs/proof-kinds.md#a-bug-not-reproduced)).

## Not yet

- **GitHub's issue types** are not read: the labels only.
- **`undone-weigh-at`** does not count a kind a person changed.
- **The merge** reads the names above, not the project's `kinds`.
