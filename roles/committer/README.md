<!-- workline
sources:
  - roles/committer/role.yaml
  - roles/committer/code/committer.go
  - roles/committer/code/secrets.go
  - roles/committer/code/identity.go
  - internal/checks/commitmsg/commitmsg.go
  - internal/forge/github.go#github.Squash
  - internal/forge/gitlab.go#gitlab.Squash
  - internal/forge/forge.go#TitleMax
  - cmd/workline/hooks.go#hookCmd
  - internal/runner/apply.go#runState.trailers
  - internal/runner/apply.go#OwnTrailer
  - internal/runner/apply.go#ModelTrailer
  - internal/machine/doctor/doctor.go#hooksPath
checked: c86531454
-->
# Committer

```mermaid
flowchart LR
  change["your change"]
  msg["a message"]
  commit["a commit"]
  branch["a pushed branch"]
  pr["a pull request"]
  refused["a refused message"]
  change -- "1. you:<br/>git commit" --> msg
  msg -- "2. committer:<br/>passes it" --> commit
  commit -- "4. you: git push;<br/>committer: passes it again" --> branch
  branch -- "5. you: open<br/>a pull request" --> pr
  pr -- "6. committer, in CI:<br/>checks each commit<br/>and the squash title" --> pr
  msg -- "or 2. committer:<br/>refuses it" --> refused
  refused -- "3. agent or you:<br/>rewrites it;<br/>committer: passes it" --> commit
```

- **Does**: checks each commit's message (its length said, never refused
  alone), the secrets and forbidden terms it adds, and its author's
  address; with an agent, rewrites a refused message in your words, and
  weighs a long one: shortened, or kept with its reason.
- **Does not**: check that a commit holds one change (a rewrite may only
  propose a split, the agent's judgement), split a commit, edit code,
  rewrite commits already made (it lists them, for `git rebase -i`), or
  ask an agent about a message that passes.
- **Writes**: nothing to a forge. Its verdict goes to the terminal or the
  job's log; `--json`, `--sarif`, `--code-quality` in CI
  ([options](../../docs/usage.md#options-of-run-role-and-route)).
- **Costs**: nothing when the message passes. A message refused or past a
  length costs one call of a light model at low effort (a few thousand tokens), and one
  more of a stronger model if that rewrite is refused.
- **Stands**: built, out of beta; used on every commit of workline's author
  ([where it stands](docs/status.md)). All roles:
  [the overview](../../docs/overview.md#the-roles).

## When it runs

| Event | Started by | Checks |
|---|---|---|
| `commit-msg` | the global git hook (`workline hooks install --global`) | the message being written, what the commit adds |
| `pre-push` | the global hook, once `.workline/config.yaml` routes it (`workline init` does) | every commit pushed |
| `merge-request` | CI: `workline route merge-request --input range=<base>..<head>` | every commit of the range, and [the squash title](#the-squash-title) |

- **Your other hooks still run**: the global hook hands over to the hooks
  installed before workline
  ([every commit checked](../../docs/install.md#every-commit-checked)).
- **A repository with its own `core.hooksPath`** skips the global hook:
  `workline doctor` says `hooks-bypassed` and prints the fix.
- **Not tried yet**: husky or lefthook, and a hook reading `pre-push`'s
  input after workline's.

## The checks

| Rule | Refuses |
|---|---|
| `format` | a subject that does not read `type(scope): summary`, with a type from `types` |
| `blank-after-subject` | a second line that is not empty: git reads it as part of the subject |
| `subject-length` | nothing alone: a subject past `subject-chars` characters (72) is said, a warning |
| `body-length` | nothing alone: a body past `body-lines` lines (12), comments, blank lines and trailers aside, is said, a warning |
| `internal-code` | a code that means nothing outside the project (`AC-3`) in the subject; put it in a trailer (`Refs: AC-3`) |
| `possible-internal-code` | a code with no dash (`F207`), often a public name (`nRF52`): the agent judges it; with no agent it blocks |
| `leak` | a secret or a forbidden term in what the commit adds, or in its message ([secrets](#secrets)) |
| `term-list-staged` | a commit adding a private `.gitleaks.toml`, gitignored or a link |
| `identity` | an author or committer address not allowed ([identity](#identity)) |

- **Not checked**: the messages git writes itself (`Merge …`,
  `Revert "…"`, `fixup! …`, `squash! …`, `amend! …`).
- **Commits already made** (a push, a merge request): every rule blocks
  but `possible-internal-code`, which only warns.
- **A length is an indicator, not a limit**. With an agent, at a commit,
  it weighs it: a shorter message, or the long one kept with its reason
  ([the rewrite](#the-rewrite)). With no agent, or the rewrite off, the
  warning says no agent weighed it, and the commit goes on. On commits
  already made, and on the squash title, it is only said.
- **Without gitleaks**, the commit goes on and the verdict says so
  (`secrets-not-checked`).
- **A public name that looks like a code** (`SHA-256`, `C++`) goes in
  `internal-codes-allow`, or as a pattern in
  `internal-codes-allow-patterns`; a refusal prints the line that lets it
  through, yours or the project's. The
  [reviewer](../reviewer/README.md) reads the same lists in comments.
- **Soften a rule**: `enforce: {<rule>: warn}` (or `off`) beside
  `settings` ([config](../../docs/config.md)).

## The rewrite

With an agent (`claude`, or any command as `cmd:<command>`), a refused
message is rewritten at the commit, on by default; with `none`, you
rewrite it.

- **Said first**: the hook names the agent and its time, 30 s at most
  (`ai-max-seconds`, every call and retry together). Past it, the message
  is refused with its reasons, and kept; a length alone is said, no agent
  having weighed it, and the commit goes on.
- **The agent** gets the findings and the staged diff, and proposes one
  message, or a note that the commit should be split: then the verdict is
  `human`, and you split it.
- **A length is weighed, never refused**: a subject past `subject-chars`
  or a body past `body-lines` is asked of the agent too, and the hook says
  it weighs the message. It proposes a shorter one, or keeps the length
  and gives its reason in a note: when nothing else was found, the
  message is kept as written and passes, the length said with that
  reason, never a refusal.
- **The rewrite is checked** by the same rules, but
  `possible-internal-code`, which the agent judged. It must keep every
  trailer (`Co-Authored-By:`, `Refs:`…), your type, scope and breaking
  mark (unless the header was what was refused; it may add a scope), and
  add no `Workline-` trailer. Refused, it is asked once more, of a
  stronger model.
- **Passed**, it replaces your message; the hook prints the message
  committed. Two trailers mark it, `Workline-Role: committer` and
  `Workline-Model: <agent>:<model>`, so the
  [auditor](../auditor/README.md) can sample it. Nothing of the old
  message is kept, and the commit is still yours.
- **Turned off** by `rewrite: false` (the project's or yours), the
  project's `ai: none`, or no agent: the hook refuses in about a second,
  keeps your message in the file git named, and prints
  `git commit -e -F <that file>` to take it up again. A length alone is
  said instead, and the commit goes on.

## Secrets

- **What is scanned**: what a commit adds (or every commit of a range),
  and its message (what git strips aside, and a rewrite too), with
  [gitleaks](https://github.com/gitleaks/gitleaks), side by side (about
  0.4 s). A `leak` blocks at its file and line; the
  agent is never asked, and the match is never printed.
- **Forbidden terms** (names that must never reach a repository) are
  gitleaks rules of yours, kept outside it. gitleaks takes the first
  config it finds:
  1. `GITLEAKS_CONFIG` or `GITLEAKS_CONFIG_TOML`, when set;
  2. the repository's `.gitleaks.toml`, gitignored, which may extend the
     common list (`[extend] path = "…"`);
  3. the common list, `workline/gitleaks.toml` in your config folder
     (`~/.config/` on Linux), extending gitleaks' rules
     (`[extend] useDefault = true`);
  4. gitleaks' rules alone.
- **A value public on purpose** (a vendor's sandbox key): `gitleaks:allow`
  in a comment on its line, or a committed `.gitleaksignore` line
  `<file>:<rule>:<line>` from the block (`sandbox.json:generic-api-key:1`).
- **A rule's id is printed**: name no term in it.
- **A shared `.gitleaks.toml`**, committed for its allowlist, is not
  private and passes.

## Identity

- **Checked**: the address git will record at a commit (`-c user.email`
  and `--author` included), and those of every commit of a range. An
  empty address is refused.
- **Allowed**: the patterns of the project's `allowed-identities` and of
  your own list, one a line, in `workline/allowed-identities` in your
  config folder. Both empty: not checked, nothing said.
- **The forge's own commits**: `forge-identities` names the addresses the
  forge commits with, each matched exactly (on GitHub, the App's bot
  `<id>+<app>[bot]@users.noreply.github.com` and the web's merges
  `noreply@github.com`). They are allowed beside your list, and never
  turn the check on alone.

## The squash title

When the forge may squash a merge request, the one subject it lands on
the base is checked by the same rules, on each push.

- **The subject** is the title; on GitHub set to take a lone commit's
  subject, that commit's.
- **Room for the forge's suffix**: GitHub adds ` (#N)`, so a title's
  indicator is `subject-chars` less it (65 characters for ` (#123)`);
  GitLab adds nothing. Past it, the length is said, a warning, never a
  block: no agent weighs a title, so a person shortens it if it reads
  better.
- **Refused** (an internal code, a wrong type): edit the title, then re-run the job (one click) or push;
  an edit alone checks nothing, and no agent rewrites a title.
- **Squash only**: where the forge lands merge requests by squash and no
  other way, the title alone blocks; the commits' messages only warn, but
  secrets, terms and identities still block. Read from the forge,
  nothing to set:
  - GitHub: squash merging on, merge commits and rebase off, the squash's
    message from the description or blank;
  - GitLab: squash "Require", its template quoting no commit
    (`%{all_commits}`, `%{first_commit}`, `%{first_multiline_commit}`).
- **The forge could not be read**, or does not say: `title-unread`, a
  warning; the title is not checked. A project that never squashes turns
  squashing off on the forge.
- **workline's own merge requests** get titles of 63 characters at most,
  room left for ` (#12345)`.

## Settings

Under `roles: {committer: {settings: …}}` in `.workline/config.yaml`
([config](../../docs/config.md)). The last three you may also set for
yourself, in [your own config](../../docs/config.md#your-own-config); a
list there adds to the project's.

| Key | Default | |
|---|---|---|
| `subject-chars` | `72` | characters in the subject: past it, the agent shortens it or keeps it with its reason; with no agent, said |
| `body-lines` | `12` | body lines, comments, blanks and trailers aside: past it, the same |
| `types` | `feat fix docs test refactor perf build ci chore revert` | allowed types |
| `internal-codes` | `\b[A-Z]{1,4}(-NEW)?-[0-9]+\b` | codes refused in the subject: `AC-3`, a ticket key `PROJ-123`; a trailer keeps one (`Refs: PROJ-123`) |
| `internal-codes-maybe` | `\b[A-Za-z]{1,3}[0-9]{2,}\b` | codes with no dash, judged |
| `internal-codes-allow-patterns` | `RFC-[0-9]+`, `v[0-9]+`, `Go1[0-9]+`… | public names as patterns, whole words; the project's list replaces the role's: to keep ticket keys in subjects, list `PROJ-[0-9]+` with them |
| `allowed-identities` | `[]` | author addresses allowed, as patterns |
| `forge-identities` | `[]` | the forge's own addresses, written whole |
| `rewrite` | `true` | the agent rewrites a refused message |
| `ai-max-seconds` | `30` | the rewrite's time, every call together: past it, a length alone is said, and the commit goes on |
| `internal-codes-allow` | `UTF-8`, `SHA-256`, `x86`, `ESP32`… | public names that look like codes, literal, case ignored |

A setting the role does not read is said, a warning
([settings](../../docs/config.md#how-settings-merge)).
