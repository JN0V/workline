---
sources:
  - tests/simulator/pair_test.go
  - tests/simulator/pair_spec_review_test.go
  - tests/simulator/pair_tester_test.go
  - tests/simulator/pair_review_test.go
  - tests/simulator/pair_merge_test.go
  - tests/simulator/sim_test.go
  - tests/simulator/agent_test.go
  - tests/simulator/person_test.go
  - tests/simulator/chain_config_test.go
  - tests/simulator/pairs/answers
checked: d59c845ae
verified: agent:claude-code
---
# The chain simulated, pair by pair (2026-12-13)

Step 2 of [ADR-0078's amendment of
2026-12-12](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role):
tests run the roles through the real engine, the agents replaced by
scripted answers, first by pairs of roles. This page keeps the
maintainer's decisions on how, and what each batch of pairs covers.

## The maintainer's decisions (2026-12-13)

1. **Where pairs live**: in [`tests/simulator/`](../../../tests/simulator/),
   files `pair_*_test.go`, on the simulator's world (its C++ fixture,
   fake forge, in-process engine).
2. **Which chain**: both.
   - **The full chain** is DomoticsCore's routing, copied once
     ([`chain_config_test.go`](../../../tests/simulator/chain_config_test.go)),
     plus at least one gate (lint, static analysis or security). An
     issue: product owner, spec reviewer, tester, developer. A pull
     request: committer, documentalist, the gates, tester, reviewer.
   - **Pairs** test one hand-off, on a smaller config when it is enough.
   - Not everything every time: pairs on each pull request, the full
     chain less often (nightly).
3. **A red pair** is `t.Skip("red: #n")` naming one open issue per bug,
   as [`tests/seams/`](../../../tests/seams/) do; never a pending list
   line. Both pending lists are to be replaced by skips with issues
   ([#2889](https://github.com/JN0V/workline/issues/2889)).
4. **The fake agents' answers** (reviewer, documentalist, committer and
   the rest) are rebuilt synthetically from real cases seen
   (DomoticsCore's runs, the trial copy), clean and imperfect, fixed per
   test, then enriched when a case is found uncovered. Each answer file
   says which real case it comes from.
5. **The four red seams**
   ([#2696](https://github.com/JN0V/workline/issues/2696),
   [#2697](https://github.com/JN0V/workline/issues/2697),
   [#2707](https://github.com/JN0V/workline/issues/2707),
   [#2708](https://github.com/JN0V/workline/issues/2708)) are fixed
   during step 2, each proven by its pair.
6. **A red test whose cause step 3's simplification will remove**
   (decided later on 2026-12-13): fix it now the simplified way (step
   3's change pulled forward), or postpone it to step 3 with a skip and
   an issue. Never patch code step 3 will delete; steps 2 and 3 may
   overlap. Step 3's rows are [the inventory per
   role](../structure-v2-rules-2026-12/inventory.md).
   - So no pair asserts as correct a behaviour a row marks **delete**
     or **to the prompt**: the first batch counts the product owner's
     and the reviewer's calls, never the judge's (R12, R13), and
     asserts outcomes only where a finding's quote decides (R14).

## How a pair runs

- [`pair_test.go`](../../../tests/simulator/pair_test.go): one issue on
  the fake forge, a config, and a scripted agent answering each role's
  calls with its files in order, read by the engine's own reader.
- It ticks the real reconcile (8 h a tick) until the hand-off is
  reached, then asserts. A role asked past its answers fails the pair.
- Answers: [`tests/simulator/pairs/answers/`](../../../tests/simulator/pairs/answers/),
  each file's header naming its real case, or saying it is invented
  where no real case shows it yet.

## The first batch: product owner and spec reviewer

On the full chain's config, one issue: the trial copy's #36
([DomoticsCore #146](https://github.com/JN0V/DomoticsCore/issues/146),
an MQTT link reported up when it is down), its Need and Validation the
person's, no Scope yet. Its real answers are in
[`traces/answers/trial-36/`](../../../tests/simulator/traces/answers/trial-36/):
the reviewer's finding there took the HomeAssistant file out of the
Scope, which the second pair replays.

| Pair | Hand-off | What it asserts |
|---|---|---|
| `TestPairProductOwnerToSpecReviewer` | product owner → spec reviewer | the reviewer reads in the product owner's step, on the body it wrote; a whole review, nothing open; the issue to the tester |
| `TestPairSpecFindingRewriteClean` | spec reviewer → product owner → spec reviewer | a finding on the Scope holds the issue in refine; the product owner's next task holds it; its rewrite in the body; the reviewer clean; the issue to the tester; no third call of either |
| `TestPairSpecStaleFindingDoesNotStall` | the same, the reviewer's second answer a finding on the line just taken out | the issue reaches the tester; the product owner asked again at most once, with the finding |
| `TestPairSpecLackReachesProductOwner` | spec reviewer → product owner, a finding on what the spec lacks, with no quote | step 3's expectation: the finding reaches the product owner's task. Skipped, red on [#2890](https://github.com/JN0V/workline/issues/2890) |
| `TestPairChainConfigLoads` | none | the chain's routing and gate read as the engine reads them |

- No new engine bug: the chain does not stall on these answers.
- The no-quote finding is dropped today as quoting no cause: that is
  inventory R14's rule, marked to the prompt ("exempt what the spec
  lacks"), kept until step 3's reviewer lot
  ([#2890](https://github.com/JN0V/workline/issues/2890)).
- Each pair runs in under one second.

## The second batch: from the tester to Done

On the full chain's config, one issue: the trial copy's #18
([DomoticsCore #160](https://github.com/JN0V/DomoticsCore/issues/160),
an event bus whose subscription numbers repeat once its counter wraps).
The fixture's `EventBus.h` has the bug: the trial's Wrap test, rewritten
for it, fails on the base and passes on the fix. Its real answers are in
[`traces/answers/trial-18/`](../../../tests/simulator/traces/answers/trial-18/).

| Pair | Hand-off | What it asserts |
|---|---|---|
| `TestPairProductOwnerToTester` | product owner → tester | the tester's task holds both scenarios; its Wrap test on its Draft, which refers to the issue without closing it; the issue ready |
| `TestPairTesterAnswerAsKeptDoesNotStall` | the same, the tester's answer as the trial kept it (no `covers` for Normal use) | the issue still reaches the developer, the tester asked at most twice |
| `TestPairTesterToDeveloper` | tester → developer | the developer's branch starts from the tester's; the test unchanged on it; the fix on it; its pull request closes the issue, out of Draft, its proof green |
| `TestPairDeveloperReviewerDeveloper` | developer → reviewer → developer | the reviewer blocks a fix the frozen test passes (0 handed out after the wrap); the person's yes on that head arms nothing; a round is due, its task holds the block; a new head, the test unchanged; the reviewer clean |
| `TestPairReviewPassPersonMergeDone` | reviewer pass → person → merge → Done | the documentalist never blocks (the maintainer's decision of 2026-12-13: it informs); nothing arms before the person's label; their label arms auto-merge; the merge closes the issue; the push to main closes the tester's Draft and takes the line's labels off |

- The pairs run CI's jobs on a pull request themselves: the
  merge-request line on a checkout of each new head, its verdict kept
  (`follow --verdict`), each review round due
  (`workline develop --merge-request`), `follow` on a push to main.
- The simulator's own line has the reviewer on its pull requests now,
  its findings blocking as DomoticsCore's: it answers clean and takes no
  turn of the seeded script, as the judge. Its step must pass on an
  accepted head, and a passed head must arm auto-merge: a reviewer that
  blocked every pull request fails the traces.
### What the second batch leaves out, and what it found

- Not asserted, as step 3 changes them: the reader's answer form
  (inventory R1), how a scenario with no new test is declared (T3, T10),
  the judge's calls (R12, R13), the engine merging the base into a
  request (E20: the maintainer decided on 2026-12-13 that the developer
  keeps its branch current).
- No new engine bug found. Two things the harness had to do as CI does:
  run the merge-request line on a checkout of the head (on main's tree
  the tester reads its test as deleted), and tend Done on the push to
  main, not in the reconcile.
- The fake forge's commits are dated 2026-01-03 while the clock is in
  December: the reconcile reports the pull request "stalled, head
  unmoved for 333 days". Not asserted; the forge's dates are step 2's
  clock gap.
- Each pair runs in 7 to 35 seconds (the C++ suites, the real engine).

## Not covered yet

- The product owner and the person.
- The developer keeping its branch current when main moves under its
  pull request.
- The tester's objection on a test that does not fit (hand-off 11).
- The full chain on DomoticsCore's config, one issue to Done in one run,
  then two at once; seeds with the reviewer's answer kinds.
