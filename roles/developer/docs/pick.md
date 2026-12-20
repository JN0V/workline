---
sources:
  - roles/developer/code/developer.go
  - roles/tester/code/proof.go
  - internal/line/issue/testmark
  - internal/line/issue/devmark
checked: cd2e26ebb
verified: agent:claude-code
---
# The pick

How the developer chooses the issue it takes.
No agent is asked: it is mechanical, and the conformance cases prove it.

## Which issue

The first open issue, in the
[backlog's order](../../../docs/spec/backlog-acts/next.md#the-order-and-what-waits),
that is:

- **Ready**: labelled `workline:ready`, not `workline:blocked`, waiting
  on no open issue, with no parts.
- **Assigned to nobody**: a person's assignment is their claim; the
  developer never unassigns anyone.
- **Not taken**: no claim label on it.
- **No open merge request closing it**: `Closes #n`, `Fixes #n` in its
  title or body, or `Part of #n`, as the developer's says when it
  leaves a part. `Refs #n`, as the tester's Draft says, closes nothing.
- **Clear of the issues the developer holds with code**: no path its
  Scope names ([read as the bounds read it](bounds.md): in backticks,
  or in plain words the repository holds) under or over one theirs
  names. A claim holds its Scope while an open pull request closes it;
  one whose agent wrote no code holds none.
  Nor does one whose pull request waits only for a person's yes: its
  "Waiting for a person's yes" comment, a feature's or a task's, the
  last word on it, every check on its branch's tip green, no reviewer's
  finding open and no person's comment since. That comment says other
  issues may be built on its files meanwhile; a check red, a finding
  open or a person's comment holds them again from the next pick, an
  issue taken meanwhile going on, and the pull request that merges
  second has its base merged in by the merge round, merging only green.
- **Its tests written first**, where the project routes the tester: an
  issue whose Validation names scenarios waits until the tester's Draft
  of its tests is open ([the triggers](triggers.md#on-a-schedule)), or
  the tester recorded another kind of proof in its place
  ([proof kinds](../../tester/docs/proof-kinds.md#a-proof-kind-not-always-a-new-test)):
  taken then, the kind and its reason in its agent's task.

`--issue <n>` looks at that one alone. Each ready issue passed over is
said in the run's verdict, with why.

## What waits is said on the issue

An issue the pick holds back for its own reason gets the developer's
comment, the claim's, edited in place on each run, never a second one:

- **Its tests not written yet**: why, and that the tester's Draft comes
  next.
- **Its Scope naming a file an issue the developer holds changes**:
  which one, the file, and that it is looked at again once that one is
  merged or let go.
  - **The files held**: its pull request's changed files, its diff
    from the merge base, not its Scope; read from `origin`, else its
    Scope and the files listed beyond it.
  - **Not a bug**: it merges on a person's yes; the comment names its
    pull request and that yes, and that the wait ends sooner once that
    pull request waits for nothing but the yes.
  - **A Scope marked as a guess**, a line starting `Guessed:`, waits on
    nothing: its paths were named before their code was read. Its
    words alone saying no code was given are no mark: prose is no fact.
- A person's hold (an assignee), a claim, or an open pull request
  closing it say themselves: nothing is written for them.

## The claim

GitHub does not assign an issue to an App: tried on 2026-10-29, the REST
API answered 403 for `workline-jn0v[bot]`, and GraphQL said "Assigning
agents is not supported with GitHub App installation tokens". So the
claim is a label, on every forge:

- **`workline:developing`**, the line's doing state, put on the issue,
  `workline:ready` taken off in the same call: one state at a time.
  Every role reads that label as the claim: no setting changes it.
- **A comment** saying it took the issue and what it passed over, with
  a hidden line, `workline:developer-act`: the commit the run read, the
  issue, the issues passed and why. The auditor reads it (below).
- **A person takes it over**: assign themselves. To give it back to
  the line, swap the label for `workline:ready`: the label taken off
  alone leaves the issue in no state, off the line.
- **No code, no pull request**: the comment says so, and when the issue
  is blocked for a person, its body unchanged
  ([letting a claim go](#letting-a-claim-go)). An agent that lists a
  reason for a person in `.workline/left.yaml` is blocked at once, each
  item sent to who its `to` names: a reason stated waits for nothing.
  A follow-up for the product owner alone states no reason: it is
  sent, and the claim waits `claim-hours`, as when the agent lists
  nothing. Meanwhile the claim holds no Scope: an issue overlapping it
  may be taken.
  - **A Draft already green**: a person may push to the tester's Draft
    (a guarded file too: the bounds on its pull request pass a person's commit, said)
    a change only they may make. Its agent writing nothing, the Draft's
    head is proven as it is; green, the pull request opens from it, no
    commit added.
- **Its pull request does not open**: the claim given back at once,
  what failed in the comment; the second time, the issue blocked
  ([when it does not open](pull-request.md#when-it-does-not-open)).

A held issue of a lower priority does not hold one of a higher priority
(priority 1 before 2, none last): the urgent issue is taken, and the
other keeps its pull request and commits, which may need a rebase. The
same priority still waits.

## Letting a claim go

A claim no pull request followed is let go by the developer's next run,
on any event, with or without an agent:

- **When**: `claim-hours` (24 by default) since the forge says the label
  was put on (GitHub's issue timeline, GitLab's label events, the local
  forge's own), and no open pull request says `Closes #n` or `Part of #n`.
- **Sooner, a new body**: a claim whose agent wrote no code is let go
  at once when the issue's body changed since the claim read it.
- **Woken for it**: Doing wakes no role, so the line's reconciler wakes
  the developer on such a claim, once, past `claim-hours` or on its new
  body. Until then it says the day the claim is let go in the issue's
  state comment, edited only when what it says changes.
- **No code, the same body**: past `claim-hours`, the claim is let go
  as any, never blocked. Its agent would get the same input again, so:
  - the claim's comment says the issue waits on its reporter, named,
    never called (a person of the project for a role's or a bot's
    issue), and keeps the claim's record;
  - the pick passes the issue over while its body is the one its agent
    ran on (`issue-passed`); a change to its body frees it.
- **Its pull request gone, the same body**: merged `Part of #n`, a part
  left for a person, or closed by a person. One workline closed (main
  changed its lines) is built again. Past `claim-hours`, the product
  owner weighs what is left of it: back to refine, its claim's label
  off; the claim kept; or blocked for a person, the reasons written.
  - A developer's run keeps that claim (`claim-left-to-line`): the
    line acts on the product owner's answer.
- **What**: `workline:developing` taken off, `workline:ready` put back on; the
  claim's comment edited to say why and what comes next. The issue is
  not taken again in the same run.
- **A day the forge does not say**: the claim is kept, said in the
  verdict (`claim-age-unknown`).
- **Taken again**: the line's reconciler wakes the developer on the
  issue let go, and on one it passed over for that claim
  ([the record](../../../docs/spec/routing.md#once-a-state-the-record)),
  and on one whose run ended with no verdict, said on the issue.

## With no agent

The issue is named in the run's summary; no claim, no branch
(principle 5). What waits is still said on its issue, and a stale
claim let go: neither needs judgement.

## What the auditor reads

The pick is the engine's own move, so the weekly sample does not ask a
judge to re-check it.
Its record stays on the issue, read with the code once that is built.
