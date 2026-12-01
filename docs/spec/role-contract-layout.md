---
type: reference
sources: [internal/engine/inputs.go, internal/role/config.go, tests/roles_test.go]
verified: agent:claude-code
checked: faa99b1e2
status: draft
---
# Role contract — layout and origin

Part of the [role contract](role-contract.md): the files a role is made of, and where a project takes its roles from. The shared `pre`'s inputs and their caps are in `internal/engine/inputs.go`; `internal/role/config.go` refuses a role's `from` in `.workline/config.yaml`, not built yet; `tests/roles_test.go` holds a role's top level to what the engine loads.

## Layout

```
roles/<name>/
  role.yaml         the contract below
  README.md         for humans: what pre and post check; never loaded for the AI
  persona.md        facets: what the AI reads, and nothing else (see "Facets")
  knowledge/*.md
  instruction.md
  policy.md
  pre               optional; deterministic: gathers input, decides whether a decision is needed
  post              optional; deterministic: validates, decides the verdict
  lenses/*.md       the reviewer's: one facet per lens
  criteria/*.md     optional: what a well-done act of each kind is; the auditor's criteria/<role>/*.md win
  tasks/*.md        optional: a kind of task's own instruction (model.tasks)
  skills/<n>/SKILL.md  optional: the role's own copy of a shared skill (see "Shared skills")
  docs/             about the role, never loaded: reference pages, status.md, tried.md (archived)
```

- The top level holds README.md and what the engine loads, nothing else.
- The target, reached before v1.0, is in [layout.md](layout.md):
  `prompts/`, `criteria/` and `code/` in each role's folder; its cases
  stay in `tests/conformance/cases/<role>/` for 1.0.
- A page about the role goes to `docs/`; `tests/roles_test.go` fails otherwise.

`pre` and `post` are executables in any language. The engine runs them; it does
not care what they are written in.

Each is optional, on its own (ADR-0070, §1). For each step the engine
runs the role's built-in code if it has any (a file beside it is not run),
else the role's file, else the shared one. A shipped role has no `pre`
nor `post` file: the engine runs its built-in code itself, with no call
through `WORKLINE_BIN`; a check in `tests/` fails if one ships. With no `pre`, the shared one
writes `in/task.md`, which only says "Do what your instruction says." (the
instruction is the system prompt), `in/cuts` from the role's `cuts` key (listed
for the agent: the shared `pre` cuts nothing, so no `input-cut` warning is
shown for them) and `in/skills` from its declared `context.skills`; an
`instruction.md` missing, empty or unreadable stops the run, naming the file.
The role's `inputs` add to the task what the shared `pre` reads, from a fixed
list: `target` (the issue or merge request the run is on: its text, comments
and labels, and a merge request's diff) and `commits` (the messages and diff of
the run's range); `issues`, `wake`, `sample` and `runs` are named, read by a
later change. Any other name is refused when the role loads, with the list. Each
input has a cap (a diff 60000 bytes, a text 20000, all the comments together 60000, the oldest left out): a cut is kept in the task
and said in `in/cuts`, so as an `input-cut` warning. An input the forge or git
does not give stops the run, naming it. A
`pre` or `post` file that cannot be read stops the run, naming the file.
With no `post`, the shared one passes and applies nothing:
what the agent proposed is held to the role's `intentions` and
`duties.writes` where it is applied, an intention not declared or a write
outside the duties refused and named.

## Where roles come from

A role is a folder, so it can live anywhere git can reach. A project says which
roles it uses and where each comes from, pinned to a version:

```yaml
# .workline/config.yaml
roles:
  committer:     {from: builtin}
  documentalist: {from: "https://gitlab.example.com/tools/roles.git//documentalist", ref: v1.4.0}
```

*Not built yet: the engine refuses `from` today. What exists is `--roles <dir>`
or `WORKLINE_ROLES`, a folder of roles used instead of the shipped ones.*

The engine fetches each role at its pinned version and records what it got —
commit and content digest — in `.workline/roles.lock`, so every machine and
every CI job runs the same role. A role fetched from elsewhere is still bound by
the contract: it declares its `requires`, `duties` and `intentions`, and the
engine enforces them whatever the role's origin.

The roles shipped with the engine live in this repository, next to the contract
and its conformance tests, because while the contract changes, a change to it
and to every role must land together. A team keeps its own roles — or its own
version of a shipped one — in its own repository, and a project can still
override a single facet locally without forking the role.
