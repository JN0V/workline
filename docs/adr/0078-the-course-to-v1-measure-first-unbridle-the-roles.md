# ADR-0078: The course to V1 — measure first, unbridle the roles, the line off workline

- **Status:** accepted by the maintainer, who merged it on 2026-12-04;
  ended on 2026-12-29 by the V1 decision, 1.0.0 ([the end of the
  course](#the-end-of-the-course))
- **Date:** 2026-12-04
- **Decided by:** the maintainer, on 2026-12-04 (about 12:00 UTC), on ten
  analyses made apart, in order, and a plan written from them; the plan
  accepted as written, its 14 open decisions taken as recommended, its
  calendar compressed by the maintainer. Code read at `147bf70ee`
  (v0.103.0) on `main`
- **Amended:** 2026-12-06, [three runs to measure, six to
  decide](#amendment-2026-12-06-three-runs-to-measure-six-to-decide);
  2026-12-07, [G1 passes on the scorer's known
  error](#amendment-2026-12-07-g1-passes-on-the-scorers-known-error);
  2026-12-09, [G2 failed; release now; structure
  now](#amendment-2026-12-09-g2-failed-release-now-structure-now);
  2026-12-11, [G2 drops "the product owner
  unbridled"](#amendment-2026-12-11-g2-drops-the-product-owner-unbridled);
  2026-12-12, [structure first, then the chain simulated, then the
  rules role by
  role](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role);
  2026-12-12, [no line target; nothing kept that serves
  nothing](#amendment-2026-12-12-no-line-target-nothing-kept-that-serves-nothing);
  2026-12-13, [step 2 decided, shorter gates, V1 on 12-18 at the
  earliest](#amendment-2026-12-13-step-2-decided-shorter-gates-v1-on-12-18-at-the-earliest);
  2026-12-14, [the tester on Opus, under the
  bar](#amendment-2026-12-14-the-tester-on-opus-under-the-bar);
  2026-12-17, [the inventory lists judgements and questions
  only](#amendment-2026-12-17-the-inventory-lists-judgements-and-questions-only);
  2026-12-21, [the product owner on
  Opus](#amendment-2026-12-21-the-product-owner-on-opus)
  ([#3230](https://github.com/JN0V/workline/pull/3230));
  2026-12-22, [watch the release candidate before
  1.0](#amendment-2026-12-22-watch-the-release-candidate-before-10)
  ([#3237](https://github.com/JN0V/workline/pull/3237));
  2026-12-22, [the watch counts real
  repositories](#amendment-2026-12-22-the-watch-counts-real-repositories)
  ([#3247](https://github.com/JN0V/workline/pull/3247));
  2026-12-23, [count answers, not
  days](#amendment-2026-12-23-count-answers-not-days)
  ([#3271](https://github.com/JN0V/workline/pull/3271));
  2026-12-23, [chains carry over to a narrow
  candidate](#amendment-2026-12-23-chains-carry-over-to-a-narrow-candidate)
  ([#3276](https://github.com/JN0V/workline/pull/3276));
  2026-12-26, [a block that is written is
  noted](#amendment-2026-12-26-a-block-that-is-written-is-noted)
  ([#3314](https://github.com/JN0V/workline/pull/3314));
  2026-12-27, [a stop that is said is
  noted](#amendment-2026-12-27-a-stop-that-is-said-is-noted)
  ([#3317](https://github.com/JN0V/workline/pull/3317))
- **Amends, until the V1 decision:**
  [ADR-0068 §5](0068-the-line-steps-back-on-its-own-drift.md#5-the-persons-assistant-goes-through-the-line):
  a body of work on workline is built by sessions as contributor pull
  requests, not by the line ([§6](#6-the-line-stops-working-on-workline-until-v1)).
  Nothing else in [ADR-0068](0068-the-line-steps-back-on-its-own-drift.md) changes.
- **Reopens:** the direction of
  [ADR-0074](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md),
  stopped by [its amendment of
  2026-11-28](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md#amendment-2026-11-28-step-2-stopped-the-bar-amended):
  roles read the repository, on the held-out bar of
  [§1](#1-measure-first-on-held-out-cases)
- **Keeps:** [ADR-0077](0077-each-decision-where-it-can-be-proven.md)
  (mechanics in tested code, judgement in the prompt, a move proven
  held-out); [ADR-0068 §6 and
  §7](0068-the-line-steps-back-on-its-own-drift.md#6-nobody-bypasses-on-main)
  (nobody bypasses `main`; a person's yes is assisted, never delegated)
- **Research:** [the course to V1, ten
  analyses](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12.md); [the gates and the
  dated plan of 12-13](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-v1-gates-2026-12/README.md)

## Context

All numbers are on [the research page](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12.md)
and its ten pages.

- **The four V1 roles score 6, 6, 6, 5** (product owner, tester,
  developer, reviewer) on 12-04, unmoved since 12-02
  ([the scores](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/09-scores-2026-12-04.md)).
  None is near the 8 of 10 that
  [ADR-0052](0052-v1-0-when-the-core-roles-are-out-of-beta.md) asks.
- **The model's own judgement is a minority cause**
  ([the diagnosis](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/10-why-roles-judge-badly.md)):
  - **The engine cuts what a role sees**: the reviewer's lenses and the
    product owner run with no tools; a spec review got 343 of 8,706
    lines of the files it named.
  - **The engine speaks in a role's place**: about 100 to 150 fixed
    sentences state a judgement; "drafted nothing" was wrong on 7 of 16
    issues, "Sent to the product owner" on 4 of 4.
  - **Issues ask what CI cannot do**, and rounds loop on it.
  - **One Opus reader with read tools** (`free2`) scored 25.0 of 34
    against production's 17.3 (p = 0.012), at fewer tokens, in-sample.
- **Why V1 is slow:**
  1. **No instrument**: scores are chat readings, in-sample; no fix
     since 11-27 is proven on cases it was not written from.
  2. **The line builds itself**: 24 releases in 14 days, so no two days
     measure the same line; about 80% of bug issues are its own
     mechanics.
  3. **Failures sit on seams between roles** that no test covers; the
     simulator runs 3 roles, no merge, no person.
  4. **The maintainer's label is the only exit**; nothing merges at
     night.
  5. **Scope grows** in every session.
- **What holds**, all analyses agree: the guards (committer, gates,
  propose/apply, red-first, bounds, conformance, a `main` nobody
  bypasses), the tick, the thin merge queue, and 1.0 as a guarded line
  for one maintainer. Forge scheduling and "shrink the orchestration"
  were measured and failed
  ([the critique](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/02-adversarial-critique.md)).

## Decision

**Measure first; then let each role judge on what it reads, the engine
stating facts; test the seams; move the structure; delete what serves
nothing. Until V1, sessions build workline, not the line.**

### 1. Measure first, on held-out cases

- **A held-out set** in `tests/evaluation/heldout/<role>/`: one case per
  maintainer send-back or correction (the commit, the role's real
  input, the maintainer's points scored by meaning). It reuses the
  replay harness, the meaning scorer and `eval-replay.yml`; a script
  builds a case from a pull request number.
- **Sealed**: past send-backs since 11-20 split by a fixed seed, half
  to tune, half held out; every send-back after 12-05 is held out. A
  check refuses a pull request that changes a prompt or role code and a
  held-out case together. A case a merged fix cites moves to the tune
  set, by script. Kept in the repository; a private repository only if
  a leak is seen.
- **A send-back counter**, per role and per day
  ([#2679](https://github.com/JN0V/workline/issues/2679)): items the
  maintainer judged, sent back, accepted, blocked after a person's
  answer, objection answers that landed, `Part of` share.
- **What "8 of 10" means**: held-out replay at 80% of points or more
  ([a mean over cases](#amendment-2026-12-07-80-of-points-is-a-mean-over-cases))
  over 6 runs at production settings, **and** the role's live rate of
  the [measures](#measures), both. Measuring and comparing takes 3
  runs ([amendment 2026-12-06](#amendment-2026-12-06-three-runs-to-measure-six-to-decide)).
- **No role change merges before the instrument's gate** (G1).

### 2. Unbridle the roles; the engine states facts only

- **Every role call reads the repository, read-only**: a checkout at
  the commit judged, with Read, Glob and Grep; no write, no shell, no
  network, no forge token. One read tree, made by the runner, replaces
  the three copies.
- **The engine supplies only what it alone knows**: the change, the
  issue, the comments with the latest person's one marked, the bounds.
- **The engine never states a judgement in a role's name.** A
  person-visible sentence is a mechanical fact, or a question put to
  the role. First the five that block or route: "drafted nothing",
  "lacks Need", "Sent to the product owner", "a dispute", `Part of`
  read by a regexp. An inventory test lists each person-visible
  judgement and question template; the judgement count only goes down.
- **One role at a time, each arm against the baseline**: reviewer
  (`free2` against lenses plus verifier), product owner (one issue a
  call; refused, see
  [the amendment of 2026-12-11](#amendment-2026-12-11-g2-drops-the-product-owner-unbridled)),
  tester (its objection answer reads; its second reader
  measured on the model it ships on), developer (asks it
  cannot do go to who can,
  [#2573](https://github.com/JN0V/workline/issues/2573); `Closes` or
  `Part of` from a field its agent fills; sandbox stubs never
  committed).
- **The bar**: held-out score not worse beyond the spread, clean
  changes no worse, fresh tokens at most 2 times. Then merge and delete
  what it replaces. At equal held-out score, the simpler structure
  wins, up to 2 times the fresh tokens; saving tokens alone is no
  longer a reason to write code.
- **Issues written by assistants**: their Verification holds only what
  CI can run.

### 3. Seam tests and a wider simulator, before any move

- **`tests/seams/`**, red first, then fixed:
  1. the merge hold against a round due
     ([#2669](https://github.com/JN0V/workline/issues/2669),
     [#2670](https://github.com/JN0V/workline/issues/2670));
  2. a role's block reaching the developer's round
     ([#2696](https://github.com/JN0V/workline/issues/2696));
  3. one Ready count ([#2708](https://github.com/JN0V/workline/issues/2708));
  4. `main` merged into a red request once
     ([#2697](https://github.com/JN0V/workline/issues/2697));
  5. every open issue due, waiting on someone named, or done
     ([#2707](https://github.com/JN0V/workline/issues/2707));
  6. each mark written is read back by its readers;
  7. the tester's real output taken by the developer;
  8. one forge suite on the fake and on GitHub and GitLab recordings.
- **A wider simulator**: the merge-request event and `follow`, the
  reviewer, a scripted person (label, comment), several issues, the
  December incidents as traces. Nightly seeds green again: each failing
  property fixed or deleted with its reason.

### 4. Structure v2, as move-only steps

- **The tree** ([structure
  v2](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/08-structure-v2-and-tests.md#4-structure-v2-six-units-not-ten)):
  `base`, `forge`, `checks`, `runner`, `line/{states,issue,request,landing}`,
  `machine`, `roles/*`; imports go down only, enforced by a layer table
  in `tests/imports_check_test.go`.
- **Each move is one pull request** with renames only (`git diff -M
  --stat`), the whole suite green, conformance pending unchanged, the
  simulator the same tick twice. A move that turns a test red is
  reverted alone.
- **All moves before 1.0**: `main.go` split per command, shared words
  into `base`, `engine` and `backlog` split along the tree. One
  behaviour cut, last and droppable: `stepOf` into gather and a pure
  `decide(facts)`.

### 5. No dead code: delete on measurement

- **Unreachable code fails CI** (`deadcode`); an unused feature is
  deleted, or deprecated with a date and the measure that decides.
- **Now**: the unreachable functions `deadcode` lists (test hooks
  kept); `schedule-probe.yml`, its measure kept in
  [ADR-0075](0075-urgent-work-first-and-a-merge-queue-of-our-own.md).
- **On the measure of §2**: `internal/kit/codepick` and the
  `ReadsFiles` branches once the roles read; the reviewer's lenses,
  lens judge and input code if `free2` is level; the product owner's
  picking in `Pre` and the kind read on 600 characters; the settings
  that only cut inputs (`code-lines-max`, `parts-max`,
  `parts-max-per-run`, `issues-max`).
- **Off now, decided at V1**: the inspector (deleted at V1 unless the
  maintainer names a use), the auditor's sample, `internal/wake`. The
  documentalist leaves the merge-request route; its pre-push list,
  with no agent, stays.
- **Kept, for measured reasons**: the tick, the own merge queue,
  propose/apply, red-first, the GitLab adapter.

### 6. The line stops working on workline until V1

- **Amended 2026-12-13**: sessions' contributor pull requests merge by
  the policy once the reviewer judged their head ready; the label stays
  for guarded files and releases
  ([ADR-0079](0079-a-contributors-pull-request-merges-on-an-independent-review.md)).
- **Amends [ADR-0068
  §5](0068-the-line-steps-back-on-its-own-drift.md#5-the-persons-assistant-goes-through-the-line)
  until the V1 decision**: a body of work on workline (a series of
  changes, a session on its own, a fleet of subagents) is built by
  sessions as **contributor pull requests**, workline's local roles on
  their commits; the maintainer accepts each with their label, on an
  independent analysis. Sessions do not write issues for the line to
  build in that period.
- **Nothing else in "never around the line" changes**: no `--admin`,
  no ruleset edited, no push to `main`, no auto-merge turned on, no
  label but the maintainer's own, as [ADR-0068 §6](0068-the-line-steps-back-on-its-own-drift.md#6-nobody-bypasses-on-main)
  and [§7](0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated) say.
- **The line on workline, by configuration only**: the loop's dispatch
  off; the `issue` and `schedule` routes empty; the `merge-request`
  route reduced to the committer, `gate:lint`, the tester's checks and
  the reviewer warn-only. The change is tried on one session pull
  request first.
  - **One exception**, decided by the maintainer on 2026-12-06: the
    tick still starts the simulator's nightly seeds, agent-free, while
    the loop's dispatch is off on workline.
    - **The other timed jobs off until V1**: the nightly, the Sunday
      docs, merge's hourly run and the weekly sample are `off` in
      workline's `routing.timed`. The pinned release lists one heavy
      timed job a beat, the nightly first, so the seeds waited behind
      jobs the dry loop never started. No release for it: none before
      the roles are fixed. They come back with the line.
- **A pull request that cites no step of this plan and no held-out
  miss is closed**: scope does not grow.
- **The line pull requests open on 12-04**: those reviewed under
  v0.103.0 judged once as the baseline (accept, or send back with one
  reason); the others, Drafts included, closed with one sentence.

### 7. One release a day; DomoticsCore pinned and labelled daily

- **One release a day at most**; DomoticsCore's pin follows it each day.
- **One label pass a day**, before 22h, on DomoticsCore and on the
  session pull requests, each item on an independent analysis
  ([ADR-0068 §7](0068-the-line-steps-back-on-its-own-drift.md#7-a-persons-yes-is-assisted-never-delegated)).
- DomoticsCore is the live proof; its line carries its open issues to
  merge.

### 8. Replay on workline's own past problems

- **The held-out set comes from workline's own send-backs and
  corrections**, and each DomoticsCore judgement; no tokens on
  replaying an outside project's issues.

### 9. Skills after V1

- **One issue, built after V1**: role prompts packaged as skills,
  activated by the engine (two frontmatter lines per instruction,
  lenses as references), never native activation for a role that must
  run; its gate, held-out score unchanged
  ([ADR-0072](0072-skills-are-optional-know-how-the-engine-loads-what-must-run.md)
  stands).

### 10. Forgejo removed

- **The Forgejo sample** (`defaults/ci/forgejo/`, its tests,
  `docs/ci-forgejo.md`) is deleted: tried on a mock only, it cost 7
  fixes since 11-20.
- **The `cmd:` forge** (`internal/forge/command.go`) goes in phase 4;
  its conformance cases move to the fake forge or go.

### 11. The `cmd:` agent kept as a seam and a test hook

- **Kept**: the conformance suite's scripted agents run through it,
  and it is the only seam to another model.
- **Its "cannot read" fallback is removed**: it runs in the read tree
  and reads for itself; the docs say it is unmeasured.
- **Feature or test-only is decided after V1**, on one held-out pass
  with an agent other than Claude.

### 12. The principles, for this period

- **Kept as written**: 1, 2, 6, 12, 13, 15; the person accepts with a
  label; roles stay independent.
- **3 reversed**: each role may read the whole repository, read-only;
  the engine supplies only what it alone knows.
- **4 reworded**: saving tokens is no reason to write code
  ([§2](#2-unbridle-the-roles-the-engine-states-facts-only)).
- **5 for checks only**: no role has to work with agent `none`; this
  relaxation of
  [ADR-0066](0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md)
  is permanent.
- **7 completed**: a judgement fix counts only when it moves a held-out
  measure.
- **10 narrowed for V1**: measured on GitHub and local; GitLab kept by
  adapter tests and one tried chain, its scheduled beat after V1.
- **14 paused on workline** until V1.
- **New**: no dead code; one release a day at most; a step that adds a
  state, a marker, a setting or a rule code is refused during this
  plan. One exception, decided by the maintainer on 2026-12-13: the
  value `contributor` of `merge.alone`
  ([ADR-0079](0079-a-contributors-pull-request-merges-on-an-independent-review.md)).

## Phases

Two lanes run side by side: lane A (measure and roles: phases 1, 2,
5), lane B (tests and structure: phases 3, 4). Every unit is one
contributor pull request. The calendar is the maintainer's compressed
one, re-gated as work goes.

| Phase | By | Gate |
|---|---|---|
| 0. Freeze and decide | 12-04 | G0 |
| 1. The instrument | 12-06 | G1 |
| 2. Unbridle the roles | 12-11 | G2 |
| 3. Seams and the chain | 12-11 | G3 |
| 4. Structure v2 and deletions | 12-13 | G4 |
| 5. Proof and the V1 decision | 12-18 | V1 |

### Phase 0: freeze and decide

- **Steps**: this record; the line off workline
  ([§6](#6-the-line-stops-working-on-workline-until-v1)); the daily
  cadence and `schedule-probe.yml` deleted; the baseline pass; the
  skills issue ([§9](#9-skills-after-v1)).
- **G0**: this record merged; no line-authored pull request opened on
  workline in 24 h; at least 10 maintainer judgements recorded under
  v0.103.0.
- **If it fails**: fewer than 10 judged, phase 1 starts anyway on past
  send-backs, the baseline saying "n under 10". This record refused:
  sessions fall back to one explicit act at a time, every duration
  doubles, said at once.

### Phase 1: the instrument

- **Steps**: the held-out set, its sealing, the counter, a baseline run
  of the four roles on it, 3 runs each, rows marked `heldout`
  ([§1](#1-measure-first-on-held-out-cases)). The harvest script is
  tried on three known send-backs
  ([#2685](https://github.com/JN0V/workline/issues/2685),
  [#2690](https://github.com/JN0V/workline/issues/2690),
  [#2366](https://github.com/JN0V/workline/issues/2366)); the scorer
  checked by hand on 20 points.
- **G1**: at least 15 held-out cases for the reviewer, the product
  owner and the tester, 8 for the developer; run-to-run spread under 1
  point of 10, over 3 runs; scorer and hand agree on 18 of 20 or more.
- **If it fails**: too few cases, take send-backs back to 11-10 and add
  each DomoticsCore judgement, never fewer runs; spread too wide, 10
  runs; scorer under 18 of 20, rewrite the points, not the roles.
- **Hard rule**: no role change merges before G1; phase 2's branches
  are written meanwhile and wait.

### Phase 2: unbridle the roles, silence the engine

- **Steps**: [§2](#2-unbridle-the-roles-the-engine-states-facts-only),
  one role at a time, then the pickers deleted
  ([§5](#5-no-dead-code-delete-on-measurement)). Conformance cases
  rewritten with each step: a pull request lists the cases it deletes
  and why; `pending.txt` never grows. One real run each on a clone of
  the trial copy.
- **Per role**: at the bar, merge and delete. Worse: the current path
  and its picker stay, one variant is tried (a stronger model), then
  stop and write it here.
- **G2**: every role at 7 of 10 or more held out; the reviewer and the
  product owner unbridled; the five sentences gone; 0 "blocked after a
  person's answer" on DomoticsCore for 5 days. "The product owner
  unbridled" is dropped by
  [the amendment of 2026-12-11](#amendment-2026-12-11-g2-drops-the-product-owner-unbridled).
- **If it fails**: a role under 7, V1 on time is not credible for it,
  said that day; lane A goes whole to that role's largest held-out miss
  class, and phase 4 is cut to its first three steps. No role at 7:
  phase 4 stops, and the maintainer is asked one question: model,
  structure or bar.

### Phase 3: seams and the chain

- **Steps**: [§3](#3-seam-tests-and-a-wider-simulator-before-any-move).
- **G3**: the 8 seam tests green in under 60 s; the simulator carries
  one issue through four roles to a merge on a scripted label, 100
  seeds per pull request; 1,000 nightly seeds green 3 nights running;
  the simulator's pending list at 5 or fewer (14 today).
- **If it fails**: the simulator late, keep the merge request,
  `follow` and the person; the quota and several issues go after V1.
  Seam tests are never cut: phase 4 does not start without seams 1 to
  6.

### Phase 4: structure v2 and deletions

- **Steps**: [§4](#4-structure-v2-as-move-only-steps) in order: the
  layer table with today's six wrong-way imports pending; `main.go`
  split; `base`; `engine` split; `backlog` split (a half-day spike
  first; `internal/sample` to `roles/auditor/code`); the rest
  regrouped by layer; the deletions of §5 and
  `deadcode` in CI; `stepOf` last.
- **G4**: 0 wrong-way import; each unit's tests pass alone in under
  60 s; the top-level directories are the blocks; `deadcode` reports
  nothing outside `tests/deadcode-kept.tsv`. No line count: dropped by
  [the second amendment of 2026-12-12](#amendment-2026-12-12-no-line-target-nothing-kept-that-serves-nothing).
- **If it fails**: a move turns a test red, revert that pull request
  and go on. Not done on time: the moves finish before V1 (structure is
  final at 1.0), `stepOf` goes after; the V1 date moves by the days
  missing, said.

### Phase 5: proof and the V1 decision

- **Steps**: the whole held-out set, 3 runs, on each daily release,
  scores in the drift issue; 6 runs for the V1 decision itself; DomoticsCore carried to merge, pinned and
  labelled daily, 15 or more chains judged by the maintainer as the
  target; once, the chain on a GitLab project and on a local forge,
  told under `## Tried`.
- **The V1 decision**: four roles at 8 of 10 by §1's definition, and
  the guards intact (bypass list empty, conformance pending 1 or fewer,
  simulator green). Then the line returns on workline, §6 ends, 1.0 is
  released.
- **If it fails**: roles at 8 are frozen, no prompt change; all work
  goes to the lowest role's largest held-out miss class; re-gated each
  Wednesday. Two failed re-gates on one role: the maintainer chooses
  another model for it, another structure, or a 1.0 that prints its
  measured scores. Scope never grows.

### How the plan is updated

- **Each gate's result** is one dated line in the [gate
  log](#gate-log) below (measure, value, pass or fail), by pull
  request. A failed gate applies its own "if it fails" rule the same
  day.
- **Any other change of plan** is an amendment to this record,
  accepted by the maintainer.

## Measures

| Measure | Target |
|---|---|
| Held-out replay score, per role, 3 runs (6 for V1) | 7 of 10 at G2; 8 at V1 |
| Maintainer send-back rate, per role | developer 2 of 10 or fewer (9 of 18 on 12-04) |
| Reviewer recall on send-backs | 7 of 10 blocked (0 of 9 on 12-04) |
| Blocks after a person's answer | 0 for 7 days (3 in 43 h on 12-04) |
| Objection answers that land | 80% (8 of 24 on 12-04) |
| `Part of` share of developer pull requests | under 30% (67% on 12-04) |
| Fresh tokens per merged issue, median | no more than 2 times 317k (bug), 696k (enhancement) |
| Green to label, median | under 24 h |
| DomoticsCore line merges | 10 or more a week |
| Judgement sentences left | only down; the five gone at G2 |
| Seam tests green | 8 at G3 |
| Wrong-way imports; `deadcode` findings | 0, and none outside `tests/deadcode-kept.tsv`, at G4 |
| Inventory rules marked delete still in the code | 0 after each role's rework (step 3); no line count ([amendment](#amendment-2026-12-12-no-line-target-nothing-kept-that-serves-nothing)) |
| Releases a day | 1 or fewer |

## The decisions taken

The plan's 14 open decisions, taken as recommended:

1. **"8 of 10"**: held-out replay at 80% or more over 6 runs, and the
   role's live rate, both; 3 runs to measure and compare
   ([amendment 2026-12-06](#amendment-2026-12-06-three-runs-to-measure-six-to-decide)).
2. **This record amends [ADR-0068 §5](0068-the-line-steps-back-on-its-own-drift.md#5-the-persons-assistant-goes-through-the-line)**
   until the V1 decision.
3. **The line's open pull requests on workline**: those under v0.103.0
   judged as the baseline, the rest closed.
4. **The `cmd:` agent**: kept as a test hook and a seam, its
   cannot-read fallback dropped, marked unmeasured; decided after V1.
5. **Forgejo and the `cmd:` forge**: both deleted.
6. **The documentalist and the inspector off the merge-request route**
   for the period; the inspector deleted at V1.
7. **Held-out cases sealed** in the repository with a check; a private
   repository only if a leak is seen.
8. **The reviewer's structure**: `free2` adopted and the lenses deleted
   if level held out.
9. **GitLab in V1**: adapter tests and one tried chain; the scheduled
   beat after V1.
10. **The token rule**: simpler wins up to 2 times the fresh tokens at
    equal score.
11. **The line back on workline** only after the V1 decision.
12. **The date**: the compressed calendar above, weekly re-gates after
    it, scope fixed.
13. **The auditor and wake**: off now; deleted or kept at V1.
14. **Structure before V1**: all moves before; behaviour cuts after,
    `stepOf` excepted if on time.

## Consequences

- **The maintainer's label is the limit**, more so over the holidays.
  Sign: green to label over 24 h, or more than 10 pull requests
  waiting; then sessions stop opening new ones and prepare the
  independent analyses.
- **Gains in-sample do not count**: only held out. A case cited by a
  fix leaves the set; its size is printed weekly.
- **Unbridled roles may cost more or read hostile text**: the guards
  are unchanged (no write, no shell, no token, proposals checked); past
  2 times the fresh tokens is a sign.
- **Rewritten conformance cases may hide a regression**: each deletion
  states its reason; `pending.txt` never grows.
- **DomoticsCore is one author and 29 issues**: under 15 chains judged
  near the end, the decision rests on replay, and says so.
- **The same model writes and reviews** (both Opus): unmeasured; one
  arm of the reviewer's step measures it.
- **Moves collide with role work**: the lanes touch different files
  until phase 3 ends; after that, a move merges the day it opens.
- **4 roles at 8 by the V1 date is not promised; knowing is.**
- **[AGENTS.md](../../AGENTS.md) says §6** in this record's pull
  request, under "Through the line, never around".
- **Follow-up**: [PRINCIPLES.md](../PRINCIPLES.md) is brought in line
  with §12 by its own pull request.

## Not chosen

- **A rebuild on skills and prompts**: code-to-prompt moves won 0 of 3
  at 1.6 to 4 times the tokens, and it would lose the guards
  ([the judgement](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/01-independent-judgement.md),
  [the critique](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/02-adversarial-critique.md)).
- **The forge's scheduling in place of the tick**: crons fired in 1 to
  12% of slots
  ([ADR-0075](0075-urgent-work-first-and-a-merge-queue-of-our-own.md)).
- **Freeze then shrink the orchestration**: tried and failed on
  measurement; the mechanics stay in tested code
  ([ADR-0077](0077-each-decision-where-it-can-be-proven.md)).
- **A borrowed runtime** (gh-aw, Copilot's agent, Claude Ship): each
  GitHub-only or one model only
  ([the synthesis](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/04-synthesis-under-constraints.md)).
- **A replay on an outside project** (an Unciv fork): tokens better
  spent on workline's own past problems.
- **A full re-cut before the measure**: it moves no role score; the
  moves come after the seam tests, as renames only.
- **The product owner reading the repository** (one issue a call):
  0.92 under its baseline at 2.2 times the tokens; the draft
  [#2759](https://github.com/JN0V/workline/pull/2759) closed on
  2026-12-11 ([measures](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/phase2-measures-2026-12.md),
  [re-read](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md)).
- **An adversarial reviewer as the reader** (the BMAD-style reader):
  4.31 held out, under the soft reader's 6.27, at 1.54 times the strict
  reader's fresh tokens; the draft
  [#2795](https://github.com/JN0V/workline/pull/2795) closed on
  2026-12-11 ([measures](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/phase2-measures-2026-12.md)).

## Amendment 2026-12-06: three runs to measure, six to decide

Decided by the maintainer on 2026-12-06.

- **3 runs** for every held-out replay that measures or compares: the
  phase 1 baseline, phase 2's arms, the gates G1 and G2, the daily
  scores of phase 5.
- **6 runs** only for the V1 decision: a role's "8 of 10"
  ([§1](#1-measure-first-on-held-out-cases)) stays as written.
- **Why, measured**: over 6 runs on 12-05 and 12-06, the run-to-run
  spread (standard deviation of the per-run scores) was 0.30 of 10 for
  the reviewer and 0.47 for the product owner.
- **What 3 runs give**: the mean known to about ±0.3 of 10, enough to
  tell apart differences of a point or more.
- **Why it matters**: a developer pass takes about 5 h on a shared
  machine, and every phase measures again.
- **If the spread grows**: G1's rule holds (spread too wide, 10 runs).

## Amendment 2026-12-07: "80% of points" is a mean over cases

Decided by the maintainer on 2026-12-07: "80% of points" reads as a
per-case mean. Each case weighs 1 and its points share it equally; a
run scores the mean of (points got / points of the case) × 10 over its
scored cases, a role the mean of its runs
([the score](../spec/conformance/heldout-score.md#the-score)).

## Amendment 2026-12-07: G1 passes on the scorer's known error

Decided by the maintainer on 2026-12-07, after G1's last draw
([its rule](../spec/conformance/heldout-scorer.md#the-last-draw-the-owner-2026-12-07)).

- **The fail, as it is**: the scorer agreed with the hand on 16 of 20
  points of the last draw; the gate asked 18.
- **The scorer's known error**:
  - 49 of 60 pooled over three draws (16, 17 and 16 of 20; the first
    with the old scorer).
  - 26 of 26 on the points neither blind reader flagged, a flag of
    any degree counted: borderline, mild or slight (draws 2 and 3: 12
    and 14). Counting only the points flagged borderline, 30 of 30 (15
    and 15); the 29 first written here counted "mild" and not "slight".
  - On the last draw's 6 borderline points, the judge agreed with the
    owner on 2; 3 of its 4 misses were stricter than the owner.
- **The gate, amended**: the scorer counts as checked on the points no
  blind reader flags. G1 passes on its other criteria:
  - cases: developer 9, product owner 15, reviewer 17, tester 16 scored;
  - spread (per-case score, sample standard deviation): developer 4.29
    (0.50, 3 runs), tester 5.94 (0.77, 3), reviewer 4.44 (0.74, 10),
    product owner 3.95 (0.62, 7; its 3 earlier runs could not be
    re-judged).
- **The owner's six rulings** on the borderline points are written into
  the points. Baselines and arms are re-judged on the same points before
  any comparison.
- **Each held-out score** is reported with its known error, about ±1
  point of 10.
- **A decision on less than 1 point** (an arm against its baseline, or
  the 7 at G2): the points where the two differ are read blind by hand,
  the borderline ones ruled by the owner, before deciding.
- **The owner's guidance of the day**: rules and points are flexible
  first, restricted only when sure. Role rules are too strict as they
  stand ("castrating").

## Amendment 2026-12-09: G2 failed; release now; structure now

Decided by the maintainer on 2026-12-09, on [the course
re-read](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md).

- **Release now**: 0.104.0 is released and DomoticsCore goes back on
  the line, pinned to it, with a daily label pass
  ([§7](#7-one-release-a-day-domoticscore-pinned-and-labelled-daily)).
  This reverses the 12-06 hold of
  [§6](#6-the-line-stops-working-on-workline-until-v1): "none before
  the roles are fixed".
  - **Why**, in [the re-read's
    reasoning](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md#conclusions):
    the live half has the longest lead time, and only the real line
    gives fresh held-out cases.
- **Phase 4 starts now, whole**, in parallel with lane A, instead of
  being cut to its first three steps by [phase
  2](#phase-2-unbridle-the-roles-silence-the-engine)'s "if it fails"
  rule.
  - **Why**: some coded rules are wrong, in the maintainer's view; the
    moves give a clear per-role inventory of the rules, to find the
    false good ideas that caused blocks.
  - **What gates the first moves**: seam tests 1 to 6, which exist on
    `main`. Seams 7 and 8 and green nightly seeds no longer do.
  - **Each move** stays move-only, and is reverted alone if it turns a
    test red.
- **G2 is re-gated** sooner than 12-16, when the maintainer calls it.
- **V1 on 12-18 is not credible**, said today.

## Amendment 2026-12-11: G2 drops "the product owner unbridled"

Decided by the maintainer on 2026-12-11.

- **G2 no longer asks for the product owner unbridled.** The other
  conditions stand; the product owner still needs 7 of 10 held out.
- **Why**: the measure refused §2's product owner arm, the one that
  reads the repository ([#2759](https://github.com/JN0V/workline/pull/2759),
  see "Not chosen"). The product owner's other tries
  ([#2791](https://github.com/JN0V/workline/pull/2791),
  [#2804](https://github.com/JN0V/workline/pull/2804),
  [#2827](https://github.com/JN0V/workline/pull/2827)) are merged, but
  none is that arm. As
  [the 12-09 re-read](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md)
  proposed.
- **§2** keeps its text as the plan of 12-04: for the product owner,
  "every role call reads the repository" is not chosen.

## Amendment 2026-12-12: structure first, then the chain simulated, then the rules role by role

Decided by the maintainer on 2026-12-12.

- **The rest of the course, in four steps, in order:**
  1. **The moves.** **Done, 12-11 to 12-13** ([the amendment of
     2026-12-13](#step-1-is-done)). Structure v2's steps left in [the move
     plan](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/moves.md#the-moves-in-order):
     M5, M6c, M7a, M7b, M8, and the M9 deletions ready by then. M6b is
     open as [#2875](https://github.com/JN0V/workline/pull/2875).
     - Done locally, one commit per step. Each move is proven
       move-only as [the plan's
       proof](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/moves.md#the-proof-of-a-move-for-every-pull-request-below)
       says, on its commit; each deletion on its measure.
     - Sent as one or two pull requests.
     - M6d and M7c (the contract between the runner and the product
       owner's acts) come after the pure moves. A real change, checked
       by its conformance cases.
     - M10 (the `stepOf` split) is optional.
  2. **The chain simulated.** Tests run the roles through the real
     engine, the agents replaced by scripted answers.
     - First pairs of roles, then larger groups, then the whole chain.
     - Nominal answers first. Then a few imperfect answers taken from
       real DomoticsCore traces: nominal answers do not trip the rules
       that react to an answer slightly off.
     - Built on the seam tests ([`tests/seams/`](../../tests/seams/))
       and the simulator ([`tests/simulator/`](../../tests/simulator/)).
     - The aim: find the code that blocks the chain even when the
       agents answer well.
  3. **The rules, role by role.** Per role, an inventory of every
     feature and every hard-coded rule (lock), reviewed with the
     maintainer, to find the false good ideas that degrade the role.
     - Inputs, re-read on the new paths: [the hard-rules audit of
       12-08](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/hard-rules-audit-2026-12/README.md) and [the
       130 rules of 12-09](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/inventory.md).
  4. **Simplify, measure, decide.**
     - Held out (3 runs, per [the 2026-12-06
       amendment](#amendment-2026-12-06-three-runs-to-measure-six-to-decide)),
       once before the simplification, once after; the V1 decision
       itself on 6 runs. No measure right after the moves: they are
       proven identical.
     - Then a check on DomoticsCore, and the V1 decision if the bars
       are met.
- **A freeze during step 1**: the maintainer labels no pull request on
  workline that changes code, but the moves', so the local moves meet
  no conflict. Documentation-only pull requests may still be labelled.
  DomoticsCore keeps its daily label pass
  ([§7](#7-one-release-a-day-domoticscore-pinned-and-labelled-daily)).
- **Gates**: G3 and G4 keep their criteria; G4 now comes before G3; G2
  is re-gated when the maintainer calls it; no role fix (lane A) before
  step 4.
- **Why**:
  - The maintainer cannot read today which code belongs to which role,
    nor why its locks exist. An outsider arriving on the repository
    must see at once what is where.
  - An inventory made on code that still moves goes stale as the files
    move.
  - A simulated chain costs almost no tokens. It shows the blocks that
    are pure code defects.
- **What does not change**:
  - V1's bars: "8 of 10" as
    [§1](#1-measure-first-on-held-out-cases) defines it (held out and
    the live rate, both), and [the V1
    decision](#phase-5-proof-and-the-v1-decision) as written.
  - "Never around the line" stays as
    [§6](#6-the-line-stops-working-on-workline-until-v1) says.
- **Superseded where they conflict**, their text left as written:
  - [Phases](#phases): the order phase 3, then phase 4; "lane B
    (tests and structure: phases 3, 4)"; and "Every unit is one
    contributor pull request". The moves come first, the simulated
    chain second.
  - [§3](#3-seam-tests-and-a-wider-simulator-before-any-move), its
    title's "before any move": the seam and simulator work left is
    step 2, after the moves.
  - [§4](#4-structure-v2-as-move-only-steps), "Each move is one pull
    request with renames only": the moves go as one or two pull
    requests, each commit proven as step 1 says; the rest of §4's
    checks stand.
  - [Phase 4](#phase-4-structure-v2-and-deletions), G4's "If it fails",
    "revert that pull request": a move that turns a test red is
    reverted alone, as its commit.
  - [The decisions taken](#the-decisions-taken), 14, "behaviour cuts
    after", and [§4](#4-structure-v2-as-move-only-steps), "One
    behaviour cut": the runner–product owner contract (M6d, M7c) and
    step 4's simplification come before V1.
  - [Phase 5](#phase-5-proof-and-the-v1-decision), "the whole held-out
    set, 3 runs, on each daily release": held out is measured once
    before the simplification and once after (step 4).
  - [§7](#7-one-release-a-day-domoticscore-pinned-and-labelled-daily),
    the daily label pass "on the session pull requests": on workline,
    during step 1, only the moves' and documentation-only pull
    requests are labelled.
  - [Consequences](#consequences), "Moves collide with role work … a
    move merges the day it opens": the freeze replaces it.
  - [The amendment of
    2026-12-09](#amendment-2026-12-09-g2-failed-release-now-structure-now),
    "Phase 4 starts now, whole, in parallel with lane A": the four
    steps run one after the other.
- **Estimate**: the pure moves, 1 to 2 days of work; the contract
  change, 1 to 2 days. No V1 date is given.

## Amendment 2026-12-12: no line target; nothing kept that serves nothing

Decided by the maintainer on 2026-12-12: "It is not a question of
quantity. If the code is relevant and needed, it is kept. No limit is
set on code. What we want is no code that serves nothing and no
structure that is useless. The code will be cleaned naturally when the
roles are reworked, or not."

- **No line count, as a gate or a target.** Gone:
  - G4's "non-test Go at 119k lines or fewer (126.6k today, an estimate
    of the deletions, not a measure)";
  - the [measure](#measures) "Non-test Go lines: 119k or fewer";
  - [the move plan's deletions](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/moves.md#deletions-m9),
    sized to reach 119k.
- **Size is a signal, never a reason to cut code**, as
  [ADR-0077 §3](0077-each-decision-where-it-can-be-proven.md#3-no-line-count-goal)
  already says.
- **No code that nothing reaches**: held by CI. `tests/deadcode_test.go`
  fails when `deadcode` reports a function outside
  `tests/deadcode-kept.tsv`, the test hooks
  [§5](#5-no-dead-code-delete-on-measurement) keeps. G4 keeps this
  criterion, so worded.
- **No structure that serves nothing**: a package, a feature, a
  setting or a rule no role needs. Judged when its role is reworked
  (step 3 of [the first amendment of
  2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role)),
  and deleted then, with its conformance cases. What is relevant and
  needed stays, whatever its size.
- **The tester's curator stays**: it is meant to clean the tests;
  [#2883](https://github.com/JN0V/workline/issues/2883) turns it back on.
- **Edited in place**: G4 and [the measures](#measures), so that no
  line count is left to meet.
- **Superseded where they conflict**, their text left as written, in
  [the first amendment of
  2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role):
  - step 1, "and the M9 deletions ready by then": M9's deletions are
    not made with the moves;
  - "Gates: G3 and G4 keep their criteria": G4 loses its line count.

## Amendment 2026-12-13: step 2 decided, shorter gates, V1 on 12-18 at the earliest

Decided by the maintainer on 2026-12-13, on the step 2 plan and on an
independent review of the course, in three versions, each revised on
his answer to the last
([the gates and the dated
plan](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-v1-gates-2026-12/README.md)).

### Step 1 is done

- **The moves merged from 12-11 to 12-13**, each proven as [the move
  plan](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/moves.md#the-moves-in-order)
  says:
  - M6a ([#2866](https://github.com/JN0V/workline/pull/2866)), M6b
    ([#2875](https://github.com/JN0V/workline/pull/2875));
  - M5 in part, M6c, M7a, M7b and M8
    ([#2878](https://github.com/JN0V/workline/pull/2878));
  - M6d ([#2880](https://github.com/JN0V/workline/pull/2880)) and M7c
    ([#2881](https://github.com/JN0V/workline/pull/2881)), the
    contract between the runner and the product owner's acts;
  - M9a, `deadcode` in CI
    ([#2882](https://github.com/JN0V/workline/pull/2882)); M9b, the
    `cmd:` forge removed
    ([#2887](https://github.com/JN0V/workline/pull/2887),
    [§10](#10-forgejo-removed));
  - M10, `stepOf` cut into gathering and a pure `decide`
    ([#2888](https://github.com/JN0V/workline/pull/2888)).
- **Estimated at 2 to 4 days** (1 to 2 for the moves, 1 to 2 for the
  contract, in [the first amendment of
  2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role)),
  **it took under two days**: merged from 12-11 12:33 UTC
  ([#2866](https://github.com/JN0V/workline/pull/2866)) to 12-13 08:11
  UTC ([#2888](https://github.com/JN0V/workline/pull/2888)), with one
  independent review per pull request.
- **M5 is done in part**: the rest, the backlog's words, was dropped
  by the maintainer on 2026-12-12 ([the move
  plan](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/moves.md#m5-to-m8-as-done-2026-12-12)).
- **The freeze of step 1 ends.** Marked done in place: step 1 of [the
  first amendment of
  2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role),
  and the rows of [the move
  plan](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/moves.md#the-moves-in-order).

### Step 2: the chain simulated

1. **Pair tests live in [`tests/simulator/`](../../tests/simulator/)**,
   files `pair_*`, one hand-off each.
   - Why: the simulator already runs the real engine with scripted
     agents; one place for both.
2. **Two kinds of chain.**
   - **The full chain**: DomoticsCore's routing (on an issue: product
     owner, reviewer, tester, developer; on a pull request: committer,
     documentalist, tester, reviewer), plus at least one gate (lint,
     static analysis or security).
   - **Pairs**: one hand-off each.
   - Not everything every time: for example, the pairs on each pull
     request, the full chain nightly.
   - Why: a pair names the hand-off that breaks; only the full chain
     shows the line as a real project routes it. The first pairs ran
     in 0.05 to 0.40 s each, as told in the pull request that adds
     them, still open
     ([#2891](https://github.com/JN0V/workline/pull/2891)).
3. **A red pair is a skip naming its issue**: `t.Skip("red: #n")`, one
   open issue per bug, as the seam tests do.
   - Both `pending.txt` lists go the same way
     ([#2889](https://github.com/JN0V/workline/issues/2889)).
   - Why: the maintainer says a pending list "should not even exist".
     A known failure then sits in an issue someone sees.
4. **The scripted answers** (reviewer, documentalist, committer and
   the rest) are rebuilt synthetically from real cases: DomoticsCore's runs and the
   trial copies'. A case found uncovered adds an answer.
   - Why: nominal answers do not trip the rules that react to an
     answer slightly off ([the first amendment of
     2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role)).
5. **Three red seams are fixed in step 2**, each proven by its pair:
   [#2696](https://github.com/JN0V/workline/issues/2696),
   [#2707](https://github.com/JN0V/workline/issues/2707),
   [#2708](https://github.com/JN0V/workline/issues/2708). The fourth,
   [#2697](https://github.com/JN0V/workline/issues/2697), goes to step
   3's engine lot (decision 12 below).
6. **A red test that step 3's simplification will obviously remove**
   is either fixed now the simplified way (the step 3 change pulled
   forward), or postponed to step 3 (a skip and its issue). Never
   patch code step 3 will delete. Steps 2 and 3 may overlap.
   - Why: the review found [#2697](https://github.com/JN0V/workline/issues/2697)'s planned fix adds a judgement in Go
     to code [the inventory](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/inventory.md#the-engines-own-rules-about-the-roles)
     moves to the developer (row E20).

### The maintainer on the loop

**Decision 7.** The maintainer on the loop, as decided: "option A — a
session PR merges by policy with no label when checks are green, an
independent review judged it ready and traced it, no guarded file, not
a release; revert = veto. Amendment AGENTS.md + ADR-0068 = his last
label."

- [ADR-0079](0079-a-contributors-pull-request-merges-on-an-independent-review.md) writes it, with its amendment to
  [AGENTS.md](../../AGENTS.md) and
  [ADR-0068](0068-the-line-steps-back-on-its-own-drift.md). This
  record only refers to it.
- Why, the maintainer: "I am over-solicited; human on the loop, not in
  the loop; that is what delays everything."

### Step 3: the rules, role by role

**Decision 8. Before each role's lot, a report for the maintainer's
opinion**: all the role does, all that is coded, and a proposed
decision per rule with its evidence.

- Why: a row of the inventory is a proposal, not a proof. Two of its
  verdicts went against the maintainer's rulings: the tester's
  curator (T23), since reversed
  ([above](#amendment-2026-12-12-no-line-target-nothing-kept-that-serves-nothing)),
  and the product owner's `asked-before` (P6), against his ruling of
  12-08 to keep it.

### Step 3: the tester's lot and its model

**Decision 16. The tester's lot**, as an independent critique of its
inventory report proposed it, item by item (rows of [the
inventory](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/inventory.md#tester)):

- subtest ids that hold a `/` are matched;
- T3 opens the Draft instead of blocking, on principle 15 and the
  held-out case wl-2645;
- the 60k context budget is lifted, and a re-ask is sent as a delta;
- the run caps are changed, not raised to 500k: the clock counts agent
  time only, a re-ask is a delta, an answer with prose before its YAML
  is read, and the agent answers at the turn cap;
- [#2872](https://github.com/JN0V/workline/issues/2872) is built,
  keeping the red tests and listing the green ones;
- T2 and T25 as the inventory proposes;
- T18 redone, not by reopening
  [#2714](https://github.com/JN0V/workline/pull/2714);
- T22 deleted whole; T10 dropped from the lot;
- T5, T20 and the prompt's duplicates: a separate cleanup;
- the two prompt changes measured as separate arms, and the second
  reader measured on and off;
- fresh held-out cases
  ([#2813](https://github.com/JN0V/workline/issues/2813)) before the
  lot merges;
- the tester's drop from 7.08 (12-09) to 5.32 (12-11) explained.

**Decision 17. The tester's model.**

- An Opus probe now: the writer on Opus at medium effort, the second
  reader on Sonnet; on five held-out tester cases (wl-2645 among
  them, since moved to the tune set;
  [the tester on Opus](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/models-measured.md#the-tester-on-opus-2026-12-14));
  3 runs each; on the maintainer's first subscription.
- The full comparison in the "after" measure, once the lot's first
  parts merge (the subtest ids, T3 and T18; the budget and the caps;
  [#2872](https://github.com/JN0V/workline/issues/2872)): Sonnet,
  Opus, and Sonnet promoted to Opus after.
- Opus is adopted at +1 point or more and at most 2 times the fresh
  tokens.

### Step 3: the engine, the documentalist, Validation

**Decision 12. Keeping a branch current is the developer's**, in its
merge round. The engine only says the branch is behind (row E20 of
[the
inventory](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/inventory.md#the-engines-own-rules-about-the-roles)).

- [#2874](https://github.com/JN0V/workline/pull/2874), which extended
  the engine's merge to every role's branch, is closed;
  [#2697](https://github.com/JN0V/workline/issues/2697) goes to step
  3's engine lot.
- Why: the engine merges `main` blind. [#2697](https://github.com/JN0V/workline/issues/2697)
  says it did so 11 times into one red pull request, with no effect.
  Keeping a branch current is its author's job.
- [ADR-0067](0067-a-role-request-behind-main-merges-main-in.md) says
  the opposite; it is amended in the engine lot's pull request.
- In the same pull request, the developer's context budget is lifted,
  as decision 16 lifts the tester's: its agent reads the repository itself
  ([ADR-0074](0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md)),
  so the task's size bounds nothing it reads; its run caps bound the
  run. [Principle 3](../PRINCIPLES.md#who-decides-who-works)'s "a
  context budget per role" holds where the engine prepares the agent's
  input.

**Decision 13. The documentalist on pull requests informs; a check
that did not run blocks**: it lists the docs it suspects and never
blocks on them. A docs check that could not run (git failing, a shallow
clone, an undeclared derived block, a setting missing) blocks, its reason
said; a project's `enforce` lowers it as any block, but for git
failing, which no setting lowers.

- Why: both incidents of
  [#2696](https://github.com/JN0V/workline/issues/2696) and
  [#2697](https://github.com/JN0V/workline/issues/2697) were the
  documentalist's block on a pull request, and a pull request owes no
  docs
  ([ADR-0051](0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-3-no-docs-obligation-per-pr)).
- Why a check that did not run blocks (worded so on 2026-12-14): it is
  no information, never a pass
  ([principle 12](../PRINCIPLES.md#failing-borrowing-guessing)). Held
  `blocked-external` instead, it showed green on GitHub, passing on
  GitLab, its reason lost, rerun silently by the local forge.

**Decision 14. A person may write Validation in prose.** The product
owner or the tester rewrites it as scenarios; the spec reviewer checks
them (rows P3 and T2 of [the
inventory](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/structure-v2-rules-2026-12/inventory.md)).

- Why: today the product owner holds an issue and the tester refuses
  it, with no agent, when no named scenario is found; a tester in that
  post tests prose criteria.

### DomoticsCore at `normal`

**Decision 9. DomoticsCore's merge policy goes to `normal`**: its bug
fixes merge by policy with no label
([ADR-0042](0042-the-engine-merges-by-the-projects-policy.md)).

- Why: the live line must merge to show anything; its merges count in
  the 15 chains after the candidate (below). It gates nothing before.

### The gates and the date

**Decision 10.** The gates were still too long; look at TraceGlass or
other projects than DomoticsCore. It led to decision 11.

**Decision 11. The gates adopted**
([the review's §4](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-v1-gates-2026-12/README.md#4-the-gates)).

| Gate | Now | Still proves | No longer proves |
|---|---|---|---|
| Seeds | 3,000 on the candidate commit, the clock gaps closed in step 2 | Random paths and the 24-hour clocks, on the commit that ships | Stability across days of changes |
| Seams | Seams 1 to 7; the forge suite on recordings after V1 | Every hand-off inside the line | That the fake forge answers as GitHub and GitLab do |
| Live | One day: **Round L**, 12 chains on 4 local copies (C++, Kotlin, Go, Python) seeded from real issues; **Round G**, the two trial copies on GitHub (DomoticsCore-trial, TraceGlass-trial) | Real agents carry real needs to a merge, in four languages, on the candidate; the App, Actions, auto-merge and the tick on GitHub | What needs days; a real maintainer's fresh needs |
| Judged chains | Scored against the maintainer's recorded judgements by the replay's scorer; he reads the failures and 3 to 5 samples | His past judgement on today's line | His judgement on new work |
| Held out | 8 of 10, 6 runs, as [§1](#1-measure-first-on-held-out-cases) says | Judgement on cases no fix was written from | Nothing |
| V1, then 1.0 | V1 is `1.0.0-rc.1`, rolled back by one pin pull request; 1.0 after 15 chains merged with no rollback, counted on DomoticsCore, the trial copies and workline | The long watch, in production | A fixed number of quiet days |

### The bars kept and set

- **The bars of the rounds**: 11 of 12 chains reach a reviewed green
  pull request, bugs merge with no person's yes, 0 silent stall, 0
  block after a person's answer; on GitHub, 5 merges by policy or
  more.
- **The clock gaps to close in step 2**: the fake forge dates the
  line's own comments; the reviewer on the simulator's pull request
  route; [#2779](https://github.com/JN0V/workline/issues/2779) fixed or
  skipped with its issue.
- **Kept, as decision 15 decides**: at V1, the held-out half of "8 of
  10" ([§1](#1-measure-first-on-held-out-cases)), 6 runs, with the
  rounds' scored chains in place of the live half; a role is signed
  only at 8 of 10. The live measures of [the measures](#measures)
  (send-back rate, reviewer recall, line merges, green to label) are
  1.0 criteria, measured on the 15 merged chains in production and
  the watch.

- **Why**: the maintainer wants production sooner, with a bar that
  still means something.
  - The live part fits in one day: on 11-11, 9 real chains ran on 3
    copies
    ([ADR-0052](0052-v1-0-when-the-core-roles-are-out-of-beta.md#amendment-2026-11-11-1266-v1-accepted)),
    in 19 to 177 minutes each
    ([#1266](https://github.com/JN0V/workline/issues/1266)).
  - The simulator ticks every 8 hours: 3,000 seeds cross many days.
  - 63 replay cases hold a real issue and his judgement: no issue is
    invented.
  - What the cut no longer proves moves to the watch after the
    candidate.

### GitLab and G2

**Decision 18. The tried GitLab chain is a V1 criterion**, run before
V1. On gitlab.com,
[JN0V/workline-sandbox](https://gitlab.com/JN0V/workline-sandbox),
where workline's nightly CI already runs; on the release candidate,
around 12-16 or 12-17: the candidate pinned, 2 or 3 real issues, the
line from issue to merge.

**Decision 19. G2 moves to 1.0**, like decision 15:
[phase 2](#phase-2-unbridle-the-roles-silence-the-engine)'s 0
"blocked after a person's answer" on DomoticsCore for 5 days. At V1,
the equivalent case in the simulated rounds must be 0.

**Decision 15. Rounds at V1, live at 1.0.** The live half of "8 of
10" ([§1](#1-measure-first-on-held-out-cases)) has no measure before
12-18. On 2026-12-13 the maintainer chose option A, as put to him: "A: rounds at
V1, live at 1.0 — at V1 (1.0.0-rc.1) the live half of 8 of 10 is
replaced by the rounds' chains, scored against his recorded
judgements; the real live rate becomes a 1.0 criterion, measured on
the 15 merged chains in production."

- Supersedes, where it conflicts, [§1](#1-measure-first-on-held-out-cases)'s
  "and the role's live rate … both" at the V1 decision, and the four
  places that restate it ([below](#the-live-half-of-8-of-10)).

### The dated plan

From [the review's
§5](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-v1-gates-2026-12/README.md#5-the-dated-plan):

| When | Work |
|---|---|
| 12-13 | This amendment. The "before" held-out measure. Step 2's pairs. Release 0.106.0 |
| 12-14 | Step 2's seam fixes, groups, the full chain, the clock gaps. Engine lot. The rounds prepared |
| 12-15 | Tester and developer lots, 3 runs after each. A dry round on 0.106.0 |
| 12-16 | Reviewer and product owner lots, 3 runs after each. The "after" measure |
| 12-17 | Candidate day: `1.0.0-rc.1`, 3,000 seeds, Round L, Round G, 6 held-out runs |
| 12-18 | The V1 decision, at the earliest |
| 12-20 | Round L on `f1b5f2857`: 11 of 12 chains reviewed and green, 3,000 seeds green. `1.0.0-rc.3` |
| 12-21 | Product owner held-out on `4faeb9cf3`, re-judged after the owner's case rulings: 5.56 on 15 cases, 5.95 on the 7 no fix read; under 7. The other three keep their `1.0.0-rc.3` scores. `1.0.0-rc.4` |
| 12-21 | Product owner held-out on `38a4e9bf5`, after the fixes #3227 and #3228, on the 11 cases no fix read: Sonnet at medium 5.98 on 3 runs, Opus at medium 7.01 on 6 runs (6.36 to 7.73); 6.97 on all 23. |
| 12-22 | A person's answer settles an issue whose drafts wait on their yes ([#3238](https://github.com/JN0V/workline/pull/3238), [#3245](https://github.com/JN0V/workline/pull/3245)). The watched candidate, on the 5.5 models: pinned on DomoticsCore, its trial copy, TraceGlass-trial and GitLab, 1.0 on the watch's bars, earliest 12-28. `1.0.0-rc.5` |
| 12-23 | The six changes the maintainer put in the next candidate, after the first night on real repositories: [#3262](https://github.com/JN0V/workline/pull/3262), [#3261](https://github.com/JN0V/workline/pull/3261), [#3257](https://github.com/JN0V/workline/pull/3257), [#3264](https://github.com/JN0V/workline/pull/3264), [#3268](https://github.com/JN0V/workline/pull/3268), [#3269](https://github.com/JN0V/workline/pull/3269). The seventh, [#3263](https://github.com/JN0V/workline/pull/3263), was taken out by the maintainer: [#3255](https://github.com/JN0V/workline/issues/3255) stays open. The watched candidate, in rc.5's place: the watch restarts at its pin, since four roles moved. By the maintainer's choice this goes beyond [the second 12-22 amendment](#amendment-2026-12-22-the-watch-counts-real-repositories), which keeps an rc.6 for a line-path defect found by an install. The held-out runs and phase 5's guards asked on rc.5's commit are asked on rc.6's. `1.0.0-rc.6` |
| 12-24 | One fix over rc.6: a check that finds no loop alive can start one ([#3277](https://github.com/JN0V/workline/pull/3277)). On 12-23, after the loop's merge on proton-drive-backup and smoothcomp-scoring-stations, the check could not, with only a warning in a green run; an issue's event and a hand start did, about 6 minutes later. By the maintainer's choice this goes beyond [the amendments of 12-23](#amendment-2026-12-23-count-answers-not-days), which send such a defect to 1.0.1: nothing stood still. The chains stay counted all the same, since the fix is one option on one line and moves no role; the 30 answers and the pin's age start again. The stall of [#3273](https://github.com/JN0V/workline/issues/3273), a comment just before a yes, is not fixed: two fixes were refused by an independent reading, and the maintainer moved it to 1.0.1, a known defect told in 1.0's release notes. By the maintainer's choice, and against the same amendment, which has a silent stall restart the 30 and make another candidate: an answer it catches is noted on the watch's issue ([#3251](https://github.com/JN0V/workline/issues/3251)) and not counted, and does neither, once an independent agent has checked that it is this stall. rc.6's held-out runs stand for rc.7; phase 5's guards run on rc.7's commit. `1.0.0-rc.7` |
| 12-24 | One fix over rc.7: a pull request held by a person's comment that no role will read now says so once; and every hold for a person's comment names what lifts it, its writer's yes ([#3298](https://github.com/JN0V/workline/pull/3298)). It comes from [pdf-flatfill#25](https://github.com/JN0V/pdf-flatfill/pull/25): corrections asked at 09:11 UTC, read by no role, with no word from the line until a person closed it at 11:39 ([#3296](https://github.com/JN0V/workline/issues/3296), still open: no role reads such a comment yet). By the letter of [the amendment](#amendment-2026-12-23-count-answers-not-days) it is no silent stall, since no nightly run had ended: the candidate is made for it by the maintainer's choice. A second case is not fixed: on [DomoticsCore#465](https://github.com/JN0V/DomoticsCore/issues/465) the tester wrote tests on a request the issue did not name, their judge refused them, and the line blocked the issue without saying what a person had to decide. Two independent agents read that block as not justified. By the maintainer's choice, and against the same amendment, it is left for 1.0.1, a known defect told in 1.0's release notes: such a block is noted on the watch's issue ([#3251](https://github.com/JN0V/workline/issues/3251)) and not counted, and neither restarts the 30 nor makes another candidate, once an independent agent has checked that it is this defect. The chains stay counted, by the maintainer's choice too: an independent agent read this fix as the only change to what the line runs, and the candidate as [narrow](#amendment-2026-12-23-chains-carry-over-to-a-narrow-candidate) on that choice; the 30 answers and the pin's age, one night included, start again at its pin. rc.6's held-out runs stand, no role having moved; phase 5's guards run on rc.8's commit. `1.0.0-rc.8` |
| 12-25 | One fix over rc.8: a bug's tester that names a proof a bug does not take is told so in the same run, once, and its answer kept when it says it again: the bug goes on to the developer, recorded with no proof, so its pull request waits for a person's yes ([#3302](https://github.com/JN0V/workline/pull/3302)). It comes from [DomoticsCore#482](https://github.com/JN0V/DomoticsCore/issues/482): a docs issue labelled `bug`, blocked on 12-24 because the refusal never reached the agent. Two independent agents read that block as not justified, each about 85% sure, so [count answers, not days](#amendment-2026-12-23-count-answers-not-days) asks for this candidate. Both saw the cause in the engine, which never asked the agent again; one would have changed the prompt too, and it is not changed. A bug whose tester says twice that an existing test covers it now goes to the developer with no failing test, where rc.8 blocked it. Other places where an agent does not hear a refusal were found by reading the code; by the maintainer's choice they are left for 1.0.1 ([#3304](https://github.com/JN0V/workline/issues/3304)). The rule stands for them: a block they cause on a real repository, if not justified, starts the 30 again and makes another candidate. The chains stay counted: an independent agent read the whole difference with rc.8 and called the candidate [narrow](#amendment-2026-12-23-chains-carry-over-to-a-narrow-candidate), every change being needed by this fix. It also said the letter can be read the other way: two of the changes reach the tester on a feature or a task too (the last proof it names is the one kept, and the answer a second reader objected to is the one given back to it), and the second sits in code every role shares, though only the tester's second reader uses it. The 30 answers and the pin's age, one night included, start again at its pin. The tester's held-out cases are run again on this code, three times, by the maintainer's choice, since its code moved; rc.6's runs stand for the three other roles, whose prompts and own code did not move. Phase 5's guards run on rc.9's commit. `1.0.0-rc.9` |
| 12-25 | One fix over rc.9: a bug's test skipped on the base no longer counts as passing there, so the bug is no longer ended as not reproduced; with no test red, its tester is told to make the test run on the base ([#3307](https://github.com/JN0V/workline/pull/3307)). It comes from [smoothcomp-scoring-stations#34](https://github.com/JN0V/smoothcomp-scoring-stations/issues/34): the tester's tests skip when an optional library is missing, the project's runner installs only pytest, and the line asked the reporter how to reproduce a bug an independent agent reproduced at the base. By the letter of [count answers, not days](#amendment-2026-12-23-count-answers-not-days) it is no block yet, nor a silent stall: the line set `workline:needs-repro` with a stated wait, and would have blocked the issue when it ran out on 12-26. The candidate is made by the maintainer's choice, with that fix only. The chains stay counted, by the maintainer's choice too: an independent agent read the whole difference with rc.9 and found one change to what the line runs, one condition in the tester's code, for bugs only; the rest is docs, the fix's case, and a held-out judge's reference ([#3306](https://github.com/JN0V/workline/pull/3306)) that the line does not run. The candidate is [narrow](#amendment-2026-12-23-chains-carry-over-to-a-narrow-candidate) on that choice. The 30 answers and the pin's age, one night included, start again at its pin. The tester's held-out cases, run six times on rc.9's code, score 8.00 on 19 cases, with no test skipped on the base in any play, so this fix cannot move those scores; by the maintainer's choice one more play runs on rc.10's code, not blocking its install, read case by case and pooled with rc.9's. rc.6's runs stand for the three other roles, the reviewer's but for the one case whose judge's reference [#3306](https://github.com/JN0V/workline/pull/3306) changed. Phase 5's guards run on rc.10's commit. `1.0.0-rc.10` |
| 12-26 | Three fixes over rc.10, two of them on a test frozen for an issue. A conflict with `main` in a frozen test file is settled by the tester, where the line stopped and asked a person, and what `main` changed in such a file is no longer undone ([#3311](https://github.com/JN0V/workline/pull/3311)). A guard, a test green on the base that must stay green, stays one when the tester answers an objection, where a good answer was refused ([#3313](https://github.com/JN0V/workline/pull/3313)). An item the engine alone writes, a label or a comment, is dropped from the tester's answer and said, where the whole answer was refused; its prompt no longer offers those items ([#3315](https://github.com/JN0V/workline/pull/3315)). The first comes from [pdf-flatfill#42](https://github.com/JN0V/pdf-flatfill/issues/42), blocked for a person though nobody had to choose anything: an independent agent read the block as not justified, so [count answers, not days](#amendment-2026-12-23-count-answers-not-days) asks for this candidate. The second comes from [DomoticsCore#516](https://github.com/JN0V/DomoticsCore/issues/516), whose tester agreed to an objection and had its good answer refused, said in the thread alone, with no person asked; by the letter that is no block, nor yet a silent stall. The third comes from [TraceGlass#66](https://github.com/JN0V/TraceGlass/issues/66), blocked with seven good tests thrown away for one label nobody asked for. By the letter the candidate is not [narrow](#amendment-2026-12-23-chains-carry-over-to-a-narrow-candidate): an independent agent read rc.10 to [#3311](https://github.com/JN0V/workline/pull/3311)'s head of that day (`7bc06c8d`), and found one condition that also acts where there is no conflict, when `main` merged in clean over a frozen test file. The maintainer was told so, and chose to keep both fixes whole and the chains counted: a choice, not the letter. The third fix, chosen after it in its shortest form, is the only one that moves a prompt: two kinds of items leave the list the tester's agent may answer with. After that reading #3311 also changed its pull request's bounds and the round that takes a tester's rewrite, with no conflict needed: what `main` merged in clean is kept by the rewrite and passes the bounds. [#3313](https://github.com/JN0V/workline/pull/3313), written after it too, changes only the tester's answer to an objection. A second independent agent ran both engines on a developer's first round, on a Draft behind a `main` that had changed the frozen file: the round makes the same commit, but rc.10 then blocks its pull request's bounds and a second round removes `main`'s test, where rc.11 passes. The tester's and the developer's own code and the tester's prompt moved, and nobody checked whether one of their held-out cases is an answer to an objection or a later round: so the held-out cases of the two are played once more, for 1.0 and not for this candidate. The product owner's and the reviewer's runs stand as in rc.10's row. Phase 5's guards run on rc.11's commit. The 30 answers and the pin's age, one night included, start again at its pin, under [the rule of 12-26](#amendment-2026-12-26-a-block-that-is-written-is-noted). Issues rc.10 left waiting are not freed by the upgrade: a person puts each back in the line, for a pull request blocked on its frozen test by a new commit on the developer's branch, since the label alone starts nothing. `1.0.0-rc.11` |
| 12-27 | One change over rc.11: accepted work that nothing has moved for `routing.stalled-hours` (12) is said on its issue and calls a person ([#3316](https://github.com/JN0V/workline/pull/3316), [ADR-0068 §8](0068-the-line-steps-back-on-its-own-drift.md#8-the-wake-script-print-only)). It makes a stop visible; it prevents none. It comes from two silent stalls on rc.11, [TraceGlass#66](https://github.com/JN0V/TraceGlass/issues/66) and [WaterMeter#25](https://github.com/JN0V/WaterMeter/issues/25). An independent agent's analysis of the eleven candidates, asked by the maintainer, advised shipping it alone: of the 26 stops seen since rc.1, 21 asked nothing of anybody; no small change prevents them, and each candidate so far removed one case. Three known causes are left for 1.0.1, by the maintainer's choice, and [what makes another candidate](#amendment-2026-12-27-a-stop-that-is-said-is-noted) changes with it. The change is 123 lines of Go; the maintainer lifted for it alone the limit of 30 lines a fix set for the time before 1.0. No prompt moves, so the held-out runs stand as in rc.11's row: the tester's and the developer's cases are played once more, for 1.0. By the letter the candidate is not [narrow](#amendment-2026-12-23-chains-carry-over-to-a-narrow-candidate), since its change is no fix of one block; the chains stay counted, by the maintainer's choice. Phase 5's guards run on rc.12's commit. The 30 answers and the pin's age, one night included, start again at its pin. `1.0.0-rc.12` |
| 12-29 | 1.0.0 is asked for at rc.12's code: nothing the line runs changes, words alone. The bars, at the last reading of the watch's issue ([#3251](https://github.com/JN0V/workline/issues/3251)), 12-28 at 20:06 UTC, counted by an independent agent, which says every bar is met: 34 answers handled on rc.12, 30 asked, the 30th at 18:54 UTC, the first 30 on five repositories (PixCollage 10, DomoticsCore 8, TraceGlass 5, pdf-flatfill 4, CutnLoop 3); 9 stops noted beside 25 line merges, more than 2, so the maintainer looked at the nine: noted, on to 1.0; no work lost but the case ruled on below, no wrong merge; the pin's 24 hours, one night included, met on 12-28 at 17:19 UTC; the chains met since 12-24, 17 on DomoticsCore and 3 or more on two others, counted from rc.6; 0 pins reverted; green to label, met by that reading, which gives no median. On the GitLab project, which that issue does not count, one issue taken to its merge, 2 or 3 asked by [the first 12-22 amendment](#amendment-2026-12-22-watch-the-release-candidate-before-10). The GitLab bar and two readings of the watch went on by the maintainer's ruling, not by the letter ([the end of the course](#the-end-of-the-course)). The tester's and the developer's held-out cases, played once more for 1.0 as rc.11's row asks, and phase 5's guards on rc.12's commit are in the [gate log](#gate-log); no score holds 1.0. `1.0.0` |

- **The earliest V1 decision is Friday 12-18**, every role passing its
  first measure. **Likely 12-19 to 12-21**: the tester scored 5.32 on
  12-11, and five rule lots in three days is fast. A second pass on one
  role costs about a day.

### Superseded where they conflict, their text left as written

- [Phase 3](#phase-3-seams-and-the-chain), G3: "the 8 seam tests" and
  "1,000 nightly seeds green 3 nights running" give way to seams 1 to 7
  and 3,000 seeds on the candidate commit. Its other criteria stand.
- [Phase 5](#phase-5-proof-and-the-v1-decision): "15 or more chains
  judged by the maintainer" gives way to the judged chains above;
  "1.0 is released" at the V1 decision gives way to `1.0.0-rc.1`, and
  1.0 after 15 merged chains with no rollback.
- [Measures](#measures): "Blocks after a person's answer: 0 for 7
  days" is read as 0 in the rounds and over the watch; "Seam tests
  green: 8 at G3" as 7.
- The 7 quiet live days, wherever the record asks them, are gone: no
  day count gates V1 or 1.0.
- [§3](#3-seam-tests-and-a-wider-simulator-before-any-move), seam 8:
  after V1.
- [Phase 2](#phase-2-unbridle-the-roles-silence-the-engine), G2's
  "0 'blocked after a person's answer' on DomoticsCore for 5 days",
  and its re-gate "when the maintainer calls it": no longer at V1;
  a 1.0 criterion (decision 19).
- [§5](#5-no-dead-code-delete-on-measurement) and [the decisions
  taken](#the-decisions-taken), 6: the documentalist stays on the
  pull request's route, as an informer (decision 13).
- [§7](#7-one-release-a-day-domoticscore-pinned-and-labelled-daily):
  the daily label pass covers on DomoticsCore only what its `normal`
  policy does not merge, and on workline what
  [ADR-0079](0079-a-contributors-pull-request-merges-on-an-independent-review.md) leaves to the maintainer.
- [The first amendment of
  2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role):
  "No V1 date is given", and its freeze, now over. [The amendment of
  2026-12-09](#amendment-2026-12-09-g2-failed-release-now-structure-now),
  "V1 on 12-18 is not credible", was said that day; the date stands
  again here.
- [§6](#6-the-line-stops-working-on-workline-until-v1), "the
  maintainer accepts each with their label", "no auto-merge turned
  on" and "no label but the maintainer's own": yield to decision 7,
  as [ADR-0079](0079-a-contributors-pull-request-merges-on-an-independent-review.md) sets.
- The pending lists (decision 3,
  [#2889](https://github.com/JN0V/workline/issues/2889)): G3's "the
  simulator's pending list at 5 or fewer", the V1 decision's
  "conformance pending 1 or fewer", and "`pending.txt` never grows" in
  [phase 2](#phase-2-unbridle-the-roles-silence-the-engine) and
  [Consequences](#consequences) count the skips naming an open issue
  that replace the lists. The bounds are unchanged.
  [AGENTS.md](../../AGENTS.md)'s "`pending.txt` … must never lie"
  follows with [#2889](https://github.com/JN0V/workline/issues/2889)'s change.
- [The first amendment of
  2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role),
  "in four steps, in order", and its "the four steps run one after the
  other": steps 2 and 3 may overlap (decision 6). Its "G3 and G4 keep
  their criteria": G3 changes as above. Its "the V1 decision as
  written" and step 4's "a check on DomoticsCore": the V1 decision is
  `1.0.0-rc.1` on the rounds above.
- [Consequences](#consequences), "under 15 chains judged near the end,
  the decision rests on replay": the decision rests on replay and the
  rounds by design, and says the count of each kind.

#### The live half of "8 of 10"

- "8 of 10" with its live half at V1, restated in four places, gives
  way to decision 15 (the rounds' scored chains at V1, the live rate
  at 1.0):
  - [the decisions taken](#the-decisions-taken), 1: "and the role's
    live rate, both";
  - [the first amendment of
    2026-12-12](#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role),
    "What does not change": "'8 of 10' as §1 defines it (held out and
    the live rate, both)";
  - [the amendment of
    2026-12-06](#amendment-2026-12-06-three-runs-to-measure-six-to-decide):
    "a role's '8 of 10' (§1) stays as written";
  - [phase 5](#phase-5-proof-and-the-v1-decision), the V1 decision:
    "four roles at 8 of 10 by §1's definition".

## Amendment 2026-12-14: the tester on Opus, under the bar

Decided by the maintainer on 2026-12-14.

- **The tester runs Opus at medium effort** (`tier: frontier`,
  `effort: medium`), its writer and its second reader, at +0.50: 6.17
  against Sonnet high's 5.67 on decision 17's five held-out cases,
  3 runs each, the same fresh tokens (1.79M against 1.88M)
  ([the measure](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/models-measured.md#the-tester-on-opus-2026-12-14)).
- **Under the bar**: [decision 17](#step-3-the-testers-lot-and-its-model)
  asked +1 point at most 2 times the fresh tokens. Chosen anyway: the
  same fresh tokens, better on two cases.
- **Decision 17** keeps its text as written.

## Amendment 2026-12-17: the inventory lists judgements and questions only

Proposed in [#3098](https://github.com/JN0V/workline/issues/3098),
decided when [#3101](https://github.com/JN0V/workline/pull/3101)
merges: a change to a fact had to edit the inventory, which watches
only judgements and questions.

- **§2's inventory test lists judgements and questions only**: a fact
  has no line. A change to a fact the engine prints needs no edit of
  the inventory. §2 says so in place.
- **What it no longer catches**: a new sentence not listed passes. A
  judgement left unlisted is caught by review, not by the test; one
  reworded and left unlisted lowers the count.
- **What it still catches**: a listed line the code no longer writes,
  and a judgement count above main's; the count still only goes down.

## Amendment 2026-12-20: Round L's bars read the line

Proposed in [#3188](https://github.com/JN0V/workline/issues/3188),
decided when its pull request merges. Round L on `5054f7c4c` scored 7
of 12 reviewed and green and 5 of 10 bugs merged with no person's
yes, against bars the scorer had read its own way: "every bug", a
person's wait taken from a label before the question that held it, a
wait said only in reconcile's output counted as a person's.

[The bars kept and set](#the-bars-kept-and-set) stand, read so from
the next round; Round L on `5054f7c4c` keeps its score:

- **11 of 12 chains reach a reviewed green pull request**, counted
  over all 12. No chain is taken out after the round: a denominator
  set after the round moves with the result.
- **Bugs merge with no person's yes**: by policy. A bug that merged
  passes when no person's yes was given; a bug not merged is not
  counted here, it counts in the first bar.
- **0 silent stall**: a chain not merged whose wait on a person the
  issue does not say, from the line's keys on it (its product owner's
  question unanswered, its proposal's label, its merge request's yes
  as `follow` says it), never its prose, is a silent stall, whatever
  reconcile's output says.
- **0 block after a person's answer**, tested: where a chain's recorded
  history holds its reporter's answer, the round's drive gives it when
  the product owner asks, said on the issue to be the drive's and
  logged. A chain it answered that ends not merged with no person's
  wait said since is a block. An answer to a product choice is a
  person stating the need ([principle 1](../PRINCIPLES.md#who-decides-who-works)),
  never a yes on a merge.
- **Waits planned before the round**: the chains allowed to end on a
  person's wait are listed per issue, from the recorded history, in
  `copies.yaml`, written into `round.yaml` at prepare. Each names the
  kind of wait it allows: its reporter's answer to the product owner's
  question, a person's yes on its proposal, or on its merge request. A
  chain that ends on a wait not listed, or on a wait of another kind
  than listed, is a miss: a plan allows the wait the history holds,
  never any wait on that issue. The one chain in twelve absorbs a
  single surprise.
- **The waits left are the owner's to judge**: the score lists each
  chain not merged, who the line says it waits on, since when, whether
  the issue says it, whether the round planned it. Reading them is the
  judged chains gate ([decision 11](#the-gates-and-the-date)); no
  verdict on a wait is automated. An AI judge, if added later as a
  first sort, may fail a wait, never pass one alone
  ([principle 15](../PRINCIPLES.md#failing-borrowing-guessing)).
- **Not a bar**: "never follows a role's promise of a next run". It is
  one bug written as a bar, which only prose shows.
- **What it costs**: no engine change; the round's tooling alone
  (`tests/evaluation/round/`, `scripts/round-l.sh`,
  `tests/evaluation/round_test.go`).

## Amendment 2026-12-21: the product owner on Opus

Decided by the maintainer on 2026-12-21, in
[#3230](https://github.com/JN0V/workline/pull/3230).

- **The product owner reads an issue with Opus at medium effort**
  (`tier: frontier`, `effort: medium`): 7.01 against Sonnet medium's
  5.98 on the 11 held-out cases no fix read, 6 runs against 3
  ([the gate log](#gate-log), 12-21), about the same tokens in
  (25.4k against 26.1k an issue, cache reads counted: the rows do
  not split fresh tokens).
- **Decision 17's rule holds**: +1.03 points at about the same
  tokens; just past the 1-point line, within the scorer's ±1.
- **Its kind read and its import stay on Sonnet** (`tier: standard`):
  the held-out set measures neither.

## Amendment 2026-12-22: watch the release candidate before 1.0

Decided by the maintainer on 2026-12-22, in
[#3237](https://github.com/JN0V/workline/pull/3237), on [decision
11](#the-gates-and-the-date)'s last row, [decisions 15, 18 and
19](#gitlab-and-g2) and [phase 5](#phase-5-proof-and-the-v1-decision).

- **1.0 is the release candidate that was watched in production**:
  rc.5 cut from `main`, after [#3196](https://github.com/JN0V/workline/issues/3196)
  is fixed if that takes a day or less; tried on TraceGlass-trial
  ([ADR-0071](0071-the-line-runs-a-pinned-release-tried-on-a-copy.md));
  then pinned on DomoticsCore, the trial copies and the GitLab project.
- **No other pin during the watch.** Product owner work merges on
  `main` and ships after 1.0.
- **The bars, written before the first pin**:
  - 15 or more chains merged on the watched rc, 10 or more on
    DomoticsCore, 5 at most on the trial copies, 0 pin reverted;
  - developer send-backs: 3 or fewer of 15, as
    [liverate](../../tests/evaluation/liverate/rate.go) counts them;
  - reviewer recall: 7 of 10; under 5 send-backs, each read and told,
    no rate;
  - green to label: median under 24 h;
  - 0 block after a person's answer on DomoticsCore 5 days in a row
    from the pin, one block restarting the 5 days at its fix;
  - on GitLab, 2 or 3 real issues from issue to merge, once, told
    under `## Tried` ([decision 18](#gitlab-and-g2)).
- **Kept from the record**: 10 or more line merges a week on
  DomoticsCore ([decision 15](#the-bars-kept-and-set),
  [Measures](#measures)); 0 silent stall ([the rounds'
  bar](#the-bars-kept-and-set)).
- **Holidays count**: the calendar as it is, no day left out.
- **The watch ends on 12-28 at the earliest**; if not reached, it is
  reviewed on 01-04.
- **Held out, for the 1.0 decision**: 3 runs per role on rc.5's
  commit; on a decision on less than 1 point, the points that differ
  read blind, the borderline ones ruled by the maintainer ([the G1
  amendment](#amendment-2026-12-07-g1-passes-on-the-scorers-known-error)).
- **The product owner's bar at 1.0**: 1.0 ships printing the measured
  scores ([phase 5](#phase-5-proof-and-the-v1-decision)'s exit); 8
  stays the goal after, with the issues opened to bring the product
  owner to 8 ([#3232](https://github.com/JN0V/workline/issues/3232) to
  [#3236](https://github.com/JN0V/workline/issues/3236)).
- **Phase 5's guards, on rc.5's commit**: 3,000 seeds, bypass list
  empty, conformance pending 1 or fewer, simulator skips 5 or fewer,
  simulator green.

### Superseded where they conflict, their text left as written

- The 6 runs for V1: [phase 5](#phase-5-proof-and-the-v1-decision)'s
  steps, [the 12-06
  amendment](#amendment-2026-12-06-three-runs-to-measure-six-to-decide),
  decision 11's "Held out" row, decision 15's "6 runs" and
  [Measures](#measures)' "(6 for V1)": 3 runs per role.
- The product owner's "8 of 10": [phase
  5](#phase-5-proof-and-the-v1-decision)'s V1 decision, decision 15's
  "signed only at 8 of 10" and [Measures](#measures)' "8 at V1": its
  scores published at 1.0.
- Decision 11's last row: the 15 chains are counted on DomoticsCore,
  the trial copies and GitLab, not workline.
- [Decision 18](#gitlab-and-g2)'s "before V1 … around 12-16 or 12-17":
  the GitLab chain runs on rc.5 during the watch.

## Amendment 2026-12-22: the watch counts real repositories

Decided by the maintainer on 2026-12-22, in
[#3247](https://github.com/JN0V/workline/pull/3247), before the first
pin of rc.5. It amends [the amendment of the same
day](#amendment-2026-12-22-watch-the-release-candidate-before-10).

- **The watch counts real repositories only**: DomoticsCore, TraceGlass
  and the ten public repositories rc.5 is installed on. workline and the
  GitLab project run rc.5 too, not counted. No chain counts on a trial
  copy, nor the try's canned issue, nor the GitLab project's chains
  ([decision 18](#gitlab-and-g2)).
- **A chain counts when its need is the maintainer's and its result was
  read**: its issue written by them, or drafted by a session and
  labelled by them; its merge read by them or by the independent read
  of the watch's daily pass, a
  "would have sent back" counted as a send-back. Any other chain is
  read for defects, not counted.
- **The watch's issue**, opened on workline at DomoticsCore's pin, holds
  the bars' readings.
- **TraceGlass-trial is the bench a release is tried on**
  ([ADR-0071](0071-the-line-runs-a-pinned-release-tried-on-a-copy.md)),
  nothing more. DomoticsCore-trial and the workline-sandbox on
  GitHub sleep: not pinned, their workflows disabled. The one on
  gitlab.com is the GitLab project, pinned below.
- **The bars stay as written, but**:
  - of the 15 chains or more, 10 or more on DomoticsCore and 3 or more
    in all on two other real repositories or more;
  - 0 pin reverted on any repository on rc.5, workline included; an
    install taken off a repository is told in the watch's issue, it is
    not a revert;
  - send-backs, recall, green to label and "0 silent stall" are read on
    every counted chain; the 5 days on DomoticsCore alone.
- **All of it starts on 12-22**: [the plan](https://github.com/JN0V/workline/pull/3247)
  drafted for the maintainer took four days; they chose one evening.
  That changes the pace, not the order nor the gates below. A step whose
  gate is not met that evening waits.
- **A pin from an older release goes one at a time**, the next once the
  last one's first chain reached a reviewed green pull request:
  DomoticsCore, where the watch starts at the pin's merge; TraceGlass;
  the GitLab project.
- **The ten installs start after DomoticsCore's pin**, so after rc.5's
  try; they do not wait for the two other pins. Each batch waits until
  the first runs of the one before are read:
  - pdf-flatfill;
  - smoothcomp-scoring-stations, PixCollage, hushkeys,
    proton-drive-backup and ReverseSing;
  - make-my-dreams, colorblindme, CutnLoop and WaterMeter.
- **An install** is one pull request a session prepares, merged on the
  maintainer's label. The product owner, the tester and the developer
  run on `issue`, the reviewer on the pull request, `schedule` as
  shipped, the loop's dispatch unset.
- **Its settings**: those that read the App's key or write the ruleset
  on `main` wait for a separate go of the maintainer, given for that
  act and saying who runs it. This amendment gives none.
- **The merge there**: by hand until the ruleset is on `main`; then
  `normal` autonomy where a merge publishes nothing; the maintainer's
  label on each pull request where a workflow publishes from `main`.
- **No further install while**:
  - a defect seen on two installs has no issue naming its cause;
  - a defect in a line path is open;
  - at the last reading of the subscriptions, a quota stalls a chain or
    one has used over 80% of its 5-hour or weekly limit;
  - five questions, labels or merges wait on the maintainer for over
    24 h;
  - the runs of the last installs are not all read;
  - a block or a silent stall is open on DomoticsCore;
  - a merge published something broken, or a run touched something
    outside its repository.
- **Two installs in a row with no finding of a new kind**: the rest wait
  for 1.0.0.
- **"No other pin" means** no repository moves off rc.5 but by
  [ADR-0071](0071-the-line-runs-a-pinned-release-tried-on-a-copy.md) §3
  or §4. A first install is not another pin. A defect of workline an
  install finds is an issue on workline, fixed on `main`, shipped after
  1.0. One in a line path that keeps a new repository from a reviewed
  pull request goes to the maintainer as one question: rc.6 by §3, or
  1.0.1. An rc.6 restarts the 5 days at its pin; the chains merged on
  rc.5 stay counted if it moves no role's fingerprint.
- **workline is pinned last**, once 3 chains merged on rc.5 on two
  repositories or more with no pin reverted: it is where rc.5's own
  defects are repaired. Its line stays off
  ([§6](#6-the-line-stops-working-on-workline-until-v1)) until the 1.0
  decision.
- **Three subscriptions, three uses**: the counted repositories' agents
  but the ten's; the held-out runs and the sessions; the ten installs.
  All three are read at each daily pass. A chain stopped by a
  subscription's quota is counted apart, told in the watch's issue that
  day, not as a role's stall.
- **At 1.0**: one pin pull request to 1.0.0 for each repository on
  rc.5; then the line returns on workline.

### Superseded where they conflict with the second amendment of 12-22, their text left as written

- [The first one](#amendment-2026-12-22-watch-the-release-candidate-before-10):
  "then pinned on DomoticsCore, the trial copies and the GitLab
  project", "5 at most on the trial copies", and the 15 chains "counted
  on DomoticsCore, the trial copies and GitLab, not workline".
- The same amendment's "No other pin during the watch", now read as
  above, and "0 silent stall", a subscription's quota told apart.
- [The dated plan](#the-dated-plan)'s 12-22 row: "its trial copy,
  TraceGlass-trial".

## Amendment 2026-12-23: count answers, not days

Decided by the maintainer on 2026-12-23, in
[#3271](https://github.com/JN0V/workline/pull/3271), before the pin of
rc.6. It amends [the first](#amendment-2026-12-22-watch-the-release-candidate-before-10)
and [the second](#amendment-2026-12-22-the-watch-counts-real-repositories)
amendments of 12-22.

**Why.** Five quiet days have no denominator. On DomoticsCore,
[liverate](../../tests/evaluation/liverate/rate.go) reads 0 block after
a person's answer since 12-09, while two pull requests stood still
there from 11-25, their fix never judged
([#3256](https://github.com/JN0V/workline/issues/3256)). A count says
how much was tried, and a new candidate costs about a day, not five.

- **The bar, in place of the 5 days**: 30 person's answers in a row
  handled by the line, on DomoticsCore and two other real repositories,
  with no block and no silent stall.
  - An answer is a comment or a label by which a person asks something
    of the line, on an issue or a pull request it has open. A label and
    the comment that traces it are one answer. It counts once the line
    has acted on it: a comment, a commit, a label or a merge.
  - A block is the line setting `workline:blocked` after an answer, on
    the issue answered or the one its pull request builds, the first
    block included. It is read on the issue's timeline: liverate counts
    only an issue blocked again after a comment.
  - A block is justified when its reason rightly names what only a person
    can do or decide: it does not restart the 30, nor make another
    candidate. Each is noted with its reason on the watch's issue
    ([#3251](https://github.com/JN0V/workline/issues/3251)) and checked
    by an independent agent.
  - A silent stall is an answer, or a piece of work the line has open,
    left with no act and no wait said at the end of the next nightly
    run. A ready issue waiting its turn is not one.
  - They are counted from each repository's own pin of the candidate, in
    time order across the three. The pin is 24 hours old or more, one
    night included.
  - Any other block, or a silent stall, restarts the 30 at its fix.
- **No date**: 12-28 and 01-04 go. 1.0 is put to the maintainer when
  its bars are met.
- **1.0 signs the engine, and prints the roles**: the held-out scores of
  the four roles, the send-back rate and the reviewer's recall are
  written in the release notes as measured. None of them holds 1.0. 8
  of 10 stays the goal after it.
  - 2026-12-24, as follows from this decision, not part of it:
    [ADR-0052](0052-v1-0-when-the-core-roles-are-out-of-beta.md#amendment-2026-11-15-v10-is-the-v1-accepted)'s
    sign-off of the four roles, "validated on real use", is no
    condition of 1.0 either.
- **Frozen from the candidate's tag to 1.0**: the engine, the roles and
  the shipped workflows. Only a block that is not justified,
  or a silent stall, seen on a real repository makes another candidate. Any other defect,
  [#3255](https://github.com/JN0V/workline/issues/3255) included, is an
  issue for 1.0.1, told in the release notes when known. Improvements of
  the roles are prepared on branches, not merged.
- **No new install before 1.0.** The candidate goes on the real
  repositories with an issue at work; the other installs keep rc.5 until
  1.0.0. The GitLab project and workline itself are pinned on the
  candidate, under the conditions already written.

### Superseded where they conflict with this amendment, their text left as written

- The first 12-22 amendment: "5 days in a row", the watch's end on 12-28
  and its review on 01-04, the bars on the send-back rate ("3 or fewer
  of 15") and on the reviewer's recall ("7 of 10"), and product owner
  work merging on `main`.
- The second: "the 5 days on DomoticsCore alone", what makes an rc.6,
  "An rc.6 restarts the 5 days", a defect fixed on `main` before 1.0,
  and the batches of further installs.
- [Phase 5](#phase-5-proof-and-the-v1-decision): "four roles at 8 of 10"
  for the V1 decision, and its weekly re-gate of the roles.
- Wherever this record makes a role's score, its send-back rate or the
  reviewer's recall a condition of 1.0 (decisions 1 and 15, the Measures
  table): they are goals after it.
- Decision 19's 5 days on DomoticsCore for 1.0.

## Amendment 2026-12-23: chains carry over to a narrow candidate

Decided by the maintainer on 2026-12-23, in
[#3276](https://github.com/JN0V/workline/pull/3276),
after a yes left unanswered on rc.6, ruled a silent stall
([#3273](https://github.com/JN0V/workline/issues/3273)). It completes
[count answers, not days](#amendment-2026-12-23-count-answers-not-days),
which does not say what becomes of the 15 chains.

**Why.** The stall asks for an rc.7. Doing every merged chain again on
it would delay 1.0 and test little that is new. The answers in a row are
what tests the fix.

- **A narrow candidate** changes nothing the line runs, over the one
  before it, but the fixes of what made it: blocks that are not
  justified, or silent stalls, seen on a real repository. A fix may
  change a role's code. Tests, docs, decision records and the release's
  own files do not count as changes.
- **Who says it is narrow**: an agent that wrote none of it reads the
  whole diff between the two tags. Its answer goes on the watch's issue
  ([#3251](https://github.com/JN0V/workline/issues/3251)).
- **The chains already counted stay counted** at a narrow candidate,
  among the 15 as among the 10 on DomoticsCore and the 3 on others.
- **The 30 answers and the age of the pin start again** at each
  repository's pin of it: 24 hours or more, one night included.
- **What it costs**: some of the 15 will not have run on the commit that
  becomes 1.0.

### Superseded where they conflict with this amendment, their text left as written

- The second 12-22 amendment: "the chains merged on rc.5 stay counted if
  it moves no role's fingerprint", as the rule for a later candidate.
  The fix of [#3273](https://github.com/JN0V/workline/issues/3273) moves
  the product owner's fingerprint, and the chains merged on rc.6 stay
  counted.

## Amendment 2026-12-26: a block that is written is noted

Decided by the maintainer on 2026-12-26, in
[#3314](https://github.com/JN0V/workline/pull/3314), before the pin of
rc.11, on an independent agent's analysis of the course. It amends
[count answers, not days](#amendment-2026-12-23-count-answers-not-days).

**Why.** No candidate from rc.6 to rc.10 held that rule. The line made
about one block that is not justified for 17 merged changes: the more
work it was given, the further 1.0 went, and each fix made another
candidate to watch.

- **Noted, no restart**: a block that is not justified, but written on
  the issue so that a person sees it. Its answer is not counted among
  the 30; it is noted with its cause on the watch's issue
  ([#3251](https://github.com/JN0V/workline/issues/3251)).
- **The 30 and the pin's age start again, on another candidate**, for:
  - a silent stall;
  - work lost: a commit or a merge destroyed, or work thrown away and
    not written on the issue or the pull request;
  - a wrong merge;
  - a defect already noted once, seen again.
- **Three of the known defects left for 1.0.1.** Seen again, each is noted,
  not counted, and neither restarts the 30 nor makes another candidate,
  once an independent agent has checked that it is that defect:
  - the stall of [#3273](https://github.com/JN0V/workline/issues/3273),
    as rc.7's row says;
  - the block of
    [DomoticsCore#465](https://github.com/JN0V/DomoticsCore/issues/465),
    as rc.8's row says;
  - a late run of the tester that replaces the tests a developer works
    from ([#3274](https://github.com/JN0V/workline/issues/3274)). The
    developer's change is refused, the issue says so, and the line takes
    it again by itself, once. Last seen on 12-26, on
    [DomoticsCore#508](https://github.com/JN0V/DomoticsCore/issues/508):
    57 minutes of work, done again.
- **More than 2 such blocks noted within the 30**: the watch stops, and
  the maintainer looks.
- **The other bars stand**: 30 answers on DomoticsCore and two other real
  repositories, a pin of 24 hours or more, one night included.
- **What it costs**: 1.0 may ship with such blocks known. Each costs a
  person one act. The release notes tell them.

### Superseded where they conflict with this amendment, their text left as written

- [Count answers, not days](#amendment-2026-12-23-count-answers-not-days):
  "in a row", "Any other block, or a silent stall, restarts the 30 at its
  fix", and "Only a block that is not justified, or a silent stall, seen
  on a real repository makes another candidate".
- rc.9's row of the dated plan: "a block they cause on a real repository,
  if not justified, starts the 30 again and makes another candidate".

## Amendment 2026-12-27: a stop that is said is noted

Decided by the maintainer on 2026-12-27, before the pin of rc.12, on an
independent agent's analysis of the eleven candidates. It amends [a block
that is written is
noted](#amendment-2026-12-26-a-block-that-is-written-is-noted).

**Why.** Of the 26 stops seen since rc.1, 21 asked nothing of anybody.
No small change prevents them; each candidate removed one case, and the
next case made the next candidate. From rc.12 a stop that nothing else
said is said by the line itself
([#3316](https://github.com/JN0V/workline/pull/3316)).

- **Noted, no restart**: any stop said on the issue, by the line or by
  that call. Its answer is not counted among the 30; it
  is noted with its cause on the watch's issue
  ([#3251](https://github.com/JN0V/workline/issues/3251)). Seen again, it
  is noted again.
- **Three causes are known and left for 1.0.1**:
  - tests frozen for an issue, against older tests or against `main`;
  - an engine's refusal that the agent is never told;
  - two runs on one issue at once.
- **The 30 and the pin's age start again, on another candidate, only
  for**:
  - work lost, as the 12-26 amendment defines it;
  - a wrong merge;
  - a stop that the call should have said, and did not.
- **A silence listed in [#3316](https://github.com/JN0V/workline/pull/3316)**,
  which the call is known to leave, is noted too, with no restart. Any
  other silence, but the stall of
  [#3273](https://github.com/JN0V/workline/issues/3273), is a stop it
  should have said.
- **More than 2 stops noted within the 30**: the maintainer looks. It
  makes no candidate by itself.
- **The other bars stand**: 30 answers on DomoticsCore and two other real
  repositories, a pin of 24 hours or more, one night included, and the
  chains.
- **What it costs**: 1.0 ships knowing that it stops at times for nothing,
  about once for 17 merged changes. A stop is said within about 12 hours
  and costs a person one act. The silences the call is known to leave are
  listed in [#3316](https://github.com/JN0V/workline/pull/3316). The
  release notes tell both.

### Superseded where they conflict with this amendment, their text left as written

- [A block that is written is
  noted](#amendment-2026-12-26-a-block-that-is-written-is-noted): "a
  silent stall" and "a defect already noted once, seen again" among what
  starts the 30 again; "the watch stops" at more than 2 blocks noted.
- [Count answers, not days](#amendment-2026-12-23-count-answers-not-days):
  "and no silent stall", and a block that is not justified or a silent
  stall among what restarts the 30 or makes another candidate.
- Both amendments of 2026-12-22, "0 silent stall": only a stop that the
  call should have said, and did not, breaks it.

## The end of the course

1.0.0 is the V1 decision of [phase 5](#phase-5-proof-and-the-v1-decision),
taken by the maintainer on 2026-12-29 on the watch's readings
([#3251](https://github.com/JN0V/workline/issues/3251)). This record ends
with it.

- **It signs the engine and prints the roles**, as [count answers, not
  days](#amendment-2026-12-23-count-answers-not-days) says. 8 of 10 stays
  the goal after it.
- **Two rulings of 2026-12-28 depart from the letter of [the 12-27
  amendment](#amendment-2026-12-27-a-stop-that-is-said-is-noted)**. Both
  are noted, with no restart:
  - [DomoticsCore#170](https://github.com/JN0V/DomoticsCore/issues/170):
    a silence of the call that
    [#3316](https://github.com/JN0V/workline/pull/3316) does not list;
  - [pdf-flatfill#72](https://github.com/JN0V/pdf-flatfill/pull/72): the
    gardening closed its pull request, the maintainer's comment
    unanswered. An independent agent read it as work lost, and said the
    rule can be read the other way.
- **On GitLab, one issue went from issue to `main`**, where [decision
  18](#gitlab-and-g2) and the first 12-22 amendment asked 2 or 3. That bar
  goes on by the maintainer's ruling. On 2026-12-29, on gitlab.com with
  rc.12,
  [#56](https://gitlab.com/JN0V/workline-sandbox/-/issues/56) reached its
  merge request
  [!27](https://gitlab.com/JN0V/workline-sandbox/-/merge_requests/27)
  in about 6 minutes, was reviewed with no finding, and merged on the
  maintainer's yes. Its release notes name the two acts it took:
  - `GITLAB_TOKEN` set (`read_api`, Reporter, scoped to `workline`).
    Without it `workline:propose` reads with the job's token, which
    GitLab refuses on `users/:id` (403): the merge request stops before
    its review, its pipeline green. `workline:merge` alone says the
    verdict is red, and merges nothing;
  - `workline:merge` run again after the yes, since a label starts no
    pipeline there.
- **Left for 1.0.1**: those two acts; `workline setup --hooks no`, which
  removes global hooks already installed and does not say so in its help;
  the causes of the two rulings of 12-28; the three causes of the 12-27
  amendment; and the silences #3316 lists.
- **What 1.0 keeps stable until 2.0** was decided by the maintainer on
  2026-12-28: [the page](../stability.md).
- **The line on workline is not turned on here.**
  [§6](#6-the-line-stops-working-on-workline-until-v1) was written until
  this decision; what the line does on workline after 1.0 is the
  maintainer's next one. Until then workline's configuration, AGENTS.md
  and CONTRIBUTING.md stand as they are.

## Gate log

One dated line per gate: measure, value, pass or fail.

- **G1**, 2026-12-07: scorer against the hand 16 of 20 on the last draw
  (18 asked): fail as written. Passed on [the
  amendment](#amendment-2026-12-07-g1-passes-on-the-scorers-known-error):
  cases 9, 15, 17, 16 (developer, product owner, reviewer, tester);
  spread 0.50 to 0.77 of 10; the scorer's known error about ±1 point.
- **G2**, 2026-12-09: held out, three runs each: developer 4.19,
  product owner 4.44, reviewer 6.47, tester 7.08 (7 asked for each):
  fail ([the course
  re-read](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md)).
  Applied by [the
  amendment](#amendment-2026-12-09-g2-failed-release-now-structure-now).
- **G2 re-gate**, 2026-12-11: held out, three runs each, judge
  `claude:opus`, at `c7d31ce63` (branch `measure/g2-2026-12-11`:
  `main` with the owner's labelled lot of 12-11, less the data-only
  [#2863](https://github.com/JN0V/workline/pull/2863)): developer 7.64
  (the 6 cases left scored after the owner's ruling; among them the
  one [#2829](https://github.com/JN0V/workline/pull/2829) was written
  from, as [the course
  re-read](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/course-to-v1-2026-12/11-re-read-2026-12-09.md)
  records), product owner 7.50, reviewer 7.22, tester 5.32
  (7.08 on 12-09); 7 asked for each. Runs
  [48727624372](https://github.com/JN0V/workline/actions/runs/48727624372),
  [48727600044](https://github.com/JN0V/workline/actions/runs/48727600044),
  [48727588666](https://github.com/JN0V/workline/actions/runs/48727588666),
  [48727612330](https://github.com/JN0V/workline/actions/runs/48727612330).
  The other conditions: reviewer unbridled, yes; product owner
  unbridled, no ([#2759](https://github.com/JN0V/workline/pull/2759)
  still open); the five sentences gone, yes
  ([#2751](https://github.com/JN0V/workline/pull/2751)); 0 blocks
  after a person's answer on DomoticsCore since 12-03, but nothing
  judged there and its pin to 0.104.0 only since 12-10. Fail, on the
  tester.
- **Reference before**, 2026-12-13: no new measure; the "before" of
  each lot is the 12-11 re-gate's runs above, at `c7d31ce63`, their
  150 rows now in `tests/evaluation/results.tsv` as the runs' artifacts
  gave them. Per role, from `go run ./tests/evaluation/summary`:
  developer 7.64 (6 cases), product owner 7.50 (14), reviewer 7.22
  (18), tester 5.32 (12), three runs each. The tester's 11 cases of
  [#2897](https://github.com/JN0V/workline/pull/2897) have no run
  yet: no reference for them.
- **rc.5 held out**, 2026-12-22: three runs each, at `14db96764`, on
  Opus 5.5 at medium: developer 7.81 (10 cases), product owner 6.92 (23),
  reviewer 7.05 (13), tester 8.25 (19). Runs
  [51145079857](https://github.com/JN0V/workline/actions/runs/51145079857),
  [51145055807](https://github.com/JN0V/workline/actions/runs/51145055807),
  [51145062920](https://github.com/JN0V/workline/actions/runs/51145062920),
  [51145071315](https://github.com/JN0V/workline/actions/runs/51145071315).
  A reading, no gate passed: the tester alone is at 8.
- **rc.6 held out**, 2026-12-23: three runs each, at `fabca94e9`, on
  Opus 5.5 at medium: developer 8.37 (10 cases; one play of 30 gave no
  score), product owner 7.28 (23), reviewer 7.31 (13), tester 7.24 (19).
  Runs [51362692801](https://github.com/JN0V/workline/actions/runs/51362692801),
  [51362666849](https://github.com/JN0V/workline/actions/runs/51362666849),
  [51362677179](https://github.com/JN0V/workline/actions/runs/51362677179),
  [51362685117](https://github.com/JN0V/workline/actions/runs/51362685117).
  The tester read 8.25 on rc.5; one more run of rc.5 the same day reads
  7.68 ([51397337679](https://github.com/JN0V/workline/actions/runs/51397337679)):
  not settled. A reading, which holds nothing.
- **1.0 held out**, 2026-12-28, from 20:33 to 22:52 UTC: the developer's and
  the tester's cases played once, at `c729195e`, rc.12's commit: developer 8.5 (10 cases
  with a row), tester 7.81 (19 cases), the fraction of assertions met, as
  the scores above count. Counting only the cases with all assertions met:
  developer 6.0, tester 5.79. Runs
  [52380068352](https://github.com/JN0V/workline/actions/runs/52380068352),
  [52380062697](https://github.com/JN0V/workline/actions/runs/52380062697).
  Before it, the tester read 8.00 on average
  over 6 runs on rc.9's code and 8.29 on one run on rc.10's. The product
  owner's 7.28 and the reviewer's 7.31 stand from rc.6, the reviewer's
  but for the one case whose judge's reference
  [#3306](https://github.com/JN0V/workline/pull/3306) changed. A reading,
  which holds nothing. On 12-28 a docs test that failed printed one
  held-out file's name, and a link in it, to the session that wrote this
  row: it changed no role.
- **Phase 5's guards on rc.12's commit**, 2026-12-29: 3,000 of 3,000
  seeds clean; 0 names on the bypass list of `main`'s ruleset, 0 asked;
  conformance pending 1, 1 or fewer asked; simulator skips `<N>`, 5 or
  fewer asked.
