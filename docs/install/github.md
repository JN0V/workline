<!-- workline
sources:
  - defaults/ci/github/workline.yml
  - defaults/ci/github/workline-apply.yml
  - defaults/ci/github/workline-merge.yml
  - defaults/ci/github/workline-develop.yml
  - defaults/ci/github/workline-loop.yml
  - internal/machine/doctor/event_policy.go#blockedEvent
checked: d87fab15f
-->
# Install on GitHub Actions

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 400}}}%%
flowchart LR
  gates["<b>Pull request</b><br/>gates: no secret"]
  subgraph reads["The AI key, read rights"]
    propose["<b>Pull request</b><br/>propose"]
    garden["<b>Nightly or weekly</b><br/>gardening: propose"]
    sample["<b>Mondays</b><br/>sample: read"]
    import["<b>By hand</b><br/>import: propose"]
  end
  subgraph writes["The write token, no AI key: the default branch's runs"]
    apply["apply"]
    fork["fork: comment"]
    follow["<b>Push to main</b><br/>follow"]
    gapply["gardening: apply"]
    swrite["sample: write"]
    iapply["import: apply"]
  end
  gates --> propose
  propose --> apply
  propose -- "a fork's" --> fork
  garden --> gapply
  sample --> swrite
  import --> iapply
```

What the jobs are, on every forge: [ci.md](../ci.md). This page sets them
up on GitHub.

- A pull request's own run holds no write token: whoever can push a
  branch can change the workflow that branch holds.
- The jobs that write run the default branch's workflow, never a pull
  request's own; they read its run as data.
- A fork's pull request gets no secret, so no agent and no write.

> **On a public repository**: add an Active Actions event policy on
> `workline-bounds.yml` and `workline-merge.yml` allowing every event
> they run on, or no pull request merges ([how](#public-repositories)).

## Set up

1. **Copy the workflows** into `.github/workflows/`: those of
   [the pull requests](#the-pull-requests-workflows), and those of
   [the roles and the schedule](#the-roles-and-the-schedules-workflows)
   your line uses, and
   [workline-loop.yml](../../defaults/ci/github/workline-loop.yml), the
   line's beat: on a public repository it starts what is due from its
   first run, nothing to turn on ([the loop](#the-loop)). Each template's
   comments say what it does and why.
2. **The agent's token**, if you want one: Settings → Secrets and variables
   → Actions → New repository secret. The templates call Claude when
   `CLAUDE_CODE_OAUTH_TOKEN` is set (`claude setup-token`), and no agent
   otherwise; for another agent, change their `--ai` to a `cmd:`.
3. **A GitHub App** commits workline's fixes and opens its pull requests,
   so their checks run by themselves (with the job's own token, GitHub
   waits for someone to approve them): [set it up](#the-app) — variable
   `WORKLINE_APP_ID`, its key `WORKLINE_APP_PRIVATE_KEY` in the
   environment `workline-app`, which only the default branch may use.
4. **Protect main** (Settings → Rules): pull requests only, the `propose`
   check required (workline.yml's verdict); with the developer,
   `workline bounds` too, its source GitHub Actions. The review is on the
   pull request: an agent never merges. With the merge policy,
   `workline/accepted` from the App too. Leave "Require branches to be up
   to date" off: main's run says a red main. A merge queue, on an
   organisation's repository: "Require merge queue" beside them
   ([a merge queue](../engine/merge-policy.md#merge-queue)).
5. **A private repository** without GitHub Advanced Security: remove the
   `upload-sarif` step of workline.yml, code scanning being paid there.

Then open a pull request changing code a doc describes: `propose` reads it,
and `apply`, with the App, posts the doc's fix in a comment, nothing
pushed to its branch.

### What the templates need

- **`gh`**: the runner's own, 2.40.0 or later. GitHub-hosted runners ship
  a recent one; a self-hosted runner needs it installed.
- **The whole history** (`fetch-depth: 0`, set): docs are compared since
  their `checked`, the release since its tag.
- **The release** named by `WORKLINE_VERSION` at their top: for a newer
  one, copy the templates again ([upgrading](#upgrading)); `workline
  doctor` names any pinned older.
- **The sample's judge**: the variable `WORKLINE_JUDGE`, optional.

<a id="workflows"></a>
## Workflows

### The pull requests' workflows

- [workline.yml](../../defaults/ci/github/workline.yml): `propose` on each pull
  request, its own run: no write token. Before it, `gates` runs your
  gates alone: add the install of their tools there
  ([gates in CI](../gates-in-ci.md)). On each push to `main`, `gates`
  runs main's line alone, its findings kept as the next base
  ([main after a merge](../main-after-merge.md)).
- [workline-warn.yml](../../defaults/ci/github/workline-warn.yml): `warn` beside
  `propose`, the reviewer's lenses that only warn, apart from the
  verdict ([apart](../../roles/reviewer/docs/apart.md)), and the
  inspector's triage of what `gates` found, once that job is done
  ([the inspector](../../roles/inspector/README.md)); without it, `propose` warns
  that nothing reads them.
- [workline-apply.yml](../../defaults/ci/github/workline-apply.yml), from the
  default branch:
  - `apply` after each `propose`, the doc fixes in a comment, nothing
    pushed to the branch, and after each `warn`, the comment of the
    lenses that warn;
  - `main` after main's run: what it found, in one issue;
  - with the [merge policy](../engine/merge-policy.md), `verdict` and `follow` run
    after `propose`, and `queue` after a merge queue's group;
  - rename `main` in its `push:` for another default branch.
- [workline-merge.yml](../../defaults/ci/github/workline-merge.yml), with the merge
  policy: `follow` on a label put or taken off, and hourly; at
  `normal` or above, on a demotion issue closed; at `enterprising`,
  on a release candidate's label and close too.
- [release-candidate.yml](../../defaults/ci/github/release-candidate.yml), at
  `enterprising`: on each push to a candidate's branch `release/v*`
  ([the release candidate](../release-candidate.md)).
- [workline-fork.yml](../../defaults/ci/github/workline-fork.yml): comments a fork's
  pull request, which gets no secret and no right to write
  ([its gates](../gates-fork.md)). With the merge policy, `follow` merges
  it on a person's yes, its checks green, never past
  [a fork's limits](../engine/merge-policy.md#never-without-a-persons-yes).
- [workline-release.yml](../../defaults/ci/github/workline-release.yml), with a
  release tool: runs the release pull request's check again when the
  label `workline:hold-release` changes, or main's runs end; list
  main's workflows in its `workflow_run`
  ([what holds a release](../release-holds.md)).

### The roles' and the schedule's workflows

- [workline-gardening.yml](../../defaults/ci/github/workline-gardening.yml):
  gardening, weekly, Sunday 18:07 UTC, so that its pull request lands
  before Monday's workday though GitHub may start it hours late; each
  run named by its job, `workline gardening docs and backlog` there, as
  [the tick](../tick.md#what-it-lists) reads them; its `apply` runs every
  time.
- The same workflow runs **a release's dry run** too, `dry-run` then
  `dry-run-post`: what would hold the release if it were cut now, said in
  main's issue ([how](../release.md)). With the variable
  `WORKLINE_CURATOR` set to `on`, its `curator` measures the test corpus,
  experimental: it may change after 1.0
  ([the curator](../../roles/tester/docs/curator.md),
  [removals](../../roles/tester/docs/removals.md)).
- [workline-objection.yml](../../defaults/ci/github/workline-objection.yml) and
  [workline-answer.yml](../../defaults/ci/github/workline-answer.yml), with the
  tester: an objection to one of its tests, on its Draft's line, wakes
  its answer; the first notices it with no token, the second answers
  from the default branch ([tester](../../roles/tester/docs/objections.md),
  [what each job holds](../objection-jobs.md)). With the developer, the
  first also notices a person's reply in a thread on its pull request,
  whose end wakes the review round.
- [workline-develop.yml](../../defaults/ci/github/workline-develop.yml), with the
  tester and the developer routed on `issue`: the line of states, a
  person's label running the role an issue's state wakes, each step
  starting the next, a reconciler that the loop's tick starts, or its
  hourly schedule where no loop runs ([the loop](#the-loop)); on its own
  pull request, the reviewer's verdict, the gates' report, a person's
  comment or a project workflow failed runs a review round
  ([the triggers](../../roles/developer/docs/triggers.md)); your setup
  steps in `.github/actions/workline-setup/action.yml`
  ([the project's environment](../../roles/developer/docs/triggers.md#the-projects-environment)).
- [workline-bounds.yml](../../defaults/ci/github/workline-bounds.yml), with the
  developer: the check `workline bounds` on its pull requests, run from
  the default branch's copy, so a pull request cannot edit it out
  ([the bounds on the pull request](../../roles/developer/docs/bounds.md#on-the-pull-request)).
- [workline-sample.yml](../../defaults/ci/github/workline-sample.yml): the
  [weekly sample](../ci.md#the-weekly-sample), on Mondays. It reads the
  tallies the line's jobs keep (`actions: read`;
  [tokens in CI](../weekly-sample.md#what-it-writes)). For another week
  than the last whole one, run it by hand (Actions → workline sample →
  Run workflow) with its `week` input (`2026-W40`).
- [workline-loop.yml](../../defaults/ci/github/workline-loop.yml): the
  line's beat, on by default on a public repository ([the loop](#the-loop)).
- **Importing a file**: a workflow run by hand (Actions → Run workflow)
  ([importing a file](../ci.md#importing-a-file)):
  [the workflow](../github/import-jobs.md).

## The App

The GitHub App commits workline's fixes, opens its pull requests and sets the
[merge policy](../engine/merge-policy.md)'s statuses; the checks of what it pushes
run by themselves. Its key reaches only the jobs running the default
branch's workflow.

1. **Create the App**: your settings → Developer settings → GitHub Apps →
   New GitHub App:
   - no webhook;
   - repository permissions **Contents**, **Pull requests**,
     **Issues** and **Checks**, read and write; with the merge policy,
     **Commit statuses** too;
   - **Checks** writes the checks `workline findings` (the documentalist's) and `workline gates` (the
     gates' new findings): the findings beside their lines, none a conversation to resolve.
     An App made
     before: Settings → Developer settings → your App → Permissions, then
     accept the new permission on its installation;
   - generate a private key, install the App on the repository.
2. **Its ID**: Settings → Secrets and variables → Actions → Variables →
   `WORKLINE_APP_ID`. The proposing jobs read it too, holding no key: a
   role reads its record back only from a comment the App wrote.
3. **Its key, in an environment**: Settings → Environments → New
   environment, `workline-app`:
   - Deployment branches and tags → Selected branches and tags → `main`,
     your default branch;
   - Environment secrets → `WORKLINE_APP_PRIVATE_KEY`: the whole `.pem`;
   - no required reviewer: each job holding the key would wait for one.
4. **No repository secret of that name**: delete
   `WORKLINE_APP_PRIVATE_KEY` from the repository's secrets if it is
   there. It reaches every branch's workflow; `propose` warns.

The same with `gh`, by an admin of the repository:

```sh
gh api -X PUT repos/OWNER/REPO/environments/workline-app \
  -F 'deployment_branch_policy[protected_branches]=false' \
  -F 'deployment_branch_policy[custom_branch_policies]=true'
gh api -X POST repos/OWNER/REPO/environments/workline-app/deployment-branch-policies \
  -f name=main -f type=branch
gh secret set WORKLINE_APP_PRIVATE_KEY --env workline-app -R OWNER/REPO < app.pem
gh secret delete WORKLINE_APP_PRIVATE_KEY -R OWNER/REPO    # the repository's own
```

- **Why an environment**: a pull request from a branch of the repository
  runs the copy of the workflow its branch holds, with the repository's
  secrets. With the key, that run could set `workline/verdict` and
  `workline/accepted` as the App. An environment's secrets reach only the
  jobs naming it, and its branch rule is checked against the run's ref: a
  pull request's own run is `refs/pull/<n>/merge`, never `main`.
- **Environments** need a public repository, or GitHub Pro, Team or
  Enterprise for a private one. Without, the key stays a repository
  secret, in reach of any branch's workflow, the merge policy's statuses
  with it.
- **The release tool's branch** (release-please's
  `release-please--branches--main`), optional, to keep others off it:
  Settings → Rules → New branch ruleset, target `release-please--*`,
  "Restrict creations", "Restrict updates" and "Restrict deletions", the
  App in the bypass list.
- **Without an App**, the jobs use their own token: the checks of a fix
  wait for someone to approve them, and gardening needs Settings →
  Actions → General → "Allow GitHub Actions to create and approve pull
  requests". The records are then read from `github-actions[bot]`'s
  comments.

## What the jobs may do

| Jobs | Runs | Agent | Token |
|---|---|---|---|
| `gates` | the pull request's own | none, no secret | read |
| `propose`, `warn` | the pull request's own | yes | read; `propose` writes code scanning's SARIF |
| gardening's `propose`, the sample's `read`, the developer's `propose` and `review`, the tester's answer `propose` | the default branch's | yes | read |
| `apply`, `verdict`, `queue`, `main`, `follow`, and each pair's second job (`review-apply`, `bounds-apply`, gardening's `apply` and `dry-run-post`, the sample's `write`) | the default branch's | none | write: the App's, in `workline-app` |
| the fork's `comment` | the default branch's | none | comments only |
| the loop, `reconcile`, `workline loop, restarted` | the default branch's | none | read, and `actions: write` to start runs |

- **`propose`** runs on a pull request opened, pushed to, reopened, and
  marked ready. A draft asks no agent: its summary says the AI review
  waits for ready, with a merge policy `workline/verdict` pending too;
  opened ready or marked ready, the reviewer reads every
  lens once, on the whole change ([more](../../roles/reviewer/docs/ready.md)).
  An edit runs nothing: after fixing a refused title, re-run `propose`
  or push ([the squash title](../../roles/committer/README.md#the-squash-title)).
- **One `propose` per pull request at a time**: a push cancels the run
  still on the head before; the newer run reviews its commits too. One
  review at a time: `propose` waits while `apply` writes the review
  before it, then reviews only what is new.
- **`apply`** posts the reviewer's findings on their lines, a pull
  request review (`pull-requests: write`); without it they stay in the
  summary comment, said. The documentalist's findings and the gates' are
  the annotations of the checks `workline findings` and `workline gates`
  (`checks: write`). Nothing is applied for a fork.
- **The merge policy** acts only with the App's token, and needs "Allow
  auto-merge" (Settings → General).
- **A job that fails says why**: its step ends with an error on the
  run's page, the first 2000 characters of the result's own summary.
  Each job's summary page says what it did and what failed; a fork's
  pull request gets the propose job's as a comment
  ([what a job shows](../ci.md#what-a-job-shows)).

<a id="public-repositories"></a>
## Public repositories

From December 2, 2026, GitHub blocks `pull_request_target` by default in
public repositories. Private and internal repositories are not affected.
GitHub's own pages: [the default policy](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target#default-policy-for-pull_request_target),
[event policies](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution),
[their REST API](https://docs.github.com/en/rest/actions/policies).

- [workline-bounds.yml](../../defaults/ci/github/workline-bounds.yml) and
  [workline-merge.yml](../../defaults/ci/github/workline-merge.yml) run on it.
  Blocked, their runs end in `startup_failure`, the required check
  `workline bounds` never reports, and no pull request merges.
- The fix is an Actions event policy that allows the event. It is an
  **allow list**: an active policy covering a workflow file blocks every
  event of that file it does not list.
- So target the two files only, and allow every event they use:

| Workflow file | Events to allow |
|---|---|
| `.github/workflows/workline-bounds.yml` | `pull_request_target` |
| `.github/workflows/workline-merge.yml` | `pull_request_target`, `issues`, `schedule`, `workflow_dispatch` |

1. Settings → Actions → Policies → new policy; target these two workflow
   files; a rule "Restrict events" allowing `pull_request_target`,
   `issues`, `schedule` and `workflow_dispatch`.
2. Enforcement: **Evaluate** first where it is offered (GitHub Enterprise
   Cloud), then check **Policy insights**: no run of these files would be
   blocked. Then set it **Active**: Evaluate allows nothing.
3. Or by the REST API:

```sh
gh api -X POST repos/OWNER/REPO/actions/policies --input - <<'EOF'
{"name": "workline line", "enforcement": "active",
 "conditions": {"workflow_path": {"exclude": [], "include": [
   ".github/workflows/workline-bounds.yml", ".github/workflows/workline-merge.yml"]}},
 "rules": [{"type": "restrict_action_events",
   "parameters": {"allowed_events": ["pull_request_target", "issues", "schedule", "workflow_dispatch"]}}]}
EOF
```

- An organization's or enterprise's policies stack with the repository's:
  each active one covering a file must allow all of its events.
- `workline doctor` reads the policies (the organization's too) and warns
  when a line workflow is left blocked, or a policy leaves out one of a
  file's events.

## The loop

[workline-loop.yml](../../defaults/ci/github/workline-loop.yml) runs
`workline tick` every 3 minutes, one job after another all day, and starts
what is due: the reconcile, gardening, the sample
([the tick](../tick.md#the-github-loop)).

### Turn it on

The repository variable `WORKLINE_LOOP_DISPATCH` (Settings → Secrets and
variables → Actions → Variables) decides:

| `WORKLINE_LOOP_DISPATCH` | Public repository | Private repository |
|---|---|---|
| unset | starts what is due | no loop, no runner: GitHub's schedules run the line |
| `true` | starts what is due | starts what is due, its runner billed |
| `false` | a dry run: logs what it would start | a dry run, its runner billed |

- **A private repository with no loop** runs on GitHub's own schedules,
  which often start hours late:
  - the reconcile, due every hour, may come four to eight hours apart;
  - the weekly docs, and the backlog if your `schedule` line keeps it,
    come once a week, late too;
  - a `workline:` label, a comment on an issue of the line and a pull
    request still start their step at once.

  To keep it on time:
  - set the variable to `true`: a runner billed all day, which uses up
    most plans' included usage in days ([what it costs](#what-it-costs));
  - or, on a machine you keep on, have a timer run
    `workline tick --forge github --json` and start each job it lists,
    such as `gh workflow run workline-gardening.yml -f job=backlog`
    ([the tick](../tick.md#the-github-loop)). While the machine is off,
    GitHub's schedules are all that is left.
- **Its first beats, on a public repository**, start each job as it falls
  due, the weekly ones one a beat:
  - the reconcile: no agent; the issue steps it starts may call one;
  - the backlog, only where the `schedule` line holds the product owner
    and Ready is below its target: the product owner, which calls the
    agent and spends tokens;
  - the weekly docs, once Sunday 18:07 UTC has passed: the documentalist,
    tokens too;
  - the Monday sample: tokens only with a judge, `WORKLINE_JUDGE`.
- **With no agent's token set**, they run with no agent.
- **To see the list first**, set the variable to `false` before copying
  the loop, and read its notices.
- **A workflow you did not copy**:
  - its timed jobs are not started; the beat's log says their runs were
    not found;
  - the reconcile is tried once, refused, then held until the loop's run
    ends, about six hours.
- **A workflow you add while the loop runs**: its reconcile may wait for
  that end. To have it now, cancel the loop's run, then start it by hand:
  Actions → workline loop → Run workflow.
- **A backlog run that failed**:
  - it is tried again an hour after its end, once;
  - if that fails too, the next try is a day after the first: two runs a
    day at most while the cause lasts, unless Ready drops or an issue
    becomes Urgent;
  - the beat's log says the run failed and when it is tried again;
  - once the cause is fixed, no need to wait: Actions → workline
    gardening → Run workflow, job `backlog`.
- **The reconcile**: 15 minutes after the last one ended, by default;
  every beat where its runs cannot be read, no gap being kept there.
  Another `gap` in `.workline/config.yaml`:

  ```yaml
  routing:
    timed:
      reconcile: {gap: 30}
  ```

- **The tick alone starts the reconcile**: no reconcile starts the next
  one. With its 15 minutes and a 180 s beat, an issue whose step fell
  due, no event starting it, is found within 15 minutes and a beat.
- **Where no loop runs**, workline-develop.yml's hourly schedule starts
  the reconcile; within a `gap` set in the config, of the last one's end,
  its run reconciles nothing and cancels itself. By hand:
  `gh workflow run workline-develop.yml -f reconcile=true`.
- **A change of the variable**: the next loop run reads it; cancel the
  one going, then Run workflow, to take it now.
- **Runs an event starts**: tick sees a run by its name only; one under
  another name, as a run named by its pull request, is not seen: a job
  tick lists may run beside it.

### Restarts

- **One at a time**: of runs started together, only the oldest goes on,
  so exactly one survives, never none.
- **Before GitHub's 6 h**: after 340 minutes of beats, it dispatches its
  successor, which waits its turn; not after a crash or a cancel.
- **Tick failing 10 beats in a row**: the loop stops, says why, starts
  no successor.
- **Restarted by any pull request's check**: workline.yml,
  workline-bounds.yml and workline-warn.yml each hold a small job,
  `workline loop, restarted` (`actions: write`). With no loop run
  queued, in progress, pending or waiting, it dispatches workline-loop.yml
  on the default branch. It never fails the check; on a fork's pull
  request it is skipped.
- **Restarted by a person's `workline:` label** on an issue or a pull
  request: only a restart, the run starts no role work and never checks
  out the pull request's code. Three labels in a minute start one loop at
  most.
- **By its hourly schedule**, a last resort (GitHub runs it hours late)
  a repository with no pull request still needs; or by hand (Run
  workflow).
- **Off after 60 quiet days**: on a public repository with no activity
  for 60 days, GitHub turns off the scheduled workflows (the loop, develop,
  gardening, merge, sample): Actions → the workflow → Enable workflow.

### What it costs

- **Runner minutes**: one job all day, about 1,440 minutes a day on a
  private repository, hence off there unless turned on. Off, no loop
  job and no restart job runs; at most the hourly schedule's short
  check, where its event does not name the repository. Public
  repositories are not billed.
- **The job token's quota**: about 200 calls an hour on a busy
  repository, nearly none on a quiet one; each beat logs what is left.
- **The reconcile**: one a gap at most, 96 a day at 15 minutes.

## Upgrading

- **Copy the templates again** from the release you take, and set its
  `WORKLINE_VERSION`. What stays the same within 1.x:
  [what 1.0 keeps stable](../stability.md).
- **From a release whose workline-develop.yml had a heartbeat** (the
  jobs heartbeat and reconcile-due): copy the template again, or
  remove from your copy those jobs, the step "The next reconcile, by the
  heartbeat", `reconcile`'s `needs: heartbeat`, the input value
  `reconcile=next` and its run name. Then delete the environment
  workline-heartbeat (Settings → Environments, or
  `gh api -X DELETE repos/OWNER/REPO/environments/workline-heartbeat`)
  and the variable `WORKLINE_RECONCILE_GAP_MINUTES`: neither is read; the
  gap is `routing.timed.reconcile` in `.workline/config.yaml`
  ([turn it on](#turn-it-on)). The tick does not count a run named
  `workline develop heartbeat` as a reconcile; `workline doctor` says
  a copy that still names one.
- **From 1.0.0-rc.5 or before**, where the loop with no
  `WORKLINE_LOOP_DISPATCH` was a dry run: copy workline-loop.yml again.
  - On a public repository, its next run starts what is due. To keep
    the dry run, set the variable to `false` before.
  - On a private repository, unset now starts no loop: set `true` to
    have it dispatch, `false` to keep its dry run.
  - With no `routing.timed.reconcile`, the reconcile is now due 15
    minutes after the last, not at every beat.
- **Until the loop dispatches**, work that no event starts waits for
  the hourly schedule.
