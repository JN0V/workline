---
sources: [tests/seams]
checked: e5e6ca76d
---
# Seam tests

A seam is where one role or unit writes what another reads. Each unit
had its tests; their agreement had none, and the line's December
failures sat there
([ADR-0078 §3](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#3-seam-tests-and-a-wider-simulator-before-any-move)).
`tests/seams/` holds one test per seam.

## What a seam test is

- **Two units, their real interfaces**: the first unit's real output is
  what the second reads. Nothing of either is mocked.
- **In process, no agent**: the fake forge or the local one, a
  repository made for the test, the roles' built-in code run by an
  engine built from the tree.
- **The real example first**: a test replays the issue's example, and
  is red before the fix.
- **Fast**: the whole folder runs in under 60 s, in CI's `test` job,
  with `go test ./tests/seams/`.

[Conformance](conformance.md) holds one case per defect, on one command;
the simulator runs the whole line over many ticks. A seam test sits
between: one handover, played once.

## The seams

| Seam | Test | State |
|---|---|---|
| 2. A role's block the branch causes reaches the developer's round | `TestBranchBlockReachesTheDevelopersRound` | red, skipped: [#2696](https://github.com/JN0V/workline/issues/2696) |
| 3. One Ready count, the line's gate and the tick's | `TestReadyIsCountedOnce` | its example red, skipped: [#2708](https://github.com/JN0V/workline/issues/2708) |
| 4. `main` merged into a red request once a tip | `TestMainIsMergedIntoARedRequestOnceATip` | green |
| 4. Never into a red `main` cannot fix | `TestMainIsNotMergedIntoARedItCannotFix` | red, skipped: [#2697](https://github.com/JN0V/workline/issues/2697) |
| 5. Every open issue is due, waiting on someone named, or done | `TestEveryOpenIssueIsDue` | its example red, skipped: [#2707](https://github.com/JN0V/workline/issues/2707) |
| 6. Each mark written is read back | `TestEachMarkWrittenIsRead` | green |

Seams 1, 7 and 8 of the record are not written yet.

## A red seam

- **Skipped by name**: a test red on `main` starts with
  `t.Skip("red: #NNNN")`, its issue. The fix removes the skip.
- **A table's guards stay on**: where one row is red, the other rows
  run.

## The marks' listing

`TestEachMarkWrittenIsRead` lists the marks from the code: each
`forge.Marker` and `forge.CallMarker` call, each literal holding
`<!-- workline:`. It follows each through the names, struct fields and
parameters it is given to.

- **Read**: a call that looks for the mark takes it, or a forge call
  takes it in its key's place (a comment edited in place, a call said
  once). In a comment's body it is only written.
- **Its own check**: `TestEachMarkWrittenIsReadCatches` plants unread
  marks (in a body, through a field, through a helper, under a key that
  only starts like a read one) and fails if one is missed.
- **Its limits**: calls and fields are told by name, not by type. Two
  structs sharing a field name share its marks. A mark the listing
  cannot follow fails the test, which names the call to add to its
  lists.
