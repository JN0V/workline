---
sources: [roles/product-owner/role.yaml, roles/product-owner/code, roles/product-owner/code/acts, roles/auditor/code/acts.go]
checked: 15cc5ce09
verified: agent:claude-code
---
# Product owner — what it writes

Part of [the product owner](../README.md). What a run does, step by step:
[run.md](run.md).

## On each issue

The comment and the labels, then what it writes in the issue's body.

### The comment and the labels

- **One comment**, edited in place; posted anew, the old one deleted,
  when a proposal starts waiting on you — a new comment mails you, an
  edit does not
  ([ADR-0038](../../../docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md)):
  - what it did there last, and when — for its sections, one line:
    "Added: Validation (draft), Scope. Changed: —. See the issue's
    edit history.";
  - a question it asked: one line linking to the comment that asks it,
    never written twice;
  - what it proposes, in plain words; drafts it proposes, folded;
  - what you may answer, while the issue waits on you: a short list, one
    gesture a line;
  - set aside, when you took its label off;
  - what it knows of the issue, out of sight in an HTML comment — what
    it read, wrote, did, proposed, and what you undid —, so no mail
    holds it; the comment's source shows it.
- **Labels**: `workline:proposed` (GitLab: `workline::proposed`) while it
  waits on you; `workline:draft` while a draft of its own is left;
  `workline:to-refine`, `workline:ready`, or `workline:needs-tests`
  where the project routes the tester;
  `workline:blocked` taken off or
  kept when it reads a blocked issue again, or put on, the other state
  labels off, when it weighs an issue past `max-hops` for a person;
  `workline:size/large` when it grants a size
  ([how](run-proposals.md#what-it-proposes)); the project's kind label
  ([the kind](kind.md)). Checked at every run: set aside with no draft
  left, the issue loses `draft` and `to-refine`.
- **A milestone**: at `merge: {autonomy: enterprising}`, a feature made
  ready goes in the next open milestone, for its release candidate
  ([the release candidate](../../../docs/release-candidate.md)).
- **An assumption**: a question left unanswered past its delay is
  written under the issue's Assumptions, and said in the comment
  ([assumptions](writing.md#assumptions)).
### What it writes in the issue

- **Sections** written in the body, Need, Validation and a real example
  as drafts: a hidden mark only, the comment saying which are drafts;
  edit one and it is yours. To an outsider, a comment proposing them
  instead.
- **In the reader's order**: Need, Example, Validation, then a line,
  then the Scope; yours never moved
  ([writing an issue](writing.md)).
- **Each thing said once**: what an import or another role wrote above
  the sections, no person having edited it, becomes the Need draft —
  "Rewrote: the text on top as the Need" in its line; a draft saying
  again what is above it is not written
  ([how](writing.md#each-thing-said-once)). Your text is never touched.
- **What it writes reads as user docs**: plain words, a link for each
  decision cited (added when it wrote one bare), "(closed)" after a
  closed issue cited.
- **Looks done?** With `close-obsolete` off (the default), it says so on
  the issue, the code quoted, for you to close; it closes nothing. A
  ready issue goes back to refine meanwhile, so no developer builds it
  again; one a developer claimed keeps its claim.
- **A reply in one line** to your comments, 👀 on each.
- **On a split need**: one comment listing its parts and what they
  proved ([tracking](tracking.md#a-parent-and-its-parts)).

No line of its own text starts with `/`: GitLab would run it as a quick
action, on a comment or an edit.

## In the CI job's summary

Each night ([ADR-0035](../../../docs/adr/0035-the-engine-writes-the-jobs-summary.md)),
read-only, grouped, one line an issue linked to its page:

- **done alone**, **done, as a person accepted**: what it did alone, and
  on your yes;
- **set to Urgent, to check**: each Urgent it set, where the project's
  priorities are its settings' ([priority and effort](priority-and-effort.md));
- **proposed, waiting on a person**: what waits on you;
- **left to a person**, **set aside by a person**: the rounds spent, your
  "not now" — or your comment brought it back and asked for nothing more;
- **read, left incomplete**: an issue it read and could not complete —
  no file found for its Scope, nothing drafted —, with what you may do,
  said on the issue too;
- **next to build**: the first ready issues of the order;
- **stuck**: what waits on a person past `stuck-days`;
- **held back by the engine**: what the agent wrote and the engine did
  not do, and why — a question asked before left out, the rest written;
  nothing for you to do.

Each group lists 10 issues, then "and N more"; the waiting groups link
the saved filter on `workline:proposed`. The role's own line counts
issues, as you will see them: "issues: 2 done alone, 1 proposed to a
person, 5 set aside by a person"; a night whose agent was not asked says
so first, never "nothing to do". Each issue labelled is named; one past
`proposals-weigh-at` is said, and drafts from an earlier run not
labelled yet, so you are not mailed many at once, are said too. What the
role left for a later run is listed with its reason.

The proposing job, which writes nothing (`--no-apply`), decides the acts
already and says them: "to do alone, once applied", "to propose, once
applied". The applying job does exactly that plan.

`--json`, `--sarif`, `--code-quality` like any role.

## Where to look

- **What waits on you**: a saved filter on `workline:proposed` (GitLab: a
  label subscription works too).
- **What it did**: the job's summary, and the comment on each issue.

## The weekly sample

The [weekly sample of every role's acts](../../../docs/weekly-sample.md)
draws one in ten of each kind it did alone, with no setting:

- **Each act re-checked by the auditor** on what it read, kept in the
  issue's state with the act: `at`, the commit; `model`, the agent and
  model asked; `body`, a digest of the issue's text
  ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md)).
- **Each one a person undid** said, and a level suggested from them,
  never set
  ([ADR-0033](../../../docs/adr/0033-the-weekly-sample-draws-the-product-owners-acts.md)).
