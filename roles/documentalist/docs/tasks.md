---
sources:
  - roles/documentalist/code/documentalist.go#readingChars
  - roles/documentalist/code/documentalist.go#docEvidenceLines
  - roles/documentalist/code/documentalist.go#suspectDoc.evidenceFor
  - roles/documentalist/code/documentalist.go#preRun.giveSourcesNow
  - roles/documentalist/code/documentalist.go#preRun.leaveForNextRound
  - roles/documentalist/code/documentalist.go#suspectTask
  - roles/documentalist/code/documentalist.go#docTask
  - roles/documentalist/code/cite.go#citeTask
  - roles/documentalist/code/freshness.go#wholeChars
  - roles/documentalist/code/freshness.go#sourcesNow
  - roles/documentalist/code/parts.go#vouchFor
  - roles/documentalist/role.yaml#settings.ai-max-calls
  - roles/documentalist/role.yaml#settings.ai-max-tokens
  - roles/documentalist/role.yaml#settings.whole-chars
  - roles/documentalist/role.yaml#settings.judge-in-parts
  - roles/documentalist/role.yaml#settings.parts-move-checked
checked: 90c564b2f
verified: agent:documentalist
---
# Documentalist — the agent's tasks

What the agent is asked of the suspect docs, judged whole or in parts. A
doc is *vouched for* when its `checked` moves to the commit the task gave.
When gardening (the scheduled run, nightly or weekly), the agent also gets
stale docs, duplicates, splitting docs over budget, and the
pages the reader checks flag: [gardening](gardening.md). Part of [the documentalist](../README.md).

## Suspect docs

### What a task holds

- Each doc, its lines numbered.
- What changed in its sources: 240 lines of diff a doc, whatever the
  number of sources.
- Beside it, its sources as they are now, in full, when they fit, since
  vouching for every sentence needs them
  ([ADR-0012](../../../docs/adr/0012-a-doc-is-judged-against-its-sources-whole.md)).
- A doc far behind, whose changes do not fit: its sources as they are now
  alone, or [in parts](parts.md) when they do not fit either.
- Sources that do not fit, though what changed in them does: what changed
  alone on a merge request; when gardening, [in parts](parts.md)
  against them all.
- The commits its `checked` must name.
- A doc too long to be shown with all that: named, for an agent that
  reads files itself (`claude`) to read in a copy of the repository;
  `checked` cannot move. Another agent is shown it all the same: a task
  past the role's context budget is read in parts.
- For an agent that reads files itself (`claude`), the whole project to
  read, in a copy of the repository at the commit judged, beside what is
  shown: words nothing in the project does are fixed, citing the code
  that stands there instead; only what reading cannot settle is left in a
  note. Given only a part of a doc's sources, what that part does not show
  is kept. A doc judged in parts reads the same copy, in each part and in
  the fix that follows ([judged in parts](parts.md#the-parts)). A `cmd:`
  agent, or `ai: none`, gets no copy, as before.

### How many

- At most `ai-max-calls` docs per call, and no more than one reading
  holds, so that each doc is read whole beside its sources.
- A doc alone past one reading is given all the same, never refused: the
  engine reads its task in parts, then the agent answers once on the
  whole; `checked` cannot move then.
- Docs left out are taken in the run's next round, once the first ones are
  applied ([role contract](../../../docs/spec/role-contract.md#one-run),
  "Again"); past the last round,
  they stay suspect for a person or a later run.
- `ai-max-tokens` caps what a run spends, all calls together: past it, the
  agent is asked nothing more and the rest waits.

### When `checked` may move

`checked` is earned by what the task gave
([ADR-0014](../../../docs/adr/0014-checked-is-earned-by-what-was-read.md)):

- **Every source whole**: a doc is told it may move `checked` only when
  every one of its sources went whole into the task, as it is now — every
  text file under a source path, the section of a source doc, the part of
  a file a source names (`f.go#Name`) — up to the
  project's `whole-chars` together (20,000 characters by default; the
  task grows by as much as it is raised), in a task one call read whole.
- **A task read in parts**: past the role's context budget, no one call
  read a doc against all its sources, so `checked` moves for none of its
  docs; the judge refuses a move (`checked-unread`) and sets `judged`.
- **Otherwise**: a doc judged on diffs alone, or beside a doc of the same
  task it follows, is told that `checked` cannot move. Its fix leaves it
  and sets `judged`, the judge refusing a move (`checked-unread`), and the
  doc stays suspect for a person. The same holds for docs due and for
  stale docs. What the run says of it names what was read
  and what was not ([the check](judge-findings.md#what-the-finding-says)).
- **A source that cannot be read** — a file gone, a section whose
  heading is renamed or removed, a named part gone from its file — is
  never given as empty: the doc is
  judged on what changed, so `checked` cannot move. With nothing else to
  judge it on (far behind, or stale), it is not put before the agent: the
  finding says which source, and a person judges it.
- **A line count off**: the doc is told each one, with the real count,
  counted by the engine. `checked` cannot move while one stands
  (`checked-over-count-off`), so the fix brings it to that count or leaves
  `checked`. That change needs no claim, the task says: the engine's count
  is the evidence, and a count is not words a file holds, to be quoted.
- **In parts**: a fix never moves it; the engine does when the parts
  support every line stating something, unless the project turns
  `parts-move-checked` off
  ([judged in parts](parts-fix.md#when-checked-moves-after-parts)).

### Every word removed is cited

Every task judging docs — suspect, stale, due, the fix after
the parts — says that every word a patch takes out of a body is cited
([ADR-0014, step 2](../../../docs/adr/0014-checked-is-earned-by-what-was-read.md#2-the-mechanical-checks-no-agent);
[how the judge reads claims](judge-claims.md)):

- beside the patch, a `claim` for each place, with the doc's lines and
  either a source's words quoted (`status: contradicted`, `source: {doc's
  source file, quote}`) or a name the code no longer has (`status: gone`,
  `name`);
- `doc` names the doc when the answer patches several;
- sources are not numbered in the task, so a claim quotes, and the engine
  finds the quote;
- a comment is not evidence: with nothing else to cite, the words stay,
  and a `note` says what could not be confirmed, naming its doc in `doc`:
  that doc's `checked` does not move (`checked-over-note`,
  [the check](judge.md#moving-checked));
- an agent that reads the project and finds nothing in it doing what the
  words say cites the code standing where it would happen, or the line
  that only declares the name, and fixes them: only what reading cannot
  settle goes to a note.

## Judged in parts

A suspect or stale doc whose sources, as they are now, do not fit a task
is judged in parts when gardening
([ADR-0009](../../../docs/adr/0009-docs-far-behind-are-judged-in-parts.md)):
each part holds the doc whole and a share of its sources, and the engine
puts their claims together. How: [judged in parts](parts.md).
