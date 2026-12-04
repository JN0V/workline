# Structure and consolidation

Part 7 of 10 of [the course to V1](../course-to-v1-2026-12.md), kept whole as written on 2026-12-04.
The maintainer's thesis tested: modular, so testable alone, so robust; with integration tests between modules and a global simulator.

**Structural analysis of workline at `origin/main` 147bf70ee**

## Conclusions

1. **The owner is right that the blocks are invisible.** Only two of the ten blocks are directories (`internal/kit/`, `roles/*/code`). The rest is a flat list of 34 packages, and `internal/engine` hides three modules.
2. **The thesis is half right.** Packages already test alone and fast, and the small leaves are quiet. The fixes are in the protocols between role, line, forge and person, which no module-level test catches.
3. **"A role is a prompt" is not supported by the repository's own bench.** But most role code is not the role's: it is line mechanics and input preparation.
4. **Before V1, do move-only steps and one import rule.** A full re-cut delays V1, whose measured causes are craft and inputs, not layout.

## 1. Why the blocks are not visible

- **The tree is organised by an import rule, not by responsibility.** [docs/spec/layout.md](../../spec/layout.md) says "the core never imports a role" and leaves the core as "the other shared packages, as today".
- **`internal/engine` (13,291 lines) is three modules:**
  - the role runner, `engine.go` (4,649 lines);
  - the merge policy, about 4,050 lines in `merge.go`, `follow.go`, `settle.go`, `uptodate.go`, `candidate.go`, `queue.go`, `lostchecks.go`;
  - the applying of backlog acts, `backlog.go` (1,127 lines).
- **The product owner's "post" is `internal/backlog` (11,843 lines)**, under a neutral name. Its role folder holds 2,970 lines, of which `Pre` is one 1,111-line function.
- **`internal/contract` satisfies the rule in letter only.** Its `Role` struct has role-shaped slots (`Code`, `Tests`, `Review`, `Docs`, `DocsSample`) with `Held`, `Overlapping`, `ClaimHours`, `RoundDue`. The engine imports no role but knows the developer's claims.
- **Imports run the wrong way in six places:**
  - `kit/devmark` and `kit/testmark` import `backlog`, for labels and kinds;
  - the product owner imports `engine` and `line`, for input-name constants;
  - the developer imports `line` (`Move`, `Runs`, `PersonReady`);
  - `cmd/workline` imports three roles' code directly;
  - `gate` imports `agent`, to kill a process group;
  - `report` imports `engine`, `line` and `sample`.
- **`cmd/workline/main.go` is 3,395 lines and 79 functions.**
- **The map's overlaps are confirmed**: lost checks in `line` and `engine`, release hold in `line/hold.go`, `forge/hold.go` and `internal/release`, "review" in four places.

## 2. The thesis, tested

**Isolation at test level already exists.**
- Every package test passes alone in under 2 s, except `forge` (22 s), `doctor` (21 s), `engine` (10 s), `cmd` (35 s) and `tester` (5 s).
- The simulator takes 348 s; the whole run took 6 min 13 s at `-p 4`.
- No package test needs another package beyond its own imports. The fake forge lives inside `forge`.

**Isolation at compile level does not.**

| Package | Own lines | Internal packages pulled in | Their lines |
|---|---|---|---|
| `forge` | 13,457 | 3 | 480 |
| `tick` | 457 | 30 | 61,688 |
| `contract` | 484 | 16 | 33,548 |
| `kit/devmark` | 1,209 | 10 | 28,507 |
| developer | 7,459 | 34 | 62,547 |

The earlier analysis called the tick "already a unit". Its API is; its dependencies are not.

**Where the fixes went** (183 fix commits since 11-15, 146 touching Go):

| Package | Fixes | With a test changed in the same package |
|---|---|---|
| `engine` | 42 | 23 |
| developer | 32 | 22 |
| tester | 28 | 18 |
| `line` | 25 | 9 |
| `forge` | 21 | 13 |
| `backlog` | 16 | 8 |
| reviewer | 13 | 6 |
| `kit/devmark` | 10 | 2 |

- **Leaves are quiet**: `scale`, `intent`, `verdict`, `pathglob`, `clock`, `gate`, `routing`, `linters` took 0 fixes; `packs` and `work` 1 each. `steer` (382 lines) is the exception, with 5.
- **Fixes cross boundaries**: 60 of 146 (41%) touch two packages or more; `engine` with `forge` is the top pair (12).
- **Proof is often outside the package**: 71 fixes changed a test in every package they touched, 31 in some, 42 only elsewhere, 2 none. 76 came with a conformance case.
- **Subjects are about protocol**, by keyword, overlapping: waits, rounds and states 79, a person's yes or comment 43, forge or CI behaviour 40.
- **`kit/devmark` is the hottest per line**: it is the seam between developer, engine and line, and it is still moving.

**Verdict.**
- **True**: big mixed packages draw the fixes, and you cannot name what is responsible.
- **Not shown**: the leaves may be robust because they do simple, converging things, not because they are separate.
- **False as a route to V1**: [diagnosing-a-role-findings.md](../diagnosing-a-role-findings.md) gives each role's first cause as craft or model, an input cut by pre-code, or a sentence the engine writes. Robust modules would not have moved those scores. The simulator and conformance cases are the tests that match the real failures.

## 3. Code for roles

**Principle:** a role owns its judgement and the fixed checks of its own craft that still run with agent `none`; whatever moves work, talks to the forge or remembers between runs belongs to the line.

| Role | Prompt lines | Go lines | Legitimately its own | Mechanics that belong in shared modules |
|---|---|---|---|---|
| committer | 26 | 802 | all: message, secrets, identity | none |
| developer | 38 | 7,459 | `bounds`, `prbounds`, `proof`, `gates` | `review.go` (1,435, the round loop), `pullrequest`, `conflict`, `widen`, `said` |
| tester | 156 | 10,044 | `redfirst`, `green`, `frozen`, `measure`, `build`, `junit` | objection rounds, `runcache`, input picking in `write` |
| reviewer | 445 | 9,259 | fixed rules, re-finding quotes | `reads`, `reach`, `parts`, `diff` (inputs); `record`, `once`, `resolve` (memory, threads) |
| documentalist | 114 | 13,861 | suspect docs, hygiene, budgets | `parts`, `reader`, judge orchestration |
| product owner | 486 | 2,970 | little | `Pre` (inputs); `backlog` is its real post |

- **Where the owner is wrong**: deleting the input-preparing code was benched and gave results "equal within noise at 1.6 to 2.8 times the tokens". That code earns its place. It should be one shared module, not five copies.
- **Judgement written as code** is the thing to hunt: `reviewer/weigh.go`, parts of `backlog.Decide`. Each move needs a failing case ([ADR-0077 §4](../../adr/0077-each-decision-where-it-can-be-proven.md)).

## 4. Target structure

Layers import downward only; a table in the existing `tests/imports_check_test.go` enforces it.

```
cmd/workline/   one file per command
internal/
  base/     clock pathglob gitrange scale intent verdict vocab* proc*
  forge/    api  github/ gitlab/ local/ fake/
  guards/   gate linters packs codenav steer commitmsg testdef
  runner/   role contract agent judge run inputs
  line/     state routing due stall wake work marks
  merge/    policy follow settle uptodate candidate queue lostchecks hold
  backlog/  acts apply
  audit/    sample report
  machine/  doctor hooks setup tools rolefs accept
roles/<name>/   role.yaml prompts criteria code (own guards only)
tests/          conformance simulator evaluation
```

`*` marks a new package.

| Unit | Responsibility and contract | Tested alone by |
|---|---|---|
| `base` | Shared words and pure helpers; no I/O. `vocab` holds labels, kinds, input names | tables |
| `forge` | One interface (11 core methods today), three adapters; imports `base` | one adapter suite run on fake, GitHub and GitLab recordings |
| `guards` | Repo and range in, findings out; no forge, no agent | fixture repositories |
| `runner` | Role, target and agent in; proposals and verdict out; names no role | a fixture role, a fake agent |
| `line` | Forge facts in, next step out | pure `decide(facts)` tables, then the simulator |
| `merge` | Merge request and policy in, merge, wait or hold out | fake-forge scenarios |
| `backlog` | Proposed acts in; done, asked or dropped out | as today |
| roles | Run folder in, run folder out; import `base`, `forge/api`, `guards`, `runner/contract`, `line/marks` | `Pre` and `Post` on a folder |

**Moves:**
- `engine/{merge,follow,settle,uptodate,candidate,queue,lostchecks}.go`, `line/{lostchecks,hold}.go`, `internal/release` → `merge/`
- `engine/backlog.go` → `backlog/apply`
- `engine/engine.go` → `runner/run`
- `tick` → `line/due`; `kit/*mark` → `line/marks`
- `kit/codepick`, `kit/worktree` → `runner/inputs`
- `internal/review` → `machine/accept`, which ends one of the four "reviews"

## 5. Cost and order

**It does not raise a role score; done whole, it delays V1.** But [ADR-0070](../../adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md) already commits the layout before 1.0, and move-only steps are cheap here.

**Before V1, each step one pull request, on a quiet line** (open line pull requests will conflict):
1. Add the layer table to the import check, with today's six wrong-way imports listed as pending. No file moves.
2. Split `main.go` per command, inside the same package.
3. Extract `vocab` and `proc`; the kit, product owner, developer and gate imports then point down.
4. Move the merge files out of `engine`.
5. Regroup directories by layer, one layer at a time.
6. One behaviour cut: split `stepOf` into gather and decide, as the earlier analysis said.

**After V1:** split forge into API and adapters, move the developer's round loop to the line, fold `backlog` and the product owner together, shrink the contract's role-shaped slots, share the input preparation. Each needs a bench.

**Proof for each move:**
- `go build` and `go test -count=1 ./...` pass;
- the 2,536 cases pass with `pending.txt` (3 lines) unchanged;
- the simulator passes, same tick twice;
- `git diff -M --stat` shows renames only, with test files changed in import paths alone.

## Where I am unsure

- **"Failing test" is a proxy**: I counted a test file changed in the same package, and did not run tests at parent commits.
- **Keyword classes are approximate**; 27 subjects matched none.
- **One test fails here**: `TestGreenNamesTheMergeBaseOfMain` in the tester package, also when run alone, on an export without `.git` and git 2.53. I did not find the cause, nor confirm it on CI.
- **Timings were taken under parallel load.**

---

Previous: [The engine's module map](06-engine-module-map.md) · [Index](../course-to-v1-2026-12.md) · Next: [Structure v2 and the tests](08-structure-v2-and-tests.md)
