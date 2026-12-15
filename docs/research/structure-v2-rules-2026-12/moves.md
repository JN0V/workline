---
sources:
  - cmd/workline/main.go
  - internal/runner/contract/contract.go
  - internal/line/issue/record/backlog.go
  - roles/product-owner/code/backlog.go
  - internal/runner/engine.go
  - internal/line/landing/follow.go
  - internal/line/landing/settle.go
  - internal/line/states/decide.go
  - internal/line/states/states.go
  - roles/product-owner/code/productowner.go
  - tests/conformance/pending.txt
  - tests/imports_check_test.go
  - tests/no_alias_test.go
  - tests/simulator/pending.txt
checked: 624716770
verified: agent:documentalist
---
# Move plan: from today's tree to structure v2

Part of [structure v2 and the rules per role](README.md), read on 2026-12-09 at `origin/main` `6855d082f`.

Measured on `origin/main` `6855d082f` (2026-12-09). Non-test Go: 129,432 lines in 376 files; tests: 82,483 lines in 673 files. Sizes below are non-test files and lines, then test files.

## What the code says that the pages do not

- **44 wrong-way imports, not six.** Against the layer table of [#2838](https://github.com/JN0V/workline/pull/2838), built on the strict table of [page 08](../course-to-v1-2026-12/08-structure-v2-and-tests.md) and on the maintainer's decision of 2026-12-10 (a role imports only the runner's contract, `internal/contract` and `internal/role`), the tree has 44 package edges going the wrong way; 20 of them are roles importing the runner. [Page 07](../course-to-v1-2026-12/07-structure-and-consolidation.md) and [ADR-0078](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) counted six against another target. An earlier draft of this page counted 55 (one per engine file, not per package). `tests/imports_check_test.go` checks two things today: the core never imports a role, a role never imports another role.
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
| **M1** | The layer table in `tests/imports_check_test.go`: each package mapped to its v2 unit, the 44 wrong-way package edges listed as pending ([#2838](https://github.com/JN0V/workline/pull/2838)). No file moves. | 1 test file, about 150 lines, one pending list | Nothing | The test passes with the list and fails when an edge is added; the list may only shrink | M2, M3 |
| **M2** | `cmd/workline/main.go` cut into one file per command, same package (19 commands) | 1 file of 3,395 lines and 79 functions into about 20; 37 test files untouched | Nothing | No rename shows. Proof: the sorted list of top-level declarations (`go doc -all -u` or a short `go/ast` script) is the same before and after; the binary builds to the same symbols | M1, M3 |
| **M3** | The rules table: `tests/rules.tsv` (rule code, role, file, class) and a test that fails when the code and the table differ. Seeded by the script behind [the inventory](inventory.md), committed with it. | 1 table of about 1,000 lines, 1 test | Nothing in code. A fix that adds or cuts a rule code adds a line: a trivial rebase | The test is the proof | M1, M2 |
| **M4** | Seven leaf packages to `internal/base/`: `clock`, `pathglob`, `gitrange`, `scale`, `intent`, `kit/verdict`, `whys` | 10 files, 1,894 lines; import lines in 249 files | Import lines of both fixes' files: a rebase with no hand work. Best merged on a quiet hour | Renames plus import lines only | After M1 |
| **M5** | **Done in part, 2026-12-12** ([#2878](https://github.com/JN0V/workline/pull/2878), [below](#m5-to-m8-as-done-2026-12-12)). The words every layer shares, to `base`: labels, kinds and state words out of `backlog.go` (dropped by the maintainer, 2026-12-12: nothing of them goes to `base`; M7b split `words.go`, its 16 shared words to `record`, the acts' 9 left with the acts), the input names out of `engine`, `work`'s headings, scenarios and scope (567 lines), `agent/group_*.go` (52 lines) | About 1,200 lines (estimate); importers in the hundreds | **`backlog.go` and `productowner.go`: after both fixes** | Two pull requests: export in place, then move | After M4 |
| **M6a** | **Done, 2026-12-11** ([#2866](https://github.com/JN0V/workline/pull/2866)). Engine, in place: export the 8 names that cross the landing cut (`git`, 103 uses; `short`, 16; `madeBy`, `fetchTip`, `tips`, `isAncestor`, `ownMergeCommit`, `personsCommitPast`) | About 140 lines in `internal/engine` only | Nothing | Renames of identifiers only; `gofmt -r` reproduces the diff | M4, M7a |
| **M6b** | **Done, 2026-12-12** ([#2875](https://github.com/JN0V/workline/pull/2875), [below](#m6b-as-done)). The landing files to `internal/line/landing`: `merge`, `follow`, `queue`, `candidate`, `demote`, `routine`, `refused`, `done`, `settle`, `code`, `uptodate`, `lostchecks`, `annotate`; with `line/lostchecks.go`, `line/hold.go` and `internal/release` | 13 files, 6,201 lines, about 22 test files, plus 4 files, 549 lines | Open drafts on the merge policy, if any | Renames, package clause, qualifiers | After M6a |
| **M6c** | **Done, 2026-12-12** ([#2878](https://github.com/JN0V/workline/pull/2878), [below](#m5-to-m8-as-done-2026-12-12)). `internal/engine` becomes `internal/runner` | The 7 files left of 20, 7,146 lines; 54 importing files, 232 uses | `productowner.go` imports `engine`: **after [#2833](https://github.com/JN0V/workline/pull/2833)** | Renames and qualifiers | After M6b |
| **M6d** | **Done, 2026-12-12** (below). `runner/backlog.go` out of the runner: the product owner applies its own acts, reached through `contract.Acts` | 2 steps; in M6d-b, about 1,600 lines moved and 600 changed | After both fixes | The product owner's, `backlog`'s, the tester's and the reviewer's conformance cases, unchanged | After M6c |
| **M7a** | **Done, 2026-12-12** ([#2878](https://github.com/JN0V/workline/pull/2878), [below](#m5-to-m8-as-done-2026-12-12)). `internal/backlog/backlog.go` (4,263 lines) cut in place by act family: `decide`, `refine`, `ready`, `ask`, `split`, `close`, `words` | 1 file into about 8; 35 test files untouched | **[#2781](https://github.com/JN0V/workline/issues/2781)'s fix: after it** | The same declarations before and after, as M2 | M6a, M6b |
| **M7b** | **Done, 2026-12-12** (below). The shared half of backlog (state, labels, ledger, marks, what every role reads) to `internal/line/issue/record` | 33 files, 332 declarations; 75 importing files | After M7a | Export in place, cut in place, then move; each proven | After M7a |
| **M7c** | **Done, 2026-12-12** (below). The product owner's acts: what is left of `internal/backlog`, moved whole to `roles/product-owner/code/acts`, behind the contract of M6d | 33 files, 382 declarations, 8,322 lines; 35 test files | After M6d and M7b | One package move, once the contract exists | After M6d |
| **M8** | **Done, 2026-12-12** ([#2878](https://github.com/JN0V/workline/pull/2878), [below](#m5-to-m8-as-done-2026-12-12)). The rest by layer: `checks` (`gate`, `linters`, `hooks`, `kit/commitmsg`); `runner` (`agent`, `role`, `contract`, `rolefs`, `tools`, `report`, `kit/worktree`, `kit/codepick`); `line/states` (`routing`, `tick`, `stall`, `wake`, the line's own files); `machine` (`doctor`, `setup`, `packs`); the marks | About 25,000 lines in about 12 pull requests, one per unit (estimate) | Little: import lines | Renames and import lines; each one shrinks the pending list of M1 | With each other, one unit each |
| **M9** | Deletions. **M9a done 2026-12-12, M9b 2026-12-13** ([#2882](https://github.com/JN0V/workline/pull/2882), [#2887](https://github.com/JN0V/workline/pull/2887), [below](#deletions-m9)); the rest on its measure | See below | The drafts they come from | Not moves: each on its measure ([ADR-0078 §5](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#5-no-dead-code-delete-on-measurement), [§10](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#10-forgejo-removed)), not to a line count | After M8, or beside it |
| **M10** | **Done, 2026-12-13** ([#2888](https://github.com/JN0V/workline/pull/2888), below). `stepOf` (`internal/line/states.go:156`, 375 lines, 40 rule codes) cut into "gather the facts" and `decide(facts)`. **Last, and droppable.** | 1 file of 1,267 lines | Every fix on the line | Not a move: the 324 routing cases and the simulator | Alone |

## M6b as done

- `internal/release` went to `internal/line/landing/release`, a package of its own. The 13 landing files of `engine` then joined `internal/line/landing` with no cycle: `engine` imports only `landing/release`, and the landing files import `engine`.
- **`line/hold.go` and `line/lostchecks.go` are deferred.** They share unexported names with the rest of `internal/line`, both ways: `line.go` calls `holdRules`, `releaseHolds` and `waitHolds`; `states.go` calls `checksBack`; `lostchecks.go` uses `clock`, `ReconcileInput` and `Result`. Moving them needs those names exported first, and gives a `line` ↔ `landing` cycle, since `line` imports `landing`.

## M5 to M8 as done, 2026-12-12

One branch, one commit per step or unit, each proven move-only: the same sorted top-level declarations and the same binary symbols (`go tool nm`) once paths are mapped, and every removed line back modulo qualifiers and paths. A docs commit follows each move and points `sources` at the new paths.

- **M5, in part.**
  - `agent/group_*.go` to `internal/base/proc`. The agent first calls `InGroup` and `KillGroup` instead of their unexported twins. Edge out: `gate → agent`.
  - The engine's input names (`DraftInput`, `ReadyInput`, `RevisitInput`, `SizeInput`, `SizePredicted` and the rest) to `internal/base/inputname`. Edge out: `product-owner → engine`.
  - `work`'s headings, scenarios and scope to `internal/base/worktext`, with the section parser of `work.go` they stand on (`Sections`, `Footer`, `Fenced`, `Heading`, `Label`). `work` keeps `Path`, `Ready` and `ReadyOnForge`. Edges out: `agent → work`, `codepick → work`.
  - **Not to `base`: backlog's labels, kinds and state words** (the maintainer's decision, 2026-12-12). M7a put them in `backlog/words.go`. The markers there call `forge.Marker`, which `base` may not import, and `axisOf` reads `Proposal`. The labels alone could go, but they take no edge out. M7b split the file instead: the 16 words the line and the roles read are in `record/words.go`, the acts' 9 in `backlog/words_acts.go`.
- **M6c**: `internal/engine` is `internal/runner`, package `runner`.
- **M7a**: `backlog.go` cut into `words`, `decide`, `refine`, `ready`, `ask`, `split` and `close`. `backlog.go` keeps the record's types (`State`, `Proposal`, `Plan`, `Pending`, `Setting`).
- **M8**, one commit per unit, packages kept whole, names kept but `line`:
  - `machine`: `doctor`, `hooks`, `review`, `setup`;
  - `base`: `tools`, `kit/reviewmark`;
  - `checks`: `gate`, `linters`, `kit/commitmsg`, `kit/testdef`, `codenav`, `packs`, `steer`;
  - `runner`: `agent`, `contract`, `judge`, `report`, `role`, `rolefs`, `kit/codepick`, `kit/judgemark`, `kit/worktree`;
  - `line/issue`: the four marks and what is left of `work`;
  - `line/states`: the `line` package, now package `states`, with `routing`, `stall`, `tick` and `wake` below it. `CODEOWNERS` follows `wake`.
  - Each package went to the unit the layer table gives it. Where the M8 row above differs, the table won: `hooks` is in `machine`, `packs` in `checks`, `tools` in `base`.
- **`layersPending`: 46 lines before, 42 after.** M8 renames edges and takes none out.

### Not done

- `internal/sample` stays where it is, until the V1 decision.
- M6d, M7c, M9 and M10, as planned (M6d, M7c and M10 done since, below).

## M7b as done, 2026-12-12

The maintainer chose to cut by declaration, not by file, before M6d. Three steps, each proven:

1. **Export in place.** The 44 names of the shared set that the acts and `backlog`'s tests read (8 needed a new name: `comment` is `ReporterComment`, `yamlBlock` is `YAMLBlock`…); then `Did.To`, kept out of the yaml record.
2. **Cut in place.** The 30 files that held both halves were split: the shared half in `X_record.go`, or the acts in `X_acts.go`. `FromLevel` went with the shared half, to keep its enum whole: 332 declarations.
3. **Move.** The 33 shared files to `internal/line/issue/record`, package `record`. Four local names that would shadow it were renamed first. `internal/backlog` keeps the product owner's acts, 32 files; only the runner, `runner/backlog.go`, `cmd/workline/issues.go` and the product owner's code import it.

- **`layersPending`: one line more, 43.** `internal/runner (runner) -> internal/line/issue/record (line/issue)`, accepted by the maintainer: the runner already read the record through `internal/backlog`. M7b only names it.
- **M7c is now one package move**: `internal/backlog` whole to `roles/product-owner/code/acts`, after M6d.
- **Left for M7c**: 25 methods that only the product owner and the runner call still sit on the record's types (`State.Keep`, `Config.SplitOff`…).

## M6d as done, 2026-12-12

Two steps, each in small commits, each move proven by its line multiset:

1. **M6d-a.** The runner's core files (`engine.go`, `acts.go`, `fromrun.go`) stopped importing `internal/backlog`: they read a run's plan of acts through an interface, and the act cases of `applier.apply` went to `runner/backlog.go`.
2. **M6d-b.** That file left the runner, as the maintainer decided:
   - `internal/runner/contract` holds the contract: `Acts` (`Kinds`, `Plan`, `Verification`), offered by the product owner through `contract.Join`, as `Code`, `Tests` and `Review` are; `PlanFrom`, what a plan reads of the run; `ActsPlan`, the plan the runner reads; `Applying`, what an act reads of the run that applies it. Forge and base types only.
   - The product owner applies its own acts: `roles/product-owner/code/backlog.go`, with `refine_state_test.go` and `kind_apply_test.go`.
   - What every role's run does with issues stays in the runner, `runner/issues.go`: the `issue` kind's openings, the order's effort split off, the summary's words on the issues, the feature's milestone. `TitleKey` went to `record`, beside `CodeKey`.
   - With no role offering the acts (a test's fixture roles), the runner refuses a verification or an act on the backlog, saying no role keeps it.

- **`layersPending`: 43 lines before, 41 after.** Two edges are gone: `internal/runner (runner) -> internal/backlog (line/issue)`, in M6d-a; `internal/runner (roles/product-owner) -> internal/line/states/routing`, in M6d-b, and `layerFileUnit`, left empty, with it.
- **M7c is one package move**, but for two tests of `internal/line/states` that build a question with `backlog.Ask`: they would import `roles/`.
- **Left for M7c, or after: what the runner still knows of the product owner.** None is a regression; each was in the runner before.
  - `splitEffort` (`runner/issues.go`): the shape of the `order` and `effort` intentions, run on every role's.
  - `onIssues`: the summary counts the product owner's rule codes (`done`, `done-as-accepted`, `proposed`, `set-aside`); `plan-unread`'s words too.
  - `FeatureMilestone`, on the applier and in `contract.Applying`, for the product owner's `ready` alone.
  - `contract.Acts.Verification`: the tester's `verification` needs the product owner compiled in, while `WithVerification` is the acts'.
  - A way out: the plan offers its summary (`ActsPlan.Summary`) and its intentions' preparation (`Acts.Prepare`).

## M7c as done, 2026-12-12

Small real changes first, each its own commit; then one move, proven by its line multiset and its sorted declarations:

1. **Two tests of `line/states`** wrote their question with `backlog.Ask`: they write it as a fixture now, the same text. No `internal/` file imports `roles/`.
2. **27 methods of the record's types** are called, outside the record, by the acts and the product owner alone (by the types; M7b counted 25; the runner calls none). **Six left the record, as the acts' functions**: the product owner's own decisions and words, called by the acts and the product owner alone, reading exported fields only.
   - `Config.SplitOff` is `acts.SplitOff`; `Config.Modes` is `acts.Modes`, with `KindMode` and its `Say`.
   - `State.WaitsOn` is `waitsOn`; `Symptom.Proves` is `proves`; `Symptom.Since` is `acts.SymptomSince`.
   - The person-visible check no longer needs its seeds for `WaitsOn` and `Proves`: its call graph reaches them in the acts' package.
3. **The held-out fingerprint, before the move.** `TestMeasuredRolesApart` takes a role's own packages below `roles/<role>/code` as its code. The tester's fingerprint keeps the product owner's code in its engine part (`runsCode`, held by `TestTesterRunsTheActs`): its `verification` is applied by the acts, through `contract.Acts`, and since M6d that code sat in no part of its fingerprint. The tester's engine part changes once: its last measure is not reused.
4. **The move.** `internal/backlog` to `roles/product-owner/code/acts`, package `acts`; its 68 files unchanged but for the package clause. With it, in the same commit, what names its path: `rules.tsv`, `person-visible.tsv`, the person-visible seed `did.go`, `layerUnit` without `internal/backlog`, `clock_test.go`'s folders, `assume_doc_test.go`'s path to `docs/`. Every commit's tests pass.
5. **Then the docs**: `sources`; the spec's `backlog.X` names, now `acts.X` or `record.X` (66); a seed for `SymptomSince`'s sentence, which reaches a person through a function kept in a field.

- **The other 21 stay on the record's types**: they write its fields and keep their invariants (`State.Keep`, `Asked`, `Written`, `SetHeard`, `Proposal.SetText`), the record calls them itself (`State.Say`, `Proposal.Kind`, `Text`, `Config.Detects`), they read its unexported names (`State.WrittenSince`), or they say what a field means, with its default (`Setting.Delay`, `ExemptLabels`, `State.LabelOr`, `KeptText`, `Pending.ID`, `Undrafted`, `Doable`, `Proof.Same`, `Proposal.Key`, `Where`, `ReporterComment.Marker`). Moving one would be a function and every call site changed, for no edge out.
- **`layersPending`: 41 lines before, 41 after.** The acts import only `base`, `forge`, `checks/testdef` and `record`, all a role may import: no line added, none taken out, `internal/backlog` having none.
- **`CODEOWNERS`**: no line named `internal/backlog`; nothing to follow.
- **Left, as M6d listed it**: what the runner still knows of the product owner (`splitEffort`, the summary's rule codes, `FeatureMilestone`, `contract.Acts.Verification`).
- **Left**: the layers check passes a `layerUnit` key whose package is gone; it could fail on one.

## M10 as done, 2026-12-12

`stepOf` gathers; `decide` (`internal/line/states/decide.go`) decides, from `stepFacts` alone. Not a move: the same steps, rule codes and messages, proven below.

- **What `stepOf` keeps**: the steps that end before the line's record is read, each with its own forge reads, in their order: workline's own issue, `stale`, `parentStep`, `revisit`, `claimStep`, `state-wakes-none`; then the reads (the record, the label's trail), `retest` and `repro`. Moving `state-wakes-none` into `decide` would read the record of an issue no role is woken on: a forge call more.
- **`stepFacts`**: the routing, the issue, its state and the role woken, the record (`had`, the review's hash, the tester's refusal), the comments, the label's trail, a person's ready, `at` (the clock, read once), and `later`.
- **`later` is an interface, not a value.** Six facts cost a forge call and were read on some branches alone: `timedOut`, `freed`, `parent`, `round`, `room` (`waits`), `woken`. Gathered first, they would be calls more on every other branch. `decide` asks them through `stepAsks`, on the same branches and in the same order; `forgeAsks` answers from the forge, a test with values. `decide` holds no forge, git or clock of its own; what it asks is the interface's.
- **The clock**: `blocking`, `ranWithin`, `typedDue` and `splitAfterTests` take the moment instead of reading the clock. Their other callers pass `clock()`. `decide` passes `at`.
- **Commits**: the moment passed; the facts named, the six asks behind `stepAsks`; the cut, the body moved byte for byte (332 lines the same), `rules.tsv` (18 codes to `decide.go`, `needs-spent` and `state-given` in both) and `person-visible.tsv` (15 sentences) with it; decide's tests; the docs' `sources`.
- **Decide's tests** (`decide_test.go`), on facts alone, each checking the asks made: `state-round`, `hops-capped`, `tests-refused`, `state-same-input`, `state-given`, `needs-spent` (conformance cases only before, or none for `state-round`), with `state-wakes`, `state-acted` and `state-freed`.
- **Proof**: what `stepOf` gave (findings, step, record written, inputs) was traced before and after the cut, times blanked, and compared. In eight conformance folders (1,778 cases), 456 steps: 454 the same, 2 apart by the hash of a review the case writes as it runs, a hash `origin/main` alone gives differently from run to run. In the simulator, 4,196 steps, all the same. Every rule code `decide` says was seen.
- **Left**: the eight steps before the record is read stay `stepOf`'s, each a function of its own with its forge reads; `stateOf`'s backstop is outside `stepOf`, and unchanged.

## Layer moves as done, 2026-12-14

One commit a move, each move-only: the same declarations, only package clauses, import paths and qualifiers changed; `sources` follow.

- `internal/line/landing/release` and `landing/bump.go` (`OnlyBumps`) to `internal/base/release`: 4 lines out of `layersPending`.
- `internal/runner/codepick` to `internal/checks/codepick`: 3 lines.
- `internal/runner/report` to `cmd/workline/report`, out of the layer table: 2 lines. Its rule codes stay the report's in `rules.tsv`.
- `forge/mask.go` to `internal/base/mask`: no line.
- `routing/adopt.go` to `internal/machine/adopt`, which imports `routing` for `Load`: no line.
- What `internal/sample` needs that has no I/O, to `base`: `states.Tokens` to `internal/base/tokens`; judgemark's `Levels`, `Provider`, `Independence` and `Pick` to `internal/base/judgepick`. 2 lines.
- **`layersPending`: 40 lines before, 29 after.**
- **Not moved:**
  - `forge/call.go`: it reads three unexported names of the forge (`Own.said`, `Local.person`, the `gitlab` type). They must be exported in place first.
  - `states/wake`: it imports `states/stall` and `record`, so the runner's edge to it stays wherever it goes. The runner reads only `wake.Title`.
  - `states/hold.go` and `dryrun.go`: `line.go` calls their unexported functions, and `dryrun.go`'s `short` serves 11 files of `states`. They import `runner` and `forge`, so `base/release` cannot take them.
  - `sample`'s other edges: `landing.ClosedIssues` reads the forge's and the marks' words; `RemoveWorktree`, `RunsDir` and `Tallies` run git or read files.

## The auditor's code into its role, 2026-12-15

The maintainer decided: the auditor stays a role, its code moves into `roles/auditor/code`. One commit a step, move-only:

- `report`'s `SampleSummary`: nothing left to do, `report` is in `cmd` since the layer moves above.
- One hook in the contract, `contract.AskJudge`, set by `cmd` to the engine's judge: the panel asked `judge.Ask` directly. 1 line out of `layersPending`.
- `git mv internal/sample roles/auditor/code`, package `auditor`. Its 4 other edges stay pending, renamed: `agent`, `runner`, `worktree`, `landing`. Its `code/` joins no registry: no event runs the auditor.
- **`layersPending`: 29 lines before, 28 after.**

## The product owner and the line, decided 2026-12-15

The maintainer decided, on two independent analyses:

- **The issue's record stays in `internal/line/issue/record`.** About 290 of its 328 declarations are read by the line and four other roles, and `internal/` may not import a role. The product owner's own, about 35, are mostly the methods [M7c](#m7c-as-done-2026-12-12) kept on the record's types.
- **When the line wakes the product owner stays the line's**: `revisit`, `unrefined`, `timeout`, `backlog_due`, `crossed`, and `room`'s `readyBelow` stay in `internal/line/states`. A hook would turn the dependency around ([ADR-0070 §6e](../../adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#6-the-layout-reached-before-10)).
- **The product owner reads the line's sizes through the contract**: `contract.BackstopAsked`, `contract.IssueNormal` and `contract.SpentSaid`, set by `cmd` to the line's functions of the same names ([ADR-0064](../../adr/0064-size-is-a-target-not-a-wall.md)). nil, it reads none. Its edge to `line/states` is gone; its edge to `line/states/routing` stays pending.
- **The code audit was wrong to say that seven record files were the product owner's alone.** It counted uses in other packages only.
- **After 1.0, and only on a measure**: the backlog's keeper as routing data, not the name `product-owner`.
- **`layersPending`: 28 lines before, 27 after.**

## What can start today, side by side

M1, M2 and M3. None touches `productowner.go` or `backlog.go`, none changes behaviour, each is one pull request.

M4 and M6a can follow the same day. Everything that touches the two files waits for [#2833](https://github.com/JN0V/workline/pull/2833) and for [#2781](https://github.com/JN0V/workline/issues/2781)'s fix.

## The wrong-way edges of M1, after the maintainer's decision

The maintainer decided on 2026-12-10 ([#2838](https://github.com/JN0V/workline/pull/2838)): a role may import only the runner's contract, `internal/contract` and `internal/role`. With that, `layersPending` in [#2838](https://github.com/JN0V/workline/pull/2838) lists 44 package edges in five groups; after M6b, 46. The moves should take each one out:

1. **Roles import the runner beyond its contract** (20 edges: `agent`, `engine`, `judge`, `kit/worktree`, `kit/codepick`, `kit/judgemark`). 15 from the developer, documentalist, product owner, reviewer and tester; 5 from `sample`. The contract grows, or the role gets the fact in its input.
2. **Roles read `line/states` or `line/landing`** (10 edges since M6b; developer: `line.Runs`, `PersonReady`, `Move`, `routing.Load` in 6 files; product owner; tester; reviewer and documentalist read `release`, now `line/landing`'s `OnlyBumps`; `sample` reads `line`, and since M6b `line/landing` (`ClosedIssues`, which it read in `engine` before). True wrong-way edges: the facts should come in the role's input. The product owner's edge to `line/states` went through the contract on 2026-12-15 ([below](#the-product-owner-and-the-line-decided-2026-12-15)).
3. **The runner reads the issue's record and the line's states** (10 edges, `release` included, now `line/landing/release`: `engine.go`'s `releaseRequest` reads `Load` and `IsBranch`; `engine.go` uses backlog 51 times; `report` uses `line` 51 times and imports `sample`). Fixed by M5, M6d and by moving `report` above the line.
4. **Checks import the runner; `forge` imports checks** (4 edges). `gate` uses `agent.InGroup` and `KillGroup` (fixed by M5, `base/proc`) and `role.CheckConfig`; `kit/commitmsg` imports `role` too. `forge` imports `steer` (`PlacesOf`, `ParseCodeowners`): move the two parsers to `forge` or to `base`.
5. **The line's states import its landing** (2 edges since M6b: `line` → `line/landing`, the calls to the landing files that went to `engine` before, and `line` → `line/landing/release`, the former `line` → `release`). M6b moved the code and did not settle them: no step of this plan settles them yet.

`sample` stays a role, the auditor ([below](#the-auditors-code-into-its-role-2026-12-15)); its four other edges stay pending.

## Deletions (M9)

No line target ([the maintainer's decision of 2026-12-12](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#amendment-2026-12-12-no-line-target-nothing-kept-that-serves-nothing)): code that is relevant and needed stays, whatever its size. What `deadcode` reports goes now (M9a). The rest below goes on its own measure or decision, not to reach a count. The lines say each one's size, not a goal.

| What | Lines | State |
|---|---|---|
| `deadcode`'s findings (M9a) | 38 out of 131,320 | Done, 2026-12-12 ([below](#m9a-as-done-2026-12-12)) |
| `forge/command.go`, the `cmd:` forge | 615; 709 net with what only it reached | Done, 2026-12-12 ([below](#m9b-as-done-2026-12-12)) |
| The reviewer's lens residue (draft [#2795](https://github.com/JN0V/workline/pull/2795)) | 628 in `reviewer.go`; 8,250 with tests | On §5's measure: if `free2` is level ([ADR-0078 §5](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#5-no-dead-code-delete-on-measurement)) |
| `kit/codepick` | 2,367 | On §5's measure: once every role reads the repository |
| The rules marked delete in [the inventory](inventory.md) | Not summed | Each deleted when its role's rework finds it unused |
| `sample` | 4,271 | Kept: the auditor stays a role, its code moved |
| `inspector`, `wake` | 895, 1,196 | V1 decisions |

**Kept: the tester's curator.** It is meant to clean the tests; the maintainer kept it on 2026-12-12, and [#2883](https://github.com/JN0V/workline/issues/2883) turns it back on. The branch `origin/chore/remove-curator` is not merged.

### M9a as done, 2026-12-12

- **`deadcode` fails CI.** `tests/deadcode_test.go` runs it (golang.org/x/tools v0.54.0, pinned in test.yml's `rest` job) from every main package of the module, the shipped `cmd/workline` and the unshipped tools (`internal/checks/linters/gen`, `tests/evaluation/{liverate,meaning,summary}`), with every `workline_*` build tag on, once each for linux, darwin and windows. A function is dead when every system that builds its file reports it: one in a `_windows.go` file is judged on windows alone. A function it reports is deleted, moved into its package's tests, or kept with why in `tests/deadcode-kept.tsv`; a kept line no longer reported fails too.
- **What it does not hold:** a function live only in an unshipped main package or in a tagged engine (`worktext.Table.With`, `workline_alias`) counts as live, though the release binary never reaches it. The safe side: nothing live is deleted.
- **G4's "`deadcode` reports nothing outside `tests/deadcode-kept.tsv`"** ([ADR-0078, phase 4](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-4-structure-v2-and-deletions)), "reports 0" before the second amendment of 2026-12-12: §5 keeps the test hooks, and the 7 kept are hooks other packages' tests call.
- **The roots are the main packages, not the tests.** A function only tests reach is dead in the binary. With `-test`, deadcode reported nothing at `5a4337198`.
- **It reported 15** at `5a4337198`: 13 on every system, and the 2 Windows stubs on windows alone. 5 were moved into the tests that alone called them (the forge's conditional read, the developer's `body` and `mergeRequest`, the tester's `readIDs`, liverate's `weekly`). The 2 Windows stubs (`proc.inGroup`, `proc.killGroup`) were deleted. 7 test hooks are kept, each called from another package's tests. `worktext.Table.With` is live in the `workline_alias` engine.
- **Lines**, every tracked `.go` file but `_test.go`, all build tags: 131,320 in 445 files at `5a4337198`, 131,282 after (−38). Tests: 84,906 to 85,190 (+284, the check, its case and the moved helpers). Counted so at `6855d082f`, the tree gives 129,519 in 382 files, not the 129,432 in 376 above. The 87 lines apart are not explained.
- **What `deadcode` cannot catch** is still reached from the binary, by a command or a setting: the `cmd:` forge, `sample`, `inspector`, `wake`, the lenses. Those are the deletions left, each a feature deleted with its conformance cases: the `cmd:` forge in phase 4 (§10), `sample`, `inspector` and `wake` at V1, the lenses and `kit/codepick` on §5's measure. Anything else no role needs goes when its role is reworked. The curator is kept (above).

### M9b as done, 2026-12-12

- **Removed**: `internal/forge/command.go`, its process group helpers, the doctor's `forge-command` checks (3 rule codes), `follow`'s branch for a forge that keeps no verdict (only the command forge said so), `docs/spec/forge-command.md` and every page naming it. Reachable, not dead: `deadcode` reports the same 13 before and after, on linux and windows.
- **A configuration that still says `forge: cmd:…`** is refused by `forge.Open`, naming `github`, `gitlab`, `local` or `none`; `workline doctor` says it as its `forge-unknown` error, and `issues import`, which read no issue on a forge it could not open, now stops on it (case `forge/cmd-forge-refused`). No new rule code.
- **Its conformance cases**: 3 moved to the fake forge, as they test something else (`merge/project-default-leaves-merge-level`, `engine/from-a-merge-request-run-only-its-proposals-are-read`, `tester/frozen-closing-pr-drafts-unread`, the last on a new fake key `merge-requests-unread`); 10 deleted, each testing the command's protocol or a behaviour the fake forge's cases already hold. Unit tests counting forge calls (`line/states`) and the wake's refused write moved to the fake forge too.
- **Lines**, every tracked `.go` file but `_test.go`: 131,282 in 445 files at `fbfd6f633`, 130,573 in 442 after (−709). Tests: 85,190 to 84,704 (−486).
- **Left**: `forge.Closings` is now said by every forge; folding it into `Forge` (and `SpentOnSameBody`'s branch for a backlog that cannot say) is a cascade, not done here.

## Where each role's rules become one place

| Role | Today | One place after | Move |
|---|---|---|---|
| Product owner | `internal/backlog` (28 files, 192 sites, `backlog.go` alone 4,263 lines), `roles/product-owner/code` (28 sites), `engine/backlog.go`, `work/work.go` | `roles/product-owner/code/acts`, one file per act family | Readable at **M7a** (one file per family), in one place at **M7c** |
| Developer | `roles/developer/code` (80 sites), with strays: `line/claimwait.go` (`no-code-spent`), `kit/devmark/inert.go`, `agent/closing.go` | `roles/developer/code`; the strays are the engine's and sit in `line/states` | **M8** |
| Tester | `roles/tester/code` (131 sites), with strays: `backlog/proof.go`, `line/repro.go`, `line/outcome.go` (tries spent), `engine.go` (second reader) | `roles/tester/code`; the no-test protocol in `line/issue` | **M7b** |
| Reviewer | `roles/reviewer/code` (61 sites), with strays: `backlog/spec.go`, `engine.go:3949` | `roles/reviewer/code`; the spec holds in `line/issue` | **M7b**, and draft [#2795](https://github.com/JN0V/workline/pull/2795) |
| The engine about the roles | `line/states.go` (`stepOf`), 14 other files of `internal/line`, `engine.go`, the 13 landing files | `line/states` (who is due), `line/landing` (what merges), `runner` (the answer's contract) | **M6b** for landing, **M8** for states, **M10** for one `decide` |

**What keeps the inventory true: M3.** The table `tests/rules.tsv` names each rule code, its role and its file, and its test fails when a code appears, disappears or changes file without the table. Each move edits the paths in the table in the same pull request. Each deletion removes lines. The count per role is then a `cut | sort | uniq -c` away, and [ADR-0078 §12](../../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md) (no new rule code) becomes a test.
