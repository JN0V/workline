---
type: reference
sources: [internal/line/issue/record/backlog.go, internal/base/worktext/headings.go, internal/base/worktext/scope.go, roles/product-owner/code/acts/ledger.go, roles/product-owner/code/productowner.go#commented]
status: draft
checked: 10dd995f0
verified: agent:claude-code
---
# Writing the sections

Part of [Refining to ready](refine.md): the sections a `refine` adds, the Scope and the code it waits for, and an answer read before ready.

- **`refine`** adds the sections the body does not have, after its text,
  which stays as it is; one there but empty — an issue form's field left
  `_No response_` — is filled in place (an issue form writes its fields as
  `### ` headings, read as `## ` ones). A section with text — a person's,
  or one the role wrote before — is never rewritten (`section-kept`, a
  warning naming it), but
  one the role may rewrite to answer the reviewer or a person's comment:
  the Scope always, whoever wrote it
  ([ADR-0060](../../adr/0060-the-person-is-on-the-loop.md)); the Need,
  the Validation, an example or a bug's steps while its own
  ([A spec read before ready](spec-review.md), [A person's answers](answers.md)).
  **A correction of a person's section**
  ([ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)):
  a `refine` naming the Need, an example, the steps or the Validation in
  `correct` (`correct: [validation]`), with another text for it, is
  proposed on the issue, never written over theirs; what else the refine
  adds is written as usual. A person's `workline:accepted` writes the
  corrected text in place of theirs.
  **In the reader's order** (the table's, `work.Headings`): the person's part — Need,
  an `example` (`## Example`) or a bug's `steps` (`## Steps to
  reproduce`), Validation — above a thematic break `---`; the builder's —
  Verification, Scope — below it. A `verification` the product owner
  gives is left out: the tester's. A section added goes after the nearest
  one before it in that order, else before the nearest one after it, at
  its heading's level, never moving a person's; the break is added when
  every section of the person's part comes before every one of the
  builder's and none is between them; a break alone after the person's
  part, as a footer, is that break. The example and the steps are never
  required. Need, Validation, the example and the steps are drafts: each
  follows a hidden marker alone (`<!-- workline:draft -->`), and the issue gets the label
  `workline:draft`. **A person accepts them with one label,
  `workline:accepted`** — on the issue, or on many at once from the list of
  issues; the engine creates that label with the first draft, so it is
  there to pick; only who may triage sets a label, so it is a person of the
  project's. Its description (`record.AcceptedSays`) names its other use:
  on a pull request, a yes to merge it, by the
  [merge policy](../../engine/merge-policy.md), which creates it too. The engine then takes the draft marks out and moves the issue
  to ready, with no agent. **Editing a draft makes it a person's too**:
  its text no longer the one the role wrote (the state's `wrote`, a
  digest per section), the mark left in it or not (`record.IsDraft`). A
  draft an earlier engine wrote — a visible line, "*Draft by the product
  owner: …*", around the marker — with no digest kept is told by its
  marker alone; the role now writes the marker alone. Scope names every file the change edits; about 5 of them are its `sources` (in
  the commit, as for naming its sources; more are kept and said with the
  agent's reason, `sources-unknown`), which the issue's state gets when
  it has none; given none, the engine takes the paths the Scope's text
  names that the commit holds (`acts.PathsIn`). A Scope naming none, or
  a path the commit does not hold, is left out, the rest of the refine
  written (`scope-without-files`, said in the summary with what a person
  may do). Each path the Scope writes in backticks is the developer's
  hint, so each must be found
  ([ADR-0065, change 2](../../adr/0065-code-only-what-converges-language-knowledge-in-packs.md#2-scope-as-paths-a-hint-not-a-fence),
  [#1228](https://github.com/JN0V/workline/issues/1228); `work.Unfound`):
  a file or folder the commit holds, a glob matching one of its files,
  or a file to create on a line `New:`. A Scope naming only new files,
  each on a `New:` line, needs no `sources`. A word with no `/` (a name,
  `os.Getenv`) is no path to check, nor one the repository's ignore
  rules match: a file the build writes, `app/build/outputs/…`, is a
  value in the Scope
  ([#1411](https://github.com/JN0V/workline/issues/1411)). A file the developer asked the Scope widened with, on its
  blocked issue, is kept though the commit does not hold it: its pull
  request adds it ([#1061](https://github.com/JN0V/workline/issues/1061)).
  That widening left out, an `unblock` beside it is refused
  (`scope-not-widened`): the issue stays blocked. Nothing to add drops the act (`nothing-to-refine`). The
  issue gets the label `workline:to-refine`; a blocked one, or one
  already `ready`, `needs-tests` or `developing`, keeps its label alone:
  an `unblock` beside the refine moves a blocked one, only `unready` moves
  a ready one back.
- **A Scope waits for its code** (#970). A refine's Scope on an issue
  whose code the run did not give — not in pre's `code-read`, its state
  naming no sources, its title and body no file of the commit
  (`noCodeGiven`) — or whose code this run names anew (a `sources`
  done naming a file the task did not give: pre's `code-given` lists
  those it gave; a Scope written beside sources it gave stands, no
  `needs-code`, [#1089](https://github.com/JN0V/workline/issues/1089);
  so does one in a run the line started again for the code the agent
  said it lacked, on the issue it is about, each file of its `sources`
  given this time, whole or in part
  ([#1146](https://github.com/JN0V/workline/issues/1146)); so does one
  there whose own files were all given, or whose guessed paths a line
  `Guessed:` says, module folders named and cut or not
  ([#1433](https://github.com/JN0V/workline/issues/1433)); a first
  run's is left out as below),
  is left out, said `scope-unread`: its paths would be a guess,
  and a guessed folder can hold the issue behind an unrelated claim.
  Its paths, checked as above, are kept as the issue's sources, the
  rest of the refine written; the issue, still lacking its Scope, is
  read again with that code. A refine with its Scope alone is dropped
  (`scope-unread`), the agent told to name the code with `sources`. A
  person's yes to a proposal is done as it reads. A Scope marked a
  guess — a line `Guessed:` (`work.Guessed`); its words saying no code
  was given are no longer read, English prose being no fact
  ([#1228](https://github.com/JN0V/workline/issues/1228)) — is the role's to rewrite: once its code is given,
  a refine's new Scope replaces it, never dropped as there already
  ([#1126](https://github.com/JN0V/workline/issues/1126)). So is a
  Scope on an issue holding a person's comment the role has not read:
  what it settles for the Scope goes there, the tester reading the body
  alone, and until it is there the developer takes the comment over the
  body; what it settles in a person's section is proposed for their yes.
  The task quotes those comments, who and when
  ([#1331](https://github.com/JN0V/workline/issues/1331),
  [#3028](https://github.com/JN0V/workline/issues/3028)). It gives
  the issue's body whole (cut past 20,000 characters only, for pasted
  logs) and every comment of a person who counts:
  only the role's and others' beyond the last five are left out, as a
  section rewritten whole loses what its writer could not see.
- **An answer read before ready**
  ([#1331](https://github.com/JN0V/workline/issues/1331)): the agent's
  `ready` on an issue whose run read a person's comment, its body as the
  role last read it, is held once (`answer-unwritten`) unless the run
  drafts a section of the spec on it (not the Verification alone) that
  is not dropped before the ready. The issue stays in
  refine, those comments unheard again (`heard`), the hold kept in the
  state (`answer-held`, their count). The next run quotes them again
  and says the ready was held; its `ready` is taken. Never held: the
  engine's own ready, a person's yes (`workline:accepted`).
