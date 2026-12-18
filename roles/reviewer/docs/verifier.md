---
sources: [roles/reviewer/code/verify.go, roles/reviewer/code/reviewer.go#held, roles/reviewer/role.yaml#model, internal/runner/judge.go#verify]
checked: eccf903f
verified: agent:claude-code
---
# Reviewer — the reader

Part of [the reviewer](../README.md): the one call that reviews a change,
after [the rules](run.md#12-the-range-the-rules), before
[the verdict](verdict.md) is written and applied.

- **The verifier is gone**: the call that once checked the lenses and
  their judges now reviews the change alone, and no lens nor judge reads
  a change any more.
- **`verifier` is a setting read no more**: still set, it is said, a
  warning ([settings](../../../docs/config.md#how-settings-merge)). The
  reader's points still carry the name, as their rule and in the record.
- **A spec** is still read through lenses and a judge
  ([a spec](spec.md)).

```mermaid
flowchart LR
  rules["The rules"] --> reader["The reader<br/>reads the repository"]
  reader --> verdict["Verdict<br/>its answer applied"]
  verdict --> posted["Review posted"]
```

## What it does

- **One agent call**, the task `verify` on the frontier tier (Opus with
  `claude`), 20 minutes at most, never asked twice in a run
  ([tasks/verify.md](../prompts/tasks/verify.md)).
- **Shown**: the whole change, [in parts](parts.md) when it does not fit
  one call, each part a call of its own; what its author says, the
  issues it closes, what the people of the project said on those issues
  and on the merge request (the latest marked; workline's own and a
  bot's left out), and the other roles' answers, each a role's word,
  never a person's. The files `ignore` keeps out of the diff are named,
  not shown.
- **What is cut is said to you too**: past `issue-lines-max` or
  `testimony-lines-max`, the review says what was cut, from how many
  lines to how many, and the setting that raises it; the whole is on
  the issue and the merge request. Said on each run the reader reads,
  a read again for a point it added included.
- **Reads**: with `claude`, the repository at the change's head, through
  read and search tools only (a read tree). Another agent, a `cmd:`
  command, is given the task alone.
- **Answers**: one note, `BLOCK <path>:<line> — why` (or `BLOCK #<n>`
  on an issue), `WARN <path>:<line> — why`, or a line `no blocking
  defect` alone. A reason may run on the lines after its line. A
  bullet's mark before a line (`- `, `* `, `+ `, `1. `) is read past.
  - **A hold in another form** (`BLOCK:`, `**BLOCK**`, `BLOCKING`,
    `BLOCKER`, `❌ BLOCK`, `[BLOCK]`, `Block a.go:3`, BLOCK before a
    place anywhere in a line) is no answer, never passed with the hold
    lost. Prose naming the word (`the BLOCK above`) is not a hold.
  - **A hold as a heading** (`**BLOCK**`, `BLOCK:`, `## BLOCK`,
    `**Blocking**`, `### Blockers`, `Blocking issues:`, alone on its
    line) is read with the first line under it, a rule, a fence or an
    empty bullet skipped: no answer the same way. Only a line that is
    just `none` or `no blocking defect` holds nothing; one naming a place
    never does.
  - **`no blocking defect` inside a sentence** is no answer either: a
    refusal quoting it never passes. Alone on its line, it reads in
    backticks, quotes, bold, plural, closed by a period or by `found`
    (`` `no blocking defect` ``, `No blocking defects found.`).
- **Prose before its note** is left out, not asked again: when the
  engine refuses its answer for the lines of prose that open it, the
  note list is read from the first line opening on `- note:` in
  `out/shadow/out/agent-answer.txt`. An answer of prose only stays no
  answer.

## What its answer does

- **`BLOCK <where> — why`**: an Important at that place, with its
  reason, in the verdict, the summary comment and its findings record.
  - Under `ai-findings: warn`, the default, it warns and holds nothing;
    the summary says how many it would block on.
  - Under `block`, it blocks, and the record keeps it: a review after it
    carries it, until the reader, asked again, no longer adds it.
- **`WARN <where> — why`**: an Important that warns, owed an answer
  before the merge, never necessarily a fix; past `findings-weigh-at`,
  it weighs which matter most, its holds among them, and says what it
  left.
- **`no blocking defect`**: nothing added; a point it held before goes.
- **Before the verdict**: the engine asks it once the run settled the
  review, before reading its verdict; the run then writes the verdict,
  its findings and the summary comment with the answer. In CI the
  judging job waits for it, 20 minutes at most.
- **Recorded**: `verifier` in the run's `out/review.json`: `added` and
  `warned`, each `<where> — why`; and one summary line, `the reader: B
  blocking, W warnings`.
- **When**: a run that reads code it has not read (on a machine; on a
  merge request once ready), on the whole change; or a run while a
  point it holds was found at a commit before the head (below). Never on a
  draft, while the rules block, nor in the run apart
  ([apart](apart.md)).
- **A point from an earlier head is read again**: the reader is asked
  even when the new commits change no code, on a machine as on a
  merge request; with no new commit (a rebase), only on a merge
  request the reviewer writes to. Not asked (the rules block first, a
  draft, a rebase on a machine): its point still stands, shown as
  `found reviewing <commit>; the verifier has not read the change
  again since`, and the next run asks again.

## No answer

- **The change is not reviewed**: its commits are not recorded as read,
  what stood stands, and the run ends as one whose agent was out of
  reach, unless it blocks already. Nothing runs it again on the same
  head on its own: the next push, or the review's check re-run on this
  head, asks again. The summary, and its comment on a merge request,
  say `the reader gave no answer: <reason>: the change is not reviewed`
  and that next step.
- **Why it may give none**: a task it could not prepare (a checkout or
  diff failing), a call failing or timing out (past its task's 20
  minutes or the run's `ai-max-seconds`, the reason opening on `the call
  timed out after <time>`), the run's tokens spent, a hold in another
  form, or a refusal: an answer in none of its forms.
- **No agent** (`ai: none`): it is not asked; the rules alone, the change
  left for a person (`not-reviewed`,
  [more](verdict.md#8-the-verdict-and-what-goes-wrong)).

## Why one reader

- **Measured** on the reviewer's replay set: one reader with read tools
  found more of the points to raise than the lenses and their judges,
  at fewer tokens; so it replaced them.
