# ADR-0079: A contributor's pull request merges on an independent review, where the project lets it

- **Status:** accepted (built)
- **Date:** 2026-12-13
- **Decided by:** the maintainer, 2026-12-13, as a structural decision
- **Amends:** [ADR-0068 §5 and §7](0068-the-line-steps-back-on-its-own-drift.md#5-the-persons-assistant-goes-through-the-line)
  (the person's label on each contributor pull request),
  [ADR-0078 §6 and §12](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1)
  (sessions' pull requests accepted by the label; no setting added),
  [ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)
  ("a person's pull request never merges alone")
- **Builds on:** [ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)
  (the policy, `merge.alone`, a revert demotes its kind),
  [ADR-0073](0073-a-task-that-changes-no-behaviour-may-merge-alone.md)
  (a kind off by default, listed by the project),
  [ADR-0060](0060-the-person-is-on-the-loop.md) (on the loop),
  [ADR-0068 §4](0068-the-line-steps-back-on-its-own-drift.md#4-the-guard-is-guarded)
  (CODEOWNERS is the list); principles 1, 6, 7 and 12

## Context

- **The maintainer, 2026-12-13**: "I am over-solicited; human on the
  loop, not in the loop; that is what delays everything. Consult me for
  big directions, structural matters, a deep defect; not for my label
  systematically."
- **His decision, the option he chose**: "a session pull request merges
  alone when checks are green, an independent review judged it ready
  and traced it, it touches no guarded file, and it is not a release.
  He judges after, with the revert as his veto. This needs an amendment
  of AGENTS.md and ADR-0068; it is the last pull request that would
  need his label."
- **Why each needs it today**: sessions build workline under his
  account until V1 ([ADR-0078 §6](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1)),
  and the policy never weighs a person's pull request
  ([routine work](../merge-policy-routine.md)): 56 since 12-09, each
  labelled.

## What the research found

- **How `workline/accepted` is decided**: `mergePolicy`
  (`internal/line/landing/merge.go`) weighs a pull request with no
  label only when `routineCandidate` says it is workline's own (a
  `workline/<role>/…` branch the App opened); a person's is skipped.
  `admit` (`routine.go`) sets the App's `workline/accepted` on the
  head, which `main` requires, records `workline:merged-alone=<kind>`
  on it and turns auto-merge on.
- **The independent review runs on every session pull request**:
  `workline.yml` runs `workline route merge-request --ai claude` on each
  push; the reviewer is a fresh agent in CI, not the session. What it
  leaves, written by the App only:
  - the status `workline/verdict`, `pass: the line passed, every
    agent's review whole` (#2888's head); no agent or a change too large
    is `short`, never a pass;
  - its summary comment naming the head and run (`workline:at head=…
    run=…`) and its findings (`workline:findings`); `forge.ReadKept`
    reads only the App's own, unedited.
  - #2885's run (49030772285) called the agent, 25,964 tokens in, yet
    its comment says "0 calls", as on #2888 and #2887: a defect of that
    line, to be filed.
- **The developer's code already merges on it**
  ([its page](../merge-policy-code.md)): that reading is now
  `devmark.ReadReview`, shared.
- **A guarded file**: `steer.Files` reads `CODEOWNERS` on the base
  (`n.steers`, `steersAny`); CI, workline's config, a gate's file and
  what steers agents are held apart whatever the list says
  (`forkGuarded`, a fork's rule).
- **A release**: the release tool's branch (`o.Release`), never weighed
  as anything else.
- **A revert demotes a kind** (`demote.go`): it reads the App's
  `merged-alone=<kind>` on the reverted pull request, any pull request,
  and opens an issue; the kind waits for a label until a person closes
  it.
- **Elsewhere** ([merging](../research/merging.md#who-merges-elsewhere)):
  green checks, an approval by another than the author, reset by a
  push, a cheap veto. SLSA level 4 asks a human second person; the
  routine kinds cross that line already, this kind too.

## Decision

**A new kind, `contributor`, off by default, listed by the project in
`merge.alone`: at `normal` or `enterprising`, a pull request a person's
account opened merges with no label once an independent review judged
its head ready. workline lists it.**

```yaml
merge: {autonomy: normal, alone: [reader, contributor]}
```

- **On workline, with the next pin**: CI and `follow` run the pinned
  release, which refuses a kind it does not know (`config-invalid`), so
  the line above lands in the pull request that pins the first release
  holding this kind. That pin takes the maintainer's label anyway
  ([ADR-0071](0071-the-line-runs-a-pinned-release-tried-on-a-copy.md));
  this pull request and that one are the last two.

### The conditions, all on the head

- **A contributor's**: from a branch of this repository (no fork),
  opened by an account that is no bot and not workline's App, not a
  role's `workline/…` branch, not the release tool's; every push the
  forge records on it by its author. Not on the local forge, which
  names no author.
- **Nothing that stays the person's**: no file `CODEOWNERS` lists, no
  CI, workline's config, gate's file or file that steers agents.
- **Checks**: none red; pending ones hold the forge's merge.
- **The independent review**: the line's verdict on the head passed,
  every agent's review whole; the reviewer's summary names that head
  (or one it covers by patch, a rebase), its lenses read, and holds no
  finding open that blocks or is Important.
- **Not held**: no draft, no person's comment unanswered, no kind
  demoted by a revert, auto-merge not vetoed.

### The trace

- **On the head**: the App's `workline/accepted`, "with no person's yes:
  a contributor's pull request — opened and pushed by …, the reviewer's
  summary on its head … (run …) …".
- **On the pull request**: one state comment, marked
  `workline:merged-alone=contributor`, naming the policy, the head, the
  reviewer's run, what it left the person, and the revert.
- **A wait**: one state comment (`merge-waits=contributor`), edited in
  place: why, and the label that accepts it.

### The veto, and what stays the person's

- **The person judges after**: a revert of one sends every
  contributor's pull request back to the label, until they close the
  issue it opens. A draft, auto-merge they turned off, a comment of
  theirs hold one before.
- **Stays the person's label**: a guarded file (`CODEOWNERS`, AGENTS.md,
  the principles, the workflows, `.workline/config.yaml`, the reviewer's
  and auditor's prompts and settings, the wake); a release; a pin (a
  workflow); `workline:accepted-whole` on a review not whole.
- **A new head is judged again**: the forge holds it, lacking
  `workline/accepted`; one not reviewed yet has auto-merge turned off
  by workline, and armed again once reviewed clean.
- **Only a person's turning auto-merge off is a veto** (the
  maintainer, 2026-12-13): the forge names who did (GitHub's disable
  event, GitLab's note); workline's App is none; nobody named is one.

### Amended

- **[ADR-0068 §5](0068-the-line-steps-back-on-its-own-drift.md#5-the-persons-assistant-goes-through-the-line)**:
  "the person pushes and accepts with the label" now reads: or the
  merge policy accepts it, where the project lets `contributor`.
- **[ADR-0068 §7](0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated)**:
  no yes is asked of what the policy accepts; no standing yes either:
  the class is in the person's guarded config, as principle 1 says
  ("the narrow class the line accepts for them"); no agent labels.
- **[ADR-0078 §6](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1)**:
  sessions' contributor pull requests merge by this kind; the label is
  left to what stays the person's. The line stays stopped on workline.
- **[ADR-0078 §12](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#12-the-principles-for-this-period)**:
  "no setting added" yields once, for one more value of an existing
  list; no rule code, no marker key, no state is added.
- **[ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)**:
  "a person's pull request never merges alone" holds unless the project
  lists `contributor`; "with a person's token, nothing" holds as
  written: `follow` must run as the App.

## Fable's report, answered

The review of 2026-12-13 (§1) argued against a new kind:

- **"It would break the policy's proof of authorship (the App's
  identity)."** The kind claims no authorship: it is a person's pull
  request, said so. What it stands on is what the person's token cannot
  write: the App's verdict status, the App's reviewer summary (read only
  when no one else edited it), the forge's own push record, `CODEOWNERS`
  on the base. Who opened it is trusted as much as a label is: an
  account that may push.
- **"It adds a rule and a setting, which ADR-0078 §12 refuses."** No
  rule code nor marker key: the policy's words (`auto-merge-on`,
  `waits-for-a-yes`…) and markers (`merged-alone=`, `merge-waits=`)
  with a new value. The setting is a value of ADR-0073's list; §12
  yields on the maintainer's decision.
- **"Lots, and one instruction a day."** It keeps him in the loop
  daily; he chose the outside. Its "his by design" rows stay his.
- **"The line back on workline now."** Not done: sessions still build.

## Not chosen

- **A session putting his label on a standing order**: a standing yes,
  forbidden; a stamp.
- **A label or branch prefix for a session's pull request**: any writer
  can put it, so it proves nothing; the review is the evidence.
- **A bot's approval in the forge's required review**: a second
  identity with write rights, GitHub-only.
- **On by default at `normal`**: a project's choice, never a default.
- **Waiting for the lenses that warn, read apart**: they never hold a
  merge, as for the developer's code.

## Consequences and risks

- **A defect the reviewer misses merges.** The net: main's run, the
  revert, his reading after (the weekly sample is off until V1).
- **A comment of the author's account holds it**: sessions write in
  the description. **Another writer's** merges too; on workline the
  maintainer alone may push.
- **The honest limit stays** ([ADR-0068 §6](0068-the-line-steps-back-on-its-own-drift.md#6-nobody-bypasses-on-main)):
  a session holding his token could still put a label; it breaks a
  written rule and leaves a trace.
