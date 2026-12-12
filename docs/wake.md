---
sources:
  - internal/line/states/wake/wake.go#readTree
  - internal/line/states/wake/wake.go#readRole
  - internal/line/states/wake/wake.go#readForge
  - internal/line/states/wake/wake.go#isBug
  - internal/line/states/wake/wake.go#adrPath
  - internal/line/states/wake/wake.go#isADR
  - internal/line/states/wake/wake.go#roleFile
  - internal/line/states/wake/wake.go#isPrompt
  - internal/line/states/wake/wake.go#Window
  - internal/line/states/wake/wake.go#AreaFixes
  - internal/line/states/wake/wake.go#Label
  - internal/line/states/wake/wake.go#engineSource
  - internal/line/states/wake/wake.go#engineTests
  - internal/line/states/wake/wake.go#engineGlob
  - internal/line/states/wake/wake.go#commandGlob
  - internal/line/states/wake/wake.go#ruleCode
  - internal/line/states/wake/wake.go#command
  - internal/line/states/wake/wake.go#level
  - internal/line/states/wake/wake.go#Options
  - internal/line/states/wake/wake.go#git.mergePolicy
  - internal/line/states/stall/stall.go#Read
  - internal/line/states/stall/stall.go#DefaultHours
  - internal/forge/wake.go#github.Labelled
  - cmd/workline/wake.go#wakeCmd
checked: e2e165c2d
verified: agent:claude-code
---
# The wake

```mermaid
flowchart LR
  merge["<b>A merge</b><br/>to the default branch"] --> wake["<b>workline wake</b><br/>git and the forge<br/>no AI"]
  wake --> issue["<b>One issue</b><br/>edited in place"]
  issue --> person["<b>The person</b><br/>reads, steps back"]
```

After each merge, the wake prints where the line may be drifting
([ADR-0068 §8](adr/0068-the-line-steps-back-on-its-own-drift.md#8-the-wake-script-print-only)).

- **Print only**: it never fails a check, never holds a merge, never
  calls an agent. A trigger met exits 0.
- **Facts, not judgement**: each trigger is read from files and the
  forge, never from a title or a commit's type, which the judged choose.
- **Its limit**: a tripwire for honest drift; a mechanism hidden in
  existing code escapes it.

## The triggers

| Section | Printed when the merge… |
|---|---|
| Growth of the contract | adds or changes an ADR; adds a role, a setting of a role, a command, a rule code |
| Prompts that steer the line | changes a role's prompt (its words before → after), its `levels` table or its default level |
| Symptoms without cause | lands while one file is fixed by 3 merges in 14 days; an issue a merge closed is open again, or closed by two merges |
| Laundered needs | merges a merge request that closes no issue, an app's routine one left out |
| Nobody bypasses | merges a head without the App's `workline/accepted` (with a `merge:` policy); follows a change of the default branch's ruleset |
| Stalled pull requests | finds a developer's open pull request, a Draft too, whose head has not moved for `routing.stalled-hours` (12 by default), its verdict not a pass |
| The cord | finds the label `step-back` on an open issue or merge request |

- **A fix** is a merge closing an issue the forge labels a bug: `bug`,
  or a scoped one ending so (`type::bug`).
- **A prompt** is a Markdown file in a role's folder, `roles/<name>/`,
  its README and `docs/` left out.
- **The contract** is read as workline lays it out: `roles/*/role.yaml`'s
  `settings`, `{name: "…"}` under `cmd/`, `Rule: "…"` in Go. A project
  laid out otherwise gets its ADRs and the forge's triggers.

## More

- [The wake's issue](wake-issue.md): one issue, edited in place, each
  trigger kept 7 days, the cord, what was not read.
- [Running the wake](wake-run.md): the command, its job on GitHub,
  and GitLab.
- [The wake's cost](wake-cost.md): no agent, a few forge reads.
