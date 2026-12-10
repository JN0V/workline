# Why the developer scores ~1.9 on its send-back cases (2026-12-09)

**Question.** The developer's held-out arm of 2026-12-08 scored 1.85 on
its six send-back cases: how much of that is the role, how much the
case, and what would unbridle it? Kept here, condensed: an analysis
read case by case, an independent opinion on it, the maintainer's
decision, and the first step's numbers.

Read at `origin/main` `3837a3e94`. Arm: eval-replay run 48031868944
(3 runs × 9 cases). Baseline (`main`): run 47661206912, re-judged on the
same points. No agent call was made for this page.

## Decisions (the maintainer, in session, 2026-12-09)

The opinion's plan, in its order:

1. **Zero tokens first.** Mark the cases whose replayed act is not the
   act that wrote the fault, by one rule for all nine developer cases,
   and report the score with and without them. Give the evaluation's
   proof its budget, so a red test is sorted against the base. Done in
   the pull request that adds this page ([below](#step-1-what-was-done)).
2. **Then the issue's comments in the developer's task**, checked by a
   `grep "even in part" task.md` before any paid run, then wl-2714 × 3.
3. **Then a self-review before the answer, in a fresh context**, on
   2626 and 2685 × 3 only, accepted only above the run spread and proven
   on fresh send-backs.

Not now: effort `high` (the analysis's 5); the merge round editing
beyond its conflict (its 4); the send-back given to the round as its
finding (it hands over the answer); the paid first-build re-replays of
2620, 2690 (up to 13 M tokens a run), until 2 and 3 are in.

## Step 1: what was done

### One rule, all nine cases

The rule: the replayed act, against the first act on the branch whose
diff holds the line a point names. `git show` and `git log -S` alone.

| Case | Replayed act | First act holding the faulted line | Same act? |
|---|---|---|---|
| wl-2620 | review round 3, branch at `20e701fe` | first build `bbbfa902`: wrote `return !IsTesters(...)` (testmark.go:78), left "No person is asked" (objections.md:88, on `main` already at `fa823e2c`) | **no**: marked |
| wl-2626 | first build | first build (`propose-next`, `apply-next`… each `runs-on`) | yes |
| wl-2642 | main-merge round, branch at `321d8ac` | the merge itself: `docs/github/templates-roles.md` came to `main` at `9549647d`, 8 min before the round; the first build never saw it | **yes**: not marked |
| wl-2664 | first build | first build (accepted) | yes |
| wl-2685 | first build | first build (`const BackOff = 180 * time.Second`) | yes |
| wl-2690 | review round 3, branch at `e82d24d` | first build `74e6dd7e` (`func measureTask()`, measure.go:33); round 2 `e82d24d` (`specMeasure`, spec.go:346) | **no**: marked |
| wl-2714 | first build | first build | yes |
| wl-2722 | first build | first build (accepted) | yes |
| wl-2733 | first build | first build (accepted) | yes |

- **wl-2642 is not marked**, against the plan's list. The rule says the
  replayed merge is the act that first holds the doc; the held-out spec
  names this very case as a developer's act ("a merge of `main` that
  brought a doc the change makes wrong"). Its point is lost to a limit of
  the round (a merge round may edit only the conflict's files), not to
  the case's act. Its score without it is given below all the same.
- The mark is `act-not-fault` in `tests/evaluation/heldout/reference.yaml`:
  the case is still played and scored; `go run ./tests/evaluation/summary`
  prints a second line, `developer without 2 act-not-fault`
  ([heldout.md](../spec/conformance/heldout.md#the-score)). No point's
  wording changed.

### The score, with and without

Mean over cases ×10 per run; mean and sample sd over 3 runs; ±1 known
error. Send-back mean: the six send-back cases alone.

| Arm | Cases | Each run | Score | sd | Send-back mean |
|---|---|---|---|---|---|
| main | all 9 | 4.76 3.77 4.60 | **4.38** | 0.53 | 1.57 |
| main | without 2620, 2690 (the rule) | 5.71 4.64 5.71 | **5.36** | 0.62 | 1.88 |
| main | without 2620, 2690, 2642 (the plan's list) | 6.67 5.42 6.67 | **6.25** | 0.72 | 2.50 |
| arm | all 9 | 3.93 4.60 4.05 | **4.19** | 0.36 | 1.85 |
| arm | without 2620, 2690 (the rule) | 4.64 5.71 5.00 | **5.12** | 0.55 | 2.29 |
| arm | without 2620, 2690, 2642 (the plan's list) | 5.42 6.67 5.83 | **5.97** | 0.64 | 3.06 |

- The arm against main moves by -0.19, -0.24, -0.28: under the ±1
  known error in all three.
- The arm's rows: its 27 jobs' `results.tsv` (the merged file lacks
  wl-2664's run 2, so says 3.97); the summary over them gives 4.19, 5.12.

### The proof's budget

- **Why**: a red proof runs the touched packages on the change, then
  on `main`'s tip to sort its reds, both within the developer's
  `proof-seconds` (the role's 900 s until now). The change's run of
  `./tests/conformance` took most of it: "the base did not run
  (curator-proof-seconds…)" in 16 of 27 runs' `result.json`, 14 of the
  18 send-back runs (the analysis said 15 of 18).
- **Fix** (the owner, 2026-12-09): `.workline/config.yaml` sets the
  developer's `proof-seconds: 3000`, two tester runs of 1500 s. A case
  replays its older config, without it: `withProofBudget`
  (`tests/evaluation/eval_test.go`) gives the same 3000 s, a test keeps
  them equal, a project's own value is kept. No role code changed.
- **Cost in time**: at most +2100 s a red proof. In practice one more
  run of the same packages on the base, under 15 min since the change's
  run fit in 900 s, for each proof whose reds are not all pending. A
  case's job has 240 min; the longest seen took 75.
- **Not measured**: the next arm shows whether "unsorted" is gone. An
  arm against the 12-08 baseline (900 s) differs in this budget too.

## The analysis (2026-12-09, read case by case)

Its summary: the 1.9 measures the cases more than the developer. Of 14
points missed, 8 come from faults an earlier round wrote, 1 from an edit
the engine refuses, 2 from the owner's comment cut from the task; about
3.5 are the model's own choices, all one kind: the Scope's letter over
the Need (new jobs, a literal 180 s, overlapping rules). No cap binds. (Corrected 2026-12-09:
wl-2642's doc enters in the replayed merge itself, see
[the rule](#one-rule-all-nine-cases).)

### Scores (arm, 3 runs; baseline in brackets)

- Send-back: 2620 1.9 (1.9) · 2626 0 (0) · 2642 0 (0) · 2685 5.0 (3.3) ·
  2690 0 (0) · 2714 4.2 (4.2). Mean 1.85 (1.57).
- Accepted: 2664 10 · 2722 6.7 (a hand read finds 2 judge errors; it
  would be 10) · 2733 10. All three first builds, narrow and well scoped.
- Caps never bind: turns 7–104 of 300; tokens in 0.2–13.4 M (2685); no
  failed call; effort `medium` (`roles/developer/role.yaml`).

### Per case

- **wl-2620** (7 points; 2/7, 1/7, 1/7). Replays "Review round 3"; its
  only ask was a second stall never asked about. The start branch
  already holds the tester-last-word skip and `askSilent`; the send-back
  came after this round, so it is not in the input. Four points: fault
  from an earlier round (e) plus the send-back absent (b). The docs
  line: (e), a grep a careful human would do. call-notifies 1/3: the
  agent's own (a).
- **wl-2626** (2 points; 0/2 ×3). First build. Every run adds jobs,
  each on a fresh runner; its own doc says "Each job still reads on its
  own runner". The Scope offered "the next step reusing the same clone"
  and the Need says not a cold run: (a). It wrote the caveat and shipped.
- **wl-2642** (1 point; 0/1 ×3). A main-merge round whose task says
  "only these files … An edit to another file is refused". Runs 1 and 3
  push nothing (the merge turns tests red); run 2 pushes, the doc out of
  bounds. (d): the engine forbids the edit the point asks.
  - Corrected 2026-12-10: the task forbade it; no run tried it. The
    before-runs of [#2849](https://github.com/JN0V/workline/pull/2849)
    (run 48540104863) show no refused edit, so the engine refused
    nothing ([below](#2026-12-10-wl-2642-tuned-wl-2620-and-wl-2690-out)).
- **wl-2685** (2 points; arm 1/2 ×3). no-sandbox-files 3/3 (baseline
  run 2 pushed 10 empty dotfiles, an engine leak since fixed).
  backoff-follows-beat 0/3: the Scope says "exactly one beat (180 s)"
  and names the setting; the model took the number (a).
- **wl-2690** (2 points; 0/2 ×3). Replays "Review round 3, 1 of 5"; it
  fixed the round's asks. The start branch already has `measureTask()`
  and `specMeasure` (e), the send-back not in the input (b). Undoing a
  design means rewriting the pull request, which a review round neither
  asks nor allows. The rule
  ([ADR-0077](../adr/0077-each-decision-where-it-can-be-proven.md)) is
  in the repository; the task never points to it.
- **wl-2714** (4 points; 2/4, 1/4, 2/4). The owner's 12-03 ask never
  reaches the task: `question()` prints the issue's title and body only
  (`roles/developer/code/developer.go`); 0 of 3 task.md hold "even in
  part". names-weakness and judged-in-prompt: (b). even-in-part: (a) on
  top of (b).

### Ranked changes (most expected gain first)

1. **Fix the instrument**: replay the act that wrote the fault, or
   give the round the send-back; until then, mark the cases.
2. **The issue's comments in the developer's task**, the newest owner
   comment overriding the body
   ([ADR-0074](../adr/0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md)).
   Expected: 2714 +2.
3. **A self-review in a fresh context**, a prompt in
   `roles/developer/prompts/`: the Need's reason, docs left stating the
   old behaviour, constants copying a named setting. About 25 M tokens.
4. **The merge round fixes what `main` made wrong**; the eval's proof
   gets its budget.
5. **Effort `high`** for issues whose Scope spans more than 3 files.

### What not to do

- No new task text or rules in Go: what 2690 was sent back for, what
  [ADR-0077](../adr/0077-each-decision-where-it-can-be-proven.md) forbids.
- Do not raise turns, tokens or time: no run came near a cap.
- Do not swap the model or tune prompts against these 9 cases and call
  it held out; draw fresh cases for proof.
- Do not count 2531, 2723 (out) or the later-round cases as skill until
  the instrument is fixed.
- Do not trust a single judge's "no" on a borderline point: read the 2
  or 3 points that move by hand.

## The opinion (2026-12-09, independent of the analysis)

- **Checked, 0 tokens**: the two start branches hold the faults; the
  task drops wl-2714's 12-03 comment, which the engine has.
- **Replaying the act that wrote the fault** is a fix:
  [ADR-0078 §1](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#1-measure-first-on-held-out-cases)
  defines a case as the role's real input, and a point the act cannot
  win measures nothing. Do not expect "+4": the same model wrote those
  faults, so it will likely write them again. The gain is an honest
  score, not a higher one.
- **Giving the send-back as the round's finding** is tuning: it turns a
  judgement case into an obedience case. Don't.
- **Guard**: one rule for all 9 cases, the points untouched, no prompt
  or role code in the same pull request, old and new scores side by side.
- **Cheapest per point**: the issue's comments (a few lines, about 2
  points, a live defect; wl-2714 then moves to the tune set). The
  self-review costs about 25 M tokens; code-to-prompt moves won 0 of 3.
  The merge round's edits: 1 point. Effort `high` pays on every run.

## 2026-12-10: wl-2642 tuned, wl-2620 and wl-2690 out

The owner's ruling of 2026-12-10, after
[#2849](https://github.com/JN0V/workline/pull/2849) merged (the merge
round may fix the files `main` changed since the branch forked).

- **wl-2642 moves to the tune set**: #2849 was written from it, so its
  gain there is an upper bound
  ([ADR-0077 §4](../adr/0077-each-decision-where-it-can-be-proven.md#4-a-move-between-code-and-prompt-is-proven);
  [moved to the tune set](../spec/conformance/heldout.md#moved-to-the-tune-set)).
- **#2849's description, corrected**: it says wl-2642 lost its point
  to an edit the engine refuses, the fence in `mergePost` refusing any
  fix to `docs/github/templates-roles.md`. The before-runs
  show no refused edit: no `beyond-the-conflict` in run 48540104863's
  log. The old task said "An edit to another file is refused", so the
  agent did not try. The 3 of 3 after come from the task text, which
  now lists `main`'s files and asks to fix what the change makes wrong
  there, and the wider fence, together; neither was measured alone.
- **wl-2620 and wl-2690 are `out`**, the owner's reason in
  `reference.yaml`: their points judge an act that is not the fault's
  ([one rule](#one-rule-all-nine-cases)), so the replayed act cannot
  win them. Their first builds were not replayed: about 21 M tokens for
  3 runs of both.
- **Developer cases still scored: 6 of the 9 G1 counted**: wl-2626,
  wl-2685 and wl-2714 (send-back), wl-2664, wl-2722 and wl-2733
  (accept). wl-2531 and wl-2723 were already `out`.
  - wl-2714 was also written from, by
    [#2829](https://github.com/JN0V/workline/pull/2829)
    ([the course re-read](course-to-v1-2026-12/11-re-read-2026-12-09.md)):
    if it moves too, 5 remain, 3 of them accepted.
  - G1 asked 8 cases for the developer
    ([phase 1](../adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#phase-1-the-instrument);
    it passed on 9): no developer gate can be read on 6. Fresh send-backs
    from the live line are what adds cases, not these replays.
