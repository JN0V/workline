---
sources:
  - docs/usage.md#commands
  - docs/usage.md#options-of-run-role-and-route
  - docs/usage.md#exit-codes
  - docs/exit-codes.md
  - docs/config.md#keys-agent-roles-gates-merge
  - docs/config.md#keys-routing-packs
  - docs/config.md#your-own-config
  - docs/overview.md#the-line-of-states
  - roles/tester/docs/curator.md
checked: c729195e
verified: agent:claude-code
---
# What 1.0 keeps stable

What you can build on through every 1.x release, and what to read again
when you upgrade.

## Stable until 2.0

A change that breaks one of these waits for 2.0:

| What | Where each is listed |
|---|---|
| The documented commands and their options, but those marked [experimental](#may-change-in-any-1x) | [usage](usage.md#commands), and the page it links for each command |
| The exit codes | [exit codes](exit-codes.md) |
| The configuration's keys | the project's: [agent, roles, gates, merge](config.md#keys-agent-roles-gates-merge) and [routing, packs](config.md#keys-routing-packs); [your own](config.md#your-own-config) |
| The names of the labels | [below](#the-labels) |

## May change in any 1.x

- **The contract to write a role**: [the role contract](spec/role-contract.md).
  A role of your own may need a change at an upgrade.
- **What `--json` prints**: its fields, on every command. A script that
  needs only the verdict reads the exit code.
- **The CI templates**: copy them again at each upgrade
  ([GitHub](install/github.md#upgrading),
  [GitLab](ci-gitlab.md#1-include-the-template)).
- **The roles' words, their judgement and their models**: what a comment
  says, what a role finds or decides, which model it asks.
- **What is marked experimental**: today the tester's curator, that is
  `workline test measure`, `workline test curate`, their settings and
  their CI jobs ([the curator](../roles/tester/docs/curator.md)).
- **Each role's own settings**, under `roles.<role>.settings`: the key
  `settings` holds, what it holds may change.

What neither list names, the environment's variables for one, is not
promised.

## The labels

| Label | What it says |
|---|---|
| `workline:to-refine`, `workline:needs-tests`, `workline:ready`, `workline:developing`, `workline:blocked` | an issue's state ([the line of states](overview.md#the-line-of-states)) |
| `workline:accepted`, `workline:accepted-whole` | your yes ([merge policy](engine/merge-policy.md#what-it-does)) |
| `workline:proposed`, `workline:draft`, `workline:parked` | an issue that waits on you, holds a draft, or is set aside ([the product owner](../roles/product-owner/docs/outputs.md#the-comment-and-the-labels), [your answers](../roles/product-owner/README.md#how-you-answer)) |
| `workline:priority/1` to `workline:priority/4` | an issue's priority, where the project has no scale of its own ([priority](../roles/product-owner/docs/priority-and-effort.md)) |
| `workline:size/large`, `workline:size/x-large` | an issue allowed to be bigger ([an issue too big](troubleshooting-limits.md#an-issue-too-big)) |
| `workline:needs-repro` | a bug the tester could not reproduce ([how](../roles/tester/docs/proof-kinds.md#a-bug-not-reproduced)) |
| `workline:obsolete` | an issue to close unless someone objects, off by default ([how](../roles/product-owner/docs/tracking.md#off-by-default)) |
| `workline:hold-release` | the release waits for this issue ([what holds a release](release-holds.md#what-holds-it)) |
| `workline:candidate` | a release candidate's issue ([the release candidate](release-candidate.md#the-flow)) |
| `step-back` | read this at the next merge ([the wake](wake-issue.md)) |
| `needs-triage` | an issue a role opened on its own finding, for a person or the product owner to take up ([opening issues](../roles/product-owner/docs/run-people.md#opening-issues)) |
| `documentalist-step-0` | the weekly sample found a doc wrongly confirmed ([the sample](commands.md#workline-sample)) |

On GitLab, `workline::accepted`, `workline::accepted-whole` and
`workline::proposed` take two colons.
