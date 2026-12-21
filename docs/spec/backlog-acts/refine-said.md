---
type: reference
sources: [internal/line/issue/record/plain.go, roles/product-owner/code/acts/write.go, internal/line/issue/record/backlog.go, roles/product-owner/code/productowner.go#Pre]
status: draft
checked: 4faeb9cf3
verified: agent:claude-code
---
# What a refine says

Part of [Refining to ready](refine.md): whose the text on top is, what is not said twice, what is written readable, and an issue read and left with nothing.

- **Each thing said once** (ADR-0039, amended). The text above an
  issue's sections — its description — is read by whose it is, the
  engine telling so, never the agent (`record.RolesTop`): a role's when
  the issue holds an import's key or a finding's `opened-by`, and its
  description, spaces aside, matches the digest the state kept at
  opening (`wrote: {Description: …}`) or an import's key; opened before that digest
  was kept, a finding opened by a bot (a GitHub app, a GitLab bot)
  counts as unedited while its body is unchanged since the role last
  read it. Otherwise it is a person's.
  - **A role's text on top becomes the Need draft**: when the refine
    writes a `need` — added, filled, or rewritten to answer a comment —,
    that text leaves the top; the engine's lines there — where it comes
    from ("Opened from …", "Found by …"), its hidden markers — stay, in
    their order, and the text before is in the forge's edit history.
    A block the role folded there (`<details>` … `</details>`, a cause
    and its fix) moves whole to the end of the last builder's section
    the refine writes (the Scope), or stays on top when
    it writes none ([#841](https://github.com/JN0V/workline/issues/841)).
    Never on an outsider's issue proposed in a comment. It follows the
    refine's mode and level as the drafts do: at `cautious`, proposed.
    The issue's one line says "Rewrote: the text on top as the Need, in
    plain words."
  - **A person's text on top, with no Need section, is the Need**, a
    person's: `ready` reads it so, and the task says it. A Need draft is
    written, and read instead, only when it does not say that text again.
  - **A draft that repeats is not written** (`acts.Repeated`):
    containment, the share of its words already said above it, over
    one-word shingles, common words out. Compared: a Need draft with a
    person's text on top; an example or a bug's steps with all above
    them as the issue will read — the text on top, unless taken into the
    Need, and the Need. Never Validation, which restates the case by
    design. Past `repeated-percent-weigh-at` (90 by default, 1 to 100: a near copy), the
    draft is not written in that run, the rest of the refine kept (`repeated`, said),
    and the issue's line says "Not written: the Example, which said
    again what is above it." The issue is read again first at the next
    run, the agent told the measure (`LaterSaid`); the draft it gives
    then is written as it weighed. A person's text is only read; what a
    person said yes to — a proposal accepted with the label, a text the
    reporter agreed to — is written as they read it, measured when it
    was proposed, the top taken only if it said so.
- **What it writes is readable**, where the engine can tell
  (`acts.LinkDecisions`, `acts.MarkClosed`): a decision cited bare,
  `ADR-0038`, becomes a link to its page on the forge, when the commit
  holds it (a numbered page in a folder named `adr`, `adrs` or
  `decisions`); an issue cited that is closed is followed by "(closed)",
  once. Neither touches code — a code span, a fenced block. The task says, for each issue read, the issues it cites, open or
  closed and why (`Cites:`), and how a file of the repository is linked
  (`Links:`, the forge's file pages at `HEAD`).
- **An issue read and left with nothing that refines it** — no draft,
  no question, no sources nor closing; a kind, an order, a link or a
  title alone count for nothing — though it lacks a section is said in the
  summary (`nothing-proposed`) and on the issue, in the role's comment,
  beside what it proposes there
  ([ADR-0059](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md), decision 1):
  the sections it lacks, each act of the agent's dropped on it with why,
  and the agent's note on it (`silent` in its state), kept until the
  role acts on it. Its next read tells the agent so: refine it now, or
  ask. The line wakes it again in refine
  ([ADR-0059, amended](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-03-an-issue-left-unrefined-is-woken-again)).
  A complete issue read and left so gets the same comment when the
  agent's note names it, or the run read it alone: the note as
  written, its lines after the first indented to stay in its bullet,
  cut only past 6000 characters; the line's own one-line word on it
  folds them.
  The task lists the repository's
  folders for an issue that names no file: the agent names its sources
  from them, no line quoted. A `sources` naming only code the run did
  not give — no path in or holding one its state, title or body names
  (`unshown`) — needs no line quoted either
  ([#980](https://github.com/JN0V/workline/issues/980)). One mixing code
  given and not given, no line quoted, names the code not given and
  keeps the sources its state names; code given new to it is left out,
  said (`sources-unquoted`, info)
  ([#1151](https://github.com/JN0V/workline/issues/1151)).
