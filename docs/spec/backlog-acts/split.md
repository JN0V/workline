---
type: reference
sources: [internal/line/issue/record/backlog.go, internal/line/issue/record/opening.go, internal/forge/forge.go, roles/product-owner/code/backlog.go]
status: draft
checked: 10dd995f0
verified: agent:documentalist
---
# Splitting and renaming

Part of [Acts on the backlog](../backlog-acts.md): breaking an issue into its parts, and setting its title.

## Splitting

```yaml
- split:
    issue: 12
    into:                                   # 2 children or more; about 6
      - title: "Keep the last row in the CSV export"
        need: "Every row exported, so a report counts what was sold."   # a draft
        validation: "The maintainer opens an export of a known day."    # a draft, quoting the parent's Verification items it delivers
        scope: "WriteRows in src/export/csv.go."
        sources: [src/export/csv.go]
      - title: "Quote commas in exported cells"
        ...
    why: "Two needs, each proved by its own test."
```

An issue too big to be one need is broken into its parts (ADR-0022):

- **Checked**: 2 children at least (`split-size`), each a title of one
  line a forge takes, 255 characters at most, no two alike
  (`split-title`), its Need, Validation and Scope written
  (`split-sections`), a `verification` left out, the tester's, its
  Scope's files one at least, files of the commit (`sources-unknown`);
  the issue's state must read.
- **Past what is usual, kept**: more than `split-children`, about 6
  (`split-size`), a child's title past `title-chars`, about 120
  (`split-title`), a part's files past `sources-named`, about 5
  (`sources-unknown`): the split is done, each said in the run's
  findings (warn) in the count's sentence with the agent's `why`; never
  dropped on the count. A title no forge takes is
  dropped, the agent told to reword it. One whose state lists
  children already is never split again (`already-split`); nor twice in one
  run, nor renamed twice: the first that passes its check is kept
  (`once-a-run`).
- **Asked by a person**
  ([#1667](https://github.com/JN0V/workline/issues/1667)): the latest
  comment of a person of the project asking a split, in their words,
  turns `split` on for that issue, where it is off by default: the split
  quotes it (`quote: {issue, text}`), and the engine finds those words in
  a comment of a person of the project, never a bot's. What they mean is
  the role's to read
  ([ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)):
  the split is proposed, for their yes. Where the project set it off
  itself, dropped (`split-off`), said on the issue.
- **The parent's Verification**, when it has one: the product owner
  quotes each item, word for word, in the scenario of the child's
  Validation that delivers it, so the parent's comment says it proved
  once that child closes, by the tests the tester declares for that
  scenario
  ([a parent and its parts](parent.md), [#1279](https://github.com/JN0V/workline/issues/1279)).
  Its judgement, not checked: an item no child quotes reads "not proved".
- **Each child** is opened through the one way ([Opening issues](opening.md)), keyed by
  the parent and its title, case and spaces aside
  (`split=<parent>/<8 hex>`): a line `Part of #12.`, its sections — Need and Validation as drafts, as `refine`
  writes them —, "Opened from #12 by the product-owner role."; the labels
  `workline:to-refine` and `workline:draft`; its own state, its sources,
  confirmed at the commit. Not `needs-triage`, not counted in
  `issues-max`. A child closed already is left closed (`issue-closed`),
  and still counted among the parent's children.
- **Linked to its parent** (`AddSubIssue`): a sub-issue on GitHub; on
  GitLab a task — converted and given its parent through GraphQL, read
  and acted on by REST afterwards as any issue; elsewhere, or when the
  forge refuses, a task list in the parent's body, under `## Sub-issues`
  (`- [ ] #13`), after its text, which stays.
- **The parent** keeps its need, milestone and priority; its state gets
  the children (`split`), last — a run stopped half-way, resumed, finds the
  children it opened — and the digest of its body when the engine listed
  them there, so it is not read again for its own change. A split moves
  nothing: it is not counted in the moved share; the children, never read
  yet, are read and ordered at the next run.

## Split on size

```yaml
- split: {issue: 12, too-big: true, into: [...], why: "export and import each pass their own tests"}
```

An issue past its size
([ADR-0064, §3](../../adr/0064-size-is-a-target-not-a-wall.md#3-the-product-owner-decides-once-a-state-an-issue)):
a run on it crossed its size, or the product owner predicts it at ready
([its size at ready](refine-size.md#its-size-at-ready)).

- **On where `split` is off by default, never where the project set it
  off** (`split-off`, naming the grant), in the mode of `split.too-big`:
  `act` at `normal` and `enterprising`, `propose` at `cautious`, within
  `split`'s `max`. `too-big` is `act`, `propose` or `off`: anything
  else stops the run (principle 12); one the project removed
  (`too-big: null`) is `propose`. The task tells the agent split is on
  past an issue's size only where it is: not at `too-big: off`, nor
  with `split` set off.
- **Only where the run judged the size**: the issue the line woke the
  role on, asked on its size or in refine; else dropped
  (`too-big-unasked`), `split` keeping its mode.
- **Split or grant**: split when the parts each pass their own
  scenarios apart; when none can, grant it `size` `large`, never
  split it. The issue saying its parts fail apart is evidence, not the
  test
  ([granting a size](refine-size.md#granting-a-size);
  [#1193](https://github.com/JN0V/workline/issues/1193)).
- **A bug, its tests first** ([#1212](https://github.com/JN0V/workline/issues/1212)):
  split once the tester's Draft of it holds its tests, the reporter's
  symptom red; else dropped (`bug-tests-first`; `bug-tests-unread` when
  the Drafts cannot be listed).
  - At ready, predicted past its size: `ready` with `too-big: true`
    (kept in its state, `split-after-tests`). It goes to its tests.
  - Its tests written, the line blocks it on its size before the
    developer (`size-predicted`), and asks the product owner at once:
    split, grant, or back to ready.
  - Blocked on a crossing, the tester's own run perhaps, it may be split
    with no Draft: each part gets its own tests.
  - Where the line runs no tester, or a person said yes, as before.
- **Depth 1**: a part of a split (`Part of #N.`) is never split for its
  size (`split-depth`); it may be granted `size` `large`.
- **The rest as any split**: the checks above, the parent kept open
  until a person accepts it from its parts
  ([ADR-0029](../../adr/0029-a-parent-is-accepted-by-a-person-from-what-its-parts-delivered.md)),
  each part with fresh budgets: a new issue, a new record.
- **Not proven by the engine**: the product owner's prediction is its
  judgement; the auditor samples splits, a split whose parts cannot
  pass apart a false act.

## A person's part

```yaml
- split: {issue: 12, into: [{title: "Export orders as CSV", ...}, {title: "For a person: Run the export's tests on push", sources: [.github/workflows/ci.yml], ...}], why: "the workflow is a file only a person changes"}
- rename: {issue: 13, title: "For a person: Run the export's tests on push", why: "its whole Scope is a file only a person changes"}
```

A Scope changing a file only a person changes — one of the CI's files
(`.github/workflows`, `.github/actions`, `.gitlab-ci.yml`,
`.gitlab/ci`, `.workline`), or one CODEOWNERS gives an owner, all of
them where it gives every file one — goes to a person as an issue of
its own ([#2186](https://github.com/JN0V/workline/issues/2186)).

- **Split off**: its code part and a part titled `For a person: `,
  that part's `sources` those files alone (`person-part`), another
  part left to the line (`person-split`).
- **Retitled**: a Scope whose every path is such a file is not split:
  the issue itself is renamed `For a person: …`, no parent made; one
  naming a file the line may change, one to add included, is dropped
  (`person-rename`).
- **On where `split` or `rename` is off by default, never where the
  project set it off**: `act` at `normal` and `enterprising`, `propose`
  at `cautious`, as a split on size.
- **Assigned**: each `For a person:` issue, a part opened now or an
  issue retitled, to whom `forge.Whom` names for the project's
  settings, the first owner CODEOWNERS gives for `.workline/`; nobody
  when there is none. No label is added; a part found again on a run
  resumed is not assigned again.
- **The parent points to it**: its comment says the product owner
  leaves it to a person, in that part; it waits on its parts as any
  split's parent.
- **A file named as context** changes nothing: no split, no retitle;
  the issue is readied as usual. Which a Scope changes is the product
  owner's reading; that the files are a person's, the engine's.

## Renaming

```yaml
- rename: {issue: 12, title: "The CSV export drops the last row", why: "\"bug\" says nothing of the problem."}
```

Sets the title alone, one line a forge takes, 255 characters at most:
past it, dropped, the agent told to reword it; past `title-chars`, about 120,
kept, said with the agent's `why` (`rename-title`, warn);
the title it has already is dropped (`title-same`). The issue's state
records the title set. The title an issue was opened with is its
reporter's and may be renamed; after the role's, a title other than the
one recorded is a person's: the act is dropped (`title-kept`), the task
shows it as a person's. No quote; the state must read.

Split and rename on an issue opened by someone without write access (not
a bot, nor a role) are proposed, not done (`reporter-outside`), as moving it to ready — to the
project, on the issue: the text of a need is the reporter's to agree to
([The conversation with the reporter](conversation.md)), how the backlog cuts and names it
the project's. The label `workline:accepted` lifts all three.
