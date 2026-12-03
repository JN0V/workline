# ADR-0077: Each decision where it can be proven

- **Status:** proposed, until the maintainer merges it
- **Date:** 2026-11-28
- **Decided by:** the maintainer, on 2026-11-28, on two studies made
  apart, a data study and an adversarial review; code read at
  `0f5e0bb1b` on `main`
- **Builds on:**
  [ADR-0065](0065-code-only-what-converges-language-knowledge-in-packs.md),
  [ADR-0068 §2,
  §3](0068-the-line-steps-back-on-its-own-drift.md#2-prompt-first-code-what-converges),
  [ADR-0064](0064-size-is-a-target-not-a-wall.md); principles 4, 7, 12
  ([PRINCIPLES.md](../PRINCIPLES.md))
- **Supersedes:** the code budget of 2026-11-25, "until 1.0, a fix is
  net ≤ 0 lines of non-test Go", wherever it is written:
  - [ADR-0074, Steps](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#steps):
    "each is net 0 lines of non-test Go or fewer";
  - [ADR-0075 §8](0075-urgent-work-first-and-a-merge-queue-of-our-own.md#8-the-code-budgets-exception):
    the exception and "any other change keeps net ≤ 0";
  - [ADR-0076, the budget exception](0076-one-state-comment-a-new-one-only-when-a-person-must-act.md#the-budget-exception).
- **Narrows:**
  - [ADR-0074](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md)'s
    direction, the engine stops preparing input: a step goes only on a
    failing case or a held-out measure (decision 4), as its [amendment of
    2026-11-28](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#amendment-2026-11-28-step-2-stopped-the-bar-amended)
    already does. Not rewritten here;
  - [ADR-0066
    §2](0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md#2-ai-first-code-replaces-it-part-by-part-temporary)
    and principle 4, "each independent part becomes code later, to
    save tokens": that move is proven too (decision 4). Said in
    ADR-0066 §2.
- **Research:** [code or prompt,
  measured](../research/code-or-prompt-measured.md); [the code budget,
  measured](../research/code-budget-measured.md)

## Context

All numbers are on [the research
page](../research/code-or-prompt-measured.md).

- **The code grew 80% in a month**: non-test Go 66.6k → 120.0k lines,
  10-26 → 11-25. **Growth had stopped on 11-20**, five days before the
  budget: +0.2k lines a day, against +2.0k to +2.4k before.
- **Fixes cluster in the line's state files**: `internal/line/states.go`
  40 fix commits a KLOC, `internal/line/record.go` 36, against a 7 mean;
  `internal/engine/engine.go` 74 fixes, the most of any file.
- **About 80% of bug issues are mechanics**, rising (70% → 78% → 85%);
  coupling between code and prompt falls (28% → 10%). Silent stops are
  one class: error branches with no code.
- **Moving work from code to prompts won 0 of 3 measured tries**:
  reviewer, documentalist, product owner, each equal within noise at 1.6
  to 4 times the tokens ([ADR-0074's
  amendment](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#amendment-2026-11-28-step-2-stopped-the-bar-amended)).
- **Adding to a prompt worked where the cause was judgement** (the
  developer on Opus with a checklist, the product owner's bounds), every
  gain in-sample. Three shipped gains were added engine code.
- **Some Go makes judgement calls**: a kind read on 600 characters,
  scenarios named from six words, `Closes` hard-coded over a gap the
  agent said.
- **The net ≤ 0 budget showed no quality gain in four days, and signs of
  harm**: fixes packed to net 0 (9 of about 30), a fix refused on "net
  +40", logic moved to shell scripts, session pull requests at 3 times
  the hours to merge.

## Decision

**Each decision goes where it can be proven.**

### 1. Mechanics in tested engine code

- **Mechanics**: whether and when, states, labels, merge, quota,
  retries. They go in engine code, proven by conformance or the
  simulator.
- **Every mechanics fix starts as a failing case** that covers the whole
  class of the bug, its error branches included: every block calls,
  every failed read is said, never the one instance alone.
- **The hot spots first**: `internal/line/states.go`, `record.go`,
  `internal/engine/engine.go`.

### 2. Judgement in the prompt, with read tools

- **Judgement**: what the agent sees, says or decides. It goes in the
  prompt, with read tools on the repository.
- **Code decides whether and when**, never what the agent sees or says
  where a tool or the prompt can: no text heuristic in Go standing for a
  judgement.

### 3. No line-count goal

- **Size is a signal only**: it asks "should it be split?", never a
  reason to cut code.
- **No logic moves into YAML or shell** to make a count.

### 4. A move between code and prompt is proven

- **Either way, only on a failing case or a held-out measure**, its
  tokens stated: [ADR-0074's bar](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#amendment-2026-11-28-step-2-stopped-the-bar-amended),
  "not worse", applies to every move.
- **A gain measured on the cases it was written from** is an upper bound
  until held out.

### 5. Still no new setting nor marker without the maintainer

- Kept from the 2026-11-25 rule: a new setting or marker (a label or
  comment the engine reads) waits for the maintainer's yes, as
  [principle 7](../PRINCIPLES.md) asks its issue to say why.

## Consequences

- **A mechanics fix may add Go**: its size is said, never refused for
  it.
- **Fixes carry more test lines**: one case a class, error branches in.
- **The exceptions of [ADR-0075 §8](0075-urgent-work-first-and-a-merge-queue-of-our-own.md#8-the-code-budgets-exception)
  and [ADR-0076](0076-one-state-comment-a-new-one-only-when-a-person-must-act.md#the-budget-exception) are void**: their slices
  are built to this rule; their estimates stay as estimates.
- **[ADR-0074's steps](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#steps)** need no net-0 count; each still needs its
  measure.
- **What to watch, a week**: fix commits a KLOC a package, the
  maintainer's send-backs by cause, rounds a merged pull request. Not
  lines.

## Not chosen

- **Keeping net ≤ 0 until 1.0**: no quality gain seen, harm signs.
- **Prompts over code by principle**: measured, 0 of 3, at more tokens.
- **A line-count goal per package**: fixes follow size (Spearman 0.85),
  not density; a count would aim at volume, not at the hot spots.

## Amendment 2026-12-03: a change to the line's mechanics is measured before and after

From [#2530](https://github.com/JN0V/workline/issues/2530): changes to
the line's own mechanics landed with no measure named, nor a date to
read it again (the heartbeat removed, [#2438](https://github.com/JN0V/workline/pull/2438);
the tests limit, [#2514](https://github.com/JN0V/workline/pull/2514)),
so one that did not help stays, and they pile up.

- **The line's own mechanics**: the engine's routing, its tick, its
  gates and the CI templates; not a role's prompt wording.
- **Named before**: such a change's pull request names, when proposed,
  the one measure it should move, its value now and the expected
  direction. The list is closed, five: runs a day, fresh tokens per
  issue, rounds, send-backs, rate-limit failures; a pull request names
  no other.
  - It is this repository's own mechanics policy, not every
    project's: what asks it of an agent belongs to this repository's
    own prompts (its `.workline/roles/<role>/prompts/` facets, the
    developer's task and the reviewer's spec and intent lenses), never
    to workline's code nor to the prompts it ships. Those facets are
    not written yet.
  - The engine carries what an agent names: the developer's agent
    writes it in `.workline/measure`, the engine takes that file out of
    its diff and puts it under `## Measure` on the pull request's body,
    one naming none of the five said so.
  - Until the acceptance tests of #2530, which look for the five in
    every project's developer task and spec lens task, are rewritten,
    those two tasks still say it from the code.
- **Read after**: 7 days after the merge, the week of this ADR's
  "What to watch", the measure is read again from the run history and
  both values posted on its issue ([ADR-0046's
  amendment](0046-the-auditor-re-checks-every-roles-acts.md#amendment-2026-12-03-a-mechanics-change-read-again-after-a-week)).
  The window is fixed: no setting, and no pull request changes it.
- **Undone when it did not help**: the code holds no threshold. The
  auditor judges the measure against the week-to-week spread before
  the change and says why; not moved in the stated direction beyond
  it, one issue proposes to undo or replace the change, once, and a
  person decides.
- **Not built yet**: the reading after, its post, the undo issue and
  their simulator case; a mechanics pull request naming no measure is
  not told so at propose until this repository's intent lens facet
  asks it.
- **No new setting nor marker** (decision 5): the measure is a section
  of the pull request's body, the file its agent writes is read and
  taken out of its diff, as `.workline/subject` is.
