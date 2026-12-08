# Reviewer: the rules that stay after PR #2760

The rules of [the reviewer's audit](reviewer.md), one by one, read only at `origin/main` `d6ed7459e` on 2026-12-08. Every `file:line` is on `origin/main` at `d6ed7459e` unless it says "(PR)", which means `62667dcad`. Paths without a folder are under `roles/reviewer/code/`; `role.yaml` and `prompts/` are under `roles/reviewer/`.

## B. Rules that remain on a change after #2760

### R1. Ignored files are cut out of the reader's diff — LOOSEN (high)
- **Where**: `role.yaml:78`, `reviewer.go:585-605`; the diff is built from those files only, `verify.go:91-92` (PR).
- **What**: on a change touching code and docs, the task shows the code hunks only; nothing names the docs that changed.
- **Fires**: workline's config ignores `docs/**` and `roles/*/docs/**`, so a pull request editing `roles/<role>/docs/status.md` beside Go shows the Go only.
- **Why added**: [#124](https://github.com/JN0V/workline/pull/124); docs are the documentalist's, and lenses had no tools.
- **Human test**: no reviewer skips the prose half of a pull request.
- **Held-out**: plausibly `wl-2706` [missing-anchor], `wl-2726`, `wl-2714`. Inferred.
- **Do**: keep `ignore` only for "a change of nothing else asks nobody"; otherwise give the whole diff or name the ignored files.

### R2. A change of ignored files only asks nobody — KEEP (medium)
- `reviewer.go:317-319`, `797`; case `reviewer/docs-only-asks-nobody`. A division of work between roles and a real saving.

### R3. Release bumps and pure moves are not read — KEEP (high)
- `reviewer.go:585-643`; [#384](https://github.com/JN0V/workline/issues/384), [#358](https://github.com/JN0V/workline/issues/358). Facts git proves.

### R4. `internal-code` blocks, and the reader is then not asked — LOOSEN (high)
- **Where**: `rules.go:154-161`, `reviewer.go:349`, `427-431`; pattern `\b[A-Z]{1,4}(-NEW)?-[0-9]+\b` (`roles/committer/role.yaml:43`).
- **Fires**: `reviewer/ticket-code-in-comment`; `reviewer/rule-at-block-still-holds-the-review` (`agent-calls: 0`).
- **Real misfires**: [#1191](https://github.com/JN0V/workline/issues/1191) and [#1777](https://github.com/JN0V/workline/issues/1777) (workline's own CI templates blocked on `ADR-0044`, 83 findings); [#1040](https://github.com/JN0V/workline/issues/1040) (`// LO-4: …` in a frozen test "blocks forever").
- **Human test**: a reviewer makes that remark in the same pass as the real review; nobody refuses to read until a comment is reworded.
- **Do**: delete `rulesHold`; default the rule to a warning or hand matches to the reader.

### R5. `long-comment`, over 8 lines — DELETE (medium-high)
- `rules.go:131-135`, `role.yaml:113`; case `reviewer/long-comment-block-reported`.
- The research note reports [#2685](https://github.com/JN0V/workline/pull/2685)'s review holding "only comment-length findings" while 10 stray dotfiles sat at the root.

### R6. `bug-story` word list — DELETE (high)
- `rules.go:89-127`, `role.yaml:117` (`used to`, `the bug was`, `previously`).
- [#1257](https://github.com/JN0V/workline/issues/1257): `// returns the previously saved value` was blocked on one word.
- After [#2760](https://github.com/JN0V/workline/pull/2760) no lens judges the guess, yet it still warns on every match.

### R7. The author's text is cut at 80 lines — DELETE, or a far guardrail (high)
- **Where**: `role.yaml:170`, `intent.go:291-314`.
- **Fires**: held-out reference for `wl-2725`: "the engine cut the author's text to 80 of 162 lines … hiding the author's admissions".
- **Human test**: a reviewer reads the whole description; "Left out" and "Not tried" sit at the bottom.
- Keep the trailer stripping (`intent.go:273`): a fact.

### R8. The issue is filtered by heading and cut at 160 lines — LOOSEN (medium)
- `intent.go:93-113`, `141-150`, `role.yaml:177`. Only Need, Example, Steps, Validation, Verification, Scope are shown; several issues share the cap.
- The reader has no forge access: what is not pasted, it cannot read.
- No logged misfire found; the mechanism is certain.

### R9. The reader's answer must come in an exact envelope — LOOSEN (high)
- **Where**:
  - `internal/agent/claude.go:506-551`: a YAML list of allowed kinds, else invalid.
  - `verify.go:146-150`: only lines starting `KEEP`, `DROP`, `BLOCK` count (`WARN` too on the PR).
  - `verify.go:152-153`: none of those and no literal `no blocking defect` means "refused".
  - `verify.go:170-182` (`noPoint`): `BLOCK none` read as no point, by a word test.
  - `internal/engine/engine.go:3936`: asked "once, never again".
- **Fires**: the PR's measure, 3 of 51 case runs `blocked-external` on a note that was not valid YAML (`wl-2725` run 2, `wl-2685` and `wl-2690` run 3). [#2793](https://github.com/JN0V/workline/issues/2793) (open) and [#2582](https://github.com/JN0V/workline/issues/2582) are the same family.
- **Human test**: a maintainer who writes "BLOCK foo.go:12 — …" then a sentence has reviewed the change.
- **Do**: read the lines from the raw answer; drop the mandatory phrase; ask once more when nothing reads; keep "nothing readable is no review, never a pass"; delete `KEEP`/`DROP`.

### R10. A reader's block warns under `ai-findings: warn` — KEEP (high)
- `role.yaml:122`, `reviewer.go:2490-2495` (PR). The owner's decision of 2026-12-08, said in the summary.
- Oddity for later: the switch is spelled with lens names that no longer exist.

### R11. A block stands until read again; the same head is not read twice — KEEP (high)
- `record.go:254`, `verify.go:40-69`, `reviewer.go:411-425`.
- [#2736](https://github.com/JN0V/workline/issues/2736) was the misfire (named on `wl-2716`, `wl-2724`, `wl-2726`), fixed by [#2752](https://github.com/JN0V/workline/pull/2752) and carried by the PR.

### R12. Other roles' comments are hidden from the reader — LOOSEN (medium)
- `intent.go:246-248`. The PR lists the consequence as open: the tester's "none needed" is never seen.
- **Human test**: a reviewer reads the whole thread, colleagues included.
- **Do**: show them marked by role; cap by recency, said.

### R13. The tester's "none needed": regexps, a weighing judge, a dispute — DELETE after transition (medium-high)
- `internal/kit/reviewmark/reviewmark.go:43,56`, `weigh.go`, `roles/developer/code/testfindings.go:27-39`, `175-222`.
- The reader's findings never carry the lens `tests`, so nothing new is routed, weighed or disputed.
- "The reviewer and the tester do not agree" is an engine-written judgement (ADR-0078 §2).

### R14. A draft is not read — KEEP (high)
- `reviewer.go:823-877`. The "every lens owed/retried" bookkeeping (`879-906`) can shrink to "this head was read or not".

### R15. Diff cut at 1500 lines — KEEP, name what was cut (medium)
- `role.yaml:103`, `verify.go:98`.

### R16. `Beyond the Scope` and `## Unproven` lifted by heading — DELETE after R7 (medium)
- `intent.go:59-88`, `unproven.go:49-65`. Only repeats the description once it is given whole.

### R17, R18. No agent is said and passes; the record and its failures — KEEP (high)
- `reviewer.go:450-453`; `reviewer.go:360-392`, `record.go`. Facts, each failure said.

### R19. The reader's instruction (`prompts/tasks/verify.md`, PR)

| Line | Verdict |
|---|---|
| "Hold the merge only on a defect that … breaks something for the people who use the project", three classes | KEEP: the phase-2 variant, added because clean changes were held. |
| "a check the Verification asks that was not run … a warning, never a hold" | LOOSEN (medium-low): contradicts the diagnosis's [#2366](https://github.com/JN0V/workline/pull/2366) example; held-out pulls both ways. Measure first. |
| "go once more through what the issue asks, line by line" | KEEP |
| "A missing test is a finding only when you can name what would break" | KEEP |
| "the last line: `no blocking defect`" | DELETE with R9 |
| "Nothing else: no finding, no comment, no issue" | KEEP for duties. But the reader can no longer ask a person a question or open an issue outside the change; both existed (`reviewer.go:2302-2325`). For the owner. |
| `KEEP C<n>` / `DROP C<n>` | DELETE (dead) |

## C. The spec review (untouched by #2760)

Its verdict holds an issue from `ready` (`internal/backlog/spec.go:133-162`).

- **S1. Four fixed lenses** — LOOSEN to one reader (medium). `role.yaml:186`, `spec.go:196-262`. A spec asking the wrong thing, duplicating an issue or too big passes all four.
- **S2. Quote found verbatim or dropped** — LOOSEN (medium-high). `spec.go:379-396`, `reviewer.go:1784`; case `reviewer/spec-quote-not-found-dropped`. A finding about what the spec lacks has nothing to quote.
- **S3. A judge per finding** — DELETE with S1 (medium). `reviewer.go:1663`, `2222-2262`. Until then keep: it stops the floor's noise.
- **S4. Finder floor** — DELETE (medium-high). `spec.go:229-237`, `role.yaml:137`. It manufactures findings on a clean spec.
- **S5. A finding declared answered by a regexp** — DELETE (high it is a judgement in code; medium on frequency). `spec.go:433-511`, applied at `reviewer.go:2290-2294`; from [#1356](https://github.com/JN0V/workline/issues/1356). Show the previous findings and the body's diff instead.
- **S6. Rounds, queue, budgets**:

| Rule | Where | Verdict |
|---|---|---|
| `spec-rounds: 5`, then a person | `specforge.go:193-262` | KEEP: a loop guard |
| `specs-per-run: 5` | `specforge.go:263-273` | KEEP: a budget, said |
| `spec-lines-max: 300` | `spec.go:188-191` | LOOSEN: "too big, split it" is a finding |
| Code by a picker | `spec.go:357-377` | DELETE with S1 (343 of 8,706 lines given on [#2392](https://github.com/JN0V/workline/issues/2392)) |
| Over budget, not asked again | `internal/backlog/spec.go:164-175` | Goes with S1 ([#2296](https://github.com/JN0V/workline/issues/2296)) |
| Verification findings are the tester's | `internal/backlog/spec.go:144-158`, `235-237` | KEEP for now |
| Open Importants hold `ready` | `internal/backlog/spec.go:158-160` | KEEP |

- **S7. Questions capped at one a place, three a run** — KEEP (medium). `reviewer.go:1590`, `1632`.
- **S8. `seen` in 25 words, no code name** — LOOSEN (medium). `prompts/instruction.md`; not checked by code.

## D. Engine and other roles acting on the reviewer's output

| Rule | Where | Verdict |
|---|---|---|
| Answer must be a YAML list of allowed kinds | `internal/agent/claude.go:506-551` | LOOSEN for the reader (R9) |
| Reader asked once | `internal/engine/engine.go:3930-3937` | LOOSEN (R9) |
| Developer reads the review from a hidden JSON record | `internal/kit/devmark/review.go:22`, `94-150` | KEEP: plumbing |
| A `tests` row goes to the tester | `roles/developer/code/testfindings.go:27-39` | DELETE with R13 |
| "do not agree": blocked, no agent | `roles/developer/code/testfindings.go:175-222` | DELETE with R13 |
| `ai-findings` naming an unknown lens is refused | `reviewer.go:3029-3033` | KEEP: fails loud |
| Settings ranges | `reviewer.go:3005-3023` | KEEP |
