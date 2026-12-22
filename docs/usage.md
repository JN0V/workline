---
sources:
  - cmd/workline/cli.go#init
  - cmd/workline/cli.go#dispatch
  - cmd/workline/cli.go#topHelp
  - cmd/workline/cli.go#parseFlags
  - cmd/workline/cli.go#misuse
  - cmd/workline/main.go#runRole
  - cmd/workline/main.go#exitFor
  - internal/runner/agent/agent.go#ErrUnavailable
  - internal/runner/agent/agent.go#Refused
  - defaults/ci/github/workline-develop.yml#jobs.reconcile
  - internal/runner/agent/claude.go#claude
  - internal/runner/agent/claude.go#claudeTier
  - internal/runner/agent/claude.go#claudeEffort
  - internal/runner/agent/claude.go#claudeSession
  - internal/runner/agent/claude.go#claudeEnv
  - internal/runner/agent/claude.go#withoutTokens
  - internal/base/mask/mask.go#Tokens
  - internal/runner/agent/command.go#command.Propose
  - internal/forge/forge.go#Open
  - roles/auditor/code/sample.go#Options
checked: bf0254ca8
verified: agent:claude-code
---
# Using workline

The commands, their options and exit codes.
What a role does is on its page ([the roles](overview.md#the-roles)); the files, the
settings and the variables, in [config.md](config.md).

## Help

- `workline --help`: every command, one line each (`hook`, `builtin`:
  internal); `workline <command> --help`, or `workline help <command>`:
  its usage and options; exit 0.
- An unknown command is named, with a pointer to `workline --help`:
  exit 64.
- A bad option or value is named, then the command's usage, on
  stderr: exit 64.

## Commands

Each in detail: [the commands](commands.md),
[the commands that do the work](commands-work.md), and
[install](install.md) for those that set up.

### Run the line and its roles

| Command | Does |
|---|---|
| [`workline run-role <role> --event <event>`](commands.md#workline-run-role) | runs one role on an event: prepare, propose, judge, apply |
| [`workline route <event>`](commands.md#workline-route) | runs the steps routing names for the event, in order |
| [`workline apply <run-dir>...`, `--line <file>`](commands.md#workline-apply) | applies runs judged with `--no-apply`, or resumes a run stopped while applying |
| [`workline review`](commands-work.md#workline-review) | the reviewer reads this branch before you push, or a spec before it is built |
| [`workline gate <name>`](commands.md#workline-gate) | runs a gate declared in `.workline/config.yaml` |
| [`workline test check --base <ref>`](commands-work.md#workline-test) | the tester's check: each test the change adds fails on the base, read from the test runner's JUnit report |
| [`workline test write --issue <n>`](commands-work.md#workline-test) | the tester writes a ready issue's tests, opened as a Draft |
| [`workline test answer --merge-request <n>`](commands-work.md#workline-test) | the tester answers an objection to one of its tests: kept, or rewritten |
| [`workline test measure`, `test curate`](commands-work.md#workline-test) | experimental: the tester's curator measures the test corpus; curate weighs it against its history |
| [`workline develop`](commands-work.md#workline-develop) | the developer takes the first ready issue nobody took and claims it; `--merge-request <n>`: a review round on its pull request; `--bounds`: checks its files against its issue's bounds |

### The backlog, the docs and main

| Command | Does |
|---|---|
| [`workline item ready <id>`](commands-work.md#workline-item-ready) | moves a work item to `ready`, once its sections are written |
| [`workline issues`](commands-work.md#workline-issues) | reads and writes the issues kept in the clone (`forge: local`): `list`, `show`, `open`, `label`, `comment` |
| [`workline issues import <file>`](commands-work.md#workline-issues-import) | turns a roadmap or backlog file into the forge's issues |
| [`workline docs`](commands.md#workline-docs) | judges the docs made suspect since they were last judged; you review each change |
| [`workline sample`](commands.md#workline-sample) | the week's sample of every role's acts, one in ten per role and kind, the docs the documentalist passed among them, each read again; `--apply` writes it to the forge |
| [`workline size`](commands.md#workline-size) | the normal size of an issue here, measured from the line's records, kept in one comment |
| [`workline wake`](wake.md) | after a merge, prints where the line may be drifting, with no AI; `--issue` keeps it in one issue |
| [`workline tick`](tick.md) | lists the line's jobs due now, each with why, with no AI: what a regular wake starts |
| [`workline follow`](commands-follow.md) | turns auto-merge on for what a person accepted, with the [merge policy](engine/merge-policy.md); `--gardening`: rebuilds the roles' merge requests on their base's new tip |

### Set up

| Command | Does |
|---|---|
| [`workline hooks install --global`](install.md#every-commit-checked) | installs the git hooks for every repository (`--repo`: this one); `uninstall` removes them |
| [`workline setup`](install.md#2-set-the-machine-up) | sets workline up on this machine, asking what to enable |
| [`workline init`](install.md#5-adopt-a-repository) | adopts this repository |
| [`workline doctor`](install.md#what-doctor-checks) | says what is set up and what is missing |
| [`workline version`](install.md#1-the-binary) | the engine's version |

## Options of run-role and route

| Option | |
|---|---|
| `--repo <dir>` | the repository (default: here) |
| `--ai <agent>` | the agent: `none`, `claude`, `cmd:<command>`… ([below](#the-agent)) |
| `--input name=value` | an input for the role (`route`: for every step), repeatable |
| `--input-file name=path` | `run-role` only: an input read from a file, written back by the intention that targets it |
| `--forge <forge>` | where issues and merge requests live ([below](#the-forge)) |
| `--target issue:<n>` / `merge-request:<n>` | where comments and labels go |
| `--branch <name>` | the branch the `--target` merge request comes from ([below](#writing-to-a-merge-request)) |
| `--scope <glob>` | a path the task is about, repeatable |
| `--no-apply` | judge, then stop; apply later with `workline apply` |
| `--open-merge-request` | puts what the patches write in a merge request of its own ([below](#writing-to-a-merge-request)) |
| `--roles <dir>` | a folder of roles used instead of the shipped ones (or `WORKLINE_ROLES`) |
| `--sarif <file>` / `--code-quality <file>` | also write the findings for GitHub's code scanning (SARIF) or GitLab's Code Quality ([role outcome](spec/role-outcome.md)) |
| `--summary <file>` | also add what a CI job's page shows ([below](#the-jobs-summary)) |
| `--json` | print the result as JSON |

`route` takes more, for CI jobs (`--gates-only`, `--verdict`,
`--dry-run`…): [workline route](commands.md#workline-route), or
`workline route --help`.

### The agent

- `none`, `claude`, or `claude:<model>@<effort>` to force a model, an
  effort (`none`, `low`, `medium`, `high`, `xhigh`, `max`), or both,
  whatever the role asks: `claude:opus@high`. `claude` alone calls the
  exact models your workline release names
  ([which](spec/model-grid.md#the-models-a-release-names)); an alias you
  name (`opus`) follows your Claude Code.
- `cmd:<command>`: any other agent ([another agent](#another-agent)).
- Default: the project's `ai`, then yours ([config](config.md)).
- `claude` runs Claude Code headless, outside the repository, with no
  tools, so the project's `CLAUDE.md` is not loaded; a role that edits
  code (the developer's) gives it a worktree and the tools to work in it
  ([its agent](../roles/developer/docs/agent.md#claude)).
- `claude` gets your environment without the variables a Claude Code
  session exports (`CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`…): started
  from a session, a commit's hook included, the call would run as its
  child, at twice the tokens ([measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/claude-session-env.md)).
  They are dropped even when you set one (`CLAUDE_EFFORT`). Your login
  (`CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY`…) and other settings
  pass.
- **No agent gets a forge token**: `claude` and `cmd:` are called
  without `GH_TOKEN`, `GITHUB_TOKEN`, `GITLAB_TOKEN`, CI's job token, the
  App's key or the signing key; the engine writes to the forge, the
  agent proposes.

### The forge

- `github`, `gitlab`: their tokens and hosts in
  [config](config.md#environment).
- `local` keeps issues and merge requests in the clone, never pushed
  (`workline issues` reads them).
- `none`: what needs a forge is refused, and says so.
- Default: the project's `forge` ([config](config.md)).

### Writing to a merge request

- **`--target merge-request:<n>`**: comments and labels go there; what
  a role writes there:
  [ADR-0051](adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr).
- **`--open-merge-request`**, with a forge: what the patches write goes
  on a branch of the role, with a merge request opened for it
  ([ADR-0006](adr/0006-gardening-opens-one-merge-request-per-task.md)).
  How that branch follows its base:
  [ADR-0034, amended](adr/0034-the-release-fix-follows-its-base.md#amendment-2026-10-12-gardenings-merge-requests-follow-too-or-are-closed).
- **`--branch`**: for a job that does not ask the forge; default: the
  forge says.

### The job's summary

- **`--summary <file>`**: a summary of the run added to the file, for a
  CI job's page (GitHub's `$GITHUB_STEP_SUMMARY`)
  ([ADR-0035](adr/0035-the-engine-writes-the-jobs-summary.md)).
  - Markdown, or HTML for a file named `.html`.
  - Added to, never overwritten, so a judging then an applying job write
    one page. Repeatable.

## Another agent

`cmd:<command>` makes any command the agent: another provider's CLI, or a
wrapper around your own. It runs with `sh -c`, outside the repository:

- it gets your environment, a Claude Code session's variables included,
  the forge's tokens left out;
- its input is the prompt: first the part every call of the role
  shares, then the task; a wrapper may cache the first part;
- `WORKLINE_TIER` and `WORKLINE_EFFORT` say what the role asks (`light`,
  `standard`, `frontier`; `none` to `max`), for it to pick its model;
- its output is the answer: the role's proposals, in YAML;
- it may write what answered, in YAML, to the file `WORKLINE_CALL` names:
  `model`, `tokens-in`, `tokens-cached`, `tokens-out`, `cost-usd`, and
  `turns` for an agent that loops;
- where a role checks the code out for it (the developer's), it runs in
  that worktree, its path in `WORKLINE_WORKTREE`: it edits the files in
  place, and what it says beside its edits never fails the call; its
  caps in `WORKLINE_MAX_SECONDS` and `WORKLINE_MAX_TURNS`, its process
  group killed past its time
  ([the caps](../roles/developer/docs/proof.md#the-caps));
- a non-zero exit, or no answer within the role's `model.timeout`, counts
  as an agent out of reach, as a used-up quota does: the run ends
  `blocked-external` if the role cannot pass without it.

A script of your own, or Claude Code run this way:

```sh
--ai 'cmd:~/bin/my-agent'
--ai 'cmd:echo "model: haiku" > "$WORKLINE_CALL"; claude -p --model haiku --tools ""'
```

## An agent out of reach

Its quota spent, a timeout, its login refused: the run ends
`blocked-external`, exit 3.

- **Its login refused** (a 401: the token is wrong or expired): the
  run asks the agent nothing more, whatever it had left to do, and
  ends `blocked-external` even where the rules alone would pass. At
  your commit, the hook still goes on where the rules pass, the
  refusal said.
- **In the develop workflow on GitHub**, the job fails at its step
  `The agent out of reach`, its error annotation naming the cause in the agent's words
  (`API Error: 401 Invalid bearer token`); nothing is written on the
  issue. The forge's notice of a failed run tells you.
- **Its next try**: the next reconcile, hourly, starts one run only,
  one that asks the agent: a review round due first, else the first
  issue due whose step does. The others are said waiting in its
  summary, the tester's answers and the issues whose run asks no agent
  included: such a run starts the issue's next step at once, which
  may ask the agent. A token set right resumes the line with nothing
  else to do: that run passes, and the reconcile after it starts them
  all.
- **An issue whose run failed** between two reconciles, whatever the
  cause, is skipped by the next one; the one after starts it.

## Exit codes

| Code | Status |
|---|---|
| 0 | `pass` |
| 1 | `block`, or an error |
| 2 | `human`: a person must decide |
| 3 | `blocked-external`: something outside failed (an agent's quota, its login…), never a verdict on the work |
| 64 | the command was misused |

Misuse exits 64, never 2, which says `human`; asking for help exits 0.

## Before a push

What the `pre-push` hook runs, and asking before each push:
[before a push](install.md#before-a-push).
