---
sources:
  - roles/developer/code/review.go
  - roles/developer/code/widen.go
  - roles/developer/code/rewrite.go
  - internal/line/issue/devmark
checked: 4478a894
verified: agent:claude-code
---
# A round with no fix pushed

A review round ([the review loop](review-loop.md)) that pushes no fix
would leave its pull request as it is, nothing asked again at its head.
It waits for the tester, or blocks its issue for a person.

```mermaid
flowchart LR
  round(["A round<br/>no fix pushed"])
  tester["<b>Tester</b><br/>an objection"]
  person["<b>A person</b><br/>nothing else moves"]
  round --> tester
  round --> person
```

## A fix beyond the Scope

The issue's Scope is a hint, not a fence
([ADR-0065, change 2](../../../docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md#2-scope-as-paths-a-hint-not-a-fence)):
a round's fix in a file beyond it is made there and pushed, never asked
of the product owner.

- **Its reason**: one line in `.workline/beyond.yaml`, as for the first
  step ([beyond the Scope](bounds.md#beyond-the-scope)).
- **Listed**: in the pushed commit's message, under `Beyond the Scope:`,
  where the reviewer's `intent` lens reads it with the commits not
  reviewed yet; in the round's comment; in the record.
- **Before**: such a round asked the product owner to widen the Scope
  and blocked its issue ([#921](https://github.com/JN0V/workline/issues/921));
  an issue still blocked by such an ask is read as before.

## A reviewer's block it does not fix

A round pushes no new head, so the reviewer is not asked again: a block
its agent holds wrong, or cannot fix, would leave the pull request as
it is.

- **Silent, asked once more**: an answer with no fix, no note and
  nothing listed is asked again in the same run, told to fix the block
  or say why it cannot or why it is wrong; one that says why goes on at
  once. An agent that failed is not asked again.
- **The issue goes `workline:blocked`, for a person**: its comment names
  the findings and the agent's note.
- **Unless** a red check, a frozen test or an objection holds it: those
  are settled below.
- **The finding right**: a person fixes the code, then moves the issue
  back to ready.
- **The finding wrong**: a block stands until a commit answers it
  ([the reviewer's verdict](../../reviewer/docs/verdict.md#a-block-stands-until-a-commit-answers-it)).
  Moved back as it is, the next round is asked it again at the same
  head, and its agent may hold it wrong again. A person merges where
  the forge lets them, or sets the reviewer's lens to `warn`
  (`ai-findings`).

## A red check it does not fix

A project check is asked once a head, and so is a test its merge of
`main` left red ([behind main](conflict.md#a-red-on-the-merge)): a
round on it that keeps no fix would leave the pull request red,
nothing asked again.

- **Silent, asked once more**: an answer with no fix, no note and
  nothing listed is asked again in the same run, told to fix the check
  or say why it cannot; one that says why goes on at once. An agent
  that failed is not asked again.
- **The issue goes `workline:blocked`, for a person**: its comment names
  the checks, the agent's note, where its objections to frozen tests
  went, and the end of the check's log.
- **Unless it objected**: its objection waits for the tester, below.
- **A person** fixes the check or the test, or re-runs a flaky check,
  then moves the issue back to ready: the next round
  runs at the same head, the check, or the merge's red, asked again.
  After a person's commit on the branch, the merge's red is not asked:
  the line runs on the new head.

## A finding against a frozen test

A review finding whose fix turns a frozen test red is the tester's to
settle, never the round's to force
([#987](https://github.com/JN0V/workline/issues/987),
[ADR-0059](../../../docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-04-an-objection-waits-for-the-tester-a-green-head-is-kept)).

- **Its agent is told**: never undo the code a frozen test needs; object
  to the test.
- **A green head is kept**: its last proof green, no red check asked. A
  fix the proof finds red on a frozen test is not pushed. A red test is
  a frozen one when one of its names (a test's, a subtest's) is a frozen
  file's name or a word in it.
  Red on its own tests only, it is pushed: the next round fixes them.
- **An objection waits for the tester**: posted on the Draft's lines,
  pushed code or not; the issue stays in Doing, the record saying it
  objected at this head.
  - **A rewrite**: the next round takes it
    ([a test the tester rewrote](review-tests.md)).
  - **A test kept**: news, read by the hourly reconciler. The round
    asks again at the same head what it held, the tester's answer
    named. No second wait there: no fix, it blocks for a person.
- **No objection**, its fix held: blocked for a person, the red tests
  and the findings on the issue. Sent back, the findings are asked
  again.
- **Past the rounds' cap**, a rewrite is not taken: the issue is
  blocked for a person, as any round past it.
