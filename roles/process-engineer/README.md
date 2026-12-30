---
sources:
  - roles/process-engineer/role.yaml
  - roles/process-engineer/prompts/instruction.md
  - internal/runner/inputs.go#readRuns
  - internal/runner/inputs.go#readIssues
  - internal/runner/issues.go#applier.openIssue
checked: 6564e655
verified: agent:claude-code
---
# Process engineer

```mermaid
flowchart LR
  reads["<b>Reads</b><br/>the CI runs of 7 days<br/>the open issues"]
  role(["Process engineer"])
  finds["<b>Looks for</b><br/>work done twice, loops<br/>repeated failures"]
  out["<b>Proposes</b><br/>two issues at most<br/>and a note"]
  person["<b>Sorted</b><br/>by the product owner<br/>or a person"]
  reads --> role --> finds --> out --> person
```

For people: what the role does and how to set it. The AI never reads this
file. All roles: [the overview](../../docs/overview.md#the-roles).

**Does**:

- reads how the line itself ran: every CI run of the last 7 days, counted by
  workflow, what started it and how it ended, with the start times of the
  rare ones and of those not ended green or skipped;
- reads the open issues' numbers, titles and labels;
- looks for work done twice, loops, failures that come back, jobs that
  stopped running;
- proposes at most two issues a run, each with its Need, the runs that
  prove it and its Validation; asks whether to replace a mechanism, not
  only fix it;
- says the rest in a note: what it saw once, what an open issue already
  covers, or that the week was quiet.

**Does not**:

- change anything that exists: no patch, no pull request, no setting, no
  comment on an open issue, but for one of the very same title (below);
- read the project's code, a run's logs, its cost or its tokens: it says
  what the records do not show, never guesses a number;
- read closed issues, nor another project than the one it runs on.

## Run it

```sh
workline run-role process-engineer --event schedule --forge github --ai claude --no-apply
```

- **With `--no-apply`**, nothing is written on the forge: the proposals
  stay on your machine, in `.git/workline/runs/<run>/out/intentions.yaml`.
- **To open them**: `workline apply <run-dir>`, the folder of that run.
  Without `--no-apply`, the run opens them itself.
- **An issue it opens** carries the label `needs-triage`, as any issue a
  role opens; one a role already opened under the same title is not opened
  again.
- **The exact title of an open issue you wrote**: the proposal lands on
  yours, as a comment and with `needs-triage`, and the product owner's
  notes on it are lost. Look at the titles before you apply.
- **Who decides on it**: the product owner sorts it like any other issue.
  At `autonomy: normal`, it may make it ready, and its fix may merge, with
  no person asked ([autonomy](../../docs/autonomy.md)).
- **An issue you refused may come back**: the role does not read closed
  issues. Under the very same title, it is not opened again; one closed as
  done gets one comment, saying it was found again.
- **The agent is your choice**: `none`, `claude`, or any command as
  `cmd:<command>` ([the choice](../../docs/install.md#3-the-agent-your-choice)).

## When, what it costs

- **When**: by hand, or on `schedule` once you add it to that line in
  `.workline/config.yaml` ([an example](../../docs/config-example.md));
  not routed as shipped. On that line it runs each time gardening does,
  which can be many times a day, not once.
- **In CI**: it reads the runs, so the `propose` job of the gardening
  workflow needs `actions: read` in its `permissions`; the shipped file
  does not grant it.
- **Forge**: GitHub only. On GitLab, or with no forge, the runs cannot be
  read and the run stops, saying so.
- **Without an agent**: nothing is proposed, and the run passes.
- **Cost**: one agent call a run, asked again once if its answer does not
  read or is refused.
- **Past the limits**: when a project has many, every run is still
  counted, but the start times of the most repeated ones and the oldest
  issues may be left out; the run says so. Of a kind that ended green many
  times, only the three names it repeats most are shown.
- **Status**: beta; [where it stands](docs/status.md).

## Settings

| Key | Default | |
|---|---|---|
| `issues-max` | `2` | issues a run opens at most; any past it is named, not opened |

Under `roles: {process-engineer: {settings: …}}` in `.workline/config.yaml`
([config reference](../../docs/config.md#how-settings-merge)).
