---
sources: [roles/tester/code/curate.go, internal/line/issue/testmark, roles/tester/code/removal.go, roles/tester/role.yaml, defaults/ci/github/workline-gardening.yml, defaults/ci/gitlab/workline.gitlab-ci.yml]
checked: 56278a72f
verified: agent:claude-code
---
# The curator's removals

Part of [the tester](../README.md). Step 7 of
[ADR-0055's plan](../../../docs/adr/0055-the-tester-writes-the-acceptance-tests-before-the-code.md#build-plan):
a few redundant tests removed a week, each removal proven with no agent,
opened as a pull request the project's merge policy merges. The measures
it weighs: [the curator's measures](curator.md).

- **Experimental** in 1.0: `workline test curate`, its `curator-*`
  settings and `WORKLINE_CURATOR` may change after it. The curator is
  to be folded into the tester, which gardens the corpus as
  [#264](https://github.com/JN0V/workline/issues/264) designs.

```mermaid
flowchart LR
  pick["<b>Picks</b><br/>one folder<br/>of tests"]
  ai["<b>The agent weighs</b><br/>a few tests<br/>to remove"]
  proof["<b>The proof</b>, no agent<br/>before and after:<br/>coverage, mutants"]
  pr["<b>Pull request</b><br/>the numbers,<br/>a reason each"]
  pick --> ai --> proof --> pr
```

## A run

`workline test curate --history <file> --ai claude`, on `HEAD`:

- **One folder of tests**: the largest, by lines, that fits
  `code-lines-max`, among the files `curator-paths` names; not one an
  open curator pull request holds, nor one weighed within
  `curator-window` measures (kept in the history). A folder over
  `code-lines-max` is named in the run, with its lines. A folder counts as
  weighed once the agent's answer is judged: a run that failed leaves
  it to the next.
- **The agent reads** that folder's test files whole, and each test's
  measures: time, runs, red runs, never red.
- **The agent proposes** tests removed, about `curator-removals` a
  run: redundant (another checks the same behaviour on the same code),
  slow and dominated by a faster one, one scenario tested twice. A
  note a test: the test that keeps its check, and why.
- **Remove only**: never a test rewritten, nor two merged into one. A
  test stays tied to its issue's scenario, and the proof covers a
  removal only. A file that writes anything is refused
  (`removal-writes-code`):
  - **Go**: read by its declarations. Each one left must be one of the
    base's, unchanged but for whitespace, and no import may be added.
    Two tests joined by deleting a closing brace and a header are told.
  - **Other languages**: read by its lines. The lines left must be the
    base's, in order. This is weaker: lines deleted from two tests can
    still join them into one.
- **The agent is a choice**: none, `claude`, `cmd:<any command>`. With
  none, nothing is removed (`no-agent`).

## The proof, no agent

In one checkout of `HEAD`, the touched folders only, within
`curator-proof-seconds`:

- **Before**: `curator-proof-command` on `{packages}`, the touched
  folders: its JUnit report and its coverage (`coverage-report`); then
  `curator-mutation-command` on each folder (`{package}`), its report.
- **After**: the agent's patches laid, the same again.
- **Holds when**: green before and after; at least one test fewer; no
  line covered before and not after; no mutant killed before and not
  after; each test removed named in a note.
- **Past `curator-removals`**: still proposed, never refused on the
  count. The pull request says so, each removal with its note, for a
  person or the reviewer to read (`many-removed`, a warning).
- **The pull request**: branch `workline/tester/curate-<folder>`, not a
  Draft; the tests, their time, coverage and mutants killed, before and
  after; each test removed, and why. The reviewer reads it; the merge
  policy merges it ([ADR-0042](../../../docs/adr/0042-the-engine-merges-by-the-projects-policy.md)).

| Finding | Nothing proposed when |
|---|---|
| `coverage-lost` | a line covered before is not after |
| `mutant-lost` | a mutant killed before is not after |
| `red-before`, `red-after` | a test of the folders red in a run |
| `nothing-removed` | no test fewer |
| `removal-unexplained` | a test removed no note names |
| `test-frozen` | a test file the tester's open Draft records ([frozen](objections.md)) |
| `test-kept` | a file or test a `curator-keep` file lists |
| `curator-path` | a file outside `curator-paths` |
| `proof-over-time` | the proof past `curator-proof-seconds`: stopped |
| `setting-missing` | no `coverage-report`, or no mutation command where the language has a tool: the agent is not called |

## Mutation, by ecosystem

The report read is Gremlins' JSON or the
[mutation testing report schema](https://github.com/stryker-mutator/mutation-testing-elements/tree/master/packages/report-schema)
(Stryker, and the tools writing it).

| Language | `curator-mutation-command` |
|---|---|
| Go | `go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0 unleash -s -o {report} {package}` |
| JavaScript, TypeScript | `npx stryker run` with the JSON reporter, `curator-mutation-report` set to its file |
| Another | `none`: coverage alone, said in the pull request |

## Settings

| Key | Default | |
|---|---|---|
| `curator-paths` | `test-paths` | the test files it may change; leave out a test whose coverage the report cannot see (one running a built binary) |
| `curator-keep` | none | files listing tests never removed, a name a line |
| `curator-removals` | 5 | tests a run removes, an indicator: past it, said in the pull request with each removal's reason, never refused. Below 1, it runs with 1, said (`setting-out-of-range`). The old `curator-removals-max` is read no more, said (`setting-gone`) |
| `curator-proof-command` | `curator-command`, else `test-command` | the proof's run, `{packages}` the touched folders |
| `curator-mutation-command` | none | on each touched folder, `{package}`, writing `{report}` |
| `curator-mutation-report` | `mutation.json` | where it writes |
| `curator-proof-seconds` | 1800 | the proof's time budget |

## In CI

Weekly, in the curator's job ([curator.md](curator.md#in-ci)), when the
project gives Claude's token too:

- **GitHub**: the `curator` job runs `test curate --no-apply` after the
  measure; the gardening's `apply` job, with the write token and no
  agent's key, opens the pull request.
- **GitLab**: `workline:curator:propose` then `workline:curator:apply`.
- **Your mutation tool**: in the image, or fetched by the command
  (`go run …@v0.6.0`).

## Its cost, on workline

On a copy of workline, 2026-10-28, a real agent (Claude, standard tier),
the proof with gotestsum and Gremlins v0.6.0 (the try is told in the
pull request [status](status.md) links):

- **Its own tests, three folders** (`internal/engine`, `internal/scale`,
  `internal/agent`): nothing redundant, each said with its reason;
  7 to 10 s a run
  ([tokens](../../../docs/research/token-costs-measured.md#tester)).
- **A duplicate planted** in `internal/scale` (a test whose check
  another already makes): found and removed
  ([tokens](../../../docs/research/token-costs-measured.md#tester)). The
  proof: 32 s; 20 tests to 19, coverage 94.7 % of 339
  statements both times, 141 of 173 mutants killed both times.
- **A folder over the context budget** (`internal/forge`, 2,669 lines,
  with `code-lines-max` raised): the agent was not asked then. Such a
  task is now read in parts, one answer on the whole
  ([past the context budget](../../../docs/spec/role-contract.md#past-the-context-budget)).
