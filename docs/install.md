<!-- workline
sources:
  - .goreleaser.yaml#archives
  - cmd/workline/setup.go#setupCmd
  - cmd/workline/hooks.go#hooksCmd
  - cmd/workline/hooks.go#prePush
  - cmd/workline/init.go#initCmd
  - cmd/workline/doctor.go#doctorCmd
  - roles/committer/role.yaml#settings
checked: d87fab15f
-->
# Install

workline runs in two places, each on its own or both:

- **your machine**: every commit checked as you write it, a branch read
  before you push it;
- **CI**: every merge request judged, gardening and the weekly sample on a
  schedule.

You need:

- **git**;
- **on GitHub, [`gh`](https://cli.github.com) 2.21.0 or later**, logged
  in (`gh auth login`, or `GH_TOKEN`): workline reaches GitHub through
  it. Without it, the hooks still check each commit, but nothing reads
  or writes on GitHub; `workline doctor` says it is missing. The
  GitHub-hosted runners have it ([in CI](#in-ci));
- **on GitLab, nothing more**: workline calls GitLab's API itself, with
  `GITLAB_TOKEN` or glab's login
  ([the forge's variables](environment-forges.md)).

No AI is needed for any step: every check on facts still runs, and each
role says what it skipped. With an agent, refused messages are rewritten
and docs fixed.

## On your machine

From nothing to workline checking your commits, your docs and your
branches, in ten minutes.

### 1. The binary

Each [release](https://github.com/JN0V/workline/releases) holds the binary
for Linux, macOS and Windows. On Linux or macOS, into `~/.local/bin`,
which must be on your `PATH`:

```sh
mkdir -p ~/.local/bin
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fsSL "https://github.com/JN0V/workline/releases/latest/download/workline_${os}_${arch}.tar.gz" | tar -xz -C ~/.local/bin workline
workline version
```

Or, with [Go](https://go.dev/dl/) 1.27.1 or later (into `$(go env GOPATH)/bin`,
usually `~/go/bin`: add it to your `PATH`):

```sh
go install github.com/JN0V/workline/cmd/workline@latest
```

To update, run the same command again, into the same place
([why](#update-in-place)).

### 2. Set the machine up

```sh
workline setup     # asks what to enable, shows each command before it runs it
workline doctor    # at any time: what is set up, what is missing, the command for each
workline --help    # every command; `workline <command> --help`, its options
```

`setup` asks:

1. whether to check every commit on this machine (the global hooks, below);
2. which agent judges (below);
3. whether to install the tools the roles use and are missing: gitleaks
   (the committer's secrets check; with brew or Go), lychee (links to
   other sites, when gardening; with brew or cargo), and the agent's CLI
   if you chose `claude`; with none of those, it names the page to
   install from;
4. in a GitLab clone whose `.workline/config.yaml` routes the product
   owner, the tester or the developer (elsewhere it says nothing of it),
   whether to create the webhook and trigger token that start the line
   on an issue's label, with a Maintainer's token
   ([how](gitlab-trigger.md#a-label-or-a-comment-with-gitlab-alone)); run
   again, it creates nothing more, and says a hook GitLab disabled, for
   you to mend in Settings → Webhooks.

Run it again to change an answer; `--yes` takes the defaults; `--hooks`,
`--ai`, `--install` and `--issue-hook` answer without a terminal, where
every question must be answered so.

### 3. The agent: your choice

| Answer | What judges |
|---|---|
| `none` | no AI: the checks still run, each role says what it skipped |
| `claude` | [Claude Code](https://docs.claude.com/en/docs/claude-code/setup): `setup` offers to install its CLI; run `claude` once to log in |
| `cmd:<command>` | any command: another provider's CLI, or a wrapper of your own ([the contract](usage.md#another-agent)) |

- Claude logs in with a subscription or an API key; workline calls
  `claude` with that login and holds no key of its own.
- The answer goes to `ai:` in `~/.config/workline/config.yaml` (macOS:
  `~/Library/Application Support/workline/config.yaml`), for all your
  repositories.
- Which answer wins, the project's, yours or `WORKLINE_AI` for one
  commit: [which agent answers](config.md).

### 4. Try the committer

In any repository:

```sh
git commit --allow-empty -m "AC-3 fix the thing"
# workline committer: block — rewrite the commit message
#   format subject: the subject must read `type(scope): summary`…
# workline: 0.6 s in all — committer 0.5 s
# commit aborted; your message is kept in .git/COMMIT_EDITMSG: to edit it and commit again, git commit -e -F .git/COMMIT_EDITMSG
```

- **Without AI**, or with `rewrite: false` under
  `roles: {committer: {settings: …}}` (the project's
  `.workline/config.yaml`, or your own config), it blocks in about a
  second and says why, as above, your message kept.
- **With an agent**, the same message on a staged change goes through,
  rewritten, 30 s at most; on an empty commit, the agent has no diff to
  read and refuses ([the committer](../roles/committer/README.md#the-rewrite)):

  ```text
  workline committer: the message is refused; the agent (claude) rewrites it, 30 s at most…
  workline committer: pass — message rewritten
  workline: 14 s in all — committer 14 s (rewrite 13 s)
  workline: the commit goes on with this message instead of yours:
    │ fix: fix the thing
    │
    │ Refs: AC-3
  ```

- **A ticket key**, such as `PROJ-123 add login`, is refused the same
  way: a code means nothing to a newcomer in a subject. Keep it in a
  trailer (`Refs: PROJ-123`), or let your keys through for everyone: add
  `'PROJ-[0-9]+'` to the committer's `internal-codes-allow-patterns` in
  `.workline/config.yaml`, with the role's own patterns, since a list
  replaces them ([settings](../roles/committer/README.md#settings)).

### 5. Adopt a repository

```sh
cd your-repo
workline init      # routes pre-push; proposes each doc's sources, for you to review and commit
git diff           # review the `sources` headers it wrote, then commit them with .workline/config.yaml
```

- From then on, each push runs the committer and the documentalist on the
  commits leaving, with no agent: one line counts the docs they made
  suspect ([before a push](#before-a-push)).
- Until a doc names its `sources`, nothing tells when it goes wrong. With
  an agent, `init` writes the proposed headers in the working tree;
  without, it lists them, for you to write.
- `init` lists the [language packs](packs.md) whose marker files the
  repository holds (`go.mod`, `settings.gradle.kts`…) as `packs:`, unless
  the project lists some already.
- `--review` puts the reviewer on each merge request too; `workline review`
  reads a branch before you push it. It only warns by default
  (`ai-findings: warn`); `ai-findings: block` makes it hold the merge
  ([the reviewer's settings](../roles/reviewer/README.md#settings)).
- `--human-po yes` says a person is the project's Product Owner: the
  product owner role proposes what sets direction, on the issue, where a
  person answers ([the product owner](../roles/product-owner/README.md)),
  as it does with nothing set. `--human-po no` has it act alone
  (`autonomy: normal`), unless the project sets a default level;
  `--autonomy cautious|normal|enterprising` sets that default, how far
  the roles go alone ([autonomy](autonomy.md)).
- Run it again to do what is left.

With no forge, the whole line from a need to a merge:
[the line with no forge](local-line.md).

### 6. Try each role once

On a repository of your own, after `setup`, `doctor` and `init --review`:

```sh
workline doctor          # lists nothing missing; each item comes with its command
workline docs            # documentalist: judges the docs made suspect since they were last judged
workline review          # reviewer: reads the branch against main (--base to choose)
workline run-role product-owner --event issue --target issue:<n> --forge github
```

- The repository needs a doc whose sources changed since the docs were
  last judged (else the last tag), a branch with a diff against the
  default branch, and one open issue `<n>`.
- `workline docs` ends with the agent judging the suspect docs, and lists
  the changes to keep or drop: commit or drop them before you run it
  again, as it may ask; it refuses while a doc has changes.
- `workline review` prints the findings; when there are none it still
  prints a short output.

## Every commit checked

`workline setup` installs the global hooks when you say yes; by hand:

```sh
workline hooks install --global     # git's global core.hooksPath now goes through workline
workline hooks uninstall --global   # gives core.hooksPath back as it was
```

- Each global hook hands over to the one that held `core.hooksPath` before,
  or else to the repository's own (`.githooks/`, `.git/hooks/`), from a
  linked worktree (`git worktree add`), a submodule or a bare repository
  too: nothing that ran before stops running.
- `workline hooks install --repo` writes `.githooks/commit-msg` in this
  repository alone; `git config core.hooksPath .githooks` turns it on.
  To uninstall, remove that file and `git config --unset core.hooksPath`.
- Hooks written by another version of workline, or a repository that
  sets its own `core.hooksPath`: `workline doctor` says so and prints the
  fix ([troubleshooting](troubleshooting.md#a-hook-does-not-fire)).
- A repository opts out with an empty `.workline/off` file.
- **To remove workline**: after `hooks uninstall --global`, delete the
  binary (`command -v workline`), `~/.config/workline/` and
  `~/.cache/workline/` (macOS: `~/Library/Application Support/workline/`,
  `~/Library/Caches/workline/`). In a repository: `.git/workline/`, the
  refs `git for-each-ref refs/workline` lists, the branches `workline/*`,
  and `.workline/` by a commit.

### Update in place

To update workline, install the new binary where the old one is: the
global hooks call the binary where it was when they were installed
(`command -v workline` says where).

## Before a push

The `pre-push` hook runs the project's `pre-push` line on the commits being
pushed, with no agent — a push never waits on one — only when
`.workline/config.yaml` routes it, since the global hook reaches every
repository (`workline init` writes it):

```yaml
routing:
  events: {pre-push: [committer, documentalist]}
```

- A step that blocks stops the push.
- The docs these commits made suspect are only counted, in one line,
  never listed nor asked about: they are judged on the merge request, by
  gardening, or when you run `workline docs`. Only the docs the commits
  touched are read; the others, suspect from before, are said on the
  merge request and by gardening.
- Its seconds, in one line: `1.2 s in all — committer 0.5 s,
  documentalist 0.7 s`; over the push's 5 s, one line more names the
  step that took the most, and the push goes on.
- `git push --no-verify` skips the hook.

**The review is on the merge request, not the push.** A push asks
nothing, unless you set `approve-push: true` in your own config:

- **On a terminal**: the hook lists the commits leaving and asks
  `Push? [y]es / [N]o / [v]iew`; `v` writes a page showing each commit,
  its message and its changes (`.git/workline/push.html`) and opens it.
- **Without a terminal** (an agent's shell, an editor's button): the
  question goes to the editor window the push came from (VS Code,
  VSCodium), an input box at the top of the window: type `y` then Enter
  to push, `v` to see the commits; Enter alone stops. With no editor, a
  desktop dialog (zenity); with neither, the push is refused.
- Each question waits ten minutes; none answered is a no.
- `approve-push-via: [terminal, dialog, editor]` changes the order, or
  leaves channels out.

## What doctor checks

`workline doctor` says what is set up, with the command that sets up each
thing missing; it changes nothing.

- **This machine**: git, the global hooks (and whether this version wrote
  them), the agent, the tools the roles use.
- **This repository**: which hooks git runs there, whether the
  documentalist runs before a push, how many docs declare their sources,
  the language packs, the tools each language lacks, the tester's or the
  developer's `test-command`, run once on HEAD.
- **CI**: each workflow pinning a release older than this engine, and each
  event routed that no workflow runs, with the template to copy.
- **The forge**: on GitHub, the branch rules, who can bypass `main`
  ([nobody should](engine/merge-policy.md#nobody-bypasses-main)), the event policy of a
  public repository ([how](install/github.md#public-repositories)); on
  GitLab, the tokens' environment and the issue webhook
  ([how](gitlab-trigger.md#a-label-or-a-comment-with-gitlab-alone)).
- It exits 1 only on an error (the agent named cannot be called, the
  config does not load), never for a tool left out; `--json` prints every
  check.

## In CI

- **GitHub**: copy the workflows of
  [defaults/ci/github](../defaults/ci/github/) into `.github/workflows/`,
  set the agent's token and a GitHub App:
  [install on GitHub Actions](install/github.md).
- **GitLab**: include
  [defaults/ci/gitlab/workline.gitlab-ci.yml](../defaults/ci/gitlab/workline.gitlab-ci.yml),
  then add its variables and schedules ([ci-gitlab.md](ci-gitlab.md); a
  [self-managed instance](ci-gitlab-self-managed.md)).
- **Another forge** (Gitea, Forgejo…), or [none](no-forge.md):
  [ci-other-forges.md](ci-other-forges.md); the bare command for each
  event, for any other trigger: [triggers.md](triggers.md).
- **The agent** in CI: its credentials, for Claude the secret (GitLab: a
  masked variable) `CLAUDE_CODE_OAUTH_TOKEN` (`claude setup-token`).
  Without it the templates run with no agent: every check still runs. For
  another agent, change their `--ai` to a `cmd:`.

What the jobs are, on every forge: [ci.md](ci.md).
