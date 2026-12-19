# ADR-0038: The product owner proposes on the issue; a person answers there, with forge labels

- **Status:** accepted — built (amended below, five times on 2026-10-09, once each on 2026-10-10, 10-11, 10-17 and 10-27)
- **Date:** 2026-10-08
- **Amended by:** [ADR-0064](0064-size-is-a-target-not-a-wall.md#3-the-product-owner-decides-once-a-state-an-issue)
  (`split`, off by default, turns on past an issue's size, never where
  the project set it off)
- **Supersedes:** the report issue in
  [ADR-0018](0018-the-product-owner.md) ("one report issue") and
  [ADR-0025](0025-a-persons-tick-is-done-ignored-runs-pause.md) (ticks,
  back-to-act boxes, the pause); the level table of
  [ADR-0026](0026-the-product-owners-autonomy-is-a-level.md); where
  [ADR-0031](0031-the-report-opens-with-what-is-next-and-what-is-stuck.md)
  is shown
- **Builds on:** [ADR-0021](0021-the-product-owner-talks-with-the-reporter.md)
  (rounds with the reporter), [ADR-0023](0023-the-project-bot-keeps-a-gitlab-backlog.md)
  (who is of the project on GitLab),
  [ADR-0035](0035-the-engine-writes-the-jobs-summary.md) (the job's
  summary); principles 1, 4, 13, 14
- **Research:** [surfacing-proposals.md](../research/surfacing-proposals.md)
- **Amended by:** [ADR-0060](0060-the-person-is-on-the-loop.md#1-questions-time-out-as-lazy-consensus): a question unanswered past its level's delay (`acts.ask.wait`) becomes a written assumption; silence stays no yes to close, merge or release
- **Confirmed by:** [ADR-0068](0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated):
  silence is never a yes to merge, release or delete

## Context

- **The report issue was unreadable.** Its reader, the maintainer, could
  not tell what [#110](https://github.com/JN0V/workline/issues/110) was
  nor what to look at: a call to act, a next list, acts done, undo
  instructions, the autonomy table and how it works, on one page. On each
  issue, the role's only comment was a YAML block.
- **The role grew ahead of use.** Eleven decisions, about 7,000 lines of
  Go, about 150 conformance cases, "planted" 39 times in its status and
  trials; real use: one import and workline's own nights. Every objection
  became a mechanism: caps per kind, a moved share, demotion, a pause, a
  second judge, delays.
- **Twelve kinds × three modes × caps × three levels**: nobody could
  predict a run, and the levels did not say the maintainer's intent: how
  readily an evident issue reaches `ready`.
- **The ecosystem's answer** ([research](../research/surfacing-proposals.md)):
  the control on the item, the view as a filter; a dashboard with
  controls is Renovate's alone, and its maintainers want it split
  ([renovate#10924](https://github.com/renovatebot/renovate/issues/10924)).

## Decision

*Amended 2026-12-16: the owner decided that a count opens a judgement,
never a cut ([#3015](https://github.com/JN0V/workline/issues/3015)):
each number of the role is where it weighs, said in its task.*

### Refocus

| On by default | Off by default (the code stays) |
|---|---|
| refine (drafts) | milestone, order |
| ask the reporter | split, depend, rename |
| ready | close-obsolete |
| an evident duplicate | changed needs ([ADR-0032](0032-a-changed-need-flags-the-issues-built-on-it.md)) |
| sources | the weekly sample ([ADR-0033](0033-the-weekly-sample-draws-the-product-owners-acts.md)) |
| undo detection | the pause after ignored runs; the report's ticks |

- What is off comes back only when real use asks for it, each by a
  decision of its own.

### One autonomy axis

| Level | What the role does |
|---|---|
| `cautious` | notes and proposes |
| `normal` (default) | completes, and moves evident issues to `ready` alone |
| `enterprising` | completes, and moves issues to `ready` much more often |

- An outsider's issue is never moved to `ready` alone (ADR-0021 stands).
- An act done alone and undone by a person (`ready` taken off…) is
  proposed on that issue from then on; past `undone-weigh-at` undos of
  a kind across the issues, the role is told so and weighs each act of
  that kind, never demoted on the count alone.

### Shown on the issue, through forge labels

- **On each issue it completes or proposes on**: the label
  `workline:proposed` (GitLab: scoped `workline::proposed`) and **one**
  comment of the role, created once, then edited in place: what it did,
  why, what it wants from you, in a few lines.
- **The night's summary** goes in the CI job's summary (ADR-0035): what
  was done, proposed, left to a person, next and stuck. Read-only.
- **What waits on a person** is a saved filter on the label (GitLab: a
  label subscription or a board works too).
- **No report issue.** Migration: the first run reads the old record once,
  moves each issue's part to that issue's state, then closes the report
  with a link to the filter.
- **No global memory left**: what the record held (undone kinds,
  counters) moves to each issue's state, or is recomputed from them.

### How a person answers

| A person wants | They do | The role, next night |
|---|---|---|
| yes | label `workline:accepted` (bulk from the list) | moves it to `ready` |
| revise | a plain comment | puts 👀 on it, rewrites its draft in place, replies in one line |
| correct it themselves | edit the issue's body | the sections edited are the person's, never rewritten |
| not now | take `workline:proposed` off | proposes nothing more on that issue until it changes — that issue only, never a repo-wide demotion |
| it should not exist | close it | never reopens it |

- **Silence is never a yes.** Past `proposals-weigh-at` issues waiting
  on a person, the role is told the count and proposes only what a
  person must decide now; every issue is still read.
- **At most three rounds** (the draft and two revisions), then one line
  "left to a person" in the job summary, nothing more on the issue.
- **Reused, not new**: ADR-0021's bounded loop (`acts.ask.rounds`),
  extended to the project's own issues, with a revision count per issue.
- **GitLab**: scoped labels replace each other; `proposed` gone with
  `accepted` set is a yes, `proposed` gone alone is "not now". Amended
  below: on the Free plan they do not, and `accepted` present is the yes.

### Who counts

- Only the reporter's and the project members' comments, labels and edits
  (write level, by the forge's own permissions: GitHub's author
  association, GitLab's members as ADR-0023 reads them).
- Bots, strangers and "+1" are ignored: they never bring an issue back
  into a run.
- An act whose only evidence is an outsider's comment is proposed, never
  done alone.

### Notifications

- One mail per proposal (the comment, when created); one per reply to a
  person's comment.
- Everything else is silent: labels, reactions, edits in place.
- At most five issues a run during the trial.

### Not built

- A `revise` label, comment commands, @mentions of the bot, reactions as
  votes, a permission list of workline's own, reminders, a digest.

## Trial, then build

- **One week of real use** on workline and on the maintainer's GitLab
  project, at most five issues a run.
- **Measured**: proposals accepted unchanged, edited, revised, set aside,
  ignored.
- Nothing else is built before it ends.
- **Verified on sandboxes before building**:
  - how GitLab treats an unknown `/word` at a comment's start;
  - whether GitLab creates to-dos for bot users;
  - whom GitHub notifies for a comment by the Actions bot.
- **A known defect, checked first with a conformance case**: a person
  deletes a drafted section, and the next run writes it again. A section
  the role wrote and a person deleted counts as a "no" for it.

## Alternatives rejected

- **A dashboard issue of links only**, labels on the issues: smaller to
  build, the record stays where it is; but still a report in an issue,
  which its reader found illogical, and the job summary gives the
  overview with no object to keep.
- **A GitLab board** as the surface: it is a view over these labels that
  anyone may add, not a design of its own.
- **GitHub Projects**: GraphQL and a personal token or an App
  (`GITHUB_TOKEN` cannot reach user projects), GitHub only.
- **An explicit `workline:rejected` label**: a third label to keep; taking
  `proposed` off already says "not now", closing says "never", and a
  "never" kept repo-wide is memory a person cannot see.

## Consequences

- A person meets the role where the issue is, with the forge's own tools:
  a label, a comment, an edit, a close; bulk from the issue list.
- The role's docs and code still describe and run the report issue until
  this is built; the role's README says so.
- The build starts with conformance cases: the deleted section, a
  thread between two people (no new round), an outsider's comment (no
  read), rounds spent (silence).
- Settings that tune what is now off stay, read only when a kind is
  turned back on.

## Amendment (2026-10-08): built, two answers decided by the maintainer

**`workline:accepted` present is the yes, on every plan.** GitLab Free
keeps both scoped labels
([checked](../research/surfacing-proposals.md#checked-on-the-sandboxes)):
the role takes `proposed` off itself; either spelling of `accepted` is a
yes.

**An act undone is a proposal on that issue first.** Undone by a person,
that kind is proposed on that issue only; once undone `undone-weigh-at`
times across the open issues (3, from 1 to 20), the role is told and
weighs each act of that kind, asking a person where it judges one
should decide. One undo never switches `normal` off.

**What building it settled**:

- **One comment per issue**: the state comment, what the role did and
  proposes on top, the state folded.
- **The ticks and the pause go with the report**: no global memory;
  `ignored-runs-max` is said no longer read.
- **Off by default**: `changed-needs`, `weekly-sample` (reading every
  issue's state when on), the other kinds by their mode.
- **GitLab labels**: `workline::proposed`, `workline::accepted`.
- **Revise**: one revision a run, however many comments; a comment on an
  issue with no proposal is context.
- **Weighing what waits**: `proposals-weigh-at` (10), an indicator
  the role is told, never a cut.
- **The night's summary**, grouped, one line an issue linked, 10 a group
  then "and N more" and the filter: the proposing job decides the plan,
  reading only, and says it; the applying job does that plan
  ([On the issue](../spec/backlog-acts/on-the-issue.md)).
- **`enterprising`** raises each kind's `weigh-at`; `ready` never has a draft.
- **Reading order** (from [#270](https://github.com/JN0V/workline/pull/270)):
  answers, then a person's new issues newest first, the catch-up last.
- **No quick action**: a line starting with `/` is escaped, every role.
- **Migration**: an old report's proposals, acts, undos and closings move
  to their issues; its pause, ticks, measure and changes are dropped.

## Amendment (2026-10-09): what the first nights showed

The first gardening nights
([run 37895990993](https://github.com/JN0V/workline/actions/runs/37895990993))
and the maintainer's triage of the drafts it had left:

- **Silence on a new issue.** Three issues with a Need and a Validation
  got nothing: the agent drafted their Scope and Verification, named no
  file, and the engine dropped the whole refine. A Scope's files are now
  read from its text when none is given; a Scope naming none is left out,
  the rest written; an issue read and left with nothing is said.
- **Drafts a reader could not use**: a Need rephrasing the solution, a
  Validation as a formula, internal words, a closed issue cited as work
  to come. The agent writes for a reader, as the project's user docs
  are written, and never invents: too thin, several topics, or resting
  on a closed issue, it asks one plain question. The engine links a
  decision cited bare and says a cited issue closed.
- **A closing when `close-obsolete` is off** is said on the issue, its
  evidence quoted, for a person to close; the role closes nothing, and
  `workline:accepted` does not close it. Off stays off: no act.
- **Drafts are marked unseen**: the visible "Draft by the product owner"
  line contradicted the comment's `workline:accepted`; an edited draft
  is a person's. An import's origin line is hidden too.
- **Labels follow the state**: no draft left, no `workline:draft`; set
  aside with no draft, no `workline:to-refine` either.
- **The summary counts by issue** what a person sees — done, proposed,
  set aside —, says each line in plain words, no rule's name.

## Amendment (2026-10-09, evening): a person's word comes first

The night after
([run 37927365638](https://github.com/JN0V/workline/actions/runs/37927365638)):
the maintainer commented on two issues set aside, and the run read five
new issues instead; three issues an earlier engine had failed on were
never read again; five complete issues of the maintainer's got no
`ready`, the agent saying it "did not check who wrote" their sections.

- **A person's comment on any issue is read first**, with the answers:
  set aside, read and left, or never read. Before, only an issue
  waiting on a person was; the others came after the new issues, and a
  set-aside one, once read, still had every act dropped. The agent is
  told their word decides; on an issue set aside, to propose only what
  it asks for or opens again. Set aside, it is so no more once the run
  decides an act on it.
- **Said with the "not now"**: a comment written before the label came
  off is heard with it (the forge's label events); only one after brings
  the issue back.
- **The role's comment is told by its marker**, never by its author: the
  role may run with a person's token.
- **A fix reaches the issues it failed on**: an issue read and left with
  nothing — a section lacking, no code named, no act ever done, nothing
  waiting on anyone — under an older way of reading is read again once,
  after what changed, within `issues-per-run`. The way of reading is a
  number the engine keeps (`backlog.Reading`), raised by a change that
  may give such an issue an act; each issue's state keeps the one it was
  read under (`rules`).
- **The agent is told whose each section is**: a section not marked a
  draft is a person's; an issue whose four sections are there, Need and
  Validation a person's, is said open to `ready` when evident; what the
  level means is said. Whether it is evident stays the agent's judgment;
  the engine checks the sections, and an outsider's `ready` is proposed.

## Amendment (2026-10-09, night): brought back is not set aside

The next run
([run 37935841024](https://github.com/JN0V/workline/actions/runs/37935841024)):

- **Three issues the maintainer commented on after setting them aside**
  got a note each, "the issue is set aside and the comment opens
  nothing": the task still called them set aside, and told the agent to
  propose only what the comment asks for. Now the task says "Brought
  back by a comment from @x on <day>", quotes it, and has the agent
  treat it as any issue at its level — complete, propose, `ready` —
  unless the comment says otherwise ("not now", "leave it", "I'll do
  it"); then it stays set aside, said in the summary.
- **A good refine dropped for one question**: an outsider's refine,
  its four sections drafted, asked two questions, one asked before; the
  engine dropped the whole refine
  ([ADR-0021](0021-the-product-owner-talks-with-the-reporter.md)'s "never
  the same question twice"). Now only that question is left out, said in
  the summary; an `ask` with none left is still dropped. (No longer
  holds since 2026-12-19: a repeat is the agent's to judge, a proposal
  posted whole, [ADR-0021](0021-the-product-owner-talks-with-the-reporter.md)
  as amended by [#3169](https://github.com/JN0V/workline/pull/3169).)
- **Read again once**: `backlog.Reading` is 2. An issue a comment
  brought back, read under the older way and left aside, is read again
  once — the comment written after the label came off, by the forge's
  label events.

## Amendment (2026-10-09, late): fifteen issues a night for the trial

- **Five was too few**: the maintainer's backlog holds about fifty open
  issues; at five a night, issues a person commented on waited behind
  never-read ones.
- **The trial reads fifteen**, and weighs past ten completed or
  readied; `proposals-weigh-at` (10) tells it what waits on a person. Workline's
  own `.workline/config.yaml`; the role's defaults are unchanged.
- **No unlimited mode**: a run is one agent call holding every issue it
  reads, about ten thousand tokens each. Reading a whole backlog would
  need several calls a run, built only if real use asks for it.

## Amendment (2026-10-09, last): an issue a person reads

The maintainer could not read the backlog's issues, the role's drafts
and those written in sessions alike: the solution in the Need, paths
and issue numbers before the problem, no real case anywhere.

- **The person's part on top, the builder's below a line**: Need,
  an example (a bug: the steps to reproduce), Validation; `---`;
  Verification, Scope. The engine writes the sections it adds in that
  order, never moving a person's.
- **The four headings stay the ones required**; the example and the
  steps are drafts, never required: no change to what `ready` reads.
- **The instruction**: a one-line Need, one real example, Validation as
  named Given / When / Then scenarios in the issue's language, short
  sentences; no real case known, one question to the reporter. Its
  examples: a need and a bug from any project
  ([writing an issue](../../roles/product-owner/docs/writing.md)).
- **What it changed, in one line** on the issue: "Added: … Changed: …",
  the text before in the forge's edit history. It never changes a
  person's sentence, so nothing of theirs is quoted.
- **Found building it**: a heading written twice lost its first text;
  both are read now.
- **Measured before shipping**: ten issues drafted twice, old and new
  instruction, rated blind by the maintainer.

## Amendment (2026-10-10): what no person wrote, in plain words

Rated blind by the maintainer on ten real issues, the last amendment's
drafts won 6 of 6, were understood 4 of 6, accepted as is once: "still
too long, or not split enough". Not read:

- **Two imported issues**: a good question under the raw item of the
  old backlog file, 120 words of internal terms.
- **A reviewer's issue**: the code's words, the commit, the lens, the
  models on top.
- **The answer**: one long sentence, read on every proposal.
- **A question written twice**: in the role's comment and in the one
  naming the reporter.

Decided:

- **The text above the sections a role wrote is rewritten in plain
  words** while no person edited it: an import's item, another role's
  finding. The problem first, one real case, a builder's detail folded,
  100 words at most before the fold. An imported item is no longer "a
  person's words": the file stays theirs, the issue's copy is the role's
  until a person edits it.
- **The engine tells it, never the agent**: a digest of the text kept
  when a role opens the issue; before, an import's key, which holds one,
  or a finding opened by a bot and unchanged since the role last read it
  — an edit read before cannot be told. Rewritten once, again only for
  a person's comment; a person's text is never rewritten.
- **Kept**: the line saying where the issue comes from, the hidden
  markers; the text before is in the forge's edit history, named in the
  role's line: "Rewrote: the description, in plain words." It follows
  the refine's mode and level, as the drafts do.
- **The reviewer writes its issues so**: what a person sees, from its
  lens, on top; the cause folded; "Found by the reviewer role while
  reviewing <commit>, outside that change."; the lens and the judge
  hidden. A role reads no facet of another's: its instruction holds the
  rule in short, naming the product owner's page.
- **The answer is a short list**, one gesture a line.
- **A question is written once**, in the comment naming the reporter,
  which notifies them; the role's comment links to it.

## Amendment (2026-10-11): drafts in English

- **The role writes in English**, whatever the issue's language: the
  drafts, the Given / When / Then scenarios, its lines. The last
  amendment's "in the issue's language" is withdrawn.
- **Why**: real support for other languages means every engine line,
  conformance case and blind measure again per language
  ([ADR-0039](0039-issue-sections-are-read-by-meaning-the-kind-is-the-forges.md)
  rejects it); one sentence in the instruction would promise what was
  never tried.

## Amendment (2026-10-17): what the trial's first week showed

A week of nights on workline and on DomoticsCore: 18 issues waited on a
person, none answered.

- **A proposal is a new comment** ([#426](https://github.com/JN0V/workline/issues/426)).
  Edited into the role's comment, it mailed nobody: a forge mails whoever
  follows an issue for a new comment, never for an edit or a label
  ([research](../research/surfacing-proposals.md#what-each-forge-notifies)).
  When a proposal starts waiting on a person — the label put on —, the
  role's comment is posted anew, last, under the role's own account, and
  the one before is deleted.
  - Still one comment of the role's on each issue; one mail per proposal,
    none for an update. "Notifications" above now reads: one mail when
    the comment is created, one each time a proposal starts waiting.
  - The new one is posted before the old is deleted: the state is never
    lost between the two. A note GitLab lets only its author delete (a
    person's) is left; the last one is read, as before.
  - A comment created in the same run is not posted twice. A forge that
    deletes nothing (a `cmd:` forge, the local one) edits in place.
  - Rejected: a second, short comment per proposal (two comments of the
    role's, one more each time); a mention edited in (no forge lets a bot
    mention whoever follows, and GitHub mails nobody for an edit; GitLab
    only a user newly mentioned).
- **A run reads what fits** ([#427](https://github.com/JN0V/workline/issues/427)).
  Fifteen issues a night made a task over the role's context budget:
  four nights, no agent asked, the summary saying the issues were read.
  Now the task holds its `issues-per-run` issues, read in parts past
  the budget, one answer on the whole; a night whose agent's answer was
  not read takes no issue as read and says so. The budget and
  `issues-per-run` are unchanged.
  *Amended 2026-12-16: the owner's decision that a size never refuses
  nor blocks on its own; a task past the budget is read in parts.*
- **The cap holds the label too** ([#428](https://github.com/JN0V/workline/issues/428)).
  Upgrading from the report, one night labelled 15 issues, past
  `proposals-weigh-at` (10), its summary counting 1; the role then read
  nothing. Now a proposal the role weighed in this run is labelled, said
  past the number; one no agent weighed in this run (carried, or the
  engine's own) keeps its proposal, said, labelled once fewer wait. Each
  issue labelled is named in the summary.
- **A question past the night's limit waits for the next night**
  ([#430](https://github.com/JN0V/workline/issues/430)). The fourth
  question of a night became a proposal to be asked, labelled, one of
  the 15. A question is the role's to ask: past `acts.ask.weigh-at`
  the role weighs it, and one it leaves with `later` is held, never a
  person's to answer, its issue read again first. One
  an earlier engine recorded so waits on no one: its label comes off.
- **Workline's own issues are not the backlog**
  ([#429](https://github.com/JN0V/workline/issues/429)). The role asked
  its own bot what need the weekly sample serves. The weekly sample, an
  issue a role keeps in place and a demotion of the merge policy are now
  left alone, as the old report was; a bot's issue is the project's —
  "Who counts" above already ignored bots' comments —: nobody is asked
  there, and a refine is not addressed to the bot.

## Amendment (2026-10-27): a mail holds what a person answers

The second trial closed as not met: 13 mails in 3 nights on one project,
none of its 11 proposals answered
([#548](https://github.com/JN0V/workline/issues/548)).

- **The record is out of sight.** Each proposal's mail held about 7 lines
  for a person and about 30 of the role's record (YAML), folded on the
  page but shown in the mail. The record now sits in an HTML comment in
  the same comment: the forge shows it neither on the page nor in the
  mail's rendered part; the engine reads it back. What would end the
  HTML comment (`-->`) is escaped in it and read back as it was. A
  record an earlier engine folded still reads.
  - Still one comment of the role's on each issue, one mail per proposal.
  - Rejected: posting the comment short, then editing the record in (a
    forge may render the mail after the edit); a second comment for the
    record (one more mail when created).
- **The code first, then a question.** 4 of its 5 questions came before
  the role had read any code; one asked which names, in which files, the
  code holds. An `ask` beside a `sources` the same run does for the same
  issue is not asked: the issue is read again with its code at the next
  run, and asked then only what the code does not answer.

## Amendment (2026-12-08): an ask beside a sources is asked

The engine stated a guess as a rule: it dropped every `ask` beside a
`sources` the same run named for the same issue (`code-first`, above).
Per [ADR-0078 §2](0078-the-course-to-v1-measure-first-unbridle-the-roles.md)
(the engine states facts, the role judges; loosen first, restrict on
evidence), it is gone
([#2791](https://github.com/JN0V/workline/pull/2791)).

- **Asked now.** The ask is posted; the code named is read at the next
  run all the same.
- **Why.** In the held-out measure of 2026-12-07 it fired 5 times on 3
  issues: on one, the question was a product choice no code holds; on
  the two others, the code held all or part of the answer.
- **The risk.** The reporter asked what the repository answers, the
  case of [#548](https://github.com/JN0V/workline/issues/548), comes
  back. Only the prompt's "never ask what the code answers" stands
  against it, as the role's judgement.
- **The way back.** If the product owner's measure shows such asks, a
  guard narrower than "any ask beside a sources" comes back, on that
  evidence.

## Amendment (2026-12-17): no read again for an older way of reading

- **Gone**: "a fix reaches the issues it failed on" and "read again once"
  above ([#3102](https://github.com/JN0V/workline/issues/3102)): an issue
  read under an older way of reading is read when it changes, as any
  other; a state's `rules` still reads, no longer set nor acted on.

## Amendment (2026-12-18): no reader for records before v0.75

- **Gone** ([#3104](https://github.com/JN0V/workline/issues/3104)): the
  first run after a report issue, above: an open issue titled `Backlog —
  product owner` is read as any other, its record not moved, the issue
  not closed by the role; the state's `plain` and a kept proposal's
  `description`, written before v0.42.0: a state holding one does not
  read, said each run (`state-broken`) until a person mends its comment;
  an older engine's hold for scenarios, cleared; a proposal recorded
  without its act, read again; an `undone: ready` kept for a move of
  the line, taken off: one left counts as a person's undo.
