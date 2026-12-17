---
sources:
  - internal/line/landing/contributor.go#contributorCandidate
  - internal/line/landing/contributor.go#weighContributor
  - internal/line/landing/routine.go#admit
  - internal/line/issue/devmark/merge.go#ReadReview
  - roles/reviewer/role.yaml#settings.ai-findings
  - roles/reviewer/docs/apart-ci.md
checked: 10dd995f0
verified: agent:claude-code
---
# A contributor's pull request at `normal`

Part of [the merge policy at `normal`](merge-policy-normal.md): where the
project lets it, a pull request a person's account opened merges with no
label once an independent review judged its head ready.

```yaml
merge: {autonomy: normal, alone: [contributor]}   # off unless listed
```

## What merges with no label

- **A contributor's pull request**: from a branch of the repository, not
  a fork; opened by a person's account, not workline's App nor another
  bot; not a role's `workline/…` branch, nor the release tool's; every
  push the forge records on it by its author. A session working under
  the person's account is one.
- **Nothing that stays the person's**: no file
  [`CODEOWNERS`](merge-policy-normal.md#what-never-merges-alone) lists;
  no CI, workline's config, gate's file or file that steers agents.
- **The independent review, on its head**:
  - the line's verdict passed, every agent's review whole;
  - the reviewer's summary names that head, its lenses read;
  - no finding of it open that blocks or is Important; a nit holds
    nothing.
- **Its checks**: none red; pending ones, the forge waits for them.

## What the reviewer holds by default

Before you list `contributor`, know what the review holds:

- **The reviewer's default only warns** (`ai-findings: warn`): what it
  would block on is shown, an Important that holds nothing in its
  verdict.
- **With the CI templates**, those findings are read apart from the
  verdict: the policy merges on the head's verdict, and they may post
  after the merge ([apart](../roles/reviewer/docs/apart.md)).
- **Read in the verdict's own run** (`workline route` with no
  `--warn-apart`), an Important finding open waits, as above.
- **To have it hold**: `ai-findings: block`, or one kind at a time
  (`{correctness: block}`), in the reviewer's settings
  ([settings](../roles/reviewer/README.md#settings)).
- **How far to trust it**: on changes a maintainer had judged, it scored
  about 6 of 10, and raised about a third of what the maintainer had sent
  back, often as a warning only
  ([its measured score](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/phase2-measures-2026-12.md#reviewer)).

## What still waits for the label

- **A guarded file, CI, the config, a release, a pin**: the person's.
- **A review short or red**: the label does not lift a red verdict; a
  review not whole takes `workline:accepted-whole`
  ([the policy](merge-policy.md#what-it-does)).
- **A finding open, or no review on the head yet**: fixed and pushed,
  the next head is read again.
- **A draft, a person's comment unanswered, auto-merge turned off**:
  held, as any pull request. The author's own comment holds it too:
  write in the description.

## The trace and the veto

- **On the head**: the App's `workline/accepted`, "with no person's
  yes: a contributor's pull request", the reviewer's run named.
- **On the pull request**: one state comment, edited in place, naming
  the head the reviewer read and what was left to the person; a wait
  says why, and the label that accepts it.
- **A new head**: judged again; the forge holds it meanwhile. Not
  reviewed yet, workline turns its auto-merge off, and on again once
  it is reviewed clean.
- **Auto-merge turned off by a person is their veto**: left off until
  they label it. Turned off by workline itself, it is not. Who did it
  is read from the forge; nobody named counts as a person.
- **A revert is the veto**: contributors' pull requests then wait for
  the label until a person closes the issue it opens
  ([reverts](merge-policy-reverts.md)).

## What the summary says

As at `normal` ([each word](merge-policy-summary.md)): `auto-merge-on`,
`waits-for-a-yes` with "a contributor's, but …", `review-short`,
`verdict-red`. Listed in the summary as "contributors' pull requests,
once reviewed on their head".

## Where it is read

- **Who is a contributor, and the review on its head**: `contributor.go`.
- **The reviewer's summary**: `devmark`'s `ReadReview`, shared with the
  developer's code.
- **The record and the auto-merge**: `routine.go`'s `admit`, as for
  workline's own kinds.
