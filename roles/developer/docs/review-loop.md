---
sources:
  - roles/developer/code/review.go
  - roles/developer/code/rewrite.go
  - roles/developer/code/gates.go
  - roles/developer/code/checks.go
  - roles/developer/code/widen.go
  - roles/developer/code/ready.go
  - internal/forge/checks.go
  - roles/developer/role.yaml
  - defaults/ci/github/workline-develop.yml
  - defaults/ci/gitlab/workline.gitlab-ci.yml
  - internal/line/issue/devmark
  - internal/line/states/claimwait.go#blockedWaits
checked: d76e34d6
verified: agent:claude-code
---
# The review loop

```mermaid
flowchart LR
  verdict["<b>The reviewer's verdict</b><br/>a gate or a test red,<br/>or a person's comment"]
  run(["Developer<br/>a fresh run"])
  fix["<b>Fixes</b><br/>what blocks,<br/>what is Important"]
  push["<b>Pushes</b><br/>on its branch,<br/>proven"]
  person["<b>A person</b><br/>past round 5"]
  verdict --> run --> fix --> push --> verdict
  run --> person
```

The developer fixes the review of its own pull request.

## A round

- **A fresh run**, woken by the reviewer's verdict, the gates' report,
  a project check red or a person's comment on a pull request from
  `workline/developer/<n>`, in its conversation or in a thread on a
  line:
  `workline develop --merge-request <n>`.
  - **A yes's trace asks nothing**: a comment by the account that put
    `workline:accepted` (or `-whole`), within two minutes of the label,
    is its record, not a request: said in the run, by who and when;
    one meant as a request is written again. Any other comment of a
    person still asks, the pull request accepted or not. With no forge
  ([`forge: local`](../../../docs/local-line-review.md)),
  the reconciler runs it, in a worktree of the head.
- **No memory**: it reads its record on the pull request (the rounds
  before, the reviewer's runs read, the gates' report read, the
  comments heard), the reviewer's comment and its comments on lines,
  the gates' and the inspector's comments, the project's checks at its
  head, and the issue. Nothing else.
- **What it asks the agent**: the findings that block, and those that
  warn and are Important, each warning once
  ([below](#a-warning-owed-an-answer)); a gate's new finding; a project check red;
  a test its merge of `main` left red ([behind main](conflict.md#a-red-on-the-merge));
  a person's comment, as a finding; the issue's new body. Nits are
  never asked: a round that runs anyway shows them, optional.
- **Test findings**: asked in its own round as any finding, nothing
  sent to the tester ([tests in a round](review-tests.md)); its agent
  may write a unit test of its own code for one, never a frozen test.
- **Where its agent works**: as an issue run's
  ([the agent](agent.md)), in a worktree of its pull request's head,
  with tools, its [caps](proof.md#the-caps) the same. The question
  names the findings, the issue's Scope, the frozen tests and the test
  command; no code pasted. It answers a `note` a finding.
- **Its fix** is the worktree's diff, held to the issue's
  [bounds](bounds.md), proven on a fresh tree of the head
  ([the proof](proof.md)), then pushed on its branch, never forced.
  Red, it is pushed still and said: the forge's checks and the
  reviewer read it next; its comment sorts the reds, its own apart
  from those red on the base too ([the base's reds](proof.md#the-bases-reds)).
  A fix that changes nothing pushes nothing;
  the round is counted still, its agent's notes said.
  - Unless its agent could not be reached, spent nothing (no token nor
    tool, one turn a call at most: a claude at its limit reports the
    turn of its refusal), and changed and said nothing: no round counted, one line said on the pull
    request, edited each time; the next run asks the findings again
    (`round-not-run`). Its login refused (a 401), the round ends
    `blocked-external` instead, nothing said: the job fails, naming it
    ([an agent out of reach](../../../docs/usage.md#an-agent-out-of-reach)).
- **Its record**: one comment on the pull request says each round, what
  was asked and how it ended; its hidden line, for the next run and
  the [auditor](../../auditor/README.md), holds each round's turns,
  tokens and tools.
- **The reviewer decides a finding is fixed**
  ([its verdict](../../reviewer/docs/verdict.md)).

What a round reads beside the reviewer's verdict, a gate or a check
red, the issue rewritten: [what a round reads](review-inputs.md). A
finding on a test, or a test the tester rewrote:
[tests in a round](review-tests.md).

## A warning owed an answer

A reviewer's warning is owed an answer before the merge, never
necessarily a fix (the maintainer, 2026-12-10).

- **Its agent answers it**: a fix; or why no change is needed, in its
  note; or who must decide (the product owner, the tester, a person),
  in its note and listed as left.
- **Asked once**: a warning a round asked before is not asked again; no
  round runs for it alone, said.
- **The reader reads the answer** at its next run: it drops the
  warning, keeps it, or holds on it when the answer shows something
  breaks. No push after the answer, no review runs again: the person
  who labels reads it.
- **The merge waits** while it stands
  ([the merge](../../../docs/engine/merge-policy.md#the-developers-code)).

## A round with no fix pushed

When the reviewer's block, a red check, or a test the merge left red,
stays with no fix, or a finding fights a frozen test, a round waits
for the tester, or blocks its issue for a person; a fix beyond the
Scope is pushed and listed:
[a round with no fix pushed](review-held.md).

## A merge round

Its merge refused for a conflict with `main`: the round merges `main`
in and settles the markers only, before any finding
([behind main](conflict.md)).

## A Draft made green

Its pull request opened as a Draft — red, not run whole, or its agent
failed — is marked ready for review once its rounds make it green.

- **When**: nothing new is asked, and every project check at its head
  is done and green. With no project check, its last proof green.
- **What**: no agent; the engine marks it ready, a comment says so.
  Its description is rewritten to say ready; one over 20,000
  bytes is not, and the comment says that too. The reviewer and
  the merge policy take it from there.
- **A Draft kept**: a cap reached in its record, or its agent failed
  with no round since, said in the verdict: a person marks it ready.
  With no project check, on the local forge or GitLab, its last proof
  not green: no check ends to wake a round, so its issue says it waits
  on a person, who marks it ready, comments, or takes the claim off.

## When nothing runs

- **Nothing asked**: a verdict with nits only, or none at all.
- **Nothing new**: the reviewer ran no review since the last round,
  the gates reported nothing new on its head, no project check is red
  at a head not read, and no person spoke.
- **A review of an older head**: its findings wait for the reviewer's
  verdict on the new head. A clean merge of the base on top of the
  reviewed head is no new head: as for
  [the merge](../../../docs/engine/merge-policy.md#the-developers-code),
  the review still stands, its findings asked.
- **A project check still runs** at its head: the red ones wait for it.
- **No agent**: the findings wait, no round counted.
- **A blocked head says who acts**: the issue's state comment names
  the developer while its round at that head is to run. Once it ran
  there, it names the tester the round objected to, else a person: no
  second round comes at the same head.

## Rounds: five disputes, the five whys offered at three

- **`review-rounds`** (5): the rounds that dispute a blocking finding; its autonomy level sets 3 at `cautious`, 8 at `enterprising`, unless set here ([autonomy](../../../docs/autonomy.md)).
- **At round three**, a finding still there offers the shared
  [five whys skill](../../../skills/five-whys/SKILL.md): the agent
  weighs whether the root cause was missed.
  - **Run**: the analysis goes in the round's comment, the fix aims at
    its root cause. Past about five whys or 1,500 characters, it is read
    and posted, the size warned. Off the skill's form, it is warned and
    posted as it came.
  - **Not run**: its note says why; the round says none was given.
  - Either way, the fix is never dropped for it
    ([the audit](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/developer-rules.md)).
- **Past the last round**, no agent: the reviewer and the developer do
  not agree on the findings left. Its issue goes `workline:blocked`, the reason on it and on
  the pull request;
  no person is asked, no label on the pull request. No round runs after
  it.
  - **Only disputes count**: a round that answered a blocking finding
    of the reviewer. A round on a red check, a gate, a tester's rewrite,
    a person's comment or a warning alone is no dispute.
  - **A ceiling of any kind**: twice `review-rounds` (10), every round
    counted but
    a clean merge of main, which only keeps its branch current; the
    same failure twice at a head stops its rounds before, said once.
    Rounds are numbered the same way, in their comments and the record;
    a clean merge of main is listed there unnumbered.
- **At its issue's backstop**, no agent: the issue's runs, the rounds
  counted, reached 4× its normal, 8× at `workline:size/large`
  ([routing](../../../docs/spec/routing.md#the-line-of-states)). No
  round runs (`backstop-crossed`); its issue goes `workline:blocked`,
  the reason on it and on the pull request, kept open.

## What wakes it

- **GitHub**: [workline-develop.yml](../../../defaults/ci/github/workline-develop.yml),
  its `review` jobs. The reviewer's comment or the gates', written or
  edited by workline's App, or a comment of a person of the project.
  - **A project workflow ended** on a `workline/developer/` branch
    (`workflow_run`, every workflow but workline's own): `whose`
    starts a round once all the project's runs on that head are done,
    one failed, whichever ended last; all green, on a Draft only, a
    round that marks it ready. GitHub sends no `check_run` nor
    `check_suite` event for its Actions' own checks.
  - A comment the job's own token writes wakes no workflow: the
    reviewer and the gates need the App.
  - **Hourly, the reconciler** starts a round an event missed, one run
    each, within `reconcile-max`.
  - A comment on any pull request wakes it: a first job, `whose`, reads
    the branch in one call; on another's, nothing else runs.
- **GitLab**: the project's note webhook, pointed at its own trigger
  URL, starts a pipeline with `WORKLINE_TASK=review`; `MR_IID` and
  `MR_SOURCE_BRANCH` from a tool until the engine reads the event
  itself ([with GitLab alone](../../../docs/gitlab-trigger.md#a-label-or-a-comment-with-gitlab-alone)).
  The hourly reconcile starts a round an event missed. The gates'
  summary comment, which `workline:apply` writes, is a round as on
  GitHub; a failed pipeline is none yet.
- **Off by default**: it runs only on the developer's own pull
  requests, which exist only where a project routes the developer
  ([the triggers](triggers.md)).
