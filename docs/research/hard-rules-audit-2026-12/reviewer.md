# Reviewer: inventory of hard-coded rules

Part of [the hard-coded rules on each role, audited](README.md) (2026-12-08), read only at `origin/main` `d6ed7459e`. The rules one by one: [B to D, what stays after PR [#2760](https://github.com/JN0V/workline/pull/2760)](reviewer-rules.md).

## Summary

1. Base `origin/main` at `d6ed7459e`; the phase-2 arm `feat/reviewer-one-reader` at `62667dcad` (PR [#2760](https://github.com/JN0V/workline/pull/2760)); 28 rules still stand once it merges: KEEP 10, LOOSEN 9, DELETE 8, 1 for the owner (counted from the table below; the run first wrote KEEP 9, LOOSEN 10).
2. PR [#2760](https://github.com/JN0V/workline/pull/2760) already removes most rules on a change: lens turns, 5 commits a push, parts, finder floor, quote-or-drop, per-scenario answers, a judge per finding, the 10/3/3 caps, 8 lens prompts, 207 cases. Not re-proposed.
3. What stays rigid falls in four groups: what the reader is not shown, how its answer is parsed, rules that silence it, and the spec review.
4. **Answer envelope (R9)**: the answer must be a YAML list, contain `BLOCK`/`WARN` lines or the literal `no blocking defect`, and is asked once. The PR's last measure lost 3 of 51 case runs to it, each scored 0.
5. **Author's text cut at 80 lines (R7)**: the owner's own audit charges held-out `wl-2725` to it (80 of 162 lines shown).
6. **Ignored files cut from the reader's diff (R1)**: docs edited beside code are not shown or named. `wl-2706` and `wl-2726` plausibly hinge on it; inferred, not replayed.
7. **Issue filtered by six headings and 160 lines (R8)**; other roles' comments, the tester's answer included, are hidden from the reader (R12).
8. **`internal-code` regexp blocks and withholds the whole review (R4)**: no agent is asked until a comment is reworded. Real misfires: [#1191](https://github.com/JN0V/workline/issues/1191), [#1777](https://github.com/JN0V/workline/issues/1777), [#1040](https://github.com/JN0V/workline/issues/1040).
9. **`bug-story` word list and `long-comment` over 8 lines (R5, R6)**: the reviewer's own checks on keywords, the kind the maintainer named. After [#2760](https://github.com/JN0V/workline/pull/2760) nobody judges the guess; delete both.
10. **Spec review is untouched by [#2760](https://github.com/JN0V/workline/pull/2760)**: four fixed lenses, a quote found verbatim or the finding is dropped, a finder floor, a judge per finding, a code picker.
11. **`answeredInSpec` (S5)** deletes a finding when a line starts with the scenario's name: a judgement by string match, in the reviewer's name.
12. KEEP: record of heads read, a block standing until re-read, draft wait, release bumps and moves, `ai-findings`, spec rounds and queue caps, "no readable answer is no review", config refusals.
13. Top 5: (1) read the answer as text and ask once more; (2) show the whole change, description and issue; (3) mechanical rules never withhold the review, two deleted; (4) one reader for the spec; (5) reader sees the roles' answers, `weigh.go` and the "do not agree" sentence go.
14. One prompt line to decide with a measure: "a check the Verification asks that was not run … never a hold" contradicts the diagnosis's own [#2366](https://github.com/JN0V/workline/pull/2366) example; held-out pulls both ways (`wl-2721`, `wl-2728`). I read the points, so I should not word it.
15. Limits: `git log -S` lands on the move commit [#1978](https://github.com/JN0V/workline/pull/1978), so origins are the issues the code cites (titles checked); held-out links and gains are estimates; `lines.go`, `resolve.go`, `diff.go`, `reach.go` were read by header only.

Every `file:line` is on `origin/main` at `d6ed7459e` unless it says "(PR)", which means `62667dcad`. Paths without a folder are under `roles/reviewer/code/`; `role.yaml` and `prompts/` are under `roles/reviewer/`.

**The 2026-12-07 guidance** is one bullet in ADR-0078 (`docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md:562`): "rules and points are flexible first, restricted only when sure. Role rules are too strict as they stand ('castrating')". There is no separate amendment of that title on `origin/main`.

## A. What PR #2760 already removes (not re-proposed)

| Rule on `main` | Where | What it does |
|---|---|---|
| One lens a push, in turn | `role.yaml:89-90`, `reviewer.go:908` | Only one of seven lenses reads each push. |
| Five commits a push | `role.yaml:95`, `once.go:27`, rule `commits-left` | Warning lenses read at most 5 new commits. |
| A change read in parts | `role.yaml:103-112`, `parts.go`, `reviewer.go:1214` | Split in shares; past `parts-max` nobody is asked. |
| Finder floor on a change | `role.yaml:137`, `reviewer.go:1087,1254,1262` | "Look for at least N candidates". |
| Quote found again or dropped | `reviewer.go:1759-1905`, rules `finding-unfounded`, `finding-misquoted` | A cause not found verbatim is dropped (nit) or sent to a judge (important). |
| Claim quoted or dropped | `reviewer.go:1789-1797` | A claims finding must quote the author's words. |
| Lens named or dropped | `reviewer.go:1560-1572` | A finding naming a lens not asked is dropped. |
| Each scenario answered one by one | `intent.go:162-172`, `376-480`, rules `scenario-unshown`, `scenario-no-test`, `scenario-unasked` | Code and a test quoted per scenario; silence becomes an Important. |
| A judge per finding | `reviewer.go:1663`, `2222-2262`, `once.go:235`, `reads.go:165-193` | Every Important re-asked; its "no" must quote lines found again. |
| Caps on what is shown | `reviewer.go:1626-1660`, `role.yaml:101-102,173` | 10 findings, 3 questions, 3 issues; nits outside thrown away. |
| `severity: nit` lens | `reviewer.go:2276` | Simplicity can never block. |
| Comments lens asked on a word guess | `rules.go:124`, `reviewer.go:1354-1380` | Asked only when `story-words` matches. |
| `## Unproven` fed to the tests lens | `unproven.go:49-76`, `reviewer.go:477` | Bullets under a heading become mandatory Importants. |
| Verifier in shadow | `verify.go:109-113`, `229-298` | Replaced by the reader being the review. |
| 8 lens prompts | `prompts/lenses/` | Each with its own "never/only" lines. |
| Kept-behaviour question | `kept.go:27-64` | Nobody asks it on the branch (the PR lists it as open). |

Left behind although no change reaches it: the scenario code in `intent.go`, `weigh.go`, `KEEP`/`DROP`/`dropPoint`, `unprovenOf`.

## The rules

- [B. Rules that remain on a change after [#2760](https://github.com/JN0V/workline/pull/2760); C. The spec review; D. Engine and other roles acting on the reviewer's output](reviewer-rules.md).

## Table

| # | Rule | Where | Recommendation | Confidence |
|---|---|---|---|---|
| R1 | Ignored files cut from the reader's diff | `role.yaml:78`, `reviewer.go:585`, `verify.go:91` (PR) | LOOSEN | high |
| R2 | Ignored files only: nobody asked | `reviewer.go:317`, `797` | KEEP | medium |
| R3 | Release bumps, moves not read | `reviewer.go:585-643` | KEEP | high |
| R4 | `internal-code` blocks and withholds the review | `rules.go:154`, `reviewer.go:349`, `427` | LOOSEN | high |
| R5 | `long-comment`, 8 lines | `rules.go:131` | DELETE | medium-high |
| R6 | `bug-story` word list | `rules.go:89-127` | DELETE | high |
| R7 | Author's text cut at 80 lines | `intent.go:291-314` | DELETE | high |
| R8 | Issue filtered by heading, 160 lines | `intent.go:93-150` | LOOSEN | medium |
| R9 | Answer envelope, mandatory phrase, one ask | `claude.go:506`, `verify.go:146-182`, `engine.go:3936` | LOOSEN | high |
| R10 | Block warns under `ai-findings: warn` | `role.yaml:122` | KEEP | high |
| R11 | Block stands until re-read | `record.go:254`, `verify.go:40-69` | KEEP | high |
| R12 | Roles' comments hidden | `intent.go:246-248` | LOOSEN | medium |
| R13 | "None needed" regexps, weigh, dispute | `reviewmark.go:43,56`, `weigh.go`, `testfindings.go` | DELETE later | medium-high |
| R14 | Draft not read | `reviewer.go:823-877` | KEEP | high |
| R15 | Diff cut at 1500 lines | `verify.go:98` | KEEP | medium |
| R16 | Headings lifted by text | `intent.go:59-88`, `unproven.go:49` | DELETE | medium |
| R17 | No agent: said, passes | `reviewer.go:450` | KEEP | high |
| R18 | The record | `reviewer.go:360-392` | KEEP | high |
| R19a | "unrun Verification never a hold" | `tasks/verify.md` (PR) | LOOSEN | medium-low |
| R19b | No question, no outside issue | `tasks/verify.md` (PR) | Ask the owner | low |
| S1 | Four fixed spec lenses | `spec.go:196-262` | LOOSEN | medium |
| S2 | Spec quote or dropped | `spec.go:379-396` | LOOSEN | medium-high |
| S3 | Judge per spec finding | `reviewer.go:1663` | DELETE with S1 | medium |
| S4 | Finder floor on a spec | `spec.go:229-237` | DELETE | medium-high |
| S5 | "Answered" by regexp | `spec.go:433-511` | DELETE | high / medium |
| S6 | Rounds, queue, budgets | `specforge.go:193-273` | KEEP | medium |
| S7 | Questions capped | `reviewer.go:1590`, `1632` | KEEP | medium |
| S8 | `seen` in 25 words | `prompts/instruction.md` | LOOSEN | medium |

## Top 5 changes, with the conformance cases each touches

All assume [#2760](https://github.com/JN0V/workline/pull/2760) merges first.

**1. Read the reader's answer as text and ask once more (R9).**
- Gain: about +0.3 of 10 from the 3 lost case runs, and less spread (run 3 was 3.53 against 5.00 and 5.88). The PR names this as its next fix.
- Rewrite: `reviewer/reader-no-answer-is-no-review` (two asks), `reader-no-answer-read-again-on-the-next-run`; check `engine/agent-retry-not-past-the-wait`.
- Add: prose around the lines; warnings alone with no closing phrase.

**2. Show the whole change, description and issue (R1, R7, R8, R15).**
- Gain: roughly +0.5 to +1 of 10 if `wl-2725`, `wl-2706` and `wl-2726` convert. Inferred; needs a replay.
- Add: `reader-is-shown-the-docs-the-change-edits`. `docs-only-asks-nobody` stays. No surviving case asserts the two cuts.

**3. Mechanical rules never withhold the review; two deleted (R4, R5, R6).**
- Gain: human-likeness; no more red pull requests with no review.
- Delete: `long-comment-block-reported`, `bug-story-warns-without-ai`.
- Rewrite: `ticket-code-in-comment`, `rule-at-block-still-holds-the-review`, `run-on-ready-held-by-a-rule-owes-every-lens`, `rules-block-still-comments`, `rule-set-to-warn-without-ai-passes-the-line`.
- Keep only if `RulesOn` stays: `tester/write-reviewer-rule-asked-again`, `developer/round-asks-a-rule-in-a-frozen-test`.

**4. One reader for the spec (S1 to S5).**
- Gain: none on the reviewer's held-out score (all 17 cases are change reviews). On the line: fewer rounds with the product owner, no over-budget holds ([#2296](https://github.com/JN0V/workline/issues/2296), [#2551](https://github.com/JN0V/workline/issues/2551)). Needs its own arm and cases.
- Delete: `spec-quote-not-found-dropped`, `spec-naming-no-code-contradicted-not-asked`, `spec-contradicted-judge-reads-the-code`, `spec-capitalised-words-name-no-code`, `spec-fenced-quote-names-no-prose-word`, `spec-long-file-named-its-function-shown`; the five `picker-*` only if no other role's picker needs them.
- Rewrite: most of the remaining `spec-*` cases that script lens answers.
- Keep: `spec-sixth-round-asks-a-person`, `spec-rest-read-at-the-next-run`, `spec-stop-*`, `spec-record-*`, `spec-verification-*`.

**5. The reader sees the roles' answers; weigh and dispute go (R12, R13).**
- Gain: human-likeness; one engine-written judgement sentence less; about 370 lines of `weigh.go`.
- Delete: the 8 `reviewer/tester-none-needed-*`. Check the developer's cases on disputed test findings (not listed here).
- Add: `reader-is-given-the-testers-answer`.

## Where I am unsure

- How much of `intent.go`, `once.go` and `record.go` is truly dead after [#2760](https://github.com/JN0V/workline/pull/2760): from reading calls, not from a tool.
- R1: the reader may find changed docs through Grep on its own; then the gain is small.
- R13: how many open pull requests still carry a `tests` block decides when it can go.
- S1 to S5: by analogy with the change's arm only.
- "(PR)" line numbers move with each push to the branch.
