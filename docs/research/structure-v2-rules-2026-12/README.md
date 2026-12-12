---
sources:
  - cmd/workline/main.go
  - internal/line/issue/record/backlog.go
  - roles/product-owner/code/backlog.go
  - internal/line/landing/uptodate.go
  - internal/line/states/claimwait.go
  - internal/line/states/states.go
  - internal/line/states/unrefined.go
  - roles/developer/code/testfindings.go
  - roles/product-owner/code/productowner.go
  - roles/reviewer/code/verify.go
  - roles/reviewer/code/weigh.go
  - roles/tester/code/kept.go
  - roles/tester/code/objection.go
  - tests/imports_check_test.go
checked: 6855d082f
verified: agent:claude-code
---
# Structure v2 and the rules per role (2026-12-09)

Written on 2026-12-09 for phase 4 of [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) (structure v2), started that day by the maintainer's decision (the amendment is in pull request [#2834](https://github.com/JN0V/workline/pull/2834), still open).
What to move first and in what order, and which of the 130 coded rules on the roles should stay, lose their block, go to the prompt or go. Two pages hold the detail: [the inventory per role](inventory.md) and [the move plan](moves.md).

Read from the code at `origin/main` `6855d082f` (2026-12-09). Nothing was run: no test, no replay, no agent.

## Launch these three pull requests now

They run side by side, change no behaviour, and touch neither `productowner.go` nor `backlog.go` (the files of the fixes for [#2780](https://github.com/JN0V/workline/issues/2780) and [#2781](https://github.com/JN0V/workline/issues/2781)).

1. **The layer table** in `tests/imports_check_test.go`, with today's wrong-way imports listed as pending. The list may only shrink.
2. **`cmd/workline/main.go` cut into one file per command** (3,395 lines, 79 functions, same package). Proof: the same declarations before and after.
3. **The rules table**: `tests/rules.tsv` (rule code, role, file) and a test that fails when code and table differ. This is what keeps the inventory true through every later move.

Next, the same day: the seven leaf packages to `internal/base` (10 files, import lines in 249 files), and the export in place of the 8 names the landing split needs.

## Three things the code says that the pages do not

- **44 wrong-way imports, not six.** The maintainer decided on 2026-12-10 that a role imports only the runner's contract (`internal/contract`, `internal/role`). Against that table, [#2838](https://github.com/JN0V/workline/pull/2838) lists 44 package edges going the wrong way, 20 of them roles importing the runner (`agent`, `engine`, `judge`, `kit/worktree`, `kit/codepick`, `kit/judgemark`). The moves take them out ([the move plan](moves.md)).
- **Two planned moves are not moves.** `engine/backlog.go` is tied to the run by 16 unexported names (122 uses). The product owner's acts cannot go under `roles/` while the engine uses their types 166 times. Both need a contract first.
- **119k lines is not reachable without the V1 decisions.** The tree has 129,432 lines of non-test Go, not 126.6k. The measured deletions do not sum to 10.5k without `sample`, `inspector` or `wake`. The maintainer dropped the line target on 2026-12-12 ([ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-12-no-line-target-nothing-kept-that-serves-nothing)): code nothing needs goes when its role is reworked.

## Counts

| Role | Rules | keep | cut the block | to the prompt | delete | Rule sites in code |
|---|---|---|---|---|---|---|
| Product owner | 32 | 21 | 1 | 5 | 5 | 220 |
| Developer | 27 | 21 | 1 | 3 | 2 | 80 |
| Tester | 26 | 17 | 2 | 2 | 5 | 131 |
| Reviewer | 21 | 12 | 1 | 3 | 5 | 61 |
| Engine, about the roles | 24 | 20 | 1 | 1 | 2 | 269 |
| **All** | **130** | **91** | **6** | **14** | **19** | **761** |

39 of 130 rules should go or change. Of 510 rule codes, 128 came in a `fix` commit and 255 arrived in three weeks (10-26 to 11-15).

Of the 57 issues open in Blocked today, 39 were put there by three engine rules (1 to 3 below).

## The ten rules most likely to be false good ideas

1. **No code after 24 hours moves the issue to Blocked** (`internal/line/claimwait.go:182`, [#1121](https://github.com/JN0V/workline/pull/1121)). 22 of 57 blocked issues. Its sentence cannot tell an agent that failed from a pull request that was closed. Keep the fact, cut the block.
2. **"Drafted nothing" blocks** (`internal/line/unrefined.go:29`, [#956](https://github.com/JN0V/workline/pull/956) and five fixes). Cut by [#2804](https://github.com/JN0V/workline/pull/2804) today, but 12 issues still sit in Blocked with its sentence (11, and [#2317](https://github.com/JN0V/workline/issues/2317) with a variant), which [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) found wrong on 7 of 16. Release them.
3. **Same input after Blocked blocks again** (`internal/line/states.go:237`, [#1288](https://github.com/JN0V/workline/pull/1288)). 5 of 57. Should be a wait on a named person.
4. **The reviewer's answer read by a word parser** (`roles/reviewer/code/verify.go:232-370`, [#2279](https://github.com/JN0V/workline/pull/2279)). 3 of 51 runs lost; three fixes in three days ([#2736](https://github.com/JN0V/workline/issues/2736), [#2806](https://github.com/JN0V/workline/pull/2806), [#2812](https://github.com/JN0V/workline/pull/2812)). Replace by a typed answer.
5. **An objection's kind read by substring**, sending `need` to the product owner with no agent (`roles/tester/code/objection.go:151`, `:432`). 4 of 4 misrouted ([#2678](https://github.com/JN0V/workline/issues/2678)); [#2714](https://github.com/JN0V/workline/pull/2714) is open.
6. **`asked-before`** (`internal/backlog/backlog.go:3507`, [#137](https://github.com/JN0V/workline/pull/137)). A reworded question passes; its one known effect is the silent stop of [#2781](https://github.com/JN0V/workline/issues/2781). The maintainer kept it on 12-08: decide again before [#2781](https://github.com/JN0V/workline/issues/2781)'s fix is written.
7. **The "lacks code" protocol** (`states.go:228` `needs-spent`, `backlog.go:1986` `sources-same`, `objection.go:811`). Caused the block of [#2377](https://github.com/JN0V/workline/issues/2377); 9 of 19 tester answers said it. Moot once roles read the repository.
8. **The engine merges the base into a request, blind** (`internal/engine/uptodate.go`, [#1368](https://github.com/JN0V/workline/pull/1368)). [#2697](https://github.com/JN0V/workline/issues/2697): 11 merges into one request, no effect. The developer's merge round exists for this.
9. **Test findings routed by lens name, weighed by a judge** (`roles/developer/code/testfindings.go`, `roles/reviewer/code/weigh.go`; chain [#1265](https://github.com/JN0V/workline/issues/1265), [#1300](https://github.com/JN0V/workline/pull/1300), [#1303](https://github.com/JN0V/workline/issues/1303), [#1316](https://github.com/JN0V/workline/pull/1316)). Dead since the one reader ([#2760](https://github.com/JN0V/workline/pull/2760)).
10. **The "kept as today" prefix** (`roles/tester/code/kept.go:12`, [#1302](https://github.com/JN0V/workline/pull/1302), [#1403](https://github.com/JN0V/workline/pull/1403), [#2223](https://github.com/JN0V/workline/pull/2223)). A phrase in prose flips what the proof must show.

Close behind: every left item forces `Part of` (67% of pull requests against a target under 30%); the developer's objection form, now stricter than its reader; the scenario grammar pair (`scenarios-unread`, `no-named-scenario`); `answeredInSpec`.

## Limits

- Forge counts are searches of a sentence: upper bounds.
- Twenty `file:line` references were read again at `6855d082f` when these pages landed; one was a line off (`stepOf` is at `internal/line/states.go:156`) and is fixed. The others are as the inventory wrote them.
- The 22 of rule 1 include issues whose pull request was closed at the 12-04 stop.
- [The hard-rules audit](../hard-rules-audit-2026-12/README.md) is out of date on most lines: 22 commits since, and [#2758](https://github.com/JN0V/workline/pull/2758), [#2760](https://github.com/JN0V/workline/pull/2760), [#2769](https://github.com/JN0V/workline/pull/2769), [#2804](https://github.com/JN0V/workline/pull/2804), [#2807](https://github.com/JN0V/workline/pull/2807) cut rules it lists. Its critiques and the maintainer's decisions sit in [#2803](https://github.com/JN0V/workline/pull/2803), still open.
- The merge policy and the local forge's line are inventoried as groups, not rule by rule.
