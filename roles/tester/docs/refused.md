---
sources:
  - roles/tester/code/write.go#Post
  - roles/tester/code/said.go#refuseIssue
  - roles/tester/code/said.go#refusePost
  - roles/tester/code/said.go#sayBlock
  - roles/tester/code/write.go#toMend
  - roles/tester/code/notrun.go#notRun
  - roles/tester/code/covers.go#guardsOf
  - internal/base/verdict/outcome.go#machineKinds
checked: d6ed7459e
verified: agent:claude-code
---
# When the tester refuses an issue

Part of [the hand-over](hand-over.md).

An issue it does not take is refused before any agent is asked
([which](written.md)). The refusal is written on the issue too
([ADR-0059](../../../docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md#1-every-refusal-claim-wait-or-block-is-on-the-issue)):

- **One comment of the tester's**, edited on each refusal: why, and
  what comes next.
- **Its own tests refused too**: a test green on the base beside a red
  one, a scenario with no test: asked again first, told which, three times at most
  in the run; still refused, said
  in the same comment, the run blocks. In
  `workline:needs-tests`, the line then blocks the issue, `workline:blocked`,
  the reason in its comment
  ([routing](../../../docs/spec/routing.md#once-a-state-the-record)).
- **No test written**, the agent's answer read and no kind named: no
  test possible, its notes the reason, handed over to the developer as
  [`none`](proof-kinds.md#a-proof-kind-not-always-a-new-test) does
  ([#794](https://github.com/JN0V/workline/issues/794)).
- **No reason, no answer**: an agent that names no kind, writes no
  test and gives no reason, or stops at its turn cap first, did no
  work: asked again, three times at most, then `no-test-written`, a machine error the
  line retries, never "no test possible"
  ([#1194](https://github.com/JN0V/workline/issues/1194),
  [one run](../../../docs/spec/role-contract.md#one-run)).
- **A scenario kept as today** ("as today", "unchanged"): never
  refused for a test green on the base when its covers entry says
  "kept as today": that test is its guard, green there as it must be
  ([#2164](https://github.com/JN0V/workline/issues/2164)). One that
  names an existing test instead is kept as written, listed under No
  new test for the reviewer's tests lens.
- **An answer that does not read** (a list item indented one space
  too far): asked again with the reader's error, three times at most;
  still unreadable, refused and said, no fifth call
  ([#761](https://github.com/JN0V/workline/issues/761)); prose before
  the list is skipped and said, text there that holds a kind's key
  never cut off: it may be a test. A `file:` beside a
  patch naming its own file is read
  ([#1148](https://github.com/JN0V/workline/issues/1148),
  [one run](../../../docs/spec/role-contract.md#one-run)).
- **A test the project's runner skips** (a suite its `test_filter`
  does not list), or a patch that does not apply: asked again in the
  run with the reason, the file and the filter named, three times at
  most; then the run blocks
  ([#1149](https://github.com/JN0V/workline/issues/1149)).
- **Asked again, it sends what changes**: the file it mends, whole,
  laid over its answer refused, a file it withdraws sent with an empty
  content; the rest kept as it gave it
  ([`re-ask: delta`](../../../docs/spec/role-contract.md#one-run)).
- **Not a job's log alone**: a person on the issue sees why no Draft
  came.

## Already true today?

- **Every test of a feature green on the base**: asked again once,
  told which.
- **Sent green again, or guards alone declared so, with the tester's
  note** that the base already does it: no Draft, no merge request,
  its green tests not pushed. The issue goes back to the product owner,
  told "the tester says it is already true today", the tester's words
  and the green tests said
  ([ADR-0078 §2](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
  It picks `existing-suite`, naming them, or rewrites the scenarios so a
  test fails today. Never handed on as passed.
- **With no such note**: it blocks, as a test green on the base does;
  the engine never says it for the tester.
- **A bug's tests all green**: [not reproduced](proof-kinds.md#a-bug-not-reproduced).
