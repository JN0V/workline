---
sources: [roles/product-owner/role.yaml, roles/product-owner/code, roles/product-owner/code/acts, roles/auditor/code/acts.go, defaults/routing.yaml]
checked: eccf903f1
verified: agent:claude-code
---
# Product owner

```mermaid
flowchart LR
  when["<b>When</b><br/>gardening (opt-in)<br/>an issue to refine<br/>importing a file"]
  role(["Product owner"])
  alone["<b>Alone</b><br/>names the code,<br/>writes the Scope,<br/>asks what is missing"]
  proposed["<b>Proposed</b><br/>drafts, ready, closing,<br/>label workline:proposed"]
  person["<b>You answer there</b><br/>accept, comment,<br/>take the label off, close"]
  when --> role
  role --> alone
  role --> proposed --> person
```

For people: what the role does and how to set it. The AI never reads this
file. All roles: [the overview](../../docs/overview.md#the-roles). A run, step by
step: [docs/run.md](docs/run.md).

**Does**: keeps a project's open issues true to the code and ready to
build, between the need a person states and the result they accept.

- **Rewrites each issue into workline's form**: Need, Validation and
  Scope, in English whatever language the issue is in
  ([writing an issue](docs/writing.md)).
- **Proposes first by default** (`autonomy: cautious`): what it would
  change is on each issue, and you answer there
  ([alone or proposed](#alone-or-proposed)).

**Does not**:

- write code or docs (`writes: []`: the forge's issues only);
- write the Need or Validation of a person's issue as final;
- rewrite a Need, Example or Validation a person wrote or edited, or
  any section they deleted; their Scope it rewrites to answer the
  reviewer;
- write an issue's Verification: the tester writes it from its tests;
- move an outsider's issue to `ready`, nor one with a draft left;
- close as "not planned", or reopen an issue;
- keep a report issue, or any memory outside the issues.

## When

| Event | Fired by | Does |
|---|---|---|
| `schedule` | CI gardening, with `product-owner` in the `schedule` line | reads `issues-per-run` open issues, completes and proposes |
| `issue` | its state, `workline:to-refine`, where the project routes the role on `issue` ([the line of states](../../docs/spec/routing.md#the-line-of-states)) | reads that issue alone, at once: completes it, readies it to its tests or proposes it |
| `issue` | a blocked issue with news, or a week on ([blocked, read again](../../docs/spec/routing.md#blocked-read-again)) | sends it back, or says why it stays blocked |
| `issue` | an issue past `max-hops`, roles sending it back and forth ([the line of states](../../docs/spec/routing.md#the-line-of-states)) | weighs its history: sends it on, back to refine, or blocks it for a person |
| `import` | `workline issues import <file>` | opens each item still to do in a file as an issue ([the command](../../docs/commands-work.md#workline-issues-import)) |

## On each issue

- **Its one comment**, edited in place: what it did, what it proposes,
  what it wants from you. What it knows of the issue is in the comment,
  out of sight. Posted anew when it proposes something: one mail per
  proposal, holding only what it tells you.
- **The label `workline:proposed`** (GitLab: `workline::proposed`) while
  the issue waits on you: its drafts, or a proposal.
- **What waits on you** is a saved filter on that label.
- **The night's summary** is in the CI job's summary: done, proposed,
  left to a person, read and left incomplete, next, stuck, one linked
  line an issue, in plain words
  ([what it writes](docs/outputs.md#in-the-ci-jobs-summary)).

## How you answer

| You want | You do | Next run |
|---|---|---|
| yes | label `workline:accepted` (bulk from the list) | does what it proposed, makes the drafts yours, moves it to `ready`; takes its label off |
| revise | a plain comment | 👀 on it, rewrites its own drafts in place, replies in one line |
| correct it yourself | edit the body | what you edited is yours, never rewritten; an edited draft counts as accepted |
| not now | take `workline:proposed` off | proposes nothing more on that issue until you edit it or comment |
| set it aside | label `workline:parked` | no role works on it while the label is there |
| split it | a comment asking it | splits it, unless the project set `split` off itself; proposed at `cautious` |
| it should not exist | close it | never reopens it |

- **Silence is never a yes** to close, merge or release. Past
  `proposals-weigh-at` issues waiting on you, the role still reads every
  issue and proposes only what it judges you must decide now.
- **A number is where it weighs, never a wall**: past an act's number in
  a run, it does what matters most, and leaves the rest for a later run
  or asks you, its reason said.
- **A question you leave unanswered** waits for you at `cautious`, the
  default; at `normal`, past 24 h, the role writes its assumption on
  the issue for you to correct ([how long it waits](docs/settings.md#how-long-a-question-waits)).
- **Two rounds at most** at `cautious`, the default (the draft, one
  revision); three at the other levels (two revisions); then one line
  "left to a person" in the summary, and said in its own comment on the
  issue: who wrote, why it stops, what comes next.
- **Who counts**: the reporter and the project's people; their comment
  on any issue is read first; on one in refine, an answer to the
  reviewer's question too, its next run woken for it, what it settles
  written into the Scope, or proposed for your yes when it is in your
  Need, Validation or example. A `ready` that writes nothing of it is
  held once, the answer read again. A bot's, a stranger's or a "+1" comment
  never brings an issue back.
- Accepting many issues from the list is quick: read what you accept.
- **The same label on a pull request** is a yes to merge it, where the
  project sets a [merge policy](../../docs/engine/merge-policy.md).

## Alone or proposed

At `autonomy: cautious`, the default:

- **Alone**: names an issue's code; writes its Scope from the code;
  asks its reporter what is missing, and waits for the answer.
- **Proposed**, for you to accept: the Need and Validation drafts;
  moving an evident issue to `ready`; closing an evident duplicate;
  an issue's kind, bug, feature or task ([the kind](docs/kind.md));
  granting `workline:size/large`.
- **The body gets only the Scope** until you accept the rest.

At `autonomy: normal`, set in its settings or for the whole project
([autonomy](../../docs/autonomy.md)):

- **Alone**: all the above, the drafts written in the body; moves an
  evident issue to `ready` (Need, Validation, Scope, none a draft);
  closes an evident duplicate; labels an issue with no kind, once.

At every level:

- **Out of Blocked**: a blocked issue the line wakes it on, sent back
  to the state it came from or to refine; or kept blocked, its reason
  said afresh; put `workline:blocked` back to undo. A developer's ask
  for a file outside the Scope, or a run too big for its role, wakes it
  at once: it widens or narrows the Scope, splits the issue, grants it
  `workline:size/large` (proposed at `cautious`), or leaves it to a
  person
  ([how](../../docs/spec/backlog-acts/refine-blocked.md#a-blocked-issue-read-again),
  [split on size](../../docs/spec/backlog-acts/split.md#split-on-size)).
- **Back to refine**: a ready issue that no longer fits,
  its reason in its comment; put `workline:ready` back to undo.
- **Proposed**: past a cap a run; an outsider's issue to
  `ready`; an act whose only evidence is a stranger's comment.
- **Never invented**: an issue too thin, mixing topics or resting on a
  closed issue gets one plain question; one the code already does is
  said on it for you to close.
- **Written for a reader**: the person's part on top — a one-line Need,
  a real example, Given / When / Then scenarios —, the builder's below a
  line; in English whatever language the issue is in; plain words, a
  link for each decision cited, a closed issue said
  closed ([writing an issue](docs/writing.md),
  [what it writes](docs/outputs.md#on-each-issue)).
- **Each thing said once**: what an import or another role opened an
  issue with becomes its Need draft; your text on top is its Need; a
  draft repeating what is above it is not written
  ([how](docs/writing.md#each-thing-said-once)).
- **Undone by you** (`workline:ready` taken off or put back, a closing
  reopened…):
  that kind is proposed on that issue from then on; undone
  `undone-weigh-at` times across the issues, the role weighs each act of
  that kind and asks you where it judges you should decide.

## Settings

Under `roles: {product-owner: {settings: …}}` in `.workline/config.yaml`
([config reference](../../docs/config.md)); every key, with the off-by-default
acts: [docs/settings.md](docs/settings.md).

| Key | Default | Says |
|---|---|---|
| `autonomy` | the project's `autonomy`, else `cautious` | `cautious` proposes; `normal` completes and readies alone; `enterprising` does more a run |
| `issues-per-run` | `8` | issues read a run |
| `proposals-weigh-at` | `10` | issues waiting on you past which the role weighs each new proposal |
| `undone-weigh-at` | `3` | acts of a kind undone past which the role weighs each act of it |
| `untestable-label` | unset | a label for issues the line cannot test (needing real hardware, say): one carrying it is never moved to ready, the run says why, and it is not offered next, though `workline:ready`; remove the label and it goes on as any other. Unset, nothing changes |

```yaml
roles:
  product-owner:
    settings: {autonomy: cautious, issues-per-run: 5}
```

## Cost

- **One call a run** (standard tier, context budget 120k tokens,
  estimated; [what it cost](../../docs/research/token-costs-measured.md#product-owner)):
  `issues-per-run`, `code-lines-max` and
  `code-bytes-max` size it.
  A task past the budget is read in parts, one answer on the whole:
  no issue is left for the next run for its size.
- A person's answer, an accepted proposal, an undo: read with no agent.

## Without AI

Nothing is judged, but each issue gets its state, accepted proposals and
an `agreed` reply are still done, labels follow your answers, and the
summary says what is next and stuck.

**Status**: beta, nightly on workline's own issues and in the CI of
another project of its author's; [docs/status.md](docs/status.md); each try in its pull request ([before 2026-10-13](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/product-owner/docs/tried.md)).
