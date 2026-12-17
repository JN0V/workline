---
sources:
  - roles/auditor/code/sample.go#OneIn
  - roles/auditor/code/count.go#defectsMax
  - internal/line/issue/docmark/docmark.go#SampleTokens
  - defaults/ci/github/workline-sample.yml
  - defaults/ci/gitlab/workline.gitlab-ci.yml#workline:sample:read
  - defaults/ci/gitlab/workline.gitlab-ci.yml#workline:sample:write
  - roles/auditor/role.yaml
checked: 90c564b2f
verified: agent:documentalist
---
# The weekly sample

Every week, the auditor re-checks one in ten of every role's acts, per
kind of act
([ADR-0046](adr/0046-the-auditor-re-checks-every-roles-acts.md)):

- **The documentalist**: the docs it vouched for, read whole against
  their sources ([ADR-0014](adr/0014-checked-is-earned-by-what-was-read.md), step 4).
- **The product owner**: its acts done alone.
- **The reviewer**: the findings its judge kept or dropped on every run
  ([a line each in its summary comment](../roles/reviewer/docs/verdict.md#every-finding-judged-kept-for-the-weekly-sample),
  and in that of its lenses that warn, [read apart](../roles/reviewer/docs/apart.md)).
- **The committer**: its rewrites.
- **The tester**: its tests, its answers to objections, the five whys it
  gave, and its curator's removals.
- **The developer**: its code.

How to schedule it: on
[GitHub](install/github.md#the-roles-and-the-schedules-workflows), [GitLab](ci-gitlab.md#4-the-weekly-sample),
[another forge or none](ci-other-forges.md).

```yaml
roles:
  documentalist:
    settings:
      sample: {judge: "claude:opus"}   # Sonnet vouches by default: Opus reads
```

## Who reads

- **The judge**: an `--ai` value, here or as the CI variable
  `WORKLINE_JUDGE`; a `cmd:` running another provider's agent stands
  further apart. On workline itself, Opus reads what Sonnet vouched for:
  another model of the same provider, the best independence there.
  Never a model that acted. Without a judge, what is drawn is listed for
  a person.
- **False** only with the material's words, which the engine finds again;
  else the act is for a person.
- **A doc whose sources are large**, past what the documentalist reads
  whole (`whole-chars`), or whose `checked` moved after parts: the judge
  reads them all the same. A size alone never says a `checked` was not
  earned. Sources the judge's model cannot hold, or that cannot be read,
  leave the doc not read, for a person, saying why.
- **What a product owner's act was done on**:
  - the issue's text it read, found by the digest its record keeps: the
    body now, else the version GitHub's edit history keeps; for a refine,
    the issue as it reads now beside it;
  - and the code at the commit it read.
  - A text gone from the forge is not read, for you: GitLab keeps no edit
    history. An act recorded before this record is read as its issue
    reads now, and named.
- **A squash**: a merge request's commits are read on its head, which
  the forge keeps (GitHub's `refs/pull/<n>/head`, GitLab's
  `refs/merge-requests/<iid>/head`). The commit there that moved a doc's
  `checked` says whose the move was, and which model vouched: a person's
  move is not drawn. With no forge, a `checked` naming one of those
  commits is not read, and the reason says to give one (`--forge`).
- **A dispute**: a verdict against the act goes to three judges, Claude's
  three models by default (`sample: {panel: […]}`), each choosing between
  the two readings, not told whose; the majority settles it.

## What it writes

- **One issue**, "workline: the weekly sample of every role's acts" (its
  former title, "… of the docs vouched for", renamed), a comment a week,
  its acts numbered.
- **A `checked` found false** labels it `documentalist-step-0` and opens a
  merge request putting it back, for you to review.
- **A true finding the judge dropped**, still in the code, is opened as an
  issue, `needs-triage`, three a week at most.
- **The product owner's acts**: each one a person undid is said, and the
  level its acts done alone suggest, never set
  ([ADR-0033](adr/0033-the-weekly-sample-draws-the-product-owners-acts.md)).
  Its former issue of its own, still open, is told where the weeks went,
  and closed.
- **What could not be drawn** is listed, with why: the findings judged
  whose lines a merge request's summary comment no longer holds, past its
  size; a comment written before the lines, its last run's alone.
- **Your answer**: 👍 on the week's comment agrees with all of it; 👎 and a
  reply naming rows (`not 3, 7`) contests those, the rest agreed. A reply
  answers the week it follows, or the week it names (`2026-W41: not 3`).
  It is yours: an assistant puts it only on three conditions, never
  for a panel of agents
  ([ADR-0068 §7](adr/0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated)):
  - your instruction for that item, now (that week);
  - an independent analysis: a run other than the one that drew the
    sample, not briefed with its conclusion;
  - the act traced in a comment.
- **The count**, one comment on the same issue, is written again each
  week from every week
  ([ADR-0046](adr/0046-the-auditor-re-checks-every-roles-acts.md#kept-and-counted-with-the-maintainers-agreement)),
  with how the issues the auditor opened fared: one closed as not
  planned is a false alarm of its own.

### The week's tokens

- **Tokens, by kind of work**: the fresh tokens the line's runs on the
  machine spent in the week, from its runs folder, no agent.
  - Product: a feature or a bug, or a merge request closing one or typed
    `feat`, `fix`, `refactor`, `perf`, `test`.
  - Upkeep: a task, or a `docs`, `chore`, `style`, `ci`, `build` merge
    request, and the sample's own judge calls (a run named `sample`).
  - Releases apart; a run on neither (no type, another type) is unknown,
    and said.
- **The upkeep share** is the measure of
  [ADR-0052](adr/0052-v1-0-when-the-core-roles-are-out-of-beta.md)'s
  third criterion, moved after 1.0 ([#610](https://github.com/JN0V/workline/issues/610)).
  The builder's own sessions are not counted: no record of the line
  holds them.
- **In CI**, a job's run folders go with its short-lived artifacts:
  - each job calling an agent keeps its runs' tally (`workline sample
    --tally`: role, target, tokens, seconds; no prompt, no diff) 8 days,
    as an artifact;
  - but GitLab's `workline:curator:propose`, which keeps its tally in one
    artifact with the curator's history, read back the next week: that
    artifact is kept 90 days, the tally with it;
  - kept in a cancelled run too, and from every attempt of a re-run
    (GitHub, `workline-tally-<job>-<attempt>`; GitLab, the judge's, the
    applying job's and the sample's `workline-tally.jsonl`).
- **A run folder dropped after 50 runs** leaves its line in the runs
  folder's tally, written with the rest.
- **The sample's job gathers them** as its runs folder's tally, this
  project's own only, never a fork's
  ([ADR-0019](adr/0019-the-line-evaluates-itself.md#amendment-2026-11-12-a-runs-tally-is-a-ci-artifact)),
  and only the sampled week's: those made from its Monday 00:00 UTC to
  the next Monday's 02:00. A tally is made when its job ends, and a run
  started late on the Sunday ends after midnight; the sample counts a run
  by its start, so the next week's runs in those 2 hours are left out.
  The weekly comment is the lasting record.
- **A week asked by hand older than 8 days** finds its tallies expired:
  they are left out without a warning, and its tokens come out low. The
  Monday sample has until Tuesday 00:00 UTC to start: after, the first
  tallies of its week are gone.

## What it costs

- **One call an act**; what a call and a busy week spent:
  [measures](research/token-costs-measured.md#auditor),
  [ADR-0046](adr/0046-the-auditor-re-checks-every-roles-acts.md#cost-a-week).
- **The cap**: `sample: {ai-max-tokens: 400000}` by default; the acts
  left past it are listed unread.

## Settings

- **`after: <tag>`** beside the judge leaves out what was vouched for
  before that commit: before the release whose engine earns `checked`
  (v0.2.1 on workline), a `checked` could be moved unread. A commit is
  best quoted (`after: "7515148"`): unquoted, one with a leading zero is
  refused, YAML reading it as another number.
- **The week** is the last whole one; for another (`--week 2026-W40`),
  each forge page says how. A week not started yet is refused.
- **Nothing to turn on for the product owner**: its acts are drawn like
  any role's. Its former `weekly-sample` setting is no longer read, and
  its run says so.

## Where the numbers are set

- **One in ten**: `sample.go` sets it.
- **Three issues a week at most**: `count.go` sets it.
- **The 400000-token cap**: `docmark.go` sets it, when no
  `ai-max-tokens` is set.
- **The schedule**: `workline-sample.yml` on GitHub; on GitLab the jobs
  `workline:sample:read` and `workline:sample:write`.
- **The auditor's questions, a kind of act each**: its `role.yaml` and its
  `criteria/<role>/` folders.
