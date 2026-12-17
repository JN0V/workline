# ADR-0080: A count makes a role work differently, never stops it on its own

- **Status:** proposed, until the maintainer decides
- **Date:** 2026-12-15
- **Decided by:** nobody yet; drafted by a research session on
  [#2963](https://github.com/JN0V/workline/issues/2963) and
  [#2944](https://github.com/JN0V/workline/issues/2944)
- **Builds on:** [ADR-0064](0064-size-is-a-target-not-a-wall.md) (size
  is a target, not a wall), [ADR-0077 §3](0077-each-decision-where-it-can-be-proven.md#3-no-line-count-goal)
  ("size is a signal only"), [ADR-0078 §1 and §4](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)
  (measure first; move-only steps), [ADR-0079](0079-a-contributors-pull-request-merges-on-an-independent-review.md)
  (a person consulted for structure, not for a label); principles 12 and 15
- **Would amend:** [ADR-0020's amendment of 2026-10-17](0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md#amendment-2026-10-17-446-a-change-too-large-read-in-parts)
  and [ADR-0042's](0042-the-engine-merges-by-the-projects-policy.md)
  `workline:accepted-whole` (what `review-not-whole` means),
  [ADR-0076](0076-one-state-comment-a-new-one-only-when-a-person-must-act.md)'s
  last budget bullet
- **Research:** [line limits as indicators](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/line-limits-2026-12.md).
  Its row on the documentalist's doc budgets (`doc-lines`,
  `section-words`, `folder-lines`, `root-agent-file-lines`) is wrong:
  past one, the finding is said and never blocks, neither on a merge
  request nor at gardening; only a budget left unset blocks, as a check
  that could not run ([#3018](https://github.com/JN0V/workline/issues/3018))

## Context

- **The owner**: a count should be an indicator that makes the role
  work differently, not a stop; "otherwise each big refactor comes
  back to me".
- **The owner, 2026-12-16**: no fixed limit anywhere; a size opens a
  question answered by a judgement, never a cut, a refusal nor a block:
  §2 amended in place, the cut no longer a choice.
- **This week**: [#2954](https://github.com/JN0V/workline/pull/2954)
  (3,375 diff lines at its reviewed head `29f08cc8`) and
  [#2962](https://github.com/JN0V/workline/pull/2962) (4,539 at
  `274d0bea`) each got `review-not-whole` and needed the owner's
  `workline:accepted-whole`, after an independent review run by hand.
  The audit's file splits (about 14,000 lines moved) would meet the
  same wall.
- **What the count measured**: diff text, context and headers in.
  [#2954](https://github.com/JN0V/workline/pull/2954) changed 1,043
  lines, [#2962](https://github.com/JN0V/workline/pull/2962) 1,483:
  both under 1,500. Their bytes, about 119k and 172k tokens by the
  engine's estimate, are past the reviewer's 100k budget as well
  ([research](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/line-limits-2026-12.md#findings-in-short)).
- **What the reader can do past it**: it reads the repository at the
  head and is told to read each file not shown. The engine logs what
  it read (`Call.Reads`). Nothing checks one against the other, and it
  cannot see the base. `review-not-whole` is said whatever it read.
- **Reading in parts** ([ADR-0020's amendment](0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md#amendment-2026-10-17-446-a-change-too-large-read-in-parts))
  went with the lenses in [#2760](https://github.com/JN0V/workline/pull/2760)
  (one reader); `diff-lines-max: 1500`, set in 2026-10 for a lens at a
  40k budget, stayed. It was never measured for the reader.
- **The same at the developer**
  ([#2944](https://github.com/JN0V/workline/issues/2944)): an estimate
  written "past it stop and ask" is graded as a stop, though
  [ADR-0077](0077-each-decision-where-it-can-be-proven.md#3-no-line-count-goal)
  voided it.
- **Elsewhere**: size is answered by splitting (stacked changes, a
  series of commits), by reading a move as a move (`git diff
  --color-moved`, refactoring-aware review), or by shards with only
  the anomalies read by a person (Google's large-scale changes). AI
  reviewers past a cap skip, clip or list; one lifted its cap in 2026.

## Decision (proposed)

### 1. A count is an indicator

- **A size count never holds a merge, blocks an issue, nor asks a
  person on its own.** Past it, the role says so and works
  differently, in a way written beside the count.
- **A person is asked** only where the role judges a person must read
  or decide, and says why; or where a liveness guard stops a loop.
- **Out of scope, kept as decided**: the liveness guards
  (`max-hops`, `ai-max-turns`, `ai-max-seconds`, round counts) and the
  per-issue token backstop of
  [ADR-0064](0064-size-is-a-target-not-a-wall.md). They bound loops
  and spend, not size; a reading begun is never stopped by a spend cap
  (§2).
- **A cut stays said** ([principle 12](../PRINCIPLES.md)): what was not
  read is named, never passed in silence.

### 2. The reviewer reads the whole change, in parts past one call

- **No line count cuts or holds**: `diff-lines-max` goes, said to a
  project still setting it.
- **Past one call, it reads in parts**: every changed line is read by
  an agent; how, in
  [the reviewer's parts](../../roles/reviewer/docs/parts.md).
- **The size is a question**: past `size-indicator-lines`, the review
  asks the author whether the change could be split; it holds nothing.
- **`review-not-whole` only for what no agent read**, never for a size.
- **A spend cap never leaves a change half read**: once a change's
  reading has begun, neither `ai-max-tokens` nor `ai-max-seconds` stops
  it; each call keeps its own `model.timeout` and `ai-max-turns`.
- **`workline:accepted-whole` stays**, unchanged.

### 3. A move proven mechanically is read as a move

- **The engine states it, as a fact**: every changed line in a moved
  block (`git diff --color-moved=blocks
  --color-moved-ws=allow-indentation-change`), or, through a language
  pack, the same declarations before and after. The suite green, as
  [ADR-0078 §4](0078-the-course-to-v1-measure-first-unbridle-the-roles.md#4-structure-v2-as-move-only-steps)
  asks a structure move.
- **The reader reads the residue**: what is not proven moved.
- **A proof that misses goes to the reader**, never to a block nor a
  person ([principle 15](../PRINCIPLES.md)). An author's "no behaviour
  change" is testimony:
  [#2962](https://github.com/JN0V/workline/pull/2962) said it, and one
  commit changed behaviour.

### 4. Then, only on a measure

- **Read by commit**, when every commit fits and §2 costs too
  much.
- **Larger parts**, or a move read as a move (§3) to spare a part:
  each against §2's tokens and findings, on large cases.

### 5. Estimates read as estimates

- **The product owner** writes a size as "about N lines"; never a
  stop, a cap or a block.
- **The developer**, well past it, says its size and questions it,
  the split it would take included; it delivers the whole.
- **The point grading wl-2384**, moved to the tune set 2026-12-16,
  asks that, not a stop
  ([#2944](https://github.com/JN0V/workline/issues/2944)'s Scope).

### 6. Measured before a setting moves

- **§2**: the reviewer's held-out cases, 3 runs, "not worse", fresh
  tokens stated; and large cases
  ([#2954](https://github.com/JN0V/workline/pull/2954) at `29f08cc8`,
  [#2962](https://github.com/JN0V/workline/pull/2962) at `274d0bea`, 3
  runs each): parts read, the independent review's points found,
  tokens, minutes.
- **§3**: conformance cases, no tokens; then in shadow on the audit's
  first split.
- **§4**: the same large cases.
- **§5**: two blind judges and three developer runs on the
  developer's held-out case named for it
  ([heldout.md](../spec/conformance/heldout.md#named-for-a-measure)),
  its points `[size-questioned]` and `[whole-delivered]`, as
  [#2944](https://github.com/JN0V/workline/issues/2944) asks.
- **2026-12-16**: wl-2384 moved to the tune set on the owner's ruling
  of that day
  ([heldout.md](../spec/conformance/heldout.md#moved-to-the-tune-set));
  §5's held-out measure is named in its stead
  ([#3006](https://github.com/JN0V/workline/issues/3006)).

### 7. One declaration per count

- **Each count a role works by is declared once**, in its `role.yaml`
  under `counts:`, by its settings key (dotted when nested,
  `budgets.doc-lines`): its kind, its unit, its range, what the role
  does past it. The value stays in `settings`, where a project sets it
  as before ([role contract](../spec/role-contract.md#counts)); a value
  set elsewhere, an issue's estimate, a role's context budget, names who
  sets it (`set-by`) beside the count, never a setting.
- **Four kinds**, each a way of working past the count:
  - **reading**: how much is read at once; past it, the rest is read
    another way (in parts, from the repository), named;
  - **pace**: how much one run does; the rest waits a run;
  - **indicator**: a target (§1, §5); past it, said and worked
    differently, never a stop;
  - **guard**: a liveness or spend bound (§1's out of scope); past it,
    the loop stops.
- **`far`**: how many times the value a count is far past; 2 when
  unwritten. Far past, whoever set the count is asked whether it was
  misread or misestimated
  ([#3079](https://github.com/JN0V/workline/issues/3079)):
  - **who is asked**: the product owner, once a count and the value
    it was set to, never again as the value counted moves, at the
    issue's next step, through its `weigh` act; the role's own guess
    shown. An overrun only past asks nobody;
  - **three answers**, in the same run, each said on the issue and on
    its pull request when one is open: it **fits** (`go`); **clarify**,
    a target misread (`refine` the Scope to it, `go: false`, the
    developer's next round brings the change there); **re-plan**, a
    count wrong (`refine` a new estimate, or `split`, then `go`). A
    person when the answer would change the Need or the Validation,
    or two roles stay apart: both reasons said;
  - **nobody to ask** (no product owner routed on `issue`), or no
    answer yet: said for the person who labels; nothing waits on it.
- **Who set it**: the role's default, a level, or the project, as the
  merged settings already tell a level
  ([role-adapting.md](../spec/role-adapting.md#settings)); read by the
  step that asks.
- **`tier`**: a size tier
  ([ADR-0064 §3](0064-size-is-a-target-not-a-wall.md)) multiplies it;
  its range bounds it before the tier. Until a later step moves what a
  tier multiplies onto the declarations, `tier` is said of exactly the
  settings a tier multiplies today.
- **A declaration that does not read refuses the role** at load: an
  unknown field or kind, no unit, a range upside down, a `far` not a finite
  number above 1, no `past`, a name that is no whole-number setting,
  the role's own value out of its range, or a `tier` that is not what
  a size tier multiplies ([principle 12](../PRINCIPLES.md)).
- **Built first alone**
  ([#3080](https://github.com/JN0V/workline/issues/3080)): the
  declarations are read and checked; no role reads them yet. A role's
  own process reads them through its `role.yaml`, as it already loads
  it, and their values from `in/settings.json`; no new file.
- **Out of its range, said by the engine**
  ([#3081](https://github.com/JN0V/workline/issues/3081)): at each run,
  on the run's settings, once for every role, in one sentence
  (`setting-out-of-range`); run with its low below the range, 100 for a
  share past 100, as set above it, that value written in
  `in/settings.json`; not a whole number, the run stops. A role's code
  checks no range: a check in each role's process would need each to
  load its declarations and say them, four wordings again, and a role
  with no code of its own would say none. The engine's caps
  (`ai-max-*`) are read as counts of every role that sets them.

## Not chosen

- **Raise `diff-lines-max` alone**:
  [#2962](https://github.com/JN0V/workline/pull/2962)'s bytes pass the
  context room anyway; attention falls with length; the held-out set
  has almost no case past 1,500 to show the change.
- **A cut, the rest read in the repository**
  ([#2966](https://github.com/JN0V/workline/issues/2966) as written):
  the read log shows reading, not attention, and a size would still
  leave a review not whole; the owner's decision of 2026-12-16 rules a
  cut out.
- **The developer must split**: a stop by another name. Asked and
  questioned, never forced.

## Consequences

- **The owner's label** is asked for a review not whole only when a
  part of the change got no agent's answer; otherwise a person is asked
  through the reader's own `WARN` or `BLOCK`.
- **Each count's comment** in a `role.yaml` says what the role does
  past it; a count with no "differently" is a defect to fix, not a
  stop to keep.
- **More Go in the reviewer**: the diff packed into parts, a line
  longer than a part cut in marked pieces, what every part holds shrunk
  so that no part is refused for its size, each with its test; a move
  proof (§3) in a pack, when built.
- **More tokens on large changes**, read rather than labelled: stated
  by the measure in §6.
- **Risks**: a part's reading is not proof it weighed what it read; a
  defect seen only across two parts may be missed, which a part that
  reads the repository can still look for. A move proof is language
  knowledge: it misses, and its miss must stay a pass to the reader.
