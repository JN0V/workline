---
sources:
  - roles/developer/code/pullrequest.go
  - roles/developer/code/subject.go
  - roles/developer/code/developer.go
  - internal/engine/engine.go
  - internal/agent/claude.go
  - roles/reviewer/code/once.go
  - internal/kit/devmark
checked: 8891b61fc
verified: agent:claude-code
---
# The pull request

Part of [the developer](../README.md). Step 4 of
[ADR-0054's plan](../../../docs/adr/0054-the-developer-takes-a-ready-issue-to-a-pull-request.md#build-plan).

```mermaid
flowchart LR
  draft["The tester's<br/>Draft"] --> code["Its code<br/>on top"]
  code --> pr["Pull request<br/>to the default branch"]
  pr --> review["The reviewer,<br/>at model"]
```

## Where it starts

- **From the tester's Draft**, `workline/tester/issue-<n>`, when one
  is open: its acceptance tests are on the branch, so the proof runs
  them ([the proof](proof.md)).
- **The agent reads them** in its worktree, a checkout of the Draft:
  its question names their paths, and the Scope's, never pastes them
  ([the agent](agent.md#the-question)).
- **A review round** has no worktree yet: its question holds each file
  of the Scope as its branch holds it; past about 25k tokens, a file
  is named only. Without them, a real agent wrote no patch
  ([measured](status.md#measured)).
- **Its pull request goes to the branch the run is on**, the default
  branch in CI, never to the tester's. Merged, it brings the tests with
  it.
- **The default branch moved since the Draft**: its code, applied on
  the run's checkout, is merged onto the Draft; the default branch's
  own changes stay out of its commits. A conflict opens nothing
  ([below](#when-it-does-not-open)).
- **No Draft**: its code starts from the commit the run read.
- **Run again**, its branch is rebuilt: the tester's commits on it, even
  those the tester has since rewritten, are no person's; a person's
  commit leaves the branch to them.

## Who opens it

- **The engine, at apply**, with the forge's token the job holds: in CI
  the App's ([ADR-0044](../../../docs/adr/0044-the-apps-key-stays-with-the-default-branchs-runs.md)).
- **No forge token in its environment**: the engine calls every agent
  with the forge's tokens, the App's key, the signing key and what a CI
  job holds that mints or carries one (GitHub's OIDC request token,
  GitLab's job token in its registry password and clone URL) taken out
  of its environment; its own login passes.
- **The forge guards the project, not the agent's environment**
  ([ADR-0058](../../../docs/adr/0058-the-forge-guards-the-project-not-the-agents-environment.md)):
  - on a machine, the agent has the person's rights, their git
    credentials included, as their own coding agent has; nothing is
    refused;
  - in CI, the templates' proposing jobs keep no write token in the clone
    ([the triggers](triggers.md#what-both-need));
  - the run says it once, `agent-rights` in its output, and its body
    under `## Verification`;
  - what merges, the forge's guards decide: protection, required
    checks, the review, the merge policy.

## Its commits

- **Its tests apart**: a file with `test` or `spec` a word of its name
  (`x_test.go`, `test_x.py`, `x.spec.ts`, `XTest.java`; not
  `latest.go`, nor a hidden file like `.env.test`), or in a test
  folder, goes in a commit of its own; its
  code in another.
- **Subjects the project's commit check passes**: `type(scope): summary`
  ([#736](https://github.com/JN0V/workline/issues/736)):
  - type: `test` for its tests; for its code, the issue's kind: `fix`
    (bug), `feat` (feature, or no kind); a task by what its code
    changes ([#2198](https://github.com/JN0V/workline/issues/2198)):
    - `fix` when it changes shipped code, so that release tools list it
      and bump its package; its body asks a person to mark a breaking
      change when it removes or renames a public name (`fix!:` in its
      title, before the merge);
    - `chore` when it changes only docs, CI, tests or a tool's dotfile;
    - the merge policy reads the issue's kind, never this type;
  - scope: the folder every path of the issue's Scope sits in, none
    when they share none;
  - summary: the one its agent writes in `.workline/subject`, one
    line, the room left said in its question, its own `type: ` dropped;
    else the issue's title; each lower-case first, its references, its
    closing dot and the codes the committer refuses taken out; else
    `the code of #<n>`: the first that passes the commit check, never
    cut;
  - a review round's fix: `fix: the review's findings on #<n>, round <r>`.
- **Its title is its code's subject**, a Draft's too: checked where a
  squash lands it, with the forge's ` (#N)` and a `Draft: ` prefix (the
  engine allows for it on every forge)
  ([ADR-0051](../../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md));
  an agent's summary refused is said (`subject-refused`).
- **Each carries `Workline-Role: developer`** and the model that wrote
  it, as every commit workline makes.

## Its body

| Section | What it says |
|---|---|
| first line | `Closes #<n>`; `Part of #<n>` only when a part is left for a person: merged, the issue stays open. A path the issue's Scope names that only a person changes, untouched and not refused, is a mention: it leaves nothing ([#2645](https://github.com/JN0V/workline/issues/2645)) |
| `## Left for a person` | on top, only when a part is left: each file refused as only a person's to change (a gate's, the CI's, a steering file, not text); each of the issue's Validation scenarios its agent's `Not done:` words name by its whole name, case and all, as the issue writes it, with those words; a try its agent says not run, whatever its opening words (a paragraph opening on `Not tried` or `Not run`; one speaking of a try that says it not run, or never tried; `Not done:` words of a try) that no open `For a person:` issue linked to the issue (a sub-issue or blocker of it, or one either body names), and named by its agent, holds. An issue with no Validation scenario: its agent's note and its `Not done:` words, as they are |
| its one line | "proven on the project's tests" only when nothing is left and no scenario is unproven; else the tests green, and what they do not prove |
| `## Changes` | its code, its tests, the tester's acceptance tests it starts from |
| `## Unproven` | each scenario the tester said no test proves, with its reason, for [the reviewer's tests lens](../../reviewer/docs/run-lenses.md#4-the-lenses); only when one is |
| `## Beyond the Scope` | each file changed beyond the issue's Scope, its agent's reason; only when one was ([the bounds](bounds.md#beyond-the-scope)) |
| `## Measure` | a change to the line's own mechanics: the one measure it should move, one of five (runs a day, fresh tokens per issue, rounds, send-backs, rate-limit failures), its value now and the direction expected, as its agent wrote it in `.workline/measure`; one naming none of the five is said so ([#2530](https://github.com/JN0V/workline/issues/2530)); only when one was |
| `## Left out` | each other file refused at apply (a frozen test, a path out of the worktree), and why; only when one was |
| `## Noted by its agent` | its agent's note of a part not done that names none of the issue's Validation scenarios: said, it keeps the issue open not; only when one is |
| `## Verification` | with whose rights its agent ran; what ran and its result, each cap reached ([the proof](proof.md)) |
| `## Tried` | at its head: its Draft state; its tests on a fresh checkout; the project's checks on the forge, pending while they run; each try its agent reports in its notes or closing words (a paragraph opening on `Tried`, `Ran` or `Run`); each try it says not run, and why, marked when a `For a person:` issue holds it; what was not tried: the issue's Verification commands but for those tries, a person's use |
| `## From a person` | a person's edit of the description, kept as they left it; only when one was ([below](#rewritten-at-each-head)) |

### Rewritten at each head

The description says what is true at its pull request's head, not at
its opening ([#2572](https://github.com/JN0V/workline/issues/2572)):

- **Each review round** writes it again at the round's end, a new head
  pushed or not: its first line (`Closes`, or `Part of` and what is
  left, by the rule above), its proof, its Draft state, its tries. A
  round's `Not done:` note replaces its agent's earlier one under
  `## Left for a person`; a round with none keeps it.
- **Marked ready** once every project check at its head is green, its
  Draft state and its checks are said again there.
- **The engine's last description is kept in its record**, whole up to
  20,000 characters, its digest always. Each round compares the live
  description with it: the same, it is the engine's to rewrite; not the
  same, a person edited it. What they added below the engine's part, or
  the whole description when they edited that part, goes under
  `## From a person`, below the engine's part; no round rewrites it.
- **A pull request opened before** has no description in its record:
  one opening on its `Closes` or `Part of` line, with its `## Tried`,
  is the engine's; any other is kept as a person's.
- **The engine rewrites it only on the role's own branch**, asked by
  `describe: true` beside `body:` in `out/merge-request.yaml`; a forge
  that rewrites none says `not-described` in the run's output. Cases
  `developer/round-rewrites-its-description`,
  `green-draft-ready-description`.

## A Draft behind the default branch

The default branch moved after the tester pushed its Draft
([#1941](https://github.com/JN0V/workline/issues/1941)):

- **It merges clean**: the default branch is merged into the Draft, in
  the run's clone only. Its agent starts there, on the default branch's
  paths. Its branch starts from the same merge, committed by the engine
  at apply; the tester's branch is never pushed.
- **It conflicts**: no agent is asked, nothing claimed. The issue is
  blocked, the files in conflict named on it; the tester or a person
  brings the Draft up to date, then moves the issue back.
- Cases `developer/pr-from-draft-behind-a-moved-file`,
  `draft-conflicting-with-main-blocks`.

## When it does not open

A conflict on the Draft, a forge that refuses it: the engine applies at
once what the developer asked for that case
([#856](https://github.com/JN0V/workline/issues/856)).

- **The first time on the issue**: the claim given back, `workline:ready`
  back on; the claim's comment says
  what failed, the git or
  forge error as it came. The next run takes the issue again.
- **The second time**: the issue blocked, the claim off, the reason in
  the same comment. A person fixes the cause and moves it back by its
  label.
- **Counted in the claim's record**, `"unopened": n`, read at the next
  pick: one retry, never a loop.
- **The run blocks**, `not-opened` in its output; the working tree is
  left as it was.
- **A forge out of reach** is not a failure: the claim stays, and
  `workline apply <run>` resumes it.

## Its record

- **Hidden in workline's own comment** on the pull request, kept up to
  date: the issue, the commit it starts from, its code and tests files,
  the proof, the caps, the refusals, the last description the engine
  wrote and its agent's last `Not done:` words.
- **For its next runs** (the review loop, step 6) and **the auditor**,
  whose weekly sample draws its code once merged
  ([ADR-0046](../../../docs/adr/0046-the-auditor-re-checks-every-roles-acts.md#amendment-2026-10-29-the-developers-row)).

## How it is judged

- **The reviewer's floor rises to `model`** on a change whose commits
  the developer made: a finding is verified only by a judge of another
  model than the one that found it (`judge-at-least-by-role`,
  [the reviewer](../../reviewer/README.md)).
