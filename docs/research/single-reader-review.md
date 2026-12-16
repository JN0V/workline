# One adversarial reader for a review (2026-12-06)

**Question.** [ADR-0078 §2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)
replaces the reviewer's lenses, lens judge and verifier with one reader
of the whole repository. The maintainer pointed to the BMAD Method's
code review as the model. What does it do, and what fits workline?

**Verdict.** Borrow its questions and its evidence rules, in the
reader's instruction. Do not borrow its forced minimum of findings nor
its present structure, which is no longer one reader.

## What it is

Read on 2026-12-06 in `bmad-code-org/BMAD-METHOD` at `main`
(`skills/method/bmad-code-review/`, `skills/core-tools/bmad-review/references/lens-adversarial.md`),
its docs page "Review a change" and its issue 1332.

- **The adversarial lens**, seven lines: "Look for what's missing, not
  only what's wrong", at least ten issues, and on zero findings
  "re-check and keep thinking". Each finding: a location (`file:line`),
  the problem in one line, the fix, the consequence. No severity.
- **The older workflow** asked 3 to 10 issues in every review. Issue
  1332 reports endless review rounds on good code; the maintainers kept
  the minimum ("by design", it keeps the model reasoning) and leave the
  filtering to a person.
- **Today it is not one reader.** `quick`: one context-free reviewer
  given the plan, the project's rules and the diff. `thorough`, the
  default: four lenses at once (blind, edge cases, verification gaps,
  intent), then a triage that reads outside the hunk, and routes each
  finding: patch, defer (a bug that predates the change; one the change
  brings is never deferred), decision needed, or dismissed with its
  reason.
- **The intent it reads**: the story's description, requirements and
  verification, or Given/When/Then criteria, given as text; each traced
  requirement must have a test observing its outcome.
- **Its evidence rules** (the verification-gap prompt): read a test
  before saying what it covers; before saying no test exists, search
  the repository for the symbol; a gap is filed only when a named
  regression would pass every test; source-text assertions, no-throw
  and mock-call checks do not count; say how far you looked, drop what
  you cannot ground.
- **Two secondary passes**: claims (the author's narrative is
  testimony, each checkable claim falsified against the code) and
  deletions (did removed code carry a behaviour or contract neither
  re-established nor retired?).

## What workline takes

| From it | In workline |
|---|---|
| "what's missing, not only what's wrong" | the reader's instruction opens on it: each ask of the issue, each changed behaviour, each caller |
| the intent given as text, each criterion traced to a test | already the issue, its scenarios and Verification; kept |
| claims as testimony | already ("What the author says"); kept |
| the deletion pass | one line of the instruction |
| the evidence rules on tests | a short "Ground what you say" section |
| re-check on zero findings | once, before `no blocking defect` |
| `file:line`, the problem, what shows it | the `BLOCK` and `WARN` lines |
| a bug that predates the change never holds it | already "not a reason to hold" |

## What workline leaves

- **A minimum number of findings**: its own users report loops on good
  code, and workline's bar counts false alarms on clean changes
  ([the reviewer's bench](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/diagnosing-the-reviewer.md): 0 for the free
  reader). The reader re-checks once, then may say nothing blocks.
- **No severity at all**: workline's verdict needs what holds the
  merge told apart from what does not; the reader says `BLOCK` or
  `WARN`.
- **Four lenses and a triage**: the structure the measure of
  [ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md)
  compares the one reader against; in workline's own bench one free
  reader was level with lenses then a verifier, at fewer tokens.
- **A person filtering every finding**: workline's person accepts with
  a label; the reader holds only on what it grounded.

## Unproven

- Each borrowed line is in the arm measured held out as a whole; none
  was measured alone.
