<!-- workline
sources:
  - defaults/routing.yaml
  - internal/base/verdict/verdict.go
  - docs/spec/role-contract.md#one-run
  - docs/spec/routing.md#the-line-of-states
  - docs/triggers.md
  - docs/engine/merge-policy.md
  - docs/ci.md#the-jobs
  - roles/committer/role.yaml#events
  - roles/documentalist/role.yaml#events
  - roles/reviewer/role.yaml#events
  - roles/inspector/role.yaml#events
  - roles/product-owner/role.yaml#events
  - roles/tester/role.yaml#events
  - roles/developer/role.yaml#events
  - roles/auditor/README.md#when-what-it-costs
  - roles/process-engineer/README.md#when-what-it-costs
  - cmd/workline/init.go#initCmd
  - cmd/workline/cli.go#dispatch
checked: c86531454
-->
# How workline works

```mermaid
flowchart LR
  need["a need"]
  issue["an issue"]
  refined["a refined issue"]
  ready["a ready issue"]
  pr["a pull request"]
  checked["a checked<br/>pull request"]
  main["main"]
  machine["your machine"]
  need -- "1. you:<br/>write an issue" --> issue
  issue -- "2. product owner:<br/>refines it" --> refined
  refined -- "3. tester:<br/>writes its tests" --> ready
  ready -- "4. developer:<br/>writes the code" ---> pr
  pr -- "5. committer, documentalist:<br/>check; reviewer: reviews" --> checked
  checked -- "6. you: accept (label);<br/>forge: merges" --> main
  machine -- "or 4. you:<br/>commit, push" --> pr
  main -- "7. documentalist: gardens,<br/>opens a pull request" --> pr
  %% layout only, drawn as nothing: keeps your machine below the main path
  ready ~~~ machine
```

- **A line of roles**, each doing one person's job: the committer, the
  documentalist, the reviewer…
- **Tools do the mechanical work**; an agent is asked only where judgement
  is needed, and every check still runs without one.
- **People at both ends**: they state the need and accept the result; the
  line works in between ([principles](PRINCIPLES.md)).

## The roles

| Role | Does | Runs on |
|---|---|---|
| [Committer](../roles/committer/README.md) | checks each commit's message, the secrets it adds and its author | a commit, a push, a merge request |
| [Documentalist](../roles/documentalist/README.md) | keeps the docs true to the code they name | a push, a merge request, main, gardening, `workline init` |
| [Reviewer](../roles/reviewer/README.md) | says what a change, or a spec, breaks or leaves out; never approves | `workline review`, a merge request (opt-in), a spec |
| [Inspector](../roles/inspector/README.md) | explains the findings a change adds to your linters and scanners; never their verdict | a merge request (opt-in), after the gates |
| [Product owner](../roles/product-owner/README.md) | keeps the open issues true to the code and ready to build | gardening (opt-in), an issue to refine, an import |
| [Tester](../roles/tester/README.md) | writes an issue's tests from its scenarios, each proven to fail before the code | an issue waiting for its tests (opt-in), `workline test` |
| [Developer](../roles/developer/README.md) | takes a ready issue, writes its code, opens its pull request and fixes its review | a ready issue (opt-in), `workline develop` |
| [Auditor](../roles/auditor/README.md) | re-checks a weekly sample of every role's acts | `workline sample`, weekly |
| [Process engineer](../roles/process-engineer/README.md) | reads how the line itself ran and proposes what to fix or replace | gardening (opt-in), `workline run-role` |

- **How far each goes alone** before a person: [autonomy](autonomy.md).
- **The auditor** has no event of its own: each week it re-checks one in
  ten of every role's acts against what each was done on.
- **The judge** is not a role: the engine asks it a yes-or-no question a
  role's check cannot answer (a reviewer's finding, an issue closed as
  obsolete), from another context, model or provider than the one
  judged, the best at hand ([the judge](../roles/judge/docs/service.md)).
- **Planned**, not in 1.0: security, architect, UX, PM and QA.

## Events and the line

An **event** is what starts work. workline watches for nothing: a git
hook, a CI job or you run the command for one
([each trigger](triggers.md)).

| Event | When |
|---|---|
| `commit-msg`, `pre-push` | the git hooks on your machine |
| `merge-request` | each push to a merge request (a pull request on GitHub) |
| `main` | after a merge, on the default branch ([how](main-after-merge.md)) |
| `schedule` | **gardening**: the nightly or weekly run that keeps the repository in order |
| `release` | before your release tool tags |
| `issue`, `reconcile` | an issue's state, and the hourly catch-up (below) |
| `review`, `spec`, `import`, `init`… | the command of the same name, on your machine or in CI |

- **The routing** says which roles and gates run, in order, for each
  event: `defaults/routing.yaml` as shipped, changed in
  `.workline/config.yaml` ([config](config.md)).
- **The line stops** at the first step that does not pass; on `schedule`
  and `main`, every step runs and the worst verdict stands.
- **By default**: `commit-msg` → committer; `merge-request` → committer,
  documentalist; `main` → the merge request's gates, then the
  documentalist; `schedule` → documentalist; `release` → its gates only.
- **`workline init`** adds `pre-push` → committer, documentalist;
  `--review` adds the reviewer to `merge-request`.
- **A gate** runs your own commands (tests, scanners) and reads their
  results against thresholds, with no agent (`gate:<name>` in a line). On
  a merge request, only the findings the change adds count
  ([gates](spec/gates.md)).
- **Run it**: `workline route <event>` runs the line;
  `workline run-role <role> --event <event>` runs one role.

## The line of states

An issue's **state** is one label at a time. On `issue`, its label wakes
its role, whose result moves the issue on
([the line of states](spec/routing.md#the-line-of-states)):

| Label | Wakes | Then |
|---|---|---|
| `workline:to-refine` | the product owner | needs tests |
| `workline:needs-tests` | the tester | ready |
| `workline:ready` | the developer | developing |
| `workline:developing` | nobody: the developer has taken it | |
| `workline:blocked` | nobody: its reason is on the issue | |

- **Tests first**: where the tester is routed, an issue whose scenarios
  have no tests yet waits for them before the developer takes it.
- **A spec read**: where it is routed, the reviewer reads each spec the
  product owner refined, before it goes ready.
- **The reconciler** (`workline route reconcile`), hourly, runs what an
  event missed; `workline tick` lists the jobs due now, with no agent
  ([the tick](tick.md)).

## One run

Each role runs the same four steps:

1. **Prepare**, no agent: gathers what the role needs and runs its
   mechanical checks.
2. **Propose**, the agent: answers from the role's closed list (a patch, a
   comment, an issue, a commit message…).
3. **Check**, no agent: refuses a proposal that breaks the role's rules.
4. **Apply**, no agent: writes what was accepted (the working tree, a
   commit, a comment, an issue).

- **In CI**, `--no-apply` stops after the check; `workline apply` runs
  later, in a job that holds the write token and no agent key.
- **Each run is kept** in `.git/workline/runs/`
  ([one run](spec/role-contract.md#one-run)).

## Verdicts

| Verdict | Exit | Means |
|---|---|---|
| `pass` | 0 | nothing blocks; findings may still show |
| `block` | 1 | a rule refused the work, or an error |
| `human` | 2 | a person must decide |
| `blocked-external` | 3 | something outside failed (the agent's quota, the forge): never a verdict on the work |

- **A finding** has a rule, a place, a message and a level: `block` (when
  none is said) blocks; `warn` and the others only tell.
- **`enforce`** in the config lowers a rule to `warn` or `off`, never
  raises one ([warn before block](spec/role-outcome.md#warn-before-block)).
- A command misused exits 64.

## The agent, the forge

- **The agent is your choice**: `none`, `claude` (or
  `claude:<model>@<effort>`), or any command as `cmd:<command>`. A role
  asks for a tier (`light`, `standard`, `frontier`) and an effort, not a
  model ([install](install.md#3-the-agent-your-choice)). Claude Code is
  the only agent built in; `cmd:` runs any other.
- **With `--ai none`**, every check still runs and still blocks; what
  needed judgement goes to a person, and the role says what it skipped.
- **The forge** is where workline writes comments, issues and merge
  requests: `github` (through `gh`), `gitlab` (its API), `local` (files
  kept in the clone, [the line with no forge](local-line.md)) or `none`.
- **A doc names its code** in a header (`sources`) with the commit it was
  last `checked` against; a change to that code makes it **suspect**
  until someone reads it again; a derived block
  (`<!-- workline:derive name -->`) is a fact regenerated from the code
  ([documentalist](../roles/documentalist/README.md)).

## People

- **People state the need and accept the result**; workline never
  approves.
- **With the project's [merge policy](engine/merge-policy.md)**, a person
  accepts a merge request with the label `workline:accepted`, and
  `workline follow` turns the forge's auto-merge on; the policy also says
  what merges with no label. Without a policy, the person merges.
- **What a role cannot settle** is written where a person looks (an
  issue, a comment, a label), with what to do.
- **A question** the product owner asks waits for its answer as long as
  its [autonomy level](autonomy.md#what-each-level-changes) says, then
  becomes an assumption written on the issue.
- **A parent**, a need split into issues, is accepted by a person, who
  closes it, from what its parts delivered.

## Where each role runs

The same role behaves the same everywhere; only what starts it, the agent
at hand and how its proposals are applied differ. Each command, from any
trigger: [triggers](triggers.md); the CI jobs: [CI](ci.md#the-jobs).

**Your machine**
- `git commit`: the committer; your agent rewrites a refused message,
  30 s at most.
- `git push`, once `workline init` routes it: the committer; the
  documentalist lists the docs made suspect, no agent.
- `workline review`: the reviewer, before you push; `--spec <file>` or
  `--issue <n>`, on a spec before it is built.
- `workline docs`: the documentalist fixes the docs made suspect; you keep
  or drop each fix.

**The merge request**
- **Each push** (on GitHub, marked ready too): the committer, the
  documentalist, your gates; the reviewer and the inspector, opt-in.
  Each finding shows beside its line, with one summary
  ([what a job shows](ci.md#what-a-job-shows)); the documentalist asks
  its agent once, when the merge request is ready.
- **A fork's**: judged with no agent; on GitHub a comment, on GitLab
  nothing.
- **A release tool's** (release-please…): like any other; the docs
  never hold it, but an issue labelled to hold the release, or a red
  main, does
  ([what holds a release](release-holds.md)).
- **A role's own**: the tester answers an objection on its Draft; the
  developer fixes the review of its pull request.

**main**
- **After each merge** (`workline route main`): the merge request's gates,
  every finding kept as the next base, then the documentalist on the whole
  repository, no agent; they keep one issue up to date.
- **Gardening** (`workline route schedule`): the documentalist; the
  product owner, reviewer, tester and developer, opt-in. One merge request
  per task.
- **Each push to main** (`workline follow`): auto-merge for what a person
  accepted, no agent.
- **The weekly sample** (`workline sample`): the auditor; one issue, a
  comment a week, and a merge request undoing a wrong confirmation.
- **A release**: with each gardening, a dry run says what would hold it
  now; before your release tool tags (on GitLab, at a tag), its gates run
  and a non-zero exit holds it. workline cuts no release
  ([release](release.md)).

**The issues**
- Each state wakes its role ([above](#the-line-of-states)): the tester's
  tests come as a Draft, the developer's code as a pull request.
- `workline issues import <file>` turns a roadmap file into issues; the
  documentalist opens one when the code disagrees with a decision a doc
  records.

## Take only a part

workline is one binary with its roles inside; it needs git, and `gh` on
GitHub. Any pipeline can call one role and leave the rest:

```sh
workline run-role committer --event merge-request --ai none \
  --input range=origin/main..HEAD --json   # exit code: the verdict
workline gate release --json               # a gate of .workline/config.yaml
```

- **`--json`** gives the findings to whatever reads them.
- **The global hook** hands over to the hooks that were there before.
- **A role is a folder** (`role.yaml`, its prompts, `pre` and `post` in any
  language): replace one prompt in `.workline/roles/<role>/prompts/`, or
  run your own roles with `--roles <dir>`
  ([role contract](spec/role-contract.md)).
