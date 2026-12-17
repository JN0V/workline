---
sources:
  - roles/documentalist/code/documentalist.go#preRun.askRewrite
  - roles/documentalist/code/split.go#splitCandidates
  - roles/documentalist/code/split.go#writeSplitTask
  - roles/documentalist/code/split.go#judgeSplit
  - roles/documentalist/code/split.go#saidOn
  - roles/documentalist/code/split.go#leftWhole
  - roles/documentalist/code/split.go#bornHeader
  - roles/documentalist/code/records.go#isHistory
checked: eccf903f1
verified: agent:claude-code
---
# Documentalist — a doc that seems too big

Part of [the gardening tasks](gardening.md).

## Weighing it

A doc past its size (its lines first, then an agent's entry point, then a
section) asks what its reader needs. The agent answers as a person would,
with one judgement:

- **Leave it**: it reads best whole, such as a reference read as one
  block. The agent says why in one sentence; the size's finding and the
  merge request carry it. Only the doc's header changes: it records the
  body left whole (`weighed: <hash>`).
- **Cut**: a part another page already says, as written, gives way to a
  sentence and a link to that page.
- **Delete**: a part no longer true goes, with a claim saying why: the
  code's words, quoted, or a name the code no longer has
  ([claims](judge-claims.md#removed-words-need-a-claim)).
- **Regroup**: a part that belongs on another page moves there, a link
  left in its place.
- **Split for a reader's reason**: parts a person reads apart move into
  new pages beside it; the agent names that reason in one sentence, and
  the merge request shows it.

A size never refuses an answer: a page may stay past its size, and a
part may be short. Under `page-words` (80), a page only seems too small,
a question the agent weighs.

## When it comes

- One doc a run, so each change stays reviewable; each other doc past
  its size is said split in a later gardening run. In the same round
  when it asks nothing else; else in a
  round of its own once the others are done, before the
  [reader's](reader.md). Suspect docs do not starve it, but the round is
  dropped once `ai-max-tokens` is spent, or while
  `max-open-merge-requests` of its merge requests wait.
- A doc is given to the agent however large: a task past the role's
  context budget is read in parts by the engine, then the agent answers
  once on the whole.
- A history doc (a changelog, a decision record, a tried or research
  record) is never the task: moving its parts away rewrites the record;
  its size stays reported, for a person.
- An archived doc (`archived: <date>` or `true` in its header) is never
  the task, nor reported past its size or as a duplicate; its links are
  still checked ([budgets](checks-docs.md#budgets)).
- Only when gardening: a merge request or a push never turns into a
  rewrite of the docs.
- A doc left whole is not weighed again while its body is the one its
  header records, said on its finding: the next doc past its size goes.
  - Once its body changes, it is weighed again.
  - Its merge request closed without merging records nothing: the doc is
    weighed again.
  - Left whole with no reason said, it records nothing either, its
    finding saying so.
- A doc a cut, delete or regroup leaves past its size is weighed again
  once that change is merged: its body is a new one. Its finding says so
  in the run that proposes it.
- A patch still refused once asked again is said as warnings; at night
  the job stays green, and the next run asks again.

## How parts move

- Whole parts (a section, a list, a table) move as written; a sentence
  and a link stay in their place.
- A new page goes beside the doc, named after it (`run.md`,
  `run-people.md`). It carries the doc's header: its `checked` as it is,
  the lines moved being the lines it vouched for, and those of its
  `sources` the page speaks of; nothing else.
- A page a part joins keeps every line it had, and its header.
- A link elsewhere in the repository to a part that moved follows it:
  the task lists those lines, and the patch changes where they point.
- Nothing is written anew but pointers (a paragraph, list item or table
  row of about `budgets.pointer-words`, 30 words, linking to a page of
  the docs) and headings made of the doc's headings' words. A longer pointer is said (`written-anew`,
  a warning) and put to a judge: does it only point? Set to null, the
  budget is off: the task says no length, and no pointer is weighed. A reference
  definition the doc holds may be repeated, word for word and once, on a
  page that uses it.

### What the judge refuses

The judge refuses an answer's patch when:

- it touches an existing doc other than the doc, the pages a part joins
  and those linking to its parts, or a record or an archived doc gains a
  part (`patch-off-task`);
- a page a part joins, or a doc linking to a part, loses a line or
  changes more than where its links to the doc point (`rewritten`);
- a line leaves the doc and is found on no page, unchanged but for a
  heading's level or where its links point, nor said as written on a page
  a pointer left in the doc links to, nor cited by a claim that holds
  (`rewritten`, or the claim's own refusal). A line is said as written
  when all its words are on that page in a row, a link's target aside;
  most of its words, or its words scattered over the page, are not
  enough. A reference updated in place, keeping most of its words, is
  fine;
- a link moved points elsewhere than where it did, the doc or a page a
  part joined; a link to another site moves unchanged (`link-retargeted`);
- a line is written anew: only pointers and headings of the doc's
  headings' words are (`written-anew`); a longer pointer is weighed, not
  refused;
- a new page's `checked` is not the doc's (`checked-unread`), or it names
  a source the doc does not, or none when the doc names some
  (`sources-not-carried`), or its header holds another key, such as
  `verified` (`header-not-carried`);
- a MUST or SHOULD is lost (`rule-lost`);
- a page a part joins is not linked from the doc (`not-linked`);
- it splits with no note naming the reader's reason (`reason-unsaid`);
- it brings a problem the docs did not have, or makes one bigger, a size
  aside (`patch-introduces`): a dead link, a passage written twice, or a
  reader problem
  ([reader checks](checks-docs.md#docs-for-their-reader)), the doc and
  the pages its parts join counted together, a line moved taking its
  problem with it. A paragraph or a cell past its words is said, not
  refused.

A hunk quoting a doc wrong is placed as for a suspect doc
([hunks](judge-hunks.md#hunks-that-misquote-the-doc)); one whose place is
in doubt is refused. A patch moving an existing doc's `checked` is
refused (`checked-unread`): moving text gives none of its sources.
