---
sources:
  - roles/tester/code/write.go#Pre
  - roles/tester/code/write.go#testsDone
  - roles/tester/code/write.go#lintTests
  - roles/tester/code/write.go#lintFound
  - roles/tester/code/said.go#refuseIssue
  - roles/tester/code/said.go#refusePost
  - internal/runner/apply.go#unmoved
  - internal/runner/secondreader.go#secondRead
  - internal/runner/secondreader.go#readerAnswer
  - internal/runner/secondreader.go#keptReading
  - roles/tester/prompts/second-reader.md
  - internal/line/issue/record/ready.go#Readied
  - internal/base/verdict/outcome.go#machineKinds
checked: 2ba7d300c
verified: agent:claude-code
---
# When the tests are written

Part of [the hand-over](hand-over.md).

The issue waits for its tests labelled `workline:needs-tests`, set by
the product owner; an issue labelled ready by hand, with no Draft, is
taken too. `workline test write --issue <n>` blocks before any agent
is asked, said on the issue with what comes next
([refusals](refused.md)), when:

- the issue is neither waiting for its tests nor ready: ready it;
- its Validation is empty: write it;
- a test setting is missing or wrong (no `test-command`, say): fix it
  on the default branch, then put `workline:needs-tests` back.

Routed on `issue` (`issue: [tester, developer]`), the issue line runs
the tester on it at once, and moves a ready issue whose scenarios no
Draft nor proof kind stands for back to its tests, by rule, said on it
([the line of states](../../../docs/spec/routing.md#room-in-the-next-state)).
## A second reader

Between the agent's answer and its proof, a second reader reads the
tests, with [its prompt](../prompts/second-reader.md), as
`second-reader: true` in its `role.yaml` asks
([the role contract](../../../docs/spec/role-contract.md)). Of each:

- **Clause by clause**: each part of its scenario's Given and Then,
  with the assertion, or for the Given the setup, that fails if it is
  wrong; a clause with none is an objection naming it. A Then "the
  event is delivered, with its reason, to the listener subscribed
  before" asks three: delivered, its reason, that listener. Its note
  lists them under its verdict; the tester writes the same list in the
  test's comment.
- **The cheapest wrong change** to the code it would still pass on. A
  test sending 900 bytes where the scenario refuses a payload over 600
  still passes on a limit of 700; one sending 601 does not.

Its answer and its call:

- **`NO OBJECTION`**: the first answer is the one proven.
- **An objection**, naming that clause or change: the agent is asked once more,
  told it (`out/feedback.md` of the run), its first answer given back;
  its second answer is the one proven, read by no reader again: no
  third round.
- **It reads only**: an agent that reads the project (claude) reads it
  where the writing call did, with Read, Glob and Grep, no shell, no
  edit; any other agent reads its task alone.
- **Once a run**, on the first answer that reads and holds a test: one
  that could not be read, asked again, leaves the reader to the answer
  that follows; an answer asked again for a refusal is not read again.
- **Once an input**: a reading it could read is kept in the project's
  runs folder, by its task and the answer it read. A later run whose
  tester gives that same answer on that same task, after a run that
  ended on an error, takes that reading: the reader is not asked again.
- **Past the context budget**: its task is the tester's and its
  answer, which together may pass the tester's `context.budget` on a
  large Scope. Nothing is cut then: the reader reads its task in parts
  and answers once on the whole
  ([past the context budget](../../../docs/spec/role-contract.md#past-the-context-budget)).
- **An answer it cannot read**, prose in place of its `- note:` list,
  is never taken for no objection: the reader is asked again once, told
  why (`second-reader/out/feedback.md`), its first answer kept
  (`second-reader/out/refused-0-answer.txt`); unread again, it is said
  as below. A note of its that neither objects nor says `NO OBJECTION`
  objects to nothing, said in the same file.
- **Never silently skipped**: its call refused or failing, its answer
  unread twice, or the second answer, keeps the first as it is, with why in
  the reader's `second-reader/out/not-read.txt` of the run, no rule code
  of its own; each call is recorded with the
  run's (`out/calls.jsonl`, the reader's as `second-reader`), a failed
  one with why.
- **With no agent**, no reader runs, as no tester does.

Its calls count in the run's caps, `ai-max-seconds` and
`ai-max-tokens`, with the writing calls: the tester's `ai-max-seconds`
is 2400 and its call's `timeout` 25 minutes, twice the time measured
without it.

## Once proven

Once the Draft is proven, the engine moves the issue on, no agent asked
([ADR-0059](../../../docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#3-tests-wakes-the-tester-its-result-makes-ready)):

- **Each scenario** has its row in `## Tests`, or its reason under
  not tested.
- **The project's lint** passes on the tests: each gate routed on
  `merge-request`, only what they add counted, and
  [the reviewer's rules](../../reviewer/README.md) when it is routed
  there: a test once frozen is no longer the tester's to edit
  ([#1040](https://github.com/JN0V/workline/issues/1040)).
  - A finding there is the agent's to mend: it is asked again, three times at
    most, each
    finding named by its file and line
    ([#964](https://github.com/JN0V/workline/issues/964)).
  - Still there, the run blocks (`tests-lint`): no Draft, the finding
    said on it.
  - The line runs the tester again on the issue, told the findings, as
    for any [machine error](../../../docs/spec/routing.md#once-a-state-the-record)
    (a bounded number of tries), before the issue is blocked for a
    person, the last finding named
    ([#1738](https://github.com/JN0V/workline/issues/1738)).
  - A gate that cannot run at all (`tests-lint-gate-not-run`) blocks at
    once: no new run mends it.
  - A lint's error repeating the build's own error the test is red by
    ([how](build-errors.md#the-lint)) is not counted.
- **Then ready**: `workline:ready` on, the other states' labels off,
  said in the tester's comment on the issue (`state-moved`). An issue
  already ready keeps its labels.
- **No Draft, no move**: a Draft that does not open (its commit
  refused, say) undoes the move, the reason on the issue; a run told
  to open none (`--open-merge-request=false`) is refused before its
  agent is asked, nothing applied
  ([#1280](https://github.com/JN0V/workline/issues/1280)).
