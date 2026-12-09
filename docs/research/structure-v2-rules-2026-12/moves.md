---
sources:
  - cmd/workline/main.go
  - internal/backlog/backlog.go
  - internal/engine/backlog.go
  - internal/engine/engine.go
  - internal/engine/follow.go
  - internal/engine/settle.go
  - internal/line/states.go
  - roles/product-owner/code/productowner.go
  - tests/conformance/pending.txt
  - tests/imports_check_test.go
  - tests/no_alias_test.go
  - tests/simulator/pending.txt
checked: 6855d082f
verified: agent:claude-code
---
# Move plan: from today's tree to structure v2

Part of [structure v2 and the rules per role](README.md), read on 2026-12-09 at `origin/main` `6855d082f`.

Measured on `origin/main` `6855d082f` (2026-12-09). Non-test Go: 129,432 lines in 376 files; tests: 82,483 lines in 673 files. Sizes below are non-test files and lines, then test files.

## What the code says that the pages do not

- **55 wrong-way imports, not six.** Against the strict table of [page 08](../course-to-v1-2026-12/08-structure-v2-and-tests.md) the tree has 55 package edges going the wrong way. [Page 07](../course-to-v1-2026-12/07-structure-and-consolidation.md) and [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) counted six against another target. `tests/imports_check_test.go` checks two things today: the core never imports a role, a role never imports another role.
- **A split of a Go package is never one rename.** Unexported names that cross the cut must be exported, and `tests/no_alias_test.go` forbids aliases. Each split is two pull requests: (a) rename in place, (b) `git mv` with the package clause and the import lines.
- **A file split inside a package shows no rename** in `git diff -M`. `main.go` and `backlog.go` need another proof: the same declarations before and after.
- **`engine/backlog.go` cannot move by a rename.** It uses 16 unexported names of the run (122 uses) and `engine.go` calls 20 of its methods.
- **The product owner's acts cannot simply go under `roles/`.** The engine uses backlog types 166 times and the core may not import a role.
- **`line/request` as [page 08](../course-to-v1-2026-12/08-structure-v2-and-tests.md) draws it does not hold.** `settle.go` has 10 names and 21 uses into `follow.go`; `uptodate.go` and `lostchecks.go` cross five names each way with the landing files. They belong with landing.

## The proof of a move, for every pull request below

1. `git diff -M --stat origin/main` shows renames only, plus the lines named in its row (package clause, import lines, qualifiers).
2. The whole suite is green.
3. `tests/conformance/pending.txt` is unchanged (one case today).
4. The simulator gives the same result twice on the same tick; `tests/simulator/pending.txt` is unchanged.
5. A move that turns a test red is reverted alone.

Where 1 cannot hold, the row says what replaces it.

## The two fixes that run now

- **[#2780](https://github.com/JN0V/workline/issues/2780)**: pull request [#2833](https://github.com/JN0V/workline/pull/2833) is open (+44 −17). It touches `roles/product-owner/code/productowner.go` (+10 −7), one conformance case, `tests/simulator/pending.txt`, `sim_test.go` and a trace.
- **[#2781](https://github.com/JN0V/workline/issues/2781)**: no pull request or branch yet. Its fix will be in `internal/backlog/backlog.go` (`asked-before`, line 3507).

Neither file is touched by M1, M2 or M3. Every move that touches them is marked "after the fixes".

## The moves, in order

| # | What moves where | Size | Collides with | Proof | Can run beside |
|---|---|---|---|---|---|
| **M1** | The layer table in `tests/imports_check_test.go`: each package mapped to its v2 unit, the 55 wrong-way edges listed as pending. No file moves. | 1 test file, about 150 lines, one pending list | Nothing | The test passes with the list and fails when an edge is added; the list may only shrink | M2, M3 |
| **M2** | `cmd/workline/main.go` cut into one file per command, same package (19 commands) | 1 file of 3,395 lines and 79 functions into about 20; 37 test files untouched | Nothing | No rename shows. Proof: the sorted list of top-level declarations (`go doc -all -u` or a short `go/ast` script) is the same before and after; the binary builds to the same symbols | M1, M3 |
| **M3** | The rules table: `tests/rules.tsv` (rule code, role, file, class) and a test that fails when the code and the table differ. Seeded by the script behind [the inventory](inventory.md), committed with it. | 1 table of about 1,000 lines, 1 test | Nothing in code. A fix that adds or cuts a rule code adds a line: a trivial rebase | The test is the proof | M1, M2 |
| **M4** | Seven leaf packages to `internal/base/`: `clock`, `pathglob`, `gitrange`, `scale`, `intent`, `kit/verdict`, `whys` | 10 files, 1,894 lines; import lines in 249 files | Import lines of both fixes' files: a rebase with no hand work. Best merged on a quiet hour | Renames plus import lines only | After M1 |
| **M5** | The words every layer shares, to `base`: labels, kinds and state words out of `backlog.go`, the input names out of `engine`, `work`'s headings, scenarios and scope (567 lines), `agent/group_*.go` (52 lines) | About 1,200 lines (estimate); importers in the hundreds | **`backlog.go` and `productowner.go`: after both fixes** | Two pull requests: export in place, then move | After M4 |
| **M6a** | Engine, in place: export the 8 names that cross the landing cut (`git`, 103 uses; `short`, 16; `madeBy`, `fetchTip`, `tips`, `isAncestor`, `ownMergeCommit`, `personsCommitPast`) | About 140 lines in `internal/engine` only | Nothing | Renames of identifiers only; `gofmt -r` reproduces the diff | M4, M7a |
| **M6b** | The landing files to `internal/line/landing`: `merge`, `follow`, `queue`, `candidate`, `demote`, `routine`, `refused`, `done`, `settle`, `code`, `uptodate`, `lostchecks`, `annotate`; with `line/lostchecks.go`, `line/hold.go` and `internal/release` | 13 files, 6,201 lines, about 22 test files, plus 4 files, 549 lines | Open drafts on the merge policy, if any | Renames, package clause, qualifiers | After M6a |
| **M6c** | `internal/engine` becomes `internal/runner` | The 7 files left of 20, 7,146 lines; 54 importing files, 232 uses | `productowner.go` imports `engine`: **after [#2833](https://github.com/JN0V/workline/pull/2833)** | Renames and qualifiers | After M6b |
| **M6d** | `engine/backlog.go` (1,147 lines) out of the runner. **Not a move.** It needs a contract between the runner and the applier of acts. | A spike first | **After both fixes** | The product owner's 417 conformance cases and the simulator, unchanged | After M6c |
| **M7a** | `internal/backlog/backlog.go` (4,263 lines) cut in place by act family: `decide`, `refine`, `ready`, `ask`, `split`, `close`, `words` | 1 file into about 8; 35 test files untouched | **[#2781](https://github.com/JN0V/workline/issues/2781)'s fix: after it** | The same declarations before and after, as M2 | M6a, M6b |
| **M7b** | The shared half of backlog (state, labels, ledger, marks, what every role reads) to `internal/line/issue` | 106 importing files | After M7a | Two pull requests: export 35 names (92 uses) in place, then move | After M7a |
| **M7c** | The product owner's acts (the other half) to `roles/product-owner/code/acts`, behind the contract of M6d | Set by the cut of M7a (not measured) | After M6d and M7b | Renames, once the contract exists | After M6d |
| **M8** | The rest by layer: `checks` (`gate`, `linters`, `hooks`, `kit/commitmsg`); `runner` (`agent`, `role`, `contract`, `rolefs`, `tools`, `report`, `kit/worktree`, `kit/codepick`); `line/states` (`routing`, `tick`, `stall`, `wake`, the line's own files); `machine` (`doctor`, `setup`, `packs`); the marks | About 25,000 lines in about 12 pull requests, one per unit (estimate) | Little: import lines | Renames and import lines; each one shrinks the pending list of M1 | With each other, one unit each |
| **M9** | Deletions | See below | The drafts they come from | Not moves: each on its measure | After M8, or beside it |
| **M10** | `stepOf` (`internal/line/states.go:156`, 375 lines, 40 rule codes) cut into "gather the facts" and `decide(facts)`. **Last, and droppable.** | 1 file of 1,267 lines | Every fix on the line | Not a move: the 324 routing cases and the simulator | Alone |

## What can start today, side by side

M1, M2 and M3. None touches `productowner.go` or `backlog.go`, none changes behaviour, each is one pull request.

M4 and M6a can follow the same day. Everything that touches the two files waits for [#2833](https://github.com/JN0V/workline/pull/2833) and for [#2781](https://github.com/JN0V/workline/issues/2781)'s fix.

## Decisions the table of M1 needs from the maintainer

The 55 wrong-way edges fall in a few groups. Each is either a move or a change of the table:

1. **Roles import the runner beyond its contract** (about 22 edges: `agent`, `role`, `kit/worktree`, `kit/codepick`, `kit/judgemark`; all four roles and the documentalist). Either the table lets roles import `agent`, or the contract grows. I recommend: let roles import the runner whole. A rule that 22 edges break is not the code's rule.
2. **Roles import `line/states`** (developer: `line.Runs`, `PersonReady`, `Move`, `routing.Load` in 6 files; product owner; tester). These are true wrong-way edges: the facts should come in the role's input.
3. **The runner imports `line/issue` and `line/states`** (`engine.go` uses backlog 51 times; `report` uses `line` 51 times). Fixed by M5, M6d and by moving `report` above the line.
4. **Checks import the runner** (`gate` uses `agent.InGroup` and `KillGroup`, and `role.CheckConfig`). Fixed by M5 (`base/proc`) and by placing `role` at the checks' level.
5. **`forge` imports `steer`** (`PlacesOf`, `ParseCodeowners`): move the two parsers to `forge` or to `base`.
6. **`sample` imports five units** (7 edges): leave it pending; its fate is a V1 decision.

## Deletions (M9)

The gate asks for 119k lines of non-test Go at most; the tree has 129.4k. About 10.5k must go. What is measured:

| What | Lines | State |
|---|---|---|
| The curator (`origin/chore/remove-curator`) | about 3,300 with tests, 85 files | A branch exists |
| The reviewer's lens residue (draft [#2795](https://github.com/JN0V/workline/pull/2795)) | 628 in `reviewer.go`; 8,250 with tests | A draft exists |
| `forge/command.go` | 615 | To check with `deadcode` |
| `kit/codepick` | 2,367 | Only once every role reads the repository |
| The rules marked delete in [the inventory](inventory.md) | Not summed | Each on its proof |
| `sample`, `inspector`, `wake` | 4,271, 895, 1,196 | V1 decisions |

`deadcode` is not in CI yet: adding it is the first deletion pull request. Without the V1 decisions the 119k is not reachable by my count; this is an estimate.

## Where each role's rules become one place

| Role | Today | One place after | Move |
|---|---|---|---|
| Product owner | `internal/backlog` (28 files, 192 sites, `backlog.go` alone 4,263 lines), `roles/product-owner/code` (28 sites), `engine/backlog.go`, `work/work.go` | `roles/product-owner/code/acts`, one file per act family | Readable at **M7a** (one file per family), in one place at **M7c** |
| Developer | `roles/developer/code` (80 sites), with strays: `line/claimwait.go` (`no-code-spent`), `kit/devmark/inert.go`, `agent/closing.go` | `roles/developer/code`; the strays are the engine's and sit in `line/states` | **M8** |
| Tester | `roles/tester/code` (131 sites), with strays: `backlog/proof.go`, `line/repro.go`, `line/outcome.go` (tries spent), `engine.go` (second reader) | `roles/tester/code`; the no-test protocol in `line/issue` | **M7b** |
| Reviewer | `roles/reviewer/code` (61 sites), with strays: `backlog/spec.go`, `engine.go:3949` | `roles/reviewer/code`; the spec holds in `line/issue` | **M7b**, and draft [#2795](https://github.com/JN0V/workline/pull/2795) |
| The engine about the roles | `line/states.go` (`stepOf`), 14 other files of `internal/line`, `engine.go`, the 13 landing files | `line/states` (who is due), `line/landing` (what merges), `runner` (the answer's contract) | **M6b** for landing, **M8** for states, **M10** for one `decide` |

**What keeps the inventory true: M3.** The table `tests/rules.tsv` names each rule code, its role and its file, and its test fails when a code appears, disappears or changes file without the table. Each move edits the paths in the table in the same pull request. Each deletion removes lines. The count per role is then a `cut | sort | uniq -c` away, and [ADR-0078 §12](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) (no new rule code) becomes a test.
