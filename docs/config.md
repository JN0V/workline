---
sources:
  - internal/runner/role/config.go#config
  - internal/runner/role/config.go#CheckConfig
  - internal/runner/role/config.go#Retired
  - internal/runner/role/config.go#asWritten
  - internal/runner/role/role.go#ProjectConfig
  - internal/runner/role/role.go#LoadProjectConfig
  - internal/runner/role/role.go#Role.MergedSettings
  - internal/runner/role/config.go#Role.Unread
  - internal/runner/role/role.go#Role.Enforcement
  - internal/base/verdict/verdict.go#Levels
  - internal/runner/role/personal.go#Role.WithPersonal
  - internal/runner/run.go#run
  - internal/runner/call.go#callAgent
  - internal/runner/run.go#personalSettings
  - internal/runner/engine.go#keepRuns
  - internal/runner/engine.go#newRunDir
  - internal/runner/tally.go#TallyFile
  - cmd/workline/main.go#personal
  - cmd/workline/main.go#hookCmd
  - internal/machine/hooks/approve.go#Push.channels
  - internal/runner/agent/prompt.go#facetDirs
  - internal/runner/agent/seen.go#Seen
  - internal/forge/forge.go#Open
  - internal/forge/local.go#Local
  - internal/forge/local.go#Local.StateOf
  - internal/forge/local.go#InCI
  - internal/forge/local.go#Local.writable
  - internal/line/issue/work/work.go#Path
  - internal/base/release/release.go#Branches
  - internal/base/release/release.go#Tags
  - internal/line/states/routing/routing.go#Load
  - internal/line/states/routing/routing.go#Config.StopsAtFirst
  - defaults/routing.yaml#fail-fast
  - defaults/routing.yaml#max-handoffs
  - defaults/routing.yaml#wip
  - defaults/routing.yaml#stale
  - defaults/routing.yaml#revisit
  - defaults/routing.yaml#budgets
  - internal/line/states/stall/stall.go#DefaultHours
  - internal/line/states/routing/timed.go#checkTimed
  - roles/committer/role.yaml#settings.subject-chars
  - roles/committer/role.yaml#settings.rewrite
  - roles/committer/role.yaml#personal
  - roles/documentalist/role.yaml#settings.derive
  - roles/documentalist/role.yaml#settings.history
  - roles/documentalist/role.yaml#settings.versions
  - roles/documentalist/role.yaml#settings.language
  - roles/documentalist/role.yaml#settings.whole-chars
  - roles/reviewer/role.yaml#settings.ai-findings
  - roles/reviewer/role.yaml#settings.judge-lines-max
  - roles/reviewer/role.yaml#settings.diff-alone
  - roles/reviewer/role.yaml#settings.spec-rounds
  - roles/reviewer/role.yaml#settings.specs-per-run
checked: e81df7b34
verified: agent:claude-code
reader: ce73d8d5f995
---
# Configuration

Everything workline reads besides its options: the project's
`.workline/config.yaml`, your own config, the files it keeps, and the
variables. The commands and options: [usage.md](usage.md).

## Which agent, which forge

**Which agent answers**, first found wins: `--ai` on the command line;
`WORKLINE_AI` (the git hooks); the project's `ai`; yours; else `none`.
**Which forge**: `--forge`, else the project's `forge`, else `none`.
**A role's settings**: the role's defaults (its `role.yaml`, listed on
the role's page ([all the roles](overview.md#the-roles))), the listed
[packs](packs.md), its [autonomy](autonomy.md) level, then the
project's `settings`.

## Keys: agent, roles, gates, merge

The keys of `.workline/config.yaml`, in two tables.

| Key of `.workline/config.yaml` | Holds |
|---|---|
| `autonomy` | each role's level unless it sets its own; not the merge's ([autonomy](autonomy.md)) |
| `ai` | the project's agent: `none`, `claude`, `claude:<model>@<effort>`, `cmd:<command>` |
| `forge` | `github`, `gitlab`, `local`, `none` (default) |
| `roles.<role>.settings` | the role's settings, merged into its defaults |
| `roles.<role>.enforce` | `<rule>: block \| warn \| off`, per rule |
| `routing.events` | `<event>: [role, gate:<name>, …]`, replacing the shipped line event by event |
| `routing.fail-fast` | `<event>: false` runs every step of the event, the worst verdict standing, a refused proposal said, not failed; true unless set, but on `schedule` and `main` ([ADR-0037](adr/0037-the-schedule-runs-every-step.md)) |
| `routing.handoffs`, `routing.max-handoffs` | which role may hand over to which, and how many times ([routing](spec/routing.md)) |
| `routing.budgets` | `<moment>: <seconds>`, each moment's wait budget; over it, the summary says so, never a block ([routing](spec/routing.md#each-steps-seconds-a-moments-budget)) |
| `gates.<name>` | `criteria`, `checks` (`id`, `run`, `output`, `max`, `optional`, `timeout`, `fix`; on a merge request `new`, `base-timeout`, `config`), `enforce` ([gates](spec/gates.md)) |
| `repos.<name>` | `url`, `branch`: other repositories docs may name ([multi-repo](spec/multi-repo.md)) |
| `release` | `branches` (the release tool's), `tags` (`v*`) |
| `merge` | `autonomy: cautious`: the forge merges what a person accepted; `normal`: workline's own routine work too, a reproduced bug's fix among it, with no yes; `enterprising`: the developer's features and tasks too, a person's yes on the milestone's [release candidate](release-candidate.md); `alone: [reader]`: the reader's rewordings too; `alone: [contributor]`: a person's pull request reviewed on its head too ([merge policy](engine/merge-policy.md)); off unless set |

## Keys: routing, packs

| Key of `.workline/config.yaml` | Holds |
|---|---|
| `routing.states`, `routing.max-hops`, `routing.reconcile-max` | the line of states, its hop cap, the reconciler's steps a run ([routing](spec/routing.md#the-line-of-states)) |
| `routing.wip` | `<state>: <issues>`, a state's WIP number, laid over the shipped `ready: 5`: past it, the product owner weighs each issue that would go there; `0` lifts it ([room in the next state](spec/routing.md#room-in-the-next-state)) |
| `routing.revisit` | the days a blocked issue waits, nothing new on it, before the product owner reads it again; `7` shipped, `0` never ([blocked, read again](spec/routing.md#blocked-read-again)) |
| `routing.stalled-hours` | the hours a developer's pull request keeps its head, its verdict not a pass, before the wake and the reconcile say it stalled (`12`; `0`, never; [the reconciler](spec/routing.md#the-reconciler)) |
| `routing.stale` | `<state>: <days>`, a state's age, laid over the shipped `ready: 30`, `tests: 14`: past it, with code gone from its Scope, the product owner judges whether it is stale; `0` lifts it ([staleness](spec/routing.md#staleness)) |
| <a id="routing-budgets"></a>`routing.budgets` | `<moment>: <seconds>`, a wait budget, laid moment by moment over the shipped `commit: 1`, `commit-rewrite: 30`, `push: 5`, `first-result: 60`, `verdict: 180`, `ready-review: 600`, `queue: 60`; a run over it says so in its summary and names the step that took the time; it never blocks |
| `routing.timed` | `<job>: {at: <cron>}`, `{gap: <minutes>}` or `off`: when [`workline tick`](tick.md#the-times) lists a timed job; at or gap, never both |
| `packs` | the [language packs](packs.md) every role reads, as `[go, kotlin-gradle]`; written by `workline init` |
| `gitlab.bots` | usernames GitLab does not name bots that are: the service account or line account holding workline's token; its comments, labels and reactions are a bot's, never a person's ([why](ci-gitlab.md#what-the-template-does)) |

## `.workline/config.yaml`

### An example

A commented example of every key, and what its comments point to: [a config example](config-example.md).

### What blocks

- **A key the engine does not know**, with its line: an ignored setting is
  one someone believes in and nothing applies.
- **A level the top-level `autonomy` does not know**, the levels named.
- **A level `merge:` does not know**, the levels named; in `alone`, a
  kind other than `reader` or `contributor`, or `alone` at `cautious`.
- **`task` in `merge.alone`, or `merge.shadow`**: removed on 2026-12-14,
  the message naming
  [ADR-0073's amendment](adr/0073-a-task-that-changes-no-behaviour-may-merge-alone.md#amendment-2026-12-14-task-merges-by-the-judge-removed);
  a task waits for a person's yes.
- **A role retired**, named in `roles:` or `routing:`: the release manager
  is gone, and the message names the release tool to use instead
  ([ADR-0017](adr/0017-the-release-manager.md)).
- **A value YAML reads otherwise than written** — a leading zero
  (`0123456`, octal), an `e` between digits (`1234e56`, a float) — saying
  to quote it. A commit written unquoted is a number to YAML when all
  digits (`after: 7515148`): a setting naming a commit reads it as written.

### How settings merge

A project's `settings` for a role are merged into the role's at every
depth; a list replaces the default whole, a `null` removes it
([role-adapting.md](spec/role-adapting.md#settings)).

A setting the role does not read, old or mistyped, is said once by
each of its runs (`setting-gone`, a warning), by its path
(`roles.reviewer.settings.parts-max`), and the run goes on without it:
one its `role.yaml` declares in neither `settings` nor `levels`, inside a
setting whose keys the role names too (`acts.<kind>.max`). So are the
settings of a role that does not exist, the roles that do named.

## Your own config

`~/.config/workline/config.yaml` (macOS: `~/Library/Application
Support/workline/config.yaml`), what you want wherever you work:

| Key | |
|---|---|
| `ai` | your agent when a project does not say (`workline setup` writes it) |
| `approve-push` | `true`: you approve each push (off by default, [ADR-0011](adr/0011-the-review-is-on-the-merge-request-not-the-push.md)) |
| `approve-push-via` | where you are asked, in order: `terminal`, `editor`, `dialog` |
| `roles.<role>.settings` | what a role lets you set for yourself (`personal` in its role.yaml; the committer's `rewrite`, `ai-max-seconds`, `internal-codes-allow`): a value wins over the project's, a list adds to it; a project's `ai: none` still keeps every agent away; any other setting, or one of another kind than the role's, is said and left out |

Beside it, in the same folder: `allowed-identities` (one address pattern a
line, for the committer), `gitleaks.toml` (your forbidden terms, as gitleaks
rules) and `roles/<role>/<facet>` (your own facets; on macOS,
`~/.config/workline/roles/` is read too, after it).

## Files

Where workline keeps its files, and what a local issue holds: [the files](config-files.md). Runs are kept as [below](#runs).

### Runs

Runs are kept in `.git/workline/runs/` (the last
<!-- workline:derive runs-kept -->50<!-- workline:end -->), never in the working tree. Each holds:

- each agent call with what it cost, in `out/calls.jsonl` (a judge's too,
  when `pre` asked it; `for` names the part or the judge's question it
  answered);
- the agent's last answer as it came, in `out/agent-answer.txt`;
- each refused answer in `out/refused-<n>.yaml` (as it came:
  `out/refused-<n>-answer.txt`);
- the claims an accepted answer gave, judged and never applied, in
  `out/claims.yaml`.

An older run's folder is dropped, what its agent calls spent kept first:
one line a run in `tally.jsonl`, beside them, never pruned. The weekly
sample sums a week's tokens from both ([its tokens](weekly-sample.md#what-it-writes)).
In CI, a job's runs folder (`WORKLINE_RUNS_DIR`) goes with the job, its
artifacts short-lived; `workline sample --tally <file>` writes its runs'
lines for an artifact kept 8 days.


## Environment

The variables workline reads, the agent's credentials, and what a role's
`pre` and `post` receive: [the environment](environment.md).
