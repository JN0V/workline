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

Not now:

- effort `high` (the analysis's 5);
- the merge round editing beyond its conflict (its 4);
- the send-back given to the round as its finding (it hands over the
  answer);
- the paid first-build re-replays of 2620, 2690 (up to 13 M tokens a
  run), until 2 and 3 are in.

## Step 1: what was done

### One rule, all nine cases

The rule: the replayed act, against the first act on the branch whose
diff holds the line a point names. `git show` and `git log -S` alone.

| Case | Replayed act | First act holding the faulted line | Same act? |
|---|---|---|---|
| wl-2620 | review round 3, branch at `20e701fe` | first build `bbbfa902` (`return !IsTesters(...)`, testmark.go:78; "No person is asked", objections.md:88) | **no**: marked |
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
- Sources: main, the re-judged rows of run 47661206912; the arm, the 27
  `results.tsv` of run 48031868944's jobs. Its merged rows file lacks
  wl-2664's row of run 2 (1/1); the summary over it says 3.97, not 4.19.
  The summary over the 27 files gives 4.19 and 5.12, as above.

### The proof's budget

- **Why**: a red proof runs the touched packages on the change, then
  again on `main`'s tip to sort its reds, both within the developer's
  `proof-seconds` (900 s, the role's default; workline's config sets
  none). The change's run of `./tests/conformance` takes most of it, so
  the base stopped short: "the base did not run (curator-proof-seconds…)".
  Counted in each job's `result.json`: 16 of 27 runs, 14 of the 18
  send-back runs (the analysis said 15 of 18).
- **Fix, in the evaluation alone**: `withProofBudget`
  (`tests/evaluation/eval_test.go`) sets a replayed developer's
  `proof-seconds` to two of the tester's runs, twice its
  `suite-max-seconds`: 3000 s on workline (1500 s a run). A project
  that sets `proof-seconds` keeps its own. No role code changed.
- **Cost in time**: at most +2100 s a red proof. In practice one more
  run of the same packages on the base, under 15 min since the change's
  run fit in 900 s, for each proof whose reds are not all pending. A
  case's job has 240 min; the longest seen took 75.
- **Not measured**: no paid run since; the next developer arm shows
  whether "unsorted" is gone (count it in `result.json`, 0 tokens).

## The analysis (2026-12-09, read case by case)

### Pour le mainteneur

Le 1,9/10 mesure surtout la construction des cas, pas le talent du
développeur. Sur les 6 cas renvoyés, trois (wl-2620, wl-2690, wl-2642)
ne rejouent pas le premier build : un tour de revue 3, ou une fusion de
main. Pour 2620 et 2690, les fautes sont **déjà dans la branche** de
départ (`20e701fe` contient `!IsTesters(...)`, `e82d24d` contient
`measureTask()`) ; la tâche demande autre chose. *(Correction du
2026-12-09 : pour 2642, la doc fautive arrive dans la fusion rejouée
elle-même ; c'est le tour qui ne peut pas l'éditer, voir
[la règle](#one-rule-all-nine-cases).)* wl-2714 perd 2 points parce que
le commentaire du 12-03 n'arrive jamais dans la tâche. Il reste environ
3 points et demi de vrais choix du modèle : 2626 (de nouveaux runners),
2685 (180 s codés en dur au lieu de `WORKLINE_LOOP_BEAT_SECONDS`), la
moitié de « even-in-part » sur 2714. Aucun plafond n'est atteint ;
l'effort est `medium` et la preuve dépasse son budget.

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

### Totals (14 points missed by majority, of 18)

- (e) a fault from an earlier round: 8 (2620 ×6, 2690 ×2), most also (b).
- (d) the engine refuses the edit: 1 (2642).
- (b) input cut, the owner's comment missing: 2 (2714).
- (a) the agent's own judgement: about 3.5 (2626 ×2, 2685, half of
  2714's even-in-part, 2620's call-notifies 1/3).
- (c) caps: 0 directly; but the proof's base did not run, so every red
  was unsorted.
- The real misses, on cases it could win, are one kind: **the Scope's
  letter over the Need** (new jobs, a literal 180 s, overlapping rules).

### Ranked changes (most expected gain first)

1. **Fix the instrument for 2620, 2690** (and 2642, see the rule):
   replay the act that wrote the fault, or give the round the send-back
   as its finding; until then, mark them and do not read them as skill.
2. **The issue's comments in the developer's task**, the newest owner
   comment marked as overriding the body
   ([ADR-0074](../adr/0074-agents-read-the-repository-the-engine-stops-preparing-their-input.md)
   direction: it reads, the engine states facts). Expected: 2714 +2.
3. **A self-review before the answer, in a fresh context**: does each
   Validation hold for the Need's reason, which doc still states the old
   behaviour, which constant copies a named setting. A prompt in
   `roles/developer/prompts/`, not Go. About 25 M tokens for 9 runs.
4. **Let the merge round fix what `main` made wrong**, and give the
   evaluation's proof its budget.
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

- **Checked, 0 tokens**: `20e701fe:internal/kit/testmark/testmark.go:78`
  holds `return !IsTesters(...)`; `e82d24d` holds `measureTask()`;
  `question()` prints only the title and body; the 12-03 text is in
  wl-2714's case, so the engine has it and drops it. Not checked then:
  the scores and the proof count (checked above).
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
  points, a live defect on every commented issue; wl-2714 then moves to
  the tune set). The self-review aims at the only real judgement misses
  but costs about 25 M tokens, and code-to-prompt moves won 0 of 3. The
  merge round's edits: 1 point on one case. Effort `high` pays on every
  run, forever, for misses that are about reading the Need.
