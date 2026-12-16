---
sources:
  - roles/documentalist/role.yaml#events
  - roles/documentalist/role.yaml#model
  - roles/documentalist/role.yaml#duties
  - roles/documentalist/role.yaml#merge-request-ai
  - roles/documentalist/role.yaml#settings
  - roles/documentalist/code/freshness.go#wholeCharsMax
  - roles/documentalist/code/freshness.go#checkWholeChars
  - internal/line/issue/docmark/docmark.go#SampleSettings
  - roles/documentalist/code/documentalist.go#preRun.sayShallow
  - cmd/workline/hooks.go#prePushLine
  - defaults/ci/github/workline-gardening.yml#on
checked: ea1dacf1e
verified: agent:claude-code
---
# Documentalist

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 400}}}%%
flowchart LR
  when["<b>When</b><br/>git push: the pre-push hook<br/>each push to a merge request<br/>after a merge<br/>gardening, nightly or weekly<br/>workline init, workline docs"]
  reads["<b>Reads</b><br/>each doc's sources and checked<br/>the commits since<br/>the code they name"]
  role(["Documentalist"])
  alone["<b>Alone</b><br/>counts the docs a push made suspect<br/>on a merge request: lists the docs it made suspect<br/>proposes their fix, never pushed"]
  proposed["<b>Proposed</b><br/>workline docs: each fix, kept or dropped<br/>gardening: a merge request a task<br/>workline init: each doc's sources"]
  person["<b>Left to a person</b><br/>a doc it cannot judge<br/>code that disagrees with a decision"]
  out["<b>Lands in</b><br/>a comment on the merge request<br/>merge requests of its own<br/>one comment, issues"]
  when --> role
  reads --> role
  role --> alone --> out
  role --> proposed --> out
  role --> person --> out
```

For people: what the role does and how to set it. The AI never reads this
file. All roles: [docs/roles.md](../../docs/roles.md).

**Does**: keeps the docs true to the code they describe.

- A doc names its code in `sources`, and the commit it was last checked
  against in `checked`; a commit changing one of those sources where it
  touches what the doc names makes the doc *suspect*
  ([more](docs/push.md)):
  - a source may name a part of a file: a heading, a Go declaration, a
    YAML key;
  - a `checked` a push or a pull request sets should name a commit its
    base holds, a squash merge dropping the branch's commits: any other
    blocks a push, and is said on a pull request (`checked-not-ancestor`).
- On a pull request, it informs: it lists what it finds, the docs it
  suspects first, and never blocks on them
  ([ADR-0078, decision 13](../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation)).
  A docs check that could not run blocks it, its summary naming the check
  (git's own text when git failed); a project's `enforce` lowers it,
  git failing aside ([checks](docs/checks.md#levels)).
- With no agent: finds the suspect docs, and checks sizes, duplicates, dead
  links, identifiers gone from the code, decisions superseded, derived
  blocks; when gardening, whether user pages serve their reader
  ([checks](docs/checks.md)).
- With an agent: reads each suspect doc against its sources, and fixes it
  or vouches for it by moving `checked`; when gardening, it also reads
  stale docs again, merges repeated passages, splits a doc over budget
  into linked pages, and reads the pages the reader checks flag
  ([gardening](docs/gardening.md)).

**Does not**: write code (its patches touch only `docs`), rewrite a doc the
code follows (`truth: doc`, decisions by default: it opens an issue
instead), fix what a change did not touch (other suspect docs wait for
gardening), commit on your machine without asking (`workline docs` asks,
doc by doc), or make a push wait on an agent
([at the push](docs/push-local.md)).

## When it runs

| Event | Fired by | Does |
|---|---|---|
| `pre-push` | the global hook, when routed | counts the docs the pushed commits made suspect, reading no other doc, no agent |
| `merge-request` | CI | judges the docs the merge request made suspect, reading no other doc; its fix in a comment, nothing pushed; the agent once, at ready; a draft or a push after: counts them |
| `main` | CI, after each merge | the whole repository's checks, no agent, in one issue ([more](../../docs/main-after-merge.md)) |
| `schedule` | CI, weekly, Sunday 18:07 UTC (gardening) | every suspect or stale doc, the docs due, budgets, links, reader checks; one merge request per task ([more](docs/gardening.md)) |
| `init` | `workline init` | proposes each doc's `sources`, for you to review |

`workline docs` judges, on your machine, what was made suspect since the
last time, and asks you to keep or drop each change
([more](docs/push-local.md)).

It needs the history back to each doc's `checked`: a shallow clone lacking
it gets `shallow-clone`, never a doc found suspect or passed by guess. The
CI templates fetch the whole history; elsewhere, `git fetch --unshallow`
([more](docs/checks.md#suspects)).

## Settings

Under `roles: {documentalist: {settings: …}}` in `.workline/config.yaml`
([config reference](../../docs/config.md)); defaults from role.yaml:

| Key | Default | |
|---|---|---|
| `docs` | `["docs/**", "*.md"]` | what is a doc; only these are ever patched |
| `truth` | `{doc: ["docs/adr/**"]}` | docs the code follows: an issue, never a rewrite |
| `propagation` | code → `docs/tech/**` now; `docs/tech/**` → `docs/product/**` at gardening | which cascades wait |
| `budgets` | doc 200 lines, section 400 words, a page a split creates 80 words or more, folder 2000 lines, `AGENTS.md` 200 lines | sizes reported |
| `freshness.stale-after-days` | `180` | a doc confirmed longer ago is read again |
| `reader` | user pages `README.md`, `docs/**` but specs; from `README.md`; paragraph 80 words, cell 30; references `ADR-<n>`, `#<n>`; `agent-pages: 4` | which pages a reader uses and how much they read at once ([checks](docs/checks-docs.md#docs-for-their-reader)), what names a reference ([yours](docs/checks-docs.md#references-in-the-projects-naming)), pages the agent reads a run ([more](docs/reader.md)) |
| `duplicates` | `{min-words: 40, similarity: 0.85}` | repeated passages |
| `derive` | `{}` | named commands filling `<!-- workline:derive name -->` blocks |
| `examples` | `{check: ""}` | a command checking the code examples a fix writes; unset: said unverified ([code examples](docs/examples.md)) |
| `documented` | `[]` | code globs whose every file a doc must describe |
| `history`, `decisions` | `[]` | records and decision records beyond those known by name |
| `versions` | `{pattern: "", files: []}` | how the project writes a version, and where |
| `language` | `""` (read from each doc) | `en` or `fr` |

### Caps and parts

Under the same key:

| Key | Default | |
|---|---|---|
| `max-open-merge-requests` | `5` | gardening pauses while this many of its merge requests wait |
| `ai-max-calls` | `10` | suspect docs per call |
| `ai-max-tokens` | `400000` | tokens a run may spend, all calls together; `0`: no cap ([ADR-0064](../../docs/adr/0064-size-is-a-target-not-a-wall.md#5-the-hard-backstop)) |
| `whole-chars` | `20000` | characters of sources a doc may take to be judged whole; 25000 at most, its task fitting the context budget |
| `judge-in-parts` | `true` | when gardening, judge in parts ([ADR-0009](../../docs/adr/0009-docs-far-behind-are-judged-in-parts.md)) a doc too large, and one a merge request judged on its change alone (it leaves both for gardening); `false`: a person |
| `parts-max`, `parts-max-per-run` | `8`, `16` | parts a doc, parts a run: bounds a night's tokens in parts |
| `parts-move-checked` | `true` | a doc judged in parts, nothing wrong, every line it states supported, gets its `checked` moved, off a merge request's branch; `false`: it waits for a person ([more](docs/parts-fix.md#when-checked-moves-after-parts)) |
| `sample` | unset | `{judge, at-least, after, ai-max-tokens, panel}` for `workline sample` ([ci.md](../../docs/ci.md#the-weekly-sample)) |

## Outputs

- On your machine: one line at the push (`docs suspect: N`); `workline
  docs` proposes changes in the working tree, then one `docs:` commit.
- On a merge request:
  - one comment listing what is left for a person, edited on each run;
  - the fix as a diff in one comment, to apply; nothing pushed to the
    branch, no `checked` moved there ([ADR-0051](../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr));
  - a pull request need not leave no doc suspect: once merged, the weekly
    docs pull request moves `checked` of those whose sources fit a task
    whole; the others wait for parts or a person;
  - a doc found with nothing to fix gets no commit: its record waits in a
    comment, and gardening writes it on main once merged
    ([more](docs/push-records.md));
  - its findings beside their lines, none a conversation to resolve: on
    GitHub the check `workline findings`, on GitLab the Code Quality
    report ([#412](https://github.com/JN0V/workline/issues/412),
    [more](../../docs/ci.md#what-a-job-shows)).
- On main after a merge: the whole repository's findings, with the
  gates', in one issue, edited only when they change
  ([more](../../docs/main-after-merge.md)).
- Gardening: weekly, before Monday's workday; a doc another open pull
  request changes is left to it
  ([more](docs/gardening-merge-requests.md#one-merge-request-per-task)). A branch and merge request per task,
  `workline/documentalist/<task>` — `records` for the records merged merge
  requests kept —, rebuilt on `main` once `main` moved, or
  closed, saying why, when nothing is left to merge
  ([when the base moves](docs/gardening-merge-requests.md#when-the-base-moves)); a
  tracking issue for docs due later; an issue when the code
  disagrees with a doc it follows.
- Never at the release: the release does not wait for the docs
  ([ADR-0051](../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-1-the-release-weekly)).
- Never a commit on a person's pull request: a conflict with main, on a
  doc's `checked` too, is its author's
  ([ADR-0051](../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr)).
- `--json`, `--sarif`, `--code-quality` for CI
  ([options](../../docs/usage.md)).

## Cost

- What a doc judged whole, in parts, or a sample read spent:
  [measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/token-costs-measured.md#documentalist).
- A doc too large is judged in parts, when gardening, never on a merge
  request
  ([#458](https://github.com/JN0V/workline/issues/458)); so is a doc a
  merge request judged on its change alone, a night spending what its
  caps allow
  ([measured](../../docs/adr/0009-docs-far-behind-are-judged-in-parts.md#amendment-2026-10-18-a-doc-judged-on-its-change-alone)).
- Splitting asks a frontier model (`model.tasks`).
- Reading pages for their reader: [what it cost](docs/reader.md#cost).
- Caps: `ai-max-calls`, `ai-max-tokens`, `whole-chars`,
  `parts-max-per-run` (a night's parts), `max-open-merge-requests`;
  `judge-in-parts: false` spends nothing on docs too large.
- The weekly sample reads one doc in ten vouched for
  ([ADR-0046](../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#cost-a-week)),
  within its cap (`sample.ai-max-tokens`). A push costs
  nothing.

## Without AI

Every check still runs. Suspect docs are listed for a person, who may
clear each by moving `checked` after reading it; on a merge request, in
one comment, as information, never holding the merge. A check that
could not run blocks, said in its summary, and no such comment is
written then. Gardening only regenerates derived blocks.

## How it works

- [The checks](docs/checks.md): what `pre` finds with no AI, and their
  levels; [those on the docs alone](docs/checks-docs.md);
  [cascades](docs/cascades.md): how they are cut,
  the docs the code never rewrites.
- [The agent's tasks](docs/tasks.md): suspect docs judged whole, or
  [in parts](docs/parts.md);
  [gardening](docs/gardening.md): its tasks, one merge request per task;
  [pages read for their reader](docs/reader.md).
- [The check](docs/judge.md): what `post` refuses of the agent's patches;
  [its claims](docs/judge-claims.md): what backs a word taken out;
  [code examples](docs/examples.md): said unverified, or checked by your
  command.
- [At the push and the adoption](docs/push.md).

**Status**: [beta](../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md), used on workline and on a C++ project in CI;
[docs/status.md](docs/status.md); each try in its pull request ([before 2026-10-13](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md)).
