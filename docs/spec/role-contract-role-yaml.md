---
type: reference
sources: [internal/role/role.go, internal/role/config.go]
verified: agent:claude-code
checked: faa99b1e2
status: draft
---
# Role contract — `role.yaml`

Part of the [role contract](role-contract.md): the file that declares a role. The engine reads it, and merges its settings with a project's, in `internal/role/role.go`; `internal/role/config.go` checks the keys of a project's `.workline/config.yaml`, and refuses those not built yet.

## `role.yaml`

```yaml
contract: 1                     # version of this document
name: committer
mission: One sentence a newcomer understands.

events: [commit-msg, merge-request]   # what the role can be run on

requires: [git]                 # binaries that must be on PATH; anything beyond
                                # git and the engine is declared here, visibly
uses: []                        # optional binaries: used when present; when
                                # missing, the verdict says which check did not run
                                # (not read yet)

model:                          # what kind of thinking, never a model name
  capability: writing           # see model-grid.md
  tier: light
  effort: low
  timeout: 3m                   # how long one answer may take; 3m by default
  tasks:                        # a kind of task that needs other thinking, as pre
    split: {tier: frontier}     # names it in in/task-kind; unset fields keep the role's
    # kind: {instruction: tasks/kind.md, intentions: [kind, note]}
    #   its own instruction facet, read in place of instruction.md, and the
    #   few intentions its agent answers with; any other it answers is
    #   dropped, said. What pre falls back on keeps the role's intentions.

inputs: []                      # what the shared pre reads for the agent: target,
                                # commits (more to come: issues, wake, sample, runs)

context:
  knowledge: []                 # which knowledge/ files to load; none by default
  skills: []                    # shared skills a run may load, when its pre
                                # names them (see "Shared skills"); none by default
  budget: 16000                 # tokens, estimated 711 + 0.82 a character
                                # (agent.Tokens); the engine refuses a larger prompt:
                                # the agent is not asked, the run goes on without it,
                                # and says so (`prompt-over-budget`, a part's
                                # `part-unanswered`), never an engine error; on a
                                # gate's event the run then ends `human` (a part:
                                # as the role treats a part not answered); on
                                # schedule, reported only (ADR-0037)

duties:
  reads: ["**"]                 # paths the role may read
  writes: []                    # paths a patch may touch; empty = none;
                                # `$settings.<name>` uses a project setting;
                                # `test-paths` unset: the generic test files

intentions: [commit-message, note]   # subset of the catalogue below
acts: [note]                    # the kinds of act it applies; another is refused, the proposal whole.
                                # Each act it applies as a comment carries a hidden record
                                # (role, kind, run, day, commit, models, items read), the same for every role
part-intentions: [claim]        # what a part of a question answers with (In parts);
                                # claims when unset; a reviewer's lens, findings;
                                # the inspector, triages
on-block: []                    # the kinds a run still applies when post blocks:
                                # what only says why, every proposal of them, on
                                # any run (step 5, Apply); none by default
on-moved-on: []                 # what a merge request's run still applies once its
                                # branch moved on from the head judged: what only says
                                # what that head held (the reviewer's review, the
                                # inspector's triage); never a patch nor a label;
                                # none by default
apart: []                       # events, of its own, where what the role finds that
                                # only warns runs apart from the verdict: the verdict's
                                # line leaves it (`route --warn-apart`, input
                                # `warn=apart`), a line of its own runs it alone
                                # (`--warn-only`, `warn=only`), never the head's
                                # verdict (ADR-0050; the reviewer's lenses that warn,
                                # the inspector's triage); none by default
personal: []                    # settings a person may set for themselves, in their
                                # own config (role-adapting.md, "A person's own")

without-ai: block               # block | report | pass — see "No AI" (not read yet)
merge-request-ai: ready         # on a merge request, the agent judges once, on the
                                # run at ready (routing.md, "Once, at ready"); unset:
                                # on every push but a draft's

settings:                       # defaults, overridable per project
  subject-max: 72

levels: {}                      # named sets of settings a project picks with
                                # one setting, laid over the defaults first
                                # (role-adapting.md, "Levels")
```

## Not built yet

What this contract describes and the engine does not do yet, each marked where
it is described: roles taken from elsewhere (`from`, `roles.lock`), `uses`,
`without-ai`, baselines, the defect ledger. The rest is built and
covered by the conformance cases (conformance.md); routing and gates are in
routing.md and gates.md.
