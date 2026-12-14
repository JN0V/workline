---
sources:
  - roles/developer/code/review.go
  - roles/developer/code/rewrite.go
checked: 7c650fc50
verified: agent:claude-code
---
# The review loop: tests in a round

Part of [a round](review-loop.md#a-round). The tests are the
tester's: the developer never edits a frozen one
([the bounds](bounds.md)).

- **A test the tester rewrote** ([#939](https://github.com/JN0V/workline/issues/939)):
  after an objection, the tester's Draft holds an acceptance test
  otherwise than this branch.
  - **Taken as the tester's record names it**: the round lays it on
    its branch, the agent's worktree holding it, proves it with the
    rest and pushes it.
  - **The record follows**: its start commit moves to the Draft's
    head, so [the bounds](bounds.md) hold the new test.
  - **Not in the record**: never taken, and no round due for it.
- **A finding in a frozen test**: the developer may not change that
  file. The round asks its agent to object to the test at that line,
  the finding as its why; [the tester](../../tester/README.md)
  rewrites it, and the next round takes the rewrite. Its Draft closed:
  nothing to object to, the rounds run out to a person.
- **A test the tester kept** ([#987](https://github.com/JN0V/workline/issues/987)):
  its answer in the objection's thread on its Draft asks the test
  again at the same head. Read in any job: a reply that names
  workline's App by its login alone is known by the App's record on
  the Draft ([#2846](https://github.com/JN0V/workline/issues/2846)).
- **A test finding on code is the developer's**, asked in its round as
  any finding: a unit test of its own code it may write, never a frozen
  one. Nothing is sent to the tester's Draft for it: that routing
  ([#1265](https://github.com/JN0V/workline/issues/1265)) is deleted,
  the reviewer's one reader writing no tests lens any more.
