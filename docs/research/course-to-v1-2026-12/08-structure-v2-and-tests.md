# Structure v2 and the tests

Part 8 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
The structure redrawn after the maintainer's objection (the backlog is the product owner's; merging is not a module of its own), and the test strategy before any move. The maintainer kept this structure.

**Workline tests and structure: independent analysis (origin/main `147bf70ee`)**

## Conclusions

1. **"Nothing in between" is wrong by count, right by content.** The middle layer is the biggest one: 2,536 conformance cases. What is missing is narrower: no test feeds one role's real output to the next role, and none follows a pull request from open to merged.
2. **"The simulator does not work" is wrong.** It passes on main (37 of 37 recent pushes, 335 s). It is narrow: 3 of 9 roles, one issue per trace, and the test harness does the merging. All seven named defects sit outside it.
3. **The thesis would catch about 5 of 7 named defects**, but only with a wider simulator. More example tests alone will not: half the recent fixes were inside modules that already had tests.
4. **Merge belongs to neither the committer nor the developer.** The backlog is only half the product owner's.
5. **Tests first, moves second.** Seam tests and a wider simulator are the safety net for any restructure.

## 1. The pyramid as it is

| Layer | Size | Runs | CI time |
|---|---|---|---|
| Package tests | about 1,440 test functions, of 1,691 in 642 files | one package, fake forge inside `forge` | under 25 s each, except `cmd` 70 s and `defaults/ci/github` 148 s |
| Conformance | 2,536 cases, 1 pending | the real binary on a scripted repository, a forge in a JSON file, a fake agent | 392 s |
| Simulator | 51 traces, 14 pending; 100 seeds per pull request, 1,000 nightly | the line in process over many ticks, with properties checked each tick | 335 s |
| Evaluation | 60 cases, 982 result rows | a real agent, on demand | last large run 11-26 (201 rows) |

- **Conformance by kind:** 1,134 cases run one role; 465 run an event's whole line (reconcile 161, issue 136, merge-request 119); 215 `develop`; 195 `follow` (the merge policy); 181 tester checks.
- **Its limit:** each case starts from a forge state written by hand. Only 220 chain two runs, almost always the same command again. None runs role A, then role B on what A wrote.
- **Simulator line:** `issue: [product-owner, tester, developer]`. It has no reviewer, documentalist, committer, gates, merge policy, person's label or comment, quota, or second issue.
- **Simulator upkeep:** nightly seeds failed 12 of 17 nights. Three of the last four simulator fixes changed only the simulator's own checker.
- **Thin spots:** product-owner code has 10 tests for 2,970 lines; `kit/devmark` has 7 for 1,209; the developer has 4 evaluation cases and the product owner 5.

**Seams with no test:**
- A documentalist block reaching the developer's round: one rule of all is handled ([#2696](https://github.com/JN0V/workline/issues/2696)).
- The merge's hold against a role's "round due": two predicates, never compared ([#2669](https://github.com/JN0V/workline/issues/2669)).
- `readyBelow` against `waits`: each has a unit test, their agreement has none ([#2708](https://github.com/JN0V/workline/issues/2708)).
- Merging main in against the cause of the red ([#2697](https://github.com/JN0V/workline/issues/2697)).
- `Wakes` against `BacklogDue` for an issue with no state ([#2707](https://github.com/JN0V/workline/issues/2707)).
- The App installation quota against the tick: I found no model of it, by grep only.

## 2. The thesis against real failures

| Defect | Would catch it |
|---|---|
| 4 pull requests deadlocked on `checked-not-ancestor` | Root cause is agent behaviour ([#2636](https://github.com/JN0V/workline/issues/2636)): evaluation only. The silent loop ([#2696](https://github.com/JN0V/workline/issues/2696)): a pair test |
| main merged 11 times, no effect ([#2697](https://github.com/JN0V/workline/issues/2697)) | Simulator, once it covers pull requests ("no act repeated without effect") |
| Urgent issue with no state off the line ([#2707](https://github.com/JN0V/workline/issues/2707)) | Simulator with several issues and a person's answer |
| Ready 22 against limit 10 ([#2708](https://github.com/JN0V/workline/issues/2708)) | A property test inside `line`; not a seam between modules |
| Half a send-back followed | No deterministic test; a real-agent evaluation |
| App quota exhausted twice | No deterministic test; a live forge check |
| Owner comments holding pull requests ([#2669](https://github.com/JN0V/workline/issues/2669), [#2670](https://github.com/JN0V/workline/issues/2670)) | A pair test: merge hold against round due |

- **Share of the seven:** unit 1, pair 2, wider simulator 2, no deterministic test 2. Today's simulator: 0.
- **Last 32 fix commits**, classed from subjects and touched paths:
  - 16 inside one module or role that already had tests;
  - 6 at a seam;
  - 4 live CI or forge;
  - 4 the simulator's own upkeep;
  - 1 ordering across items, 1 docs.

**Where the owner is right:**
- The seams are real and untested, and they are what held the line. Memory notes for 12-03 record 9 of 18 developer pull requests waiting on unheard send-backs.
- A global check on chaining is the right top layer.

**Where he is wrong:**
- Testing each module "well" adds little. Half the fixes were in tested modules; the input was missing, not the layer.
- Example tests catch only what their author imagined. Only invariants and real replayed inputs catch the rest, and that layer is the narrowest.
- About 2 in 7 defects need a real agent or a real forge.

## 3. Merge and backlog

**Merge today:** `workline follow`, about 4,050 lines in `internal/engine`, no agent. It reads the person's label, the head's verdict and the protected files. It then turns on the forge's auto-merge; the forge merges.

- **Not the developer:** a builder accepting its own work breaks principle 6.
- **Not the committer:** ADR-0042's research weighed this and rejected it ("judging a message is not accepting a change").
- **Right owner:** nobody's role. It is the line's exit: the person's yes, the roles' verdicts, the forge's merge.
- **Where the owner is half right:** keeping a branch current (merging main in, conflicts) is the author's job. [#2697](https://github.com/JN0V/workline/issues/2697) is the engine doing it blind.

**Backlog today:** `internal/backlog` (11,843 lines) holds two things.

- **The product owner's acts** (refine, ready, close, split, order). The role proposes them; `engine/backlog.go` applies them with the write token. These are the product owner's, as he says.
- **Every role's words about an issue:** state labels, the state comment, `Said`, `Proof`, kinds, sizes. Nine developer files, eight tester and six reviewer files import them. These belong to the line.

`internal/sample` follows the same pattern: it is the auditor's code under a neutral name.

## 4. Structure v2: six units, not ten

```
cmd/workline/      one file per command
internal/
  base/      shared words, no I/O (clock, paths, verdict, labels, marks)
  forge/     GitHub, GitLab, local, fake
  checks/    fixed checks, no AI (gates, linters, packs, protected files)
  runner/    runs one role once (contract, agent, judge, inputs, apply, report)
  line/      carries work from role to role
    states/    who is due (routing, tick, stall, wake, limits)
    issue/     the issue's record               <- backlog, shared half
    request/   a pull request kept mergeable    <- engine uptodate, settle, lostchecks
    landing/   yes + verdicts -> forge merges   <- engine merge, follow, queue, hold
  machine/   doctor, hooks, setup
roles/<name>/      prompt and own checks
  product-owner/code/acts   <- backlog acts, engine/backlog.go
  auditor/code              <- sample
tests/  seams/  conformance/  simulator/  evaluation/
```

- **Imports go down only:** `base`, then `forge` and `checks`, then `runner`, then `line`. Roles import `base`, `forge`, `checks`, the runner's contract and `line/issue`. Only `cmd` and `tests` import roles.
- `guards` becomes `checks`; `audit`, `merge` and `backlog` disappear as top-level names.
- **Unsure:** `engine` and `line` use the act types about 35 times, so moving the acts needs a spike. I did not measure the split.

## 5. Test strategy

| Layer | What | Fakes | Budget |
|---|---|---|---|
| Unit | pure decisions, as tables and properties | none | under 30 s |
| Seams (new, `tests/seams/`) | role A's real output read by B | fake forge, fake agent, in process | under 60 s |
| Conformance | one case per defect, as today | as today | about 6 min |
| Simulator | the whole line, invariants | scripted person, fake auto-merge, quota | 6 min per pull request, seeds nightly |
| Evaluation | judgement | real agent | nightly, changed roles only |
| Live forge | what the fake assumes | a sandbox repository | nightly |

**Seam tests first:**
1. Every state the merge holds has a round due or a named person ([#2669](https://github.com/JN0V/workline/issues/2669), [#2670](https://github.com/JN0V/workline/issues/2670)).
2. Every blocking rule a role emits on a changed file is asked in the developer's round ([#2696](https://github.com/JN0V/workline/issues/2696)).
3. One Ready count for `readyBelow`, `waits` and the tick, over random states ([#2708](https://github.com/JN0V/workline/issues/2708)).
4. Main merged into a red request: same findings, no second merge ([#2697](https://github.com/JN0V/workline/issues/2697)).
5. Every open issue, in any label mix, is due, waiting on someone named, or done ([#2707](https://github.com/JN0V/workline/issues/2707)).
6. Each mark written by a role is read back by its readers, with colour codes, quoted markers and leading prose.
7. The tester's real output (renamed, dropped tests) taken by the developer.
8. One forge suite run on the fake, GitHub and GitLab. The simulator already has to date labels itself because the fake does not.

**The simulator must add:** the merge-request event and `follow`, several issues at once, scripted person events, the quota, and the December incidents as traces.

**What this will not catch:**
- Agent judgement: add evaluation cases for half-followed send-backs and the `checked` chore.
- Live forge behaviour and quota: a nightly sandbox run.

**Two weeks:**
- Days 1-3: seams 1-5, red first; they reproduce open issues.
- Days 4-7: the wider simulator and December traces.
- Days 8-10: fixes against the red, plus evaluation cases.
- Days 11-14: the import table, then the `backlog` split. `line/landing` moves only if the line is quiet.

## Unsure

- Fix classes come from subjects and paths; I did not read the diffs.
- Timings are from CI run 47268492530; I ran nothing locally.
- The half send-back has no issue I could find; I classed it from your description.

Files read, in an export of `origin/main`: `tests/simulator/sim_test.go`, `tests/simulator/pending.txt`, `docs/spec/conformance.md`, `docs/adr/0042-the-engine-merges-by-the-projects-policy.md`, `docs/research/merging.md`, `internal/backlog/backlog.go`.

---

Previous: [Structure and consolidation](07-structure-and-consolidation.md) · [Index](../course-to-v1-2026-12.md) · Next: [The four roles scored, 2026-12-04](09-scores-2026-12-04.md)
