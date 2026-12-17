# Auditor — where it stands (2026-12-16)

**For rc.1:**

- **Status**: beta ([below](#to-leave-beta)).
- **Held-out score**: no held-out score; the held-out set holds no
  auditor case
  ([the set](../../../docs/spec/conformance/heldout.md#sealed)). Its
  six planted evaluation cases, on 2026-11-08: 6 of 6 earned every
  point ([results.tsv](../../../tests/evaluation/results.tsv), rows
  `6549cdd9`).
- **Opt-in**: the whole role: a weekly job in the forge's CI, or
  `workline sample` by hand
  ([the weekly sample](../../../docs/weekly-sample.md)).
- **A run**: one Opus call an act read, three more when its verdict
  goes against the act (a panel of three models): 1.7k to 7.3k tokens
  in, 0.01 to 0.05 USD at API prices, 4 to 27 s an act, rows of
  2026-11-08; a week capped at 400000 tokens
  (`sample: {ai-max-tokens}`).

**In one line:** re-checks, each week, one in ten of every role's acts,
per kind (`workline sample`): the docs the documentalist vouched for, the
product owner's acts, the reviewer's judged findings, the committer's
rewrites, the tester's acts, the developer's code, each against what it
was done on. The
docs' sample tried on a GitLab sandbox, its first scheduled run on
workline on 2026-10-05; the tester's acts read by a real judge on stub
acts ([#669](https://github.com/JN0V/workline/pull/669)); the product
owner's, the reviewer's and the committer's acts read by a real judge
on workline each week since W42, the developer's and the
documentalist's drawn, not read yet
([the count](https://github.com/JN0V/workline/issues/155#issuecomment-6265992275)).
Beta.

A try since 2026-10-13 is told in its pull request's `## Tried`
([ADR-0043](../../../docs/adr/0043-a-try-is-told-in-its-pull-request.md)).

## To leave beta

Beta until the three criteria of
[ADR-0036](../../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md)
hold:

1. **Nothing buildable in Missing**: met (2026-10-17). Every role's acts
   ([#205](https://github.com/JN0V/workline/issues/205)) are drawn and
   re-checked on the records
   [ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md)
   completes, the verdicts kept and counted
   ([#276](https://github.com/JN0V/workline/issues/276)), the product
   owner's issue folded in. The weekly sample's other gaps are parked
   ([#108](https://github.com/JN0V/workline/issues/108)): a judge of
   another provider, a week not run caught up.
2. **The main issue validated on real use**: awaits the maintainer.
   The bar ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#leaving-beta)):
   a week on workline lists verdicts for the acts of at least three
   roles, and the maintainer agrees with each false one. W45 lists
   verdicts for the product owner, the reviewer and the committer, 9
   false ([W45](https://github.com/JN0V/workline/issues/155#issuecomment-6742605949)).
   The maintainer would sign it with a 👍 on W45, or a 👎 naming the
   rows they contest. [#205](https://github.com/JN0V/workline/issues/205),
   the main issue, and [#155](https://github.com/JN0V/workline/issues/155),
   where the weeks are written, are parked since 2026-11-09.
3. **AI verdicts measured**: open, in two parts
   ([the bar](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#leaving-beta)).
   - **Planted**: six evaluation cases, a wrong act and its right twin
     for a reviewer's dropped finding, a committer's rewrite and a
     tester's tests, 30 of 30 in five runs (2026-10-29,
     [amendment](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#amendment-2026-10-29-the-auditor-measured)).
     Left: a product owner's closing and a false doc (after 1.0,
     [#1379](https://github.com/JN0V/workline/issues/1379)).
   - **Real use**: awaits the maintainer. The bar is 60 verdicts the
     maintainer answered over four weeks, at most one contested. W42 to W45 read
     90 acts, none answered yet
     ([the count](https://github.com/JN0V/workline/issues/155#issuecomment-6265992275)).
     They would sign it with a 👍 or a 👎 on each week's comment; the
     ratings agents posted in their name on 2026-11-12 are relabelled,
     not counted
     ([ADR-0068 §7](../../../docs/adr/0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated)). Its
     own issues closed as not planned are counted in the same comment:
     none opened yet.

## Built

- **The weekly sample of the docs vouched for**: documentalist's
  `sample-*`, forge's `*-sample-written`, engine's
  `job-summary-of-a-sample`.
- **The product owner's acts drawn**, each a person undid said, the
  level they suggest in the week's comment, and its `weekly-sample`
  said no longer read
  ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#settled-while-building)):
  product owner's `sample-*`, `weekly-sample-said-gone`. An issue under
  an older tracking title is left to a person: auditor's
  `sample-leaves-an-old-tracking-issue`.
- **Every role's acts drawn**, one in ten per role and kind, from the
  records each keeps, listed for a person
  ([#205](https://github.com/JN0V/workline/issues/205)): auditor's
  `sample-*`; a `checked` naming a commit a squash left off the branch,
  read from its merge request's head: documentalist's `sample-checked-*`;
  the head's commit that moved a `checked` says whose the move was — a
  person's not drawn, as all of W41's and W42's so far turned out — and
  who vouched ([#466](https://github.com/JN0V/workline/issues/466)):
  documentalist's `sample-squashed-*`.
- **Each act re-checked**, one call an act, its kind's question
  (`criteria/<role>/*.md`), a finding blind, never on a model that acted, false
  only with a quote found again, within the week's tokens
  ([#205](https://github.com/JN0V/workline/issues/205)): auditor's
  `verdict-*`. A grant of a size, `criteria/product-owner/size.md`: false where a split
  was possible
  ([ADR-0064, §6](../../../docs/adr/0064-size-is-a-target-not-a-wall.md#6-every-grant-observed)).
- **Its verdicts kept and counted**
  ([#276](https://github.com/JN0V/workline/issues/276)): a dispute
  settled by three judges, `panel-settles-a-dispute`; the week's rows
  hidden, the maintainer's 👍 or 👎 and named rows read, the count
  rewritten from every week, `count-*`; a true finding the judge
  dropped opened as an issue, each one,
  `dropped-true-finding-each-opened`. The count:
  [a comment kept on #155](https://github.com/JN0V/workline/issues/155).
- **The reviewer's findings judged, every run's**, from the line its
  summary comment hides for each, read at the head that run read, on
  GitHub and GitLab; the lines past the comment's size said, not drawn
  ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md)):
  auditor's `sample-reads-every-run-judged*`, reviewer's `judged-line*`.
- **The committer's rewrites, drawn at all**: a rewritten message carries
  `Workline-Role: committer` and `Workline-Model`, read on the commit or
  on its merge request's head
  ([#401](https://github.com/JN0V/workline/pull/401)): committer's
  `rewrite-carries-its-trailers`, `rewrite-trailers-join-the-authors`,
  `no-rewrite-no-trailer`; auditor's `sample-draws-every-role`.
- **The product owner's acts, on what they read**: each keeps `at`,
  `model` and `body` in the issue's state; the auditor reads the issue's
  text by that digest — the body now, else GitHub's edit history — and
  the code at `at`, judges apart from `model`, and leaves out an act an
  older engine recorded with no `body`, named: product owner's
  `acts-record-what-was-read`; auditor's
  `verdict-reads-what-the-product-owner-read`,
  `sample-leaves-out-an-act-with-no-body`.

- **The tester's acts** (2026-10-28): its tests, from its commit and
  the record on its Draft, which now keeps the scenarios read; an
  objection answered kept or rewritten, from its reply's hidden line; a
  curator's removal, from its commit and pull request; the five whys a
  third answer gave, drawn apart (step 8 of the tester); each with its
  own question (`criteria/tester/tests.md`, `kept.md`, `rewritten.md`,
  `whys.md`, `removal.md`)
  ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#amendment-2026-10-28-the-testers-row)): auditor's
  `sample-draws-the-testers-acts`, `verdict-reads-the-testers-acts`.
  Tried with stub tester runs and a real judge, on
  [#669](https://github.com/JN0V/workline/pull/669).
- **The developer's code** (2026-10-29): on its merge requests merged,
  its own commits and the record on its pull request; its question in
  `criteria/developer/code.md`
  ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#amendment-2026-10-29-the-developers-row)):
  auditor's `sample-draws-the-developers-code`. No real judge yet.
- **Its code in its folder** (2026-12-15): `roles/auditor/code`, once
  `internal/sample`; its panel asks the judge through the contract;
  move-only, the same cases pass ([pull request](https://github.com/JN0V/workline/pull/2970)).

## Missing

- **A product owner's closing and a false doc, planted** in its
  evaluation (after 1.0,
  [#1379](https://github.com/JN0V/workline/issues/1379)): a measure for
  criterion 3, not a gap in what is built, so criterion 1 holds.
- **Tries on real use**:
  - **the weeks, read** by the maintainer, W42 to W45 waiting (parked,
    [#155](https://github.com/JN0V/workline/issues/155));
  - **a product owner's act read on GitHub's edit history**, live
    (parked, [#155](https://github.com/JN0V/workline/issues/155));
  - **the developer's code re-checked by a real judge**: 4 drawn from W42 to W45,
    none read yet (parked,
    [#155](https://github.com/JN0V/workline/issues/155)).
