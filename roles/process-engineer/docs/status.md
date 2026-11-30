# Process engineer — where it stands (2026-11-30)

**In one line:** a role made of files only
([ADR-0070](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md),
slice 7; [#89](https://github.com/JN0V/workline/issues/89)): its
`role.yaml`, its prompts and its criteria. Planned: it does not run on
workline yet.

## Built

- **The role's files**: `role.yaml` (inputs `runs`, `issues`, `wake`,
  `sample`; intentions `issue`, `comment`, `note`; acts `issue`,
  `comment`; `issues-max: 2`), its prompts, its criteria per act.
- **What it proposes**: a loop, a quota, work on a delivered issue, a
  wait; a mechanism to replace after two fixes merged in two weeks; a
  part moved to code on [the three conditions for moving a part to code](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#4-when-a-part-moves-to-code), or back to a
  prompt; the measure before and after a merged change.

## Missing

- **The shared `pre` reads `target` and `commits` only**: `runs`,
  `issues`, `wake` and `sample` are declared but not read yet; reading
  them is engine code, asked first in an issue of its own.
- **The daily wiring**: `schedule` in `.workline/config.yaml`, or the
  loop's beat ([ADR-0075](../../../docs/adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md)),
  is a person's change.
- **Its own label**: an issue a role opens is labelled `needs-triage` by
  the engine today; the issue asks `workline:to-refine` alone.
- **The measure after** reads what
  [#2530](https://github.com/JN0V/workline/issues/2530) will give; until
  then the role says it unavailable.
- **Tried for real** on workline's run records of 2026-11-29 and 30: not
  yet, it waits on the inputs above.
- **GitLab**: through the shared `pre`/`post` and `internal/forge`, as
  any role; untried.
