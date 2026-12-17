---
sources:
  - defaults/ci/github/workline.yml
  - defaults/ci/github/workline-apply.yml
  - defaults/ci/github/workline-warn.yml
  - defaults/ci/github/workline-fork.yml
  - defaults/ci/github/workline-merge.yml
  - defaults/ci/github/release-candidate.yml
  - defaults/ci/github/workline-release.yml
---
# Why the pull requests' templates do what they do

From [workline on GitHub Actions](../ci-github.md). Each template's
comments say what it does in a few lines; the reasons are here. The roles' and the schedule's templates:
[their reasons](templates-roles.md).

## Every template: the runner's `gh`

- workline and the templates' steps reach GitHub through `gh`, 2.40.0 or
  later ([install](../install-ci.md)).
- They use the runner's own, not a pinned one: GitHub-hosted runners ship
  `gh`, updated with each runner image, far past 2.40.0. A pin would
  download about 15 MB in each job that calls it.
- A self-hosted runner needs `gh` installed.

## workline.yml

Two trust zones ([server-side](../research/server-side.md)), two
workflows. This one is the pull request's own: GitHub runs the copy its
branch holds, so whoever can push a branch can change it. It holds no
write token and never the GitHub App's key; workline-apply.yml, from the
default branch, applies what it proposed.

- The project's routing decides what runs (`routing:` in
  `.workline/config.yaml`; by default the committer, then the
  documentalist). The docs the pull request makes suspect are judged
  here; the review is the pull request's.
- `gates` runs the project's gates alone (`gate:<name>` steps), with no
  write token and no secret: their tools run the pull request's code.
  Their verdicts are propose's to read; what they found,
  workline-apply.yml shows as the annotations of the check
  `workline gates` and one summary comment. Install their tools in it.
- `propose` runs the line. It reads the code and the comments, and holds
  no write token but code scanning's, which uploads SARIF (free on public
  repositories; private ones need GitHub Advanced Security: remove that
  step otherwise). The documentalist's and the reviewer's findings stay
  out of code scanning. It stops before applying (`--no-apply`) and
  leaves what it proposed, found and its verdict as artifacts.
- With the secret `CLAUDE_CODE_OAUTH_TOKEN` (`claude setup-token`),
  Claude judges; without it, or on a fork, the docs are listed for a
  person. The token is in reach of what the line runs, the `derive`
  commands included: only the repository's own pull requests get it.
- It warns when the App's key is a repository secret, not the
  environment's, and when no workflow applies what it proposed or reads
  the lenses that only warn ([workline-warn.yml](#workline-warnyml)).
- **A merge queue's group** (`merge_group`): `gates` runs the gates on the
  merged result, `propose` only says their verdict, no agent. The pull
  request's head keeps its review, verdict and the person's yes
  ([a merge queue](../engine/merge-policy.md#github-a-merge-queue)).
- **Main after a merge**: `gates` runs `route main`, no agent, no secret:
  red when the merge adds what they count. Their findings are kept in
  Actions' cache by the commit, the next pull requests' base
  (`--gates-kept`) ([main after a merge](../main-after-merge.md)).

### The line step

- The branch tells a release tool's pull request, whose bumped versions
  the reviewer leaves. From a fork it is anyone's text: a variable,
  never written into the script. Main's checks not done yet are waited
  for, 30 minutes at most, the check pending meanwhile.
- Opened ready, or marked ready, the reviewer reads every lens once, on
  the whole change; one a push after. The draft state, as it is now,
  goes on every run: a push that cancelled the run on ready leaves the
  next one every lens, and a run whose event said draft, on a pull
  request ready now, is the run on ready.
- On a draft, the engine asks no agent and says the AI review waits for
  it to be marked ready.

## workline-apply.yml

Its jobs hold the write token and the App's key, so they never run in a
pull request's own run, whose workflow its branch can change:
`workflow_run` and `push` run this file as the default branch holds it.
The key sits in the environment `workline-app`, which only the default
branch may use. A pull request's run is read as data: its head is the
event's, its runs found by name, and only what its line may do applied.
A run a newer push cancelled gets nothing applied: the newer run's does.

- **apply**, after propose: applies what it wrote
  (`apply --from-merge-request`). A doc fix goes in a comment, never
  pushed. The documentalist's findings are the annotations of the check
  `workline findings`; the gates', of `workline gates`, with one summary
  comment edited on each push. With the App, the commit runs the checks
  again by itself; with the job's own token, GitHub waits for someone to
  approve them. Nothing is applied for a fork. One at a time per pull
  request; a branch moved on gets the review of the judged head alone.
  After workline-warn.yml too: the lenses that warn, posted once they
  answered.
- **verdict**, with the merge policy: the head's verdict kept as the
  status `workline/verdict`, by the App; no newer run cancels it.
- **queue**, after a merge queue's group: sets `workline/accepted` on the
  group's commit as the head queued holds it, or the queue would wait
  until its timeout.
- **main**, after main's run: what it found, in one issue, edited only
  when what it lists changes ([main after a merge](../main-after-merge.md)).
- **follow**, on a push to main: the tester's Draft of a closed issue
  closed, the state labels taken off; with the merge policy, auto-merge
  for what a person accepted, only with the App's token
  ([merge policy](../engine/merge-policy.md)).

## workline-warn.yml

- `propose` asks the lenses that block (`--warn-apart`); the head's
  verdict waits for nothing else. This workflow asks the others on the
  same push (`--warn-only`); workline-apply.yml posts what they found in a
  comment of their own, maybe after the verdict. A lens that fails is
  said there, the job green; only the engine's own error fails it.
- The inspector's triage, when routed: it waits for workline.yml's
  `gates` on the same head and reads its result (`--gates-from`). The
  gates never run here: this job holds the agent's token.
- Without the reviewer, with every lens blocking, without the agent's
  token or on a fork, it ends at once. For another agent, change `--ai`
  to a `cmd:`.

## workline-fork.yml

A fork's pull request gets no secret and no right to write: workline.yml
only judges it, with no agent, and leaves its report as an artifact. The
report is text a fork could have written
([CI and forge](../research/ci-and-forge.md)): the pull request it names
must have the judged commit as its head, mentions are defused. A report
longer than a comment holds is cut there, and the comment says the rest
is in its run's `workline-report` artifact, with the link. A run a
newer push cancelled is not commented: the newer one is.

## workline-merge.yml

- `pull_request_target`: the repository's own run and secrets, the base
  checked out, nothing of the pull request. No `propose` job: a skipped
  one would show the check passed.
- At `enterprising`, a release candidate's issue labelled
  `workline:accepted` ships it, closed refuses it
  ([release candidate](../release-candidate.md)).
- At `normal` or above, a person closing the issue holding a demotion
  merges the pull requests it held at once.
- Hourly, the safety net: a pull request whose auto-merge GitHub missed,
  its checks green, is merged by the next run.

## release-candidate.yml

- `workline follow` cuts `release/vX.Y` when a milestone's issues are all
  merged, and pushes each version as a commit with release-please's
  `Release-As:` footer: `X.Y.0-rc.N` at the cut and for each fix copied,
  `X.Y.0` on a person's yes.
- The release pull request merges at once: its version was decided
  before it opened. An `-rc.N` is a pre-release, never the latest.
- The job's own token: what it pushes, merges and tags starts no other
  workflow, so release-please runs again in the same job to tag what it
  merged. Let Actions create pull requests (Settings → Actions → General).
