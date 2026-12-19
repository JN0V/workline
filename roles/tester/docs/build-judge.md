---
sources:
  - roles/tester/code/judged.go#redQuestion
  - roles/tester/code/judged.go#ranQuestion
  - roles/tester/code/redfirst.go#failingLine
  - roles/tester/code/redfirst.go#failure
  - roles/tester/code/redfirst.go#redFirst.ranFacts
  - roles/tester/code/redfirst.go#redFirst.facts
  - roles/tester/code/redfirst.go#redFirst.said
  - roles/tester/code/judged.go#proveJudged
  - roles/tester/code/judged.go#inputKey
  - roles/tester/code/judged.go#judging.answered
  - roles/tester/code/judged.go#judging.settle
  - roles/tester/code/judged.go#judging.left
  - roles/tester/code/judged.go#judging.material
  - roles/tester/code/judged.go#doubt.broken
  - roles/tester/code/judged.go#doubt.unproven
  - roles/tester/code/build.go#unrooted
  - roles/tester/code/tester.go#told
  - roles/tester/code/tester.go#newLines
  - roles/tester/code/tester.go#runIn
  - roles/tester/role.yaml#settings.judge-read-rounds
  - roles/tester/role.yaml#settings.judge-read-lines-max
checked: 2ba7d300c
verified: agent:claude-code
---
# The judge of a broken build

Part of [A broken build, red for the right reason](missing-name.md).
The fast path passes only what it is sure of; any other build broken
on the base is read by a judge
([ADR-0045](../../../docs/adr/0045-the-judge-asks-for-the-code-it-needs.md)).

## The judge

- **Asked**: "Does each test fail only because what the issue asks for
  does not exist yet, and not by a mistake of its own?"
- **What it reads, raw**: the issue's text whole, its Scope and
  scenarios; the change's test files; the lines the run with them said
  that the run on the base without them did not, whatever the tool,
  by their letters (a time, a count, a padding aside), the first 40,
  how many more said (none: the output's last 40 lines, how many above
  said), masked, then clipped, the checkout's folder taken off their
  paths; and, for each name the errors give, whether the base holds it.
- **Asked once on the same facts**: the agent asked again writes the
  same tests, broken the same way, in the same run or a later one: the
  judge's first answer stands, kept beside the project's runs, said on
  the finding. Other tests or other errors: it is asked again.
- **It may read the base first**: a file's lines, a definition, a word's
  places, served from git (`judge-read-rounds`, 2; `judge-read-lines-max`,
  400). Either at 0: it answers from the facts alone.
- **The proof kept while it reads** lost (unreadable): the run fails
  once, said; the judge is not asked again.
- **Picked** at the best independence from the tester's agent
  ([ADR-0005](../../../docs/adr/0005-independence-takes-the-best-level-available.md));
  `WORKLINE_JUDGE` names one. Its calls count in the tester's
  `ai-max-tokens` ([how](../../../docs/spec/role-contract.md#one-run)).

## Its answers

| The judge | The proof |
|---|---|
| yes | red: `red-judged` says why |
| no | `build-broken`, the judge's line quoted |
| unsure, past its reads, failed, or at the tokens' cap | **red unproven**, marked |

What each does to the run: [what follows](build-outcomes.md).

## A test red when it ran

A new test that built and ran on the base and failed is red by the line
it failed on: what its report says of it (its failure's message and
text), its first 3 lines. A test red by an error, not by its own
assertion (JUnit's `<error>`, as a runner writes a build it could not
finish), adds after them the lines the run said that the base's run
did not, whatever the tool: the compiler's line above a build tool's
`see errors above`; 20 lines in all, how many more said. A test of
which the report says nothing is quoted the last 20 of those lines,
how many above said, else the output's last 3 lines, marked as the
run's output: they are the whole run's, and may be another test's.
Masked before it is cut. Each such line is said on the Draft, per test
(`red-read`). With an agent, the judge reads them all, each test's failure whole as its report says it,
every red test: past 30,000 characters of failures, each further test
by its first line alone, then what the run said, as above. It is asked
whether each fails on its own assertion on what its scenario says, not
on its setup (a download refused, a variable unset, a dead link)
([#2482](https://github.com/JN0V/workline/issues/2482)); no word list
decides it for the judge, one call a Draft
([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)); with no agent,
the red stands, its lines said:

| The judge | The proof |
|---|---|
| yes | red: `red-judged` says why |
| no | `red-wrong-reason`, the failing line quoted: no Draft, asked again |
| unsure, past its reads, failed, or at the tokens' cap | **red unproven**, marked |

With no agent, the Draft opens as before, each failing line said.

## No report

- **`report-missing`** quotes the lines the run said that the base's
  run did not, whatever the tool, the first; none, or no run on the
  base to compare, its last lines, how many above said. As many as fit
  in 2,000 characters, not a count of lines: never only the build
  tool's last lines (`BUILD FAILED`).
