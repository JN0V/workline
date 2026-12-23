---
sources:
  - roles/developer/code/conflict.go
  - roles/developer/code/behind.go
  - internal/line/landing/uptodate.go
  - internal/runner/ownbranch.go
  - internal/runner/apply.go
  - internal/line/landing/code.go
  - roles/developer/code/review.go
checked: bf0254ca8
verified: agent:claude-code
---
# A pull request behind main

```mermaid
flowchart LR
  refused["<b>Its merge</b><br/>the policy says yes,<br/>main moved"]
  said["<b>follow</b><br/>says it behind"]
  clean["<b>Developer</b><br/>merges main in,<br/>proves it, pushes"]
  round(["Developer's agent<br/>a conflict, or a red"])
  person["<b>A person</b><br/>one round failed"]
  check["<b>A project check red</b><br/>main ahead"]
  refused --> said --> clean
  check --> clean
  clean --> round --> clean
  round --> person
```

Another request merged first, and this one no longer merges
([ADR-0067](../../../docs/adr/0067-a-role-request-behind-main-merges-main-in.md)).
`main` is merged in, never rebased: no commit loses its id, nothing is
force-pushed. Keeping the branch current is its developer's; the engine
merges nothing in, it only says the branch is behind
([ADR-0078, decision 12](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation)).

## When

- **When the policy would merge it** (`workline follow`): the
  developer's request, its verdict passed, accepted or a fix.
- **Its verdict red, its head behind `main`**: `follow` merges nothing
  into it, whatever blocks it. Merging clean, it is said behind, as
  below, and the developer's round brings it up to date once: a red
  `main` fixes goes. Its head the developer's merge of `main` already,
  still red, it is said behind with no round, never merged into again as
  `main` moves ([#2697](https://github.com/JN0V/workline/issues/2697)):
  that merge known by its two parents, the second in `main`, and the
  developer's trailer, clean, its red fixed or its conflict settled.
  In conflict, it is said for the merge round, as below.
- **A project check red, its head behind `main`**, merging clean, and
  nothing else asked: `main` may have fixed that check since the branch
  was cut, and no forge's rule holds it behind. The developer's round
  brings it up to date first, as below, before it asks the red check;
  the checks run again on the merge. Once a check: with `main` merged
  in for it already, still red, the check is asked, `main` not merged in
  again as it moves, until a person sends the issue back. A merge made
  for anything else (the one the branch started on, a conflict's, a
  person's) does not count.
  - **Its merge's tests not run whole** (a timeout): nothing is pushed;
    the round says so and asks the red check as any.
  - **Its merge proven red with no agent**: a run with no agent asks
    nothing more of it; a run with one proves it again and has it
    fixed, as below.
  - **A merge round failed at this head**: no other at that head; sent
    back, `main` is merged in again if it merges clean. In conflict,
    the merge round takes it first (below), once: a person settles it.
- **Up to date again**: once its head holds `main`, by whoever merged
  it, a comment that said it behind says it up to date; a conflict's
  comment is left as it is.
- **In conflict**: git's merge of `main`, in memory, meets a conflict.
  Said on the request and its issue, in the refused merge's comment
  (`**Not merged: it conflicts with main**`), the files named; edited
  when the round fails.
- **In conflict, nothing said yet**: `main` moved into the developer's
  request since its last round. The reconciler finds the merge round
  due all the same, from git's merge of `main`.
- **Clean, held by the forge** (a base that must be up to date), or
  **clean, on the local forge, `main` having changed one of its files**
  (no check runs on `main` there,
  [#1370](https://github.com/JN0V/workline/issues/1370)): `follow` says
  it behind, `**Not merged: behind main**`, its record in the comment.
  The developer's next round brings it up to date (below).
- **Never**: a green request that merges clean, the forge not holding
  it: it merges as it is, nothing pushed to it; on the local forge, only
  when `main` changed none of its files.
- **Its round failed**: said behind with no round, a person's; in
  workline's own merge queue, passed over.

## Brought up to date, clean

- **No agent**: the developer's own code merges `main` in, a merge
  commit, the branch's head first, and runs the whole test command on
  it; a red on `main` too is not counted
  ([proof](proof.md#the-bases-reds)).
- **Green**: pushed with no force; the checks and the reviewer read the
  new head, then the policy weighs it again.
- **Red**: its agent is asked, its worktree on the merge, to make the
  tests green. It may edit its branch's own files and those `main`
  changed, nothing else. Proven again and pushed; a red still there is
  the next round's ([below](#a-red-on-the-merge)).
- **Red, no agent**: nothing pushed; its record keeps the head and
  `main` proven red, so a run with no agent does not run the tests
  again on the same merge. A new head, a new `main` or a run with an
  agent proves it again.
- **Not run whole** (a timeout): nothing pushed, tried again at the
  next round.

## The merge round

- **Due at the next reconcile**, before any review finding.
- **With no agent**: it says the conflict waits, merges nothing and
  records nothing; the next run with an agent takes it at the same head.
- **Its worktree**: the branch's head with `main` merged in, git's
  markers in the files in conflict.
- **Its task**: settle each conflict, keeping both changes; then fix
  what its own change makes wrong in a file `main` changed since the
  branch forked (a doc `main` added that still states what the change
  removes). Nothing else: an edit to any other file is refused
  (`beyond-the-conflict`); a frozen test is the tester's, by an
  objection. The files `main` changed are listed in its task, and those
  it edited are named in the round's comment for the reviewer
  ([ADR-0067's amendment of 2026-12-10](../../../docs/adr/0067-a-role-request-behind-main-merges-main-in.md#amendment-2026-12-10-the-round-fixes-what-main-made-wrong)).
- **Its note**: a line a file, how it settled it, in its answer, never
  a file it writes; said in the round's comment on the request
  ([#1371](https://github.com/JN0V/workline/issues/1371)).
- **The engine commits it**, two parents, the branch's head first:
  - no marker left in the files in conflict;
  - the whole test command run on the merge, both requests' tests in
    it: a red on `main` too not counted, said in the
    round's comment ([proof](proof.md#the-bases-reds));
  - pushed with no force, red or green; the checks and the reviewer
    read it next.

## A red on the merge

- **Pushed, said**: a test red on the merge and not on `main` is named
  in the round's comment, as the next round's to fix.
- **The next round is asked it**, as a review finding, from the
  developer's record; asked again until a proof shows it green.
- **A frozen test** red is the tester's: the round is told so, and
  objects to it on the tester's Draft, never editing it. Once the
  tester answers, the next round is told to follow that answer.
- **A round with no fix for it**, nor an objection: its issue is blocked
  for a person, the test named. Nothing is asked while it waits; moved
  back to ready at the head where it was blocked, the next round is
  asked the test again. A person's commit on the branch since ends it:
  the line runs on that head, as on any other.
- **The round cap holds**: at it, the issue goes to a person. The
  request lists all the rounds still ask; the issue names the tests
  the merge left red.

## Markers left: one round only

- **Markers left, or edits that do not apply**: nothing pushed, its
  issue blocked for a person, the reason on the request and the issue.
- **The person**: merges `main` into the branch, settles it, pushes;
  never a rebase. Then moves the issue back by its label.
- **A person's yes** covers the head it was given on: a settled merge is
  a new head, asked again; a clean merge with no agent keeps it.
