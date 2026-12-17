---
sources: [roles/reviewer/role.yaml#context, roles/reviewer/role.yaml#settings, roles/reviewer/code/parts.go, roles/reviewer/code/verify.go#askVerifier, internal/runner/parts.go#askParts]
checked: 6048ae72
verified: agent:claude-code
---
# Reviewer — a change too large for one call

Part of [a run on code](run.md). The reader reads every line a change
adds or removes, whatever its size. A change that fits one call of the
agent is read in one call; a larger one is read in parts.

## When a change is read in parts

- **One call holds** what the role's context budget allows (100,000
  tokens, `context.budget` in its role.yaml): the reader's instruction,
  what the author says, the issues the change closes, what people and
  the other roles said, and the diff.
- **The whole change fits**: one call.
- **It does not**: parts, each within that budget, room kept for an
  answer asked again once.
- **Never cut for its size**: no count of lines stops the reading, nor
  holds the merge.

## What a part reads

- **What every part holds**: all one call holds but the diff, and the
  files `ignore` keeps out, by name.
- **Shrunk first, never refused**: past half a part, the ignored files
  and the change's files are counted, not named; then what the author
  says, what people and roles said, and the issues lose their last
  lines, each cut said (`input-cut`).
- **Then its share of the diff**, in git's order:
  - whole files, while they fit;
  - a file larger than what is left: cut between its hunks;
  - a hunk larger than a part: cut between its lines, each piece under
    its file's header and a hunk header of its own;
  - a line longer than a part (a minified script, an embedded blob):
    cut in pieces, each marked with its line, its file and "piece 2 of
    3".
  - Every changed line, added or removed, is in one part, or in pieces.
- **Told it is a part**: "part 2 of 3", its files and the other parts'
  named, and to look in the repository before it calls missing what
  another part may hold.
- **The repository**: with an agent that reads files (`claude`), each
  part reads it at the change's head, one copy for the run.

## What comes of it

- **Its answers are the reader's**: each part answers as one call does
  (`BLOCK`, `WARN`, `no blocking defect`); a point two parts both make
  is said once.
- **Prose after a part's note** is skipped, said (`answer-mended`),
  never a reason to ask that part again; a hold written in it is read
  all the same.
- **Said**: `the reader, in 3 parts: 1 blocking, 0 warnings` in the
  summary; each part's tokens in `out/review.json`.
- **Spend caps**: the reading begins when the run may still spend and
  wait; from then on every part is asked, the first included, whatever
  `ai-max-tokens` and `ai-max-seconds` have left, each within its own
  `model.timeout` (20 minutes): a change is never left half read for
  its cost or its time. The summary says what it spent.
- **A part with no answer** (the agent out of reach, an answer that does
  not read, twice): the other parts' points are applied, and
  `review-not-whole` names that part, its files, its changed lines and
  why; the summary says `(1 part unread)`. The commits are not recorded
  as read, and the merge waits. Nothing runs the review again on its
  own; to go on, either:
  - re-run the review's check on this head: it reads every part again;
  - or read those files and put `workline:accepted-whole`
    ([merge policy](../../../docs/engine/merge-policy.md#what-it-does)).
- **Out of reach**: a part whose call fails is asked again once, after
  a pause; still failing, the next part is asked all the same. Only two
  parts in a row out of reach stop the reading: the parts after them
  are not asked, each said.
- **No part answered**: the change is not reviewed, as when one call
  gives no answer.

## Its size, a question

- **Past `size-indicator-lines`** (1500 lines added and removed, context
  aside), the review asks the author whether the change could be split:
  a move apart from a change of behaviour, one concern a pull request
  (`change-size`).
- **A question only**: it holds nothing and asks no label; the change is
  read whole all the same. `0`: never asked.

## What a part may miss

- A defect seen only across two files read in different parts. With
  `claude`, a part reads the other parts' files in the repository; an
  agent that reads no files cannot, and is told not to call missing what
  they may hold.
