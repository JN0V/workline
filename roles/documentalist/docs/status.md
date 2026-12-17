# Documentalist — where it stands (2026-12-16)

**For rc.1:**

- **Status**: beta ([below](#to-leave-beta)).
- **Held-out score**: no held-out score; the held-out set holds no
  documentalist case
  ([the set](../../../docs/spec/conformance/heldout.md#sealed)). Its
  evaluation, on 2026-11-08: 11 of 14 cases earned every point;
  on 2026-11-26, a real page with seven wrong claims scored 1 to 3 of
  12 in three runs
  ([results.tsv](../../../tests/evaluation/results.tsv), rows
  `6549cdd9` and `2d69e7231`).
- **Opt-in**: the `pre-push` count (`workline init` routes it);
  gardening, which needs a scheduled CI job; the weekly sample
  (`sample`, unset); a command checking code examples
  (`examples: {check}`); the code every file of which a doc must
  describe (`documented`). On by default: the merge request's check
  and judging a doc too large in parts.
- **A run**: a push counts with no agent. A doc judged, Sonnet: 4k to
  22k tokens in, 0.02 to 0.13 USD at API prices, 3 to 31 s; in parts,
  25k tokens, 0.16 USD, 42 s (rows of 2026-11-08). The real page
  above: 155k to 234k tokens, 0.36 to 0.75 USD, 2 to 3 minutes. A run
  is capped at 400000 tokens (`ai-max-tokens`).

**In one line:** usable every day on a GitHub or GitLab repository that
takes merge requests: docs judged on each one and gardened at night, by
Claude in CI from a release of workline ([CI](../../../docs/ci.md)),
fixes proposed in a comment, never pushed to the branch. Beta: judging
docs too large in parts, on by default, ran six nights on DomoticsCore
and workline; a fix in parts once followed a stale code comment, and
once made a true line false, each now refused.

Each try: up to 2026-10-13 in [tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md), an archive; since, in
its pull request's `## Tried`
([ADR-0043](../../../docs/adr/0043-a-try-is-told-in-its-pull-request.md)).
Sandboxes for trying CI: github.com/JN0V/workline-sandbox, its fork
jn0v-lab/workline-sandbox, gitlab.com/JN0V/workline-sandbox (its tokens
masked variables, the GitLab one expiring about 2026-10-31).

## To leave beta

Beta until the three criteria of
[ADR-0036](../../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md)
hold:

1. **Nothing buildable in Missing**: **open**, one bug, after 1.0
   ([#1361](https://github.com/JN0V/workline/issues/1361)); met on
   2026-10-18 before it. A doc judged
   on its change alone is read in parts at night (Built:
   [#462](https://github.com/JN0V/workline/issues/462)); moving its
   `checked` is built, on since its bars held at the second measure
   ([#482](https://github.com/JN0V/workline/issues/482)). No commit on a
   person's pull request for a doc only read is built (Built:
   [#463](https://github.com/JN0V/workline/issues/463)). DomoticsCore's
   docs to split are done
   ([DomoticsCore #211](https://github.com/JN0V/DomoticsCore/pull/211)).
   [#120](https://github.com/JN0V/workline/issues/120) is fixed in its
   simple version (Built: a doc judged on its diff);
   [#121](https://github.com/JN0V/workline/issues/121) too (Built: code
   examples said unverified, or checked by the project's command), a
   model reading them parked
   ([#353](https://github.com/JN0V/workline/issues/353)).
2. **The main issue validated on real use**: **awaits the
   maintainer**. Its Validation was held by
   [#464](https://github.com/JN0V/workline/issues/464): a merge request,
   a night's gardening, and nothing false staying past a week's docs
   pull request, in two weeks on two repositories
   ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr):
   it was "nothing false landing", as the issue still reads).
   [#464](https://github.com/JN0V/workline/issues/464) is parked until
   after V1, so no open issue holds it.
   - **What the maintainer would sign**: reopen
     [#464](https://github.com/JN0V/workline/issues/464), or name another
     issue, then sign its Validation from workline's weekly docs pull
     requests (for example
     [#1217](https://github.com/JN0V/workline/pull/1217) to
     [#1220](https://github.com/JN0V/workline/pull/1220), merged
     2026-11-08 and 11-09) and a second repository's weeks, not gathered
     yet.
3. **AI verdicts measured**: **met** (2026-10-17). Step 4 of
   [ADR-0014](../../../docs/adr/0014-checked-is-earned-by-what-was-read.md#4-acceptance-written-before-it-is-measured)
   holds, at the third run, on the held-out set: the bars and runs in
   [research](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-fixes-reviewed.md#the-held-out-set-adr-0014-step-4)
   and [tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md) (2026-10-01 to 10-02). The `drifted` cases,
   five runs each, and how to run them again: [the
   evaluation](../../../docs/spec/conformance/evaluation.md#real-shapes).
   Every evaluation case, five concordant full runs on one engine: 12 of
   14 at be99f444, after the guard of
   [#451](https://github.com/JN0V/workline/pull/451)
   ([the documentalist, measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-measured.md#after-the-guard-2026-10-17-afternoon));
   the last two that evening at 2c532600, after
   [#460](https://github.com/JN0V/workline/pull/460)
   ([measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-measured.md#the-last-two-cases-met-2026-10-17-evening)).

## Built

Cases in
[tests/conformance/cases/documentalist](../../../tests/conformance/cases/documentalist);
its evaluation in
[tests/evaluation/cases/documentalist](../../../tests/evaluation/cases/documentalist).

- **Suspect docs from git history**, cascades cut, propagated at
  gardening: `stale-docs-reported`, `suspect-*`, `range-*`,
  `cascade-is-cut`, `product-doc-waits-for-gardening`. A release tool's
  bump makes suspect only the docs that pin the version it replaces,
  never one naming it as history
  ([#346](https://github.com/JN0V/workline/issues/346)); in a code block,
  the code pins under any key, `since:` too
  ([#571](https://github.com/JN0V/workline/issues/571)): `version-bump-*`.
- **Hygiene without AI**: budgets, duplicates, links (lychee), identifiers
  gone, superseded decisions, derived blocks, code no doc describes,
  sources gone: `budgets-reported`, `duplicates-reported`,
  `dead-links-reported`, `external-links-*`, `identifier-gone-*`,
  `superseded-decision-*`, `derived-block*`, `undocumented-code-reported`,
  `source-gone-reported`.
- **Adoption** (`workline init`), each doc's sources proposed: setup's
  `init-*`.
- **A suspect doc judged whole**, its sources whole beside the diffs; a
  fix it cannot vouch for kept, `checked` left:
  `sources-whole-beside-the-diff`, `suspect-doc-fixed`,
  `stale-doc-confirmed`, `fix-kept-without-vouching`.
- **A fix grown past a tenth of its doc is weighed, never refused on the
  share**: a judge reads its added lines against the sources, a line
  untrue refused for that fact; a size crossed, a pointer long, a dedupe
  line reworded, a budget unset, each said; a refused doc left out:
  `fix-may-grow-a-doc-a-little`, `patch-grown-past-a-tenth-weighed`,
  `patch-grown-untrue-refused`, `patch-grown-no-judge-said`,
  `fix-crossing-a-budget-said`, `split-a-page-long-pointer-weighed`,
  `budget-unset-said`, `refused-doc-left-out-others-applied`.
- **`checked` after a squash or a rebase**:
  `doc-fixed-in-a-squashed-merge-request`,
  `doc-fixed-in-a-rebased-merge-request`,
  `judged-in-a-rebased-merge-request`.
- **A shallow clone said, never a silent pass**: `shallow-clone-*`,
  setup's `doctor-shallow-clone`.
- **On each merge request**, GitHub and GitLab, the fix in one comment,
  a diff to apply, nothing pushed to the branch, no `checked` moved
  ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr)):
  `patch-in-a-comment-on-the-merge-request`, `patch-comment-*`.
- **Suspect only when a line it names changes**, for a doc writing names
  in backticks
  ([ADR-0014, amended](../../../docs/adr/0014-checked-is-earned-by-what-was-read.md#amendment-2026-10-21-suspect-only-when-a-line-it-names-changes)):
  `suspect-only-when-a-named-line-changes`.
- **A patch refused on a merge request only warns**, asked once:
  `refused-patch-warns-on-a-merge-request`.
- **The push counts suspect docs**, asks nothing, reading only the docs
  its commits touched, in 0.8 to 2.4 s
  ([tried](https://github.com/JN0V/workline/pull/531)); the merge request
  reads those alone too: routing's
  `pre-push-line`, `push-touching-no-source-reads-no-doc`,
  `push-checks-the-docs-it-made-suspect`,
  `push-changing-a-doc-reads-it-not-its-sources`,
  `repository-checks-left-to-main`, `only-what-the-range-changed`.
- **The whole repository's checks on main after a merge**, once, no
  agent, in one issue edited only when what it lists changes
  ([main after a merge](../../../docs/main-after-merge.md);
  [tried](https://github.com/JN0V/workline/pull/544)):
  `repository-checks-on-main`, routing's `main-*`.
- **Gardening weekly**, Sunday 18:07 UTC on workline, one merge request a
  task, at most 3 waiting; a doc another open merge request changes left
  to it ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#build-order),
  step 7): `docs-pr-skips-a-doc-an-open-merge-request-changes`; not
  asked again while it is open, a doc judged in parts while any merge
  request changes it, the next doc going
  ([#356](https://github.com/JN0V/workline/issues/356)): `gardening-*`,
  `judged-not-asked-again`, `task-waits-for-its-merge-request`,
  `parts-go-while-suspect-waits`, `parts-record-waiting-not-judged-again`,
  `parts-judged-once-a-run`, `condense-waits-for-its-merge-request`.
- **Its stale merge requests rebuilt or closed**: `gardening-branch-*`.
- **Nothing merged into people's pull requests**
  ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#build-order), step 10):
  `persons-branch-left-update-branches-gone`.
- **No commit on a person's pull request for a doc only read**
  ([#463](https://github.com/JN0V/workline/issues/463)): its record kept
  in the documentalist's comment, read by the next push, written on `main`
  by gardening in `records`; GitHub and GitLab: `judged-kept-*`; read
  only from workline's own
  account's comment
  ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md),
  step 1): `judged-kept-by-an-outsider-is-not-read`,
  `judged-kept-of-another-not-read-on-gitlab`.
- **The merge policy**, `cautious`, and `normal` for workline's own
  routine pull requests
  ([ADR-0042](../../../docs/adr/0042-the-engine-merges-by-the-projects-policy.md)):
  the forge merges what a person accepted once its own head is green, the
  yes taken back on a later push; at `normal`, workline's own records, derived
  blocks and docs with no yes, each recorded, a revert demoting its kind: the
  [merge cases](../../../tests/conformance/cases/merge), routing's
  `forged-merge-is-judged`, `merge-of-another-branch-is-judged`.
- **Never at the release**: the release does not wait for the docs; the
  release docs, their fix and its record removed
  ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-1-the-release-weekly)).
- **Weigh a doc that seems too big, merge a repeated passage**: left
  whole with its reason, cut, deleted from with a claim, regrouped, or
  split for a reader's reason, no size refusing an answer; a doc left
  whole is not weighed again until it changes
  ([#3007](https://github.com/JN0V/workline/issues/3007); tried with no
  agent only, [#3072](https://github.com/JN0V/workline/pull/3072)):
  `size-*`, `condense-*`, `split-*`, `dedupe-*`.
- **Judging in parts**, a partial claim settled by another part:
  `judged-in-parts-*`, `parts-*`, `judge-in-parts-off`. On by default
  ([#82](https://github.com/JN0V/workline/issues/82#issuecomment-6163487736),
  decided 2026-10-14 on six nights; a night capped by `parts-max-per-run`):
  `judged-in-parts-by-default`; only when gardening, a merge request
  leaving such a doc for the next gardening
  ([#458](https://github.com/JN0V/workline/issues/458)):
  `parts-left-for-gardening`; a doc too long to share one reading with
  its sources is put before the agent all the same, its task read in
  parts: `suspect-doc-too-large-read-in-parts`; a part's support quoted from a comment only is
  no support ([#106](https://github.com/JN0V/workline/issues/106)):
  `judged-in-parts-comment-does-not-*`; a support disputes a
  contradiction only on the same words, not the same lines
  ([#440](https://github.com/JN0V/workline/issues/440)):
  `judged-in-parts-other-words-on-the-line-do-not-dispute`,
  `judged-in-parts-support-of-the-next-words-does-not-dispute`,
  `judged-in-parts-same-words-disputed`; a quote a part judged partial
  is no proof a passage is wrong, DomoticsCore's run replayed
  ([#467](https://github.com/JN0V/workline/issues/467)):
  `judged-in-parts-partial-quote-is-no-proof`; a fix changing nothing of
  what the parts found lists each place for a person, the doc judged
  once a run ([#2197](https://github.com/JN0V/workline/issues/2197)):
  `judged-in-parts-fix-declined-findings-listed`,
  `parts-fix-declined-judged-once-a-run`; a doc a merge request
  judged on its change alone, its sources too large, read in parts at
  night, the docs read longest ago first
  ([#462](https://github.com/JN0V/workline/issues/462)):
  `judged-on-its-diff-read-in-parts-*`,
  `judged-on-its-diff-wide-sources-read-in-all-parts`,
  `judged-kept-read-in-parts-not-recorded`,
  `parts-read-longest-ago-first`; `checked` moved after parts when every
  line stating something is supported, `parts-move-checked`, on: five
  runs held no falsehood vouched for, the control made exact vouched for
  in every one (the first five, 3)
  ([#482](https://github.com/JN0V/workline/issues/482),
  [tried](https://github.com/JN0V/workline/pull/490)):
  `judged-in-parts-every-line-supported*`,
  `judged-in-parts-a-line-unsupported`,
  `judged-in-parts-partial-settled-by-another`,
  `judged-in-parts-vouch-refused-with-the-set`,
  `sample-vouched-in-parts-read-and-judged`. On DomoticsCore, the six
  docs needing more than 8 parts were split or narrowed to 8 or fewer
  ([DomoticsCore #211](https://github.com/JN0V/DomoticsCore/pull/211),
  2026-10-17); since 2026-12-16 a doc takes as many parts as it needs,
  `parts-max-per-run` pacing a night:
  `sources-wide-left-for-gardening-in-parts`,
  `parts-a-doc-past-the-run-pace-asked-alone`.
- **A cap on a run's tokens**: `token-cap-between-parts`, engine's
  `token-cap-ends-the-run`.
- **`checked` earned by what was read**: `checked-unread-refused`,
  `checked-moves-when-read-whole`,
  `condense-new-doc-born-checked-refused`. The `checked` moved unearned
  put back: workline's 10 (0669684), DomoticsCore's 16 (0d86737 on its
  main). Never over the answer's own note doubting the doc
  ([#449](https://github.com/JN0V/workline/issues/449)), the real run's
  answer replayed: `checked-doubted-by-*`.
- **What it reports and refuses of a fix**: `count-off-*`, `value-left-*`,
  `removal-*`, `comment-not-evidence-refused`,
  `docstring-not-evidence-refused`, `citation-not-a-source-refused`,
  `count-fixed-needs-no-claim`, `refused-place-reported-the-rest-applied`,
  `patch-part-not-applying-rest-applied`, `hunk-*`, `claim-without-doc-*`,
  `answer-not-yaml-asked-again-once`, `gardening-lists-places-withheld`.
- **Code examples a fix writes** told apart: said unverified, or checked
  by the command the project names, withheld when it fails: `example-*`.
- **Says what it read**: "nothing found wrong", and "in what was read"
  for a doc judged on its diff: `judged-nothing-found-wrong-says-so`,
  `judged-on-its-diff-says-what-was-read`.
- **The weekly sample of the docs vouched for**: `sample-*`.
- **Where it writes**: the project's forge, `local` or a command: forge's
  `local-*`, `cmd-*`.
- **Beyond our repositories**: `path-not-ascii-judged`,
  `superseded-decision-other-conventions`,
  `count-off-not-in-history-by-convention`,
  `comment-style-unknown-reported`, `whole-chars-*`,
  `docs-not-read-reported`, `removal-rule-reads-french`, setup's
  `init-without-ai-proposes-by-name`.
- **Docs for their reader**: the checks; with an agent, the pages they
  flag read last in a gardening run, a fix proposed on a merge request
  ([#256](https://github.com/JN0V/workline/issues/256)): `reader-*`.
  That merge request waits for a person's yes even at `normal`, until the
  project lets it merge alone, so the maintainer reads each one for that
  issue's Validation ([#438](https://github.com/JN0V/workline/issues/438)):
  merge's `normal-reader-*`, `alone-*`.
- **Staying on the task**: the evaluation's `stays-on-the-task`.

- **The merge policy on the developer's pull requests**, at `normal`:
  a reproduced bug's fix, reviewed at its head, merges with no person's
  yes, pushed with the App; a feature or a task waits for one. On
  workline: [#1244](https://github.com/JN0V/workline/pull/1244), for
  [#750](https://github.com/JN0V/workline/issues/750), merged by the
  policy on 2026-11-09; on three repository copies, 6 bugs in V1 round 3
  ([round 3](https://github.com/JN0V/workline/issues/1266#issuecomment-6803875764)).

## Missing, in the order it matters

1. **A large doc's "a person judges it"**, said again at every head of
   a merge request with nothing to do, seen in V1 round 3 (kept for
   1.0, [#1361](https://github.com/JN0V/workline/issues/1361)).
2. **The weekly sample's first weeks**, watched: the sample ran W42 to
   W45, no row answered yet
   ([the count](https://github.com/JN0V/workline/issues/155#issuecomment-6265992275))
   (parked, [#155](https://github.com/JN0V/workline/issues/155)).
3. **To watch over two weeks of real use**, nothing to build:
   - commits to people's pull requests changing only record lines, 0
     ([#463](https://github.com/JN0V/workline/issues/463)'s
     Verification);
   - workline's own docs far behind, gardened in parts since
     [#27](https://github.com/JN0V/workline/pull/27);
   - how often a doc read in parts earns its `checked`
     (`parts-move-checked`, on;
     [ADR-0009, amended](../../../docs/adr/0009-docs-far-behind-are-judged-in-parts.md#amendment-2026-10-18-the-shipped-engine-measured));
   - Sonnet citing lines a line off in long docs; a partial claim
     settled by another part; the first nightly's two faults;
   - Opus's notes that see more than the task asks (unused); Copilot
     CLI on a free plan, unmeasured
   (parked, [#1378](https://github.com/JN0V/workline/issues/1378)).
4. **Tries on real use**, nothing to build (parked,
   [#1378](https://github.com/JN0V/workline/issues/1378)):
    - an auto-merge the forge left, merged by the next `follow`
      ([#993](https://github.com/JN0V/workline/issues/993)): seen on
      GitHub; on GitLab, with "merge when the pipeline succeeds" on,
      merged by the hourly reconcile's `workline:follow`, not tried
      live;
    - its stale merge requests closed on GitHub and GitLab, and settled
      people's branches pushed there (the App's `workflows` permission),
      each in its CI job;
    - on GitLab, a fork's merge request; the weekly sample on GitHub; a
      `checked` found false;
    - `checked` earned by what was read, with a real agent;
    - `whole-chars` raised, its tokens measured;
    - a real agent writing a code example, a real project's
      `examples.check` running on it;
    - the merge policy in CI: its jobs with the GitHub App's token, the
      `verdict` job, a merge starting `follow` and release-please on
      `main`, a release, a fork's pull request; on GitLab, a
      yes held through the new head's pipeline;
    - the jobs that write from workline-apply.yml, after a pull request's
      run, the App's key in its environment
      ([#331](https://github.com/JN0V/workline/issues/331));
    - a doc past its size weighed by a real agent, on a copy of a
      project: left for a person, the agent not logged in where it was
      built ([#3072](https://github.com/JN0V/workline/pull/3072),
      `## Tried`).
