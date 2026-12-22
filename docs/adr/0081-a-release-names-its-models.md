# ADR-0081: A release names the models it runs, by exact id

- **Status:** proposed, until the maintainer accepts its pull request
- **Date:** 2026-12-22
- **Decided by:** nobody yet; asked by
  [#3239](https://github.com/JN0V/workline/issues/3239)
- **Supersedes in part:** [ADR-0004](0004-follow-model-aliases-and-measure.md)
  (Follow, Pin by exception; its Notice and Measure hold)

## Context

- **ADR-0004 let the tiers follow Claude's aliases**, so that a new
  generation came in with no update to workline. A project had no pinned
  release to rely on then.
- **A project now pins a release**
  ([ADR-0071](0071-the-line-runs-a-pinned-release-tried-on-a-copy.md)),
  judged on held-out scores earned by exact models. An update of Claude
  Code moves an alias: the pinned release would run on models it was
  never measured on, with nothing in the release or the config saying so.
- **The notice comes too late**: `model-changed` is said once the other
  model has answered.

## Decision

- **Each tier is an exact model id** in the engine (`claudeTier`), the
  one the roles were measured on.
- **A newer model comes in by a pull request** that changes the id, on a
  measure: a release's change like any other.
- **A project still chooses** through `ai:`, an id or an alias, for
  every role. No setting is added.

## Consequences

- A model that ships is not used until someone measures it and changes
  the id.
- A model the provider retires fails the call, as an unavailable agent
  does: a project on an old release upgrades, or names another in `ai:`.
- `model-changed` is left for the names that still float: an alias in
  `ai:`, `--ai` or a judge's setting, and the judges the engine picks
  itself (`judgepick.Pick`, the auditor's panel).
