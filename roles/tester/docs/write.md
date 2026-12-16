---
sources:
  - roles/tester/role.yaml
  - roles/tester/code
  - internal/line/issue/testmark
  - defaults/ci/github/workline-objection.yml
  - defaults/ci/github/workline-answer.yml
  - defaults/ci/github/workline-gardening.yml
checked: d6ed7459e
verified: agent:claude-code
---
# Write an issue's tests

Part of [the tester](../README.md): what `workline test write` does,
from the issue to the Draft. What it refuses is in
[refusals of a write](write-findings.md).

```sh
workline test write --issue 42 --ai claude
```

## The issue and the run

- **The agent is a choice**: none, `claude`, `cmd:<any command>`
  (`--ai`, else the project's `ai` setting). With none, nothing is
  written: `no-agent` says so, and the issue waits for its tests.
- **The issue**: labelled `workline:needs-tests` (or `workline:ready`
  with no Draft), its Validation a list of
  named scenarios, as the product owner writes them
  ([writing an issue](../../product-owner/docs/writing.md)):
  `- **Old debt:** Given …, When …, Then …`; a `**Scenario: Old debt**`
  or `Scenario: Old debt` line with its steps below is read too.
- **A Validation in prose**: given to the agent whole; it names the
  scenarios it tests, a `covers` entry each, and its names are the
  Draft's scenarios, said to be the tester's
  ([ADR-0078, decision 14](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#step-3-the-engine-the-documentalist-validation)).
  An empty one is refused, `no-validation`.
- **The test command runs first**, on the base, a minute at most: one
  that fails with no report (an SDK not found, a tool missing) stops the
  run before the agent, its error lines quoted (`test-command-fails`);
  `workline doctor` runs it on HEAD the same way
  ([#1333](https://github.com/JN0V/workline/issues/1333)).

## What the agent reads

- **What the agent reads**: the scenarios, the Need, a person's
  Verification and the reviewer's findings on it, the Scope, the code
  the issue names, the tests beside them, the test command.
  - The code is found by [the code
    picker](../../../docs/spec/code-picker.md): the Scope's files, a
    folder's own, a pattern's matches; each definition of a name its
    title, Need or Scope writes as code; a long file by those pieces.
  - Long lines over the context budget: fewer lines given; still over,
    the issue says so and names `context.budget`, and goes to Blocked,
    where the product owner reads it at once to narrow its Scope
    ([routing](../../../docs/spec/routing.md#the-line-of-states)).
  - What was cut is said in the run (`input-cut`), with the setting that
    raises it; the files named past twelve and the calls past three,
    which no setting raises, said as well.
- **With `claude`, it reads the project itself**: a copy at the issue's
  base, read-only (Read, Glob, Grep; no shell, no network). No code is
  picked for it: its task holds the issue, how the tests run and its
  turns
  ([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
  A helper it could not confirm is listed on the Draft as assumed;
  what it read is logged with the call. Stopped at its turns with no
  answer, it is asked once more, no tool, one turn, to answer with what
  it read.
- **Another agent reads its task alone**: the code above, picked and
  cut; it names the files it lacks (`needs:`), given at once.

## The tests it writes

- **The tests each scenario needs, declared**: the agent says which test
  covers which scenario, a `covers` entry each; one test may cover
  several.
  - The id is the test's as the report names it; a subtest by its path,
    or its tail (`developer/a-case`); a parametrised test by its name for
    all its rows.
  - Each id must be one of the new tests red on the base, or, the build
    broken with no report, a test a new file declares, or that file
    alone where no `test-name` names its tests
    ([#1293](https://github.com/JN0V/workline/issues/1293)); nothing is
    read from a test's name.
  - The declaration is the agent's word, never a block
    ([principle 15](../../../docs/PRINCIPLES.md)): a scenario with no
    entry is asked again once; still none, or an id that is none of the
    new tests, the Draft opens and lists it under **Not proven**, for
    the reviewer's tests lens.
  - A scenario kept as today gets a guard: its test, its entry's reason
    "kept as today", green on the base, not red
    ([#2164](https://github.com/JN0V/workline/issues/2164)).
  - A scenario a reader checks better than a test (a fact a doc states
    in free prose, a look) gets the tester's reason instead, never a
    keyword test; what the code does (a value, a message, a file it
    writes) stays tested. A literal token the Then names in a named
    place (a doc names a flag beside a macro) is tested exactly.
  - A scenario that allows several outcomes (fix it, or document the
    bound): its test passes on each, or it has none and a reason; never
    a test red by design on an allowed one. The Draft says it as the tester's, under No new test, for
    a builder to object to
    ([ADR-0065](../../../docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md#4-the-agent-says-which-test-covers-which-scenario),
    [ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
- **Where the project keeps its tests**: what `test-paths` names, never
  the code. A new file, or one already there, as the agent judges: to
  that one it only adds lines, none changed nor removed.
- **Proven red** by [the check](check.md), on the base with the tests alone.
- **In Go, a name the code lacks** breaks the package's build: no new
  test reported, `no-new-test` blocks; a bug's test, of code that
  exists, is proven ([status](status.md#missing)).
- **The Draft**: branch `workline/tester/issue-<n>`, `Refs #<n>`, a
  `## Tests` table of each scenario and its declared tests. A person builds on
  that branch; the [developer](../../developer/docs/pull-request.md), on top of it.
- **The issue's Verification**: written from the tests, each scenario
  and its test, as a tester writes the test plan; one a person wrote is
  kept ([how](verification.md)).
