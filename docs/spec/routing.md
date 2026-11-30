---
sources: [internal/routing/routing.go#Load, defaults/routing.yaml#events]
checked: 2b0c1d8b
verified: agent:claude-code
---
# Routing — v1 (draft)

Who works next is decided by a file, not by a model. Routing reads an event and
the state of the work, and names the roles and gates to run, in order. It is a
pure function: same inputs, same answer, no AI.

Each part has its own page, judged against its own sources:

- [Work starts from a clear need](routing-need.md): the four sections an
  item needs before it is built, and where its state lives.
- [The line](routing-line.md): the events, their steps in order, the
  handoffs, and each run's moment: on a forge, a draft, a release, a merge
  queue, main after a merge, each step's seconds.
- [The line of states](routing-states.md): an issue's state wakes one role,
  and the record kept once a state.
- [Waits and the reconciler](routing-reconciler.md): a blocked issue read
  again, a parent told as its parts close, room in the next state,
  staleness, a bug not reproduced, and the reconciler.
- [The reviewer, opt-in](routing-opt-in.md): the reviewer, the tester and
  the developer, added to a project's line.

## Not in this version

Which
act runs at which moment, decided: [ADR-0050](../adr/0050-each-act-has-its-moment-and-a-wait-budget.md).
