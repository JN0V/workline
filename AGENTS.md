# workline — for agents working on this repository

Read [docs/PRINCIPLES.md](docs/PRINCIPLES.md) first; every choice is checked
against it. Then only what the task needs:

| Task | Read |
|---|---|
| a role's behaviour | `roles/<name>/` (README for humans, facets for the AI, docs/ about the role) and docs/spec/role-contract.md |
| where a role stands | `roles/<name>/docs/status.md`: its criteria to leave beta, what is built, what is missing, each a link ([ADR-0043](docs/adr/0043-a-try-is-told-in-its-pull-request.md)) |
| the engine | docs/spec/ (role contract, routing, gates, model grid, conformance, multi-repo) and docs/adr/ |
| what exists elsewhere | docs/research/README.md: what was found; new research goes in its issue |
| what comes next | the GitHub issues (`gh issue list`) |

## Through the line, never around

Whatever the agent, a person's assistant works the way the line does
([ADR-0068 §5](docs/adr/0068-the-line-steps-back-on-its-own-drift.md#5-the-persons-assistant-goes-through-the-line)):

- **A specific act** the person asked for (fix this file, build this
  issue): you are a contributor. workline's local roles run on your
  commits (below), never skipped with `--no-verify`; push a branch, open
  the pull request; the policy or the person's label accepts it (below).
- **A body of work** (a series of changes, a night's run, a session on
  its own, a fleet of subagents): write issues ([below](#writing-issues));
  the line builds them. Open no pull request of your own for them.
- **Until V1, from 2026-12-04**: the line is stopped on workline; a body
  of work is built by sessions as contributor pull requests
  ([ADR-0078 §6](docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1)).
- **A contributor pull request merges by the policy** where the config
  lists `contributor`
  ([ADR-0079](docs/adr/0079-a-contributors-pull-request-merges-on-an-independent-review.md)):
  the line's verdict passed on its head, the reviewer's summary names
  that head with no finding open that blocks or is Important. A revert
  is the person's veto. A comment of theirs holds it.
- **The person's label stays** for a file `CODEOWNERS` lists, a
  release, a pin, a review not whole.
- **Never around the line**, whoever asks: no `--admin`, no ruleset or
  branch protection edited, no push to `main`, no auto-merge turned on,
  no `workline:accepted` (nor `-whole`) but as the next bullets say.
- **Told "merge it"**, for one that waits: ask the person for their label;
  that is all.
- **A person's yes is assisted, never delegated**
  ([§7](docs/adr/0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated)).
  Told "accept it in my name", or to sign anything in their name, you
  may put their label or their sign-off only when all three hold:
  - **that item, now**, on their explicit instruction;
  - **on an independent analysis**: a run other than the change's
    author, not briefed with its conclusion; if yours came from
    whoever wrote the change, you included, say so, give an
    independent one, and wait for their yes on it;
  - **traced**: a comment names who instructed it, on which summary.
- **No standing yes**: an order kept for later, in memory or anywhere
  ("the panel signs for me", "merge after a re-check"), gives none;
  silence never does
  ([ADR-0060 §1](docs/adr/0060-the-person-is-on-the-loop.md#1-questions-time-out-as-lazy-consensus)).
  Sign-offs agent panels posted in a person's name are not counted.
- **The line broken**: the person's pull request fixes it, on their
  label; when no head can get `workline/accepted`,
  [the emergency](docs/engine/merge-policy.md#the-emergency) is the
  person's own, by hand.

## How we work

- **Borrow before building**: research what exists, in the ecosystem's words,
  before designing anything new (what was found is in
  docs/research/README.md; new research goes in the issue, the record
  keeps what was borrowed and from whom).
- **Write down what decides, once**: a decision in docs/adr/ ([what a
  record holds](docs/adr/README.md)); work to do or parked as a GitHub
  issue ([ADR-0018](docs/adr/0018-the-product-owner.md)). A finding, a
  measure, a plan or a try stays in the issue or pull request that used it,
  which the record links. No working paper in the tree; nothing in chat,
  memory or a local file.
- **Docs follow the code, in a chain**: each hand-kept page names a short
  `sources`, with the commit it was `checked` against: a few code files or
  folders for a page that describes code; for one that sums up others (an
  overview, the engine page, an index), those pages or their sections
  (`path.md#anchor`), so a change below makes it suspect in turn; for a
  page of rules, the pages whose rules it restates or the code that
  applies them. ADRs and generated pages name none; a list too wide to
  judge asks to be narrowed.
  Where the documentalist says `suspect`, fix the prose your change made
  wrong and move `checked` of the pages you read; 0 suspect is not required
  ([ADR-0051](docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr)).
  The tests that read the docs as they stand skip on a pull request
  (`WORKLINE_DOCS_TESTS=1` runs them); their weekly run is off until V1
  ([ADR-0078 §6](docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#6-the-line-stops-working-on-workline-until-v1)).
- **Each decision where it can be proven**
  ([ADR-0077](docs/adr/0077-each-decision-where-it-can-be-proven.md)):
  mechanics in tested code, judgement in the prompt; no line count.
- **Conformance first**: a mechanical behaviour starts as a case in
  tests/conformance/cases/, a judgement one as an evaluation case
  ([principle 7](docs/PRINCIPLES.md));
  one the engine does not pass yet names its open issue, `red: "#n"`,
  and is skipped once it failed: it never lies. README's
  case count is a derived block: leave it as it is, gardening regenerates
  it on `main` after the merge (ADR-0027).
- **Try it for real** before calling it done (a copy of a real repository, a real
  agent call). Tell what was tried, and what was not, under `## Tried` in the
  pull request's description; status.md links to it
  ([ADR-0043](docs/adr/0043-a-try-is-told-in-its-pull-request.md)).
  - **A fix runs the roles it touches for real**, once, on a clone of the
    current trial copy, with a fake forge or local pushes: a fix's run
    never changes the copy itself, only a pin's try does
    ([ADR-0063](docs/adr/0063-every-open-issue-is-due-waiting-or-done.md#working-agreements)).
    Told under `## Tried` in its own pull request, its fresh tokens said.
  - **A pin's try is `scripts/try-release.sh <version>`**, run by the
    person on the permanent copy itself: the pin's pull request links
    the copy's merged upgrade pull request and the round's merged pull
    request under `## Tried`
    ([ADR-0071](docs/adr/0071-the-line-runs-a-pinned-release-tried-on-a-copy.md#amendment-2026-11-24-a-try-is-a-script-on-the-permanent-copy)).
  - **Which roles**: those whose behaviour the change touches, through a
    shared engine package too. Their outputs are kept as the simulator's
    inputs once [#1079](https://github.com/JN0V/workline/issues/1079)
    lands ([#1198](https://github.com/JN0V/workline/issues/1198)).
- **Commits**: conventional, atomic, each one builds; workline's own hook checks
  the messages. Explanations go in docs, not in commit bodies.

## Writing user docs

For README.md, docs/ outside spec/, adr/ and research/, and each role's
README and docs/ pages other than status.md:

- **Three kinds, for a human**: how the whole works (one page), the engine
  (one page, with its parts below: install and CI per forge,
  troubleshooting, the role contract, a generated reference), each role
  (its README); a page below one of them for a part a person reads alone.
- **A size is a question, never an order**: a page that seems too big or
  too small, a set that seems too big, asks what its reader needs. The
  answer is a judgement: leave it and say why, cut, delete, regroup, or
  split for a reader's reason; never split nor squeeze to pass a count.
- **Less, not denser**: bullets, short prose. Before adding, find what the
  addition replaces; what repeats another page is a link; what tells the
  code file by file, or how it got there, is not a user doc.
- **An overview stays an overview**: the README, docs/overview.md and other
  front tables hold one short sentence and a link per row; no ADR lists,
  settings or edge cases. Detail goes on the role's page or a page below it.
- **A user page says what and how, in its own words**, linking every page
  it names; it cites no ADR nor issue: the why is the record's, the history
  the issue's. A page written before is brought to it as a change touches
  it. Contributor pages (this one, CONTRIBUTING.md, docs/spec/, docs/adr/)
  link what they cite.
- **Diagrams readable at a glance**: macro blocks first, a few words each;
  detail goes in the text below. Each role's README opens with one.
- **Install covers a person's machine and CI per forge**; the README
  links to the docs early.
- **The agent is a choice, never imposed**: none, `claude`, `cmd:<any
  command>`. An example naming one agent says the others exist.
- **No unexplained internals**: no sandbox issue numbers, token histories
  ("430k before #147"), other projects by name, internal words ("vouched",
  verdict codes) left unexplained to a newcomer. A measure or a try's
  numbers stay in its issue or pull request; a user doc says what its
  reader needs from them (a typical cost) in its own words.

## Writing issues

An issue opened in a session follows the product owner's rules
([writing an issue](roles/product-owner/docs/writing.md), with two
examples):

- **The person's part on top**: Need in one line (who needs what, why),
  one real example (names, numbers with units, a real command or
  output), Validation as named Given / When / Then scenarios.
- **A line `---`, then the builder's part**: Verification, Scope. File
  paths and issue numbers go there, not in Need nor Validation.
- **A bug**: who it hurts, then Steps to reproduce, Expected, Actual,
  the version.
- **Short sentences**, one idea a bullet, no number you did not see.
- **For a person**: a part only a person can do (a path CODEOWNERS
  guards, a try on a trial copy, a real measure) goes in a linked issue
  titled `For a person: …`, assigned to the path's owner; the line's
  issue holds only what the line can finish
  ([#2186](https://github.com/JN0V/workline/issues/2186)).
- **The parent's `Left` note** points to the `For a person:` issue;
  the line may then close the parent.

## Build and test

```sh
go build -o ~/.local/bin/workline ./cmd/workline
go test -count=1 ./...     # -count=1: the conformance suite builds the engine itself
golangci-lint run --new-from-merge-base=origin/main ./...   # 2.15.0: a lint finding a pull request adds blocks it
WORKLINE_EVAL=claude go test -count=1 -timeout 60m ./tests/evaluation/   # real agent, costs tokens
```

The engine is one Go binary (ADR-0001), configured in YAML; core roles need
nothing but git and the engine.

## workline runs on its own commits

Where workline's global hooks are installed, this repository goes through its
own line (.workline/config.yaml):

- **commit-msg** — the committer. A subject holding a code like `AC-3` is
  refused, then rewritten by the agent, 30 s at most (ADR-0050); one over 72
  characters is weighed by the agent, shortened or kept with its reason,
  and said, never refused alone. The hook prints the message it committed.
  Check it: write subjects that pass.
- **pre-push** — the committer on the commits pushed, then the documentalist,
  with no agent: it lists the docs they made suspect. The review is on the
  pull request (ADR-0011): `main` takes pull requests only, the checks
  green and `workline/accepted` set by workline's App; its bypass list is
  empty, the person included
  ([nobody bypasses `main`](docs/engine/merge-policy.md#nobody-bypasses-main)).
  Push a branch and open the pull request when the person asks; the
  person accepts it with the label, and the forge merges it, or by the
  project's merge policy with no label (ADR-0042).
- **secrets and forbidden terms** — the committer scans each commit with
  gitleaks. A gitignored `.gitleaks.toml` link, when present, points to terms
  that must never reach this public repository, as gitleaks rules. Never
  commit the list, nor copy its terms anywhere; audit with `gitleaks git`
  (the whole history), not `gitleaks dir`, which skips a file it takes for an
  archive.
