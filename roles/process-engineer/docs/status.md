# Process engineer — where it stands (2026-12-01)

**In one line:** a role made of files only
([ADR-0070](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md),
slice 7; [#89](https://github.com/JN0V/workline/issues/89)): its
`role.yaml`, its prompts and its criteria. Planned: it does not run on
workline yet.

## Built

- **The role's files**: `role.yaml` (inputs `runs`, `issues`, `wake`,
  `sample`; intentions `issue`, `comment`, `note`, no `acts:` list so a
  note is not refused; `issues-max: 2`), its prompts, its criteria per
  act (`issue`, `comment`).
- **What it proposes**: a loop, a quota, work on a delivered issue, a
  wait; a mechanism to replace after two fixes merged in two weeks; a
  part moved to code on [the three conditions for moving a part to code](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#4-when-a-part-moves-to-code), or back to a
  prompt; the measure before and after a merged change.

## Missing

- **The shared `pre` reads `target` and `commits` only**: `runs`,
  `issues`, `wake` and `sample` are declared but not read yet; reading
  them is engine code, [#1645](https://github.com/JN0V/workline/issues/1645).
  The role cannot act before it lands. Its four cases
  (`tests/conformance/cases/process-engineer/`): a day of run records
  with one looping step giving one issue that names the runs, the same
  day with that issue open giving a comment, a day with no run records
  and one with three runs, each giving a note and no issue nor comment.
  The first three are pending until then; the one with no records passes
  today. They prove the plumbing (the instruction in the prompt, the
  records given, the answer applied), not the role's judgement: their
  agent stands for the model's reading, not its writing.
- **The daily wiring**: `schedule` in `.workline/config.yaml`, or the
  loop's beat ([ADR-0075](../../../docs/adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md)),
  is a person's change.
- **Its own label**: its issues carry `workline:to-refine` alone; the
  engine labels an issue a role opens `needs-triage` today, so the first
  case stays pending on that too.
- **The measure after** reads what
  [#2530](https://github.com/JN0V/workline/issues/2530) will give; until
  then the role says it unavailable.
- **Tried for real** on workline's run records of 2026-11-29 and 30 (at
  least two of the four failures in #89's Example): not yet, after
  #1645; the owner's assistant runs it.
- **GitLab**: through the shared `pre`/`post` and `internal/forge`, as
  any role; untried.
