---
title: "The line mentions a person in its records, so a mention no longer means 'you are needed'"
kind: bug
source: https://github.com/JN0V/workline/issues/2143 (the body the tester read on 2026-11-25, less its check on a sandbox, which a round's local forge cannot do)
---
## Need

A maintainer who filters notifications on "mentioned" gets the line's records as well as its questions, and cannot tell which of them need the maintainer.

## Steps to reproduce

1. On a repository the line runs on, accept a pull request with `workline:accepted` as JN0V.
2. Push one more commit to its branch.
3. Read workline's comment "workline took `workline:accepted` off: … was pushed after @JN0V accepted this merge request".

## Expected

The comment names JN0V and notifies nobody. Only a question to JN0V mentions them.

## Actual

GitHub notifies JN0V as mentioned. On the last 50 issues and 50 pull requests of two repositories, 27 visible lines mention JN0V with no question:

- 16 "a person, @JN0V"
- 9 "Accepted by @JN0V"
- 2 "took `workline:accepted` off"

## Validation

- **A record names, never calls:** Given a head pushed after JN0V's `workline:accepted`, When workline takes the label off and comments, Then the comment names JN0V and sends no mention notification.
- **The developer's record names the person:** Given the developer's record of a round that waits on a person, When it is posted, Then it names the person with no mention.
- **A question still calls:** Given the product owner asks the issue author a question, When it is posted, Then it starts with a mention of that author.

---

## Scope

- `internal/engine/merge.go`, `internal/engine/candidate.go`, `internal/engine/demote.go`, `internal/engine/routine.go`: the "by @…" lines (merge.go "took … off" and "read whole by"; candidate.go "labelled … by", "Refused by"; demote.go "closed by"; routine.go).
- `roles/developer/code/review.go`: "a person, " + where, and the author mention near line 539.
- `internal/backlog/ledger.go`, `internal/backlog/backlog.go`, `internal/backlog/assume.go`: "Accepted by", "Answered by". `Ask` and the proposal keep their mention.
- Reuse the mention-defusing helper `inert` in `internal/report/gates.go` (unexported today, so it may need to move to a shared package).
