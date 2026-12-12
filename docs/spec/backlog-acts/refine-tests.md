---
type: reference
sources: [internal/line/issue/record/proof.go, roles/product-owner/code/acts/verification.go, internal/line/issue/record/spec.go, internal/base/worktext/headings.go, roles/tester/code/write.go]
status: draft
checked: 2264e21a
verified: agent:claude-code
---
# How a refined issue is proved

Part of [Refining to ready](refine.md): a proof kind picked where no test is possible, and the tester's Verification.

## No test possible: a proof kind picked

The tester found no test possible and sent the issue back to refine
([ADR-0059](../../adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#4-a-proof-kind-not-always-a-new-test)):

```yaml
- ready: {issue: 12, why: "Only the README's words change.", proof: {kind: docs-checks, reason: "The documentalist's checks prove it."}}
```

- **Read once**: the tester's reason, recorded with `none`, is given in
  the task until read (`no-test` in the state, its digest).
- **`ready` with `proof`** picks the kind in place of new tests:
  `existing-suite`, `docs-checks`, or `flaky-n-of-n` with its `test` (and
  `runs`). The issue goes to ready, not to its tests; the kind is kept
  in its state, `answers` naming the tester's word. The developer takes
  it while that word is the tester's last (`backlog.ReadProof`).
- **Refused**: a `proof` where the tester did not find none
  (`proof-not-asked`), with no reason, an unknown kind, a flaky test
  unnamed (`proof-reason-missing`, `proof-kind-unknown`,
  `proof-test-missing`).
- **Or back to its tests**: the role rewrites what keeps a test from
  being written — its Scope, its own Validation draft
  ([#1053](https://github.com/JN0V/workline/issues/1053)) — or asks; a
  `ready` with no proof beside that rewrite goes to
  `workline:needs-tests`.
- **Or back unchanged, once**
  ([#1053](https://github.com/JN0V/workline/issues/1053)): the reason
  is the tester's own — code missing from its task, a run that failed —
  not the issue's. `ready` with `retest: true` sends it to its tests as
  it stands; the state keeps the word it answers, with the body the
  tester read (`retest`, `backlog.RetestKey`), and the tester asks its
  agent again (`backlog.Retested`). The tester's next
  "no test possible" is recorded `retried`: a second retest is refused
  (`retest-spent`), as is one beside a `proof` (`retest-with-proof`) or
  with no "no test possible" to answer (`retest-not-asked`). On a text
  rewritten since the tester read it, or by a refine of the same run,
  it is a plain `ready`.

```yaml
- ready: {issue: 12, retest: true, why: "The tester lacked the counter's code, not a scenario."}
```

- **Never back unchanged otherwise**
  ([#815](https://github.com/JN0V/workline/issues/815)): the tester's
  record holds the digest of the body it read. While the body is that
  one, no kind picked and no retest sent (`backlog.NoTestStands`), a
  `ready` with no proof is refused (`no-test-unanswered`) unless a refine of the same
  run rewrites it; neither the spec review nor `workline:accepted`
  moves it. Left with nothing, the issue is said on it
  (`no-test-waits`), and the line moves it to `workline:blocked`, the
  tester's reason said (`no-test-unsettled`,
  [routing](../routing.md#the-line-of-states)). An older record with no digest holds nothing back:
  the tester's next word records one.
- **With no agent**, a person of the project comments `proof: <kind> —
  why` after the tester's comment (`backlog.PersonsPick`): the engine
  does that `ready`, whatever the role's mode, as their yes.

## The tester's Verification

How the work is proved is the tester's, as a human tester writes the
test plan ([ADR-0066](../../adr/0066-a-role-mirrors-a-human-role-ai-first-where-code-is-rigid.md),
[#1261](https://github.com/JN0V/workline/issues/1261)):

- **The product owner writes none**: a `verification` in its `refine` or
  a `split` child is left out (`work.Testers`); ready never waits for one.
- **The tester writes it** once its tests are proved red and linted, by
  the engine, not its agent (intention `verification`, `tester.testPlan`):
  each scenario, the test that proves it, or why none can. It is
  marked `<!-- workline:verification=tester -->`, below the line, and its
  comment on the issue says it wrote it.
- **Its own is rewritten** at its next tests, and so is one the product
  owner wrote before, as its state's `wrote` records it, unedited
  (`backlog.TestersToWrite`). **A person's is kept** word for word
  (`backlog.WithVerification`). When that text names not every test,
  the tester's comment says the tests prove it another way, naming each.
- **A reviewer's finding on it is the tester's**: it holds nothing from
  ready (`SpecReview.Testers`), it clears the spec as no finding would
  (`backlog.SpecCleared`: the engine's ready with no agent), it spends no
  round of the review, its rounds spent it is no person's, the product
  owner is not given it, and the tester's task quotes it
  (`backlog.SpecForTester`).
- **No tester routed, no Verification**: the product owner's ready puts
  `workline:ready` straight on, with no `needs-tests` step; the issue is
  built without one. Route the tester to have it written.
