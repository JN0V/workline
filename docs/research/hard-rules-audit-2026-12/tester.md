# Tester: the hard-coded rules on its judgement and output

Part of [the hard-coded rules on each role, audited](README.md) (2026-12-08), read only at `origin/main` `d6ed7459e`. `T/` stands for `roles/tester/`.

## Summary

1. The maintainer's charge of checks on keywords is true twice: the tester's own doc tests grep keywords (4 of 16 held-out cases), and the engine reads keywords in the tester's answer.
2. Doc-test examples: `wl-2590` asks a page for `/(?i)\bauthor\b/` and `(silen|stall|no word)`; `dc-162` wants "no effect" then "esp8266" ([#2787](https://github.com/JN0V/workline/issues/2787)); `dc-137` looks for `lastByTopic`; `wl-1913` ([#2786](https://github.com/JN0V/workline/issues/2786)).
3. Their cause is three prompt mandates: "one test for each scenario", "check the Then, exactly", and no exit for a prose scenario (`T/prompts/instruction.md:5,27,68,100`).
4. Engine keywords: reason prefix `kept as today` (`T/code/kept.go:12`), a 4-kind `proof:` enum (`T/code/proof.go:48`), `Five whys` form (`T/code/objection.go:735`), objection `kind:` by substring (`objection.go:141`), a failing-line word list (`T/code/redfirst.go:205`).
5. The engine writes "Not tested, no test can check it" and "Unproven" over scenarios the tester said are guarded by an existing test (`T/code/write.go:1025,1080-1090`); wrong in 4 held-out outputs.
6. KEEP, as facts only the engine proves: red on base, green on head, frozen blob, write fence, lint on the tests, loop guards, the 3-exchange bound, curator proofs, second-reader format.
7. PR [#2758](https://github.com/JN0V/workline/pull/2758) removes the code picker and `needs:` for `claude` and adds prompt guidance; it removes no engine check on the tester's output.
8. Top 1: a prose scenario takes "no test, review reads it", and the Draft states the tester's reason as a fact. Hinges on `dc-137`, `dc-162`, `wl-1913`, `wl-2590`.
9. Top 2: hand over in the tester's words instead of blocking (green on base for a non-bug, all guards, unknown proof kind). Hinges on `wl-1875`, `wl-1892`, `wl-1911`.
10. Top 3: a free-form objection read by the agent; no mandatory `test:/scenario:/kind:/why:`, no forced five whys, a rewrite may touch more than one file. No held-out case plays the objection event; live, 4 of 4 `need` objections were misrouted.
11. Top 4: delete the `setupSign` word list; the judge or the tester reads each failing line. Hinges on `dc-164`, `wl-2556`; costs one call a Draft.
12. Top 5: no magic phrase, no "two helpers at most", fuzzy scenario-name match, and an existing test may be updated when its behaviour changes.
13. About 20 conformance cases are rewritten and 3 deleted (`objection-unreadable-said`, `objection-five-whys-missing-refused`, `objection-missing-two-files-refused`).
14. Nothing here is measured. Baseline is 5.94 of 10; one case is about 0.6 point; I found no per-case baseline scores.
15. Caveat: I read the sealed held-out tester cases, as the task asked; tops 1, 2 and 4 are informed by them, so a fix citing a case moves it to the tune set.

## 1. What PR #2758 already does (not re-proposed)

- **Writing call, `claude`:** no picked code, no `code-lines-max` cut; `writeReading` states facts only.
- **Objection answer, `claude`:** a read tree at the Draft's head; "Lacks code" (`needs:`) and the interface pick leave its task.
- **Prompt:** "test what it does, where it shows", "try to cheat each test", and a text Then checked by "the subject and the claim together in the place the scenario names".
- **Gap:** it still mandates a text test for a doc scenario; "no test, a reviewer reads it" ([#2787](https://github.com/JN0V/workline/issues/2787), second scenario) is not offered.
- **Also open:** [#2751](https://github.com/JN0V/workline/pull/2751) rewords "Sent to the product owner" as a fact, routing kept; [#2714](https://github.com/JN0V/workline/pull/2714) has the agent judge a `kind: need` first ([#2678](https://github.com/JN0V/workline/issues/2678)).

## 2. Before the agent is asked (`T/code/write.go`, `Pre`)

| # | Where | What it does | Example | Added by | Human test | Rec. |
|---|---|---|---|---|---|---|
| A1 | `write.go:153` `issue-not-ready` | Refuses an issue without the needs-tests or ready label | case `write-issue-not-ready` | [#652](https://github.com/JN0V/workline/pull/652) | A tester takes accepted work only | KEEP (state fact) |
| A2 | `write.go:161` `no-named-scenario` | Refuses, no agent, when the parser (`internal/work/scenarios.go:53`) finds no named Given/When/Then | case `write-scenarios-unnamed` | [#652](https://github.com/JN0V/workline/pull/652) | A tester tests prose criteria; would not send a ticket back for layout | LOOSEN: give the Validation whole, the agent names what it tests |
| A3 | `write.go:193,203`, `tester.go:571-592` | No Draft can open, a setting missing, the test command cannot run | cases `no-command-blocks`, `write-test-command-fails-before-agent` | [#1280](https://github.com/JN0V/workline/issues/1280), [#1333](https://github.com/JN0V/workline/issues/1333) | Facts | KEEP |
| A4 | `proof.go:120` `sent-back-unchanged` | Same body digest after "no test possible" goes to Blocked | case `no-test-sent-again-unchanged-blocked` | [#822](https://github.com/JN0V/workline/pull/822) | "Nothing changed, same answer" | KEEP (loop guard on a digest) |
| A5 | `write.go:295` `writeCode`, `fit.go`, `needs.go` | Picks and cuts the code given | 9 of 19 answers "Lacks code" on 12-03/04 | [#1047](https://github.com/JN0V/workline/issues/1047), [#1159](https://github.com/JN0V/workline/issues/1159) | A tester reads the repository | Done by [#2758](https://github.com/JN0V/workline/pull/2758) for `claude` |

## 3. The answer's shape (`Post`)

| # | Where | What it does | Example | Added by | Human test | Rec. |
|---|---|---|---|---|---|---|
| O1 | `write.go:1117` `not-the-agents` | A stray `comment`, `label` or `verification` refuses the answer whole | contract test only | [#654](https://github.com/JN0V/workline/pull/654) | The fence is right; discarding the tests is not | LOOSEN: drop the entry, warn |
| O2 | `role.yaml` `duties.writes` | A patch outside test-paths refuses the proposal | case `write-product-file-refused` | [#652](https://github.com/JN0V/workline/pull/652) | A tester writes no product code | KEEP (security). Unsure: Go `testdata/` is in no pack's test-paths (`internal/packs/builtin/go.yaml:7`) |
| O3 | `covers.go:71,92` `covers-unknown-scenario` | The scenario name must match exactly, case and bold aside | case `write-code-key-names-no-scenario` | [#1292](https://github.com/JN0V/workline/pull/1292) | Nobody rejects tests for a typo in a table | LOOSEN: match with `norm()`, a miss is a warning |
| O4 | `covers.go:45,106,121` | One `covers` entry per scenario; asked again once, then the issue blocks | cases `write-scenario-without-test`, `write-declared-no-entry-asked-again` | [#652](https://github.com/JN0V/workline/pull/652), [#1292](https://github.com/JN0V/workline/pull/1292) | Saying what covers what is normal; the block is rigid | LOOSEN the block: open the Draft with the scenario "not declared" |
| O5 | `covers.go:207,212` | Each declared id must be among the tests proven red | case `write-declared-test-missing` | [#1292](https://github.com/JN0V/workline/pull/1292) | The match is a fact | KEEP the match; LOOSEN the block (low) |
| O6 | `write.go:495` `test-line-changed`; `tester.go:443`; prompt l.55, 108 | The tester may only add lines to an existing test file | cases `write-existing-test-line-changed-refused`, `objection-rewrite-base-line-refused` | [#1259](https://github.com/JN0V/workline/issues/1259), [#1290](https://github.com/JN0V/workline/pull/1290) | A tester updates the old test when behaviour changes. In `wl-2556` it notes an existing case "will need updating" and may not do it | LOOSEN: allowed when declared and proven green before, red after. KEEP `base-test-skipped` |
| O7 | `proof.go:48`; `internal/backlog/proof.go:35,84` | `proof:` is one of 4 kinds; another word blocks | case `proof-kind-unknown-blocks` | [#767](https://github.com/JN0V/workline/pull/767) | In `wl-1875` the owner's answer was "the failing nightly run is the proof", a kind the enum lacks | LOOSEN: unknown kind read as `none` with the tester's words |
| O8 | `proof.go:44,57`; `backlog/proof.go:71` | A kind needs a reason; flaky needs a test name a shell can take | case `proof-flaky-names-no-test-blocks` | [#767](https://github.com/JN0V/workline/pull/767) | The name goes into a command | KEEP |
| O9 | `needs.go:22,64` | `needs:` note parsed for paths | case `call-files-needed` | [#1092](https://github.com/JN0V/workline/pull/1092) | A tester opens the file | Done by [#2758](https://github.com/JN0V/workline/pull/2758) for `claude` |
| O10 | `write.go:462` `no-test-written` | No patch, kind or note: retried, then "tries spent" (`internal/line/outcome.go:178`) | `wl-1892`, `wl-1911` ("loops on 'no test file proposed', about 20 minutes a try") | [#652](https://github.com/JN0V/workline/pull/652), [#776](https://github.com/JN0V/workline/pull/776) | A human hands a docs task on in one sentence | KEEP. Partly fixed by [#2039](https://github.com/JN0V/workline/pull/2039); unsure whether the two cases still fail on main |
| O11 | `kept.go:12` `keptPrefix` | A reason starting with "kept as today" flips a test from must-be-red to must-be-green | cases `write-kept-as-today-*` (3) | [#1403](https://github.com/JN0V/workline/pull/1403), [#2223](https://github.com/JN0V/workline/pull/2223) | A tester says "regression guard" in any words | LOOSEN to a fact: a declared test green on base with a reason is a guard, or a `guard: true` field |
| O12 | `write.go:1025,1080-1090` | The engine writes "Not tested, no test can check it" and "Unproven… No test proves them" over every scenario with a reason, including "guarded by `<existing test>`" | outputs of `dc-164`, `wl-2308`, `wl-2645`, `wl-2659` | [#1293](https://github.com/JN0V/workline/issues/1293), [#2176](https://github.com/JN0V/workline/pull/2176) | A judgement in the tester's name, false when a guard is named; the scorer had to be patched for it | DELETE both sentences; state "No new test: `<the tester's reason>`" |
| O13 | `refusal.go:51`, `said.go:71` | The same findings twice in a row is a final block | case `write-lint-finding-twice-blocked` | [#1725](https://github.com/JN0V/workline/pull/1725) | "You sent the same thing" | KEEP |
| O14 | `write.go:991` `assumes:` | Printed under "Assumed", never blocks | every held-out Draft | [#1110](https://github.com/JN0V/workline/pull/1110) | Useful | KEEP |

## 4. The red proof

| # | Where | What it does | Example | Added by | Human test | Rec. |
|---|---|---|---|---|---|---|
| R1 | `tester.go:387-407` `test-green-on-base` | A new test green or skipped on base is refused; one re-ask, then the issue blocks | `wl-1875`; cases `new-test-green-on-base-refused`, `write-green-on-base-not-opened` | [#649](https://github.com/JN0V/workline/pull/649), [#1156](https://github.com/JN0V/workline/issues/1156) | The fact is the role's mission. The block is not: a tester says "already true today" and hands over | KEEP the fact; LOOSEN the end for a non-bug |
| R2 | `tester.go:405` | Guards with no red test beside them are refused | case `feature-all-green-asked-again-kept` | [#2223](https://github.com/JN0V/workline/pull/2223) | "Everything already holds; the suite is the proof" | LOOSEN: record as `existing-suite`, guards named |
| R3 | `redfirst.go:205` `setupSign`; `tester.go:473`; `judged.go:98` | A word list on the failing line (`curl:`, `404 not found`, `dead link`, `connection refused`…) sends the reds to a judge | [#2482](https://github.com/JN0V/workline/issues/2482) | [#2504](https://github.com/JN0V/workline/pull/2504) | A tester reads why each test failed. The list only passes, but misses `dc-164` (red because a header did not compile) | DELETE the list; the judge or the tester reads every failing line |
| R4 | `role.yaml` `build-errors`, `build.go`, `judged.go` | Per-ecosystem regexps tell a missing name; a miss goes to the judge | `wl-2659` (`red-judged`) | ADR-0065 | Data, pass-only | KEEP |
| R5 | `write.go:533` `no-new-test` | Files written, the runner ran none | cases `write-no-new-test-*` | [#1149](https://github.com/JN0V/workline/issues/1149) | A fact | KEEP |
| R6 | `write.go:731-826` `tests-lint` | Project gates and the reviewer's blocking rules run on the tests | cases `write-lint-finding-asked-again`, `write-reviewer-rule-asked-again` | [#764](https://github.com/JN0V/workline/pull/764), [#966](https://github.com/JN0V/workline/pull/966), [#1040](https://github.com/JN0V/workline/issues/1040) | CI red on your tests: fix it | KEEP |
| R7 | `write.go:821` `tests-lint-gate-not-run` | A gate that did not run blocks the issue at once | case `tests-not-linted-not-ready` | [#1738](https://github.com/JN0V/workline/issues/1738) | Not the tester's fault; the pull request runs it again | LOOSEN to a warning |
| R8 | `repro.go:27` | A bug with all tests green: "could not reproduce this bug", reporter asked | case `bug-green-on-base-asks-its-reporter` | [#876](https://github.com/JN0V/workline/pull/876) | The conclusion may be the test's fault; unsure how often | KEEP, flagged |
| R9 | `proof.go:61` | A bug may not take `existing-suite` or `docs-checks` | none seen | [#876](https://github.com/JN0V/workline/pull/876) | Reasonable | KEEP |
| R10 | `tester.go:838,907` | Report missing, proof over time | cases `no-report-blocks`, `write-proof-past-its-time` | [#1197](https://github.com/JN0V/workline/issues/1197) | Facts | KEEP |

## 5. Objections, green proof, second reader, curator

| # | Where | What it does | Example | Added by | Human test | Rec. |
|---|---|---|---|---|---|---|
| J1 | `objection.go:72,128,418` | An objection must hold `test:`, `scenario:`, `kind:`, `why:`; else "Not answered", no agent | case `objection-unreadable-said` | [#654](https://github.com/JN0V/workline/pull/654) | A tester reads "this test is wrong because…" and answers. A person's comment is already free-form (`objection.go:362`) | LOOSEN: the marker and the thread's line suffice |
| J2 | `objection.go:46,141,428` | Kind found by substring; `need` moves the issue to refine with no agent | 4 of 4 were about test strength ([#2678](https://github.com/JN0V/workline/issues/2678)) | [#654](https://github.com/JN0V/workline/pull/654) | A tester reads before passing on | In progress ([#2714](https://github.com/JN0V/workline/pull/2714), [#2751](https://github.com/JN0V/workline/pull/2751)); the enum goes with J1 |
| J3 | `objection.go:421-426` | The scenario named must be the issue's | same case | [#654](https://github.com/JN0V/workline/pull/654) | As J1 | LOOSEN with J1 |
| J4 | `objection.go:416` | Three answers, then the product owner, then Blocked | cases `objection-past-third-*`, `objection-again-after-settling-blocked` | ADR-0055 | A bound on a dispute is fair | KEEP |
| J5 | `objection.go:433,735,739`; `internal/whys/whys.go:49` | The third answer must hold a `Five whys` note in a fixed form, or it is refused | case `objection-five-whys-missing-refused`; no live firing found | [#671](https://github.com/JN0V/workline/pull/671) | Nobody refuses a third answer for a missing form | LOOSEN: offered, posted when given |
| J6 | `objection.go:730` `no-reason` | An answer with no note is refused | case `answer-refused-said-in-the-thread` | [#654](https://github.com/JN0V/workline/pull/654) | Fair minimum | KEEP |
| J7 | `objection.go:806,820` | A rewrite touches one file, whole, never a diff | cases `objection-missing-two-files-refused`, `objection-missing-new-file-elsewhere-refused-said` | [#654](https://github.com/JN0V/workline/pull/654), [#1668](https://github.com/JN0V/workline/issues/1668) | Fixing a test often touches its helper | LOOSEN; keep "never overwrite another's file" |
| J8 | `objection.go:853` | A rewrite must be red on base | case `objection-rewrite-green-refused` | [#654](https://github.com/JN0V/workline/pull/654) | A fact | KEEP |
| J9 | `objection.go:213` | Reads "on pull request N, `file:line`" in the developer's why | case `objection-missing-gives-the-code-and-says-lacking` | [#1416](https://github.com/JN0V/workline/issues/1416) | Pass-only | Moot once the answer reads ([#2758](https://github.com/JN0V/workline/pull/2758)) |
| J10 | `frozen.go:345` `tester-test-changed` | A frozen test changed by another blocks | case `frozen-test-changed-blocks` | [#649](https://github.com/JN0V/workline/pull/649) | A blob, the core guard | KEEP |
| J11 | `green.go:269,505,508` | Red on head, flaky, frozen test missing | cases `green-red-on-head-blocks`, `green-flaky-blocks` | [#664](https://github.com/JN0V/workline/pull/664), [#1263](https://github.com/JN0V/workline/pull/1263) | Facts | KEEP |
| J12 | `internal/engine/engine.go:2869-2877` | Second reader answers `NO OBJECTION` or `OBJECTION:`; one more answer only | cases `second-reader-*` (11) | [#2498](https://github.com/JN0V/workline/pull/2498) | A miss passes, and is said | KEEP |
| J13 | `removal.go:42`, `curate.go:690-708` | Curator removes whole tests, 5 at most, each explained, coverage and mutants kept | cases `curate-*` | [#668](https://github.com/JN0V/workline/pull/668) | Deleting tests needs proof | KEEP |

## 6. Prompt lines that mandate mechanically (`T/prompts/instruction.md`)

| # | Line | Text | Problem | Rec. |
|---|---|---|---|---|
| P1 | 5, 109 | "one test for each scenario"; "two helpers at most"; "nor test more than the scenarios say" | Counts, from [#652](https://github.com/JN0V/workline/pull/652), never measured; contradicts `covers`, which takes several tests | DELETE the helper cap; LOOSEN to "what each Then needs" |
| P2 | 27 | "Check the Then, exactly: the value, the message" | On a doc scenario it yields exact-wording tests (`dc-162`) | LOOSEN: the fact, not the words, unless the words are the contract |
| P3 | 32-41 | "Never find words in a source as a stand-in" | Good guidance ([#2227](https://github.com/JN0V/workline/pull/2227)) | KEEP |
| P4 | 40 | Fixed phrase "outside the runner: …" | I found no code reading it (unsure) | KEEP the idea, drop the wording |
| P5 | 55, 108 | Only add to an existing file; never change a test | Mirrors O6 | LOOSEN with O6 |
| P6 | 59-63 | `GIT_CONFIG_GLOBAL`, `t.Setenv(…)` | workline's own lesson ([#944](https://github.com/JN0V/workline/pull/944)) in a prompt for any project | Move to project instructions or a pack |
| P7 | 64-67 | No tracker code | Mirrors a lint | KEEP while the lint stands |
| P8 | 68-70, 100-106 | No test only for "a person's look, a feeling"; `docs-checks` only for the issue as a whole | A prose scenario in a code issue has no exit but a text test | LOOSEN: `reason: prose, review reads it`, per scenario |
| P9 | 107, 110 | Test files only; the project's framework only | Fence and normal habit | KEEP |
| P10 | 71-83 | "kept as today" and its three variants | Teaches the magic phrase of O11 | Rewrite with O11 |

## 7. Recommendation table

| Rule | Where | Rec. | Confidence |
|---|---|---|---|
| A1 issue not ready | `T/code/write.go:153` | KEEP | high |
| A2 no named scenario | `T/code/write.go:161` | LOOSEN | medium |
| A3 settings, command, Draft | `T/code/write.go:193,203` | KEEP | high |
| A4 sent back unchanged | `T/code/proof.go:120` | KEEP | medium |
| O1 stray entry refuses whole | `T/code/write.go:1117` | LOOSEN | medium |
| O2 write fence | `T/role.yaml` | KEEP | high |
| O3 scenario name exact | `T/code/covers.go:71,92` | LOOSEN | high |
| O4 entry per scenario, block | `T/code/covers.go:45,106,121` | LOOSEN the block | medium |
| O5 declared id found | `T/code/covers.go:207,212` | KEEP match | low |
| O6 only add to existing test | `T/code/write.go:495` | LOOSEN | medium |
| O7 proof kind enum | `T/code/proof.go:48` | LOOSEN | high |
| O8 proof reason, flaky name | `T/code/proof.go:44,57` | KEEP | high |
| O10 no test written | `T/code/write.go:462` | KEEP | medium |
| O11 "kept as today" prefix | `T/code/kept.go:12` | LOOSEN to a fact | high |
| O12 "no test can check it", "Unproven" | `T/code/write.go:1025,1080-1090` | DELETE | high |
| O13 repeated refusal | `T/code/refusal.go:51` | KEEP | high |
| R1 green on base | `T/code/tester.go:387-407` | KEEP fact, LOOSEN end | medium |
| R2 guards need a red test | `T/code/tester.go:405` | LOOSEN | medium |
| R3 `setupSign` word list | `T/code/redfirst.go:205` | DELETE | medium |
| R4 build-errors, judge | `T/role.yaml`, `T/code/judged.go` | KEEP | high |
| R5 no new test ran | `T/code/write.go:533` | KEEP | high |
| R6 tests lint | `T/code/write.go:731` | KEEP | medium |
| R7 gate not run blocks | `T/code/write.go:821` | LOOSEN | medium |
| R8 bug not reproduced | `T/code/repro.go:27` | KEEP | low |
| J1, J3 objection form | `T/code/objection.go:72,128,418-426` | LOOSEN | high |
| J2 kind by substring | `T/code/objection.go:141,428` | in progress, then DELETE | high |
| J4 three exchanges | `T/code/objection.go:416` | KEEP | high |
| J5 five whys mandatory | `T/code/objection.go:735,739` | LOOSEN | medium |
| J7 one file, whole | `T/code/objection.go:806,820` | LOOSEN | medium |
| J8, J10, J11 red, frozen, green | `objection.go:853`, `frozen.go:345`, `green.go:505` | KEEP | high |
| J12 second reader words | `internal/engine/engine.go:2869` | KEEP | high |
| J13 curator proofs | `T/code/curate.go:690-708` | KEEP | medium |
| P1 counts | `T/prompts/instruction.md:5,109` | DELETE / LOOSEN | high |
| P2 "exactly" | `T/prompts/instruction.md:27` | LOOSEN | high |
| P6 git isolation | `T/prompts/instruction.md:59` | move | medium |
| P8 no exit for prose | `T/prompts/instruction.md:68,100` | LOOSEN | high |

## 8. Top 5 changes and the conformance cases they touch

1. **A prose scenario needs no keyword test** (P2, P8, O12).
   - Hinges: `dc-137` `[bound-checked]`, `dc-162`, `wl-1913`, `wl-2590`; O12 mislabels `dc-164`, `wl-2308`, `wl-2645`, `wl-2659`.
   - Rewrite: `write-unproven-scenario-said`, `write-untestable-said`, `write-declared-reason`, `write-kept-as-today-guard-named`. Delete: none.
2. **Hand over in the tester's words rather than block** (R1 end, R2, O7, O4 end).
   - Hinges: `wl-1875` `[goes-on]`, `wl-1892`, `wl-1911` `[hands-over]`.
   - Rewrite: `proof-kind-unknown-blocks`, `feature-all-green-asked-again-kept`, `write-green-on-base-not-opened`, `replay-trial-56-green-on-base-asked-again`, `write-scenario-without-test`. The bug cases stay.
3. **A free-form objection read by the agent** (J1, J2, J3, J5, J7).
   - Hinges: no held-out case; live figures in the summary.
   - Delete: `objection-unreadable-said`, `objection-five-whys-missing-refused`, `objection-missing-two-files-refused`.
   - Rewrite: `objection-completed-in-a-reply`, `objection-need-to-product-owner`, `objection-need-applied-from-the-default-branch`, `objection-missing-new-file-elsewhere-refused-said`.
4. **The failing line read by judgement, not a word list** (R3).
   - Hinges: `dc-164` `[red-for-its-then]`, `wl-2556` `[objection-shown]`.
   - Rewrite the unit tests in `T/code/redfirst_test.go`, `runtime_red_test.go`, `runtime_line_test.go`. No case deleted.
5. **No magic phrase, no count, an old test may be updated** (O11, P1, O6, O3).
   - Hinges: `wl-2556` (the existing case it could not update).
   - Rewrite: `write-kept-as-today-guard-test`, `-guard-named`, `-said`, `write-existing-test-line-changed-refused`, `objection-rewrite-base-line-refused`, `write-code-key-names-no-scenario`, `write-one-test-a-scenario`.

## 9. Caveats

- **Proof still owed:** ADR-0077 §4 asks each move from code to prompt for a failing case or a held-out measure, tokens stated.
- **Not checked:**
  - the reviewer's mechanical rules that R6 applies to tests;
  - the product owner writing "Said in the docs" scenarios, the upstream cause of top 1;
  - `internal/line` handling of tester outcomes beyond `outcome.go:178`.
- **"Added by"** is the first commit `git log -S` finds for the rule's code or text, not a reading of each pull request.
