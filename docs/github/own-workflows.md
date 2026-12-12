---
sources:
  - .github/workflows/workline.yml#on
  - .github/workflows/workline.yml#env
  - .github/workflows/workline.yml#jobs.propose.permissions
  - .github/workflows/workline.yml#jobs.pinned
  - .github/workflows/workline-warn.yml#name
  - .github/actions/engine/action.yml#name
  - .github/actions/tests/action.yml
  - .github/workflows/workline-apply.yml#env
  - .github/workflows/workline-develop.yml#env
  - .github/workflows/workline-answer.yml#env
  - .github/workflows/workline-bounds.yml#env
  - .github/workflows/workline-merge.yml#env
  - .github/workflows/workline-gardening.yml#env
  - .github/workflows/workline-sample.yml#env
  - .github/workflows/workline-loop.yml#env
  - .github/workflows/workline-loop.yml#on
  - .github/workflows/workline-develop.yml#on
  - .github/workflows/workline-answer.yml#on
  - .github/workflows/workline-merge.yml#on
  - .github/workflows/workline-gardening.yml#on
  - .github/workflows/workline-sample.yml#on
  - .github/workflows/test.yml#name
  - .github/workflows/test.yml#jobs.rest
  - .workline/config.yaml#routing.timed
  - .github/workflows/release-please.yml#name
  - release-please-config.json
  - .github/workflows/release.yml#name
  - .goreleaser.yaml#release
checked: 57ac87f13
verified: agent:claude-code
judged: 220b6dc
---
# workline's own workflows

Part of [workline on GitHub Actions](../ci-github.md): how workline's own .github/workflows/ differ from the templates.

workline's .github/workflows/ are the templates, but for a gate, the
engine and their triggers
([ADR-0071](../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#1-the-line-runs-a-pinned-release)).

## The engine they run

- `gates` installs golangci-lint, pinned by its SHA-256, for
  [the gate](../../.workline/config.yaml);
- **the pinned release**: every job with a write token (develop, answer,
  apply, bounds, merge, gardening, sample), the loop, and gates and
  propose, run the release `WORKLINE_VERSION` names, as a user's line
  does: a defect on `main` never runs the merge of its own fix;
  - downloaded by [the engine's action](../../.github/actions/engine/action.yml),
    its checksum checked as the templates do; it must say that version,
    or the job fails;
  - one value, in each of those workflows' `env:`; no
    `x-release-please-version` marker: release-please never moves it;
  - moved only in its own pull request, on the person's label, after
    its try: `scripts/try-release.sh <version>` on the permanent copy;
    its `## Tried` links the copy's merged upgrade pull request and
    the round's merged pull request
    ([the try](../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#amendment-2026-11-24-a-try-is-a-script-on-the-permanent-copy));
- **the head's engine**: warn runs the engine built from the pull
  request's commit, once a commit, by the same action without a
  version; it must name the commit checked out, unmodified, or the job
  fails;
- **no head pass**: gates and propose run the pinned release alone. A
  second pass on the engine built from the head (the first design of
  [ADR-0071](../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#amendment-2026-11-23-the-head-pass-is-dropped))
  was dropped: the [try on a copy](../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#amendment-2026-11-24-a-try-is-a-script-on-the-permanent-copy)
  already runs a new engine on real repositories;
- **the N-1 rule**: the check "workline: the pinned release reads the
  head" runs the pinned release on the head's `.workline/config.yaml`
  and the front matter of the docs it touches, and fails naming what
  it cannot read.

## Their triggers and tests

- no `merge_group`: a user's repository has no merge queue;
- no cron where the loop dispatches the job
  ([`workline tick`](../tick.md#the-github-loop)): gardening, the sample,
  test.yml's seeds; the templates keep theirs, for a loop left a dry run;
- workline-develop.yml, workline-answer.yml and
  workline-objection.yml start on no event: the reconcile the loop
  dispatches starts each issue's step, review round and tester's
  answer due
  ([#1871](https://github.com/JN0V/workline/issues/1871)), and no
  reconcile starts the next one ([no heartbeat](heartbeat.md)); the templates
  keep their events. workline-merge.yml keeps its label and issue
  events; its hourly run, the loop's, is off until V1 (below);
- the loop is restarted by the required checks and by a person's
  `workline:` label, as the templates'
  ([restarts](../tick.md#restarts)): workline.yml, workline-bounds.yml
  and workline-warn.yml each hold the job `workline loop, restarted`;
  - **they read the four states** the loop's alive job reads (queued,
    in progress, pending, waiting): a successor waiting in the
    concurrency group starts no run
    ([#2453](https://github.com/JN0V/workline/issues/2453));
  - **no fork's pull request** restarts it, bounds' included: on
    `pull_request_target` its job compares the head's repository, not
    the event's name;
- the tools the tests need beyond Go (gitleaks, golangci-lint) come
  from [one action](../../.github/actions/tests/action.yml), in test.yml
  and in each job where a role runs the tests: the developer's and the
  tester's proofs, the curator's measures;
- deadcode fails a pull request that leaves a function no main package
  of the module reaches, with every `workline_*` build tag on, on each
  system that builds its file (linux, darwin, windows), but the test
  hooks kept in `tests/deadcode-kept.tsv`
  ([ADR-0078 §5](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#5-no-dead-code-delete-on-measurement)).
  It is built pinned in test.yml's `rest` job only, not in that action:
  jobs holding tokens take the action. Elsewhere its test is skipped,
  said;
- test.yml runs the tests alone, the line simulator in a job beside the
  rest; its `test` job, the check `main` requires, waits for both.
  main's whole-repository checks are
  `route main`'s, once a merge ([main after a merge](../main-after-merge.md));
  the links to other sites are gardening's, at night;
- the loop dispatches test.yml's seeds (03:41 UTC) at the time
  `routing.timed` gives them in [the config](../../.workline/config.yaml),
  and the backlog when Ready is below its target; the nightly (02:17
  UTC), the Sunday docs, merge's hourly run and the weekly sample are
  `off` until V1, back with the line
  ([ADR-0078 §6](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1));
  run by hand, gardening's input `skip` leaves roles out
  (`documentalist`: the backlog alone);
- the seeds even in a dry run, the line off on workline
  ([ADR-0078 §6](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1)):
  workline's own tests, no agent; the rest is logged;
- the templates' pins, which release-please moves, are never what
  workline's own checks run: a pull request moving them to a version not
  yet tagged stays green
  ([ADR-0017](../adr/0017-the-release-manager.md)); the line's own pin
  is a published release, tried
  ([ADR-0071](../adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#1-the-line-runs-a-pinned-release)).

## How workline releases

With release-please, never a tag by hand
([ADR-0017](../adr/0017-the-release-manager.md)):

- on each push to `main`, release-please.yml, with the App's token, keeps
  one pull request open, "chore(main): release X": the next version from
  the conventional commits since the last tag (`feat` moves the minor
  while workline is at 0.x, as a breaking change does), [CHANGELOG.md](../../CHANGELOG.md), and
  the templates' `WORKLINE_VERSION`, each on a line marked
  `x-release-please-version`, in the files release-please-config.json
  lists;
- the App's token, not the job's: a pull request opened with
  `GITHUB_TOKEN` starts no workflow, so its checks would never run;
- on that pull request, `propose` holds it while an open issue is labelled
  `workline:hold-release` or main's tip is not green
  ([what holds a release](../release-holds.md)); release-please keeps it
  up to date with `main` (its config's always-update setting);
- the person merges it each Monday, sooner for a fix that touches a
  real user: that is the decision. release-please tags the
  merged commit `vX.Y.Z` and writes the release with its notes; in the
  same run, release.yml builds the binaries with GoReleaser, which uploads
  them and keeps the notes (`release.mode: keep-existing`), and pushes the
  image;
- a failed publish is run again from the Actions page, never tagged again:
  a tag pushed is never moved (the Go proxy keeps its first commit).
