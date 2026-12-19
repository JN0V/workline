# Reviewer — where it stands (2026-12-16)

**For rc.1:**

- **Status**: beta ([below](#to-leave-beta)).
- **Held-out score**: 7.22 ±1 of 10 (the scorer's known error), on 18
  cases, 3 runs from 6.94 to 7.50, the reader on Opus, on 2026-12-11
  ([results.tsv](../../../tests/evaluation/results.tsv), rows
  `c7d31ce6`, run `48727588666`). V1 signs a role at 8
  ([the bar](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#the-bars-kept-and-set)).
  The set was re-sealed on 2026-12-16; its next measure plays the new
  set ([the set](../../../docs/spec/conformance/heldout.md#sealed)).
- **Opt-in**: its routing, on `merge-request` (`workline init
  --review`), and on `schedule` and `issue` for the specs the product
  owner refines; the reader's BLOCK holding the merge
  (`ai-findings: block`; by default it warns). `workline review` runs
  by hand.
- **A run**: on a change, one Opus call, the reader, reading the
  repository at the head: on the held-out cases of 2026-12-11, 12 to
  91 s, 35 on average, about 21k fresh tokens (200k with cache reads)
  and 0.24 USD at API prices; 20 minutes at most. A spec: one call for
  its lenses, then one judge call for each important finding, 7k to 37k
  tokens in all
  ([measured](../../../docs/research/token-costs-measured.md#reviewer)).

**In one line:** reviews code on a machine (`workline review`) and on a
merge request (opt-in): the rules first, then one reader of the whole
change, which reads the repository at its head and answers each point
it blocks on or warns of at its place. It reads a spec too, through
lenses, quotes found again, each important finding judged: on a machine
and, after the product owner refines an issue, on the forge. The
developer fixes its findings in review rounds. In the V1 acceptance
round it reviewed every request of 9 issues, and their specs in refine,
on three real repository copies
([round 3](https://github.com/JN0V/workline/issues/1266#issuecomment-6803875764)),
with the change's lenses and judges, which the reader replaced on
2026-12-08 ([#2760](https://github.com/JN0V/workline/pull/2760)); a
spec keeps its own. Released in v0.9.0; beta.

Each try: up to 2026-10-13 in [tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md), an archive; since, in
its pull request's `## Tried`
([ADR-0043](../../../docs/adr/0043-a-try-is-told-in-its-pull-request.md)).

## Gaps to 1.0

Score 5/10, 2026-12-02, from the maintainer's analysis of that day. Each
gap: its ID, one line, `open` or `closed on <day>`, and the issues on
it, each a link. The product owner gives priority 1 only to an issue
that names an open gap here, or to a defect of the line holding one
([the
rule](../../product-owner/docs/priority-and-effort.md#the-path-to-10));
a gap closed here counts no more.

- **reviewer G1**: low recall on real changes — open. Issues:
  [#2392](https://github.com/JN0V/workline/issues/2392).
- **reviewer G2**: reads parts of a change, not the whole — open.
  Issues: none yet.
- **reviewer G3**: no recall measure on real use — open. Issues: none
  yet.

## To leave beta

Beta until the three criteria of
[ADR-0036](../../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md)
hold:

1. **Nothing buildable in Missing**: open. Left: the gaps the V1
   rounds found, in [Missing](#missing).
2. **The main issue validated on real use**: awaits the maintainer;
   v1.0 needs it ([ADR-0052](../../../docs/adr/0052-v1-0-when-the-core-roles-are-out-of-beta.md#amendment-2026-11-15-v10-is-the-v1-accepted)). No
   issue of the role holds a Validation section the maintainer has
   signed.
   - **The evidence**: V1 round 3, every request of 9 issues reviewed
     at its head and green, the developer's review rounds run by the
     line
     ([round 3](https://github.com/JN0V/workline/issues/1266#issuecomment-6803875764));
     on workline, a developer's pull request fixed in a review round,
     then merged ([#1141](https://github.com/JN0V/workline/pull/1141)).
   - **What the maintainer would sign**: a Validation for the role,
     such as "the reviewer's findings on a real change are fixed in
     review rounds before the merge", met by the evidence above; or name
     another.
3. **AI verdicts measured**: met for the lenses and judges, five runs
   a case: 55 of 55 planted defects found, no false finding verified
   ([the reviewer, measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/reviewer-measured.md);
   [the judge, measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md)).
   The one reader that replaced them on a change on 2026-12-08 is
   measured by the held-out set alone: 7.22 ±1 (above); a spec keeps
   its lenses and judges.
   On real use, the auditor's count of the lenses' weekly samples: of
   42 dropped findings drawn, 25 stand and 1 is false; of 40 kept, 16
   stand and 1 is false; the rest unproven or not read, no week
   answered by the maintainer yet ([the count](https://github.com/JN0V/workline/issues/155#issuecomment-6265992275)).

**The reader's BLOCK holds the merge on workline itself** (the
maintainer, 2026-10-15, for the correctness lens then,
[#360](https://github.com/JN0V/workline/issues/360)):

- **Set**: `ai-findings: {verifier: block}` in workline's
  `.workline/config.yaml`; the reader's BLOCK holds the merge there.
- **Why**: on the 70 reviews measured, a block on correctness held 29
  merges, all on true findings; no false block; no correctness defect
  let through.
- **The role's default stays `warn`**: the reader's BLOCK is shown as
  an Important that holds nothing.

## Built

Cases in
[tests/conformance/cases/reviewer](../../../tests/conformance/cases/reviewer);
its measure in
[tests/evaluation/cases/reviewer](../../../tests/evaluation/cases/reviewer)
and the held-out set.

- **One reader of a change**, one agent call reading the repository at
  the head, no lens nor judge; a point it blocks on is an Important at
  its place, a warning is owed an answer before the merge:
  `reader-blocks-and-warns`, `reader-warning-alone-passes`,
  `reader-warning-asks-an-answer`, `reader-call-counted-in-the-summary`.
- **Its BLOCK warns by default, holds under `ai-findings: block`**:
  `reader-block-warns-by-default`, `reader-block-holds-under-block`,
  `ai-findings-verifier-block-holds`, `ai-findings-own-lens-said-gone`,
  `ai-findings-bad-value-refused`.
- **A hold never lost, whatever its form**: written as a heading, under
  a colon, over a rule or a sentence, its reason on two lines, or in a
  form not read, which makes no answer:
  `reader-block-under-a-heading-is-kept`,
  `reader-block-under-a-colon-is-kept`,
  `reader-block-heading-over-a-rule-is-kept`,
  `reader-block-heading-over-a-sentence-is-kept`,
  `reader-block-reason-wraps-kept-whole`,
  `reader-block-in-another-form-is-no-answer`,
  `reader-warning-in-a-star-bullet-shown`; the clean answer in its
  common variants, a refusal quoting it no answer:
  `reader-clean-answer-in-backticks-passes`,
  `reader-clean-answer-in-plural-passes`,
  `reader-refusal-quoting-the-phrase-is-no-answer`.
- **No answer is no review**, never a pass, said on the merge request;
  asked again on the next run; an agent out of reach is
  `blocked-external`; a patch is never applied:
  `reader-no-answer-is-no-review`,
  `reader-no-answer-said-on-the-merge-request`,
  `reader-no-answer-read-again-on-the-next-run`,
  `agent-unreachable-is-blocked-external`, `reader-patch-refused`.
- **A block stands until a commit answers it**, never an answer alone;
  the reader asked again at each new head, never twice on one:
  `reader-block-answered-by-a-commit-goes`,
  `reader-block-still-true-stays`, `reader-call-counted-when-no-code-changed`,
  `reader-same-head-asks-nobody-again`,
  `tester-none-needed-other-finding-same-line-stands`,
  `block-stands-after-workline-merges-main`,
  `block-stands-when-its-file-is-moved`.
- **What the reader is given**: every commit's message, the issue it
  closes (its hold on the issue a finding there), the people's comments
  oldest first, the latest marked, the developer's and the tester's
  answers as a role's word, the pages of prose the change edits:
  `reader-is-given-every-commit-s-message`,
  `reader-issue-closed-read-and-blocked-on`, `reader-issue-unread-said`,
  `reader-is-given-the-latest-comment-marked`,
  `reader-is-given-the-developers-answer`,
  `reader-is-given-the-testers-answer`,
  `reader-is-shown-the-docs-the-change-edits`.
- **A change of any size read whole, in parts past one call**, never
  cut for its size
  ([#2963](https://github.com/JN0V/workline/issues/2963),
  [#2966](https://github.com/JN0V/workline/issues/2966),
  [#2967](https://github.com/JN0V/workline/issues/2967); [in
  parts](parts.md)): a line longer than a part in marked pieces;
  `review-not-whole` only for a part no agent read, a hold standing in
  it kept; no spend nor wait cap leaves it half read; one part out of
  reach leaves the next asked; its size a question, `change-size`
  ([tried](https://github.com/JN0V/workline/pull/3029)):
  `reader-*-in-parts`, `reader-behaviour-change-past-one-call-says-how-read`,
  `reader-line-longer-than-a-part-read-in-pieces`, `reader-part-*`,
  `reader-parts-*`, `reader-first-part-past-the-time-cap`,
  `reader-hold-stands-in-a-part-unread`,
  `reader-change-past-the-size-indicator-*`,
  `reader-many-small-hunks-counted-in-changed-lines`; what a cap leaves out said, the code
  whole: `reader-ignored-names-capped-code-whole`,
  `reader-ignored-names-go-before-the-code`.
- **Findings past `findings-weigh-at`**, weighed by the reader, each
  one shown, what it left said: `reader-findings-past-weigh-at-all-shown`.
- **The rule on the comments a change adds** (`internal-code`), a
  warning by default, no agent while it blocks: `ticket-code-in-comment`,
  `internal-code-in-a-file-git-quotes`,
  `rule-at-block-still-holds-the-review`, `internal-code-blocked-by-enforce`,
  `internal-code-bad-value-said`, `rules-block-still-comments`,
  `rule-set-to-warn-without-ai-passes-the-line`,
  `run-on-ready-held-by-a-rule-owes-every-lens`,
  `judged-lines-kept-when-no-lens-runs`.
- **Only code reviewed**, prose named exactly, commits read whole not
  asked again: `docs-only-asks-nobody`, `prose-files-alone-ask-nobody`,
  `code-named-like-prose-is-read`, `instruction-files-alone-are-read`,
  `push-without-code-asks-nobody`, `reviewed-commits-not-asked-again`,
  `release-version-bumps-ask-nobody`, `version-bump-elsewhere-reviewed`.
- **A rebase, a move or a merge of the base not read again**:
  `rebased-commits-not-asked-again`,
  `reader-rebased-commit-changed-by-a-conflict-reviewed-again`,
  `moved-file-unchanged-asks-no-lens`, `merge-of-main-asks-no-lens`,
  `workline-merge-of-main-asks-no-lens`.
- **No commit skipped when what its own pipeline runs changes**
  (`.github/`, `.gitlab-ci.yml`, `.workline/`, `pipeline-paths`):
  `ci-change-skips-on-the-record`, `reader-pipeline-paths-skip-no-commit`.
- **No agent on a draft**, the last review kept
  ([ready](ready.md)): `no-lens-on-a-draft`,
  `draft-with-no-agent-waits-for-a-person`,
  `every-lens-again-once-a-draft-again`,
  `every-lens-run-on-ready-unreachable-records-nothing`,
  `routing/draft-line-asks-no-agent`.
- **The run apart reads nothing**, the reader on the verdict's run
  ([apart](apart.md)): `warn-only-reads-nothing`,
  `warn-input-only-on-a-merge-request`.
- **One review at a time per merge request**: a push waits for the
  review before it to be written; each apply merges the record it
  finds; applied out of order, the newer kept:
  `reader-review-applied-when-a-push-lands-before-it*`,
  `reader-record-merged-when-two-runs-judged-before-either-applied*`,
  `reader-newer-review-kept-when-applied-out-of-order-on-gitlab`.
- **The record read only from workline's own account's comment**, nor
  one another edited last; on GitLab with a job token that may not list
  the members: `reader-record-edited-by-another-not-read`,
  `reader-record-read-without-the-members-on-gitlab`; tried on
  gitlab.com ([#565](https://github.com/JN0V/workline/pull/565)).
- **A merge request open before the reader**: its lens blocks and
  threads retired once the reader reads the head:
  `reader-retires-an-old-lens-block`, `reader-retires-an-own-lens-block`,
  `reader-line-thread-resolved-when-read-again*`.
- **A spec, on a machine and on the forge**, through lenses, quotes
  found again: `spec-*`. Each important finding judged by a call of its
  own, a judge's no dropping it, said ([the judge](judge.md)); the
  contradicted lens's judge reads the code the finding stands on:
  `spec-contradicted-judge-reads-the-code`.
  The code a spec names, by the shared picker
  ([the code picker](../../../docs/spec/code-picker.md)): `picker-*`,
  tried on [#1106](https://github.com/JN0V/workline/pull/1106#tried).
  Several a night, `specs-per-run`, the rest the next night; read on
  workline since 2026-10-17, after the product owner.
- **Its measure**: the evaluation's cases on the `shop` fixture
  (`TestScoreReview`, `TestReviewerWithFakeAgent`), and the held-out
  set's reviewer cases (above).
- **The developer's loop**: a fresh developer run fixes each review,
  the five whys at round three, a person past round five
  ([the developer's review loop](../../developer/docs/review-loop.md));
  its answer to a warning given to the reader at the next head (above).
  Ran on
  workline ([#1141](https://github.com/JN0V/workline/pull/1141)) and in
  the V1 rounds
  ([round 3](https://github.com/JN0V/workline/issues/1266#issuecomment-6803875764)).
- **A merge alone only after a review of its head**
  ([#1264](https://github.com/JN0V/workline/pull/1264)).
- **A spec read in refine's own run**, not at night
  ([#787](https://github.com/JN0V/workline/pull/787)).

## Missing

Gaps found on real use and in the V1 rounds
([round 3](https://github.com/JN0V/workline/issues/1266#issuecomment-6803875764)),
each said before or after 1.0:

- **The judge drops a defect** the code's comment calls intended
  (after 1.0, [#1357](https://github.com/JN0V/workline/issues/1357));
  found while a judge read each finding of a change; not tried since,
  on the reader nor on a spec's judge that reads the code.
- **Answers to a spec finding** missed: one given with
  `workline:accepted` never reaches the Scope; two rarer edge cases
  (before 1.0, [#1346](https://github.com/JN0V/workline/issues/1346)).

- **Simplicity blocking**: counted on 71 past pull requests while a
  lens read it; the reader's task does not ask it by name; blocking is
  not decided ([#2411](https://github.com/JN0V/workline/issues/2411)).

Parked:

- **The reader's BLOCK holding the merge by default**, once its real
  blocks on workline's pull requests have been counted (above): a
  default to change, not a gap
  (parked, [#1389](https://github.com/JN0V/workline/issues/1389)).
- **Untested code outside the change**: waits for the inspector's
  static-analysis results; decided then
  (parked, [#202](https://github.com/JN0V/workline/issues/202)).
- **Tries on real use**, nothing to build: spec review over more specs,
  on GitLab and in CI (the V1 rounds read every spec on a local forge);
  a run on ready a rule held, GitLab (the next pipeline with an agent),
  a block standing on a forge
  (parked, [#1391](https://github.com/JN0V/workline/issues/1391)).
