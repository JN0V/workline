---
sources: [roles/product-owner/role.yaml, roles/product-owner/prompts/instruction.md, roles/product-owner/prompts/policy.md, roles/product-owner/code, roles/product-owner/code/acts]
checked: 15cc5ce09
verified: agent:claude-code
---
# Product owner — a run

Part of [the product owner](../README.md): what a run does, step by step.
What every run keeps track of: [tracking](tracking.md). What it writes:
[outputs](outputs.md). The contract of its acts:
[backlog acts](../../../docs/spec/backlog-acts.md).

## 1. What it reads first, with no agent

From each open issue's own state
([ADR-0038](../../../docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md)).
On `issue`, from that issue's alone: the other issues' comments are not
read, so a step of the line costs a few API calls, not one per open issue
([#804](https://github.com/JN0V/workline/issues/804)). Of what counts
across the issues, `proposals-weigh-at` is read from the labels;
`undone-weigh-at` waits for a run on the whole backlog.

- **A yes**: `workline:accepted` on an issue waiting on you. What its
  state proposes is done as recorded, its drafts made yours, the issue
  moved to `ready`; the role takes `workline:proposed` off.
- **A move back to refine still waiting** from before it needed no yes:
  done as recorded, its reason in the role's comment
  ([ADR-0059, amended](../../../docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-01-back-to-refine-needs-no-yes)).
- **Not now**: `workline:proposed` taken off by a person, without a yes.
  Its proposals are dropped; nothing is proposed there until the issue
  changes. A label a bot took off is put back.
- **An act undone**: a title, a priority, a milestone put back,
  `workline:ready` taken off, or put back after the role moved the issue
  back to refine, a split's part closed as not planned, a closing
  reopened. That kind is proposed on that issue from then on. Only
  the newest acts are watched, a fixed bound for now; an older one
  dropped from the watch is said in the summary, its issue named.
- **Parked**: an open issue labelled `workline:parked` is not read nor
  offered next, until a person takes the label off
  ([#1752](https://github.com/JN0V/workline/issues/1752)).
- **The first run after a report issue**: its record moves to each
  issue's state, and the report is closed with a link to the filter.

## 2. What the agent is given

On `issue`, its state `workline:to-refine` woken where the project
routes the role there, that issue alone, an import never read too
([the line of states](../../../docs/spec/routing.md#the-line-of-states)).
A `workline:blocked` issue with news, or a week on, too
([blocked, read again](../../../docs/spec/routing.md#blocked-read-again)),
and an issue past `max-hops`, to weigh: on, back to refine, or Blocked
for a person
([the line of states](../../../docs/spec/routing.md#the-line-of-states)).
An issue where a count or a clock crossed — a state at its WIP number or
past its age, a bug's reporter silent past the delay, a claim's pull
request spent —, to weigh: go, wait, or a person decides
([weighed, never counted](../../../docs/spec/routing.md#weighed-never-counted)).
Else a share of the open issues (`issues-per-run`), in this order:

1. an issue you commented on since it was read: waiting on you
   ("revise"), set aside, or neither — your word comes first; with it,
   a question or drafts of the role's left unanswered past
   `acts.ask.wait`, read once for it to weigh;
2. with `changed-needs` on, an issue built on what changed — a Need or
   Scope a person rewrote, the lines it was imported from —, set aside
   or not ([a changed need](tracking.md#off-by-default));
3. an act the role left for a later run;
4. a person's issue never read, newest first — one opened since the last
   run is read in the run that first sees it;
5. one whose code changed, or that a person edited or reopened, or the
   reviewer's spec findings to answer;
6. the catch-up: an import's or a bot's issue never read, oldest first.

Past `proposals-weigh-at` issues waiting on you, every issue is still
read: the role is told how many wait, and proposes only what it judges
you must decide now. No issue is left out for the role's context budget:
past it, the task is read in parts, one answer on the whole, and the
summary says so. The issues due past `issues-per-run` are said there
too, by number.

- A night whose agent was not reached, or whose answer was not read,
  says so, and takes no issue as read.
- The role's own comment is told by its hidden mark, never by who posted
  it: it may run with your token.
- One whose hidden record does not read holds its issue, a warning each
  run, never read as none — one an engine before v0.80.0 wrote, with
  `comments`, among them (`state-broken`):
  mend that comment, or delete it for a state anew.

### What each issue comes with

Each issue comes with:

- what the engine knows of it, who opened it — of the project or not —,
  which sections it has, which are the role's drafts and which yours;
- when its Need, Validation and Scope are there and Need and Validation are yours —
  your text on top, with no Need heading, is its Need —, that it may go
  to `ready` if evident: the agent judges that, the engine checks the
  sections;
- its comments, with who wrote each;
- the issues it cites, open or closed;
- the code it names, found by [the code
  picker](../../../docs/spec/code-picker.md) the tester and the reviewer
  share — a file linked on the forge counts; each definition of a name it
  writes as code, the lines it names, a file whole when it fits —, or
  else the repository's folders, to name the code to read from;
- for an issue imported from a file: that file's lines around its item,
  and its other lines naming the item's id — facts to refine from, not
  to ask you. Past a fixed bound of ids in a share, the others are
  named for the agent to search, and said in the summary.

## 3. What it proposes, what the engine checks

What it completes, how a blocked issue is read again, what the engine
refuses: [what it proposes](run-proposals.md).

## 4. A person's comment, and 5. the reporter

A comment brings back an issue set aside, or revises its drafts; an
outsider's issue gets a comment first, never a section written:
[people](run-people.md), which also holds
[importing a file](run-people.md#importing-a-file) and
[opening issues](run-people.md#opening-issues).
