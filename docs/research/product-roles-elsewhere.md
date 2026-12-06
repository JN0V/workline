# Product roles elsewhere — focused research (2026-12-06)

**Verdict.** The BMAD Method, read over three generations, moved its
product roles the way [ADR-0078 §2](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)
moves workline's: from a preparation step that decides what the role
reads, to a role that reads the project itself, one story in a fresh
context. Its rules on questions and on never inventing match what the
product owner's instruction already says. Two reading rules were taken
for the product owner's reading arm; the rest is kept here, not built.

Read on 2026-12-06 with the GitHub API:
[bmad-code-org/BMAD-METHOD](https://github.com/bmad-code-org/BMAD-METHOD),
56,251 stars, last push that day. Three refs: `main` (v7.2.0), the tag
`v6.12.4`, the branch `V4`. Paths below are in that repository. The docs
site was not read, only the repository's `docs/` sources.

## How its product roles read the project

| Generation | Who decides what is read | In its words |
|---|---|---|
| v4 (`bmad-core/tasks/create-next-story.md`) | A preparation task: a fixed list of architecture docs by story type; docs, not code | "For ALL Stories: tech-stack.md, unified-project-structure.md, coding-standards.md, testing-strategy.md" |
| v6 (`bmad-create-story/SKILL.md`, `discover-inputs.md`) | A declared table of inputs, then the code | "When in doubt, LOAD IT"; "READ FILES BEING MODIFIED — skipping this is the primary cause of implementation failures" |
| v7 (`skills/method/bmad-agent-po/workflow.md`, `references/slice.md`) | The agent, in a stated order | "Read the container ticket… first and in full"; "read enough code to see which stories would touch the same code" |

## How a story is written

- **v4**: status, a story line (as a, I want, so that), acceptance
  criteria copied from the epic, tasks, developer notes; one story at a
  time.
- **v6**: acceptance criteria as Given / When / Then, written with the
  epic; one story then expanded with notes, each with a source reference.
- **v7** (`assets/story-template.md`): description, requirements,
  boundaries, a verification table, references. No task list and no code
  path: the story is "a verification contract… rather than a second
  spec"; the builder keeps its own plan.

## Questions, and never inventing

- **v4**: "NEVER invent or assume technical details"; "Every technical
  detail MUST include its source reference"; nothing found is said so.
- **v7** (`references/ticket.md`): "Ask only what is unsettled, offering
  defaults strictly on ticket shape, ordering, or verification mechanics —
  never invent product or UX answers."
- **v7 types what is open**: an assumption (mechanics, confirmed later
  into a dated decision), an open question (product), an unknown (it
  "gates the start"), a source conflict ("Never pick a winner silently").
- **With no person present**: "do not stop to ask, and still never
  invent"; the item stays unrefined.

## Checklists and the person's yes

- **v4**: a story draft checklist (goal, guidance, references,
  self-containment, testing), each item pass, partial or fail; verdict
  ready, needs revision or blocked. The person moves Draft to Approved.
- **v6**: one readiness question, "could a developer implement these
  epics without inventing decisions nothing records?"; the checklist is
  run again in a fresh context. No approval step.
- **v7** (`references/validate-checks.md`): no verdict word; each finding
  is fixed (mechanical), suggested with its reason, or asked. The
  mechanical checks are scripts. "A yes approves what was shown";
  starting the work is another yes.

## Context and prompt shape

- **Fresh context a story**, from v4 on: "as the context grows, the
  performance of the agent degrades" (`docs/user-guide.md`); v7 runs
  validation in fresh-context subagents.
- **The prompt is loaded in pieces**: v6 loads one step file at a time;
  v7 keeps a short persona (5 principles) and reads a reference file of
  2 to 16 KB only when its menu item runs.

## What fits workline

| Idea | Fits | State |
|---|---|---|
| The role reads the project itself, the code its change touches included | Yes: one independent role, any forge, read-only | Taken: the reading arm |
| One item a fresh call | Yes | Taken: one issue a call |
| What is written was read: a source for each technical detail | Yes: the engine already finds each quote again | Taken, as one sentence of the instruction |
| Product choices asked, mechanics assumed | Yes | Already there (`ask`, `assume`) |
| A single readiness question before `ready` | Yes, as a prompt sentence | Not taken: a second change would blur the arm's measure |
| The instruction split by task, loaded when needed | Yes: the role's tasks already choose an instruction | Not taken: after the arm is measured |
| A source conflict never settled silently | Partly: the latest word of a person already decides | Not taken |
| A persona, a menu, a chat with the person | No: the role runs alone; a person answers on the issue and accepts with a label | — |
| Status fields in the story file | No: the forge's labels hold the state | — |

## Not verified

- The item bodies of the v4 master checklist and story validation task.
- v6's requirements-document and course-correction workflows.
- How the v7 product manager reads the project.
