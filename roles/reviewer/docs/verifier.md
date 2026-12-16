# Reviewer — the verifier

Part of [the reviewer](../README.md): after the lenses and their judges,
before [the verdict](verdict.md) is written and applied. Off by default;
`verifier: shadow` turns it on, and its answer acts
([#2392](https://github.com/JN0V/workline/issues/2392)).

```mermaid
flowchart LR
  lenses["Lenses and judges"] --> verifier["Verifier<br/>reads the repository"]
  verifier --> verdict["Verdict<br/>its answer applied"]
  verdict --> posted["Review posted"]
```

## What it does

- **One agent call**, the task `verify` on the frontier tier (Opus with
  `claude`), 10 minutes at most, never asked again
  ([tasks/verify.md](../prompts/tasks/verify.md)).
- **Shown**: the change (up to `diff-lines-max` lines), what its author
  says, the issues it closes, what the people of the project said in
  comments on those issues and on the merge request (oldest first;
  workline's own and a bot's left out; up to `issue-lines-max` lines),
  and the other roles' answers on the merge request, each a role's
  word, never a person's. No first review: no lens nor judge reads a
  change before it.
- **What is cut is said to you too**: past `issue-lines-max` or
  `testimony-lines-max`, the review says what was cut, from how many
  lines to how many, and the setting that raises it; the whole is on
  the issue and the merge request. Said on each run the verifier reads,
  a read again for a point it added included.
- **A block taken for answered is said**: a block of an earlier review
  whose quoted line the change no longer holds goes, and the review
  says which, and why; say so on the merge request if it still holds.
- **Reads**: with `claude`, the repository at the change's head, through
  read and search tools only (a read tree).
- **Answers**: one note, `BLOCK <path>:<line> — why` (or `BLOCK #<n>`
  on an issue), `WARN <path>:<line> — why`, or a line `no blocking
  defect` alone. A reason may run on the lines after its line. A
  bullet's mark before a line (`- `, `* `, `+ `, `1. `) is read past.
  - **A hold in another form** (`BLOCK:`, `**BLOCK**`, `BLOCKING`,
    `BLOCKER`, `❌ BLOCK`, `[BLOCK]`, `Block a.go:3`, BLOCK before a
    place anywhere in a line) is no answer: the change is not reviewed,
    never passed with the hold lost
    ([#2805](https://github.com/JN0V/workline/issues/2805)). Prose
    naming the word (`the BLOCK above`) is not a hold.
  - **A hold as a heading** (`**BLOCK**`, `BLOCK:`, `## BLOCK`,
    `**Blocking**`, `### Blockers`, `Blocking issues:`, alone on its
    line) is read with the first line under it, a rule, a fence or an
    empty bullet skipped: no answer the same way. Only a line that is
    just `none` or `no blocking defect` holds nothing; one naming a place
    never does
    ([#2811](https://github.com/JN0V/workline/issues/2811)).
  - **`no blocking defect` inside a sentence** is no answer either: a
    refusal quoting it never passes. Alone on its line, it reads in
    backticks, quotes, bold, plural, closed by a period or by `found`
    (`` `no blocking defect` ``, `No blocking defects found.`).
- **Prose before its note** is left out, not asked again: when the
  engine refuses its answer for the lines of prose that open it, post
  reads its note list from the first line opening on `- note:` in
  `out/shadow/out/agent-answer.txt`; its only kind is a note, so a line
  of prose is never a note lost. An answer of prose only stays no
  answer. Other roles are still refused and asked again.

## What its answer does

The setting keeps its name, `shadow`, from when the verifier was only
recorded; it now acts.

- **`BLOCK <where> — why`**: the review blocks on it, an Important of
  its own (rule `verifier`) at that place, with its reason, in the
  verdict, the summary comment and its findings record; and a block of
  the record (lens `verifier`): a review after it carries it, until the
  verifier, asked again, no longer adds it. With `verifier: off`, it
  goes.
- **`no blocking defect`**: nothing changes.
- **`KEEP` or `DROP`**, of a first review no reader is shown any more,
  reads as nothing: an answer of those lines alone is no answer.
- **Before the verdict**: the engine asks it once `post` settled the
  review, before reading its verdict; `post` runs again with the answer
  and writes the verdict, its findings and the summary comment it
  proposes. In CI the judging job waits for it, 10 minutes at most.
- **Recorded**: `verifier` in the run's `out/review.json`: `added` and
  `warned`, each `<where> — why`; and one summary line, `the reader: B
  blocking, W warnings`.
- **When**: a review of the whole change (on a machine, the run on
  ready), or any run while a point it added stands from a commit before
  the head, so that a commit answering it is read; never the run apart
  ([apart](apart.md)), nor otherwise a push's run on its new commits
  alone.
- **A point never outlives its head unread**
  ([#2736](https://github.com/JN0V/workline/issues/2736)): the verifier
  is asked again even when no lens is (no code changed, the commits
  reviewed already, the other run's turn). Not asked there (the rules
  block first, a draft) or no answer: its point still blocks, shown as
  `found reviewing <commit>; the verifier has not read the change again
  since`, and the next run asks again.
- **No answer**, said in the summary as `the verifier gave no answer:
  <reason>`, the review as it was: no agent (`ai: none`), a `cmd:` agent
  (it reads no files), a task it could not prepare (a checkout or diff
  failing), a call failing or timing out (past its task's 10 minutes or
  the run's `ai-max-seconds`, the reason opening on `the call timed
  out after <time>`), the run's tokens spent, or a
  refusal: an answer that does not read as its note, or in no line of
  its format.

## Why

- **Measured** on the reviewer's replay set (34 points to raise, 6 runs
  each): Sonnet lenses with an Opus verifier found 23 to 26 points,
  today's reviewer 16 to 19, no false Important on clean changes; most
  of the gain is outside the diff; about 60 % more time a review.
- **Shadow first**: real pull requests told whether it holds, before
  its word decided anything. Measured in shadow on real reviews,
  2026-11-27 to 2026-11-28: it dropped the two false alarms that
  blocked, and added the owner's own send-back points, which blocked
  nothing; it also dropped three real but minor findings, hence a drop
  warns and is never deleted. The reviewer scored about 6/10 as it ran,
  about 7.5/10 with the verifier acting
  ([#2392](https://github.com/JN0V/workline/issues/2392)).
