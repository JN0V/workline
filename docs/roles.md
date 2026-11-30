---
sources: [defaults/routing.yaml, roles/committer/role.yaml, roles/documentalist/role.yaml, roles/reviewer/role.yaml, roles/inspector/role.yaml, roles/product-owner/role.yaml, roles/judge/role.yaml, roles/auditor/role.yaml, roles/tester/role.yaml, roles/developer/role.yaml]
checked: e81df7b34
judged: d34fd75
verified: agent:claude-code
judged-in-parts: ca63666
---
# The roles

- **A role** holds one human role's job, reads only what it needs, and its
  checks work without AI; for now it may need an agent where working
  without one would make it rigid ([principles](PRINCIPLES.md)).
- **Its page** says what it does and does not do, its events, every
  setting with its default, what it writes, what it costs and where it
  stands: planned, beta or built, by
  [written criteria](adr/0036-a-roles-status-is-earned-by-written-criteria.md).
- **How far each goes alone** before a person is its level:
  [autonomy](autonomy.md).

| Role | Does | Runs on | Page |
|---|---|---|---|
| Committer | checks each commit's message, secrets and author | `commit-msg`, `pre-push`, `merge-request` | [committer](../roles/committer/README.md) |
| Documentalist | keeps the docs true to the code they name | `pre-push`, `merge-request`, `main`, `schedule`, `init` | [documentalist](../roles/documentalist/README.md) |
| Reviewer | says what a change, or a spec, breaks or leaves out; never approves | `review`, `spec`, `merge-request`, `schedule` and `issue` (opt-in) | [reviewer](../roles/reviewer/README.md) |
| Inspector | explains the findings a merge request adds to your gates; never their verdict | `merge-request` (opt-in), after the gates | [inspector](../roles/inspector/README.md) |
| Tester | writes the tests of an issue waiting for them from its scenarios, each proven red on the base, frozen to the builder | `issue`, `schedule` and `merge-request` (opt-in), an objection on its Draft, `workline test` | [tester](../roles/tester/README.md) |
| Developer | takes the first ready issue nobody took and writes its code within bounds, proves it on the project's tests, opens a pull request, ready or a Draft, and fixes its review | `workline develop`, `issue` and `schedule` (opt-in), a review or a red check on its pull request, its bounds on `merge-request` (opt-in) | [developer](../roles/developer/README.md) |
| Product owner | keeps the open issues true to the code and ready to build, proposing on each issue | `schedule` (opt-in), `import`, `issue` | [product owner](../roles/product-owner/README.md) |
| Auditor | re-checks a weekly sample of every role's acts | `workline sample` | [auditor](../roles/auditor/README.md) |

## Which role runs when

Which role runs on which event is the routing: `defaults/routing.yaml` as
shipped, changed in `.workline/config.yaml` ([config](config.md)).

- **By default**: `commit-msg` → committer; `merge-request` → committer,
  documentalist; `main`, after a merge, → the merge request's gates, then
  the documentalist ([how](main-after-merge.md)); `schedule` →
  documentalist; `release` → its gates only, never the docs.
- **`workline init`** routes `pre-push` to the committer and the
  documentalist; `--review` adds the reviewer to `merge-request`.
- **The reviewer after the product owner**, in `schedule` or at once on
  `issue`, reads each spec it refines before it goes ready
  ([a spec on the forge](../roles/reviewer/docs/spec-forge.md)).
- **The inspector after the gates** in `merge-request` triages what they
  found the change adds, apart from the verdict
  ([the inspector](../roles/inspector/README.md#set-it-up)).
- **Tests first**: where the tester is routed, an issue whose Validation
  names scenarios waits for the tester's Draft before the developer
  takes it
  ([the triggers](../roles/developer/docs/triggers.md#on-a-schedule)).
- **The line of states**: on `issue`, an issue's state label wakes its
  role, `workline:to-refine` the product owner, `workline:needs-tests`
  the tester, `workline:ready` the developer; an hourly reconciler
  catches what an event missed
  ([the line of states](spec/routing.md#the-line-of-states)).

## Behind the others

The **auditor** never runs on an event of its own: it re-checks, each
week, one in ten of every role's acts (`workline sample`,
[ADR-0046](adr/0046-the-auditor-re-checks-every-roles-acts.md)): the docs
the documentalist confirmed, the product owner's acts, the reviewer's
judged findings, the committer's rewrites, the tester's acts, the
developer's code, each against what it was done on.

The **judge** is not a role: it is a service the engine consults when a
role's check cannot answer a yes-or-no question (a reviewer's finding, a
closing as obsolete, a dispute in the weekly sample), from another context
or model than the one judged. Its prompts can be overridden in
`roles/judge/prompts/` ([the judge](../roles/judge/docs/service.md),
[ADR-0070, amended](adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#amendment-2026-11-20-the-judge-is-an-engine-service)).

How to run each role from a hook, a script or a CI job:
[triggers.md](triggers.md). What a role is, for those who write one:
[the role contract](spec/role-contract.md).

## Planned

Each links to its issue, which holds its design:
[security](https://github.com/JN0V/workline/issues/204),
[process engineer](../roles/process-engineer/README.md) (its files written, not yet run),
[architect](https://github.com/JN0V/workline/issues/207),
[UX](https://github.com/JN0V/workline/issues/208) (proposed in
[ADR-0061](adr/0061-the-ux-role-reads-what-the-accessibility-tools-cannot.md)),
[PM](https://github.com/JN0V/workline/issues/209);
QA, a campaign on a running build, apart from the tester (designed in
[ADR-0062](adr/0062-the-qa-role-plays-a-campaign-on-a-running-build.md)).
