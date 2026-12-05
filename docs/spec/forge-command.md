---
sources: [internal/forge/command.go, internal/forge/forge.go, defaults/ci/forgejo]
checked: 04d2af892
verified: agent:claude-code
---
# A forge plugged by a command — v1 (draft)

workline writes where the project lives (ADR-0016): GitHub and GitLab it
speaks natively, a project with none keeps its writes in the clone
(`forge: local`). Any other forge — Gitea, Forgejo, Bitbucket, one of your
own — is plugged by a command, the way a `cmd:` agent is:

```yaml
# .workline/config.yaml
forge: 'cmd:sh defaults/ci/forgejo/workline-forge.sh'
```

or `--forge 'cmd:<command>'` on a command line. A sample for Forgejo and
Gitea, whose API is GitHub's shape, is
[defaults/ci/forgejo/workline-forge.sh](../../defaults/ci/forgejo/workline-forge.sh). It answers
`all-issues`, a closed issue without its reason (Forgejo and Gitea keep
none), `close-merge-request`, `delete-branch`, `merge-requests`, and `comments`, each with its author and its day, of the project when they may
write to the repository — asked of Forgejo, which needs the token's user
to administer the repository: a refusal fails the operation —, a bot when
its id is negative (the ghost, the actions user) or its login ends in
`-bot` or `[bot]`, Forgejo saying nothing of bots, its own when the token's user wrote it (`own`), that user unread failing the operation; not yet the backlog's other operations (`issues`,
`close`, `milestones`, `set-milestone`, `set-body`, `set-title`,
`add-sub-issue`, `add-blocker`, `remove-blocker`, `closers`, `trail`, `ensure-label`, `label-events`, `react`), nor a merge request's `base`, nor a comment's `id`.

## One request, one run

Each operation the engine needs runs the command once, through `sh -c`, **in
the repository** (a forge CLI reads the project from its remote), with:

- on its input, one JSON object: `operation` and that operation's arguments;
- `WORKLINE_FORGE_OPERATION` naming the operation, for a script that
  dispatches before reading its input;
- the engine's environment, tokens included: the command holds them, as
  `gh` or `glab` would.

It answers on its output with one JSON object; nothing at all is read as
`{}`.

| The command | Read as |
|---|---|
| exits 0 with an answer | done; the answer's fields below |
| exits 0 with `{"error": "…"}` | the forge refused: the run blocks with those words |
| exits other than 0, or answers no JSON | the forge unreachable: `blocked-external`, its last line said; the run resumes with `workline apply <run>` |
| no answer within 2 minutes | the forge unreachable |

## Operations

Each write is **idempotent**: the engine may run it again after a run
stopped half-way, and the forge must end the same. A marker is hidden text
(`<!-- workline:… -->`) the comment carries; finding it again is how a
comment is not posted twice. A target is `{"kind": "issue" | "merge-request",
"id": <n>}`.

| `operation` | Arguments | Does | Answers |
|---|---|---|---|
| `issue` | `id` | reads an issue | `{id, title, body, labels: [names], closed}` |
| `issues` | | lists the open issues, merge requests left out | `{issues: [{id, title, body, labels, milestone, milestone-due, author, insider, blocked-by, children, assignees}]}` — `milestone-due` its milestone's due date, `YYYY-MM-DD`, left out when it has none; `insider` true when the author has write access to the project; left out, the author is taken for an outsider; `blocked-by` the issues it waits on in the forge's own relation, left out on a forge without one: a "Blocked by" line in the body says it (ADR-0028); `children` its sub-issues, open or closed, left out on a forge without them: the task list under `## Sub-issues` in the body says them (ADR-0029); `assignees` the logins it is assigned to, a person's claim that keeps it from the developer (ADR-0054) |
| `all-issues` | | lists the issues open and closed, merge requests left out: a subject a role found is looked for in both | `{issues: [{id, title, body, labels, closed, reason}]}` — `reason` why it was closed, when the forge keeps one: `completed`, `not_planned` or `duplicate`; a command that does not know it answers an error, and the issue is not opened |
| `comments` | `target` | reads the comments on the target, oldest first | `{comments: [{body, author, insider, bot, created, id}]}` — `insider` as for `issues`, `bot` true for an app's or a token's user, `created` when it was written (RFC 3339 or `YYYY-MM-DD`), left out when the forge does not say: a question to a reporter is then never said stuck (ADR-0031); `id` the forge's own, for `react`, left out: no reaction; `own` true when the token's user wrote it, workline's own account: a role reads its record back only from such a comment (ADR-0051), left out, none is read; `editor` who last edited it, when not its author: a role does not read its record from a comment another edited last, left out, none did and the role reads again what it would have skipped; a comment may be its body alone, a text, its author then unknown: a reply of theirs never agrees to a proposal (ADR-0021), nor brings an issue back (ADR-0038) |
| `label-events` | `id` | the labels set on the issue and taken off, oldest first, with who did each and when | `{events: [{label, added, author, insider, writer, bot, created}]}` — `added` false for one taken off; `writer` true when who did it may push and merge, the merge policy's yes (ADR-0042); an error answered: the forge does not say, and a label taken off is read as a person's (ADR-0038) |
| `react` | `id`, `note`, `emoji` | puts the reaction (`eyes`) on the issue's comment with that id; one there already changes nothing | `{}`; an error answered: no reaction, nothing failed (ADR-0038) |
| `close` | `id`, `duplicate-of` when a duplicate | closes the issue: as a duplicate of `duplicate-of`, else as completed; one already closed changes nothing | `{}` |
| `milestones` | | lists the open milestones | `{milestones: [titles]}`, or `{milestones: [{title, due}]}` — `due` a due date, `YYYY-MM-DD`, what the backlog's order ranks milestones by first |
| `set-milestone` | `id`, `milestone` | puts the issue in the open milestone with this title, creating it when there is none | `{}` |
| `set-body` | `id`, `body` | rewrites the issue's body | `{}` |
| `set-title` | `id`, `title` | renames the issue | `{}` |
| `add-sub-issue` | `parent`, `child` | makes `child` a sub-issue of `parent`, on a forge that has sub-issues; one already there changes nothing | `{native: true}`; `{native: false}` on a forge without them, and the engine lists the child in the parent's body (ADR-0022) |
| `add-blocker` | `id`, `blocker` | records that `id` waits on `blocker` in the forge's own relation; one already there changes nothing | `{native: true}`; `{native: false}` on a forge without one, and the engine writes a line in the issue's body (ADR-0028); an error answered fails the act |
| `remove-blocker` | `id`, `blocker` | takes `blocker` off what `id` waits on in the forge's own relation; one not there changes nothing. Asked only for a link the forge lists in `blocked-by` and the role set: its blocker closed, or a person ticked taking it off (ADR-0028) | `{}`; an error answered fails the act |
| `closers` | `id` | what closed the issue, as the forge links it | `{closers: [{kind, ref, text}]}` — `kind` `pull-request` (a pull or merge request) or `commit`, `ref` as the forge names it (`#20`, `!7`, a short commit), `text` its title and description or the commit's message; an error answered: the closer said "not read" on the parent, never "by hand" (ADR-0029) |
| `trail` | `id`, `label` | when the open issue last got the label, and the pull or merge requests and commits that name it | `{labeled, links: [{kind, ref, at}], accepted}` — `accepted` when it last got `workline:accepted`, left out when never; `labeled` and `at` RFC 3339 or `YYYY-MM-DD`, `kind` and `ref` as for `closers`; `labeled` left out, or an error answered: the forge does not say, and the issue is never said stuck for it (ADR-0031) |
| `ensure-label` | `name`, `color`, `description` | creates the label when the project has none of that name | `{}` |
| `comment` | `target`, `body`, `marker` | posts `body` + a blank line + `marker` on the target, unless a comment there holds `marker` | `{}` |
| `sticky` | `target`, `body`, `marker`, `create`, `own` | edits the comment holding `marker` to `body` + `marker`; with none, posts it when `create` is true. With `own` true, a role's comment on a merge request whose record it reads back: only the one the token's user wrote is edited, another's holding `marker` is left and the token's user's posted after it, `create` or not (ADR-0051) | `{}` |
| `label` | `target`, `add`, `remove` | adds the labels (creating them on the forge if needed), removes the others; one already there, or already gone, changes nothing | `{}` |
| `open-issue` | `title`, `body`, `marker` | on the open issue with this title, comments as `comment` does; with none, opens one, its body `body` + `marker` | `{id}` |
| `keep-issue` | `title`, `body`, `create` | rewrites the body of the open issue with this title; with none, opens it when `create` is true | `{id}`, 0 when none was opened |
| `open-merge-request` | `branch`, `base`, `title`, `body`, `draft` | opens a merge request from `branch` (already pushed to `origin` by the engine) into `base`, a draft when `draft` is true, or updates the title and body of the one open from `branch` | `{id}` |
| `open-merge-requests` | `prefix` | lists the open merge requests whose branch starts with `prefix` | `{branches: [names]}` |
| `close-merge-request` | `branch`, `body`, `marker` | closes the merge request open from `branch`, after commenting as `comment` does; none open changes nothing, and the branch stays. Asked by `workline follow --gardening` for a role's own merge request with nothing left to merge (ADR-0034), and by `workline follow` for the tester's Draft of a closed issue | `{}` |
| `delete-branch` | `branch` | deletes the branch on the forge. Asked after `close-merge-request` only for a branch under `workline/` that `open-merge-requests` listed before the close and no longer lists after it: another merge request open on it keeps it, as does a person's branch (#2083) | `{}`; an error answered, or a failure: the merge request stays closed, the branch is left |
| `merge-request-branch` | `id` | the branch a merge request comes from, the branch it goes into, whether it lives in this repository rather than a fork, its title, its description, and whether it is a draft | `{branch, base, here, title, body, draft}`; without `base`, a fix for a release pull request goes in a comment (ADR-0017); `title` and `body` are what a review reads as the author's testimony (ADR-0020) |
| `merge-requests` | | lists the open merge requests, each with where it comes from and goes, and who opened it. Asked by `workline follow` with the merge policy (ADR-0042), and by the tester for its Drafts: on a merge request closing an issue, one unknown is warned, `drafts-unread`, nothing guarded | `{merge-requests: [{id, branch, base, here, title, author, bot, head, labels, draft, auto-merge}]}` — `here` as for `merge-request-branch`; `bot` true for one an app or a token's user opened, left to its bot; `head` the ref the forge keeps a fork's head under in this repository (`refs/pull/<n>/head`), left out: a fork's is said unread; `labels`, `draft`, `auto-merge` (on) what the merge policy weighs first (ADR-0042); a command that does not know it answers an error, and the run says so |
| `merge-state` | `id`, `branch` | what the merge policy weighs of an open merge request (ADR-0042) | `{head, draft, auto-merge, auto-merge-at, auto-merge-by, auto-merge-bot, checks, mergeable, behind, label-events, pushes, pushers}` — `mergeable` true when the forge would merge it now, its rules met: one whose auto-merge is on is then asked `auto-merge` again, to merge now; `behind` true when it holds it for its base (behind or in conflict): the base is merged in (ADR-0067); `auto-merge-at` when auto-merge was last turned on, on now or not; `auto-merge-bot` true when a bot turned it on; `checks` its head's, `success`, `pending` or `failure`, left out when unknown — a run cancelled is no result: another run of that check counts, else `pending`; `label-events` as `label-events` answers them, left out: no one's yes is read; `pushes` `[{head, at}]`, each head pushed and when, oldest first, left out: the commits' own dates are read; `pushers`, who pushed to its branch, each push, as the forge names them, left out: nothing is workline's own at `normal`. An error answered: said, the merge request left as it is |
| `app` | | the bot the token writes as, and the name its jobs commit with: only what it opened, pushed and committed is workline's own at `normal` (ADR-0042) | `{login, committer}`; `{}` for a person's token, and nothing merges with no person's yes |
| `closing` | `id` | who closed the issue last: a demotion at `normal` is lifted only by a person who may push and merge | `{author, bot, writer}`; `{}` when open or not said: the demotion holds |
| `mark` | `commit`, `text` | keeps on the base commit, where only the App writes, that the merge policy read reverts up to it, with `text` (the issues held) | `{}`; an error answered: said, read again next run |
| `marked` | `commit` | the mark the App kept on the commit, never one anyone else set | `{text}`; `{}` none; a command that knows neither: nothing merges alone at `normal` |
| `auto-merge` | `id`, `branch`, `head`, `on` | turns the forge's own auto-merge on for the merge request at `head`, or off; on, for one it would merge now, merges it, auto-merge on already or not; off when off changes nothing | `{merged}` — true when the forge merged it at once, its rules met already; an error answered: said, nothing turned on |
| `guarded` | `base` | whether a push after a person's yes is held until `follow` takes the yes back (ADR-0042) | `{why}` — empty when held; an error answered: said, nothing turned on |
| `accept` | `head`, `ok`, `why` | marks the head accepted or not, where the forge needs it to hold a yes on that head (GitHub's required status); one that needs none does nothing | `{}` |
| `keep-verdict` | `head`, `class`, `why` | keeps the line's verdict on the head — `class` pass, held, short, waits (a draft's review to come, ADR-0050) or red — where only this token writes it | `{}`; a command that does not know it: `verdict-not-kept` warned, nothing turned on |
| `verdict` | `head` | the verdict this token kept on the head, `why` as it was given (a short one opens with its rules between brackets, [ADR-0042](../adr/0042-the-engine-merges-by-the-projects-policy.md#amendment-2026-11-05-1107-a-person-who-read-it-whole-takes-a-review-not-whole)) | `{class, why}`; `{}` when none |

Arguments not listed are not sent; an operation the command does not know
answers `{"error": …}`. The engine keeps, of `open-merge-requests`, only the
branches under the prefix, sorted; of `issues`, only the open ones, by
number. There is no `release` operation:
releases are the project's release tool's, not workline's (ADR-0017). Nor
one for comments on a merge request's lines: a reviewer's findings go, in
full, into its summary comment, `sticky` (role-outcome.md, `comment`). Nor
one deleting a comment: the product owner's comment is edited in place,
never posted anew; a proposal there mails through its call, a new
comment (ADR-0076, §3).
Nor one listing the merge requests merged: through a command, the weekly
sample draws none of the reviewer's findings, nor reads the head of a
merge request squashed, and says so (ADR-0046). Nor one reading a
comment's reactions: the sample's count reads no 👍 nor 👎 through a
command, every week left unanswered. Nor one reading an issue's edit
history: a product owner's act whose issue changed since is not read
through a command (ADR-0046). Nor one listing the project's labels: where
a project keeps its priorities is found from the labels on its open
issues, and a label is created unranked (ADR-0040); nor its issue fields:
a plugged forge keeps priorities in labels only.

## What stays with the engine

Git is the engine's: it commits and pushes the branches of merge requests
(`--open-merge-request`, the weekly sample,
`workline follow`) to `origin` itself; the command is asked only for what is the forge's — issues,
comments, labels, merge requests. A command is not sandboxed: what
it does with the tokens it is given is its own promise, not the engine's.

## What the doctor checks

On a repository whose `forge` is `cmd:<command>`, `workline doctor` runs
the command once with the operation `ping` (no write), in the repository,
and says:

- a command not found, not executable, or whose script is missing (exit 126
  or 127): a warning naming the command, and how to fix it (install it, make
  it executable, or correct `forge:` in `.workline/config.yaml`);
- a command that exits other than 0 or does not answer in 20 seconds: a
  warning with its last line — the Forgejo sample says there which of
  `FORGEJO_URL` and `FORGEJO_TOKEN` is not set;
- a command that answers `{}`, or an error saying it does not know `ping`:
  the forge command runs and is reachable as far as the doctor can tell.
  A command may answer `{"error": "…"}` to `ping` to say why its forge is
  not reachable: that is a warning with those words. The Forgejo sample
  answers `ping` by reading `/api/v1/user` and the repository: `{}` when both
  answer, else an error saying the forge cannot be reached, the token is
  refused, or the repository is not found.

A GitHub or GitLab repository is checked as before.

## Tested

The conformance cases `forge/cmd-*` plug a fake script
(tests/conformance/fixtures/forges/logged.sh) that records each request: a
merge request's comment, a work item read and labelled, the
weekly sample written, a forge failing (`blocked-external`) and refusing
(`block`); merge/cmd-accepted-turns-auto-merge-on plugs another
(fixtures/forges/merging.sh) answering `merge-state`, `auto-merge`,
`guarded` and `verdict`; merge/cmd-normal-routine-merges-alone, a third
(fixtures/forges/merging-routine.sh), `app`, `pushers`, `mark` and `marked` besides.
The Forgejo sample, which knows neither yet, was run against a mock of the API only
(defaults/ci/forgejo/workline_forge_test.go: its labels, `all-issues` over two
pages, a pull request left out, `comments` with their authors,
`merge-requests` with theirs,
`close-merge-request` and `delete-branch`), not yet on a live instance.
