---
sources: [roles/reviewer/role.yaml, roles/reviewer/prompts/lenses, roles/reviewer/code, internal/checks/codenav]
checked: e81df7b34
verified: agent:claude-code
---
# Reviewer — the judge

Part of [the reviewer](../README.md): step 7 of [a run](run.md). Step 8, and what a run may spend: [the verdict](verdict.md).

## 7. The judge

The judge checks a spec's findings: a change has one reader, which no
judge checks
([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).

Apart, for each important finding, at the best independence
(`judge-at-least`); its level and both models said. A no drops it,
said (`finding-judged-no`).

### What it reads

- **The finding**, its cause quoted from the spec, and the spec whole.
- **For a lens whose judge reads code** (`judge: {reads: code}`):
  - the code its symptom quotes, and the functions it reaches
    ([#127](https://github.com/JN0V/workline/issues/127)), found with
    no build ([research](../../../docs/research/code-navigation.md));
  - with no symptom, the code the spec names;
  - up to `judge-lines-max` lines all together, the rest named with
    where it lies.

### Its question

**Its question** is the lens's (the front matter of `lenses/<lens>.md`),
else whether the quoted code fails. Two findings on one line are each
judged by their own lens's question
([#229](https://github.com/JN0V/workline/issues/229)); a refused one is
dropped alone, the rest still shown.

### A task's behaviour

- **Asked on a task**, where the project lets one merge alone
  (`merge: {autonomy: normal, alone: [task]}`) or asks in shadow
  (`merge: {shadow: [task]}`,
  [ADR-0073](../../../docs/adr/0073-a-task-that-changes-no-behaviour-may-merge-alone.md)):
  whether a user or caller can observe anything the change adds,
  removes or changes; its examples: a public interface, the toolchain,
  a chosen limit or value, a test fixture changed.
- **Shown** the issues it closes and the whole diff; past
  `diff-lines-max`, not asked.
- **Said** on the summary (`Behaviour kept`); a yes adds a hidden line
  by head, which `workline follow` reads. A no, unsure or no answer
  adds none: the task waits for a person. A yes or a no joins the
  findings judged, for the auditor's sample.

## When the judge reads

[ADR-0045](../../../docs/adr/0045-the-judge-asks-for-the-code-it-needs.md),
[#362](https://github.com/JN0V/workline/issues/362): a judge of the code
may ask to read before it answers: a file's lines, a definition by its
name, or the lines naming a word (`grep`), served from git, within
rounds and lines.

- **No judge of a review reads now**: a change has one reader, which no
  judge checks, and a spec's judge reads nothing more.
  The reviewer's `judge-read-rounds` and `judge-read-lines-max` are
  gone; the tester keeps its own.
- **The reads are still served** to the tester's judge
  ([its build judge](../../tester/docs/build-judge.md)), and in the
  evaluation's replay of measured judges
  ([research](../../../docs/research/judge-measured.md#replayed-2026-10-14)).
