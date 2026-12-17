---
sources: [roles/documentalist/code/hygiene.go, roles/documentalist/code/external.go, roles/documentalist/code/adr.go, roles/documentalist/code/unread.go, roles/documentalist/code/reader.go, roles/documentalist/role.yaml]
checked: 6fafe66b1
verified: agent:claude-code
judged-in-parts: ab42560
---
# Documentalist — the checks on the docs alone

The six checks of `pre` that read the docs alone, not the code they
describe; no AI. The other six, and how much each finding weighs:
[the checks](checks.md). Part of [the documentalist](../README.md).

At a push and on a merge request, they read only the docs its commits
touched or made suspect, and passages written twice are not looked for:
main's run after a merge and gardening read every doc
([main after a merge](../../../docs/main-after-merge.md)).

## Budgets

- Lines per doc (its body: the header records who checked it, it says
  nothing), per folder, and of the agents' entry points at the root
  (`AGENTS.md`, `CLAUDE.md`).
- Words per section (its own text, up to the next heading).
- Words of a page, `page-words`: under it, a page a split leaves seems
  too small, a question the agent weighs
  ([a doc that seems too big](gardening-split.md)).
- Each but `page-words`, a floor, is an indicator: past it, the finding asks what the reader needs,
  and the answer is a judgement. It is said in the sentence every role
  uses for a count, far past when over twice it: `budgets.doc-lines: 412
  lines, far past about 200 (over 2 times it); does its reader need all
  of it at one time?`
- On a merge request, a user page it takes past a lines or words budget
  is warned, its author asked what the addition replaces; one already
  over on the base is listed. Neither blocks
  ([on a merge request](push.md#on-a-merge-request)).
- An archived doc (`archived: <date>` or `true` in its header) is left
  out of budgets and duplicates; its links are still checked.

## Duplicates

Paragraphs of at least `min-words` words compared by their three-word
sequences; `similarity` 0.85 catches a passage copied and then lightly
edited. The night's run says how many shorter paragraphs it did not
compare.

## Links

- Every link to a file of the repository, and to a heading in it, must
  lead somewhere.
  - A heading's anchor is GitHub's, whatever the forge: its shown text
    lowercased, punctuation dropped (en and em dash too), spaces made
    hyphens, a repeat numbered `-1`, `-2`. GitLab documents the same rule.
- Links to other sites need the network, and break with no change to the
  repository: on `schedule` only, [lychee](https://lychee.cli.rs) checks
  them, with its own `lychee.toml` and `.lycheeignore` if the project has
  them.
  - A link answered by an HTTP error is `external-link-broken`, at its
    line; one not reached (no network, a timeout) is only counted.
  - Otherwise, or without lychee, they are counted and said to be
    unchecked (`links-not-checked`); not on main after a merge, whose
    issue lists problems, not the night's checks.

## Superseded decisions

A doc citing a superseded decision record, by a link to its file or by its
number (`ADR-0003`), without naming what replaced it (`cites-superseded`),
as coherence does.

- **Records**: the numbered files (`0007-…`, `adr001-…`) of a folder named
  `adr`, `adrs`, `adr-…`, `decisions`, `architecture-decisions`,
  `decision-records` or `decision-log`, and the files of the project's
  `decisions` globs.
- **Superseded**: its status says so — the frontmatter's `status`, a
  `Status:` line, or the paragraph under a `Status` heading (adr-tools) —
  or another record's frontmatter `supersedes` it (MADR). What replaced it
  is the record its status names.
- Records themselves are history, and may cite it.

## Docs not read

On `schedule` and `init`, one finding (`docs-not-read`) counts the files
that read as docs and that the role does not read, a few of each kind.
`workline doctor` says the same.

- **Counted**: `.rst`, `.mdx`, `.adoc`, a `.txt` under a `docs` or `doc`
  folder, a README outside the `docs` globs (package READMEs). Left out:
  test folders, fixtures, dependencies, hidden folders, `requirements.txt`.
- **How to include them**: a README is Markdown, read once a glob in `docs`
  takes it (`"**/README.md"`); the other formats are not read yet, no
  header form being settled for them.

## Docs for their reader

On `schedule` only, whether user pages serve their reader. User pages:
the docs matching `reader.pages`, but `reader.skip` (specs) and the
records (decisions, research, history). One finding a page, with its
lines:

- `reference-unlinked`: a decision (`ADR-12`), a doc of the repository or
  an issue (`#128`) named as plain text: a page named is a link; on a
  user page a decision or an issue is said in the page's own words, on a
  contributor page linked. Left alone: a name in a code span
  (an example) or an HTML comment; a link's definition
  (`[x]: docs/x.md`) is a link. The project's own naming: below.
- `paragraph-too-long`: a paragraph, or a list item, past
  `reader.paragraph-words` (80), asked whether its reader takes it in
  at one reading.
- `cell-too-long`: a table cell past `reader.cell-words` (30), asked
  whether a reader reading across takes it in at a glance.
- `flow-without-diagram`: a page of `reader.flow`, or with a heading
  holding one of `reader.flow-headings` ("how it works"; as words, any spacing or
  case, in the docs' language), with no diagram (a Mermaid, PlantUML,
  Graphviz or D2 block, or an image).
- `page-unreachable`: no link reaches it from `reader.navigation`
  (`README.md`), through user pages; a link to a folder reaches its
  README, one in an HTML comment nothing. With no such entry,
  `navigation-missing` says so.

### References in the project's naming

`reader.references`: what counts as a decision or issue named in prose,
as regular expressions.

- **Empty** (the default): `ADR-<n>` and `#<n>`.
- **Set**: the patterns replace both; a doc of the repository is still
  found by its file name.
- **Matched** where a word starts (after a space, a bracket, a quote or a
  dash; not after `/` nor `&`), up to a word boundary.
- **A wrong pattern**, one that does not compile or matches the empty
  text, is left out and said: `setting-invalid`.

On GitLab, merge requests (`!12`) and another project's issues
(`group/project#12`) beside the defaults:

```yaml
roles:
  documentalist:
    settings:
      reader:
        references: ['ADR-\d+', '#\d+', '!\d+', '[\w.-]+/[\w.-]+#\d+']
```

Other namings: `RFC-\d+`, `DR-\d+`, `KEP-\d+`.

Borrowed from Vale and Sphinx, without running them:
[research](../../../docs/research/documentalist.md#docs-for-their-reader-2026-10-07).
With an agent, gardening also reads the pages these checks flag
([pages read for their reader](reader.md)).
