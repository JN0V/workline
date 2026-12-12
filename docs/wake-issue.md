---
sources:
  - internal/line/states/wake/issue.go#Title
  - internal/line/states/wake/issue.go#Kept
  - internal/line/states/wake/issue.go#Issue
  - internal/line/states/wake/issue.go#limit
  - internal/line/states/wake/issue.go#render
  - internal/line/states/wake/wake.go#Read
  - internal/line/states/wake/wake.go#From
  - internal/line/states/wake/wake.go#readForge
  - internal/line/states/wake/counts.go#readCounts
  - internal/line/states/wake/counts.go#table
  - cmd/workline/wake.go#wakeCmd
checked: e2e165c2d
verified: agent:claude-code
---
# The wake's issue

Part of [The wake](wake.md).

- **One issue**, *workline: where the line may be drifting*, opened when
  something is listed; edited in place when what it lists changes;
  never commented on.
- **Each trigger is kept 7 days**, the newest read of it: someone
  reading once a week reads each one.
- **Under the forge's size limit**: past it, the oldest triggers are
  left out, and the issue says how many. An edit the forge refuses
  anyway is a warning on a GitHub Actions run, not only a log line.
- **No merge skipped**: a read starts where the issue's last read ended,
  when that is earlier on the branch than `--range`'s start: a run the
  forge dropped from its queue is read by the next.
- **The cord**: anyone, a person or a role, puts `step-back` on an issue
  or a merge request; the next merge lists it. The wake makes the label
  when it is missing.
- **One table of raw counts** over the 14 days, edited in place with
  the rest ([#2679](https://github.com/JN0V/workline/issues/2679)): how
  many, never how good; the process engineer judges them.
  - Send-backs per role: its pull requests closed or merged; sent back,
    a person's comment before a later head.
  - `Part of`: the developer's pull requests opened, those opening on
    `Part of #n`.
  - Hours from a person's comment to the next push: median and count.
  - Merges by author (the line's roles, a person, another app), and
    those closing an issue or saying `Part of #n`.
  - Open blocked issues, one row per reason the line recorded.
  - GitHub dates a push by its commit; GitLab lists none of the first
    three yet.
  - On GitHub, the line run under a person's token is not told from
    that person: its comments count as send-backs; its pull requests,
    not a bot's, are left out of send-backs, `Part of` and hours, and
    their merges counted as a person's.
- **What was not read** is said under *Not read*, never taken for
  nothing found: no forge, a read refused, a forge that keeps no
  rulesets or no `workline/accepted` (GitLab). Closing links unread, no
  merge is said to close none; its issue unread, the issue is left as it
  is.

