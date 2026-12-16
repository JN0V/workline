---
sources:
  - internal/checks/commitmsg/commitmsg.go#Check
  - internal/checks/commitmsg/commitmsg.go#letThrough
  - internal/checks/commitmsg/commitmsg.go#possibleCodes
  - internal/checks/commitmsg/commitmsg.go#split
  - internal/checks/commitmsg/commitmsg.go#skipped
  - internal/checks/commitmsg/commitmsg.go#InternalCodes
  - internal/checks/commitmsg/commitmsg.go#internalCodes
  - internal/checks/commitmsg/commitmsg.go#secondLine
  - roles/committer/code/committer.go#Pre
  - roles/committer/code/committer.go#checkRange
  - roles/committer/role.yaml
checked: e81df7b34
verified: agent:claude-code
---
# Committer — the checks

Part of [the committer](../README.md).

## Check (`pre`, no AI)

On `commit-msg` (the git hook), the message being written; on `merge-request`
and `pre-push`, every commit of the range given as `--input range=<base>..<head>`
(the pre-push hook gives the commits being pushed).

| Rule | Refuses |
|---|---|
| `format` | a subject that does not read `type(scope): summary`, with a type from `types` |
| `blank-after-subject` | a second line that is not empty: git would read it as part of the subject |
| `subject-length` | nothing alone: a subject past `subject-chars` characters (72) is said, a warning |
| `body-length` | nothing alone: a body past `body-lines` lines (12), comments, blank lines and trailers aside, is said, a warning |
| `internal-code` | a reference that means nothing outside the project (`AC-3`) in the subject; it belongs in a trailer (`Refs: AC-3`) |
| `possible-internal-code` | a code with no dash (`F207`), as often a public name (`nRF52`): the agent judges it |

- `internal-codes-allow` lists public names that look like an internal
  code (`SHA-256`, `C++`), each entry literal text, case ignored;
  `internal-codes-allow-patterns` holds the ones given as patterns
  (`RFC-[0-9]+`); a refusal gives the line that lets one
  through, yours or the project's. The [reviewer](../../reviewer/README.md)
  reads the same lists in the comments a change adds.
- `internal-codes-maybe` holds the patterns of codes with no dash. The
  agent may keep one; without AI it blocks; on commits already made, it is
  only a warning.

- A length is an indicator, not a limit. With an agent, at a commit, it
  weighs it: a shorter message, or the long one kept with its reason
  ([the rewrite](rewrite.md)). With no agent, or the rewrite off, the
  warning says no agent weighed it, and the commit goes on. On commits
  already made, and on the squash title, it is only said.

Messages git writes itself (`Merge …`, `Revert "…"`, `fixup! …`, `squash! …`,
`amend! …`) are not checked. A message that passes asks no agent.

## The squash title

On a merge request the forge may squash, the subject it lands on the
base is checked by the same rules, room left for GitHub's ` (#N)`; its
length is said, never blocking.
Where the forge squashes only, the commits' messages only warn
([more](squash-title.md)).
