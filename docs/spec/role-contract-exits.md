---
type: reference
sources: [internal/engine/engine.go]
verified: agent:claude-code
checked: faa99b1e2
status: draft
---
# Role contract — resuming, scripts and exit codes

Part of the [role contract](role-contract.md): how an apply stopped half-way resumes, what a role's scripts are given, and what their exit codes mean. The engine sets them and reads them in `internal/engine/engine.go` (`Resume` for `workline apply <run-dir>`).

## When apply stops half-way

Writes to git and to a forge are not transactional: a comment can be posted and
the label call fail. So every intention is applied idempotently — a label that
is already there, a comment carrying the run's marker, a comment on a line
whose key an open thread holds, a merge request already
open from the branch (updated, not opened again), the commits a stopped run left on
the role's branch (pushed as they are, `already-committed`: nothing new to commit) all
count as done — and `workline apply <run-dir>` resumes a
run from `out/run.yaml`, with the evidence of the original run, without calling
the agent again.

Scripts receive `WORKLINE_RUN_DIR`, `WORKLINE_EVENT`, `WORKLINE_AI` (the agent
name or `none`), `WORKLINE_AI_WAITS` (`ready` on a draft: given the input
`draft=true`, the engine sets the agent it would give aside, `WORKLINE_AI`
`none`, and the result says so, `ai-waits`, ADR-0050; `night` so too, on
a release tool's merge request run on `merge-request`, for a role that
runs on `release`), `WORKLINE_ROLE`, `WORKLINE_BIN` (the engine running them,
for a role's own script to call; a shipped role's built-in code runs
with no such call), `WORKLINE_ROLES_DIR`
(the folder the role was taken from, where its siblings are),
`WORKLINE_FORGE` (the
configured forge, when one is set), `WORKLINE_TARGET`
(`merge-request:12`, `issue:3`) when a forge and a target are given, and
`WORKLINE_OPEN_MERGE_REQUESTS`, how many of the role's merge requests are
open, and `WORKLINE_OPEN_MERGE_REQUEST_TASKS`, their tasks (each branch, the
role's prefix cut, separated by spaces), when the run opens one (ADR-0006,
0013). The tasks an earlier round of the same run proposed and did not open
yet (`--no-apply`) are counted among them, and also given alone in
`WORKLINE_PROPOSED_TASKS`. `in/waiting.yaml` then names, for each of those
tasks, the files its change touches: an open one's branch from where it
left the commit judged, fetched from `origin` (the clone's own branch for
a forge kept there); an earlier round's, the files its patches name. A
branch that cannot be read leaves its task out, said
(`merge-request-unread`, a warning; ADR-0013, amended 2026-10-14).
`in/held.yaml` names, by number, the files each other open merge request
of the repository changes, a fork's left out: the documentalist leaves
those docs to it (ADR-0051). On a merge request a release tool opened (its
branch one of `release.branches`), every role is told the branch,
`WORKLINE_RELEASE_BRANCH`: the reviewer leaves the versions the tool bumps
(#384). `workline follow --gardening`, after gardening applies, rebuilds the
role's merge requests on their base as it moves, or closes those with
nothing left to merge (ADR-0034, amended). A task's branch a person committed to is never force-pushed over
(`not-proposed`, ADR-0034 amended).

None of these reaches the project's commands a script runs, its tests,
its checks or the agent (`forge.LineEnv`;
[the line's own](../environment-roles.md#the-lines-own), #953).

## Exit codes

| Code | `pre` | `post` |
|---|---|---|
| 0 | continue | pass |
| 1 | error | block |
| 2 | — | a human must decide |
| 3 | an outside service failed (auth, quota, network); a verdict it wrote keeps its findings | same |
| 10 | no question for the agent: stop; a verdict `pre` wrote is final, none means pass | — |

Anything else is an error. An error is loud and blocks; it never passes.

## What a run produces, and adapting a role

The verdict, how hard its rules bite, the intentions catalogue, staying on the
task and running with no AI are in [role-outcome.md](role-outcome.md). Settings,
the levels for adapting a role to a project, and how defects become guards are
in [role-adapting.md](role-adapting.md).
