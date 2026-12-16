# How an agent method's test roles work — what the tester takes (2026-12-06)

**Question.** The tester's Drafts are sent back for tests that find a
word or an identifier where the scenario asks a behaviour
([why roles judge badly](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/10-why-roles-judge-badly.md)).
The BMAD Method ships test roles for coding agents. How do they turn
acceptance criteria into tests, decide depth, trace and review them,
and what fits a tester that writes red-first from an issue's
Validation, with an objection channel, any model, GitHub, GitLab or
local?

**Verdict.** Three things fit and go in the tester's prompt, none
needs code; the gate, the risk matrix and the skipped scaffolds do
not fit.

Read on 2026-12-06, on `main` of
[BMAD-METHOD](https://github.com/bmad-code-org/BMAD-METHOD) and of its
test module, the
[Test Architect](https://github.com/bmad-code-org/bmad-method-test-architecture-enterprise)
(TEA); paths below are in the latter unless said.

## What it does

- **One test role left**: the QA persona was folded into the developer
  (`CHANGELOG.md` of BMAD-METHOD); the test architect is its own
  module, a set of skills: test design, automate (its red mode is
  ATDD), trace, test review.
- **From a criterion to a test**
  (`skills/bmad-tea-automate/red/steps-c/`):
  - a criterion it cannot test is sent to the product owner, the run
    halted;
  - "exactly one red-phase leaf scaffold for every declared acceptance
    criterion", emitted skipped until the developer turns it on;
  - the criterion's assertion "MUST be the first assertion that can
    fail";
  - red is checked on a throwaway copy: "a skipped, passed, unmapped,
    empty or wrong-reason result fails the red validation"
    (`resources/run-and-heal.md`).
- **Depth by risk**: probability 1 to 3 times impact 1 to 3; 6 and
  over asks a mitigation, 9 fails the gate
  (`knowledge/probability-impact.md`). Priorities P0 to P3 carry
  coverage targets. Each risk is tested at "the single test level
  where the failure first becomes observable"
  (`skills/bmad-tea-test-design/steps-c/step-04-coverage-plan.md`).
- **Traceability**: each criterion mapped to its tests, classed FULL,
  PARTIAL, NONE, UNIT-ONLY or INTEGRATION-ONLY; a gate computes PASS,
  CONCERNS or FAIL from thresholds (P0 100%, P1 90% aimed, 80% least);
  a waiver is a person's, named and dated, never computed
  (`skills/bmad-tea-trace/`).
- **Review of tests** (`skills/bmad-tea-test-review/steps-c/criteria-registry.md`):
  a closed table of rules, each with a fixed severity: a tautological
  assertion, no assertion, a "mock asserted against itself"
  (critical); a hard wait, a conditional assertion, a "shape-only
  assertion" (high). A score deducts per finding; one critical blocks.
- **Behaviour, not words**: not a rule of the test review. It is said
  in BMAD-METHOD's own skills: a generated test "asserts the visible
  outcome, not implementation details"
  (`skills/method/bmad-qa-generate-e2e-tests/workflow.md`), and its
  verification-gap review does not count "assertions on source text"
  nor "mock or log-call checks"
  (`skills/method/bmad-build/review-prompts/verification-gap.md`).
- **Tester and developer**: a checklist handed over; the developer
  turns the test on, sees it fail, and must not change what it checks.
  **No objection channel was found**: a disagreement goes to the user
  or the product owner.
- **What the agent reads**: the repository (its existing test
  patterns) and knowledge pages loaded on demand; headless, a
  read-only tier holds Read, Glob and Grep, the shell is a higher
  tier (`cli/lib/agent-adapters.js`).
- **Ties**: slash commands of a few coding agents; headless adapters
  for two; a GitHub check and a GitLab example; Playwright and Pact
  helpers preferred.

## What the tester takes

| Their mechanism | In workline | Why |
|---|---|---|
| The criterion's assertion is the first that can fail | prompt: "The Then's check is the first assertion that can fail" | the red proof reads the failing line; this names it beforehand |
| Assertions on source text, mock or log checks count for nothing | prompt: "try to cheat each test", with the four cheap ways | the send-back class: a word found, nothing behaving |
| The registry's tautological, conditional, shape-only and self-mock rules | the same list, in the tester's prompt and its second reader's | a reader's judgement, not a rule code: no table to keep per language |
| The level where the failure first shows | prompt: the Then read "at the lowest level of the project's tests where it shows" | one test a scenario, in the project's own runner |
| A read-only tier of Read, Glob, Grep | already the tester's writing call; now its answer to an objection too | [ADR-0078 §2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only) |

## What it leaves

- **Skipped scaffolds**: workline's tests are proven red on the base
  by the project's runner, and frozen; a skipped test proves nothing
  there.
- **The risk matrix and priorities**: the issue's scenarios are a
  person's, one test each; depth is theirs to ask in a scenario.
- **Coverage classes and the computed gate**: the `covers` entries and
  the red and green proofs already say which test covers which
  scenario; a threshold gate would be a second rule beside the
  forge's checks.
- **A fixed severity table**: converging facts are the engine's (red
  on the base, a lint of tracker codes); the rest is judged by the
  second reader on the code it reads.
- **No dispute channel**: workline keeps its own, the objection in a
  thread, the tester's answer, then the product owner
  ([disputes](acceptance-test-disputes.md)).
