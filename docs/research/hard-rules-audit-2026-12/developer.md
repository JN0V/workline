# Developer: every hard-coded rule on its judgement or output

Part of [the hard-coded rules on each role, audited](README.md) (2026-12-08), read only at `origin/main` `d6ed7459e`. The rules one by one: [the inventory](developer-rules.md).

## Summary

1. Audit on `origin/main` at `d6ed7459e`: 7,615 lines of non-test Go in `roles/developer/code/` (20 files; `cat $(git ls-tree -r --name-only d6ed7459e roles/developer/code | grep '\.go$' | grep -v _test.go) | wc -l`; the run first wrote 8,616), 49 lines of prompt, 280 conformance cases, 11 held-out cases (8 scored).
2. I inventoried about 40 rules: roughly 18 KEEP, 19 LOOSEN, 2 DELETE.
3. The developer is the least keyword-ridden role: about half its rules are facts or safety (proof, guarded files, frozen tests, caps). The rigid half is the review round.
4. Held-out points are craft points (a test exists, docs in line, no word list in Go). Almost no engine rule gives or takes a point directly, so expect little score movement from rule removal alone; the gain is in send-backs and blocked issues.
5. The owner's own send-backs (wl-2714 `[no-code-rule]`, wl-2690 `[no-prompt-in-go]`) punish what this role's code does: about 110 lines of prompt as Go strings and word regexps on its agent's prose.
6. Phase 2 (PR [#2769](https://github.com/JN0V/workline/pull/2769) on [#2751](https://github.com/JN0V/workline/pull/2751)) already removes the `Not done` / `Not tried` regexps, `For a person:` title matching, the "dispute" sentence and the fixed stub list. It leaves `tryWords` and makes every `left.yaml` item keep the issue open.
7. Top 1 (C2): tests-lens findings are routed to the tester and the developer is told "Write no test for them". A human writes the missing unit test; 4 of 11 held-out cases carry an "is there a test" point.
8. Top 2 (A4, D5, C4): a refused file's diff is thrown away, no code waits 24 h, and one failed try blocks for a person. Hand the patch over as a suggestion, let the agent say "cannot", and retry once otherwise ([#2392](https://github.com/JN0V/workline/issues/2392), [#2721](https://github.com/JN0V/workline/pull/2721)).
9. Top 3 (B9, B8): a five-whys note with six whys, over 1,500 characters or an unknown kind refuses the whole answer, fix included. An objection that misnames its scenario is silently not posted. Never refuse for form.
10. Top 4 (B4, B3): a try counts only if its paragraph opens on `Tried`/`Ran`/`Run`; otherwise the engine writes "Not tried" in the developer's name. `InertText` breaks every "fix"/"close" word in notes, even with no issue number after it.
11. Top 5 (C1, C8, G): nits and minor warnings are hidden ("not asked, leave them"); show them as optional when a round runs anyway, and move judgement sentences from Go to the prompt files.
12. Smaller sure fixes: one note cut at 4,000 bytes; a new script lands non-executable and binaries are refused; `policy.md` duplicates the instruction; `tests/conformance/pending.txt` is hard-coded in role code; the instruction ("write it all the same: refused") contradicts the task ("Never… reverted").
13. Conformance impact: about 4 cases deleted (the test-finding routing) and about 20 rewritten; they are named per change in the report.
14. Unsure: there are no firing counts (verdict findings live in run logs, not comments); C2 and B8 need the tester's side; the checklist was never measured held out; `internal/engine/merge.go` was not read rule by rule.

Paths are relative to the repository; `dev/` stands for `roles/developer/code/`.

## How to read this

- **Rule**: the engine refuses, rewrites, holds, downgrades, retries or checks the developer's answer by a fixed test, or a prompt line mandates or forbids mechanically.
- **Human test**: would a competent human developer follow it, and would a colleague reject the work for breaking it?
- **KEEP**: a fact only the engine can prove, safety, or a real loss. **LOOSEN**: to guidance, a warning, or a field the agent fills. **DELETE**: the rule goes.
- **Held-out caution**: I read the points in `tests/evaluation/heldout/reference.yaml` to see what hinges on a rule. Nobody should write prompt text from these remarks; the set is sealed (ADR-0078 §1).

## What phase 2 already removes (not re-proposed)

Diff `origin/main...origin/feat/developer-phase2-arm`, developer part: 18 files, +480 −416.

| Removed or changed | Where on main |
|---|---|
| `notDoneWords`, `notRunWords`, `tryWord`, `notRunPhrase`, `saysNotRun`, `partLeft`, `namesScenario`, `namesAny`, `scenariosLine`, `notDone`: `Closes` or `Part of` read from prose | `dev/pullrequest.go:367-466`, `:599-610` |
| `Bounds.ForPerson`, `forPerson`: issues found by the title prefix `For a person:` | `dev/bounds.go:67-70`, `:117-135` |
| Prompt: "`Not done: **By zero**, why`", whole name, bolded; "a paragraph opening on `Not tried:`" | `roles/developer/prompts/instruction.md:3-7`, `:35-38` |
| "the reviewer and the developer do not agree, a dispute" replaced by the round counts | `dev/review.go:758`, disputedOff in dev/testfindings.go (both deleted since) |
| `claudeStubs`, the fixed stub list; every new empty root file is removed instead | `internal/agent/claude.go:274-310` |
| Added: `.workline/left.yaml` with a `to` field, items sent once on the issue | `dev/asks.go` (new), `dev/words.go` |

Left open by the arm itself: every `left.yaml` item keeps the issue open; an empty root file written on purpose (`.nojekyll`) is removed as a stub.

## The rules

- [The inventory](developer-rules.md): A, bounds; B, what it may say; C, the review round; D, proof and caps; E, the pick; F, the pull request's text; G, prompt lines; H, merge policy.

## Table

| # | Rule | Where | Rec. | Conf. |
|---|---|---|---|---|
| A1 | gate and CI files refused | `dev/bounds.go:204,370` | KEEP | high |
| A2 | steering files; linked pages with no CODEOWNERS | `dev/bounds.go:374`, `internal/steer/steer.go:20` | KEEP / LOOSEN linked pages | medium |
| A3 | frozen tests read-only | `dev/bounds.go:376` | KEEP | high |
| A4 | refused diff thrown away; prompt contradiction | `dev/bounds.go:632`, `dev/developer.go:877` | LOOSEN | high |
| A5 | text only, mode 644 | `dev/worktree.go:69,104`, `internal/engine/engine.go:3835` | LOOSEN | medium |
| A6 | unreadable patch refused | `dev/bounds.go:647` | KEEP | high |
| A7 | `beyond.yaml` reasons | `dev/words.go:32` | KEEP list, LOOSEN file | low |
| A8 | merge round fence, one try | `dev/conflict.go:344,383,452` | LOOSEN, KEEP markers | medium |
| A9 | bounds on the pull request | `dev/prbounds.go` | KEEP | high |
| B1 | one note, 4,000 bytes | `dev/bounds.go:42,690-707` | LOOSEN | high |
| B2 | other comments, labels, merges | `dev/bounds.go:669,710` | KEEP | high |
| B3 | "fix", "close" broken everywhere | `internal/kit/devmark/inert.go:10` | LOOSEN | high |
| B4 | tries by opening keyword | `dev/pullrequest.go:330,344` | DELETE | high |
| B5 | closing words YAML, "unread" | `internal/agent/closing.go:23`, `dev/words.go:38` | KEEP parse, LOOSEN words | medium |
| B6 | summary form, computed type | `dev/pullrequest.go:65`, `dev/subject.go:31-66` | KEEP check, LOOSEN type | medium |
| B7 | round commit subject | `dev/subject.go:180` | LOOSEN | low |
| B8 | objection scenario and kind | `dev/bounds.go:672-683` | LOOSEN | medium |
| B9 | five whys form refuses | `dev/review.go:880-888`, `internal/whys/whys.go:55` | LOOSEN | high |
| B10 | a note a finding | `dev/review.go:709` | KEEP | high |
| C1 | nits never asked | `internal/kit/devmark/review.go:135`, `dev/review.go:701` | LOOSEN | medium |
| C2 | test findings to the tester | `dev/testfindings.go:34,78,177` | LOOSEN | medium |
| C3 | red on green not pushed | `dev/review.go:977` | KEEP | high |
| C4 | no fix once: blocked | `dev/review.go:1041,1050,1055` | LOOSEN | medium |
| C5 | round ceilings | `dev/review.go:317` | KEEP | high |
| C6 | same failure twice | `dev/review.go:1371` | KEEP | high |
| C7 | unreached round | `dev/review.go:869` | KEEP | high |
| C8 | judgement in the round's task | `dev/review.go:679,704-709` | LOOSEN (move) | medium |
| D1 | ready only when green | `dev/pullrequest.go:126` | KEEP | high |
| D2 | the proof; `pending.txt` path | `dev/proof.go:71,236` | KEEP; path to a setting | high |
| D3 | build broken, asked again | `dev/developer.go:907` | KEEP | high |
| D4 | caps | `role.yaml:74-82` | KEEP | high |
| D5 | no code: 24 h | `dev/developer.go:885`, `dev/said.go:79` | LOOSEN | medium |
| D6 | token backstop | `internal/line/backstop.go:35` | KEEP | high |
| E | the pick | `dev/developer.go:362-374` | KEEP | high |
| F1 | every left item keeps it open | `dev/pullrequest.go:160` | LOOSEN | medium |
| F2 | tests in a commit apart | `dev/pullrequest.go:115` | KEEP | high |
| G | "never that test", "changes least" | `instruction.md:26-32` | LOOSEN | low-medium |
| G | `policy.md` duplicate | `roles/developer/prompts/policy.md` | DELETE | high |
| G | prompt in Go | `dev/developer.go:627-725`, `dev/review.go:630-715` | LOOSEN (move) | medium |
| H | merge policy classes | `internal/engine/merge.go` | KEEP | high |

## Top 5 changes, by expected gain

1. **The developer answers test findings itself (C2).**
   - Gain: up to 4 held-out "is there a test" points where the run is a round; the "tester says needless, reviewer blocks, person" dead end goes.
   - Deleted: `round-sends-a-test-finding-to-the-tester`, `round-asks-no-test-finding-sent-before`, `round-blocks-on-a-test-finding-held-needless`, `round-five-test-findings-not-blocked`.
   - Rewritten: `round-splits-code-and-test-findings`, `round-five-blocks-on-code-sends-tests`, and the tester's cases reading kind `missing` (not listed).
2. **Refused work handed over as a patch; "cannot" goes to its owner at once (A4, D5, C4).**
   - Gain: human-likeness and tokens ([#2392](https://github.com/JN0V/workline/issues/2392), [#2721](https://github.com/JN0V/workline/pull/2721)). No held-out point reads it directly.
   - Rewritten: `refused-at-apply-sent-to-a-person`, `left-for-a-person-said-on-top`, `scope-person-only-path-part-of`, `stale-no-code-claim-left-to-line`, `no-code-claim-holds-no-scope`, `round-holding-a-check-wrong-blocks`, `round-undoing-green-blocks`, `round-objecting-again-on-a-finding-blocks`.
3. **Five whys and objections never refused for form (B9, B8).**
   - Rewritten: `round-three-five-whys`, `round-three-edited-then-failed-refused`, `objection-names-no-scenario-held`, `objection-names-a-declared-test`.
4. **Tries from a field (B4); closing words broken only before an issue number (B3).**
   - Gain: the last keyword regexp on the developer's prose goes; the reviewer reads true `## Tried` lines ([#2366](https://github.com/JN0V/workline/pull/2366)).
   - Rewritten: `round-rewrites-its-description`, `green-draft-ready-description`, `not-done-closing-words-inert`.
5. **The round shows the whole review (C1); judgement lines leave the Go code (C8, G).**
   - Rewritten: `skips-nits` (second half) and every case matching the task's text (not counted).

## Where I am unsure

- **No firing counts.** `gh search` found no trace of `five-whys-unreadable`, `not-text`, `subject-refused` or `green-kept` in comments; examples are conformance cases written with the rule.
- **The held-out link is indirect.** The replay scores the diff; only C2, the prompt lines and the stubs touch points.
- **C2 and B8 need the tester's side**; read with the tester's audit.
- **A2 without CODEOWNERS and A5** rest on reading the code, not on a seen loss.
- **The checklist (G)**: my LOOSEN marks are opinion on one case each.
- **Not read rule by rule**: `internal/engine/merge.go` and `internal/line/localreview.go`.
