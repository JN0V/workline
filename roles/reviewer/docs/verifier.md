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
  and every finding and question the lenses raised but nits, whatever
  its judge said, as C1, C2…
- **Reads**: with `claude`, the repository at the change's head, through
  read and search tools only (a read tree).
- **Answers**: one note, `KEEP C<n> — why` or `DROP C<n> — why` for each
  point, `BLOCK <path>:<line> — why` for what the lenses missed, or
  `no blocking defect`.
- **Prose before its note** is left out, not asked again: when the
  engine refuses its answer for the lines of prose that open it, post
  reads its note list from the first line opening on `- note:` in
  `out/shadow/out/agent-answer.txt`; its only kind is a note, so a line
  of prose is never a note lost. An answer of prose only stays no
  answer. Other roles are still refused and asked again.

## What holds a merge

As much as a bug in the code ([tasks/verify.md](../prompts/tasks/verify.md)):

- **The issue is the contract**: what its Need, a scenario of its
  Validation or its Verification asks, and the change does not do or
  prove, cited as `BLOCK #<n>`.
- **A person's later ask**: a thing a person of the project asked in a
  later comment on the issue, that the change neither does nor says
  why, cited by the comment
  ([#2400](https://github.com/JN0V/workline/issues/2400)).
- **A dated ask in the issue's body**: a line of the body, in any
  section, dated and naming a person of the project as who asked it
  (`2026-11-30, the owner: …`), that the change does not do, cited by
  the line. A later dated line of a person that narrows or lifts part
  of it wins: only what is still asked holds, cited by its own words,
  not by those of the part lifted. The author's reason for
  not doing it, in the description or the code, lifts nothing; only a
  person's waiver on the issue or the pull request does
  ([#2583](https://github.com/JN0V/workline/issues/2583)).
- **A test that does not guard**, **a public name changed
  unannounced**, **a change that gains nothing**, **what the change
  leaves wrong outside its diff**.

Not a reason to hold: style, a preference, a suspicion, a defect that
was there before and that the change does not touch.

## What its answer does

The setting keeps its name, `shadow`, from when the verifier was only
recorded; it now acts.

- **`BLOCK <where> — why`**: the review blocks on it, an Important of
  its own (rule `verifier`) at that place, with its reason, in the
  verdict, the summary comment and its findings record; and a block of
  the record (lens `verifier`): a review after it carries it, until the
  verifier, asked again, no longer adds it. With `verifier: off`, it
  goes.
- **`DROP C<n> — why`**: that finding no longer blocks; it is still
  posted, as a warning, with `dropped by the verifier, a warning only:
  <why>` beside it, in the verdict, its row, its comment on its line;
  its block leaves the record. Never deleted. A point outside the
  change, or a question, dropped is recorded only.
- **`KEEP C<n> — why`**, or `no blocking defect`: nothing changes; the
  verdict, the findings and the comment are those of `verifier: off`.
- **Before the verdict**: the engine asks it once `post` settled the
  review, before reading its verdict; `post` runs again with the answer
  and writes the verdict, its findings and the summary comment it
  proposes. In CI the judging job waits for it, 10 minutes at most.
- **Recorded**: `verifier` in the run's `out/review.json`: `shown`, the
  points as C1, C2…; `kept` and `dropped`, each `C<n> — why`; `added`,
  each `<where> — why`; and one summary line, `verifier (shadow): K
  kept, D dropped, A added`.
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
