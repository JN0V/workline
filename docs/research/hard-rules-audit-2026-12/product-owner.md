# Product owner: the hard-coded rules on its judgement and output

Part of [the hard-coded rules on each role, audited](README.md) (2026-12-08), read only at `origin/main` `d6ed7459e`. The rules one by one: [A, the answer re-judged by a string test](product-owner-answer.md); [B and C, what the role may do, and what to keep](product-owner-acts.md).

## Summary

1. Audit on `origin/main` at `d6ed7459e`, by reading only: no replay, no agent call.
2. The surface is about 141 coded refusals in `internal/backlog/` (the lines `return "<rule>", <reason>` in its non-test Go, `git grep -E 'return "[a-z][a-z0-9-]*", '`: 141 lines, 96 rule codes; a few may not be refusals), about 25 silent rewrites, a 4,666-word instruction and 404 conformance cases for this role.
3. The pattern: the role answers, then the engine re-judges the answer with string tests and puts its own reason in place of the role's.
4. PR [#2759](https://github.com/JN0V/workline/pull/2759) changes what the role reads, not these output rules; it scored 3.56 against 4.48, with the same zeros in both (dc-175, wl-1773, wl-2377, wl-2444, wl-2512).
5. PR [#2791](https://github.com/JN0V/workline/pull/2791) removes `code-first` only; PR [#2751](https://github.com/JN0V/workline/pull/2751) rewords "drafted nothing" and "lacks Need" but, as far as its description says, keeps the block.
6. **Delete**: the hold on a Validation without the words Given/When/Then (`scenarios-unread`), the product owner's twin of the tester's keyword checks.
7. **Delete**: `splitStance`, which decides whether a person "asked a split" by the English word "split" and two lists of negation and doubt words.
8. **Delete**: the block of an issue the role read and added nothing to ("drafted nothing" on 27 issues; wl-2377).
9. **Delete**: the kind-only light read, which can answer nothing but a label; dc-175 is unreachable by construction.
10. **Loosen**: exact `## Need` / `## Validation` / `## Scope` headings (wl-2317), the 40% word-overlap drop, the exact-text "asked before" match, and the refusal of a `ready` while "its question waits" (wl-2444, [#2790](https://github.com/JN0V/workline/issues/2790)).
11. **Loosen**: let the role propose a corrected text or a number on a person's section, where today it can only ask (wl-1549, wl-1773, wl-2512, wl-2188, wl-2317).
12. **Loosen**: allow a `close` as "not worth doing" as a proposal only, the person's label deciding (dc-175).
13. **Keep**: quotes found again, a person's values standing, outsider rules, the obsolete-closing delay and judge, spec review, the tester's "no test" protocol, graph facts.
14. Top 5 by ceiling on the held-out score (15 cases, 0.67 of 10 each): fewer homework questions (up to 2.7), the role's `ready` standing (0.7 to 1.3), real triage (0.67), no block for "nothing to add" (0.67), sections read as a person reads them (0.33).
15. Least sure: wl-2377's zero in the arm is unexplained, `answer-unwritten` was taken out of [#2791](https://github.com/JN0V/workline/pull/2791) by the owner himself, and the gain of line 11 is partly the role's own judgement.

All `file:line` are on `origin/main` at `d6ed7459e`.

## How to read this

- **Read**: `roles/product-owner/` (role.yaml, prompts, code), `internal/backlog/` (where every act is checked), `internal/line/` (what the line does with a read that wrote nothing), `internal/work/` (headings, scenarios, Scope paths).
- **Also read**: the 15 held-out cases and their points (`tests/evaluation/heldout/reference.yaml`), the conformance cases under `tests/conformance/cases/product-owner/`, PRs [#2759](https://github.com/JN0V/workline/pull/2759), [#2791](https://github.com/JN0V/workline/pull/2791), [#2751](https://github.com/JN0V/workline/pull/2751), issues [#2785](https://github.com/JN0V/workline/issues/2785), [#2790](https://github.com/JN0V/workline/issues/2790).
- **Evidence**: where a rule is tied to a held-out miss, it comes from the case's points and recorded output, or from a replay already told in a PR (cited). Otherwise it is marked "unsure".
- **Not read in full**: the about 141 refusals were listed by `grep`; I read `check`, `checkRefining`, `Decide` and the files cited below, not every line of `internal/backlog/`.

## What the open pull requests already remove (not re-proposed)

| PR | Removes | Leaves |
|---|---|---|
| [#2759](https://github.com/JN0V/workline/pull/2759) (arm, Draft) | For an agent that reads: the code picking in `Pre` is bypassed and 8 issues a call become 1. At merge: `askOf`, `writeCode`, `writeFolders`, `needed`, `fits`, `issues-per-run`, `code-lines-max`, `code-bytes-max`; in `internal/backlog`: `codeFirst`, `given`, `covered`, `scopeRead`, `scopeUnread`, `needs-code`; the kind's light read. | Every output rule below. The light read is kept when a run has no issue to read (its "known gaps"). The engine's task sentences. Comments still cut. |
| [#2791](https://github.com/JN0V/workline/pull/2791) | `code-first`: an `ask` beside a `sources` in one run is now asked. `ask-waits-for-the-code` becomes `ask-beside-its-sources`; `ask-not-held-for-code-not-named` goes. | `answer-unwritten` (split out, [#2785](https://github.com/JN0V/workline/issues/2785)) and `not-ready: question waits` ([#2790](https://github.com/JN0V/workline/issues/2790)). |
| [#2751](https://github.com/JN0V/workline/pull/2751) (Draft) | Rewords "drafted nothing" and "lacks Need" as facts. | The move to Blocked, as far as its description says (I did not read its diff). |

That the arm's shared zeros hinge on output and prompt rules is my inference, not a measure.

## The rules

- [A. Rules that re-judge the role's answer by a string test](product-owner-answer.md): A1 to A10.
- [B. Rules on what the role may do at all; C. Rules to keep as they are](product-owner-acts.md): B1 to B8, C1 to C15.

## Table

| Rule | Where | Recommendation | Confidence |
|---|---|---|---|
| A1 `scenarios-unread` | `backlog/scenarios.go:32`, `backlog.go:2612` | DELETE the hold | high |
| A2 exact headings | `work/work.go:186`, `backlog.go:3277`, `:2600` | LOOSEN | high / medium |
| A3 `splitStance` | `backlog.go:4116-4172` | DELETE | high |
| A4 `repeated` 40% | `backlog/repeat.go:19`, `backlog.go:2677` | LOOSEN to prompt | medium-high |
| A5 `asked-before` | `backlog.go:3400-3504` | LOOSEN to prompt | medium |
| A6 `answer-unwritten` | `backlog/ledger.go:184` | LOOSEN to a finding (ask the owner first) | medium |
| A7 `not-ready` question waits | `backlog.go:2590`, `assume.go:97` | LOOSEN | medium-high |
| A8 "drafted nothing" block | `line/states.go:460`, `line/unrefined.go:162` | DELETE the block | high / medium |
| A9 Scope lines cut | `backlog.go:2408-2463` | KEEP check, LOOSEN response | medium |
| A10 links, closed marks | `backlog.go:2735` | KEEP | high |
| B1 kind's light read | `role.yaml:25`, `tasks/kind.md`, `code/kinds.go` | DELETE | high |
| B2 `close-reason` | `backlog.go:1924`, `policy.md:4` | LOOSEN (proposed only) | medium-high |
| B3 a person's sections ask-only | `backlog.go:2564`, `instruction.md:166-173` | LOOSEN (propose a correction) | medium |
| B4 threshold: ask | `instruction.md:92-95`, `:222` | LOOSEN (propose a number) | medium-high |
| B5 split rules | `role.yaml:131`, `backlog.go:2765-2866` | LOOSEN to propose; keep form checks | low-medium |
| B6 caps | `role.yaml:119-133`, `backlog.go:1308` | KEEP guardrails; DELETE dead caps after [#2759](https://github.com/JN0V/workline/pull/2759) | medium |
| B7 comments cut | `code/productowner.go:50-53` | LOOSEN | medium |
| B8 form lines | `instruction.md:72`, `:180`, `:185`, `:190` | LOOSEN | medium |
| C1-C15 | group C | KEEP | high; C11, C15 unsure |

## Top 5 by expected gain

Held-out arithmetic: 15 cases, 0.67 of 10 each; baseline 4.48. The figures are ceilings; each needs a replay of 3 runs.

1. **Stop the homework questions** (B3 + B4): `wl-1549`, `wl-1773`, `wl-2512`, half of `wl-2188`, half of `wl-2317`. Up to 4 cases, 2.7 of 10; how much of it a rule change wins is not known.
2. **Let the role's `ready` stand** (A7, A6, A1): `wl-2444`, and `wl-2551` on the line. 0.7 to 1.3 of 10, plus fewer days waiting on a person.
3. **Triage for real** (B1 + B2): `dc-175`, 0.67 of 10, unreachable today whatever the model.
4. **No block for "nothing to add"** (A8): `wl-2377`, 0.67 of 10; the largest live effect, on the Blocked column.
5. **Sections read as a person reads them** (A2): `wl-2317` `[sections-once]`, 0.33 of 10.

Human-likeness with no held-out case: A3, A4, A5. Items 3 and 5 are small and mechanical, 2 and 4 delete code, and 1 is a prompt change that needs the careful replay.

## Conformance cases each change deletes or rewrites

`tests/conformance/pending.txt` holds 3 lines today; none of the below adds one. All names are under `product-owner/` unless prefixed.

| Change | Delete | Rewrite |
|---|---|---|
| A1 | `ready-prose-validation-held`, `scenarios-unread-own-told-once` | `scenarios-unread-own-rewritten`, `ready-unnamed-scenarios-go-to-tests`, `ready-bold-scenario-lines-go-to-tests`, `issue-event-reads-a-new-import` |
| A2 | none | `routing/item-not-ready-names-the-heading-written`, `ready-reads-a-persons-text-on-top`, `refine-adds-missing-sections`; one new case for bold labels |
| A3 | none (unit tests of `splitStance` only) | `routing/size-split-*`, to check |
| A4 | `each-thing-said-once`, `repeated-percent-max-is-a-setting` | `description-rewritten-plain` |
| A5 | `same-question-not-asked-twice`, `same-question-in-a-block-not-asked-twice`, `asked-before-left-out-refine-kept`, `asked-before-not-said-when-dropped` | none |
| A6 | `ready-held-for-an-unwritten-answer`, `ready-held-when-its-refine-writes-nothing`, `ready-taken-after-its-hold` | none |
| A7 | `feature-ready-held-by-an-earlier-question` | `feature-asked-at-enterprising-not-ready`, `drafts-held-from-a-ready-while-its-question-waits`, `feature-body-edit-answers-its-question` |
| A8 | `routing/state-refine-unrefined-blocked-past-retries`, `-same-code`, `-due-again`, `-read-again`, `role-text-on-top-blocked-for-a-need` | `routing/revisit-refine-*` (5), `nothing-proposed-said-on-the-issue`, `need-on-top-not-blocked-for-a-need`, `silent-line-goes-once-complete` |
| A9 | none | `scope-paths-found-or-marked-new`, `scope-keeps-a-build-output`, `scope-files-taken-from-its-text`, `routing/scope-ask-widening-dropped-stays-blocked` |
| B1 | `kind-light-read-labels-the-backlog`, `kind-light-read-within-its-cap`, `kind-light-read-leaves-a-persons-kind` | `kind-full-read-corrects-its-own-guess` |
| B2 | none | `never-not-planned`, `obsolete-said-when-off` |
| B3 | none | `refine-keeps-a-persons-section`, `refine-asks-for-a-persons-validation`, `task-says-whose-sections` |
| B5 | `split-too-big-unasked` | `split-not-twice`, `split-capped`, `routing/size-split-off-by-the-project` |
| B6 | `capped-ask-asked-at-the-next-run` | `settings-mode-keeps-the-max` |

The names for A3 and B5 come from file names and `grep`, not from reading each case: check before a pull request lists them.

## Where I am unsure

- Every "hinges on" is read from points and recorded outputs, except [#2791](https://github.com/JN0V/workline/pull/2791)'s replays (`code-first`), [#2785](https://github.com/JN0V/workline/issues/2785) (`answer-unwritten`) and [#2790](https://github.com/JN0V/workline/issues/2790) (`not-ready`).
- `wl-2377` scores 0 in the arm too, where `needs-code` no longer applies; its cause there is unknown to me.
- B3 and gain 1 mix a rule with the role's own judgement; the share a rule change wins is a guess.
- A6 is listed for the owner's decision, not as agreed.
- I searched the forge by sentence for 16 rules. Most `info` findings live in job logs I did not read, so a count of 0 means "not on an issue", not "never fired".
