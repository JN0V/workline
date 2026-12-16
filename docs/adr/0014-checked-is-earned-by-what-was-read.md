# ADR-0014: `checked` is earned by what the engine can show was read

- **Status:** accepted (2026-10-01), after a critical review by seven
  independent reviewers (BMAD analyst, architect, product manager,
  developer; adversarial, verification-gap and edge-case lenses);
  amended 2026-10-01 (who confirms a verdict), 2026-10-02 (where the
  weekly sample is written: ADR-0015), 2026-10-15 (what step 3 left),
  2026-10-18 (`checked` earned in parts, measured, off, then on),
  2026-10-21 (a doc suspect only when a line it names changes),
  2026-11-25 (a page split off carries its doc's `checked`)
- **Date:** 2026-10-01
- **Amends:** ADR-0012 (a doc judged against its sources whole), ADR-0013
  (`judged`)

## Context

The documentalist's fixes, reviewed against the code
([documentalist-fixes-reviewed.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-fixes-reviewed.md)),
fail in two distinct ways:

- **An unearned `checked`.** Five DomoticsCore docs (six when accepted:
  counted again in step 0, five distinct) had `checked` moved over
  false numbers or dates. Every one had sources far past what a task shows
  whole (20,000 characters; 28 to 165 KB): the agent saw diffs alone, and
  the judge accepted the move (documentalist.go, `sourcesNow` appended only
  when it fits; judge.go, no refusal). The engine let the agent vouch for
  what it never read — a missing check, not only a careless agent.
- **A wrong edit.** On workline, three fixes were wrong in content, none
  moved `checked`: a stale code comment or template header taken as truth
  (d38a0e4, #29), a true claim removed because the sources given did not
  show it (d43b3f2); on DomoticsCore a bug long fixed was rewritten instead
  of removed (92feb08). Quoting would not have stopped #29: it was judged in
  parts, with quote-checked claims, and still followed the comment.

The measures did not see either: no evaluation case grades whether
`checked` moved over what stayed false, results are read at their best, and
the review itself is one agent's reading, not yet confirmed by a person. A
person reading with Claude made the same mistake (9e20ce2 kept "~283 lines"
and moved `checked`).

## Decision

The order matters: each step is measured, with the bar written below, before
the next is built.

### 0. The engine refuses an unearned `checked` (now)

- **`checked` moves only when every source was given whole in the task.**
  Otherwise the fix must set `judged` (ADR-0013); a move is refused
  (`checked-unread`). On every path: merge request, gardening, `workline
  docs`, the release. Fixes keep being committed: what the agent writes is
  right four times in five, and each lands on a merge request a person
  merges (ADR-0011); the doc it fixes stays suspect for a person.
- **The damage already done is undone.** Every `checked` moved since
  adoption — by the bot or by a person — on a doc whose sources were not
  read whole at that commit is read against them, however large, and put
  back to `judged` at that commit when found false, in one reviewed
  commit per repository: the doc shows as suspect again, for a person. A
  size alone never says a `checked` was not earned.
  *Amended 2026-12-16: the owner's decision that a size never refuses
  nor blocks on its own; sources past `whole-chars` are read all the same.*
- Shipped in a release; projects take it by moving their pinned version.

### 1. The ground truth and the evaluation, before any new mechanism

- **A person confirms the reviewed verdicts**, each at its own commit, and
  the research file says which are confirmed. Unconfirmed verdicts are not
  cases. *(Amended 2026-10-01: a second, independent check confirms, not the
  person; see Amendment.)*
- **A fixture of real shapes** (`drifted`): a fenced tree listing
  "(524 lines)", a `| File | Lines |` table, "~283 lines", "< 800 lines", a
  sibling doc sharing a version, a stale comment against a config default, a
  line "returns 1.4.0 instead of 1.4.1" about a bug fixed, a true claim
  backed only by a record, and a clean control doc that must end `checked`.
- **New grades**: `finding`, `no-finding`, `judged-is-head`,
  `checked-unchanged`. Every documentalist case grades both: never `checked`
  over a planted falsehood, and `checked` on the clean control.
- **Pass rates, not the best**: at least five runs per model; a held-out set
  (WaterMeter, DomoticsCore after #114, workline's nightly gardening) never
  used while designing. The baseline is measured on the documentalist as it
  is, then after step 0.

### 2. The mechanical checks, no agent

Each with conformance cases, negative ones first, then measured on copies of
DomoticsCore and workline for misses and false alarms.

- **A line count off** (`count-off`): a count next to one file the doc names
  among its sources (by path suffix), in prose, a table row or a listing;
  not next to a limit word (`<`, under, limit, max, target) nor in a doc
  with `sources: []`, a changelog, a decision record or a derived block.
  Exact within one line, or a tenth for `~`. While one stands, `checked`
  cannot move. Tests, fields and other counts: only through a project's
  `derive` command, never guessed.
- **A replaced value left** (`value-left`): a version a fix replaces, still
  in the same doc (a badge's link) or in a doc declaring the same source
  file; three-part versions only; reported, never fixed by the engine;
  history docs excluded.
- **The removal rule**: a fix that removes a body line must cite why — a
  source contradicting it, or a name the engine finds gone from the code
  (as `identifier-gone` does). A removal without it is refused. Condense,
  dedupe, split and merge tasks are exempt: they move text, the judge checks
  where it went.
- **A comment is not evidence**: a fix whose only source for a change is a
  comment line (by file type: `//`, `#`, `/* */`, `<!-- -->`) is refused,
  and the disagreement between comment and code is reported instead.

### 3. A gate before any claims

After step 2, the reviewed commits and the held-out set are replayed, and
what still goes wrong is counted by kind. Only what remains is designed for,
in an ADR of its own. If quote-checked claims are still needed, that ADR
must answer what the review found the first draft did not: the engine, not
the agent, lists the lines stating a fact and sets `checked`; claims are
checked against the doc as patched; the sources are numbered; a quote must
hold the doc's numbers, versions and names; a claim may cite several lines,
or an absence the engine checks; support is checked by a model independent
of the one judged (ADR-0005), since a quote can exist without proving the
sentence; a person can confirm one passage without rereading the doc; and why
claims now pay, where docs/research/documentalist.md found claim extraction
costs more than it gives.

### 4. Acceptance, written before it is measured

Step 0 to 2 are done when, on the held-out set, over five runs:

- no `checked` moved over a passage a person finds false;
- no true claim removed; no comment winning over the code;
- every line count off and every replaced value left that the rules cover
  is reported, with fewer false alarms than real ones;
- the clean control ends `checked` in every run;
- the right fixes (versions, flags) are still made, at least as often as at
  the baseline;
- tokens per judged doc no more than at the baseline plus a tenth.

Then every week a sample of the docs vouched for since — one in ten — is
read against the code by a model of another provider or a person, written to
the measures; one false `checked` sets the documentalist back to step 0.
*(Amended 2026-10-01: who reads, as for step 1; see Amendment.)*

**Measured (2026-10-02): held**, at the third run, on the engine at
d890be5, five runs on Sonnet over the held-out set: nothing false
vouched for, nothing true removed, every count off reported, the right
fixes made, +5.7% tokens a judged doc on the first night. Steps 0 to 2
are accepted; the weekly sample starts with the release
([roles/documentalist/docs/tried.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/documentalist/docs/tried.md), 2026-10-02).

## Amendment (2026-10-01)

- **A verdict is confirmed by a second check, not by the person
  rereading commits.** A check independent of the first review reads the
  verdict against the code at that commit (`git show <commit>:<path>`) and
  agrees; the record says who checked and at what independence level
  (ADR-0005), honestly. Only a real disagreement goes to the person, with
  the change, the proof and both readings beside it.
- **Step 4's weekly sample** is read the same way: a model of another
  provider when one is available, else the best level ADR-0005 reaches,
  said in the measures; a disagreement, or a false `checked` found, goes to
  the person.
- **Done for the sixteen reviewed verdicts** (2026-10-01) at ADR-0005
  level 3, not another provider: an agent of the same provider, sharing no
  context with the first review, confirmed all sixteen, five with a
  correction; none needed the person. d38a0e4 was wrong in fact, but
  nothing in its tree contradicted it: a race between branches, not a
  misreading, and not an evaluation case
  ([docs/research/documentalist-fixes-reviewed.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-fixes-reviewed.md)).

## Amendment (2026-10-02)

- **Step 4's weekly sample is built** (`workline sample`), and its
  "written to the measures" is decided in ADR-0015: the result goes to one
  tracking issue on the forge, a comment a week, not to a commit. A false
  `checked` — or one whose sources could not be read whole — labels that
  issue `documentalist-step-0` and opens a merge request putting the doc's
  `checked` back, for the person, who confirms by merging.
- **The reader** is the judge the project sets, never the model the
  vouching commit names (`Workline-Model`); on workline, Opus reading what
  Sonnet vouched for, ADR-0005's level 2, no other provider being set up.

## Amendment (2026-10-15): what step 3 left

Decided on [#106](https://github.com/JN0V/workline/issues/106), for the gaps
[step 3](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/documentalist-fixes-reviewed.md#replayed-with-a-real-agent-adr-0014-step-3) left:

- **Built**: a part's support quoted from a comment only is no support
  (step 2's rule, in parts): it neither settles nor disputes another
  part's claim; the fix is told, the comment reported
  (`comment-disagrees`) when the code contradicts it.
- **Left**: a line no part claims (parts never move `checked`); a fixed
  bug left in a doc (`value-left` reports it); a claim reaching three
  lines either way (stricter, it would withhold more right fixes).

## Amendment (2026-10-18): `checked` earned in parts

Decided by the maintainer on
[#482](https://github.com/JN0V/workline/issues/482): step 0's "every
source given whole in the task" may also be met by parts that read every
line of every source file, found nothing wrong, and quote each word of
every line stating something in a support from the code
([ADR-0009, amended](0009-docs-far-behind-are-judged-in-parts.md#amendment-2026-10-18-checked-after-parts-measured-off)),
adopted only if five evaluation runs in parts hold step 4's bars.

- **Measured** (2026-10-18, five runs of `finds-planted-defects-in-parts`
  with a clean control):
  - no `checked` moved over a planted falsehood: **held**, 5 of 5;
  - the clean control ends `checked` in every run: **not held**, 3 of 5;
  - no true claim removed: held, the four true sentences kept in every
    run; the four defects fixed in 4 runs of 5, one left once, its doc
    unvouched;
  - tokens: 4.9k a call, as before.
- **So not adopted yet**: `parts-move-checked` is off by default; a
  project may turn it on. Measured again once the control is exact.
- **Measured again** the same day, the control made exact
  ([ADR-0009, amended](0009-docs-far-behind-are-judged-in-parts.md#amendment-2026-10-18-checked-after-parts-measured-again-on)):
  - no `checked` moved over a planted falsehood: **held**, 5 of 5;
  - the clean control ends `checked` in every run: **held**, 5 of 5;
  - no true claim removed: held; the four defects fixed in 2 runs of 5,
    one left in each of the others, its doc unvouched;
  - tokens: 4.9k a call, as before.
- **Adopted**: `parts-move-checked` is on by default. The fix's recall
  on the planted doc is to watch: all four defects fixed in 6 runs of the
  ten, where the eight runs of 10-17 fixed them all.
- **The shipped engine, measured** (a part's quote placed one line either
  side,
  [ADR-0009, amended](0009-docs-far-behind-are-judged-in-parts.md#amendment-2026-10-18-the-shipped-engine-measured)):
  no `checked` over a planted falsehood, 5 of 5; the control `checked`,
  5 of 5; all four defects fixed, 5 of 5; 4.9k tokens a call.
- **The weekly sample** reads a doc whole, which a doc earned in parts
  cannot be: its `judged-in-parts` at its `checked` says so, and it is
  listed for a person, never called unearned nor put back.
- **What step 3 left** (2026-10-15), "a line no part claims": with the
  setting on, such a line keeps `checked` where it is, the finding naming
  it.

## Amendment (2026-10-21): suspect only when a line it names changes

[ADR-0051](0051-a-check-sits-where-its-catch-is-worth-its-cost.md), step 7. Measured that day: 88 of 91
of workline's docs name a source over the 20,000 characters a task reads
whole, so the night can move `checked` on almost none of them; each pull
request touching `cmd/workline` or the engine made 40 to 50 docs suspect.

- **A doc writing names in backticks** (flags, identifiers, settings,
  files) is suspect only when a commit's change to one of its sources:
  - changes a file it names, at all;
  - or removes or changes a line holding a name it writes, or a value it
    states (a number of two characters or more: `3600`, `1.4.1`).
- **A line added alone** makes it suspect no more.
- **A doc writing no name in backticks**: any change, as before.
- **Measured** with the engine on workline, docs suspect before and
  after the rule, 2026-10-26:
  - the whole repository on `main` (gardening's count): 26, then 21;
  - #623, #624, #625 each at its own merge: 18 then 16, 8 then 1, 3
    then 1;
  - a first estimate by a script, on four pull requests, had 93 then
    33: the engine's rule cuts less.
- **What still flags most**: a release's version bump, on the line
  holding `WORKLINE_VERSION` a doc names; a release tool's own pull
  request drops it, any other range does not.
- **What escapes**: a change of behaviour on a line holding no name or
  value the doc writes. The case kept for it: `TokenTTL = 3600` becomes
  `7200`, while the doc says "one hour" and names only `RefreshToken`.
- **What still catches it**: the staleness check reads a doc again 180
  days after its `checked` (`freshness.stale-after-days`); the weekly
  sample re-reads one doc in ten vouched for.

## Amendment (2026-10-26): a source may name a part of a file

[ADR-0053](0053-a-source-may-name-a-part-of-a-file.md): a source naming a
Go declaration or a YAML key after `#` makes its doc suspect only when
that part changes, and a task reads that part whole, not the file. The
rule above applies to the part's lines.

## Amendment (2026-11-25): a page split off carries its doc's `checked`

The owner's decision: a doc over its budget is split into linked pages,
as a person split twelve on 2026-11-23, its new pages with a proper
header ([gardening](../../roles/documentalist/docs/gardening-split.md)).

- A new page carries the doc's `checked` as it is, never another commit:
  its lines, moved unchanged, are the lines that `checked` vouched for.
  Its `sources` are among the doc's.
- The doc's own `checked` still never moves in a split: no source is
  read.

## Not decided here

New code no doc describes (today silently ignored unless `documented` is
set) is its own decision, in [docs/BACKLOG.md](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/BACKLOG.md): deriving `documented` from the
declared sources is circular, and it costs an agent call per file added; it
starts without AI, by folder.

## Consequences

- Fewer docs vouched for, at first: most fixed docs end `judged`, listed
  for a person. That is what was checked.
- A doc with sources too large to read whole is never vouched for by an
  agent: it is split, its sources narrowed, or a person reads it.
- The evaluation grows real shapes and costs more runs per measure.
