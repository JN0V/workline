---
sources:
  - cmd/workline/init.go#initCmd
  - internal/machine/adopt/adopt.go
  - cmd/workline/hooks.go#prePush
  - cmd/workline/hooks.go#prePushLine
  - cmd/workline/review.go#reviewCmd
  - cmd/workline/runrole.go#runRole
  - roles/reviewer/role.yaml#settings.ai-findings
checked: 10dd995f0
verified: agent:claude-code
---
# Adopt a repository

Part of [install](install.md).

```sh
cd your-repo
workline init      # routes pre-push; proposes each doc's sources, for you to review and commit
```

- From then on, each push runs the committer and the documentalist on the
  commits leaving, with no agent: one line counts the docs they made
  suspect.
- Until a doc names its `sources`, nothing tells when it goes wrong.
- `--review` puts the reviewer on each merge request too; `workline review`
  reads a branch before you push it. It only warns by default
  (`ai-findings: warn`); `ai-findings: block` makes it hold the merge
  ([the reviewer's settings](../roles/reviewer/README.md#settings)).
- `--human-po yes` says a person is the project's Product Owner: the
  product owner role proposes what sets direction, on the issue, where a
  person answers ([the product owner](../roles/product-owner/README.md)),
  as it does with nothing set. `--human-po no` has it act alone
  (`autonomy: normal`), unless the project sets a default level
  ([autonomy](autonomy.md)).

To start the product owner on one open issue:
`workline run-role product-owner --event issue --target issue:<n> --forge github`
([try each role once](quickstart.md#try-each-role-once-on-a-real-repository)).

Step by step, in ten minutes: [the quickstart](quickstart.md). With no
forge, the whole line from a need to a merge:
[the line with no forge](local-line.md).

