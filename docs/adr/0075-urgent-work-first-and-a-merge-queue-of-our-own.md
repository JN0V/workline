# ADR-0075: Urgent work first, and a merge queue of our own

- **Status:** proposed, until the maintainer merges it; slices 2 and 5 built.
  Built by [its slices](#slices), one issue each. [The tick's
  contract](#open-the-ticks-contract): proposed in [its
  amendment](#amendment-2026-11-29-state-and-tick-events-never-start-role-work)
- **Date:** 2026-11-27
- **Decided by:** the maintainer, on 2026-11-27, on an analysis of the
  code and of three repositories' forges (workline, DomoticsCore,
  TraceGlass); code read at `4b8383b25` on `main`
- **Builds on:** [ADR-0050] §4, [ADR-0069]; principles 10, 12, 13, 14
  ([PRINCIPLES.md](../PRINCIPLES.md))
- **Amends, once built:**
  - [ADR-0040 §(c)](0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md#c-the-order-the-value-vs-effort-grid)
    (`internal/backlog/order.go:240-244`): Urgent goes before the
    milestone (6); in the product owner's reading, an effort Low issue
    crosses a priority (2). There "quick win" is High·Low; here, any
    priority below 1 with effort Low.
  - [ADR-0059] decision 9: a full Ready stops every step; one Urgent
    passes (4). Its [2026-11-03 amendment](0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-03-the-one-waiting-longest-first-room-wakes-the-waiting),
    the one waiting longest first: priority 1 before it, in the
    reconcile and the room's listing alike (5).
  - [ADR-0042]'s [2026-10-21 amendment](0042-the-engine-merges-by-the-projects-policy.md#amendment-2026-10-21-adr-0051-no-up-to-date-no-one-at-a-time):
    "Gone: the line's order, `fork-behind`, the first in line's update";
    decision 7 brings an ordered queue back, where the forge holds a
    request behind.
  - [ADR-0067]: the base merged into every accepted request behind
    becomes into the head alone (7).
- **Refines:** [ADR-0051] cut 2: strict stays off where it is; where a
  project keeps it on, its rounds are N, not about N²/2 (7).
- **Not in conflict:**
  - [ADR-0069]: decision 3 adds a reason the tick lists a backlog run;
    the tick still decides, nothing moves from an event.
  - [ADR-0050] §4: a native queue's run is untouched, gates only; our
    queue chooses which head is updated, and that head's run is the
    line's usual one.
- **Research:** [merging.md](../research/merging.md#who-merges-elsewhere);
  Kanban's *expedite class of service*, GitHub's *merge queue*

## Context

### Priorities are read late, or not at all

- **The levels**: `workline:priority/1` to `/4`, Urgent to Low, or a
  project's [own names](../../roles/product-owner/docs/priority-and-effort.md#other-scales-read-by-name);
  a person sets them (`order` off, `roles/product-owner/role.yaml:126`).
- **Where an Urgent issue waits today**, step by step:

| Step | Reads the priority? | Where |
|---|---|---|
| A new issue, no state label | nothing wakes it: the reconcile lists every open issue, then skips those no state wakes | `internal/line/states.go:981-995` |
| A backlog run due | no: Ready below its target **and** Ready moved | `internal/line/tick.go:18-30`, `internal/line/backlog_due.go:24-68` |
| The product owner's reading order | no: answered, then changed, then new, … | `roles/product-owner/code/productowner.go:779-796` |
| A step whose next state is full | no: it waits | `internal/line/wip.go:197-238` |
| The reconcile past `reconcile-max` | no: longest waiting first | `internal/line/room.go:56-63` |
| The developer's pick | yes, after the milestone | `internal/backlog/order.go:245-265`, `roles/developer/code/developer.go:353` |
| A claim on overlapping files | yes: a lower priority holds no Urgent | `roles/developer/code/developer.go:316-331` |
| The merge (`follow`) | no: the forge's listing order | `internal/engine/merge.go:935-945` |

- **The nightly is a backlog run** (`internal/tick/tick.go:70`), at
  02:17 on workline (`.workline/config.yaml:195`); Ready holds 10 there
  (`:187`), 5 shipped.

### Strict rulesets update every pull request at once

- **`strict`**: off on workline ([ADR-0051] cut 2), on for DomoticsCore
  and TraceGlass (the maintainer, 2026-11-25). All three are a user's:
  no [GitHub merge queue](../engine/merge-policy.md#github-a-merge-queue).
- **`follow` walks every open pull request**
  (`internal/engine/merge.go:935-945`) and merges the base into each
  accepted one the forge holds behind, its checks green, in the same
  run (`internal/engine/merge.go:1446-1456` →
  `internal/engine/uptodate.go:37-81`). Only `workline/developer/`
  branches are updated (`internal/engine/uptodate.go:38`).
- **On DomoticsCore since 11-20**: 7 of 40 merged had the base merged
  in, 15 times in all, one 5 times in a day: about N²/2 CI rounds.
- **The yes survives workline's own merge of the base**: it is no push
  ([one head](../engine/merge-policy.md#the-yes-covers-one-head)).

## Decision

**Priority 1 is the line's expedite class: it is read first at every
step, and one at a time may pass a full Ready. Where the forge holds an
accepted pull request behind, the engine updates only the head of its own
queue, in priority order.**

### 1. Urgent is priority 1 only

- **Urgent**: `workline:priority/1`, or a project's value read as Urgent.
  Fixed in code: no setting. Priority 2 and below: the normal order.

### 2. The product owner reads by priority, quick wins beside

- **Woken by the tick**, its backlog run reads priority 1 first, then 2,
  3, 4, then none.
- **A quick win** may come before or beside a long issue of a higher
  priority: value over size.
  - A quick win is an issue whose effort reads as the smallest value,
    Low ([the effort scale](../../roles/product-owner/docs/priority-and-effort.md#other-scales-read-by-name)).
  - A long issue is one whose effort reads High.
  - Never before a priority-1 issue.
- **Today's groups** (answered, changed, new, …) break ties.

### 3. The tick wakes the product owner for an Urgent issue

- **A backlog run is due** when a priority-1 issue has no state label, or
  sits in `to-refine`, and no backlog run started since its priority
  label was put on. Ready full or not.

### 4. One Urgent may pass a full Ready

- **A step of a priority-1 issue into Ready starts** though Ready is
  full, when Ready holds no other priority-1 issue.
- **Other states' limits** hold as today.
- **Said** as today's wait is: a person sees the limit passed.

### 5. The reconcile starts priority 1 first

- Past `reconcile-max`, priority-1 steps go first, then the longest
  waiting, as today; the room's listing the same (`startDue`, shared).

### 6. Urgent before the milestone

- **The developer's order**: priority 1 first; then the milestone, the
  priority, the effort, the number, as today.

### 7. A merge queue of our own

- **Acts only** when the forge holds an accepted pull request behind:
  strict on, no native queue. No setting.
- **Each `follow` run**:
  1. orders the accepted pull requests by the priority of the issue each
     closes, else its own label, then by when auto-merge was turned on;
  2. takes as head the first one held by nothing else: red checks, a
     conflict, an open conversation, a person's comment unanswered;
  3. merges the base into the head alone, with today's merge
     (`internal/engine/uptodate.go`); the others are said "queued,
     position k" in the run's summary: no comment, no marker;
  4. the head stays so while its own checks run; the forge merges it;
     the push to `main` runs `follow`; the next one becomes the head.
- **A head that fails** moves on: red checks and a conflict take
  today's rounds; checks pending past 30 minutes after the head's
  update are said and skipped, not the `verdict` budget (180 s), which
  a CI of 18 minutes passes over (#2368).
- **A person's branch** is never updated, as today: passed over, said.
- **A native queue or train**: left to it. No organisation for now.

### 8. The code budget's exception

Replaced by [ADR-0077](0077-each-decision-where-it-can-be-proven.md#3-no-line-count-goal)
(2026-11-28): no line count; do not apply the rule below. Kept as it
was decided.

- **Until 1.0, a fix is net ≤ 0 lines of non-test Go** (2026-11-25).
- **Granted for decisions 1 to 7 alone**: about 80 to 120 lines in all.
- **Nothing else rides on it**: no new setting, rule code nor marker;
  any other change keeps net ≤ 0, or asks.

## Open: the tick's contract

Not decided; the maintainer settles it after 2026-11-28. [The 2026-11-29
amendment](#amendment-2026-11-29-state-and-tick-events-never-start-role-work)
proposes the GitHub part; the rest stays open.

- **Built**: `workline tick` lists what is due (`internal/tick/tick.go:64-76`),
  reads past runs on GitHub alone ([tick.md](../tick.md)).
- **Answered by the amendment, on GitHub**: the loop as the beat, its
  cron a restart only; the per-task crons dropped from the templates
  (its migration, step 6).
- **Still open**:
  - dispatch on for DomoticsCore and TraceGlass;
  - on GitLab and a person's machine, how runs are remembered and what
    beats ([ADR-0069] §5, §7, not built);
  - a check that says when the beat stopped.
- **Until then**, decision 3 runs on today's tick.

## Slices

Each buildable alone, in this order:

1. [#2325](https://github.com/JN0V/workline/issues/2325): the merge queue (7).
2. [#2322](https://github.com/JN0V/workline/issues/2322): the tick (3); built (`internal/line/tick.go`, `BacklogDue`).
3. [#2323](https://github.com/JN0V/workline/issues/2323): a full Ready and the reconcile (4, 5).
4. [#2321](https://github.com/JN0V/workline/issues/2321): the reading order (2).
5. [#2324](https://github.com/JN0V/workline/issues/2324): the developer's order (6); built (`backlog.Less`).

## Not chosen

- **A person runs the step by hand**: the person becomes the fast lane ([principle 14](../PRINCIPLES.md)).
- **React to `issues: opened`.** Against [ADR-0069]'s 2026-11-17 amendment.
- **Urgent and High expedited.** The expedite lane would not be small.
- **Strict off on DomoticsCore and TraceGlass.** Against 2026-11-25.
- **Native queues only.** An organisation or Premium; first in, first out.

## Not verified

- A real Urgent issue's wait from end to end.
- CI time per round on DomoticsCore: medians 0.7 to 4.7 min per
  workflow, the longest 17.8 min; a "25 minutes" figure is not measured.
- GitHub's `enqueuePullRequest(jump)`, GitLab's "merge immediately".
- Every line count above is an estimate.

## Amendment (2026-11-29): state and tick, events never start role work

Proposed; decided when the maintainer merges it. Read at `2ada0665b`
on `main`, then at `9b2f08e20` for the heartbeat
([#2438](https://github.com/JN0V/workline/pull/2438) merged). Runs:
the forge's last 1,000 (12 h 15, 2026-11-28 20:49Z to 11-29 09:05Z),
then 2,535 in 24 h (11-28 19:00Z to 11-29 19:10Z).

### The contract

- **An action is atomic**: it sets one item's state (a label, a
  comment, a pull request) and ends. It starts no other run.
- **The tick alone starts role work**, by reading states: level-triggered,
  like a reconcile loop. A missed beat loses nothing; the next reads
  the same state.
- **Events never start role work.** Event-driven stay what the forge
  requires, what a person waits on, and the loop's own life
  ([ADR-0069]'s 2026-11-17 list, [#2442], [#2444]):
  - the pull request checks: `test`, `propose` (in `workline`, with
    its gates and judge) and `workline bounds`, required; `workline
    warn`, advisory;
  - apply's verdict after `workline`, which sets `workline/accepted`;
  - a push to `main` (`release-please`, `workline`);
  - a person's label on a pull request;
  - the loop's own successor, and its restarts (below).
- **Urgent** ([decision 1](#1-urgent-is-priority-1-only)): first in
  the tick's list, started at the next beat. No second path.
- **Once**: a run's name is its key; going, it is not started again.
- **Backed off**: a step whose role ran and decided nothing new, its
  state not moved, waits 1, then 2, then 4 beats before its next run.
  The 4th such run is the last: 7 beats of waits, 21 min at 180 s.
  Then it is Waiting(person): Blocked on the board only, no label and
  no state moved, a comment saying which step ran 4 times and what it
  left; as [ADR-0063 §5](0063-every-open-issue-is-due-waiting-or-done.md#5-one-pure-function-decides)
  does for a spent machine-error budget.
  - **A machine error is not counted** (quota, runner, forge errors):
    it follows [ADR-0063]'s machine-error budget, and never moves an
    issue (I3).
  - **Counted per state entry and role**, as that budget; a new state
    entry or a person's act gives it back.
  - **Why**: a step that cannot move would else run every beat, as
    `develop #2342` ran 64 times in 2 h 28. "Decided nothing new" is
    read from the step log; [#2444] defines the read and tests it.
- **Alive**: any pull request check's run restarts the loop when no
  loop run is alive ([#2442]; workline's own workflows: [#2445]). A
  fork's pull request cannot: its checks get a read-only token. A
  person's `workline:` label on an issue or pull request restarts it
  too, as [ADR-0069]'s 2026-11-17 proposal said: adopted, since a dead
  loop starts no role work, so no pull request and no check ([#2446]).
  Each restart only starts the loop, which reads state. The hourly
  cron stays the last resort.
- **Liveness first**: the loop is the only driver once the heartbeat
  goes. So no repository turns dispatch on, and workline's own
  heartbeat is not removed
  ([#2440](https://github.com/JN0V/workline/pull/2440)), before or
  without [#2442]'s restart, ported to workline's own workflows by
  [#2445]. The templates lost the heartbeat with
  [#2438](https://github.com/JN0V/workline/pull/2438); with a dry-run
  loop their hourly schedule still reconciles, a net of hours, not
  minutes: the cron fires in about 12 % of its slots (below).
- **The schedule is not a beat on GitHub**: measured, this
  repository's crons fired in 1 to 12 % of their slots (the loop's
  `23 * * * *` 3 times of 24, gaps of 5 h and 9.7 h).
- **Beat on GitHub**: 180 s until the reconcile is incremental, then
  120 s on the job token; 60 s only on the App's token
  ([ADR-0069 §3](0069-one-wake-every-five-minutes-starts-what-is-due.md#3-api-cost)).

### GitLab and a person's machine

The contract holds; most of its mechanics do not exist there yet.

- **Holds**: an action sets a state; `workline tick`, run by a pipeline
  schedule or a machine's timer, lists what is due.
- **The beat is coarse**: a GitLab schedule runs at best every 5 min on
  GitLab.com, every 10 min on a self-managed default, hourly on Free
  (24 a day); [ADR-0069 §7](0069-one-wake-every-five-minutes-starts-what-is-due.md#7-gitlab).
  So "started at the next beat" means 5 min to an hour there. A
  machine's timer is the person's choice; asleep, it catches up once.
- **Open**:
  - run memory: the tick reads past runs on GitHub alone, and "once"
    and the back-off need them;
  - a person's label: no native pipeline trigger on GitLab;
  - a restart of a stopped beat, other than the schedule itself.
- **Until built**, GitLab keeps today's pipelines.

### Cost

- **A plain tick, measured**: 12 calls; 2 count against the quota when
  quiet, 7 to 12 when runs move.
- **The reconcile's list today**: 171 calls, none conditional
  ([#2378](https://github.com/JN0V/workline/issues/2378)). Each beat,
  that would not fit; hence step 5 below before 120 s. Read
  incrementally, about 3 calls per issue that moved: an estimate
  (171 calls over 62 issues), not measured.
- **Runs, measured**: 1,000 in 12 h 15 (about 1,960 a day at that
  rate); 2,535 in the 24 h to 11-29 19:10Z, a busier day. 341 of the
  1,000 did nothing (skipped).
- **Runs, projected**: about half after the migration (heartbeats,
  release and fork skips, double starts gone). Not measured.

### Code

- **[§8](#8-the-code-budgets-exception)'s line budget is replaced** by
  the maintainer's rule of 2026-11-28: each decision goes where it can
  be proven, no line goal; written in ADR-0077, pending in
  [#2405](https://github.com/JN0V/workline/pull/2405), which edits §8.
  This amendment asks no exception.

### Migration

Liveness first ([above](#the-contract)):

1. **A dead loop restarted** by any pull request check's run
   ([#2442]), on workline's own workflows too ([#2445]), and by a
   person's label ([#2446]). [#2445] is the gate before
   [#2440](https://github.com/JN0V/workline/pull/2440) merges, and
   before any dispatch is turned on.
2. **The heartbeat chain removed**, with `reconcile-due`: at
   `2ada0665b` one ran every 7 minutes, so the tick never listed the
   reconcile and its `gap: 15` was moot. Templates: built
   ([#2420](https://github.com/JN0V/workline/issues/2420),
   [#2438](https://github.com/JN0V/workline/pull/2438)); workline's
   own: [#2440](https://github.com/JN0V/workline/pull/2440).
3. **The template's hourly run reconciles**, the self-cancel block of
   [#2438](https://github.com/JN0V/workline/pull/2438) deleted:
   [#2441](https://github.com/JN0V/workline/issues/2441).
4. **The apply job's room step removed**: it runs the 171-call list
   after every applied step, on the job token. YAML only:
   [#2421](https://github.com/JN0V/workline/issues/2421).
5. **An incremental, conditional reconcile**: issues read with ETags;
   runs going read by status. Conformance cases first; the gate for
   120 s: [#2443](https://github.com/JN0V/workline/issues/2443).
6. Then the loop starts develop, round and answer itself; the apply
   `next` chain and answer's self-chain go; the templates follow; the
   back-off: [#2444].
7. **`workline release` moves off** `issues` events and
   `workflow_run`. To file.
8. **`workline fork` folds into apply**. To file.
9. **Gardening's follow stops fanning out**: a timed step that
   force-pushes up to 5 tester Drafts a run, per variant, each time
   `main` moves; each push starts 4 check workflows, on Drafts that
   cannot merge. A Draft is rebuilt only when its checks are needed,
   one variant follows: [#2463].

### Amends

- [ADR-0059 §8](0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#8-event-driven-the-night-for-upkeep),
  its [explicit chaining](0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#explicit-chaining-and-the-engines-own-writes)
  and its [2026-11-02 heartbeat](0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#amendment-2026-11-02-the-reconciler-starts-its-next-run):
  a step no longer wakes the next; the tick does.
- [ADR-0063](0063-every-open-issue-is-due-waiting-or-done.md)'s "Keep:
  events for speed and the reconciler as the net": reversed; the tick
  is the driver, events only restart it.
- [ADR-0069's 2026-11-17 amendment](0069-one-wake-every-five-minutes-starts-what-is-due.md#amendment-2026-11-17-a-beat-every-minute-no-event-moves-the-line):
  extended to every role run; its decided "every minute" superseded by
  the beat above; its proposed restart by a person's label adopted.

### Not verified

- A real Urgent issue's wait; a hop adds 90 s on average at 180 s.
- The path of 32 issue edits that made 32 wakes on 2026-11-29.
- The back-off's numbers (1, 2, 4 beats; 4 runs): chosen, not measured.

[#2442]: https://github.com/JN0V/workline/issues/2442
[#2444]: https://github.com/JN0V/workline/issues/2444
[#2445]: https://github.com/JN0V/workline/issues/2445
[#2446]: https://github.com/JN0V/workline/issues/2446
[#2463]: https://github.com/JN0V/workline/issues/2463
[ADR-0063]: 0063-every-open-issue-is-due-waiting-or-done.md
[ADR-0040]: 0040-priority-and-effort-are-the-forges-the-product-owner-estimates-them.md
[ADR-0042]: 0042-the-engine-merges-by-the-projects-policy.md
[ADR-0050]: 0050-each-act-has-its-moment-and-a-wait-budget.md
[ADR-0051]: 0051-a-check-sits-where-its-catch-is-worth-its-cost.md
[ADR-0059]: 0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md
[ADR-0067]: 0067-a-role-request-behind-main-merges-main-in.md
[ADR-0069]: 0069-one-wake-every-five-minutes-starts-what-is-due.md
