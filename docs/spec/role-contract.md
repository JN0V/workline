---
sources: [internal/runner, internal/base/intent, internal/base/count, internal/runner/role, internal/runner/agent, internal/line/states/overrun.go, tests/roles_test.go]
checked: ca21ce722
verified: agent:claude-code
judged: b530b72
---
# Role contract — v1 (draft)

A role is one job on the line: it takes a precise input, produces a precise output,
and hands over. This document defines what a role is, so that any engine, on any
machine, can run it the same way. The engine is replaceable; this contract is not
(ADR-0001).

A service the engine consults is not a role: the judge has no event, no
input nor output of its own ([ADR-0070, amended](../adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#amendment-2026-11-20-the-judge-is-an-engine-service)).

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
  tasks/*.md        optional: a kind of task's own instruction or rules (model.tasks)
  skills/<n>/SKILL.md  optional: the role's own copy of a shared skill (see "Shared skills")
  docs/             about the role, never loaded: reference pages, status.md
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
the run's range), and the line's own records, read on the forge: `runs` (the
run records of every workflow started in the 7 days before the run's own time,
a fixed window, not declared, a line each), `issues` (the open issues, of any
label or none, every page read, newest first, a line each: number, title,
labels), `wake` (the
wake script's latest output, the body of its open issue) and `sample` (the
results of the last weekly sample drawn, its latest week's comment). Any other
name is refused when the role loads, with the list. Each input has a cap (a diff
60000 bytes, a text 20000, all the comments together 60000, the oldest left out;
`issues` 3000, `runs`, `wake` and `sample` 20000 each), cut on a line: a cap is
an indicator, not a wall. A cut is
kept in the task and said in `in/cuts` with the input's name, its size before
and after, and where the rest lies (a diff: the files left out and the `git diff`
of the range that reads them; a commit list: its `git log`; a text: the
item on the forge), so as an `input-cut` warning. The task's `## Left out` lists
the same: an agent that reads files (`claude`) gets a checkout of the range's
head, the files left out there, and reads one when its judgement needs it,
saying so in its answer; any other is told it cannot, and the warning says its
judgement did not see the rest ([#3016](https://github.com/JN0V/workline/issues/3016)). An input the forge or git does not give
stops the run with the error `input <name> not read`: a wake output never
written, a sample never drawn, a forge that lists no runs (the local forge) or does not answer its issues among them. On GitLab, `runs` is a gap: its
pipelines are not read, and a role declaring it stops so. A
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
  capability: writing           # see model-grid.md (not built: no role sets it,
                                # the engine reads none)
  tier: light
  effort: low
  timeout: 3m                   # how long one answer may take; 3m by default
  tasks:                        # a kind of task that needs other thinking, as pre
    split: {tier: frontier}     # names it in in/task-kind; unset fields keep the role's
    # kind: {instruction: tasks/kind.md, intentions: [kind, note]}
    #   its own instruction facet, read in place of instruction.md, and the
    #   few intentions its agent answers with; any other it answers is
    #   dropped, said. What pre falls back on keeps the role's intentions.
    #   policy: tasks/kind-policy.md, its own rules, read in place of
    #   policy.md; one named and missing stops the run.

inputs: []                      # what the shared pre reads for the agent: target,
                                # commits, runs, issues, wake, sample

context:
  knowledge: []                 # which knowledge/ files to load; none by default
  skills: []                    # shared skills a run may load, when its pre
                                # names them (see "Shared skills"); none by default
  budget: 16000                 # tokens, estimated 711 + 0.82 a character
                                # (agent.Tokens): the size of one reading, never
                                # a refusal. A larger prompt is read in parts, one
                                # answer on the whole (`read-in-parts`, see
                                # "Past the context budget"); the model's context
                                # window is the one limit

duties:
  reads: ["**"]                 # paths the role may read (not built: no role
                                # sets it, the engine reads none)
  writes: []                    # paths a patch may touch; empty = none;
                                # `$settings.<name>` uses a project setting;
                                # `test-paths` unset: the generic test files

intentions: [commit-message, note]   # subset of the catalogue below
patch-shape: diff                # how its agent writes a patch, shown in the output
                                # contract: `diff`, a unified diff (the default), or
                                # `whole`, each file whole with `file` and `content`
re-ask: whole                   # refused for findings it can mend, its agent sends
                                # its answer `whole` again (the default), or a
                                # `delta`: only what changes, laid over the answer
                                # refused (a patch by its files, a covers entry by
                                # its scenario, anything else added)
asks: 1                         # how often a run asks its agent again, at most: an
                                # answer it could not read, or one post refused as
                                # mendable (step 3); 1 when unset; the tester's 3
second-reader: false            # true: on an issue or its moment, the first answer
                                # of a run holding a patch is read by a second reader,
                                # from the role's second-reader.md, read tools alone,
                                # before post; its objection asks the agent once more,
                                # that answer the one post reads (the tester's,
                                # roles/tester/docs/written.md; the reader's task
                                # and log still name the tester); unset, none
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

without-ai: block               # block | report | pass — see "No AI" (not built:
                                # no role sets it, the engine reads none)
merge-request-ai: ready         # on a merge request, the agent judges once, on the
                                # run at ready (routing.md, "Once, at ready"); unset:
                                # on every push but a draft's

settings:                       # defaults, overridable per project
  subject-chars: 72
  specs-per-run: 5

counts:                         # each count it works by, by its settings key
  specs-per-run: {kind: pace, unit: specs, range: [1, 20], past: "the rest waits a run"}
                                # (see "Counts"); none by default

levels: {}                      # named sets of settings a project picks with
                                # one setting, laid over the defaults first
                                # (role-adapting.md, "Levels")
```

### Counts

A count is a number the role works by: how much it reads, how much one
run does, a target, a bound on a loop or spend. `counts:` declares each
one once, by its settings key, dotted when nested (`budgets.doc-lines`);
its value stays in `settings`, where a project sets it as before; one
whose value is no setting names who sets it (`set-by`)
([ADR-0080 §7](../adr/0080-a-count-makes-a-role-work-differently.md#7-one-declaration-per-count)).

| Field | What it says |
|---|---|
| `kind` | `reading` (past it, the rest is read another way), `pace` (the rest waits a run), `indicator` (said, worked differently, never a stop), `guard` (the loop stops) |
| `unit` | what is counted: lines, specs, tokens |
| `range` | `[low, high]`, both in, or `[low]`, no high: the values read as meant; unset, any |
| `far` | how many times the value is far past; 2 when unset, a finite number above 1 |
| `tier` | `true`: an issue's size tier multiplies it; its range bounds it before the tier |
| `past` | what the role does past it, in a few words |
| `set-by` | who sets its value where it is no setting: `the product owner, in the issue's Scope` for the developer's `estimate`, the role's `context.budget`; no setting is read for it, its value given where it is checked, and its far past asked of them; never with `tier` |

- **Read at load** (`internal/base/count`, `count.Load`): a declaration
  that does not read refuses the role, the count named (a field, its
  line): a field none of the seven above, a kind none of the four (the
  four said), no unit, a range upside down, a `far` not a finite number
  above 1, no `past`, a name that is no whole-number setting, the
  role's own value out of its range, a `tier` that is not what a size
  tier multiplies (`role.TieredSettings`, until a later step moves it
  onto the declarations).
- **Read at each run** by the engine, on the run's settings, its tier
  applied ([#3081](https://github.com/JN0V/workline/issues/3081)):
  - **out of its range**, a project's value is said once, the same
    sentence for every role (`setting-out-of-range`, a warning, the
    count in `where`: `specs-per-run: 0 is out of its range, 1 to 20
    specs; run with 1, the least it runs with`), and run with: below
    the range, its low; a share (`unit: percent`) past 100, 100; above
    the range, as set;
  - **not a whole number**, the run stops before any agent is asked,
    the count and its value named;
  - **set to `null`** by a project, it is not read: gone from the
    run's settings ([adapting a role](role-adapting.md)), the role reads
    it as unset, as before;
  - `in/settings.json` holds the value run with, so a role's process
    reads it as before; the role's code checks no range itself, but
    for a count it still reads under an old name (the product owner's
    `moved-percent-max`): the engine knows only the new one, so the role
    runs the value through the new name's declaration (`count.Load`),
    said in the same sentence, the old name in it;
  - **applied apart** (`workline apply <run>`, a merge request's run
    applied later), the run is applied with the same values: the
    counts are read again on its settings, not said again.
- **The engine's caps** (`ai-max-tokens`, `ai-max-seconds`,
  `ai-max-turns`) are counts of every role that sets them, declared by
  the engine when the role does not; the run's caps are read from them
  (`Set.Int`).
- **Past an indicator**, a role's code checks a value against the count
  it runs with in one call (`Decl.Over`, the declaration read by
  `role.Counted`, or by `role.CountOf` on those the engine holds): at
  the count or under, or with a count of 0, which turns it off, nothing
  is said; above it, past; above its `far`, far past. Past either way,
  the act or the text is kept, and said once in one sentence for every
  role (`Overrun.Finding`), a
  warning under the role's own rule name, which a project's
  `enforcement` still names: `split-children: 7 children, past about 6;
  kept, the agent's reason: …`, or `far past about 6 (over 2 times it)`;
  with no agent, `kept, no agent weighed it`; what the role then asks
  of it follows (`…; put to a judge: does it only point?`). A sentence
  that says what was done is built from `count.Kept` or
  `count.Unweighed`, never typed again.
- **Far past, who set it is asked**
  ([#3079](https://github.com/JN0V/workline/issues/3079)): the role's
  code adds the overrun to `out/counts.yaml` (`Overrun.Ask`): the
  count's name, what it measures, the value, its far, who set it, the
  agent's own guess. An overrun only past is said, never asked. The
  line reads that file after a state step on an issue, keeps the count
  in the issue's record, and asks the product owner once, at the
  issue's next step, through its `weigh` act, keyed by the count and
  the value it was set to, never the value counted, which moves at
  each run (`internal/line/states/overrun.go`). The product owner
  answers in the same run:
  - **it fits**: `go`, its reason said on the issue, and on its pull
    request when one is open;
  - **clarify**, a target misread: `refine` the Scope to the target,
    `go: false`, said the same way; the developer's next round brings
    the change to it;
  - **re-plan**, a count wrong: `refine` the Scope with a new
    estimate, its number alone, or `split`, then `go`; the developer's
    mark of the body leaves an estimate's number out
    (`devmark.BodyMark`), so its pull request goes on with no round;
  - **a person**, an answer that would change the Need or the
    Validation, or two roles still apart: the issue blocked for a
    person, both reasons said.

  No answer yet, or no product owner routed on `issue`: said, for the
  person who labels; nothing waits on it, the issue's own steps and the
  other issues go on. Two counts write it today, each declared in
  `counts:` with its `set-by`: the developer's `estimate`, its change
  against its Scope's "about N lines" (read by code, its lines of code
  counted, tests apart), and `context.budget`, declared by each role
  that sets one, a task read in parts far past it (a role that
  declares none has the engine's). A count's `far` is written beside
  it, only where the default of 2 does not fit; none does yet. The
  developer's task says the far its declaration holds.

## Facets

What the AI reads is split by purpose, so each part can be changed, overridden
or reused on its own. The engine assembles them in a fixed order:

| Facet | Holds | Required |
|---|---|---|
| `persona.md` | who the AI is in this role | no |
| `knowledge/*.md` | facts it needs; loaded only when listed in `context.knowledge` | no |
| `instruction.md` | the task, in a few lines; a kind of task may name its own (`model.tasks.<kind>.instruction`) | yes |
| output contract | the schema of `out/intentions.yaml`, restricted to the role's `intentions` | generated |
| the task | `in/task.md`, then the skills `pre` named, then a refused answer's feedback | written by `pre` |
| `policy.md` | the rules it must follow; a kind of task may name its own (`model.tasks.<kind>.policy`) | no |

A role may keep its facets, and its `knowledge/`, `lenses/`, `tasks/` and
`skills/` folders, under a `prompts/` folder. A role that has one is read
under `prompts/` only, in the project's `.workline/roles/<role>/prompts/`
and the person's `roles/<role>/prompts/` as in the role's own folder; a file
missing there is missing. A role without one is read from its top level.

The first four are the system prompt: the same, byte for byte, in every
call of the same role and mode (of a kind of task, for one with its own
instruction; with a worktree or without, whose answer's shape differs).
An agent that caches a prompt's prefix, as Claude Code does, reads them
back on the role's next call instead of paying them fresh
([#1128](https://github.com/JN0V/workline/issues/1128)). The task and the
policy are the user message; a `cmd:` agent reads both, system prompt
first. The policy comes last on purpose: models follow what they read last
more closely. The output contract is generated by the engine from
`intentions`, so a role cannot describe an intention it is not allowed to
emit.

Each facet is looked up in the project (`.workline/roles/<name>/`), then in the
user's config folder, beside their config.yaml (`~/.config/workline/roles/<name>/`;
macOS: `~/Library/Application Support/workline/roles/<name>/`, then
`~/.config/workline/roles/<name>/`), then in the role as shipped.
The first one found wins, so a project can replace one facet without copying the
role.

## Shared skills

A method several roles use — the five whys first — ships once, in
`skills/<name>/SKILL.md` at the repository's root, in the
[Agent Skills](https://agentskills.io/specification) format: a
frontmatter with `name` and `description`, then the method.

- **Declared**: a role lists the skills it may load in
  `context.skills`; any other is refused.
- **Triggered by the role's `pre`**, never chosen by the agent: when the
  task calls for one, `pre` writes its name in `in/skills`, one a line.
  The role's code decides when (the tester: an objection's thread still
  open after two answers).
- **Given whole, after the task**, under `# Skill: <name>`, its
  frontmatter left out; the role's context budget counts it.
- **Looked up** as a facet (`skills/<name>/SKILL.md` in the role's
  folders, the project's first), then in the project's
  `.workline/skills/<name>/`, then as shipped.
- **Its answer** is what the skill says, among the role's intentions;
  the role's `post` checks its form. The five whys: one `note`, read by
  the engine's `whys` package
  ([role-adapting.md](role-adapting.md#defects-become-guards)).

## One run

```
run-role <name> --event <event> [--ai <agent>|none]
```

Three trust zones, in the order the Linux Foundation uses for its issue triage:
**prepare** (trusted, no AI), **propose** (the agent, untrusted, no write
token), **apply** (trusted, no AI key).

1. **Check.** The engine reads `role.yaml`, verifies `requires`, creates a run
   directory with `in/` and `out/` inside the repository's git directory
   (`.git/workline/runs/<id>/`, so a run never shows up as a change), and
   writes the merged settings to `in/settings.json` — a level laid over the
   defaults first, picked by the role's own setting, else the project's
   `autonomy`, else the role's default; `by-level` and `level-from` beside
   them ([role-adapting.md, "Levels"](role-adapting.md#settings)).
2. **Prepare — `pre`.** Gathers what the role needs into `in/`. If a decision
   needs judgement, it writes the question to `in/task.md`. No `task.md`, no AI
   call: the AI is paid for decisions, not for routine. It may also write
   `in/fallback.yaml`: the proposals to use when no agent answers — the
   documentalist's derived blocks, for example; one marked `if-answered:
   true` is written only when the agent's answer was read (the product
   owner's record that it read an issue). And `in/task-kind`: one word
   naming the kind of question, when `model.tasks` asks something else of it.
   And `in/cuts`: what it cut of the task past one of its caps, one a line
   — what, from what size to what cap, the setting that raises it
   (`verdict.SayCut`); the engine says each as a warning of the run,
   `input-cut`, so the person reads it too, not the agent alone
   ([#1159](https://github.com/JN0V/workline/issues/1159)).
   The engine then records a digest of `in/`.

   **In parts** (ADR-0009). A question too large for one call is written as
   several instead: `in/parts/<name>/task.md`, each whole in itself, and no
   `in/task.md`; or several lenses on one change, each a question of its
   own (ADR-0020), or all of them in one part (`lenses-together`, #147).
   The engine asks each part in a context of its own, one after the other,
   on the tier `model.tasks.part` names, each call counted and kept like
   any other, named by its part (`for: <name>` in `out/calls.jsonl`); a part answers only what the role's
   `part-intentions` name — `claim`s when it names none, a reviewer's lens
   `finding`s (and the intent lens `scenario`s), the inspector `triage`s — which are never applied: they inform. The answers are put
   back as `in/parts/<name>/answer.yaml`, and `pre` runs again, with
   `WORKLINE_PARTS=answered`, to put them together — no AI — and write the
   one question that follows, `in/task.md`, or none. Only then is the digest
   recorded. A part that fails, or answers what it may not, is said
   (`part-unanswered`), never read as an answer, and why is written beside
   its task, `in/parts/<name>/unanswered`, its first word the kind of
   failure (`unavailable`, `spent`, `invalid`, `refused`); a lens proposing
   anything but findings is refused besides (`intention-refused`). A part
   past the role's context budget is read in parts itself
   ([Past the context budget](#past-the-context-budget)). An answer
   that reads not at all is asked for again once, as the main question's
   (step 3), when the role asks again at all (`promote-after`): the call
   counted like any other, said (`part-asked-again`), the answer not read
   kept as `out/unread-answer.txt`; still unreadable, the part fails. One
   broken in places is read claim by claim (`part-partly-read`), an item
   starting only at a line `- claim:`, so a pasted line starting with `- `
   stays in the claim it is in; without an
   agent, no part is asked, and `pre` runs again with none answered.

   **Questions for a judge** (ADR-0020). `pre` may then write questions
   only a judge answers, one each: `in/judge/<key>/question.yaml`,
   `{question, material}`, and `author`, the model whose work is judged
   when an earlier run's agent did it (an issue announced obsolete,
   ADR-0024). The engine asks each apart, at the best independence
   available from that author, else from the agents that answered the run
   (as in step 4), writes its answer beside it — `answer.yaml`, `{yes, why, model,
   judge, author, level}`, or `{error}`; the call kept with the run's,
   `out/calls.jsonl`, named by its question (`for: judge/<key>`) — and runs `pre` again with
   `WORKLINE_JUDGED=answered`, to read them. A no refuses nothing there:
   `pre` reads the answers one by one (the reviewer drops a finding judged
   no; the product owner keeps an announced issue open). Without an agent, or once `ai-max-tokens` is spent, none is asked;
   the agent unreachable, the rest are not either.

   **A judge that reads** (ADR-0045). A question saying `reads: true`
   lets its judge answer `read` items instead of a verdict (a file's
   `path` and `lines`, a definition's `name`, a word to `grep`), `unsure`,
   or a no with the `quote` it rests on; its answer then holds `reads`,
   `unsure: true`, or `yes` and `quote`. `pre`, run again, may serve
   those reads and ask the judge again: it rewrites the question and takes
   its answer away (`answer-<n>.yaml` keeps it). The engine asks again,
   apart, every question whose answer `pre` took away, then runs `pre`
   again: 10 rounds at most, past which such a question is answered
   `{error: not asked}` for `pre` to settle; every judge answers once
   before any is asked again. The reviewer's code review read so; it
   has one reader now, and no judge of its own reads
   ([reviewer](../../roles/reviewer/docs/judge.md#when-the-judge-reads)).
3. **Propose — agent.** Only if `in/task.md` exists and `--ai` is not `none`.
   The agent runs on the model the grid resolves for the role's `model` needs
   (`model-grid.md`), receives the facets and `in/task.md`. It runs read-only
   and writes one file: `out/intentions.yaml`. The agent's proposals replace
   the fallback ones of the same kind — for patches, only those of the files
   the agent's patches touch; fallback proposals of other kinds stay. A
   fallback patch given as a diff (the documentalist's derived blocks, with no
   line of context) is never replaced: it is applied after the agent's.
   With no agent, or none that answered, the fallback proposals are used alone.
   An answer that cannot be read as proposals (`agent-invalid-output`, with
   what the YAML reader said) is asked for again as often as the role's
   `asks` says, once when unset, the tester's up to three times, on the same tier, with that error, after the errors of the
   answers before it that did not read either, the first first: the first
   is often the cause ([#2092](https://github.com/JN0V/workline/issues/2092)),
   when `post` did not block, or blocked for a role that never
   asks a refused answer again (`promote-after: 0`); a final block, never:
   nothing of it was judged, and a quote left unescaped is a slip, not a
   refusal. The documentalist's `post` passed with no proposal, and such a
   doc was judged again, whole, the next night (DomoticsCore, ADR-0014
   step 4); the tester's blocked, no test written, and no second call was
   made ([#761](https://github.com/JN0V/workline/issues/761)). The answer
   not read is kept as `out/unread-answer.txt`; `post` is told why it did
   not read, `WORKLINE_AGENT_UNREAD`; why the engine refused the answer's
   proposals whole, `WORKLINE_AGENT_REFUSED`; else, the
   agent asked and its answer read, `WORKLINE_AGENT_ANSWERED=true`: what
   it holds, or lacks, is the agent's word.
   A block whose verdict says `again: true`, one the answer can mend
   (the tester's tests that do not pass the project's lint,
   [#964](https://github.com/JN0V/workline/issues/964), or do not build,
   [#1048](https://github.com/JN0V/workline/issues/1048)), is asked again
   the same way, for a role with `promote-after: 0`, with its findings:
   the asks an unread answer gets, shared, never more: `asks`, one
   unset, the tester's three, each with its reason. The answer refused is kept as
   `out/refused-N.yaml`, N the ask. A finding many places share is said
   once, its places listed. A role with `re-ask: delta` is asked for what
   changes alone: its answer is laid over the one refused before anything
   reads it (a patch by its files, one with an empty content dropping
   its file, a covers entry by its scenario, any other proposal added),
   `out/delta` naming that answer meanwhile;
   such a re-ask is never measured against the context budget, which
   measured the first call's input. Any other re-ask past the budget is
   asked whole, its first reading kept when it was read in parts
   (`asked-past-the-budget`).
   An item holding several keys where one kind goes, or none, is refused
   so too, the keys named: several kinds, an item each; a key no kind is
   named by, the role's kind whose shape holds it, under which it goes (a
   lens wrote a finding's `decision` and `cause` as an item of their own,
   #493). Beside a diff under `patch`, a `file` or `path` naming the file
   the diff changes, and a `content` that is the text the diff gives its
   new file, say nothing more: they are left out, said (`answer-mended`),
   and the item read; one that says otherwise is refused, named (#1148).
   Prose before the list, no fence around it, is skipped: the list is
   read from its first item of a kind the role writes (`- patch:`), the
   prose said (`answer-mended`). Text before it that holds a kind's key
   is never cut off: it may be a proposal written with no `- `; the
   answer is refused, asked again, as one holding a line that opens on a
   kind outside its fenced list.
   What lies between the first and the last fence is read as an answer of
   its own: a fenced `[]` says nothing to propose, as a bare one does
   ([#2281](https://github.com/JN0V/workline/issues/2281)).
   A tester's `covers:` block written at the top level, not as an item, a
   mapping or a list of them under it, is read as the `- covers:` item(s)
   it means, in its place, said (`answer-mended`), the other items kept
   ([#2092](https://github.com/JN0V/workline/issues/2092)).
   The output contract asks for text holding code, quotes, a backtick, `: `
   or ` #` as a YAML block scalar (`|`), which takes code as it is; the
   request again repeats it (#138). YAML, not JSON: code wrapped in JSON
   comes out worse (docs/research/portability.md).
   Before any of that, the engine mends three slips agents keep making, in
   the one place every role's answers are read (`agent.Mend`), and says
   what it mended (`answer-mended`, the answer as it came kept in
   `out/agent-answer.txt`): code quoted with its tabs under a block
   scalar — its first line starting with a tab, or lines pasted at the
   start of the line — which the YAML reader refuses as indentation, is
   indented with spaces, and given an indentation indicator (`|2`) when
   its first line starts with a tab, the text of the block kept as
   written (PR #157); this only when the answer does not read for that
   reason, and never tabs indenting the YAML itself. A value opening on a
   quoted phrase and going on after it (`title: "60 minutes" is unclear`),
   which the reader refuses, is read whole, its quotes kept, when the
   answer does not read for that reason (#128), never a line of a block
   scalar; one closing on the quote it opened with, its inner quotes
   unescaped, is asked again. An answer holding both slips has each
   mended in turn. A plain value
   followed on its line by ` #…`, which the reader would drop as a
   comment, is read whole, as written, when it is free text — several
   words, or a `#` stuck to what follows (`#20`) — while a single word
   annotated `# a note` (a severity, a path) keeps only its value (#156).
   Read whole rather than asked again: the text on the line is exactly
   what the agent wrote, a quote included, and asking costs a call that
   may repeat the slip.
   *Claude Code runs without tools, save in a worktree a role's `pre`
   made (the developer's, [ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md)):
   there it reads, edits and runs commands, and `post` bounds its diff;
   and save in a read tree (`readtree`, the tester's under `claude`,
   [ADR-0063 §8](../adr/0063-every-open-issue-is-due-waiting-or-done.md#8-one-code-picker-and-tools-where-the-agent-has-them)):
   there it reads and searches only (Read, Glob, Grep), inside the tree alone, each file it read
   logged with its call. A `cmd:` agent never sees a read tree.
   On Linux its shell boxes each command with bubblewrap and socat: either
   missing, or a container that lets no namespace be made, the agent is
   unavailable, the finding naming what to install, rather than an agent
   whose commands all fail ([#900](https://github.com/JN0V/workline/issues/900),
   [#906](https://github.com/JN0V/workline/issues/906)).
   It runs apart from a Claude Code session it may be started from: that session's variables are dropped
   ([measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/claude-session-env.md)). A `cmd:` agent is not
   sandboxed, so read-only is its command's promise, not the engine's.*
4. **Check — `post`.** Reads `in/` and, if present, `out/intentions.yaml`.
   Writes `out/verdict.yaml`. It guards what the AI must not decide (for
   example, the committer's `post` refuses a rewritten message that fails the
   same checks, or carries a secret). A question no check can answer, `post` does not answer: it
   writes it to `out/judge.yaml` (`{question, material}`), and once `post`
   passes, the engine puts it to a judge model at the best independence
   available from the agent (ADR-0005): `WORKLINE_JUDGE` when set, else
   another Claude model (Sonnet for work of Opus, Opus otherwise), else the
   same agent in a context of its own. A no refuses the proposal with its
   reason (`judged-no`), and the agent is asked again; a yes is reported
   (`judged`), with the level and both models. A judge that cannot
   answer blocks, but for a question that weighs a size (`unjudged:
   said`, the documentalist's growth past a tenth): a count never
   refuses on its own, so the proposal is kept, `judge-unavailable` a
   warning. Asked again as often as the
   role allows and still refused, the files the refusals name are taken out
   of the patches, and what is left — some of the agent's own — is judged
   once more, without asking: passed, it is applied, and each file left out
   is a `left-out` finding with the refusal's reason. Still refused on an
   event whose steps all run (`fail-fast: false`, the shipped `schedule`),
   the step passes with nothing of the proposal applied but what `post`
   wrote in `out/on-block.yaml` (step 5), each refusal a
   warning ([ADR-0037, amended](../adr/0037-the-schedule-runs-every-step.md#amendment-2026-10-09-a-refused-proposal-is-said-not-failed)).
   So is it on a merge request for a role whose `merge-request-ai` is
   `ready`, refused once: never asked again, no stronger model (ADR-0051). A role listing `claim`
   among its intentions may give claims beside a patch, saying why it takes
   words out (the documentalist, ADR-0014): `post` reads them; alone, with no
   patch, they are refused, and they are never applied. A `post` that passes
   may narrow the proposals in `out/intentions.yaml` — a place it refuses
   taken out, the rest kept — rather than block for the whole task to be
   asked again (the documentalist, ADR-0014 step 4); what it leaves there is
   what is applied, held to the same catalogue and bounds; claims it leaves
   with every patch taken out cite nothing and go with them, never an
   error. Where its pre
   gave the agent a worktree, `post` writes them from its diff, even when
   the agent answered none (ADR-0056); its closing words never fail the
   call there: a YAML list among prose is read alone, and words that do
   not read are kept for `post` to say (#746).

   **Questions `post` asks a judge** ([ADR-0065](../adr/0065-code-only-what-converges-language-knowledge-in-packs.md#1-red-for-the-right-reason-goes-to-judgement)).
   `post` may write questions as `pre` does, under `out/judge/<key>/`:
   `question.yaml`, `reads: true` allowed. The engine asks each with no
   `answer.yaml` yet, as `pre`'s, then runs `post` again with
   `WORKLINE_JUDGED=answered`; `post` may serve reads and ask again, 10
   rounds at most. With no agent, past the rounds, or once
   `ai-max-tokens` is spent, the answer is `{error: not asked …}`, for
   `post` to settle. The verdict read is the last `post`'s. The tester's
   red proof of a broken build is the one `post` that asks so
   ([missing name](../../roles/tester/docs/missing-name.md)).
5. **Apply.** The engine checks that `in/` still matches its digest, then
   validates the intentions against the catalogue, the role's `intentions` list
   and its `duties.writes`. An invalid intention set is refused whole. Valid
   intentions are applied in the catalogue's order — files first, then what
   depends on them, then what only informs — whatever order the agent used,
   and each one is recorded in `out/run.yaml` (`applied:`) as it succeeds.
   A role that keeps a backlog comes here with no intention too, when its
   `pre` did not end the run: each issue's state is read — a person's
   answer, an act undone — and written back (docs/spec/backlog-acts.md).
   A run that blocks applies nothing, but the kinds its role names in
   `on-block`, of its intentions: what only says why it blocks. Every
   proposal of those kinds is applied, the agent's or the role's own, on
   any event. The reviewer's (`comment`, `issue`): its summary comment,
   the record in it, its issues
   ([#226](https://github.com/JN0V/workline/issues/226)). The
   documentalist's (`comment`): each of its comments, as the docs to check on a merge request run without an agent, when a
   derived block's command fails or it cannot tell whether a source
   changed. The run still blocks; judged with `--no-apply`, they wait in
   `pending` like any other, for the applying job, which runs whatever
   the judge's outcome.
   A proposal `pre` made itself (`in/fallback.yaml`) and marked
   `on-block: true` is applied on a block too, whatever `on-block` names:
   a refusal written on its issue
   ([ADR-0059](../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#1-every-refusal-claim-wait-or-block-is-on-the-issue)).
   The agent's never is, marked or not. So is what a blocking `post`
   writes in `out/on-block.yaml`, removed before `post` runs, held to
   the role's catalogue and bounds: the tester's refusal of a test it
   wrote, on its issue.
   Applied by a job of the base once the merge request's branch moved on
   from the head judged (`--from-merge-request`), a run applies only the
   kinds its role names in `on-moved-on`, said (`moved-on`); none, nothing
   ([ADR-0044, amended](../adr/0044-the-apps-key-stays-with-the-default-branchs-runs.md#amendment-2026-10-15-the-review-of-a-head-the-branch-moved-on-from)).
   **A verifier**, before the verdict is read: a task `post` left in
   `out/shadow/in/task.md`, its kind in `out/shadow/in/task-kind`, is
   asked once, never again, a cap the call meets changing nothing of
   the run's; `post` runs again with `WORKLINE_SHADOW` (`answered`, or
   why not) and writes the verdict and proposals the engine then reads
   and applies (the reviewer's verifier,
   [#2308](https://github.com/JN0V/workline/issues/2308),
   [#2392](https://github.com/JN0V/workline/issues/2392)).
6. **Again.** If `pre` took less than there was to do, it writes `in/more`:
   the findings it defers, one `<rule> <where>` a line. When the run passed
   and applied something other than a note, the engine then runs the role
   again, from step 2, in a new run folder that sees what was applied — five
   rounds at most. A `held` round goes on too, when it deferred something
   and applied it in the clone, with no merge request. The result adds up
   the rounds' calls and applied intentions; a later round's finding
   replaces an earlier one of the same rule and place, and a deferred one
   is dropped once the next round runs. A run judged with `--no-apply`
   applies nothing a next round could see: it goes round again only when,
   with `--open-merge-request`, the round proposed a merge request for a
   task no earlier round of the run proposed (the key of
   `out/merge-request.yaml`). The next round is told that task waits, as
   one open on the forge, and takes up what was deferred — on a gardening
   night, the docs judged in parts after those judged whole (ADR-0013,
   amended). Each round is a run folder to apply, listed in the result's
   `pending`, a merge request each.

   **Then.** A round that passed may name in `in/then` a task asked once
   the others are done: one round more, `WORKLINE_THEN` naming it, within
   what the run may still spend ([ADR-0048](../adr/0048-the-agent-reads-the-pages-the-reader-checks-flag.md)).
   That round may name the next; each task goes round once a run (the
   documentalist's `budget`, a doc over its budget, then `reader`).

   **A cap on tokens.** A role setting `ai-max-tokens` caps what one run may
   spend, every round, part and retry together: the fresh tokens, as the
   agents report them: the input not read from cache, cache writes
   included, and the output. Cache reads are kept apart in
   `out/calls.jsonl` (`tokens-cached`), never counted: an agent that loops
   reads its context back each turn, at a tenth of the price
   ([ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md#caps)).
   It is checked before each
   call against what was spent, never estimated, so the call that crosses it
   is paid; the agent is asked nothing more, and the run says so
   (`ai-max-tokens`, a warning): what is left waits for the next run. 0 or
   unset, no cap.

   **A cap on the wait.** A role setting `ai-max-seconds` caps how long one
   run waits on its agents: the time of its calls added up, every round,
   part, retry and judge together, never what runs between them (a
   proof's test run, a gate)
   ([ADR-0050](../adr/0050-each-act-has-its-moment-and-a-wait-budget.md)).
   Each call may take what is left at most, its role's `model.timeout` when
   shorter; the answer that crosses it is not waited for, a child of the
   agent's still holding its output given 1 s more. Nothing more is asked,
   and the run says so (`ai-max-seconds`, a warning); the role's post
   judges as if the agent had not answered. 0 or unset, no cap; the
   committer's is 30. An agent that works in a worktree is killed with
   its process group, and the call is marked `time-cut` in
   `out/calls.jsonl`, for post to read.

   **A cap on turns.** A role setting `ai-max-turns` is told to an agent
   that loops: `claude`'s `--max-turns`, a command's `WORKLINE_MAX_TURNS`.
   It holds one call. `claude` reading a read tree that stops at the cap
   with no answer that reads has its session, kept for this, resumed
   once with no tool and one turn to answer with what it read, said
   (`answer-mended`); the session is removed after the call, its read tree's folder of sessions with it, even when the call died before saying its id. The turns it reports land in the call's `turns`;
   post judges each call's, and the record keeps the run's sum
   ([ADR-0056](../adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md#caps)).
   0 or unset, none told. Reached in a worktree, its edits are its
   answer; out of one, a call that stopped before it wrote its answer is
   an answer unread, its cap said, asked again once
   ([#1194](https://github.com/JN0V/workline/issues/1194)).

### Past the context budget

`context.budget` is the size of one reading, never a refusal: a prompt
over it is read in parts (`internal/runner/inparts.go`). The model's
context window is the one limit.

- **Cut on line ends**: part 1, about half of what the budget leaves the
  task once the rest of the prompt is in, is kept whole for the call
  that answers; each other part takes up to what the budget leaves.
- **Each other part asked apart**, read-only, on the tier
  `model.tasks.part` names, answering `note`s alone: what it holds that
  bears on the answer. It runs in the call's `reading/part-<n>-of-<N>/`.
- **One answer on the whole**: the role's agent reads part 1 whole and
  the notes on the others, told it read in parts, and answers what the
  task asks. What it read is kept in `out/task-in-parts.md`;
  `in/task.md` stays as `pre` wrote it.
- **Said**: `read-in-parts` (info); the run's summary adds "its task
  read in N parts". Its verdict is the role's, on a gate as on
  schedule: never turned `human`, never a size crossing
  ([routing](routing.md)).
- **A part whose notes do not read** is said (`part-unanswered`), and
  the answer is told to weigh what it may hold.
- **A part past the model's context window** is not read
  (`part-past-window`, warn). The answering call is told which part and
  judges what to do, its reason said: read it in smaller pieces, or from
  the repository, when it has the tools; answer naming what it left; or
  ask a person, saying why only a person can.
- **Asked whole**, past the budget, the window its one limit
  (`asked-past-the-budget`): an answer asked again with what it needs
  mended (with part 1 and the notes when it was read in parts); a budget
  the rest of the prompt fills alone, so no part would fit.
- **The agent gone, the run's tokens or time spent** on a part: the
  parts left are not asked, as for any call.
- **A part of a question** ([In parts](#one-run), a lens, a
  documentalist's part) past the budget is read in parts the same way.

### When apply stops half-way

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
`none`, and the result says so, `ai-waits`, ADR-0050; `judged-at-ready`,
with no agent too, on a push after ready, for a role whose
`merge-request-ai` is `ready`), `WORKLINE_ROLE`, `WORKLINE_BIN` (the engine running them,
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

### Exit codes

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

## Not built yet

What this contract describes and the engine does not do yet, each marked where
it is described: roles taken from elsewhere (`from`, `roles.lock`), `uses`,
`without-ai`, `duties.reads`, `model.capability`, baselines, the defect
ledger. The rest is built and
covered by the conformance cases (conformance.md); routing and gates are in
routing.md and gates.md.
