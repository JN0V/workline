---
sources:
  - roles/product-owner/role.yaml
  - roles/product-owner/code/acts
  - internal/line/issue/record/assume.go
  - internal/base/verdict/cut.go#CutRule
checked: cd2e26ebb
verified: agent:claude-code
---
# Product owner — settings

Part of [the product owner](../README.md). Under
`roles: {product-owner: {settings: …}}` in `.workline/config.yaml`
([config reference](../../../docs/config.md)). A key the project sets wins
over the level, field by field. The level: `autonomy` here, else the
project's top-level `autonomy`, else `cautious`; the task says which
([autonomy](../../../docs/autonomy.md)).

## The role's own

| Key | Default | Says |
|---|---|---|
| `autonomy` | `cautious` | how far it goes alone: `cautious`, `normal`, `enterprising` (below) |
| `issues-per-run` | `8` | issues read a run |
| `code-lines-max` | `1500` | lines of code given a run, all files together; a cut said in the run (`input-cut`, [how](../../../docs/spec/role-contract.md#one-run)) |
| `code-bytes-max` | `16000` | bytes of code given each issue read: 0, the lines bound it alone ([code picker](../../../docs/spec/code-picker.md#each-role)); a cut said in the run (`input-cut`) |
| `proposals-weigh-at` | `10` (1 to 100) | issues waiting on a person past which the role weighs each new proposal; it still reads every issue |
| `undone-weigh-at` | `3` (1 to 20) | acts of a kind people undo, across the issues, past which the role weighs each act of that kind |
| `next-listed` | `5` (0 to 20) | ready issues the summary lists as next; the others counted |
| `stuck-days` | `14` (1 to 365) | days an issue waits on a person before the summary says it stuck |
| `archived` | `[]` | files no longer a source: a change to their lines flags nothing |
| `changed-needs` | `false` | a changed Need or Scope flags the issues built on it |
| `moved-percent-weigh-at` | `20` (1 to 100) | with `milestone`, `order` or `effort` on: the share of the open issues moved in a run past which the role weighs each move |
| `repeated-percent-weigh-at` | `90` (1 to 100) | a draft whose words are past this share, in percent, already said above it waits for the role's next read, which writes it only if it adds ([each thing said once](writing.md#each-thing-said-once)) |
| `split-children`, `title-chars`, `milestone-chars`, `sources-named`, `blockers-named` | `6` (2 or more), `120` and `60` (1 to 255), `5`, `5` (1 or more) | where an act is said, not what the agent aims for (its instructions keep the defaults): past how many children a split makes, characters an issue's title and a milestone's hold, files an issue's sources name, issues one act says it waits on, the act is done all the same and said with the agent's reason, `split-children: 7 children, past about 6; kept, the agent's reason: …`, far past when over twice it |
| `priority`, `effort` | unset | where the project keeps each: unset, workline's own labels and no effort; `auto` finds it; `{in: labels, prefix: P}` names a family ([below](#priority-and-effort)) |
| `kinds` | unset | the label set per kind, the first the project has: unset, `bug`, `enhancement`, `task` ([the kind](kind.md)) |

A number out of the range in brackets is said in the run
(`setting-out-of-range`, a warning), and the run goes on: with the value
as set where it can run; under the least it needs (its low: 2 for
`split-children`, 0 for `next-listed`, 1 for the others), with that
least; a share past 100, with 100. A value
that is not a whole number stops the run.

No longer read, each said by the run:

- `ignored-runs-max`: the role never pauses.
- `weekly-sample`: the weekly sample of every role's acts draws the
  role's, with no setting.
- An act's `max`, `moved-percent-max`, `proposals-max`, `undone-max`,
  `repeated-percent-max`, `next-max`: renamed `weigh-at`,
  `moved-percent-weigh-at`, `proposals-weigh-at`, `undone-weigh-at`,
  `repeated-percent-weigh-at`, `next-listed`. A number is where the
  role weighs, never a wall; the old name is not read.
- `moved-percent-max` set alone, without its new name, is the one still
  read: its value is used as `moved-percent-weigh-at`, its range
  included, and every run asks to rename it.

A project still setting one is told so in every run.

## Each kind of act

`acts.<kind>.mode` is `act` (done), `propose` (on the issue, for a
person to accept) or `off` (dropped). `acts.<kind>.weigh-at` is a number
of acts a run, never a wall:

- **Past it**, the role does first what matters most.
- **What it leaves** waits for a later run, its reason said in the
  run's summary; that issue is read first next time. Nothing is
  proposed for it, and nobody is asked.
- **What it judges a person must decide** is proposed on the issue,
  with that reason. Nobody is asked on a number alone.

| Kind | `normal` | `cautious` | `enterprising` |
|---|---|---|---|
| `sources` | act, weigh-at 10 | | |
| `refine` | act, weigh-at 5 | Need and Validation drafts proposed (`drafts: propose`) | weigh-at 10 |
| `ask` | act, weigh-at 3, `rounds: 3`, `wait: 24h` | weigh-at 2, `rounds: 2`, `wait: never` | weigh-at 5, `wait: "0"` |
| `ready` | act, weigh-at 5 | propose | weigh-at 10 |
| `close-duplicate` | act, weigh-at 3 | propose | weigh-at 5 |
| `kind` | act, weigh-at 10 | propose | weigh-at 20 |
| `size` | act, weigh-at 3 | propose | weigh-at 5 |
| `open` | act, weigh-at 30 (importing) | | |

An empty cell is the `normal` value; `cautious`, the default, lays
its column over it. `ask.rounds` also bounds the
revisions a person's comments get: the first draft and one more at
`cautious`, two more at the other levels.
`kind.weigh-at` is also a pace on reading, never a cut on acts: that
many issues read for their kind alone a run, the others at the next
runs ([its light read](kind.md#issues-it-read-before)).

## How long a question waits

`acts.ask.wait` is how long a question to an issue's reporter, or a
Need or Validation draft no person accepted, waits for an answer:

| Level | `wait` | A question unanswered |
|---|---|---|
| `cautious`, the default | `never` | waits for the answer |
| `normal` | `24h` | waits 24 h, then the role writes its assumption; a feature's waits for the answer |
| `enterprising` | `"0"` | the assumption is written in the run that asks; a feature's waits for the answer |

- **Values**: a duration (`24h`, `90m`, `2d`), `"0"`, or `never`;
  anything else stops the run, said
  ([caps](../../../docs/spec/backlog-acts/autonomy.md#the-levels)).
- **Counted from the question's comment**, as the forge dates it,
  never from the issue's last update; a draft from when the issue got
  `workline:draft`, or from a person's later comment. Draft marks in a
  body that never had the label: from the role's first comment on it.
- **An answer before the delay** cancels it: no assumption. A bot's
  comment, an outsider's or a "+1" is none.
- **While it waits**, the line says so: on whom, and the day the
  assumption is taken; drafts waiting call no agent, a person's comment,
  edit or label does. **Past the delay**, it wakes the role once, with
  no agent until then: one call writes the assumption
  ([on the issue](writing.md#assumptions)), or weighs the drafts: ready
  as written, rewritten, or asked again, its reason said
  ([the line](../../../docs/spec/routing.md#once-a-state-the-record)).
  The delay alone never readies an issue; with no agent, nothing is
  readied and the run says the drafts wait for one.
- **A product choice is never settled by silence**: a feature's
  question or drafts, a question the role finds the issue leaves
  open, or one of its own on what the product should do (which
  behaviour, which cases, which channel, which wording a person
  reads), wait for the person, at every level. Drafts wait while a
  question does; the line says so once.
- **Silence is still no yes** to close, merge or release.
- **Not an objection's wait**: an objection to a tester's test with
  no word for 24 h asks a person, at every level, and no assumption
  is taken. That 24 h is fixed, not this delay
  ([the tester's objections](../../tester/docs/objections.md#the-answer)).

```yaml
roles:
  product-owner:
    settings:
      acts: {ask: {wait: 4h}}
```

## Off by default

The code stays; each comes back with a mode:

| Kind | Turned on, does |
|---|---|
| `milestone` | puts an issue in its release's milestone; moves one that slipped |
| `order` | sets an issue's priority, `workline:priority/1` to `/4` unless `priority` says where the project keeps it; a person's kept |
| `effort` | sets an issue's effort, Low to High, once, where `effort` says the project keeps it, on code the run read ([below](#priority-and-effort)) |
| `split` | splits a need too big into 2 issues or more, the need kept in their parent; past `split-children` (6), kept with its reason, said; off, still done on an issue past its size or where a person's comment asks it, unless set off ([how](../../../docs/spec/backlog-acts/autonomy.md)) |
| `rename` | renames a vague title; a person's kept |
| `depend` | says what an issue waits on: the forge's relation, or a line in its body |
| `close-obsolete` | announces an obsolete issue, closes it `days` later (7) on silence and a second judge's yes |

Off, `close-obsolete` still speaks: an issue the code already does is
said so on the issue, the code quoted, for you to close; nothing is
announced or closed ([its outputs](outputs.md)).

```yaml
roles:
  product-owner:
    settings:
      autonomy: cautious
      acts: {order: {mode: propose}, close-obsolete: {mode: act}}
```

## Priority and effort

Where the project keeps each issue's priority and effort
([examples](priority-and-effort.md)). Unset by default: workline's own
labels, and no effort read.

- **`auto`** finds where each is kept; `{in: labels, prefix: P}`,
  `{in: field, name: Severity}` or `{in: weight}` (the effort only)
  names it, the run stopped if the project has none; `names` reads a
  label no table knows as a level
  ([where the project keeps them](../../../docs/spec/backlog-acts/order.md#where-the-project-keeps-them)).
- **GitHub's fields** visible to members only: never shown, never
  proposed ([GitHub's fields](../../../docs/spec/backlog-acts/order.md#in-githubs-fields)).
- **GitLab's weight**: the effort only, never a parent's
  ([GitLab's weight](../../../docs/spec/backlog-acts/order.md#in-gitlabs-weight)).
- **Set once, only where empty**; a person's change stands
  ([set once](../../../docs/spec/backlog-acts/order.md#the-effort-set-once)).
- **The order** goes by the priority, then the effort, the lightest
  first ([ordering](../../../docs/spec/backlog-acts/order.md#ordering));
  Next shows each issue's cell ([examples](priority-and-effort.md#next)).
- **An effort** needs the `effort` act on (`weigh-at` 10 a run, 20 at
  `enterprising`), and is estimated only on an issue whose code the run
  read.

```yaml
roles:
  product-owner:
    settings:
      priority: auto
      effort: {in: labels, prefix: "effort/", names: {effort/xl: high}}
      acts: {order: {mode: act}, effort: {mode: propose}}
```
