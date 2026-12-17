---
sources:
  - cmd/workline/hooks.go#hooksCmd
  - internal/machine/hooks/hooks.go#InstallGlobal
  - internal/machine/hooks/hooks.go#UninstallGlobal
  - internal/machine/hooks/hooks.go#InstallRepo
  - internal/machine/hooks/hooks.go#dispatcher
  - cmd/workline/setup.go#setupCmd
  - internal/machine/setup/setup.go#Run
  - internal/machine/setup/setup.go#contains
  - internal/machine/doctor/hook.go#issueHookOf
  - internal/machine/doctor/hook.go#issueNotes
  - internal/forge/gitlab_hook.go#gitlab.SetIssueHook
  - cmd/workline/init.go#initCmd
  - cmd/workline/init.go#initPacks
  - internal/machine/adopt/adopt.go#RoutePrePush
  - cmd/workline/doctor.go#doctorCmd
  - internal/machine/doctor/doctor.go#machine
  - internal/machine/doctor/doctor.go#agent
  - internal/machine/doctor/doctor.go#repository
  - internal/machine/doctor/doctor.go#docs
  - roles/documentalist/code/documentalist.go#Coverage
  - roles/documentalist/code/unread.go#UnreadDocs
  - internal/machine/doctor/doctor.go#hooksPath
  - internal/machine/doctor/workflows.go#ciTemplates
  - internal/machine/doctor/levels.go#levels
  - internal/machine/doctor/packs.go#languagePacks
  - internal/machine/doctor/tests.go#testCommand
  - internal/machine/doctor/tests.go#testCommandRuns
  - internal/machine/doctor/languages.go#languages
  - internal/machine/doctor/conversations.go#findingsOnMergeRequests
  - internal/machine/doctor/guard.go#bypassGuard
  - internal/machine/doctor/event_policy.go#blockedEvent
  - internal/machine/doctor/guard.go#guardedList
  - internal/machine/doctor/variables.go#tokensScoped
  - internal/machine/doctor/variables.go#onGitLab
  - internal/machine/doctor/hook.go#issueHook
  - cmd/workline/cli.go#versionCmd
  - cmd/workline/main.go#engineVersion
  - cmd/workline/main.go#personal
  - cmd/workline/hooks.go#prePush
  - cmd/workline/hooks.go#prePushLine
  - cmd/workline/hooks.go#prePushQuiet
  - internal/machine/hooks/approve.go#Push.channels
  - internal/machine/hooks/approve.go#Approve
  - internal/machine/hooks/approve.go#ask
  - internal/machine/hooks/approve.go#askOnce
  - internal/machine/hooks/approve.go#answerTimeout
  - internal/machine/hooks/editor.go#editorSocket
  - internal/line/states/seconds.go#Result.Times
  - internal/line/states/seconds.go#Result.OverBudget
  - defaults/routing.yaml#budgets
checked: cd2e26ebb
verified: agent:documentalist
---
# The commands that set up

The commands that set up this machine and this repository, from
[usage](usage.md#commands), and what the hooks do [before a push](#before-a-push).
Step by step: [install](install.md).

## workline hooks

- `workline hooks install --global` / `uninstall --global`: takes
  `core.hooksPath` for every repository, and gives it back as it was. The
  hooks run the `commit-msg` and `pre-push` lines, then hand over to the
  hooks that were there, from any worktree of a repository.
- `workline hooks install --repo`: writes `.githooks/commit-msg` in this
  repository; remove that file to uninstall.

## workline setup

Sets up this machine, asking: the global hooks, your agent (`ai:` in your
config), the tools the roles use, each installed with the command it
shows; then prints `workline doctor`.

- Run in a GitLab project's clone where a role of the line is routed,
  it also creates the webhook that starts the line on an issue's label,
  and its trigger token ([GitLab alone](gitlab-trigger.md#a-label-or-a-comment-with-gitlab-alone)):
  - a Maintainer's token; another is refused, said;
  - on note events too where the reviewer or the product owner is
    routed on `issue`: the reviewer's comment on a spec, or a person's
    answer on an issue, wakes the product owner at once;
  - run again, it creates nothing more, or turns a hook's issue (and
    note) events back on; a hook GitLab disabled, or on another branch, is
    said, for you to mend in Settings → Webhooks;
  - the token is a masked variable of the hook's URL, never printed.
- Run again, it offers the agent set up as the default.
- `--hooks yes|no`, `--ai <agent>`, `--install <tool,...>|all|none` and
  `--issue-hook yes|no` answer a question; `--yes` takes the defaults;
  `--forge` names the forge of the clone, by default the project's
  `forge`, else GitLab when its `.gitlab-ci.yml` runs workline.
- Without a terminal, every question must be answered so.

## workline init

Adopts this repository; run it again to do what is left.

- Routes `pre-push` to the committer and the documentalist in
  `.workline/config.yaml`, unless the project routes it already.
- Has the agent propose the `sources` of each doc that says nothing of
  them, in the working tree for you to review and commit
  ([at the adoption](../roles/documentalist/docs/push.md)). Without an
  agent, lists them, proposing the sources a doc's name matches (a code
  folder or file of that name), for you to review, never written.
- Lists the [language packs](packs.md) whose marker files the
  repository holds (`go.mod`, `settings.gradle.kts`…) as `packs:`,
  unless the project lists some already.
- `--review` also adds the reviewer to the project's merge-request line
  ([the reviewer](../roles/reviewer/README.md)).
- Asks whether a person is the project's Product Owner (`--human-po
  yes|no` answers with no terminal); a level the project set for the
  role is kept, whatever the answer ([autonomy](autonomy.md)):
  - yes writes `autonomy: cautious`: it proposes what sets direction;
  - no writes `autonomy: normal`: it acts alone, unless the project
    sets a default level, which it then runs at;
  - no answer writes nothing: it proposes, its default.
- `--autonomy cautious|normal|enterprising` writes the project's
  default level, each role's unless it sets its own, unless the project
  set one ([autonomy](autonomy.md)).

## workline doctor

Says what is set up, with the command that sets up each thing missing;
changes nothing.

### On this machine and in this repository

- On this machine: git, the global hooks (and whether this version wrote
  them), the agent, the tools the roles use.
- In this repository: which hooks git runs there, whether the
  documentalist runs before a push, how many docs declare their sources,
  which files read as docs it does not read.
### CI, languages and tests

- Where CI runs workline: each workflow pinning a release older than
  this engine (`WORKLINE_VERSION`), and each event routed that no
  GitHub workflow runs, with the template to copy; nothing when CI runs
  no workline.
- With an `autonomy` set: the level each role runs at and where it
  comes from; a role with no levels, that it changes nothing for it
  ([autonomy](autonomy.md)).
- The [language packs](packs.md) listed, the languages no pack listed
  knows, and a pack the marker files call for that is not listed.
- The tester or the developer routed with no `test-command`: said, with
  the setting to add; set, it is run on HEAD in a checkout apart, a
  minute at most, and one that fails with no report is a warning, its
  error lines quoted.
- For each language the repository holds: which tools read it (lint,
  types, security, dependencies), which it lacks, and the gate check to
  add; a warning, never an error ([languages](languages.md)).
### The forge

- On GitHub: whether the default branch requires every conversation
  resolved before a merge, and how workline's findings reach pull
  requests. A rule it cannot read — classic branch protection, without
  an admin's token — is said.
- On GitHub too: whether this token can bypass the default branch's rulesets:
  nobody should, a warning names each one it can
  ([nobody bypasses `main`](engine/merge-policy.md#nobody-bypasses-main)).
- On a public GitHub repository: whether an active Actions event policy lets the workflows
  on `pull_request_target` run: a warning when not
  ([pull_request_target](github/pull-request-target.md)). `--forge` names
  the forge; by default the project's `forge`, else GitHub when its
  workflows run workline.
- Where the merge policy merges alone, or the developer runs: which
  list holds a file from a merge by the policy alone, the project's
  `CODEOWNERS` or, with none, the files that steer agents; a warning
  for a catch-all rule there (`* @team`), with which nothing merges
  alone and the developer changes no file
  ([what never merges alone](engine/merge-policy.md#what-never-merges-alone)).
- On GitLab (`--forge gitlab`, the project's `forge`, or a
  `.gitlab-ci.yml` naming workline): whether workline's tokens are
  scoped to the environment `workline`, read from the project's
  variables, their values never said; a token that may not list them
  (only a Maintainer's may) is said
  ([the environment](gitlab/environment.md#workline-doctor)).
- On GitLab, with a role of the line routed: whether the issue webhook
  starts it at once — the hook to the project's trigger URL, its issue
  events on (its note events too, the reviewer or the product owner routed on `issue`), not disabled, on the default branch, workline's trigger
  token; a token that may not read them (a Maintainer's may) is said.
- A forge workline does not know, `forge: cmd:<command>` among them (the
  forge plugged by a command, removed), is an error naming the forges to
  set instead.
- Exits 1 only on an error — the agent named cannot be called, the config
  does not load — never for a tool left out; 64 when `--repo` names no
  folder it can read; `--json` prints every check.

## workline version

The engine running: the release it was built as, else the module version
Go recorded, else `(devel)`. One line.

`--verbose` adds a second line: the Go release and the platform the engine
was built with, such as `go1.27.1 linux/amd64`.

## Before a push

**The review is on the merge request, not the push**
([ADR-0011](adr/0011-the-review-is-on-the-merge-request-not-the-push.md)).
A push asks nothing, unless you set `approve-push: true` in your own
config ([ADR-0008](adr/0008-push-approval-asks-where-the-person-is.md)):

- **On a terminal**: the hook lists the commits leaving and asks
  `Push? [y]es / [N]o / [v]iew`; `v` writes a page showing each commit,
  its message and its changes (`.git/workline/push.html`) and opens it.
- Each question waits ten minutes; none answered is a no.
- **Without a terminal** (an agent's shell, an editor's button): the
  question goes to the editor window the push came from (VS Code,
  VSCodium), found among the hook's parent processes, never from what the
  pushing process sets. An input box at the top of the window, with a
  desktop notification: type `y` then Enter to push, `v` to see the
  commits; Enter alone stops.
- **With no editor**, a desktop dialog (zenity); with neither, the push is
  refused.
- `approve-push-via: [terminal, dialog, editor]` changes the order, or
  leaves channels out. `git push --no-verify` skips it.

The `pre-push` hook runs the project's `pre-push` line on the commits being
pushed, with no agent — a push never waits on one — only when
`.workline/config.yaml` routes it, since the global hook reaches every
repository:

```yaml
routing:
  events: {pre-push: [committer, documentalist]}
```

- A step that blocks stops the push.
- The docs these commits made suspect are only counted, in one line,
  never listed nor asked about: they are judged on the merge request, by
  gardening, or when you run `workline docs`
  ([ADR-0010](adr/0010-docs-judged-on-the-merge-request-and-by-gardening.md)).
- Only the docs the commits touched are read. The others, suspect from
  before, and passages written twice are said on the merge request and by
  gardening
  ([ADR-0050](adr/0050-each-act-has-its-moment-and-a-wait-budget.md)).
- A derived block behind the code is left as it is and only counted:
  gardening regenerates it on the default branch after the merge
  ([ADR-0027](adr/0027-derived-blocks-are-regenerated-on-the-default-branch.md)),
  so never edit one by hand.
- The sizes and links of the docs the commits touched are only counted.
- Its seconds, in one line: `1.2 s in all — committer 0.5 s,
  documentalist 0.7 s`; over the push's 5 s, one line more names the
  step that took the most, and the push goes on
  ([the budgets](spec/routing.md#each-steps-seconds-a-moments-budget)).
- `git push --no-verify` skips the hook.
