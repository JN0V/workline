<!-- workline
sources:
  - tests/conformance/runner_test.go#TestMain
  - tests/evaluation/eval_test.go#TestEvaluation
  - roles/committer/role.yaml#events
  - roles/committer/role.yaml#settings
  - roles/committer/code/secrets.go#Secrets
  - .workline/config.yaml#routing
  - .workline/config.yaml#gates
  - .github/workflows/workline.yml#jobs.gates
checked: 6247167
verified: agent:documentalist
-->
# Contributing

Thank you for helping. workline is built by its own line: the rules an
agent working here follows are in [AGENTS.md](AGENTS.md), and they hold
for people too. Every choice is checked against
[the principles](docs/PRINCIPLES.md).

## Build and test

```sh
git clone https://github.com/JN0V/workline && cd workline
go build -o ~/.local/bin/workline ./cmd/workline   # or anywhere on your PATH
go test -count=1 ./...    # unit tests and the conformance suite
golangci-lint run --new-from-merge-base=origin/main ./...   # 2.15.0, as the CI: what your change adds
```

`-count=1` matters: the conformance suite builds the engine itself, which Go's
test cache does not see. The evaluation grades the roles with a real agent on
real cases, and costs tokens, so it runs only when asked:
`WORKLINE_EVAL=claude go test -count=1 -timeout 60m ./tests/evaluation/`
([conformance](docs/spec/conformance.md#evaluation)).

## Before you build

- **Look for an issue**, or open one: the work to do is in
  [GitHub's issues](https://github.com/JN0V/workline/issues), kept in order
  by the product owner role.
- **Borrow before building**: look for what exists, in the ecosystem's
  words, before designing something new (what was found is in
  [docs/research/](docs/research/README.md); new research goes in the
  issue, the record keeps what was borrowed and from whom).
- **A behaviour starts as a conformance case** in
  `tests/conformance/cases/`; one the engine does not pass yet names its
  open issue (`red: "#n"`), and is skipped while it fails: it never lies.

## Changes

- **Commits**: conventional (`type(scope): summary`), atomic, each one
  building; a subject of 72 characters at most, with no internal code in it
  (`Refs:` in a trailer). With workline's hooks installed, the committer
  checks them as you write.
- **Docs follow the code, in a chain**: each hand-kept page names a short
  `sources`, with the commit it was `checked` against: a few code files or
  folders for a page that describes code; for a page that sums up others
  (an overview, the engine page, an index), those pages or their sections
  (`path.md#anchor`), so a change below makes it suspect in turn; for a
  page of rules, the pages whose rules it restates or the code that
  applies them. Decision records and generated pages name none; a list too wide to judge asks to
  be narrowed. A push says which
  docs your commits made suspect: fix the prose your change made wrong. A
  pull request need not reach 0 suspect
  ([ADR-0051](docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr)).
- **Decisions** go in [docs/adr/](docs/adr/) ([what a record
  holds](docs/adr/README.md)); a finding, a measure or a try stays in its
  issue or pull request.
- **Pull requests** only reach `main`, the checks green; a person accepts
  yours with a label, and the forge merges it
  ([the merge policy](docs/merge-policy.md)). The CI runs the committer, the documentalist, golangci-lint
  and the reviewer on each one: a lint finding the change adds blocks,
  those on `main` before it do not; the inspector triages the new ones.
- **A try for real** is told in the pull request's description, under
  `## Tried`: what was run, where, the numbers, what was not tried
  ([ADR-0043](docs/adr/0043-a-try-is-told-in-its-pull-request.md)).
- Never commit a secret nor a forbidden term: the committer scans each
  commit with gitleaks.

## Releases

- **release-please cuts them**, from the pull request it keeps open; the
  maintainer accepts it with a label
  ([ADR-0017](docs/adr/0017-the-release-manager.md)).
- **The line takes a release once tried** on a copy, then pinned in its
  own pull request
  ([ADR-0071](docs/adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md)).
- **1.0, step by step**: [releasing workline 1.0](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/release-1-0.md).
