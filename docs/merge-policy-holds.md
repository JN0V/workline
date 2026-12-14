---
sources:
  - internal/line/landing/merge.go#personsCommentOpen
  - internal/line/landing/merge.go#heldByConversations
  - internal/line/landing/merge.go#resolveAccepted
  - internal/line/landing/merge.go#mergePolicy
  - internal/forge/merge.go#sumRuns
  - internal/forge/merge.go#headRuns
checked: 624716770
verified: agent:documentalist
---
# What holds a pull request

Part of [the merge policy](merge-policy.md): what keeps an accepted pull
request from merging, each found by `merge.go`.

## A person's comment with no answer

- **Holds it**: nothing merges, auto-merge stays off, whatever the
  policy.
- **Answered by a role's reply that names a test**.
- **Answered by the yes of the person who wrote it**, put at or after
  it, each yes label counted on its own: swapping one for another keeps
  the answer. The trace written before a yes put in their name
  ([ADR-0068 §7](adr/0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated))
  never holds that yes.
- **A push does not reopen it**: the line takes the yes off on a push,
  and the new head waits for a new yes; the comment stays answered.
  Taken off by the person themselves, or by an author the forge does
  not say, the yes no longer answers it.
- **A conversation on a line** is answered by that yes only when every
  person's comment in it is theirs, before it.

## Open conversations, said

- **When**: auto-merge on, its checks green, the forge not merging, and
  its base requiring every conversation resolved.
- **Said**: `follow` lists each open one, linked, in its summary and
  once on the pull request, from the run that turns auto-merge on.
- **Who resolves**: the reviewer its own, once the code answers them
  ([lines](../roles/reviewer/docs/lines-again.md#not-repeated-found-again));
  a person theirs.
- **On a person's yes**, its head's verdict passed, on a base that
  requires them resolved: `follow` resolves the reviewer's warnings
  still open, posted before the yes, and says so in each
  ([#2194](https://github.com/JN0V/workline/issues/2194)).
- **Left open**: a block, a warning posted after the yes, one another
  person spoke in, or one the yes's author spoke in after it.

## Nothing turned on, said in the job's summary

- **Why**: a verdict or a check red, a review short.
- **Each check counts by its latest run on the head**: a failure re-run
  green since holds nothing.
- **A run the forge cancelled is no result**: the latest other run of
  that check counts — on GitLab, the newest other pipeline of that head
  —, else it waits.
- **The line's own job is no check of the change**: a `follow` run
  cancelled holds nothing. On GitHub, a pull request's `follow` failed
  in workline's own workflows holds nothing either: the next pass tries
  again ([#2195](https://github.com/JN0V/workline/issues/2195)). On
  GitLab, the pipeline's status still holds it; on main's tip, a failed
  `follow` still holds a release.
- **One not judged yet** waits, named.
