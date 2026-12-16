---
sources:
  - internal/line/landing/merge.go#mergePolicy
  - internal/line/landing/queue.go#queueGroup
  - internal/line/landing/uptodate.go#upToDate
  - internal/forge/github_merge.go#github.AutoMerge
  - internal/forge/gitlab_merge.go#gitlab.AutoMerge
checked: 624716770
verified: agent:documentalist
---
# The merge policy: where it is read, and the try

Part of [the merge policy](merge-policy.md).

## Where it is read

- **The policy, the level, the yes, the labels**: `merge.go` reads the
  level and finds the person's yes on the label events, set aside the
  labels not taken from a person.
- **What holds it, a release tool's rebuild, a fork**: `merge.go`, which
  also finds a pull request the forge has left stalled.
- **A merge queue's group**: `queue.go`; **workline's own queue**:
  `merge.go`; **behind its base**: `uptodate.go`; **auto-merge
  on**: `github_merge.go`, `gitlab_merge.go`.

## Tried

Tried live: [tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md#2026-10-12--the-merge-policy-cautious-live);
left: [status.md](../roles/documentalist/docs/status.md).
