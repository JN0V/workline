---
sources: [tests/seams]
checked: 624716770
verified: agent:documentalist
---
# Seam tests

A seam is where one role or unit writes what another reads. Each unit
had its tests; their agreement had none, and the line's December
failures sat there
([ADR-0078 §3](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#3-seam-tests-and-a-wider-simulator-before-any-move)).
`tests/seams/` holds the tests of each seam.

## What a seam test is

- **Two units, their real interfaces**: the first unit's real output is
  what the second reads. Nothing of either is mocked.
- **In process, no agent**: the fake forge or the local one, a
  repository made for the test, the roles' built-in code run by an
  engine built from the tree.
- **Fast**: the whole folder runs in under 60 s, in CI's `test` job,
  with `go test ./tests/seams/`.

[Conformance](conformance.md) holds one case per defect, on one command;
the simulator runs the whole line over many ticks. A seam test sits
between: one handover, played once.

## Each seam: its normal hand-off, then its incidents

- **`TestSeamN_Normal…`**: the hand-off as it works every day. Green.
- **`TestSeamN_Incident…`**: a real failure of that hand-off, replayed
  from its issue's example. Red before its fix.

| Seam | Normal hand-off, green | Incident |
|---|---|---|
| 1. A person's comment against the merge hold and the round due | a send-back: a round, the merge held, the files held; answered, all three let go | a send-back quoting a marker name ([#2669](https://github.com/JN0V/workline/issues/2669)); an answered one keeping its files ([#2670](https://github.com/JN0V/workline/issues/2670)): both green since their fixes |
| 2. The documentalist's word on a pull request reaches the developer's round | a page the change takes over its budget: warned, no round | a doc's `checked` naming a branch commit: said, never red ([#2696](https://github.com/JN0V/workline/issues/2696)): green since its fix |
| 3. One Ready count, the line's gate and the tick's | room for both, or for neither | 15 of 22 waiting on a claim ([#2708](https://github.com/JN0V/workline/issues/2708)): green since its fix |
| 4. A role's block against the merge of `main` | a red request behind `main`: the engine says it behind and merges nothing; the developer's round merges `main` in, once | red on its own branch's doing, `main` merged in at each move ([#2697](https://github.com/JN0V/workline/issues/2697)): green since its fix |
| 5. Every open issue is due, waiting on someone named, or done | the tick's backlog run, or the event's role, takes it | a person's answer on an Urgent issue with no state ([#2707](https://github.com/JN0V/workline/issues/2707)): green since its fix |
| 6. Each mark written is read back | the developer's record read back, a person's quote of it not | none yet; the listing below finds no mark unread |

Seams 7 and 8 of the record are not written yet.

## A red seam

- **Skipped by name**: a test red on `main` starts with
  `t.Skip("red: #NNNN")`, its issue. The fix removes the skip.
- **The normal hand-off stays on**: it runs whatever the incident's
  state.

## The marks' listing

`TestSeam6_EachMarkWrittenIsRead` lists the marks from the code: each
`forge.Marker` and `forge.CallMarker` call, each literal holding
`<!-- workline:`. It follows each through the names, struct fields and
parameters it is given to.

- **Read**: a call that looks for the mark takes it, or a forge call
  takes it in its key's place (a comment edited in place, a call said
  once). In a comment's body it is only written.
- **Its own check**: `TestSeam6_ListingCatchesPlantedMarks` plants
  unread marks (in a body, through a field, through a helper, under a
  key that only starts like a read one) and fails if one is missed.
- **Its limits**: calls and fields are told by name, not by type. Two
  structs sharing a field name share its marks, so a common field name
  can hide an unread mark. A mark the listing cannot follow to any
  reader fails the test, which names the call to add to its lists.
