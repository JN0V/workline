---
sources:
  - tests/simulator/pair_test.go
  - tests/simulator/pair_spec_review_test.go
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

## How a pair runs

- [`pair_test.go`](../../../tests/simulator/pair_test.go): one issue on
  the fake forge, a config, and a scripted agent answering each role's
  calls with its files in order, read by the engine's own reader.
- It ticks the real reconcile (8 h a tick) until the hand-off is
  reached, then asserts. A role asked past its answers fails the pair.
- Answers: [`tests/simulator/pairs/answers/`](../../../tests/simulator/pairs/answers/),
  each file's header naming its real case.

## The first batch: product owner and spec reviewer

On the full chain's config, one issue: the trial copy's #36
(DomoticsCore #146, an MQTT link reported up when it is down), its Need
and Validation the person's, no Scope yet.

| Pair | Hand-off | What it asserts |
|---|---|---|
| `TestPairProductOwnerToSpecReviewer` | product owner → spec reviewer | the reviewer reads in the product owner's step, on the body it wrote; a whole review, nothing open; the issue to the tester |
| `TestPairSpecFindingRewriteClean` | spec reviewer → product owner → spec reviewer | a judged finding on the Scope holds the issue in refine; the product owner's next task holds it; its rewrite in the body; the reviewer clean; the issue to the tester; no third call |
| `TestPairSpecImperfectReviewerDoesNotStall` | the same, the reviewer's second answer imperfect | a finding on the line just taken out, or a finding quoting nothing: dropped, never judged, the issue to the tester |

- No engine bug found by this batch: the chain does not stall on these
  answers.
- Each pair runs in under one second.

## Not covered yet

- The product owner and the person; the product owner to the tester;
  the tester to the developer; the developer and the reviewer on a pull
  request; the merge ([the step 2 plan's other
  pairs](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-12-structure-first-then-the-chain-simulated-then-the-rules-role-by-role)).
- The full chain on DomoticsCore's config, with its gate.
