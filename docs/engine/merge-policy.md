<!-- workline
sources:
  - defaults/ci/github/workline-merge.yml#on
  - defaults/ci/github/workline-apply.yml#jobs.verdict
  - defaults/ci/github/workline-apply.yml#jobs.queue
  - defaults/ci/github/workline-apply.yml#jobs.follow
  - defaults/ci/gitlab/workline.gitlab-ci.yml#workline:merge
  - defaults/ci/gitlab/workline.gitlab-ci.yml#workline:follow
  - defaults/routing.yaml#budgets.queue
  - internal/line/landing/merge.go#mergePolicy
  - internal/line/landing/merge.go#theYes
  - internal/line/landing/merge.go#sayHeld
  - internal/line/landing/merge.go#ownQueue
  - internal/line/landing/routine.go#weighRoutine
  - internal/line/landing/code.go#weighCode
  - internal/line/landing/contributor.go#weighContributor
  - internal/line/landing/demote.go#demotions
  - internal/line/landing/demote.go#revertWindow
  - internal/line/landing/demote.go#mergeWindow
  - internal/machine/doctor/guard.go#bypassGuard
  - internal/checks/steer/codeowners.go#CodeownersPlaces
checked: d87fab15f
judged: 1b2b59c
-->
# The merge policy

```mermaid
flowchart LR
  yes["<b>A person</b><br/>labels it accepted"] --> follow["<b>workline follow</b><br/>checks the head's verdict"]
  follow --> on["<b>The forge</b><br/>auto-merge on"]
  on --> merged["merged,<br/>its own head green"]
  merged --> main["<b>main's run</b><br/>a red main said"]
```

A person says yes with a label; the forge merges, by its own rules.
`workline follow` turns the forge's auto-merge on for what was accepted;
each merges once its own head is green. No agent is called.

```yaml
# .workline/config.yaml
merge: {autonomy: cautious}   # off unless set: no auto-merge is touched
                              # normal: workline's own routine work with no yes, below
                              # enterprising: features and tasks too, a person tries the candidate
merge: {alone: [fix]}         # or the kinds that merge with no yes, listed
```

## What it does

- **Turns auto-merge on** for a pull request labelled `workline:accepted`
  (GitLab: `workline::accepted`), its head's verdict passed:
  - the label put by someone who may push and merge: GitHub's write
    access, GitLab's Developer or above;
  - the line passed on that head, every step that needs an agent answered
    by one, whole. With no agent, every review falls short: nothing is
    turned on where the reviewer runs.
  - **Not read whole by the reviewer** (`review-not-whole`: a part of the
    change no agent read, its files named; never for its size alone):
    re-run the review's check on the head, or read those files, then
    put `workline:accepted-whole`, a yes that
    takes that review; a red check still holds.
  - **The verdict's run only**: the reviewer's lenses that only warn read
    apart, after or beside it. Their findings, and one of them failing,
    may post after the verdict, and after the merge: read their comment
    before you accept ([apart](../../roles/reviewer/docs/apart.md)).
- **The forge merges**: GitHub's auto-merge, GitLab's "merge when the
  pipeline succeeds", each checking its own rules. One the forge could
  merge at once is merged at once.
- **An auto-merge the forge left is merged by the next run**: auto-merge
  on, the forge saying it would merge now (GitHub's merge state clean),
  `follow` merges it. GitHub's auto-merge waits for an event, a check
  ending or a push, and may miss one. An hourly run catches one no
  event follows.
- **No one at a time, no update first**: a pull request the forge does
  not hold behind its base merges as it is, none waiting for another.
  Two green alone may break the base together: main's run says it
  ([below](#a-red-main)).
- <a id="behind-its-base"></a>**The developer's request behind its base**: in conflict, or held
  by the forge, a developer round merges `main` in; the engine merges
  nothing into it, it only says it behind, the head of
  [its own queue](#worklines-own-merge-queue) first;
  never a rebase
  ([behind main](../../roles/developer/docs/conflict.md)). On the local
  forge, where no run checks `main`, one whose files `main` changed is
  said behind too, and merged once its developer brought it up to date.
- **Auto-merge a person turned on by hand** is their yes, weighed as the
  label's.
- **The labels** are made in the forge's list when missing: put
  `workline:accepted` in bulk, from a saved filter.

## What holds it

### A person's comment with no answer

- **Holds it**: nothing merges, auto-merge stays off, whatever the
  policy. The line says so once on the pull request, with what lifts
  the hold; that one comment is edited for the next comment waiting.
- **Answered by a role's reply that names a test**: the developer's,
  on its own pull requests; the tester's, on a line of its Draft.
- **No role reads it** on the line's other pull requests: the line
  says so, and that the person's yes put after it lifts the hold; for a
  correction, open an issue. It says so at any policy, a yes given or
  not, a Draft apart.
- **Answered by the yes of the person who wrote it**, if they may push
  and merge, put at or after it, each yes label counted on its own:
  swapping one for another keeps the answer. The trace written before a yes put in their name never
  holds that yes.
- **A push does not reopen it**: the line takes the yes off on a push,
  and the new head waits for a new yes; the comment stays answered.
  Taken off by the person themselves, or by an author the forge does
  not say, the yes no longer answers it.
- **A push after the yes is weighed first**: on a pull request held
  for a comment, the line still takes off a yes put before a push, and
  says so; the person's yes, put again, then answers their comment.
- **A conversation on a line** is answered by that yes only when every
  person's comment in it is theirs, before it.

### Open conversations, said

- **When**: auto-merge on, its checks green, the forge not merging, and
  its base requiring every conversation resolved.
- **Said**: `follow` lists each open one, linked, in its summary and
  once on the pull request, from the run that turns auto-merge on.
- **Who resolves**: the reviewer its own, once the code answers them
  ([lines](../../roles/reviewer/docs/lines-again.md#not-repeated-found-again));
  a person theirs.
- **On a person's yes**, its head's verdict passed, on a base that
  requires them resolved: `follow` resolves the reviewer's warnings
  still open, posted before the yes, and says so in each.
- **Left open**: a block, a warning posted after the yes, one another
  person spoke in, or one the yes's author spoke in after it.

### Nothing turned on, said in the job's summary

- **Why**: a verdict or a check red, a review short.
- **Each check counts by its latest run on the head**: a failure re-run
  green since holds nothing.
- **A run the forge cancelled is no result**: the latest other run of
  that check counts — on GitLab, the newest other pipeline of that head
  —, else it waits.
- **The line's own job is no check of the change**: a `follow` run
  cancelled holds nothing. On GitHub, a pull request's `follow` failed
  in workline's own workflows holds nothing either: the next pass tries
  again. On GitLab, the pipeline's status still holds it; on main's
  tip, a failed `follow` still holds a release.
- **One not judged yet** waits, named.

## The yes covers one head

A person's yes covers the head they read; a push after it takes it
back, but for the pushes that add nothing a person must read.

### A push takes the yes back

- **A push after the yes takes it back**: auto-merge off, the label off,
  one comment, naming whose yes it was: only they give it again.
- **When each head was pushed** is the forge's word: GitHub's repository
  activity, GitLab's versions.
- **Each yes label by its own pushes**: `workline:accepted` put before a
  push and `workline:accepted-whole` after it, only the stale one goes
  off; the other covers the head and stands.
- **But for pushes that add nothing to read**: a release tool's rebuild
  of its pull request on the new base, adding only what the line merged
  by itself; workline's own commit, checked by its tree, never by its
  trailer alone. Any other push, a person's or a docs fix changing a
  doc's text, needs a yes; when the yes is taken off, the comment names
  the added commit or the file that caused it.
- **A rewritten message**: a commit whose message the committer rewrote
  (`Workline-Role: committer`) is a person's push: it takes the yes back.

### Held by the forge, not by a race

- **GitHub keeps auto-merge on** after a writer's push. So the base
  requires the status `workline/accepted` from the App, which `follow`
  sets on the head a yes covers: a new head lacks it and cannot merge.
- **A base that does not require it**, or from any source, gets nothing
  turned on, said.
- **On GitLab**, the merge waits for the new head's pipeline, which holds
  `workline:merge`.
- **A merge queue** tests a group's commit against the same checks:
  `follow --merge-group` sets `workline/accepted` there as the head the
  group ends with holds it. The queue's run checks only the gates, the
  yes staying the head's ([a merge queue](#merge-queue)).

## Never without a person's yes

- **A release pull request** merges only labelled; it never waits for
  the docs. An issue labelled to hold it, or main not green, turns its
  verdict red until they are gone
  ([what holds a release](../release-holds.md)).
- **A fork's**: its run is the workflow its head holds, so the line
  keeps no verdict of it and reads no review of it. Labelled, it merges
  once every check on its head passed: the person's yes carries it. One
  changing CI, workline's config, a gate's file or what steers agents is
  never merged by the line (`fork-gate-files`): a person merges it by
  hand.
- **One changing a guarded file**, one the project's `CODEOWNERS`
  lists, at every level ([below](#what-never-merges-alone)).
- **Any other** with no label, whoever opened it — but, at `normal` and
  `enterprising`, workline's own routine work, and a contributor's pull
  request reviewed on its head where the project lets it
  ([a contributor's](#a-contributors-pull-request)). A bot's own
  auto-merge (a dependency bot's) is left to it.
- **An agent never puts the label**: it is the person's yes.

### What never merges alone

- **The files that define oversight and authority**, listed in the
  project's `CODEOWNERS`: a pull request changing one waits for a
  person's `workline:accepted`, whatever its kind.
  workline's own list: [CODEOWNERS](../../CODEOWNERS).
- **One list**: the engine holds every path `CODEOWNERS` gives an owner
  (a folder named with or without a trailing `/`, all of it), and a
  `CODEOWNERS` file itself, added or deleted, nothing else. It reads the first found:
  in the order the forge documents, chosen from the forge the engine runs on —
  GitHub: `.github/`, the root, `docs/`; GitLab: the root, `docs/`, `.gitlab/`; on the base, never the
  pull request's own copy.
- **A catch-all rule**, one that gives every file an owner (`* @team`
  or `/* @team`, say): nothing merges alone, and the developer changes
  no file. `workline doctor` warns of it and names the line to narrow.
- **Other role prompts take the normal path**: the reviewer reads them,
  the auditor samples the acts.
- **With no `CODEOWNERS`**: the files that steer agents —
  [AGENTS.md](../../AGENTS.md), CLAUDE.md and their likes, the pages they
  link to or import. `workline doctor` says which list it reads.
- **GitHub's required code-owner review stays off** with one owner: an
  author cannot approve their own pull request. A second owner may turn
  it on.
- **CI and workline's config** are held apart, whatever the list says:
  never workline's routine docs, never the developer's
  ([its bounds](../../roles/developer/docs/bounds.md)).

## The kinds that merge with no yes

```yaml
merge: {alone: [fix]}   # a reproduced bug's fix alone; a docs fix waits for a yes
```

`merge.alone` lists the kinds that merge with no person's yes once
their gates pass; every other one waits for a yes, as at `cautious`.

- **Eight kinds**: workline's own `records`, `derived`, `docs` and
  `reader` ([below](#normal-routine-work-with-no-yes)); the developer's
  `fix`, `feature` and `task`, by the issue it closes
  ([its code](#the-developers-code)); a person's `contributor` pull
  request ([a contributor's](#a-contributors-pull-request)). Another
  name stops `workline follow`, the eight named.
- **A level is a list**, `alone` adding to it:
  - none, or `cautious`: nothing;
  - `normal`: `records`, `derived`, `docs`, `fix`;
  - `enterprising`: those, `feature` and `task`, each put in a
    milestone ([below](#enterprising-features-too-the-yes-on-the-candidate)).
- **`feature` or `task` listed, the level not `enterprising`**: it
  merges once its gates pass, with no milestone and no release
  candidate, so no person tries it before it ships. List it knowing
  that.
- **What a list never lifts**: the release tool's pull request, a
  fork's, and one changing a path
  [never merged alone](#what-never-merges-alone) wait for a yes,
  whatever is listed.

## `normal`: routine work with no yes

```yaml
merge: {autonomy: normal}   # a project's choice, never a default
```

At `normal`, workline's own routine pull requests merge with no label
too; everything else waits for a yes, as at `cautious`.

- **Merged with no label**: workline's own pull requests, as the forge
  says it — a commit says anything of itself:
  - from a role's branch (`workline/<role>/…`), opened by workline's App;
  - every push to it the App's, every commit committed by it and its own
    by its tree;
  - on the local forge, with no App: a role's branch, every commit a
    role's by its trailer and tree, whatever its committer — the roles
    commit under your name there;
  - only docs of the documentalist's, none of
    [what never merges alone](#what-never-merges-alone);
  - in a role's folder, only its README and `docs/` pages, never what
    the agent is given — persona, knowledge, instruction, policy, lenses
    ([the layout](../spec/role-contract.md#layout));
  - their head's verdict passed, every agent's review whole.
- **Four kinds, by what changed** (and the developer's `code`,
  [below](#the-developers-code)):
  - `records`: only when docs were read (`judged`) — gardening's
    `workline/documentalist/records` among them, for the docs judged on
    merged merge requests
    ([more](../../roles/documentalist/docs/gardening-merge-requests.md#records-kept-on-merged-merge-requests));
  - `derived`: derived blocks, as their commands give them;
  - `docs`: doc text a role wrote — gardening's;
  - `reader`: pages an agent reworded for their reader, which wait for a
    yes ([below](#the-readers-rewordings-wait-for-a-yes)).
- **The same path as a yes**: `workline/accepted` set on the head, auto-merge
  on. The veto is the forge's, as
  [at `cautious`](#the-veto-is-the-forges).
- **Each one recorded**: a comment on it, edited in place — no person's
  yes, its kind, why —, and the job's summary, which says which kinds merge
  alone. Its head's checks still running, the comment
  says it merges once they pass, never before.
- **Never alone**: the release tool's, a fork's, a person's — but a
  contributor's reviewed on its head, where the project lets it
  ([a contributor's](#a-contributors-pull-request)) —, another bot's, a
  Draft, one changing a guarded file
  ([what never merges alone](#what-never-merges-alone)); with a person's token, nothing.
- **The governance line**: a change an AI wrote and an AI reviewed merges
  with no person's approval — past the two-person rule of SLSA and SOC 2.
- **The App's key, out of a pull request's own run**: none opens a
  `workline/` pull request as the App.

### The reader's rewordings wait for a yes

- **The kind `reader`**: the documentalist's
  [reader task](../../roles/documentalist/docs/reader.md) has an agent
  reword pages for their reader. Told by the `reader:` line it writes in
  each page's header, never by the branch's name.
- **It waits for a person's yes**, the label `workline:accepted`, as at
  `cautious`: a rewording may change what a page says, and only a person
  reading it sees that.
- **Said once on the pull request**: a comment naming the label and the
  setting below, and the first owner `CODEOWNERS` names for `.workline/`.
  Any kind `merge.alone` does not list waits the same way.
- **To let it merge alone**, a project's choice:

  ```yaml
  merge: {autonomy: normal, alone: [reader]}
  ```

  It then merges as the other kinds, recorded; a revert demotes it.

### A revert demotes its kind

- **A revert demotes its kind**: `follow` reads every revert on the base
  once, opens an issue "workline: its `<kind>` merge requests wait for a
  person's yes again (revert …)", and that kind needs the label until a
  person who may push and merge **closes the issue**; on GitHub,
  `follow` runs at once on that close. A revert it cannot tie to a pull
  request holds every kind. A revert of one an engine before v0.98.0
  merged alone, whose record is not read, is said, a warning naming
  that pull request: no kind waits again for it, a person decides.
- **What it read is the App's mark** on the base, a status only the App's
  counts. None found, while its history holds a merge workline made
  alone, one before v0.98.0 too: every kind waits, in an issue, until
  such a person closes it.
  None found and no such merge on the base's last 1000 commits — a first
  install —: the App marks the base read, and nothing waits; a merge
  request whose comments it cannot read counts as such a merge.
- **The local forge**: the marks and the demotion issues are kept in the
  clone; a demotion issue you close is lifted.

### The developer's code

A fix alone, a feature with a yes.

- **The developer's pull request**, for an issue its labels call a fix
  (at `normal`), a feature or a task (where listed): every gate passed
  and no finding of the reviewer's open that blocks or is Important;
  findings it cannot read from the reviewer's record hold it. Recorded
  as one kind, `code`: a revert demotes all three.
- **Told by the issue it closes**, never by the agent, nor the branch's
  name, nor the commit's subject. Its labels, whole names, case aside;
  GitHub's issue types are not read:

  | Kind | Labels |
  |---|---|
  | fix | `bug`, `fix`, `type::bug`, `Kind/Bug` |
  | feature | `enhancement`, `feature`, `type::feature`, `Kind/Feature` |
  | task | `task`, `chore`, `type::maintenance`, `Kind/Task` |

  Two kinds on one issue: a feature wins, then a fix: the safe side.
  None: it waits, and says which labels would tell it; the product owner
  sets one where none is
  ([the kind it sets](../../roles/product-owner/docs/kind.md)). The
  issue cannot be read (deleted, moved): that pull request waits; the
  others go on.
- **A fix, once the reviewer read its head**: the reviewer's summary
  names the pull request's head, read by its lenses, or its record
  covers a head rebased since, or a clean merge of the base since (the
  developer's, no agent asked); else it waits for the reviewer, 24 h
  after the push where the line runs it, then for a person's yes, said
  on it.
- **A fix, once its bug was reproduced**: its code starts from the
  tester's Draft, whose tests failed on the base; else it waits for a
  person's yes, kept on it and edited at each head.
- **A kind not listed waits for a person's yes**, said once on it: a
  feature or a task at `normal`, unless `merge.alone` lists it. A
  `task` is a label an agent may put: list it knowing that. A feature
  or a task listed with no `enterprising` merges with no release
  candidate ([the kinds](#the-kinds-that-merge-with-no-yes)).
- **The comment that asks for the yes says what the label alone will
  not mend**: a red verdict on the head, or a conflict with main. The
  pull request merges once the line passes on a new head, or once it is
  brought up to date with its base. The comment for open findings, an
  unread head or an unreproduced bug says it too.
- **A wait said at an earlier head is edited in place**, not left to
  ask for a yes: on a head the line blocks, the comment says the pull
  request merges once the line passes on a new head, a person's yes
  neither.
- **Once a wait, a new comment calls the person** — the issue's author
  when a person, else the first owner `CODEOWNERS` names for
  `.workline/`, else nobody named — and says what to do: only a new
  comment mails them.

### A contributor's pull request

Where the project lets it, a pull request a person's account opened
merges with no label once an independent review judged its head ready.

```yaml
merge: {autonomy: normal, alone: [contributor]}   # off unless listed
```

- **A contributor's pull request**: from a branch of the repository, not
  a fork; opened by a person's account, not workline's App nor another
  bot; not a role's `workline/…` branch, nor the release tool's; every
  push the forge records on it by its author. A session working under
  the person's account is one.
- **Nothing that stays the person's**: no file
  [`CODEOWNERS`](#what-never-merges-alone) lists;
  no CI, workline's config, gate's file or file that steers agents.
- **The independent review, on its head**:
  - the line's verdict passed, every agent's review whole;
  - the reviewer's summary names that head, its lenses read;
  - no finding of it open that blocks or is Important; a nit holds
    nothing.
- **Its checks**: none red; pending ones, the forge waits for them.

Before you list `contributor`, know what the review holds:

- **The reviewer's default only warns** (`ai-findings: warn`): what it
  would block on is shown, an Important that holds nothing in its
  verdict.
- **With the CI templates**, those findings are read apart from the
  verdict: the policy merges on the head's verdict, and they may post
  after the merge ([apart](../../roles/reviewer/docs/apart.md)).
- **Read in the verdict's own run** (`workline route` with no
  `--warn-apart`), an Important finding open waits, as above.
- **To have it hold**: `ai-findings: block`, or the reader's findings
  alone (`{verifier: block}`), in the reviewer's settings
  ([settings](../../roles/reviewer/README.md#settings)).
- **How far to trust it**: on changes a maintainer had judged, it scored
  about 6 of 10, and raised about a third of what the maintainer had sent
  back, often as a warning only.

A new head is judged again; the forge holds it meanwhile. Not reviewed
yet, workline turns its auto-merge off, and on again once it is reviewed
clean. Auto-merge turned off by a person is their veto: left off until
they label it; turned off by workline itself, it is not.

## `enterprising`: features too, the yes on the candidate

```yaml
merge: {autonomy: enterprising}
```

As `normal`, and the developer's features and tasks merge with no label
too, by the same gates as a fix, each put in a milestone, the next open
one when it has none. Once a milestone's issues are all merged, workline
cuts its release candidate; a person tries it, and their yes, a label on
the candidate's issue, ships the version:
[the release candidate](../release-candidate.md). A candidate refused
sends features and tasks back to a person's yes on each pull request,
said once on it, until a person lifts it.

## The veto is the forge's

- **Draft**: nothing is turned on; auto-merge on goes off. A draft asks
  no agent, so nothing it skips can merge.
- **Auto-merge turned off by a person** stays off until labelled again.
- **The label taken off** turns auto-merge off.

## Where the head's verdict lives

- **The proposing job writes it**: `workline route … --verdict <file>`,
  kept per forge:
  - **GitHub**: the status `workline/verdict` on the head, set by the
    App, from a job of its own. Only the statuses `follow`'s own token
    set are read: one a person sets with their own token never counts.
  - **GitLab**: in hand in the merge request's pipeline, where
    `workline:merge` reads it; nothing kept elsewhere.
  - **The local forge**: in the clone, kept by
    `workline route merge-request` itself when `merge:` is set.
- **No verdict on the head yet**, or a draft's: auto-merge waits for it.
  Marked ready, auto-merge waits for the run on ready's verdict
  (`review-to-come`), never taking the draft's for a pass
  ([the reviewer on a draft](../../roles/reviewer/docs/ready.md)).
- **The limits**: the verdict is the pull request's run's word: one
  changing its workflow can pass its own head, as its own `propose`; the
  yes covers that head. On GitLab, whoever can run a pipeline can read
  the project bot's token, so a person who may push could act as it.

## Nobody bypasses `main`

Every merge into `main` goes through its checks and `workline/accepted`,
the person's own included: a session holding their token cannot force
past the line. Nothing legitimate needs a bypass: workline's App,
releases, gardening and a labelled pull request all merge with none.

### On GitHub

- **`main`'s ruleset, an empty bypass list**: Settings → Rules →
  Rulesets → the ruleset on `main` → Bypass list, every entry removed.
  Or with `gh`:

  ```sh
  gh api repos/{owner}/{repo}/rulesets/<id> > ruleset.json   # kept, to restore
  jq '{name, target, enforcement, conditions, rules, bypass_actors: []}' ruleset.json |
    gh api -X PUT repos/{owner}/{repo}/rulesets/<id> --input -
  ```

- **Only `main`'s**: a ruleset whose bypass list is an allow-list, as
  "only workline's App pushes the release branch", keeps it.
- **`workline doctor` checks it**, by API reads, no agent:
  - `no-bypass`: GitHub says this token can bypass none of the default
    branch's rulesets (`current_user_can_bypass: never`);
  - `bypass-allowed`, a warning: one it can bypass, named, with how to
    empty its list;
  - `bypass-unread`, a note: the rulesets could not be read, said;
  - `bypass-no-ruleset`, a note: no ruleset protects the default branch;
    a classic branch protection's bypass is not read.
- **What a person then does**: puts `workline:accepted` on the pull
  request; workline's App merges it once its checks are green.
  `gh pr merge --admin` and a push to `main` are refused.

### The emergency

When no head can get `workline/accepted`, say `follow` broken on `main`
so its own fix cannot merge:

1. **Add yourself**: the ruleset's bypass list, "Repository admin", "For
   pull requests only". Say why on the fix's pull request. By command:
   read the ruleset with `gh api repos/{owner}/{repo}/rulesets/<id>`,
   then PUT it back with
   `"bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "pull_request"}]`
   (`gh api -X PUT repos/{owner}/{repo}/rulesets/<id> --input ruleset.json`;
   5 is the Repository admin role).
2. **Merge the fix**: `gh pr merge <number> --squash --admin`.
3. **Remove yourself**: empty the list again, as above;
   `workline doctor` says `no-bypass` again.

The ruleset's history and the rule suites keep each step; the
emergency is a deliberate edit, never a flag on a routine command.
[The wake](../wake.md) prints the ruleset's change at the next merge, and
a head merged without the App's `workline/accepted`.

### On GitLab Premium

From GitLab's documentation, not tried on a project yet:

- **Settings → Repository → Protected branches**, `main`: "Allowed to
  push and merge": No one; "Allowed to merge": Maintainers; force push
  off; "Code owner approval" on. Anyone allowed to push skips the
  approvals, code owners included.
- **Settings → Merge requests**: "Pipelines must succeed"; approval
  rules locked in merge requests.
- **`CODEOWNERS`** owns the CI files: a merge request runs its own
  branch's pipeline ([guarding the bounds' job](../gitlab/bounds.md)).
- **The emergency**: a Maintainer changes the protection, merges, puts
  it back; the project's audit events record it.

### The limits

- **The label and the ruleset stay in the person's reach**: a session
  holding their token can set `workline:accepted`, or edit the ruleset.
  It cannot force without breaking a written rule, and leaves a trace.
- **A fine-grained daily token without the Administration permission**
  would hold the ruleset too: an option, not tried, never required.
- **With no forge**, nothing enforces who merges
  ([the line with no forge](../local-line.md)).

## Set up

- **GitHub**: the [templates](../install/github.md#workflows) — `workline-apply.yml`'s
  `verdict` and `follow` jobs run after `propose`, `queue` after a merge
  queue's group, from the default branch;
  `workline-merge.yml` runs when a label is put or taken off, or a draft
  made, and hourly; on a demotion issue's close; at `enterprising`, on a
  candidate's yes or close too.
  Then:
  - Settings → General → "Allow auto-merge";
  - the [GitHub App](../install/github.md#the-app), with **Commit statuses** read and
    write besides its other permissions, its key in the environment
    `workline-app`, which only the default branch may use: the jobs
    holding it run the default branch's workflow and read the pull
    request's run as data. A merge made with the job's own token starts
    no workflow on `main` — nothing is turned on then, said;
  - a ruleset on the base requiring the checks, and `workline/accepted`
    from the App; "Require branches to be up to date" left off; its
    bypass list empty ([nobody bypasses `main`](#nobody-bypasses-main)).
    The App marks each base commit it read for reverts with the status
    `workline/merge-read`.
- **GitLab**: the [template](../ci-gitlab.md)'s `workline:merge` job, after
  the propose job; the project bot's token; `workline:follow` on the hourly
  reconcile schedule too. Merged results pipelines on
  (Premium): without them a merge request's pipeline tests its branch
  alone. A label starts no pipeline there: it
  waits for that merge request's own next pipeline.
- **The local forge** (`forge: local`): nothing to set up. It has no
  auto-merge, so `workline follow` merges itself what the policy says
  yes to, in the clone, nothing pushed
  ([the line with no forge](../local-line-merge.md)).

## What the summary says

`workline follow` writes a word per pull request in its job's summary:
what it did, or why it turned nothing on.

| Said | When |
|---|---|
| `auto-merge-on`, `merged-at-once` | accepted, its head's verdict passed; at `normal`, "with no person's yes", its kind; "merged now", an auto-merge the forge left |
| `merge-refused` | the forge refused to merge now one whose auto-merge it left: auto-merge left on; or, behind its base, not merged: the developer's round brings it up to date, or a person once that round failed at its head |
| `persons-comment-open`, `comments-unread` | a person's comment no role answered, nor their own later yes: nothing merges; or whether one waits could not be read or said |
| `accepted-threads-resolved`, `thread-not-resolved` | accepted, its head's verdict passed, the base requiring conversations resolved: the reviewer's open warnings resolved, the yes taking them; or why not |
| `held-by-conversations`, `conversations-unread` | auto-merge on, checks green, not merged: the open conversations that hold it, or why they could not be read |
| `verdict-kept`, `verdict-missing`, `review-to-come` | the verdict kept; one not judged yet; marked ready, the draft's verdict still on its head; the developer's code, the reviewer in the line, its verdict not on the head yet: it waits for it, 24 h at most |
| `verdict-red`, `review-short`, `checks-red` | nothing turned on, why; a person's yes does not lift a red verdict |
| `review-read-whole` | a review not whole, taken by the reading of who put `workline:accepted-whole` |
| `accepted-reset` | a push after the yes: the yes and auto-merge off |
| `vetoed`, `draft`, `auto-merge-off` | the forge's veto, or the label taken off |
| `label-ignored` | put by someone who may not push nor merge, the label named |
| `merge-unguarded`, `merge-token`, `merge-unsupported` | a base, a token or a forge it cannot act with |
| `checks-unread` | its head's checks could not be read: only the line's verdict counts |
| `merge-state-unread`, `verdict-unread` | its state or its head's verdict could not be read: left as it is; whether the base runs the forge's own merge queue or train, unread: none held behind it updated |
| `auto-merge-refused`, `label-not-made` | the forge refused to turn auto-merge on, or to make the label |
| `refusal-unsaid` | a refused merge, said on the request and its issue (a conflict's files named), could not be written there |
| `waits-for-a-yes` | where a kind merges alone: the release tool's, or one from a fork; a push, a commit or a page not workline's; a kind demoted; a kind `merge.alone` does not list; a fix whose bug no test reproduced, a fix no review read at its head, or a finding open; "a contributor's, but …" |
| `merge-app-unknown` | the token is no App's: nothing merges alone |
| `merge-demoted`, `demotion-unrecorded` | a revert of one merged alone read: its kind demoted, its issue opened or not |
| `revert-unread` | a revert tied to no merge request: every kind demoted |
| `revert-record-old` | a revert of one merged alone before v0.98.0, its record not read: said, no kind demoted |
| `merge-restored`, `restore-ignored`, `restore-unread` | a demotion's issue closed by a person who may lift it; by anyone else; unread |
| `merge-record-lost`, `merge-unmarked` | no mark of the App's on the base's last 100 commits while a merge made alone is in its history, or a forge that keeps none: every kind held |

## A red main

- **The net is main's run**, after each merge
  ([main after a merge](../main-after-merge.md)): red, it says so in its one
  issue, and once on each open pull request into it, "base red, not
  yours".
- **Counted a week**, in that issue. Above one a week, turn on the
  forge's queue: GitHub's merge queue in an organisation, GitLab's merge
  train ([below](#merge-queue)).

## Merge queue

```mermaid
flowchart LR
  mr["<b>Merge request</b><br/>the whole line, on its head"] --> yes["<b>A person</b><br/>accepts it"]
  yes --> queue["<b>The queue or train</b><br/>merges it on the base"]
  queue --> gates["<b>workline</b><br/>the gates alone, no agent"]
  gates --> merged["merged, its checks green"]
```

A merge queue (GitHub) or a merge train (GitLab Premium) tests each
merge request merged on the base, and on those ahead of it, before it
merges. Worth turning on once main's run is red more than once a week,
as its [issue](../main-after-merge.md) counts.
workline's run there guards that combination only:

- **The gates alone**, on the merged result: what it adds over the
  commit it was built on, the base's tip or the group ahead of it.
- **No agent** asked.
- **Not run, said**: the committer, the documentalist, the reviewer. The
  summary names them: their verdict is the head's, given on the merge
  request.
- **Nothing written for a head**: no fix, no comment, no verdict kept
  ([`--verdict` is refused](../merge-queue-commands.md)). The head's
  verdict and the person's yes stay the merge request's.
- **No gate in the line**: nothing is checked, said, and the check passes.
- **Its wait**: the gates' own time; workline's budget there is a minute.
  The summary says each gate's seconds; over that minute, one line more
  names the gate that took the most, never a block (`queue` in
  [the budgets](../config.md#keys-routing-packs)).

### workline's own merge queue

With no native queue nor merge train, on a base that requires branches
up to date, `workline follow` keeps a queue of its own, with no setting:

- **In it**: the accepted merge requests, auto-merge on, that the forge
  holds behind the base.
- **Its order**: the priority of the issue each closes, then when its
  auto-merge was turned on.
- **The head**: the first held by nothing. Only it is said behind, for
  its developer to merge the base in; the others wait, so one merge
  runs one CI, not one each.
- **Passed over, said**: a red check, a conflict, an open conversation,
  a person's comment unanswered, a person's branch, a head its
  developer's round failed to bring up to date.
- **Checks pending**: the head keeps its place 30 minutes after its
  update, up to date now, nothing else updated; then is passed over.
- **The run's summary**, a line each: `#7: head of the queue, said
  behind main for its developer to bring up to date`, `#8: queued,
  position 2`, `#9: passed over: a red check`.
- **The forge's own queue first**: on a base where the forge runs its
  own merge queue (GitHub's `merge_queue` rule) or merge train (GitLab's
  `merge_trains_enabled`), workline updates none held behind: a push
  drops a pull request from GitHub's queue. The summary says it once.
  When that could not be read, a warning (`merge-state-unread`) says so,
  and workline's own queue updates none that run.

### GitHub: a merge queue

- **Where**: an organisation's repository, public, or private on
  Enterprise Cloud. A user's repository has none.
- **The trigger**: [workline.yml](../../defaults/ci/github/workline.yml) runs on
  `merge_group` too. Without it, the checks the queue requires never
  report on its commit, and it waits until its timeout
  ([GitHub's docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)).
- **The checks**: `propose` reads the gates' verdict on the group's
  commit from the `gates` job, and gives it: the check the ruleset
  requires, as on a pull request. No agent installed.
- **The yes**: `workline-apply.yml`'s `queue` job sets
  `workline/accepted` on the group's commit as the head of the pull
  request the group ends with holds it; a head with no yes fails the group.
- **Set up**: Settings → Rules, on the base: "Require merge queue", and
  the checks required as without a queue.

### GitLab: a merge train

- **Where**: Premium and Ultimate, merged results pipelines on (Settings
  → Merge requests,
  [GitLab's docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)).
- **A train's pipeline** (`CI_MERGE_REQUEST_EVENT_TYPE` is
  `merge_train`): [the template](../../defaults/ci/gitlab/workline.gitlab-ci.yml)
  runs `workline:gates` alone, against the target's tip, after
  `workline:base`, which reads that tip's findings main kept. A gate
  that blocks fails the pipeline, and the train drops the merge request.
- **A merged results pipeline** (`merged_result`) is the merge
  request's own, on each push: every job runs there, as on any other.
- **The merge policy**: `workline:merge` runs in the merge request's own
  pipelines, never in the train's; GitLab needs no status of
  workline's there.

On another CI: [the commands](../merge-queue-commands.md).
