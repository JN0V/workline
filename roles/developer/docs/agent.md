---
sources:
  - internal/agent/claude.go
  - internal/agent/command.go
  - internal/agent/prompt.go
  - roles/developer/code/developer.go
  - internal/agent/closing.go
  - roles/developer/code/words.go
  - internal/kit/devmark
  - roles/developer/code/thread.go
checked: 7c650fc50
verified: agent:claude-code
---
# The agent: where it works, what it gets

Part of [the developer](../README.md). Its design:
[ADR-0056](../../../docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md).

The agent is a choice: none, `claude`, or `cmd:<any command>`.

## Where it works

- **A worktree** of the commit its code starts from: the tester's
  Draft, or the commit the run read; in a review round, its pull
  request's head ([the review loop](review-loop.md#a-round)). It reads,
  edits and runs commands there, never under `.git/`
  ([the bounds](bounds.md#a-worktree-its-diff-is-the-code)).
- **Its diff is its code**, held to the bounds once it is done
  ([the bounds](bounds.md#a-worktree-its-diff-is-the-code)), then
  proven on a fresh tree ([the proof](proof.md#a-fresh-tree)).
- **The rights of whoever runs it**: on a machine, the person's; in
  CI, the job's. Nothing refused, said once in the
  run's output and in the pull request; the forge's guards decide what
  merges ([the pull request](pull-request.md#who-opens-it)).

## What each agent gets

| Agent | How it runs |
|---|---|
| none | not run: the issue is named, nothing claimed |
| `claude` | `claude -p` in the worktree, with tools ([below](#claude)) |
| `cmd:<any>` | run in the worktree, the question on its input; `WORKLINE_WORKTREE`, `WORKLINE_MAX_TURNS`, `WORKLINE_MAX_SECONDS` set |

## Its task

- **The issue**: its title, its body, then its comments, oldest
  first, each with who wrote it, where they stand and when.
- **The comments, by the product owner's trust rules**
  ([ADR-0038](../../../docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md#who-counts)):
  - workline's own records left out, their count said: a comment
    whose last line is workline's marker, written by workline's
    account or a bot;
  - a comment quoting a marker kept, the marker defused;
  - a person of the project's quoted whole;
  - a bot's or an outsider's said as such, its text in a fence, as
    data, cut at 3,000 characters; past five of those, the oldest left
    out, and said;
  - an outside reporter's comment never a person's.
- **Bounded**: 40,000 characters for all the comments, the newest
  first; the latest person's comment is always given whole, what is
  left out said.
- **The latest comment of a person of the project is named**. What it
  weighs against the body, the role's
  [instruction](../prompts/instruction.md) says: where they disagree,
  the comment wins.
- Then its Scope as a hint, the frozen tests and the test command.

## claude

Checked against Claude Code 2.1.314; each flag in its `--help`:

- **Tools**: `--tools Read,Edit,Write,Glob,Grep,Bash`: read, edit,
  search, and a shell to run the tests. No web tool, no MCP server
  (`--strict-mcp-config`).
- **No person asked**: `--permission-mode dontAsk` with the same tools
  in `--allowedTools`: those run, anything else is denied.
- **Bounded**: `--max-turns` from `ai-max-turns`; killed at
  `ai-max-seconds` with the commands it started
  ([the caps](proof.md#the-caps)).
- **No session kept**: `--no-session-persistence`.
- **Its prompt**: Claude Code's own, for its tools, then the part
  every call of the role shares, in a file
  (`--append-system-prompt-file`), read back from cache on the next
  call; the task on stdin
  ([the prompt](../../../docs/spec/role-contract.md#facets)).
- **The repository does not configure it**: `--setting-sources user`,
  the person's settings only. The worktree's `.claude/` settings
  (hooks, permissions) and `CLAUDE.md` are not loaded: a hook there
  would run a command, a permission widen its tools. It may read the
  project's conventions as any file.
- **Its shell without its login**: `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1`;
  Claude Code takes its key or token out of the commands' environment.
- **Its shell's tools, on Linux**: so scrubbed, Claude Code runs each
  command boxed by bubblewrap, its network through socat. Either
  missing, no command runs: the engine does not ask the agent, its
  finding `agent-unavailable` names what to install. The GitHub
  template installs both with the agent, in about 7 s
  ([#900](https://github.com/JN0V/workline/issues/900)); the GitLab
  image holds both
  ([#906](https://github.com/JN0V/workline/issues/906)).
- **Its sandbox started once first**: a container the runner does not
  let create a namespace refuses bubblewrap, installed or not (Docker's
  default profile). The engine starts it once; refused, the agent is
  not asked, its finding names the runner to change
  ([on GitLab](../../../docs/gitlab/tester-developer.md#the-developer)).
  Its sandbox is never dropped: its commands would hold its login.
- **Its sandbox's files removed**: so scrubbed, Claude Code creates 17
  empty files where its folder lacks them (`.env*`, `package.json`,
  lock files) and lists them in `.git/info/exclude`, which a worktree
  cannot hold. Once it ran, the engine removes each one it created
  that is still empty
  ([#745](https://github.com/JN0V/workline/issues/745)).
- **What it used**: `--output-format stream-json --verbose`; its
  turns, fresh tokens, cache reads and the tools it used, one count a
  tool, go in the claim's record.

## The model

- **Opus at medium effort** by default: the role asks the `frontier`
  tier ([the model grid](../../../docs/spec/model-grid.md)), which
  Claude reads as `opus`.
- **About 2.5 times the fresh tokens** of Sonnet with the old prompt:
  70.5k a case against 28.4k on the bench; cache reads 4.3 times.
- **Why**: reliability over tokens, the owner's choice of 2026-11-27.
  On 11 replayed send-backs, Opus with the checklist below scored
  16, 16, 15 of 19; Sonnet with it 7, 12, 7
  ([the bench](../../../docs/research/diagnosing-a-role-findings.md#developer)).
- **Its instruction opens with a checklist**: each sentence of the
  issue done and tested, a new test red without the change, callers
  and callees opened, uses elsewhere brought in line, the whole suite
  run last, what worked before kept, what is left listed in
  `.workline/left.yaml`
  ([the instruction](../prompts/instruction.md)).
- **Then a review of its own diff**, before it answers, re-read
  against the issue: each Validation true for the Need's reason, not
  only its words; docs still telling the old behaviour searched for;
  no constant copying a setting that has a name; no judgement or model
  text in code where the project keeps it in a prompt. A pass of the
  same agent, told in its instruction: no engine step, no checker
  ([ADR-0077](../../../docs/adr/0077-each-decision-where-it-can-be-proven.md)).
- **Another model, for the developer alone**: `--ai
  claude:sonnet@medium` on `workline develop`
  ([the agent](../../../docs/usage.md#the-agent)). In CI, its
  workflow sets `ai=claude` twice, in the job that proposes and in
  the review round's job: change both lines.
- **Not for one role**: `ai:` in `.workline/config.yaml` changes every
  role run with no `--ai` (the auditor and the documentalist too) and
  forces the effort it names.
- **Watched**: the first 10 pull requests on Opus, for send-backs,
  agent runs stopped at `ai-max-seconds` (the checklist runs the
  suite more than once inside the agent's time; a slow suite can
  spend it), and fresh tokens a run.
- **Going back**: `tier: standard` in its `role.yaml`, one line. The
  checklist stays: Sonnet with it took about 1.2 times the fresh
  tokens of the old prompt, and runs the whole suite each time.

## The question

It names the code, never pastes it; the agent reads it in its worktree:

- the issue, whole;
- the Scope, a hint, the tests beside it; any file the change needs
  may be changed, but the guarded ones ([the bounds](bounds.md));
- the tester's frozen tests, by path, and how to object to one;
- the test command, the tester's `test-command`, or why its setting
  could not be read;
- its bounds: turns, seconds, no commit nor push.

It answers with its edits; its diff is its code
([#746](https://github.com/JN0V/workline/issues/746)):

- **An objection goes in a file**, `.workline/objections.yaml` in its
  worktree, a YAML list the question shows: the engine reads it, then
  takes it out of the diff.
- **Why a file beyond the Scope** goes in `.workline/beyond.yaml`,
  `path: why`, one line each: read, taken out of the diff, listed on
  the pull request ([beyond the Scope](bounds.md#beyond-the-scope)).
- **Its pull request's summary goes in a file**, `.workline/subject`,
  one line: read, taken out of the diff, checked, never cut; a second
  line refuses it
  ([its commits](pull-request.md#its-commits)).
- **Its last message is `[]`**: the question says the engine reads it,
  YAML only.
- **What is left is its agent's to say, in a file**: each part that
  keeps the issue open (a Validation scenario not met, a part only a
  person may do, a try it could not run that no linked issue holds)
  is an item of `.workline/left.yaml` in its worktree, `- what is
  left: why`. The engine reads the file and takes it out of the diff;
  it reads no prose for it
  ([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
- **What it cannot do goes to who can**
  ([#2573](https://github.com/JN0V/workline/issues/2573)): an item's
  `to` field names who does it, `product-owner` (an issue to open, or
  this one to change) or `person`, the default.
  - Each item new since the last list is posted once, in one new
    comment on the issue, which the forge mails, under its owner.
  - The engine routes by the field, never by the item's words.
  - A change a frozen test needs is the tester's, as an objection
    in `.workline/objections.yaml` (above), never an item.
- **Done is the issue's Validation done**, each scenario true of the
  code: tests green are not enough.
- **Closing words that do not read never cost the code**: it is still
  bounded, proven and pushed, ready or a Draft by the proof alone.
  - A YAML list among prose is read alone, said (`answer-mended`),
    when an item is of a kind the role writes.
  - Nothing reads, or prose closed by `[]`: the words go as they came
    on the pull request, said (`agent-words-unread`), so nothing is
    lost; with no pull request, in its claim on the issue.
  - Words keep nothing open: a note goes under "Noted by its agent",
    closing words that did not read under "Its agent's words, unread".
    Only an item of `.workline/left.yaml`, or a file refused as a
    person's, makes the pull request `Part of #n`
    ([its body](pull-request.md#its-body)). A list that does not read
    as YAML keeps the issue open too, shown as it came.
  - A closing word in them (`Closes #12`) is broken: a merge closes no
    issue the agent's words name.
  - An objections or reasons file that is a link, or a folder: never
    followed nor read, removed, said.
- **The same for a `cmd:` agent**: its output is read so.

## Not yet

- **Its shell boxed in its worktree, settings of ours**: Claude Code's
  sandbox boxes its commands on GitHub's runner (tried there), with its
  own defaults; workline sets no `allowWrite` nor `allowedDomains`
  yet, and a container runner may not give the user namespaces it needs
  ([#719](https://github.com/JN0V/workline/issues/719),
  [ADR-0056](../../../docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md#amendment-the-agents-settings-and-its-shell)).

- **Tokens and time a run, measured** with a real agent: step 7 of
  [ADR-0056](../../../docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md).
