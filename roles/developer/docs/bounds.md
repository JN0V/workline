---
sources:
  - roles/developer/code/bounds.go
  - internal/base/worktext/scope.go
  - roles/developer/code/developer.go
  - roles/developer/code/worktree.go
  - roles/developer/code/words.go
  - roles/developer/code/prbounds.go
  - defaults/ci/github/workline-bounds.yml
  - defaults/ci/gitlab/workline-bounds.gitlab-ci.yml
  - internal/checks/steer
  - internal/line/issue/devmark
checked: c86531454
verified: agent:claude-code
---
# The bounds: what its code may never touch

Part of [the developer](../README.md): the files its agent's code is
held off, by the engine, with no agent.

```mermaid
flowchart LR
  agent(["Agent"])
  patches["<b>Patches</b><br/>and objections"]
  post["<b>Post</b><br/>no agent"]
  kept["<b>Applied</b><br/>beyond the Scope listed"]
  refused["<b>Refused</b><br/>guarded files"]
  agent --> patches --> post --> kept
  post --> refused
```

The issue's Scope is a hint, not a fence: a file beyond it is applied and listed on the pull request
([below](#beyond-the-scope)). Only guarded files are refused.

## What it checks

The agent proposes patches, or edits a worktree
([below](#a-worktree-its-diff-is-the-code)). The engine's judge step,
with no agent, checks each file a patch touches, in this order. The
first rule that matches refuses the whole patch, whatever the Scope:

| Rule | The file is… |
|---|---|
| `outside-repo` | a path out of the repository (`../x`, `/etc/x`) |
| `gate-file` | under `.workline/`, `.github/workflows/`, `.github/actions/`, `.gitlab/ci/`, or `.gitlab-ci.yml`; a script a gate's check runs; a check's `config` |
| `steering-file` | a path the project's `CODEOWNERS` lists, the files that define oversight ([what never merges alone](../../../docs/merge-policy-normal.md#what-never-merges-alone)); an agent file (AGENTS.md, CLAUDE.md…); with no `CODEOWNERS`, a page an agent file links to or imports. A catch-all rule, one that lists every file (`* @team`, say): the developer changes none, the refusal names that line, and `workline doctor` warns of it |
| `acceptance-test-edit` | a test the tester froze on its open Draft ([the hand-over](../../tester/docs/hand-over.md)) |

Another role's prompt, a role's folder, a file named a prompt are
applied: the reviewer reads them.

Any other file is applied. One the Scope does not hold, as read next,
is beyond it: listed, never refused.

**What the Scope holds**: its paths and globs, the product owner's
`sources`, and the tests beside them, new ones too:
[what the Scope holds](bounds-scope.md).

**Every patch refused** when the engine cannot read the gates' config
or the files that steer agents (`bounds-unread`), the error said,
rather than one let past.

A diff's files are those `git apply --numstat` names, as the engine
applies it: a patch git reads no file in is refused (`patch-unread`).
The diff is read both ways, so a rename or a copy is checked on both
sides; a name git quotes is read back. A gate's `config`
path is compared cleaned (`./x`, `x/`); a folder covers its files.

## A worktree: its diff is the code

Its agent works in a worktree, a checkout of its own (what each agent
gets: [the agent](agent.md)).

- **Where**: the commit its code starts from (the tester's Draft, or
  the commit read), checked out in the run's folder. The agent runs
  there, its path in `WORKLINE_WORKTREE`, and edits in place.
- **Never under `.git/`**: a run's folder there (the default, no
  `WORKLINE_RUNS_DIR`) has its worktree in a temporary folder of its
  own, its path in the run's `worktree.at`: Claude Code edits no file
  under `.git/`.
  An interrupted run's tree is removed with its run, 50 runs later.
- **What is taken**: the diff against that commit, new files in,
  whatever the agent committed, a deleted file a deletion; one patch a
  file, held to the rules above. An executable script edited keeps
  its mode; a new one lands executable.
- **Not its code**: the empty files `claude` creates for its sandbox
  (`.env*`, `package.json` and 15 more), removed once it ran
  ([the agent](agent.md#claude)). An empty file the agent writes, such
  as an `__init__.py`, stays its code.
- **Refused before the rules**: a link out of the tree
  (`symlink-out`); another link, a binary, a submodule (`not-text`).
- **Reverted**: a refused file leaves nothing on the branch; one only
  a person changes is posted on the issue as its agent wrote it,
  fenced, three at most, for them to apply: never applied. The
  worktree goes once the agent is asked no more.

## On the pull request

The same rules hold on its pull request, as a check on the agent's
commits; a guarded file only a person's commits changed does not block:
[the bounds on the pull request](bounds-check.md).

## Why these rules

- **Gate files**: a gate checks the code; the code's author never
  changes what checks it. Only a person does.
- **Steering files**: they steer every agent, the developer's too.
  Whatever the Scope says, a person changes them.
- **Frozen tests**: the tester wrote them from the issue's scenarios,
  before the code ([the hand-over](../../tester/docs/hand-over.md)).
  The developer objects; it never edits them.
- **No fence on the Scope**: the Scope is written before the code; the
  files a change needs are the developer's to find, as a human
  developer's are. An edit off the task is judged by the reviewer, and
  belongs in another issue
  ([principle 8](../../../docs/PRINCIPLES.md)).

## Beyond the Scope

The developer owns the files: a change may need one the product owner
did not foresee, a build file, a test fake, a helper.

- **Applied**: never refused, never asked of the product owner; no
  `workline:scope-ask`. A change bigger than its issue raises a
  question of its size, never a refusal.
- **Its reason**: the agent writes one line for each such file in its
  worktree's `.workline/beyond.yaml`, `path: why`, as
  [its question](agent.md) says; the file never reaches the branch.
- **Listed**: under `## Beyond the Scope` on the pull request, each
  file with its reason, or "no reason given by its agent"; a review
  round lists its own in its commit's message and its comment. The
  verdict says them (`beyond-scope`, info); the record keeps them.
- **Judged**: the reviewer's
  [reader](../../reviewer/prompts/tasks/verify.md) reads the list and
  flags a file off the task; [the auditor](../../auditor/README.md)
  samples the lists.
- **Before**: a file outside the Scope was refused, and the step asked
  the product owner to widen it. An issue still blocked by such an ask
  is read as before.

## What happens to a refusal

- **Left out**: the refused patch is not applied; the others are.
- **Said**: a `warn` finding for each file, named by its rule.
- **Recorded**: the claim's comment lists each file and why; its record
  keeps `refused: [{file, rule}]`, for the [auditor](../../auditor/README.md).
- **A person's file**, a gate's, one that steers agents, not text:
  named on top of its pull request, under
  [Left for a person](pull-request.md#its-body).

## What else it refuses

- **Labels and comments of the agent's** (`not-the-developers`): the
  claim is the engine's; it never accepts, merges, closes or moves an
  issue. Two comments are allowed: an objection, a note.
- **An objection** to a frozen test. The agent
  writes the test, its line, the scenario, the kind and why in its
  worktree's objections file, as [its question shows](agent.md); the
  file never reaches the branch. The engine
  posts it on that line of the tester's Draft, opened by
  `workline:objection`, in [the tester's form](../../tester/docs/objections.md).
  The tester keeps or rewrites the test.
- **The scenario as the issue spells it**: the question
  lists the Validation's scenario names in the file's form, and which
  test covers which, as the tester declared them. A test's id the
  tester declared (`CartTest.addsItem`) is posted on the scenario it
  covers, whatever its name.
- **Free-form, never held for its form**: the tester reads an
  objection as it comes. One naming
  none of the issue's scenarios, or no line, kind or why, is posted as
  its agent wrote it, on the test's first line when it names none.
- **One comment per test and line**: an objection still open on its
  line is not posted twice; one on another line of the same test opens
  its own. The developer's comment on the Draft counts those posted
  and those still open.
- **An objection to a test that is not frozen** for the issue, or
  when the Draft's commit cannot be read: refused, said.
- **Its notes on its own issue**: joined in one comment, inert (a
  code block kept; no heading, mention, forge command, nor closing
  keyword before a reference), cut at a line past 4,000 bytes; the
  same in [the pull request](pull-request.md). Elsewhere, refused.

## Not yet

- **A refused patch beside kept code is not asked again**: the code is
  applied without it, the refusal said; the proof (step 3) shows what
  is missing.
- **Where the code goes**: a branch of its own, proven, opened ready
  or as a Draft ([the proof](proof.md)); a refused file is said in its
  `## Left out` ([the pull request](pull-request.md)).
