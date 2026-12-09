# The course to V1 — the findings behind it (2026-12-04)

**Question.** On 2026-12-04 the four V1 roles scored 6, 6, 6 and 5 of
10 and had not moved since 12-02. Why is V1 slow, which of workline's
founding principles still hold, and what course reaches V1 soonest
without losing what works?

**Decision taken on them**:
[ADR-0078](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md).

## Why these analyses

- **The maintainer felt each day moved away from V1**, and questioned
  two founding principles: "as much as possible in code, to save
  tokens" and "everything works with no AI".
- **He asked for an objective look first**, then for each answer to be
  challenged: an adversarial critique, a borrow-first search, his own
  constraints, then his questions one by one.
- **He asked for a complete diagnosis before any plan**, and for every
  analysis to be kept whole: they are here as written, read at
  `origin/main` `147bf70ee` (v0.103.0).

## How to read them

- **In order**: each one answers the ones before it, and a later one
  may correct an earlier one. Where they differ, the later one and the
  maintainer's decisions win.
- **Each page is one analysis by one run**, independent of the others'
  authors. Numbers are theirs, counted on the forge or the repository
  that day; "unsure" sections say what was not checked.
- **Edits made for this page**: local paths removed, issue numbers made
  links, one personal repository's name dropped, a title and a preface
  line added. Nothing else.

## The analyses

| # | Page | What it settles |
|---|---|---|
| 1 | [Independent judgement](course-to-v1-2026-12/01-independent-judgement.md) | Change course, do not restart: keep the guards, shrink the orchestration |
| 2 | [Adversarial critique](course-to-v1-2026-12/02-adversarial-critique.md) | Several numbers were stale or retracted; forge scheduling and "shrink" were measured and failed |
| 3 | [Borrow first](course-to-v1-2026-12/03-borrow-first.md) | What the ecosystem now ships per block; three things stay workline's own |
| 4 | [Synthesis under constraints](course-to-v1-2026-12/04-synthesis-under-constraints.md) | Under multi-forge, multi-model and free: keep the mechanism, cut the scope, measure outside |
| 5 | [Four questions](course-to-v1-2026-12/05-four-questions.md) | The engine's real cut, skills as a format, a minimal scope, a real repository |
| 6 | [Engine module map](course-to-v1-2026-12/06-engine-module-map.md) | Every package, its size and its job; where they overlap |
| 7 | [Structure and consolidation](course-to-v1-2026-12/07-structure-and-consolidation.md) | Blocks are invisible; fixes sit in the protocols between modules |
| 8 | [Structure v2 and the tests](course-to-v1-2026-12/08-structure-v2-and-tests.md) | The tree the maintainer kept; seam tests and a wider simulator before any move |
| 9 | [Scores, 2026-12-04](course-to-v1-2026-12/09-scores-2026-12-04.md) | Product owner 6, tester 6, developer 6, reviewer 5; no progress since 12-02 |
| 10 | [Why the roles judge badly](course-to-v1-2026-12/10-why-roles-judge-badly.md) | The engine cuts inputs and speaks in a role's place; no instrument measures a role |
| 11 | [The course re-read, 2026-12-09](course-to-v1-2026-12/11-re-read-2026-12-09.md) | Added after the ten: G2 fails (held out 4.19, 4.44, 6.47, 7.08); release now, the gate's limits, the paths to G2 |

## What they agree on

- **Keep the guards**: committer, gates, propose/apply, red-first,
  bounds, conformance, a `main` nobody bypasses.
- **Measure before changing a role**: held-out cases from the
  maintainer's send-backs; no fix since 11-27 was proven on one.
- **Let roles read the repository, read-only**; the engine supplies
  what only it knows and states facts, not judgements.
- **Stop the line building itself until V1**, and prove it on another
  repository.
- **Test the seams between roles** and widen the simulator before any
  structural move.
