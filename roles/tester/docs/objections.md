---
sources:
  - roles/tester/role.yaml
  - roles/tester/code
  - internal/line/issue/testmark
  - defaults/ci/github/workline-objection.yml
  - defaults/ci/github/workline-answer.yml
  - defaults/ci/github/workline-gardening.yml
checked: d6ed7459e
verified: agent:claude-code
---
# Frozen tests and objections

Part of [the tester](../README.md). The tests it froze stay as it wrote
them; a builder who disagrees objects, never edits.

## The record and the guard

- **The record**: on the Draft, workline's own comment lists each test
  file, its git blob, the scenarios read, the tests declared for each. Only the tester's runs write it.
  What it freezes is the tester's own lines: a whole new file, or the
  lines it added to one already there.
- **The guard**, no agent: route the tester on `merge-request`. On its
  Draft, and on a pull request closing the Draft's issue (the
  developer's; each Draft of the issues it closes), a frozen line changed
  or removed, or its file deleted, by anyone else blocks,
  `tester-test-changed`, naming the test's first line. Lines added
  beside them pass. No label lifts it, and no commit trailer is
  trusted. With no record to read, `tester-record-missing` blocks.

## An objection, and a test missing

- **An objection**: a comment on the test's line in the Draft (the
  developer's, on a line the Draft's changes do not show, goes on the
  nearest they show of that file, and says its own), opened by
  `workline:objection`, then why, in the builder's words
  ([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
  - It may name `scenario:`, `kind:` (wrong interface, over-specified,
    contradicts another scenario, untestable as written, the need
    itself, a test missing, in conflict with the base) and `why:`, one a line; none is required.
  - A kind is read whole, never by a word in it: `kind: not needed`
    is no need. The agent reads the why before the kind.
  - No scenario named, or one the issue lacks: the agent reads them
    all. Nothing past the marker: `Not answered`, said in the thread.
- **A test missing** ([#1265](https://github.com/JN0V/workline/issues/1265)):
  a behaviour with no test, on code, posted by a person, naming no
  scenario; the developer no longer sends one, asking its review's
  test findings in its own round
  ([tests in a round](../../developer/docs/review-tests.md)). The agent reads every scenario and
  the finding's file as the pull request has it: its first
  `code-lines-max` lines when longer, the cut said in the answer you
  read, with where the whole is. A task too large for the tester's
  context is not asked: the thread says so, and the cut, for a person
  to answer. It answers:
  - *added*: the test in one of its tests of the issue, the file whole
    (a diff it sends is still read), proven as a rewrite;
  - *none needed*: its reason;
  - *lacks code* (`needs:`): the files it lacks, never read as *none
    needed*; an agent that reads the project never needs it (below).
  - Its answer is said on the pull request whose review found it too,
    naming the finding's line and title: the developer reads it there,
    and the reviewer's reader is given it as a role's word, never a
    person's ([the reader](../../reviewer/docs/verifier.md)).
- **A person's review comment** on a test's line in the Draft, in no
  objection's form: read as a test missing, and answered the same way
  ([#1358](https://github.com/JN0V/workline/issues/1358)).

## The answer

- **The answer**: `workline test answer --merge-request <n> --ai claude`
  takes the first objection waiting, checked out at the branch's tip.
  The agent reads the scenario first, then answers in the thread.
  With `claude` it reads the project there too, read-only (Read, Glob,
  Grep), the test and the code as they stand, and is never short of
  code
  ([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only));
  another agent reads its task alone. It answers:
  - *kept*, with its reason;
  - *rewritten*: its own commit on the branch, `Refs` the thread. It
    may touch more than one file: the tester's tests of the issue,
    their fixtures, or a new file beside them, never a file already
    there that is not its own; each proven red, a fixture through the
    frozen tests that read it. Its subject keeps within the
    committer's subject indicator and starts with a type the committer allows
    (`test` unless the project's settings forbid it). It
    must be red on the base, and keep its scenarios' declared tests,
    or name the new ones in a `covers` entry. A guard frozen green on
    the base stays one with nothing declared; the reply names it, and
    says so when the rewrite turns it red there. A test frozen red is
    never one, even once the base merged in makes it pass. The record
    and the reply follow only once the commit is pushed.
  - *A fixture rewritten* (a frozen file that is no test, as under
    `testdata/`): proven red through the frozen tests that read it —
    those in its folder or above naming it, by its path from their
    folder or its base name —, laid on the base beside it; none reads
    it, it is refused (`no-test-reads`, `no test reads <path>`)
    ([#2484](https://github.com/JN0V/workline/issues/2484)).
  - Either keeps a hidden line for the [weekly sample](../../../docs/weekly-sample.md).
- **In conflict with the base** (`kind: conflict`, the developer's
  [merge round](../../developer/docs/conflict.md#a-conflict-in-a-frozen-test)):
  the engine merges the base into the Draft's head, and the agent is
  given each file in conflict, git's markers in it. It answers:
  - *both sides kept*: those files whole. A line of the base's or of its
    own frozen tests lost, a marker left or another file touched is
    refused, and asked again. Red on the base's tip, it is pushed as a
    merge commit, and the record moves to that base;
  - *they contradict*: a note, what a person must decide.
  - Contradicting, or refused still, the issue goes `workline:blocked` at
    once, a call to a person on it with the tester's answer. Their word
    in the thread is followed: the tester's own test may then change,
    the base's never.
- **The scenario questioned**: the agent reads each objection's why,
  whatever its kind
  ([#2678](https://github.com/JN0V/workline/issues/2678)).
  - Questioning what the scenario asks, even in part: it answers
    `need:`, naming the test's weakness too. The issue goes back to
    `workline:to-refine`; the builder's words and the tester's are
    said there and in the thread. A rewrite beside it is not pushed.
  - Wholly about the test, `kind: need` declared: *kept* or
    *rewritten*, its reply saying it read the test, and why.
  - The judgement is the tester's prompt's
    ([instruction](../prompts/instruction.md)); no word list decides.
  - With no agent, a declared `kind: need`, its scenario named, goes
    to the product owner on the builder's word, said so.
- **Bounded**: three answers a thread (`objection-exchanges`).
  - The third is offered the
    [five whys](../../../skills/five-whys/SKILL.md) on the thread: given,
    they are posted with its answer; not given, the answer stands.
  - After it, the product owner settles it: the issue back to refine,
    said there and in the thread.
  - Objected to again after that, the issue goes `workline:blocked`, its
    reason on it
    ([ADR-0059](../../../docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#6-disagreements-end-at-the-product-owner-then-blocked)).
  - A person is asked: a new comment on the issue names its author,
    when a person opened it, and asks whether the test is kept or changed
    (`objection-call-<thread>`). A comment of one of the project's in
    the thread is followed. Meanwhile the other objections are answered.
- **A stalled objection asks a person**: its thread has had no word on
  either side for 24 h, and neither side will answer the other. The
  line's next reconcile asks a person in a new comment on the issue
  ([#2590](https://github.com/JN0V/workline/issues/2590)). It is stalled:
  - on the developer's word last, once the tester's answer ran on it
    and left it waiting;
  - or on the tester's word last when it answered nothing the developer
    can take: its answer refused (`The answer is refused`), or code it
    lacks (`Lacks code`). A test kept or rewritten, last, is the
    developer's turn, which its next round takes.
  - The comment names the issue's author, or the first owner CODEOWNERS
    names for `.workline/` when a bot opened the issue.
  - It quotes the developer's objection and the tester's last answer,
    links the thread, and asks whether the test is kept or changed. It
    is the same call a blocked objection gets (`objection-call-<thread>`),
    posted once for a silence: a call posted after the thread's last
    word is that silence's. A later stall on the same thread, after a
    new word, is asked about again, in a new comment. A forge that
    cannot post a comment anew (the local one) leaves
    the first call as it is, and the line says no one is mailed.
  - The labels stay as they are. No side's answer is assumed
    ([ADR-0055](../../../docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md)).
  - A word in the thread from either side starts the 24 h again. A
    person's word there, last and after the call, is the decision: the
    tester's answer follows it, as after a block. A word that decides
    nothing, a question or "looking at it", is answered as any comment.
  - The 24 h is fixed. It is not `acts.ask.wait`: that delay ends a
    question with an assumption, `never` would leave the objection
    unseen, and `"0"` would ask before either side could answer.
- **The agent is a choice** here too: with none, `no-agent`, it waits.
