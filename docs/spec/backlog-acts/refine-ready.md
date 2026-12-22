---
type: reference
sources: [internal/line/issue/record/backlog.go, internal/base/worktext/scenarios.go, internal/forge/forge.go, roles/product-owner/code/backlog.go]
status: draft
checked: 10dd995f0
verified: agent:claude-code
---
# Ready, unready and ask

Part of [Refining to ready](refine.md): moving an issue to ready and back, and asking its reporter.

- **`ready`** is checked by the engine, not taken from the agent: the four
  sections there and not empty — a person's text on top standing for a
  Need —, no draft of the role's left in Need or
  Validation unless the issue bears `workline:accepted` — read on the
  issue, never in a proposal —, or a person's answer the `ready` quotes
  takes them, or the delay does ([questions](refine-questions.md));
  `not-ready` otherwise, naming what is missing; a mark left in a
  section a person edited is taken out.
  A person's text on top is the Need whatever it opens on, a role's
  never; the run's word on an issue it drafted nothing on, and the line's
  word on one left unrefined, waiting on its reporter, read it the same (`record.Missing`,
  [#2554](https://github.com/JN0V/workline/issues/2554)).
  A Need or Validation whose writer opened it with `Draft:` is not
  final either: held the same way, never taken as an assumption, and the
  role's to rewrite (a `refine`, the agent told so) until a person
  accepts it ([#1019](https://github.com/JN0V/workline/issues/1019)).
  When they are all the issue lacks, the line counts them as drafts
  that wait on a person's yes, said with no day: silence never takes
  them. Done, the issue gets
  `workline:ready` and loses `workline:to-refine`, as `workline item ready`
  does, and loses `workline:draft` and `workline:accepted`. Where the
  project routes the tester, the issue gets `workline:needs-tests`
  instead, its Validation in prose too: the tester's result makes it
  ready
  ([ADR-0059](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#3-tests-wakes-the-tester-its-result-makes-ready)).
  Scenarios are read in the forms people write Gherkin in Markdown
  (`work.Scenarios`, the one parser of the product owner, the tester
  and the developer): a bullet opening on its name in bold, `- **Name:**
  Given …`; a line naming it — `**Scenario: Name**`, `Scenario: Name`, a
  heading, a bold name alone — its steps below; the same in fenced
  code; a line or a bullet opening on Given with no name, named by the
  first six words of its first Then step after its When (opening a
  line, after a comma, a semicolon or a stop, or a capital Then; none
  inside a code span; its Markdown marks dropped), until a
  blank line or prose, never asked of a person: one alike another's
  name is told apart by its place, and a Then edited renames its
  scenario. A Validation
  with none of these — prose — holds no `ready`: a person may write it
  so. Where the tester is routed, the role's own prose the product
  owner rewrites as scenarios, and the spec reviewer reads the rewrite:
  the agent is told once a body to rewrite it (a `refine`, the
  Validation among those it revises). A person's prose goes on to its
  tests as they wrote it, the tester naming its scenarios from their
  words. The agent is told so, and to propose no rewrite of it only to
  name them: a correction (`correct`) is for a fact the repository
  contradicts, or a Validation nothing in it a test can check
  ([#855](https://github.com/JN0V/workline/issues/855),
  [#1019](https://github.com/JN0V/workline/issues/1019),
  [#3028](https://github.com/JN0V/workline/issues/3028)).
  An issue ready from before the line, kept by a `ready`, goes there
  too while its Validation names scenarios and it has no Draft of the
  tester's open nor a proof kind recorded; otherwise its labels stay,
  a Validation in prose staying ready
  ([#788](https://github.com/JN0V/workline/issues/788)). At `merge:
  {autonomy: enterprising}`, a feature made ready in no milestone is put
  in the next open milestone neither released nor with its candidate cut, its
  candidate what a person tries (`milestone-set`; one that cannot be set
  is said, `milestone-not-set`, warn, the ready kept;
  [Release candidate](../../release-candidate.md)). An issue opened
  by someone without write access to the project is theirs: moving it to
  ready is proposed on the issue, never done (`reporter-outside`) —
  unless a person of the project accepted it with the label. A bot's
  issue, a split's children the line's App opened among them, and a
  role's finding are the project's
  ([#1195](https://github.com/JN0V/workline/issues/1195)). Who is of the
  project: on GitHub, the issue's author association (owner, member,
  collaborator); on GitLab, a member with the Planner role or above, read
  from the project's members (ADR-0023) — a token that may not list them
  fails the run, loud; on a plugged forge, its `insider`. One the forge
  does not say is outside.
- **`unready`** moves a ready issue, or one waiting for its tests,
  back to refine: `workline:ready` and `workline:needs-tests` off,
  `workline:to-refine` on, a developer's claim `workline:developing`
  off; the role's one comment on the issue says why
  and that putting `workline:ready` back undoes it. It is **done alone**,
  whatever the level or the settings, a changed need's included — cheap
  and undone by a label ([ADR-0059, amended](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-01-back-to-refine-needs-no-yes)) —;
  proposed only where a person undid one on that issue (ADR-0038). One
  proposed before, still waiting, is done at the next run with no agent.
  One bearing neither label is dropped (`unready-not-ready`). No quote;
  the state must read.

  ```yaml
  - unready: {issue: 13, why: "#12 now asks for JSON: its CSV row count no longer proves it."}
  ```

- **`ask`** comments on the issue, naming its reporter, with the agent's
  questions. The answer is a person's comment: the issue is read again at
  the next run. Unanswered past `acts.ask.wait`, it times out
  ([below](refine-questions.md#a-question-nobody-answers)). An `ask` beside a `sources` for the same issue is asked;
  the code named is read at the next run all the same. Whether the code
  answers the question is the role's to judge: its prompt says never to
  ask what the code answers
  ([#548](https://github.com/JN0V/workline/issues/548)), nor, for an
  imported issue, what the file it came from says around its item: the
  task gives it ([Reading](reading.md)).
- An issue whose body a person changed since it was read — a draft
  accepted, a section written — is read again (its state's `body`, a
  digest of the body when it was last read or written by the engine).
