---
sources:
  - internal/work/work.go#Sections
  - internal/work/work.go#Ready
  - internal/work/work.go#ReadyOnForge
  - internal/work/work.go#Footer
  - internal/work/work.go#NoResponse
  - internal/work/work.go#stateLine
  - internal/work/headings.go#Headings
  - internal/work/headings.go#Required
  - internal/work/headings.go#MeaningOf
  - internal/work/scenarios.go#Scenarios
checked: 2b0c1d8b
verified: agent:claude-code
---
# Work starts from a clear need

Part of [routing](routing.md); built in `internal/work/work.go`, `internal/work/headings.go`, `internal/work/scenarios.go`.

People own both ends of the line: they state the need and how the result will be
judged, and they accept or reject what comes out. The machine builds in between.
So no development starts without a clear expression of the need. That does not
mean pages of specification; it means the work is no longer research.

A work item — an issue on the forge, or a file in `.workline/work/` without one
— moves through these states:

```
to-refine ──► ready ──► in-progress ──► review ──► validation ──► done
    ▲            │
    └────────────┘  (the need turns out unclear: back to refining)
```

**Ready** means three things are written, even in one line each — Need,
Validation, Scope; the fourth, Verification, is the tester's, written
from its tests in `needs-tests`, before ready, as a tester writes the test plan
([ADR-0066](../adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)):

| Field | Question |
|---|---|
| Need | Which user need does this answer — who needs what, and why? |
| Verification | How will the machine prove it works: which tests, checks, thresholds? |
| Validation | How will a person accept it: who, looking at what? |
| Scope | What part of the project does it touch? |

Verification is what the line checks on its own; validation is what a person
decides at the end. Writing both before starting is what keeps the machine
from grading its own work. The engine checks that the three are present and
not empty, the Verification once the tester wrote it; it does not judge their quality. A section is the text under its
`## ` or `### ` heading (`work.Sections`): a heading written twice holds
both texts, one naming a Gherkin scenario (`### Scenario: …`) is no
section but a scenario of the one it lies in, and a thematic break ending a section — the line between the
person's part and the builder's — is not its text. Each is read by its
meaning, through one table (`work.Headings`,
[ADR-0039](../adr/0039-issue-sections-are-read-by-meaning-the-kind-is-the-forges.md)):
a meaning's first heading is the one written, every one is read; today
each has one, the names above. Other headings, an
example or the steps to reproduce, are kept and never required
([writing an issue](../../roles/product-owner/docs/writing.md)). A person moves an item to
`ready`, or the product owner does once Need and Validation are a person's
([refining to ready](backlog-acts/refine.md)), through the tester's state
where the project routes the tester ([the line of states](routing-states.md#the-line-of-states)).
Development roles only take `ready` items, and the item's **scope** guides
the run ([stay on the task](role-outcome.md#stay-on-the-task)). *Built for an issue: the developer
takes a `ready` one, its Scope a hint, each file beyond it listed with why
([bounds](../../roles/developer/docs/bounds.md#beyond-the-scope)); a file in
`.workline/work/` is taken by no role yet.*

`review` is the machine's part: reviewers and gates run the verification.
`validation` is the person's part, by the issue's kind
([ADR-0060, decision 4](../adr/0060-the-person-is-on-the-loop.md#4-a-person-validates-by-the-issues-kind)):
a reproduced bug's fix merges by the project's policy once every gate
passes; a feature or a task waits for a person's yes, on its pull
request, or at `enterprising` on the release candidate
([the release candidate](../release-candidate.md)). A rejection sends it
back to `in-progress` with the reason, or to `to-refine` if the need
itself was wrong.

An item that needs exploration stays in `to-refine`. Research, spikes and
prototypes happen there, and their outcome is a refined item, not merged code.

## Where state lives

On a forge, the state of a work item is a label (`workline:ready`,
`workline:developing`…, [the line of states](routing-states.md#the-line-of-states)),
readable by humans and by any CI. Without a forge, it
is the `state:` line of the item's file in `.workline/work/<id>.md`, whose
`## Need`, `## Validation` and `## Scope` sections
`workline item ready <id>` checks before moving it — `### ` headings too,
as an issue form writes them, a field left `_No response_` empty, a
footer after the last section left out
([a body's footer](backlog-acts/refine.md#a-bodys-footer)). On a forge,
a person moves an issue by its label too; the engine's moves are one
transition at a time, each said in the line's comment on the issue. In
a file, *built so far: the move to `ready`, and its check; not logged.*
