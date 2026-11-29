---
type: reference
sources: []
status: draft
---
# Role contract — v1 (draft)

A role is one job on the line: it takes a precise input, produces a precise output,
and hands over. This document defines what a role is, so that any engine, on any
machine, can run it the same way. The engine is replaceable; this contract is not
(ADR-0001).

A service the engine consults is not a role: the judge has no event, no
input nor output of its own ([ADR-0070, amended](../adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#amendment-2026-11-20-the-judge-is-an-engine-service)).

The contract is split into pages, each judged against its own sources:

- [Layout and origin](role-contract-layout.md): the [layout](role-contract-layout.md#layout)
  of a role's folder, its `pre` and `post`, and
  [where roles come from](role-contract-layout.md#where-roles-come-from).
- [`role.yaml`](role-contract-role-yaml.md): the file that declares a role, and
  what is [not built yet](role-contract-role-yaml.md#not-built-yet).
- [Facets and shared skills](role-contract-facets.md): what the AI reads
  ([facets](role-contract-facets.md#facets)), and the methods several roles
  share ([shared skills](role-contract-facets.md#shared-skills)).
- [One run: check, prepare, propose](role-contract-run.md): steps 1 to 3 of
  [one run](role-contract-run.md#one-run), in parts and with a judge.
- [One run: check, apply, again](role-contract-apply.md): steps 4 to 6, and the
  caps on tokens, on the wait and on turns.
- [Resuming, scripts and exit codes](role-contract-exits.md):
  [when apply stops half-way](role-contract-exits.md#when-apply-stops-half-way),
  what a role's scripts are given, their
  [exit codes](role-contract-exits.md#exit-codes), and
  [what a run produces, and adapting a role](role-contract-exits.md#what-a-run-produces-and-adapting-a-role).

What a run ends with is in [role-outcome.md](role-outcome.md); how a project
tunes a role is in [role-adapting.md](role-adapting.md).
