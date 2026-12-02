---
type: reference
sources: [internal/backlog/backlog.go, internal/backlog/plain.go, internal/work/headings.go]
status: draft
checked: 55446648
verified: agent:claude-code
---
# Refining to ready

Part of [Acts on the backlog](../backlog-acts.md): writing the sections an issue lacks, moving it to ready and back, and naming its code.

An issue is `ready` when three sections are written in its body — `## Need`,
`## Validation`, `## Scope` (docs/spec/routing.md) — and
its Need and Validation are a person's (ADR-0018). Its `## Verification`
is not one: the tester writes it from its tests, in `needs-tests`, before ready
([ADR-0066](../../adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md),
[the tester's Verification](refine-tests.md#the-testers-verification)). A person's text on top,
with no Need section holding text, is its Need (`backlog.NeedOnTop`,
ADR-0039, amended). The product owner writes
what it can and asks for the rest:

```yaml
- refine:
    issue: 12
    scope: "WriteRows in src/export/csv.go, and its test."
    sources: [src/export/csv.go]     # the files the scope names, in the commit
    need: "Every row exported, so a report counts what was sold."   # a draft
    example: "Ann makes 3 sales on 8 Oct and exports that day: 2 rows."   # a draft, never required; a bug: steps
    validation: "The maintainer opens an export of a known day."    # a draft
    why: "The issue says what is wrong, not how it will be proved."
- ready: {issue: 12, why: "Its Need, Validation and Scope are there, Need and Validation the reporter's."}
- ask: {issue: 14, questions: "Which export: CSV or JSON? What should a blank row become?", why: "The need is not clear."}
```

A section counts under a person's bold label the headings table knows
too (`**Validation:**`, `**Who it hurts:** …`, the Need of AGENTS.md's
bug form): it is present, kept as written, and none is drafted beside it.

Its parts:

- [Writing the sections](refine-sections.md): `refine`, a Scope waiting for its code, an answer read before ready.
- [What a refine says](refine-said.md): each thing said once, what it writes readable, an issue left with nothing.
- [Ready, unready and ask](refine-ready.md): `ready`, `unready`, `ask`, a body a person changed.
- [Questions that time out](refine-questions.md): [A question nobody answers](refine-questions.md#a-question-nobody-answers), `assume`.
- [How a refined issue is proved](refine-tests.md): [No test possible: a proof kind picked](refine-tests.md#no-test-possible-a-proof-kind-picked), [The tester's Verification](refine-tests.md#the-testers-verification).
- [A blocked issue](refine-blocked.md): [A blocked issue read again](refine-blocked.md#a-blocked-issue-read-again), `unblock`, `blocked`.
- [The size of an issue](refine-size.md): [Its size at ready](refine-size.md#its-size-at-ready), [Granting a size](refine-size.md#granting-a-size).
- [The body and its code](refine-body.md): [A body's footer](refine-body.md#a-bodys-footer), [Naming its sources](refine-body.md#naming-its-sources).
