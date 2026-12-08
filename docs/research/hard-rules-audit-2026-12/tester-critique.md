# Tester: a critique of the audit

An independent critique of [the tester's audit](tester.md), part of [the hard-coded rules on each role, audited](README.md) (2026-12-08). Written by a run other than the audit's, which checked each recommendation against the code.

Verified at `d6ed7459e`; read-only, nothing pushed or commented. The cited code is where the audit says, except where noted.

**Per recommendation (LOOSEN / DELETE)**
- **A2** no named scenario — DISAGREE. `internal/work/scenarios.go:38-52` already names an unnamed Given by its Then. Scenario names key `covers`, the frozen record, the Verification, Unproven and objections, so agent-invented names leave them unanchored. No live firing is cited.
- **O1** stray entry refuses whole — AGREE. Drop the entry and warn, never apply it; the gain is small, since only a contract test fires it.
- **O3** exact scenario name — AGREE. `sameScenario` (`covers.go:71`) already ignores case, bold and colon; `norm()` (`write.go:1155`) is already used for objections. Keep an unmatched entry a finding, not a silent drop.
- **O4** entry per scenario, block — AGREE WITH CAUTION. After the one re-ask, list the scenario under Unproven so the reviewer weighs it; keep the block when no scenario at all is declared.
- **O5** loosen the block — AGREE WITH CAUTION. Same condition as O4; the id match stays.
- **O6 / P5** add-only on an existing test file — DISAGREE as written. [#1259](https://github.com/JN0V/workline/issues/1259) kept add-only on purpose ("what stays hard, because it converges"). "Green before, red after" also passes a weakened or inverted assertion. The developer already updates old tests when it builds, so the gain is small. Lighter: the tester names the test to update in an `assumes:` note.
- **O7** proof-kind enum — AGREE WITH CAUTION. Ask again once with the four kinds, then read as `none` in its words; a typo of `flaky-n-of-n` must not silently lose its N runs. This is what really moves `wl-1875`: it is a bug, and `bugProof` (`repro.go:82`) lets `none` through.
- **O11 / P10** "kept as today" prefix — AGREE with a `guard: true` field. DISAGREE with "any green test with a reason is a guard": that turns R1 into a formality. [#2223](https://github.com/JN0V/workline/pull/2223) ignored a `guard: true` key to add no setting, so this reverses a recent choice knowingly.
- **O12** "no test can check it", "Unproven" — AGREE WITH CAUTION. The wording is false for "guarded by `<test>`" (`write.go:1025,1080-1090`), and the prompt itself teaches that reason (`instruction.md:76`). But [#1403](https://github.com/JN0V/workline/pull/1403) exists because the tester falsely claimed a guard, and [#2223](https://github.com/JN0V/workline/pull/2223) removed the check of the name. So write "the tester says", never a fact, and keep the Unproven record (`write.go:594`) the developer and reviewer read.
- **R1 end** green on base hands over for a non-bug — DISAGREE. A vacuous test is green on base too; the exit for a truly kept scenario exists (`instruction.md:77-80`). Only the all-green case blocks, and there nothing is left to build. Lighter: ask the product owner "already true today?" instead of Blocked.
- **R2** guards with no red test recorded as `existing-suite` — DISAGREE. That kind means a refactor; the developer would get an issue with nothing to turn green. Same lighter alternative as R1.
- **R3** `setupSign` list — AGREE WITH CAUTION. Delete it only if the judge reads every red. [#2482](https://github.com/JN0V/workline/issues/2482) counted 2 of 17 Drafts frozen red on setup, with the prompt already saying "fail for the right reason", so "the tester reads" brings it back. `dc-164` (a compile failure) belongs to the build-errors path R4, so it is weak evidence here. The cost of one judge call per Draft is unmeasured.
- **R7** gate not run becomes a warning — DISAGREE. [#1738](https://github.com/JN0V/workline/issues/1738)'s accepted third scenario asks for exactly this block. Unlinted tests get frozen; the developer cannot edit them (J10), so the lint failure lands on its pull request as an objection round. Lighter: keep the block, say it is the project's to mend, re-run when the gate runs.
- **J1 / J3** objection form — AGREE WITH CAUTION, and the gain is overstated. The form is written by the developer role, not a person; a person is already free-form (`objection.go:362`), and a malformed one is completed in a reply, not a dead end. The "4 of 4 misrouted" figure is J2's evidence ([#2678](https://github.com/JN0V/workline/issues/2678)). Do it after [#2714](https://github.com/JN0V/workline/pull/2714), keeping the `missing` mode readable.
- **J2** kind by substring — AGREE; the real pain, already in progress.
- **J5** five whys mandatory — AGREE. No live firing; it only refuses a third answer for its form (`objection.go:735-741`). Keep it offered: the developer side reads the `Whys` flag.
- **J7** one file, whole — AGREE WITH CAUTION. Each file must be the tester's own and proven red; today only the last patch is proven (`objection.go:826`). Keep "never overwrite another's file".
- **P1** counts — AGREE. The cite is wrong: "two helpers at most" and "nor test more" are in `prompts/policy.md:4-5`, not `instruction.md:109`. Keep "never invent a scenario".
- **P2** "exactly" — AGREE WITH CAUTION. Loosen for prose only; for a value, a message or a state, "exactly" is what stops `assert not nil` tests.
- **P4** fixed phrase "outside the runner" — AGREE; no code reads it (grep confirms).
- **P6** git isolation moved — AGREE WITH CAUTION. Move it to workline's own project instructions in the same change, or its tests pick up a person's hooks again ([#944](https://github.com/JN0V/workline/pull/944)); small gain.
- **P8** exit for a prose scenario — AGREE WITH CAUTION. The engine exit exists already (`covers` `reason:`), so this is prompt-only and cheap. Bound it to "a doc states a fact"; a CLI message or a generated file stays tested.

**KEEPs to question**
- **O10** `no-test-written`: its hand-over already exists (`write.go:471-476`, [#2039](https://github.com/JN0V/workline/pull/2039) merged). `wl-1892` and `wl-1911` are probably stale as hinges for top 2; replay them before citing them.
- **A4, O13, J4**: fine as digest or count guards.
- **J13** "5 at most" and **R8** (reporter asked on one green run): both are unmeasured; LOOSEN candidates on evidence.
- **A5, O9, J9** are marked "done", but [#2758](https://github.com/JN0V/workline/pull/2758) is still open, and only for `claude`. They are not done on main, and `cmd:` agents keep them.

**Missed by the audit**
- Tops 1 and 2 together let an issue pass with no red test at all, in the tester's own words; each is argued alone, and nothing is measured.
- `instruction.md:71` teaches trigger words ("as today", "unchanged", "still") for a guard: a keyword rule in the prompt.
- `instruction.md:54-58`: "each file whole, never a diff", "add only when given it whole".
- `prompts/second-reader.md` (40 lines) is not audited.
- Hard cuts: `failingLines = 3`, `factsIssueMax = 6000`, the one-minute base run.
- `covers-empty` and `declared-test-ambiguous` follow the same re-ask-then-block path as O4.
- Not checked by me: the four held-out outputs cited for O12, and the 5.94 baseline.

**Safest, most gain**
1. J2 with [#2714](https://github.com/JN0V/workline/pull/2714): the only rule with live misroutes counted.
2. P8 and P2, bounded to doc facts ([#2787](https://github.com/JN0V/workline/issues/2787)): prompt-only, reversible.
3. O12 reworded as "the tester says", record kept; then O3 and J5, which cost almost nothing.

**Riskiest**
1. R1 end and R2: the red-first proof becomes optional for features.
2. R3 deleted without an always-on judge: wrong-reason reds get frozen again.
3. O6 and R7: an existing test weakened, or unlinted tests frozen where the developer cannot fix them. A2 follows closely.
