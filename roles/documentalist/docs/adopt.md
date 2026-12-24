---
sources:
  - cmd/workline/main.go#initCmd
  - internal/machine/adopt/adopt.go#RoutePrePush
  - roles/documentalist/code/adopt.go#noSources
  - roles/documentalist/code/adopt.go#sourcesTask
  - roles/documentalist/code/adopt.go#judgeSources
  - roles/documentalist/code/byname.go#codeByName
  - roles/documentalist/code/byname.go#byName
  - roles/documentalist/code/byname.go#isTest
checked: e81df7b34
verified: agent:claude-code
---
# Documentalist — adopting a repository

Part of [at the push and the adoption](push.md).

On a repository where no doc says what code it describes, nothing can be
found suspect. `workline init` routes `pre-push` to the committer and the
documentalist, unless the project routes it already, then runs the
documentalist on `init`.

## With an agent

- Each doc the `docs` setting covers whose header has no `sources` is put
  before the agent with the repository's files. The agent proposes a few
  entries whose change could make it wrong: the code it describes, the
  pages it sums up, or, for a page of rules, the pages whose rules it
  restates or the code that applies them; `sources: []` only for a
  decision record or a generated page.
- Its `checked` is the commit that last changed the doc, never HEAD: the
  doc was written against the code as it was then, so a source changed
  since makes it suspect, to be judged (`workline docs`, a merge request)
  rather than vouched for unread.
- The judge refuses a patch touching more than the header, a source the
  repository does not hold, or another `checked`.
- The patches land in the working tree for the person to review and
  commit.

## Without an agent

- Each doc is listed (`no-sources`) with the commit its `checked` would
  name, and what its `sources` may name, as with an agent. You write the
  header at line 1, a comment no rendering shows:

  ```
  <!-- workline
  sources: [src/cli/, docs/install.md#setup]
  checked: 9adde2c
  -->
  ```

  A doc that opens with a front matter (`---`) takes the `sources:` and
  `checked:` lines inside it instead, without the comment.
- When its name or a folder holding it up to `docs/` is a code folder's or
  file's, those sources are proposed — the shallowest, each of them when
  several are as shallow, tests aside, `docs/cli.md` → `src/cli/` — for
  the person to review: never written.
- One finding (`sources-by-name`) says how many docs matched. On six public
  repositories: 0 to 5 of 5 to 30 docs, and 261 of backstage's 452, about
  half of them right (docs named after its plugins and packages; `faq.md`
  under `features/` matched a `features/` folder far away).
