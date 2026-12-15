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
[#362](https://github.com/JN0V/workline/issues/362), after
[its replay](../../../docs/research/judge-measured.md#replayed-2026-10-14).
*Not on the line now*: one reader reads a change
([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)),
so no judge of the code is asked, and its settings `judge-read-rounds`
and `judge-read-lines-max` are gone; the evaluation's replay still asks
so.

- **It may ask, instead of a verdict**: a file's lines, a definition by
  its name (found as its material's functions are), or the lines naming
  a word (`grep`).
- **The engine reads them** from git at the head reviewed: files the
  repository tracks, never the working tree nor a path outside. A read
  refused is said to the judge.
- **Caps**: the rounds and lines a judge may read, all rounds
  together; past them, cut, the rest named. A search past 50 places is
  not read. Then the judge is asked again; with no read
  left, it must answer.
- **A no quotes** the lines that refute the finding. Found again at the
  head, in what the judge was shown or read, the finding is dropped, the
  place said. Otherwise it is shown not verified (`judge-no-unquoted`).
  A finding that something lacks (a check, a test, an explanation of
  why) is refuted by lines that do it, or show it is not needed or not
  asked; the line it names refutes it only if that line does it or
  shows it is not needed. A guess is refuted by what the judge read
  showing it wrong. With no such lines, the judge answers yes only when
  what it was shown or read covers where it would be, else unsure,
  never no.
- **Unsure**: shown not verified, never dropped, never blocking
  (`judge-unsure`). So is a judge still asking to read past its caps, or
  one whose reads `ai-max-tokens` stopped.
- **First rounds first**: every judge answers once before any read is
  served.
- **Said**: what it read, beside its answer; each round in
  `out/review.json` (`reads`), its calls in `calls`.
- **The code's judges only**: a spec's judge reads nothing more.
