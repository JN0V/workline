# ADR-0067: A role request behind main merges main in

- **Status:** accepted (2026-11-11), built by
  [#1353](https://github.com/JN0V/workline/issues/1353)
- **Date:** 2026-11-11
- **Decided by:** a panel of three independent agents, in consensus
  (the maintainer's rule: consensus acts)
- **Extends:** [ADR-0041] (`follow` merged the base into a branch, never
  a rebase; removed by [ADR-0051] but for the recognition of its merges)
  and [ADR-0042] (the engine merges by the project's policy, which left
  "up to date" to a later decision)
- **Builds on:** [ADR-0013] (what was judged is not asked again),
  [ADR-0054] (the developer's review loop), [ADR-0055] (frozen tests and
  objections); principles 1, 6, 12
- **Research:** [merge-conflicts.md](../research/merge-conflicts.md)
- **Amended:** 2026-12-13, a red request is said behind, never merged
  into ([below](#amendment-2026-12-13-2697-a-red-request-is-said-behind-never-merged-into))

## Context

- **Two role requests change the same file; one merges; the other
  conflicts with main, and nothing brings it up to date.** The V1
  acceptance round 2 ([#1266]) lost TG-2 (Kotlin) and DC-3 (C++) to it.
- **What happened instead:**
  - `follow` said `rebase … on it`, in its own output only.
  - A round asked by a person copied main's code in a one-parent commit:
    `git merge-tree` still saw the conflict, and each next round listed
    more of main's files beyond the Scope, 7 by round 3.
  - Another round wrote no fix: the agent may not commit.
- **The engine already has the pieces**: git's merge in memory
  (`git merge-tree`), its own commits on a role's branch, a review round
  starting from a commit it prepares, the reviewer diffing from the
  merged-in tree ([ADR-0013]'s amendment).

## Decision

**When the merge of a role request is refused because it conflicts with
its base, the engine merges the base in.** A merge, never a rebase: no
history rewritten, no force-push; the tester's and the reviewed commits
keep their ids.

### When: lazy, for V1

- **Only when the policy would merge it** and git's merge of the base
  meets a conflict, or, clean, when the forge holds it behind its base.
  The same on every forge (local, GitHub, GitLab): plain git; on the
  local forge, a clean merge is proven first
  ([amended](#amendment-2026-11-11-1370-on-the-local-forge-a-clean-merge-is-proven)).
  A developer request red or in conflict is also brought up to date
  ([amended](#amendment-2026-11-16-1676-a-red-or-conflicting-developer-request-takes-main)).
- **Not chosen for V1: eager.** Updating every request behind main at
  each push to main runs every request's checks for nothing in conflict.
  Deferred after V1.

### Clean: the engine alone

- **Merged clean**: a two-parent merge, the branch's head first, the base
  second; committed by the engine, no agent, 0 tokens; pushed as a
  fast-forward, never forced.

### In conflict: one developer round

- **Said on the request and its issue** by `follow`, in the refused
  merge's one comment ([#1354]): the files named, and a record the
  round reads, the head and the base it was read at; edited when the
  round fails.
- **A round is due** (the reconciler's): it starts from the branch's head
  with the base merged in, git's conflict markers in its files.
- **Its task: settle the markers only**, keeping both intents. An edit
  to another file is refused; a frozen test is never touched: a conflict
  in one goes to the tester's objection path.
- **The agent never commits.** The engine checks no marker is left, then
  makes the commit from the tree, two parents (`commit-tree -p head -p
  base`, no merge state in a checkout), and pushes it with no force.
- **The proof runs on the merge**: the whole test command, both requests'
  frozen tests in it. Red, it is not pushed.
- **One failed round stops**: markers left, edits that do not apply, or
  the tests red: nothing pushed, the issue blocked for a person, said on
  the request and the issue. No second round at that head.

### Then: as any new head

- **The checks run again and the reviewer judges the settlement**: its
  diff starts from the merged-in tree, so it reads the branch's own
  change and how the conflict was settled, none of main's code; earlier
  verdicts stand ([ADR-0013]).
- **The Scope is read from the merge base** (`main...head`): main's own
  files never count as beyond the Scope.

## Consequences

- **TG-2's and DC-3's case merges with no person's act**, when the round
  settles it; a person settles the rest, told where.
- **A person's yes covers the head it was given on** ([ADR-0042]): the
  engine's clean merge keeps it (its tree is git's own merge); a round's
  settlement is a new head, and the yes is asked again.
- **Code that read the round's start as one commit** reads the merge
  instead: the round's proof, its edits' base and the clean-checkout run
  (#1349) work on the merge's tree; a conformance case guards a merge
  that would drop main's side.
- Conformance: merge/local-conflict-merged-in-by-a-round,
  merge/behind-held-merged-in-clean,
  developer/merge-round-dropping-main-not-pushed,
  developer/merge-round-markers-left-stops.

## Amendment (2026-11-11, [#1370]): on the local forge, a clean merge is proven

- **The gap**: the local forge holds no branch behind and runs nothing
  on `main`. V1 round 3 merged TG-2's `!6`, green on an older `main`,
  after `!5` changed the same file: no test ran on what landed. On
  GitHub or GitLab, `main`'s own run is the net ([ADR-0042]'s 2026-10-21
  amendment); here there is none.
- **When**: the policy would merge a role request of the local forge,
  behind `main`, merging clean, and `main` changed one of its files
  since they parted. Its files untouched by `main`, it merges as it is.
- **What**: the engine's clean merge as above, a commit apart; the
  test command runs whole on it, on a fresh checkout, no agent, 0
  tokens; the developer's `proof-seconds` bound it.
  - **Green**: the branch moves to the merge, never forced; the next
    reconcile's line reads it as any new head, then the policy merges
    it. A person's yes stays, as for any clean merge of the engine.
  - **Red**: nothing moves, nothing merges; said on the request and its
    issue, the tests named. Not run again until the head or `main`
    moves.
  - **Not run whole** (a timeout, no test command): the same, said so,
    and tried again at the next `follow`.
- **A merge of `main` a person made**: the head holds `main`, up to
  date: not proven here, the line reads it as any person's commit.
- **The review it needs**: the engine's own clean merge adds no line to
  read, its tree git's merge of its parents (`OwnMerge`). A fix merging
  alone needs the reviewer's verdict on the head it merged into, not on
  the merge: the same on every forge.
- **Not chosen**: proving every request behind `main`, its files
  untouched by it (the issue's scope; a clash across files stays
  `main`'s to say, as on a forge); a developer round on a red merge.

Conformance: merge/local-behind-same-file-proven,
local-behind-merged-red-held, local-behind-other-files-merges.

## Amendment (2026-11-16, [#1676]): a red or conflicting developer request takes main

- **The gap**: "only when the policy would merge it" left two requests
  stuck. One, in conflict since `main` moved, had no green check, so the
  policy was never asked and no round came. One, red on a role's bug
  fixed on `main` since, held a head without the fix; nothing ran its
  checks again.
- **In conflict, nothing said yet**: the reconciler finds the
  developer's merge round due from git's merge of `main`, with no
  refused merge recorded first. Still one round a head.
- **Red, behind `main`**: the engine's clean merge, as above, on any
  red verdict, not only a time budget ([#1513]): pushed by the engine,
  never a person's token; the checks run again. Once a tip of `main`:
  a head that holds it is not merged again.
- **With no agent**: the round says the conflict waits and records
  nothing, so a later run with an agent takes it. The reconciler's
  listing, run with no agent, cannot tell which run will have one.
- **Not changed**: a green request that merges clean is not brought up
  to date ([ADR-0051], cut 2); the eager update of every request behind
  `main` stays deferred.
- **Its cost**: a red request whose cause `main` did not fix runs its
  checks once more each time `main` moves.

Conformance: merge/local-conflict-no-agent-then-agent.

## Amendment (2026-12-10): the round fixes what main made wrong

Proposed on [the course re-read, path
4](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md#3-paths-to-g2-by-expected-gain-per-effort);
the maintainer decides by merging it.

- **Why**: main may bring a file the branch's change makes wrong, with
  no conflict: a doc added on main that still states what the change
  removes. "An edit to another file is refused" left the round unable
  to fix it, and the pull request merged with the doc wrong
  ([developer act, not fault](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/developer-act-not-fault-2026-12.md#per-case)).
- **The fence, in code**: the files in conflict, and the files the base
  changed since the branch forked from it (`git diff` from their merge
  base, deletions left out). Any other file is still refused,
  `beyond-the-conflict`.
- **The choice, in the prompt**: the task lists main's files and asks
  to fix only what the change makes wrong in them; no new work.
- **Said**: the files it edited beyond the conflict are named in the
  round's comment, for the reviewer, who reads them in its diff.

## Amendment (2026-12-13, [#2697]): a red request is said behind, never merged into

Decided by the maintainer, [ADR-0078's decision
12](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation):
keeping a branch current is the developer's, in its merge round; the
engine only says the branch is behind.

- **Why**: the engine merged `main` blind. Pull request #2625, red on
  its own branch's `checked`, had `main` merged in 11 times from
  2026-12-02, its checks run each time, the red the same; nothing said
  on it but `verdict-red` in a log.
- **A request its line blocks, behind `main`**: the engine merges
  nothing into it, whatever blocks it, on every forge.
  - **Merging clean**: `follow` says on the request, in one comment
    edited as `main` moves (the refused merge's, amended below), that
    its head lacks `main`'s commits, at which tip, and that keeping it
    current is its developer's. The run's `verdict-red` finding says it too.
  - **In conflict**: said as the refused merge says it, for the
    developer's merge round, as before.
- **No cause read**: [#2697] proposed telling a block the branch causes
  from one `main` may fix. Nothing is merged in either case, so nothing
  needs telling them apart: no guess in the engine (principle 15).
- **Superseded**: [#1676]'s "Red, behind `main`" and "Its cost", and
  [#1513]'s merge of `main` for a block. The two other scenarios of
  [#2697] ("main may fix it", "unsure": merged once per tip) give way
  to the decision: said, not merged.
- **Not changed here**: the clean merge when the policy would merge
  (the forge holding it behind; on the local forge, proven first,
  [#1370]), and the merge round on a conflict.
  - **Why**: the developer's merge round takes a conflict only. Moved
    before it can take a clean merge, a request the forge holds behind
    would wait with nobody to update it. That move is the developer's
    lot, after its report
    ([ADR-0078's decision 8](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-rules-role-by-role)).

Conformance: merge/local-blocked-behind-main-said-not-merged and
merge/local-blocked-by-its-branch-said-not-merged, since renamed
`…-merged-by-the-developer` and `…-merged-in-once` (amended below).

## Amendment (2026-12-13, decision 12): the developer keeps its branch current

[ADR-0078's decision 12](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation),
the part the amendment above left: the clean merge when the policy
would merge moves from the engine to the developer.

- **The engine only says it**: a developer's request behind `main`,
  merging clean, the forge holding it (or, on the local forge, `main`
  having changed one of its files, [#1370]), is said
  `**Not merged: behind main**` in the refused merge's comment, its
  record in it: the conflict's (`workline:conflict head=… base=…`),
  read by the same round, git's merge telling a conflict from a clean
  merge. No new marker nor rule code (ADR-0078 §12): the finding is
  `merge-refused`. Nothing is pushed. The own merge queue picks its
  head the same way: the one said behind.
- **The developer's round brings it up to date**, due at the next
  reconcile:
  - its own code merges `main` in, a two-parent commit, the branch's
    head first, and runs the whole test command on it, reds on `main`
    too not counted;
  - green: pushed with no force, no agent asked;
  - red: its agent is asked, its worktree on the merge, to make the
    tests green, editing its branch's own files and those `main`
    changed; proven again, pushed only green;
  - not settled: its issue blocked for a person, as a conflict's round.
- **Superseded**: the amendment of 2026-11-11 ([#1370]): the engine no
  longer proves a merge itself; "Not changed here" above.
- **A red request** (its line blocks it), behind `main` and merging
  clean, is said the same way, its record for the same round: a red
  `main` fixes goes (the review of the engine lot, finding 1). Once
  only: a head that is the developer's merge of `main` already, still
  red, is said behind with no record, never merged into again as `main`
  moves ([#2697]'s eleven merges). That merge is known by its two
  parents, the second in `main`, and the developer's trailer, whatever
  its tree: clean, its red fixed by the agent or its conflict settled.
- **Unchanged**: a conflict, said for the merge round; a green request
  the forge does not hold, merged as it is, but on the local forge one
  whose files `main` changed, said behind as above.
- **The queue passes over** a head whose developer's round failed at
  it: still said `merge-refused`, a person's now, no new rule code.
- **Left as it was**: the reconciler still merges `main` into a
  developer's branch whose checks never ran
  ([#1719](https://github.com/JN0V/workline/issues/1719)), a push that
  brings them back, not a branch kept current; it may move to the
  developer later.

Conformance: merge/behind-held-said-for-the-developer,
merge/local-blocked-behind-main-merged-by-the-developer,
merge/local-blocked-by-its-branch-merged-in-once,
merge/local-blocked-by-its-branch-fixed-merge-once,
merge/blocked-merge-of-main-known-on-a-stale-clone,
merge/queue-head-failed-behind-round-next-updated,
merge/local-behind-same-file-merged-by-the-developer,
merge/local-behind-merged-red-fixed-by-the-agent.

## Amendment (2026-12-23, [#3255]): a red project check behind main merges main in first

- **Why**: a developer's request, its verdict passed, a project check
  red, behind `main` and merging clean, on a base with no "up to date"
  rule, was neither red for the line nor held by the forge: nothing
  said it behind. Its round asked its agent the red check, which `main`
  had fixed since the branch was cut; the agent had nothing to change,
  and its issue went to a person, to bring the branch up to date.
- **The developer's round finds it itself**: a project check red,
  nothing else asked, its head behind `main` as its clone holds it and
  merging clean (in conflict, the merge round takes it first): the
  round brings it up to date as above, before it asks the red; the
  checks run again on the merge. No record of `follow`'s, no new marker
  nor setting: the round reads its head, `main` and git's merge.
- **Once a check**: the record keeps, among the keys of what its rounds
  asked (`seen`), each red check `main` was merged in for
  (`behind|checks|<name>`), once that merge is pushed. Still red, it is
  asked, `main` not merged in again as it moves, even past a fix pushed
  on that merge: at most one such merge for each check's name.
- **The branch's own history does not say it**: a merge of `main` made
  for anything else tried nothing for this red. The one the branch was
  born with (its Draft behind `main` at the pick, [#1941]), a
  conflict's, a person's "Update branch".
- **A person's send-back** asks for one more try: `main`, ahead, is
  merged in again, after a merge round that failed at that head too
  (its record's `conflict`) when `main` merges clean; in conflict, the
  merge round's one round holds, a person settles it. It ends as any
  round's: the issue in Doing, the record saying it came back.
- **Proven red with no agent** at the same head and `main` (its
  record's `red-merge`): a run with no agent asks nothing more of it,
  as decision 12's round behind `main`; a run with one proves it again
  and has its agent fix it.
- **Its merge not proven** (its tests not run whole, a timeout):
  nothing pushed, said in the run's findings, and the red asked as
  before, its head kept in the record: the next run at that head
  proves no merge again.
- **Not chosen**: `follow` saying it behind on a red check. It reaches
  a red check only where the policy would merge it, and races the round
  the check's end wakes.

Conformance: developer/red-check-behind-main-merged-in-first,
developer/red-check-after-main-merged-in-asked,
developer/red-check-after-main-merged-in-and-a-fix-asked,
developer/red-check-behind-main-merge-unproven-asked,
developer/red-check-on-a-branch-born-behind-main-merged-in,
developer/red-check-after-an-older-main-merged-in,
developer/red-check-sent-back-main-merged-in,
developer/red-check-sent-back-red-merge-fixed,
developer/red-check-sent-back-main-merged-in-again,
developer/red-check-red-merge-of-no-agent-fixed-by-one,
developer/red-check-red-merge-of-no-agent-waits,
developer/red-check-sent-back-after-a-failed-merge-round,
developer/red-check-sent-back-still-in-conflict-asked,
developer/red-check-is-a-round (a head that holds `main`: unchanged).

## Amendment (2026-12-18, [#2556]): a red merge is pushed, the next round fixes it

The maintainer's decision of 2026-12-03, on [#2556].

- **Why**: a merge round that settled its conflicts but turned a test
  outside them red pushed nothing, its issue blocked for a person: the
  round may not edit that test, and no round after it was asked.
- **Pushed, its red said**, as a review round pushes its own red: the
  round's comment and its proof's finding name the tests; a red on
  `main` too is not counted. The same for a round behind `main` whose
  agent's fix leaves the merge red.
- **The next round is asked them**, as a finding, from the developer's
  record: the merge's own reds, then those still red after a round
  asked them, read from the last round that proved its head. A frozen
  one is the tester's, by an objection; once the tester answers, the
  round follows that answer. A round with no fix for them, nor an
  objection, blocks the issue for a person, as a red check does:
  nothing asked while it waits, asked again once a person sends it
  back at the head where it was blocked; a person's commit since ends
  it, the new head proven by the project's checks, as any head is. The
  round cap holds, its hand-off naming the tests on the issue.
- **Unchanged**: markers left, or edits that do not apply, push
  nothing, a person's; an edit beyond the conflict and `main`'s files
  is refused. "A loop of rounds", below, is still not chosen: the
  merge round is one, the rounds after it review rounds.

Conformance: developer/merge-round-red-pushed-next-fixes,
developer/merge-round-red-held-sent-back-asked-again,
developer/merge-round-red-fixed-by-a-person-not-asked,
developer/merge-round-red-refused-edit-still-refused,
developer/merge-round-red-frozen-test-objected,
developer/merge-round-red-stays-past-the-cap,
developer/merge-round-dropping-main-red-pushed (was
merge-round-dropping-main-not-pushed),
merge/local-behind-red-edit-elsewhere-refused.

## Not chosen

- **A rebase**: rewrites the reviewed and the tester's commits, and
  needs a force-push.
- **The agent merges by itself**: it may not commit, and its copies of
  main became one-parent commits git still saw in conflict.
- **A loop of rounds**: one failed settlement goes to a person.

[ADR-0013]: 0013-what-was-judged-is-not-asked-again.md
[ADR-0041]: 0041-workline-settles-its-own-lines-when-the-base-moves.md
[ADR-0042]: 0042-the-engine-merges-by-the-projects-policy.md
[ADR-0051]: 0051-a-check-sits-where-its-catch-is-worth-its-cost.md
[ADR-0054]: 0054-the-developer-takes-a-ready-issue-to-a-pull-request.md
[ADR-0055]: 0055-the-tester-writes-the-acceptance-tests-before-the-code.md
[#1266]: https://github.com/JN0V/workline/issues/1266
[#1354]: https://github.com/JN0V/workline/issues/1354
[#1370]: https://github.com/JN0V/workline/issues/1370
[#1513]: https://github.com/JN0V/workline/issues/1513
[#1676]: https://github.com/JN0V/workline/issues/1676
[#1941]: https://github.com/JN0V/workline/issues/1941
[#2556]: https://github.com/JN0V/workline/issues/2556
[#2697]: https://github.com/JN0V/workline/issues/2697
[#3255]: https://github.com/JN0V/workline/issues/3255
